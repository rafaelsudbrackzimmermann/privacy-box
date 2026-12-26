package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

//go:embed ui/index.html ui/style.css ui/app.js ui/icon.svg
var ui embed.FS

func secret() string { var b [32]byte; rand.Read(b[:]); return fmt.Sprintf("%x", b) }

func serve(ctx context.Context, chat bool, handler http.Handler) (string, error) {
	addr := "127.0.0.1:0"
	if chat {
		addr = "127.0.0.2:0"
	}
	l, e := net.Listen("tcp4", addr)
	if e != nil {
		return "", e
	}
	host := l.Addr().String()
	origin := "http://" + host
	access, bootstrap := secret(), secret()
	name := "pb" + access[:16]
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hdr := w.Header()
		hdr.Set("X-Frame-Options", "DENY")
		hdr.Set("Referrer-Policy", "no-referrer")
		hdr.Set("X-Content-Type-Options", "nosniff")
		hdr.Set("Cache-Control", "no-store")
		policy := "default-src 'self'; img-src 'self' data:; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'"
		if chat {
			policy = "default-src 'self' data: blob:; script-src 'self' 'unsafe-inline' 'unsafe-eval' 'wasm-unsafe-eval' blob:; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob: https:; font-src 'self' data:; worker-src 'self' blob:; connect-src 'self' ws://" + host + " wss://" + host + " data: blob:; object-src 'none'; base-uri 'self'; frame-ancestors 'none'"
		}
		hdr.Set("Content-Security-Policy", policy)
		bad := func() { http.Error(w, "Acesso fechado. Abra a Privacy Box pelo aplicativo.", 403) }
		if r.Host != host || r.URL.IsAbs() {
			bad()
			return
		}
		if r.Method == "GET" && r.URL.Path == "/open/"+bootstrap {
			http.SetCookie(w, &http.Cookie{Name: name, Value: access, Path: "/", HttpOnly: true, SameSite: http.SameSiteLaxMode})
			http.Redirect(w, r, "/", 303)
			return
		}
		cookie, err := r.Cookie(name)
		reqOrigin := r.Header.Get("Origin")
		if err != nil || cookie.Value != access || (reqOrigin != "" && reqOrigin != origin) {
			bad()
			return
		}
		site := r.Header.Get("Sec-Fetch-Site")
		if site == "cross-site" {
			bad()
			return
		}
		if r.Method != "GET" && r.Method != "HEAD" && r.Method != "OPTIONS" {
			if reqOrigin != origin && !(reqOrigin == "" && site == "same-origin") {
				bad()
				return
			}
		}
		handler.ServeHTTP(w, r)
	})
	srv := &http.Server{Handler: h, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 120 * time.Second, ErrorLog: log.New(io.Discard, "", 0)}
	go func() { <-ctx.Done(); srv.Close() }()
	go srv.Serve(l)
	return origin + "/open/" + bootstrap, nil
}

// Transparent authenticated proxy to the OpenCode App running inside the Linux bubble.
// Host isolation is enforced by AppContainer + disposable VM + public-only egress proxy,
// so the user has full OpenCode App capabilities (models, providers, agents, terminal) inside the bubble.
// When writable is false (Somente leitura), direct shell and PTY endpoints are explicitly denied.
func chatHandler(v *vm, writable bool) http.Handler {
	proxy := &httputil.ReverseProxy{
		Transport:     v.tr,
		FlushInterval: -1,
		ErrorLog:      log.New(io.Discard, "", 0),
		Rewrite: func(p *httputil.ProxyRequest) {
			r := p.Out
			r.URL.Scheme = "http"
			r.URL.Host = "127.0.0.1:4096"
			r.Host = r.URL.Host
			r.Header.Del("Cookie")
			r.Header.Del("Referer")
			r.Header.Del("Origin")
			r.SetBasicAuth("opencode", v.pwd)
		},
		ModifyResponse: func(r *http.Response) error {
			for k := range r.Header {
				if strings.HasPrefix(k, "Access-Control-") || k == "Set-Cookie" || k == "Clear-Site-Data" {
					r.Header.Del(k)
				}
			}
			return nil
		},
	}
	if writable {
		return proxy
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.ToLower(path.Clean("/" + r.URL.Path))
		isShellOrPTY := p == "/api/shell" || strings.HasPrefix(p, "/api/shell/") ||
			p == "/api/pty" || strings.HasPrefix(p, "/api/pty/") ||
			(strings.HasPrefix(p, "/api/session/") && (strings.HasSuffix(p, "/shell") || strings.Contains(p, "/shell/"))) ||
			(strings.HasPrefix(p, "/api/experimental/") && (strings.Contains(p, "/terminal") || strings.Contains(p, "persistent-pty")))
		if isShellOrPTY {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_ = json.NewEncoder(w).Encode(map[string]string{
				"error": "Terminal e shell ficam bloqueados no modo somente leitura.",
			})
			return
		}
		proxy.ServeHTTP(w, r)
	})
}

