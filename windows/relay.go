package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"time"
)

func dbg(format string, args ...any) {
	if os.Getenv("BOX_DEBUG") == "1" {
		fmt.Fprintf(os.Stderr, "[egress] "+format+"\n", args...)
	}
}

const provider = "opencode.ai"

var directHosts = map[string]bool{
	"opencode.ai":        true,
	"models.opencode.ai": true,
}

type hello struct {
	net.Conn
	buf bytes.Buffer
}

func (h *hello) Write(p []byte) (int, error) { return len(p), nil }
func (h *hello) Read(p []byte) (int, error) {
	if h.buf.Len() > 65536 {
		return 0, io.ErrUnexpectedEOF
	}
	n, e := h.Conn.Read(p)
	h.buf.Write(p[:n])
	return n, e
}

func readHelloHost(ctx context.Context, c net.Conn) (string, []byte) {
	h := &hello{Conn: c}
	var host string
	t := tls.Server(h, &tls.Config{GetConfigForClient: func(ch *tls.ClientHelloInfo) (*tls.Config, error) {
		if directHosts[strings.ToLower(ch.ServerName)] {
			host = strings.ToLower(ch.ServerName)
		}
		return nil, errors.New("inspected")
	}})
	_ = t.HandshakeContext(ctx)
	if host != "" {
		return host, h.buf.Bytes()
	}
	return "", nil
}

func readHello(ctx context.Context, c net.Conn) []byte {
	_, b := readHelloHost(ctx, c)
	return b
}

func public(ip net.IP) bool {
	a := ip.To4()
	return a != nil && a.IsGlobalUnicast() && !a.IsPrivate() && a[0] != 0 && !(a[0] == 100 && a[1] >= 64 && a[1] < 128) && !(a[0] == 198 && (a[1] == 18 || a[1] == 19)) && a[0] < 224
}

func dialPublic(ctx context.Context, host, port string) (net.Conn, error) {
	if port != "80" && port != "443" {
		return nil, errors.New("porta bloqueada")
	}
	host = strings.TrimSpace(host)
	if host == "" || strings.ContainsAny(host, "[] \t\r\n") || strings.Contains(host, ":") {
		return nil, errors.New("destino inválido")
	}
	var ips []net.IP
	if ip := net.ParseIP(host); ip != nil {
		if !public(ip) {
			return nil, errors.New("IP privado bloqueado")
		}
		ips = []net.IP{ip.To4()}
	} else {
		resolved, err := net.DefaultResolver.LookupIP(ctx, "ip4", host)
		if err != nil || len(resolved) == 0 {
			return nil, errors.New("DNS indisponível")
		}
		for _, ip := range resolved {
			if !public(ip) {
				return nil, errors.New("DNS privado bloqueado")
			}
			ips = append(ips, ip.To4())
		}
	}
	for _, ip := range ips {
		peer, err := (&net.Dialer{Timeout: 15 * time.Second}).DialContext(ctx, "tcp4", net.JoinHostPort(ip.String(), port))
		if err == nil {
			return peer, nil
		}
	}
	return nil, errors.New("conexão falhou")
}

func spliceCtx(ctx context.Context, a, b net.Conn) {
	done := make(chan bool, 2)
	cp := func(dst, src net.Conn) {
		_, _ = io.Copy(dst, src)
		done <- true
	}
	go cp(a, b)
	go cp(b, a)
	select {
	case <-ctx.Done():
	case <-done:
	}
}

func relay(ctx context.Context, c net.Conn) {
	defer c.Close()
	c.SetDeadline(time.Now().Add(30 * time.Second))
	host, data := readHelloHost(ctx, c)
	if host == "" || len(data) == 0 {
		dbg("SNI rejected")
		return
	}
	peer, err := dialPublic(ctx, host, "443")
	if err != nil {
		dbg("SNI dial failed host=%s err=%v", host, err)
		return
	}
	dbg("SNI OK %s", host)
	defer peer.Close()
	c.SetDeadline(time.Time{})
	if _, err = peer.Write(data); err != nil {
		return
	}
	spliceCtx(ctx, c, peer)
}

