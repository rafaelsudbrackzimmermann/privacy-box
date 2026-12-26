package main

import (
	"compress/flate"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/hashicorp/yamux"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"privacybox/wire"
	"strings"
	"time"
)

type runner struct {
	in    io.WriteCloser
	out   io.ReadCloser
	wait  func() error
	close func() error
}

func (r *runner) Write(b []byte) (int, error) { return (wire.Escape{Writer: r.in}).Write(b) }
func (r *runner) Read(b []byte) (int, error)  { return r.out.Read(b) }
func (r *runner) Close() error                { r.in.Close(); return r.out.Close() }

type vm struct {
	tr      *http.Transport
	mux     *yamux.Session
	pwd     string
	version string
}

func (v *vm) request(ctx context.Context, method, path, body string) (int, []byte, error) {
	req, e := http.NewRequestWithContext(ctx, method, "http://127.0.0.1:4096"+path, strings.NewReader(body))
	if e != nil {
		return 0, nil, e
	}
	req.SetBasicAuth("opencode", v.pwd)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, e := v.tr.RoundTrip(req)
	if e != nil {
		return 0, nil, e
	}
	defer resp.Body.Close()
	data, e := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	return resp.StatusCode, data, e
}

func (v *vm) openHarnessStream(cols, rows uint16) (net.Conn, error) {
	if v == nil || v.mux == nil {
		return nil, errors.New("sessão inativa")
	}
	stream, err := v.mux.Open()
	if err != nil {
		return nil, err
	}
	var hdr [5]byte
	hdr[0] = 'T'
	binary.BigEndian.PutUint16(hdr[1:3], cols)
	binary.BigEndian.PutUint16(hdr[3:5], rows)
	if _, err := stream.Write(hdr[:]); err != nil {
		stream.Close()
		return nil, err
	}
	return stream, nil
}

func run(parent context.Context, sel *selection, writable bool, progress func(string), ready func(context.Context, *vm) error) error {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	timer := time.AfterFunc(6*time.Minute, cancel)
	defer timer.Stop()
	exe, e := os.Executable()
	if e != nil {
		return e
	}
	dir := filepath.Join(filepath.Dir(exe), "runtime")
	recoverGuestBackup(dir)
	progress("Preparando o ambiente isolado")
	p, e := launch(ctx, dir, args)
	if e != nil {
		return fmt.Errorf("iniciar: %w", e)
	}
	done := make(chan error, 1)
	go func() { done <- p.wait(); cancel() }()
	defer func() { cancel(); p.close(); p.Close(); <-done }()
	go func() { <-ctx.Done(); p.close() }()
	progress("Iniciando o Linux por emulação")
	var sig [4]byte
	if _, e = io.ReadFull(p, sig[:]); e != nil || string(sig[:]) != "PBX1" {
		return errors.New("O Linux não iniciou. Confira se o pacote foi extraído por inteiro.")
	}
	cfg := yamux.DefaultConfig()
	cfg.LogOutput = io.Discard
	cfg.EnableKeepAlive = false
	cfg.ConnectionWriteTimeout = time.Minute
	mux, e := yamux.Client(p, cfg)
	if e != nil {
		return e
	}
	defer mux.Close()
	init, e := mux.Open()
	if e != nil {
		return e
	}
	defer init.Close()
	progress("Copiando os arquivos para a memória")
	modeByte := byte('F')
	if !writable {
		modeByte = 'R'
	}
	if _, e = init.Write([]byte{'I', modeByte}); e != nil {
		return e
	}
	compress, _ := flate.NewWriter(init, flate.BestSpeed)
	if e = sel.write(compress); e == nil {
		e = compress.Close()
	}
	if e != nil {
		return errors.New("Cópia interrompida. Confira se os arquivos mudaram ou selecione uma pasta menor.")
	}
	key := make([]byte, 64)
	if _, e = io.ReadFull(init, key); e != nil {
		return errors.New("A cópia não coube ou o serviço não iniciou. Tente a demonstração.")
	}
	init.Close()
	go func() {
		for {
			c, e := mux.Accept()
			if e != nil {
				return
			}
			go dispatchEgress(ctx, c)
		}
	}()
	v := &vm{pwd: string(key), mux: mux, tr: &http.Transport{DialContext: func(c context.Context, network, address string) (net.Conn, error) {
		stream, e := mux.Open()
		if e != nil {
			return nil, e
		}
		if _, e = stream.Write([]byte("W")); e != nil {
			stream.Close()
			return nil, e
		}
		return stream, nil
	}, MaxIdleConnsPerHost: 32}}
	defer v.tr.CloseIdleConnections()
	progress("Aguardando o OpenCode")
	for ctx.Err() == nil {
		probe, stop := context.WithTimeout(ctx, 8*time.Second)
		status, b, _ := v.request(probe, "GET", "/api/info", "")
		stop()
		var info struct{ Version string }
		if status == 200 && json.Unmarshal(b, &info) == nil && strings.TrimSpace(info.Version) != "" {
			v.version = strings.TrimSpace(info.Version)
			timer.Stop()
			return ready(ctx, v)
		}
		select {
		case <-ctx.Done():
		case <-time.After(time.Second):
		}
	}
	return errors.New("O OpenCode não respondeu. Encerre e tente de novo.")
}
