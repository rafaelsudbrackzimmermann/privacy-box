package main

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"privacybox/wire"
	"strings"
	"testing"
	"time"
)

type stream struct{ bytes.Buffer }

func (s *stream) Close() error { return nil }

func TestWire(t *testing.T) {
	var s stream
	data := make([]byte, 4096)
	for i := range data {
		data[i] = byte(i)
	}
	if _, e := (wire.Escape{Writer: &s}).Write(data); e != nil || bytes.Contains(s.Bytes(), []byte{13}) {
		t.Fatal(e)
	}
	d := wire.Unescape(&s)
	for _, b := range data {
		var out [1]byte
		if _, e := io.ReadFull(d, out[:]); e != nil || out[0] != b {
			t.Fatal("byte")
		}
	}
}

func TestFilter(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"a.csv", ".env", "chave.key", "secrets.md", "senha.txt", "token", "credentials.json", "AGENTS.md", "opencode.json", "produtos.csv", "a.pem", "private_key", "x.url"} {
		if os.WriteFile(filepath.Join(dir, n), []byte("ok"), 0600) != nil {
			t.Fatal(n)
		}
	}
	os.Symlink(filepath.Join(dir, ".env"), filepath.Join(dir, "linky"))
	os.Link(filepath.Join(dir, "senha.txt"), filepath.Join(dir, "hard"))
	sel, e := inspect(dir)
	if e != nil || len(sel.items) != 2 || sel.size != 4 {
		t.Fatal(sel, e)
	}
	if len(sel.previewNames(5)) != 2 {
		t.Fatal("preview", sel.previewNames(5))
	}
	if sel.write(io.Discard) != nil {
		t.Fatal("import")
	}
	os.WriteFile(filepath.Join(dir, "a.csv"), []byte("changed"), 0600)
	if sel.write(io.Discard) == nil {
		t.Fatal("changed input accepted")
	}

	// Empty project folder is allowed (0 files, 0 skipped)
	emptyDir := t.TempDir()
	esel, err := inspect(emptyDir)
	if err != nil || len(esel.items) != 0 || esel.skipped != 0 {
		t.Fatalf("empty dir should succeed: sel=%+v err=%v", esel, err)
	}
	// Folder with ONLY blocked files is rejected clearly
	secretDir := t.TempDir()
	_ = os.WriteFile(filepath.Join(secretDir, ".env"), []byte("SECRET=1"), 0600)
	if _, err := inspect(secretDir); err == nil {
		t.Fatal("secret-only dir should fail")
	}
}

func TestHost(t *testing.T) {
	for _, ip := range []string{"0.0.0.0", "127.0.0.1", "169.254.169.254", "10.1.1.1", "192.168.1.1", "100.100.5.8", "::1"} {
		if public(net.ParseIP(ip)) {
			t.Fatal(ip)
		}
	}
	for _, name := range []string{"opencode.ai", "models.opencode.ai", "example.com", "opencode.ai.example.org"} {
		a, b := net.Pipe()
		go func() { defer a.Close(); tls.Client(a, &tls.Config{ServerName: name}).Handshake() }()
		b.SetDeadline(time.Now().Add(2 * time.Second))
		ok := len(readHello(context.Background(), b)) > 0
		b.Close()
		want := name == "opencode.ai" || name == "models.opencode.ai"
		if ok != want {
			t.Fatal(name, ok, want)
		}
	}
}

func TestProxyBlocksPrivate(t *testing.T) {
	cases := []string{
		"CONNECT 127.0.0.1:443 HTTP/1.1\r\nHost: 127.0.0.1:443\r\n\r\n",
		"CONNECT 192.168.1.1:443 HTTP/1.1\r\nHost: 192.168.1.1:443\r\n\r\n",
		"CONNECT 10.0.0.1:443 HTTP/1.1\r\nHost: 10.0.0.1:443\r\n\r\n",
		"CONNECT 169.254.169.254:80 HTTP/1.1\r\nHost: 169.254.169.254:80\r\n\r\n",
		"CONNECT [::1]:443 HTTP/1.1\r\nHost: [::1]:443\r\n\r\n",
		"CONNECT 1.1.1.1:22 HTTP/1.1\r\nHost: 1.1.1.1:22\r\n\r\n",
		"GET http://127.0.0.1:80/ HTTP/1.1\r\nHost: 127.0.0.1\r\n\r\n",
	}
	for _, raw := range cases {
		a, b := net.Pipe()
		go proxyRelay(context.Background(), b)
		a.SetDeadline(time.Now().Add(2 * time.Second))
		_, _ = io.WriteString(a, raw)
		line, err := bufio.NewReader(a).ReadString('\n')
		a.Close()
		if err != nil || (!strings.Contains(line, "403") && !strings.Contains(line, "400")) {
			t.Fatalf("expected 403/400 for %q, got %q err=%v", raw, line, err)
		}
	}
}