func (a *app) startHarnessBridge(ctx context.Context, v *vm) (string, string, error) {
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return "", "", err
	}
	tok := secret()
	go func() { <-ctx.Done(); l.Close() }()
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				conn.SetReadDeadline(time.Now().Add(10 * time.Second))
				var initBuf [68]byte
				if _, err := io.ReadFull(conn, initBuf[:]); err != nil {
					return
				}
				conn.SetReadDeadline(time.Time{})
				if subtle.ConstantTimeCompare(initBuf[0:64], []byte(tok)) != 1 {
					return
				}
				cols := binary.BigEndian.Uint16(initBuf[64:66])
				rows := binary.BigEndian.Uint16(initBuf[66:68])
				stream, err := v.openHarnessStream(cols, rows)
				if err != nil {
					return
				}
				defer stream.Close()

				a.Lock()
				a.harnessActive++
				a.touched = time.Now()
				a.Unlock()
				defer func() {
					a.Lock()
					a.harnessActive--
					a.touched = time.Now()
					a.Unlock()
				}()

				done := make(chan struct{}, 2)
				go func() { _, _ = io.Copy(conn, stream); done <- struct{}{} }()
				go func() { _, _ = io.Copy(stream, conn); done <- struct{}{} }()
				select {
				case <-ctx.Done():
				case <-done:
				}
			}(c)
		}
	}()
	return l.Addr().String(), tok, nil
}

type state struct {
	Phase           string   `json:"phase"`
	Message         string   `json:"message"`
	Folder          string   `json:"folder"`
	FolderPath      string   `json:"folderPath"`
	FolderNotice    string   `json:"folderNotice"`
	Preview         []string `json:"preview"`
	Files           int      `json:"files"`
	Bytes           int64    `json:"bytes"`
	Skipped         int      `json:"skipped"`
	SkippedNames    []string `json:"skippedNames"`
	Mode            string   `json:"mode"`
	Chat            string   `json:"chat"`
	Lab             bool     `json:"lab"`
	Demo            bool     `json:"demo"`
	Harness         bool     `json:"harness"`
	OpencodeVersion string   `json:"opencodeVersion"`
	Updating        bool     `json:"updating"`
	UpdateMessage   string   `json:"updateMessage"`
	UpdateError     string   `json:"updateError"`
}

type app struct {
	sync.Mutex
	state
	sel              *selection
	vm               *vm
	ctx              context.Context
	end              context.CancelFunc
	done             chan struct{}
	quit             context.CancelFunc
	touched          time.Time
	picking          bool
	officialRequests int
	harnessActive    int
	harnessAddr      string
	harnessToken     string
	edgeDir          string
	runtimeDir       string
	updateCancel     context.CancelFunc
}

func formatBytesPT(n int64) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.1f KB", float64(n)/1024)
	default:
		return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
	}
}

func (a *app) choose(s *selection, notice string) {
	a.sel = s
	mode := a.Mode
	if mode != "ro" {
		mode = "free"
	}
	ver := a.OpencodeVersion
	updMsg := a.UpdateMessage
	updErr := a.UpdateError
	folder := filepath.Base(s.root)
	if s.root == "" {
		folder = "Vendas de exemplo"
	}
	a.state = state{
		Phase:           "idle",
		Lab:             lab,
		Demo:            s.root == "",
		Files:           len(s.items),
		Bytes:           s.size,
		Skipped:         s.skipped,
		SkippedNames:    append([]string(nil), s.skippedNames...),
		Folder:          folder,
		FolderPath:      s.root,
		FolderNotice:    notice,
		Preview:         s.previewNames(5),
		Mode:            mode,
		Message:         "Pronto para iniciar a bolha",
		OpencodeVersion: ver,
		UpdateMessage:   updMsg,
		UpdateError:     updErr,
	}
}