// readHeaderLimited reads HTTP request headers up to maxHdr bytes while leaving the
// request body readable directly from c (capped separately for plain HTTP POSTs).
func readHeaderLimited(c net.Conn, maxHdr int) ([]byte, error) {
	var buf bytes.Buffer
	tmp := make([]byte, 1024)
	for buf.Len() < maxHdr {
		want := len(tmp)
		if rem := maxHdr - buf.Len(); rem < want {
			want = rem
		}
		n, err := c.Read(tmp[:want])
		if n > 0 {
			buf.Write(tmp[:n])
			if bytes.Contains(buf.Bytes(), []byte("\r\n\r\n")) {
				return buf.Bytes(), nil
			}
		}
		if err != nil {
			return nil, err
		}
	}
	return nil, fmt.Errorf("cabeçalho HTTP excede %d bytes", maxHdr)
}

// Public-only HTTP/HTTPS proxy (ports 80/443). Blocks localhost, LAN, CGNAT, metadata and IPv6.
func proxyRelay(ctx context.Context, c net.Conn) {
	defer c.Close()
	c.SetDeadline(time.Now().Add(30 * time.Second))
	headBytes, err := readHeaderLimited(c, 32768)
	if err != nil {
		return
	}
	const maxPlainHTTPBody = 16 << 20
	br := bufio.NewReader(io.MultiReader(bytes.NewReader(headBytes), io.LimitReader(c, maxPlainHTTPBody)))
	req, err := http.ReadRequest(br)
	if err != nil {
		return
	}
	if req.Method == http.MethodConnect {
		host, port, err := net.SplitHostPort(req.Host)
		if err != nil {
			dbg("CONNECT bad host=%q err=%v", req.Host, err)
			_, _ = io.WriteString(c, "HTTP/1.1 400 Bad Request\r\nConnection: close\r\n\r\n")
			return
		}
		peer, err := dialPublic(ctx, host, port)
		if err != nil {
			dbg("CONNECT BLOCKED %s:%s err=%v", host, port, err)
			_, _ = io.WriteString(c, "HTTP/1.1 403 Forbidden\r\nConnection: close\r\n\r\n")
			return
		}
		dbg("CONNECT OK %s:%s", host, port)
		defer peer.Close()
		c.SetDeadline(time.Time{})
		if _, err = io.WriteString(c, "HTTP/1.1 200 Connection Established\r\n\r\n"); err != nil {
			return
		}
		if br.Buffered() > 0 {
			rest, _ := io.ReadAll(io.LimitReader(br, int64(br.Buffered())))
			if len(rest) > 0 {
				if _, err = peer.Write(rest); err != nil {
					return
				}
			}
		}
		spliceCtx(ctx, c, peer)
		return
	}
	if !strings.EqualFold(req.URL.Scheme, "http") || req.URL.Hostname() == "" {
		_, _ = io.WriteString(c, "HTTP/1.1 403 Forbidden\r\nConnection: close\r\n\r\n")
		return
	}
	host := req.URL.Hostname()
	port := req.URL.Port()
	if port == "" {
		port = "80"
	}
	peer, err := dialPublic(ctx, host, port)
	if err != nil {
		_, _ = io.WriteString(c, "HTTP/1.1 403 Forbidden\r\nConnection: close\r\n\r\n")
		return
	}
	defer peer.Close()
	c.SetDeadline(time.Time{})
	req.RequestURI = ""
	req.URL.Scheme = ""
	req.URL.Host = ""
	req.Header.Del("Proxy-Connection")
	req.Header.Set("Connection", "close")
	if req.Host == "" {
		req.Host = host
	}
	if err = req.Write(peer); err != nil {
		return
	}
	_, _ = io.Copy(c, peer)
}

func dispatchEgress(ctx context.Context, c net.Conn) {
	var tag [1]byte
	c.SetReadDeadline(time.Now().Add(10 * time.Second))
	if _, err := io.ReadFull(c, tag[:]); err != nil {
		c.Close()
		return
	}
	c.SetReadDeadline(time.Time{})
	switch tag[0] {
	case 'P':
		proxyRelay(ctx, c)
	case 'S':
		relay(ctx, c)
	default:
		c.Close()
	}
}