func TestControl(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a := &app{}
	a.choose(demoFiles(), "")
	u, e := serve(ctx, false, http.HandlerFunc(a.api))
	if e != nil {
		t.Fatal(e)
	}
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar, Timeout: 3 * time.Second}
	resp, e := c.Get(u)
	if e != nil {
		t.Fatal(e)
	}
	resp.Body.Close()
	origin := "http://" + resp.Request.URL.Host
	for _, x := range []struct {
		origin, header, host string
		want                 int
	}{{origin, "1", "", 200}, {origin, "", "", 400}, {"https://example.org", "1", "", 403}, {origin, "1", "localhost", 403}, {"", "1", "", 403}} {
		r, _ := http.NewRequest("POST", origin+"/box/demo", nil)
		r.Header.Set("Origin", x.origin)
		r.Header.Set("X-Privacy-Box", x.header)
		if x.host != "" {
			r.Host = x.host
		}
		resp, e := c.Do(r)
		if e != nil {
			t.Fatal(e)
		}
		resp.Body.Close()
		if resp.StatusCode != x.want {
			t.Fatal(x, resp.StatusCode)
		}
	}
	// Mode switching works cleanly when idle
	r, _ := http.NewRequest("POST", origin+"/box/mode", strings.NewReader(`{"mode":"ro"}`))
	r.Header.Set("Origin", origin)
	r.Header.Set("X-Privacy-Box", "1")
	resp, e = c.Do(r)
	if e != nil || resp.StatusCode != 200 {
		t.Fatal("mode switch", resp, e)
	}
	resp.Body.Close()
	if a.Mode != "ro" {
		t.Fatal("expected ro, got", a.Mode)
	}
	// Update is blocked while already updating
	a.Lock()
	a.Updating = true
	a.Unlock()
	r2, _ := http.NewRequest("POST", origin+"/box/update", nil)
	r2.Header.Set("Origin", origin)
	r2.Header.Set("X-Privacy-Box", "1")
	resp2, e := c.Do(r2)
	if e != nil || resp2.StatusCode != 400 {
		t.Fatalf("expected 400 while updating, got %v %v", resp2, e)
	}
	resp2.Body.Close()
}

func TestOfficialActivity(t *testing.T) {
	a := &app{touched: time.Now().Add(-time.Hour)}
	if !a.expired(time.Now()) {
		t.Fatal("stale")
	}
	h := a.official(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a.expired(time.Now().Add(time.Hour)) {
			t.Fatal("active stream expired")
		}
	}))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil))
	if a.expired(time.Now()) || !a.expired(time.Now().Add(4*time.Minute)) {
		t.Fatal("timer")
	}
	// Active harness terminal also keeps bubble alive
	a.harnessActive = 1
	if a.expired(time.Now().Add(time.Hour)) {
		t.Fatal("active harness expired")
	}
	a.harnessActive = 0
	// Active updater also keeps launcher alive
	a.Updating = true
	if a.expired(time.Now().Add(time.Hour)) {
		t.Fatal("active updater expired")
	}
}

func makeTestCPIO(t *testing.T, path string, files map[string][]byte) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	bw := bufio.NewWriter(f)
	var ino uint32 = 1
	var total int64
	for name, content := range files {
		mode := uint32(cpioModeFile)
		if strings.HasPrefix(name, "bin/") {
			mode = cpioModeExec
		}
		n, err := writeCPIOEntry(bw, ino, mode, 12345, name, bytes.NewReader(content), int64(len(content)))
		if err != nil {
			t.Fatal(err)
		}
		total += n
		ino++
	}
	n, err := writeCPIOEntry(bw, ino, 0, 0, "TRAILER!!!", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	total += n
	if pad := (512 - (total % 512)) % 512; pad > 0 {
		_, _ = bw.Write(make([]byte, pad))
	}
	if err := bw.Flush(); err != nil {
		t.Fatal(err)
	}
}