func (a *app) start() {
	ctx, cancel := context.WithCancel(context.Background())
	a.ctx = ctx
	a.end = cancel
	a.done = make(chan struct{})
	done := a.done
	sel := a.sel
	writable := a.Mode != "ro"
	edgeDir := a.edgeDir
	a.Phase = "starting"
	a.Message = "Preparando o ambiente isolado"
	go func() {
		defer close(done)
		e := run(ctx, sel, writable, func(m string) {
			a.Lock()
			defer a.Unlock()
			a.Message = m
		}, func(c context.Context, v *vm) error {
			u, e := serve(c, true, a.official(chatHandler(v, writable)))
			if e != nil {
				return e
			}
			var hAddr, hTok string
			if writable {
				hAddr, hTok, e = a.startHarnessBridge(c, v)
				if e != nil {
					return e
				}
			}
			a.Lock()
			a.vm = v
			a.Chat = u
			a.harnessAddr = hAddr
			a.harnessToken = hTok
			a.Harness = writable && hAddr != ""
			if v.version != "" {
				a.OpencodeVersion = v.version
			}
			a.Phase = "ready"
			a.Message = "OpenCode pronto na bolha"
			a.Unlock()
			if !lab {
				go openAppWindow(u, edgeDir, 1280, 840)
			}
			<-c.Done()
			return errors.New("A bolha foi encerrada.")
		})
		a.Lock()
		defer a.Unlock()
		old := ctx.Err()
		cancel()
		a.vm = nil
		a.end = nil
		a.Chat = ""
		a.harnessAddr = ""
		a.harnessToken = ""
		a.Harness = false
		if e != nil && old == nil {
			a.Phase = "error"
			a.Message = e.Error()
		} else {
			a.choose(a.sel, a.FolderNotice)
		}
	}()
}

func (a *app) startUpdate() {
	rtDir := a.runtimeDir
	if rtDir == "" {
		rtDir, _ = runtimeDirPath()
	}
	uctx, ucancel := context.WithCancel(context.Background())
	a.updateCancel = ucancel
	a.Updating = true
	a.UpdateError = ""
	a.UpdateMessage = "Consultando versão oficial mais recente do OpenCode…"
	go func() {
		defer ucancel()
		res, err := updateOpenCode(uctx, rtDir, func(msg string) {
			a.Lock()
			a.UpdateMessage = msg
			a.touched = time.Now()
			a.Unlock()
		})
		a.Lock()
		defer a.Unlock()
		a.Updating = false
		a.updateCancel = nil
		a.touched = time.Now()
		if err != nil {
			a.UpdateError = err.Error()
			a.UpdateMessage = ""
			return
		}
		a.OpencodeVersion = res.NewVersion
		a.UpdateError = ""
		if res.BinaryUpdated {
			a.UpdateMessage = fmt.Sprintf("OpenCode atualizado para %s · %d provedores atualizados.", res.NewVersion, res.ProvidersCount)
		} else {
			a.UpdateMessage = fmt.Sprintf("OpenCode %s já está na versão mais recente · catálogo atualizado (%d provedores).", res.NewVersion, res.ProvidersCount)
		}
	}()
}

func (a *app) api(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	fail := func(m string) { w.WriteHeader(400); json.NewEncoder(w).Encode(map[string]string{"error": m}) }
	if r.Header.Get("X-Privacy-Box") != "1" || (r.URL.Path == "/box/state" && r.Method != "GET") || (r.URL.Path != "/box/state" && r.Method != "POST") {
		fail("Requisição inválida")
		return
	}
	a.Lock()
	defer a.Unlock()
	a.touched = time.Now()
	if a.picking && r.URL.Path != "/box/state" {
		fail("Feche o seletor de pasta primeiro.")
		return
	}
	switch r.URL.Path {
	case "/box/state":
	case "/box/update":
		if a.end != nil {
			fail("Descarte a bolha atual antes de atualizar o OpenCode.")
			return
		}
		if a.Updating {
			fail("Já existe uma atualização do OpenCode em andamento.")
			return
		}
		a.startUpdate()
	case "/box/start", "/box/demo", "/box/pick", "/box/mode":
		if a.Updating {
			fail("Aguarde a atualização do OpenCode terminar.")
			return
		}
		if a.end != nil {
			fail("Descarte a bolha atual para trocar de pasta ou modo.")
			return
		}
		switch r.URL.Path {
		case "/box/start":
			// Re-inspect local folder on start so edits/additions/deletions between runs
			// never fail with "seleção mudou" and always copy fresh files.
			if !a.Demo && a.sel != nil && a.sel.root != "" {
				rootPath := a.sel.root
				a.Unlock()
				fresh, err := inspect(rootPath)
				a.Lock()
				if err != nil {
					fail(err.Error())
					return
				}
				if a.end != nil || a.Updating {
					fail("Estado alterado durante a conferência da pasta. Tente iniciar novamente.")
					return
				}
				a.choose(fresh, folderConfirmNotice(fresh))
			}
			a.start()
		case "/box/demo":
			a.choose(demoFiles(), "Pasta de exemplo selecionada (produtos.csv e vendas.csv).")
		case "/box/mode":
			var req struct{ Mode string }
			if json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req) != nil || (req.Mode != "free" && req.Mode != "ro") {
				fail("Modo inválido.")
				return
			}
			a.Mode = req.Mode
		case "/box/pick":
			a.picking = true
			a.Unlock()
			path, e := pick()
			var s *selection
			if e == nil && path != "" {
				s, e = inspect(path)
			}
			a.Lock()
			a.picking = false
			if e != nil {
				fail(e.Error())
				return
			}
			if s == nil {
				a.FolderNotice = "Seleção cancelada — mantida a pasta " + a.Folder + "."
			} else {
				a.choose(s, folderConfirmNotice(s))
			}
		}
	case "/box/open-app":
		if a.Phase != "ready" || a.Chat == "" {
			fail("Aguarde o OpenCode ficar pronto.")
			return
		}
		u := a.Chat
		edgeDir := a.edgeDir
		go openAppWindow(u, edgeDir, 1280, 840)
	case "/box/open-harness":
		if a.Mode == "ro" {
			fail("O Harness (terminal) fica bloqueado no modo somente leitura.")
			return
		}
		if a.Phase != "ready" || a.harnessAddr == "" {
			fail("Aguarde o OpenCode ficar pronto.")
			return
		}
		addr, tok := a.harnessAddr, a.harnessToken
		go openHarness(addr, tok)
	case "/box/stop", "/box/quit":
		if a.updateCancel != nil {
			a.updateCancel()
		}
		if a.end != nil {
			a.Phase = "stopping"
			a.Message = "Descartando a bolha"
			a.end()
		}
		if r.URL.Path == "/box/quit" {
			time.AfterFunc(250*time.Millisecond, a.quit)
		}
	default:
		fail("Ação desconhecida")
		return
	}
	json.NewEncoder(w).Encode(a.state)
}

