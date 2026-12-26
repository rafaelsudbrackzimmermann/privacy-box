package sandbox

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"time"
)

func TestChild(dir, addr string) int {
	b, e := os.ReadFile("inside")
	if e != nil || string(b) != "PB" {
		return 2
	}
	_, e = os.ReadFile(filepath.Join(dir, "outside"))
	if !errors.Is(e, os.ErrPermission) {
		return 3
	}
	f, e := os.OpenFile("inside", os.O_WRONLY, 0)
	if e == nil {
		f.Close()
		return 4
	}
	if !errors.Is(e, os.ErrPermission) {
		return 5
	}
	c, e := net.DialTimeout("tcp4", addr, 2*time.Second)
	if e == nil {
		c.Close()
		return 6
	}
	return 0
}
func Diagnostic() error {
	d, e := os.MkdirTemp("", "BoxCheck")
	if e != nil {
		return e
	}
	defer os.RemoveAll(d)
	if e = os.WriteFile(filepath.Join(d, "outside"), []byte("sentinel"), 0600); e != nil {
		return e
	}
	src := filepath.Join(d, "src")
	if e = os.Mkdir(src, 0700); e != nil {
		return e
	}
	if e = os.WriteFile(filepath.Join(src, "inside"), []byte("PB"), 0600); e != nil {
		return e
	}
	exe, e := os.Executable()
	if e != nil {
		return e
	}
	f, e := os.Open(exe)
	if e != nil {
		return e
	}
	defer f.Close()
	dst, e := os.Create(filepath.Join(src, "qemu-system-x86_64.exe"))
	if e != nil {
		return e
	}
	_, e = io.Copy(dst, f)
	dst.Close()
	if e != nil {
		return e
	}
	l, e := net.Listen("tcp4", "127.0.0.1:0")
	if e != nil {
		return e
	}
	defer l.Close()
	p, e := start(context.Background(), src, []string{"--probe", d, l.Addr().String()}, true)
	if e != nil {
		return e
	}
	defer p.Close()
	defer p.In.Close()
	defer p.Out.Close()
	t := time.AfterFunc(60*time.Second, func() { p.Close() })
	defer t.Stop()
	if e = p.Wait(); e != nil {
		return fmt.Errorf("probe: %w", e)
	}
	return nil
}