func readTestCPIO(t *testing.T, path string) map[string][]byte {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	br := bufio.NewReader(f)
	out := make(map[string][]byte)
	var hdr [110]byte
	for {
		if _, err := io.ReadFull(br, hdr[:]); err != nil {
			t.Fatal(err)
		}
		if string(hdr[:6]) != "070701" {
			t.Fatalf("bad magic %q", hdr[:6])
		}
		fsize, _ := parseHex32(hdr[54:62])
		nsize, _ := parseHex32(hdr[94:102])
		nb := make([]byte, nsize)
		if _, err := io.ReadFull(br, nb); err != nil {
			t.Fatal(err)
		}
		if p := pad4(int64(110 + nsize)); p > 0 {
			_, _ = io.CopyN(io.Discard, br, p)
		}
		name := strings.TrimRight(string(nb), "\x00")
		if name == "TRAILER!!!" {
			break
		}
		body := make([]byte, fsize)
		if _, err := io.ReadFull(br, body); err != nil {
			t.Fatal(err)
		}
		if p := pad4(int64(fsize)); p > 0 {
			_, _ = io.CopyN(io.Discard, br, p)
		}
		out[name] = body
	}
	return out
}

func makeFakeTarGz(t *testing.T, elfBody []byte) ([]byte, string) {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: "opencode", Mode: 0o755, Size: int64(len(elfBody)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(elfBody); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(buf.Bytes())
	return buf.Bytes(), hex.EncodeToString(sum[:])
}

func TestUpdaterAndSHA256Verification(t *testing.T) {
	rtDir := t.TempDir()
	guestPath := filepath.Join(rtDir, "guest.cpio")
	makeTestCPIO(t, guestPath, map[string][]byte{
		"init":            []byte("#!/bin/sh\n"),
		"bin/opencode":    []byte("\x7fELF-old-2.6.6"),
		"etc/models.json": []byte(`{"old":{}}`),
	})
	if err := writeInstalledOpencodeVersion(rtDir, "2.6.6"); err != nil {
		t.Fatal(err)
	}

	newELF := append([]byte{0x7f, 'E', 'L', 'F'}, bytes.Repeat([]byte("A"), 4096)...)
	tarBytes, tarSum := makeFakeTarGz(t, newELF)

	providers := make(map[string]map[string]any)
	for i := 0; i < 65; i++ {
		providers[fmt.Sprintf("prov-%d", i)] = map[string]any{"id": fmt.Sprintf("prov-%d", i)}
	}
	providers["kilo"] = map[string]any{"id": "kilo", "name": "Kilo Gateway"}
	modelsBytes, _ := json.Marshal(providers)

	corruptSum := false
	tarHits := 0
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/latest":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tag_name": "v2.6.7",
				"assets": []map[string]any{
					{"name": "SHA256SUMS", "browser_download_url": srv.URL + "/SHA256SUMS", "size": 100},
					{"name": "opencode-linux-x64-baseline.tar.gz", "browser_download_url": srv.URL + "/opencode.tar.gz", "size": len(tarBytes)},
				},
			})
		case "/SHA256SUMS":
			sum := tarSum
			if corruptSum {
				sum = strings.Repeat("0", 64)
			}
			fmt.Fprintf(w, "%s  opencode-linux-x64-baseline.tar.gz\n", sum)
		case "/opencode.tar.gz":
			tarHits++
			_, _ = w.Write(tarBytes)
		case "/models.json":
			_, _ = w.Write(modelsBytes)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	oldRel, oldMod, oldHTTPS, oldMinBin := releaseAPIURL, modelsAPIURL, requireHTTPSDownload, minOpencodeBinaryLen
	defer func() {
		releaseAPIURL, modelsAPIURL, requireHTTPSDownload, minOpencodeBinaryLen = oldRel, oldMod, oldHTTPS, oldMinBin
	}()
	releaseAPIURL = srv.URL + "/latest"
	modelsAPIURL = srv.URL + "/models.json"
	requireHTTPSDownload = false
	minOpencodeBinaryLen = 1024

	// 1. Bad SHA256 must fail cleanly WITHOUT modifying guest.cpio or opencode-version.txt
	corruptSum = true
	if _, err := updateOpenCode(context.Background(), rtDir, func(string) {}); err == nil {
		t.Fatal("expected checksum mismatch error")
	}
	if readInstalledOpencodeVersion(rtDir) != "2.6.6" {
		t.Fatal("version changed after bad checksum")
	}
	if got := readTestCPIO(t, guestPath)["bin/opencode"]; !bytes.Equal(got, []byte("\x7fELF-old-2.6.6")) {
		t.Fatal("guest.cpio modified after bad checksum")
	}

	// 2. Valid update from 2.6.6 -> 2.6.7 replaces bin/opencode & etc/models.json while preserving init
	corruptSum = false
	res, err := updateOpenCode(context.Background(), rtDir, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	if !res.BinaryUpdated || res.NewVersion != "2.6.7" || res.ProvidersCount != 66 {
		t.Fatalf("unexpected update result: %+v", res)
	}
	if readInstalledOpencodeVersion(rtDir) != "2.6.7" {
		t.Fatal("version not updated")
	}
	entries := readTestCPIO(t, guestPath)
	if !bytes.Equal(entries["init"], []byte("#!/bin/sh\n")) {
		t.Fatal("init corrupted")
	}
	if !bytes.Equal(entries["bin/opencode"], newELF) {
		t.Fatal("opencode binary not updated in CPIO")
	}
	if !bytes.Contains(entries["etc/models.json"], []byte(`"kilo"`)) {
		t.Fatal("kilo missing in updated models.json")
	}

	// 3. Second run when already 2.6.7 skips binary download and refreshes models.json only
	hitsBefore := tarHits
	res2, err := updateOpenCode(context.Background(), rtDir, func(string) {})
	if err != nil {
		t.Fatal(err)
	}
	if res2.BinaryUpdated || tarHits != hitsBefore {
		t.Fatalf("expected binary download skipped when already latest: res2=%+v tarHits=%d->%d", res2, hitsBefore, tarHits)
	}

	// 4. Transactional atomicity: if opencode-version.txt.tmp is blocked (directory collision),
	// update fails cleanly in Portuguese AND guest.cpio remains bit-for-bit unchanged.
	beforeBytes, err := os.ReadFile(guestPath)
	if err != nil {
		t.Fatal(err)
	}
	beforeHash := sha256.Sum256(beforeBytes)
	verTmpDir := filepath.Join(rtDir, "opencode-version.txt.tmp")
	if err := os.Mkdir(verTmpDir, 0o700); err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(verTmpDir)
	if _, err := updateOpenCode(context.Background(), rtDir, func(string) {}); err == nil {
		t.Fatal("expected error when opencode-version.txt.tmp is a directory")
	}
	afterBytes, err := os.ReadFile(guestPath)
	if err != nil {
		t.Fatal(err)
	}
	if sha256.Sum256(afterBytes) != beforeHash {
		t.Fatal("guest.cpio hash changed when version marker staging failed")
	}
}