func (a *app) official(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.Lock()
		a.officialRequests++
		a.touched = time.Now()
		a.Unlock()
		defer func() {
			a.Lock()
			a.officialRequests--
			a.touched = time.Now()
			a.Unlock()
		}()
		next.ServeHTTP(w, r)
	})
}

// Caller holds the mutex.
func (a *app) expired(now time.Time) bool {
	return !a.picking && !a.Updating && a.officialRequests == 0 && a.harnessActive == 0 && now.Sub(a.touched) > 3*time.Minute
}

func folderConfirmNotice(s *selection) string {
	var summary string
	if len(s.items) == 0 {
		summary = "pasta vazia · 0 arquivos"
	} else {
		noun := "arquivos"
		if len(s.items) == 1 {
			noun = "arquivo"
		}
		summary = fmt.Sprintf("%d %s · %s", len(s.items), noun, formatBytesPT(s.size))
	}
	if s.skipped > 0 {
		noun := "ignorados"
		if s.skipped == 1 {
			noun = "ignorado"
		}
		if len(s.skippedNames) > 0 {
			summary += fmt.Sprintf(" · %d %s (%s)", s.skipped, noun, strings.Join(s.skippedNames, ", "))
		} else {
			summary += fmt.Sprintf(" · %d %s pelo filtro", s.skipped, noun)
		}
	}
	return fmt.Sprintf("Pasta confirmada: %s (%s)", s.root, summary)
}

func gui() error {
	release, ok := acquireSingleInstance()
	if !ok {
		return nil
	}
	defer release()

	rtDir, _ := runtimeDirPath()
	recoverGuestBackup(rtDir)
	cleanupOrphans(rtDir)

	ctx, quit := context.WithCancel(context.Background())
	defer quit()
	edgeDir, _ := os.MkdirTemp("", "PrivacyBoxUI-*")
	defer func() {
		closeAppWindows(edgeDir)
		if edgeDir != "" {
			if err := removeProfileDir(edgeDir); err != nil {
				alert("Atenção: não foi possível apagar por completo a pasta temporária do navegador (" + edgeDir + "). Feche janelas abertas da Privacy Box e remova a pasta manualmente se necessário.")
			}
		}
	}()
	a := &app{quit: quit, touched: time.Now(), edgeDir: edgeDir, runtimeDir: rtDir}
	if rtDir != "" {
		a.OpencodeVersion = readInstalledOpencodeVersion(rtDir)
	}
	a.choose(demoFiles(), "")
	m := http.NewServeMux()
	m.HandleFunc("/box/", a.api)
	assets, _ := fs.Sub(ui, "ui")
	m.Handle("/", http.FileServerFS(assets))
	u, e := serve(ctx, false, m)
	if e != nil {
		return e
	}
	if lab {
		if e = openBrowser(u); e != nil {
			return e
		}
	} else {
		if e = openAppWindow(u, edgeDir, 1020, 740); e != nil {
			return e
		}
	}
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			a.Lock()
			if a.expired(time.Now()) {
				quit()
			}
			a.Unlock()
		case <-ctx.Done():
			a.Lock()
			if a.updateCancel != nil {
				a.updateCancel()
			}
			if a.end != nil {
				a.end()
			}
			done := a.done
			a.Unlock()
			if done != nil {
				<-done
			}
			return nil
		}
	}
}