func TestFilterWholeWordPortugueseAndProtectedRoots(t *testing.T) {
	// Ordinary Portuguese & dev names that contain substrings "senha"/"secret"/"token" (including accented forms!) MUST pass!
	base := t.TempDir()
	allowedFiles := []string{
		"Resenha do livro.docx",
		"desenhar.py",
		"desenhando.png",
		"Secretaria de Saúde.csv",
		"secretário.xlsx",
		"Secretária.docx",
		"Credenciamento 2026.docx",
		"Credenciados.xlsx",
		"tokenizer.py",
	}
	blockedFiles := []string{
		"minha-senha.txt",
		"minhasenha.txt",
		"minhassenhas.txt",
		"wifisenha.txt",
		"MINHASENHA.txt",
		"resenha_minhasenha.txt",
		"senha123.txt",
		"senhas2024.xlsx",
		"MinhasSenhas.txt",
		"SenhasBanco.xlsx",
		"senhawifi.txt",
		"mysecrets.yaml",
		"accessToken.txt",
		"token2.txt",
		"auth.json.bak",
		"id_rsa_backup",
		"id_rsa.old",
		"id_rsa.txt",
		"id_rsa.pub",
		"id_ed25519.pub",
		"credenciais.txt",
		"credencial.pdf",
	}
	for _, dirName := range []string{"Resenhas", "Secretaria", "Secretário", "Credenciamento", "opencode"} {
		d := filepath.Join(base, dirName)
		if err := os.Mkdir(d, 0o700); err != nil {
			t.Fatal(err)
		}
		for _, fn := range allowedFiles {
			if err := os.WriteFile(filepath.Join(d, fn), []byte("ok"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		for _, fn := range blockedFiles {
			if err := os.WriteFile(filepath.Join(d, fn), []byte("secret"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		sel, err := inspect(d)
		if err != nil {
			t.Fatalf("dir %q should be allowed, got err=%v", dirName, err)
		}
		if len(sel.items) != len(allowedFiles) || sel.skipped != len(blockedFiles) {
			t.Fatalf("dir %q unexpected selection: items=%d (want %d) skipped=%d (want %d) names=%v", dirName, len(sel.items), len(allowedFiles), sel.skipped, len(blockedFiles), sel.skippedNames)
		}
		for _, it := range sel.items {
			for _, bf := range blockedFiles {
				if it.rel == bf {
					t.Fatalf("dir %q leaked sensitive file %q into selection", dirName, bf)
				}
			}
		}
	}
	// Secret-named root directories and protected system directories must be rejected
	for _, badDir := range []string{"MinhasSenhas", "SenhasBanco", "Credenciais"} {
		d := filepath.Join(base, badDir)
		if err := os.Mkdir(d, 0o700); err != nil {
			t.Fatal(err)
		}
		if _, err := inspect(d); err == nil {
			t.Fatalf("expected secret dir %q to be rejected", badDir)
		}
	}
	for _, sysDir := range []string{"/", "/etc", "/home", "/usr"} {
		if _, err := inspect(sysDir); err == nil {
			t.Fatalf("expected system dir %q to be rejected", sysDir)
		}
	}
}

func TestReadOnlyChatHandlerBlocksShellAndPTY(t *testing.T) {
	dummyVM := &vm{tr: &http.Transport{}, pwd: "test"}
	h := chatHandler(dummyVM, false)
	blocked := []string{
		"/api/shell",
		"/api//shell",
		"/api/foo/../shell",
		"/api/shell/123/output",
		"/api/session/ses_123/shell",
		"/api/session/ses_123//shell",
		"/api/session/ses_123/shell/output",
		"/api/pty",
		"/api//pty",
		"/api/pty/1/connect",
		"/api/experimental/session/s1/terminal",
		"/api/experimental/persistent-pty/p1/connect",
	}
	for _, p := range blocked {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest("POST", p, strings.NewReader("{}"))
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403 for read-only %s, got %d", p, rec.Code)
		}
	}
}

func TestRecoverGuestBackupRestoresMissingCPIO(t *testing.T) {
	rtDir := t.TempDir()
	bakPath := filepath.Join(rtDir, "guest.cpio.bak")
	guestPath := filepath.Join(rtDir, "guest.cpio")
	if err := os.WriteFile(bakPath, []byte("070701backup"), 0o600); err != nil {
		t.Fatal(err)
	}
	recoverGuestBackup(rtDir)
	got, err := os.ReadFile(guestPath)
	if err != nil {
		t.Fatalf("expected guest.cpio restored from backup: %v", err)
	}
	if string(got) != "070701backup" {
		t.Fatalf("unexpected restored content: %q", got)
	}
	if _, err := os.Stat(bakPath); !os.IsNotExist(err) {
		t.Fatalf("expected backup removed after recovery")
	}
}

func TestReadHeaderLimitedAllowsLargeBody(t *testing.T) {
	a, b := net.Pipe()
	defer a.Close()
	defer b.Close()
	body := bytes.Repeat([]byte("A"), 65536)
	go func() {
		fmt.Fprintf(a, "POST http://example.com/echo HTTP/1.1\r\nHost: example.com\r\nContent-Length: %d\r\n\r\n", len(body))
		_, _ = a.Write(body)
		a.Close()
	}()
	hdr, err := readHeaderLimited(b, 32768)
	if err != nil {
		t.Fatal(err)
	}
	br := bufio.NewReader(io.MultiReader(bytes.NewReader(hdr), io.LimitReader(b, 16<<20)))
	req, err := http.ReadRequest(br)
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(req.Body)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(body) {
		t.Fatalf("expected %d body bytes, got %d", len(body), len(got))
	}
}
