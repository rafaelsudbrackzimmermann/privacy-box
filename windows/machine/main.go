package main

import (
	"archive/tar"
	"compress/flate"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"github.com/hashicorp/yamux"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"privacybox/wire"
	"syscall"
	"time"
	"unsafe"
)

func bridge(a, b net.Conn) {
	defer a.Close()
	defer b.Close()
	done := make(chan bool, 2)
	cp := func(x, y net.Conn) { io.Copy(x, y); done <- true }
	go cp(a, b)
	go cp(b, a)
	<-done
}

func randomWorkspace() string {
	var b [4]byte
	rand.Read(b[:])
	// Random subpath per session prevents colliding on the banned /workspace x-opencode-project hash.
	return "/workspace/p" + hex.EncodeToString(b[:])
}

func unpack(src io.Reader, ws string, writable bool) error {
	dirMode := os.FileMode(0555)
	fileMode := os.FileMode(0444)
	if writable {
		dirMode = 0755
		fileMode = 0644
	}
	if err := os.MkdirAll(ws, 0755); err != nil {
		return err
	}
	t := tar.NewReader(src)
	for {
		h, e := t.Next()
		if e == io.EOF {
			break
		}
		if e != nil {
			return e
		}
		if !filepath.IsLocal(h.Name) || h.Typeflag != tar.TypeReg {
			return fmt.Errorf("invalid")
		}
		p := filepath.Join(ws, h.Name)
		if e = os.MkdirAll(filepath.Dir(p), 0755); e != nil {
			return e
		}
		f, e := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, fileMode)
		if e != nil {
			return e
		}
		_, e = io.CopyN(f, t, h.Size)
		ce := f.Close()
		if e != nil {
			return e
		}
		if ce != nil {
			return ce
		}
		if writable {
			_ = os.Chown(p, 1000, 1000)
		}
	}
	if writable {
		_ = filepath.Walk(ws, func(p string, info os.FileInfo, err error) error {
			if err == nil {
				_ = os.Chown(p, 1000, 1000)
			}
			return nil
		})
	} else {
		_ = os.Chmod(ws, dirMode)
	}
	return nil
}

const (
	tiocgptn   = 0x80045430
	tiocsptlck = 0x40045431
	tiocswinsz = 0x5414
)

type winsize struct {
	row, col, xpixel, ypixel uint16
}

func openPTY(cols, rows uint16) (*os.File, *os.File, error) {
	ptmx, err := os.OpenFile("/dev/ptmx", os.O_RDWR, 0)
	if err != nil {
		return nil, nil, err
	}
	var lock int32
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, ptmx.Fd(), tiocsptlck, uintptr(unsafe.Pointer(&lock))); errno != 0 {
		ptmx.Close()
		return nil, nil, errno
	}
	var n uint32
	if _, _, errno := syscall.Syscall(syscall.SYS_IOCTL, ptmx.Fd(), tiocgptn, uintptr(unsafe.Pointer(&n))); errno != 0 {
		ptmx.Close()
		return nil, nil, errno
	}
	slaveName := fmt.Sprintf("/dev/pts/%d", n)
	_ = os.Chown(slaveName, 1000, 1000)
	_ = os.Chmod(slaveName, 0600)
	slave, err := os.OpenFile(slaveName, os.O_RDWR|syscall.O_NOCTTY, 0)
	if err != nil {
		ptmx.Close()
		return nil, nil, err
	}
	if cols > 0 && rows > 0 {
		ws := winsize{row: rows, col: cols}
		_, _, _ = syscall.Syscall(syscall.SYS_IOCTL, ptmx.Fd(), tiocswinsz, uintptr(unsafe.Pointer(&ws)))
	}
	return ptmx, slave, nil
}

func serveHarness(stream net.Conn, ws, pwd string, env []string) {
	defer stream.Close()
	var hdr [4]byte
	if _, err := io.ReadFull(stream, hdr[:]); err != nil {
		return
	}
	cols := binary.BigEndian.Uint16(hdr[0:2])
	rows := binary.BigEndian.Uint16(hdr[2:4])
	if cols == 0 {
		cols = 120
	}
	if rows == 0 {
		rows = 35
	}
	ptmx, slave, err := openPTY(cols, rows)
	if err != nil {
		_, _ = stream.Write([]byte("Erro ao abrir PTY: " + err.Error() + "\r\n"))
		return
	}
	defer ptmx.Close()

	_, _ = stream.Write([]byte("Iniciando OpenCode Harness dentro da bolha (" + ws + ")...\r\nAguarde alguns segundos...\r\n"))

	cmd := exec.Command("/bin/opencode", "--server", "http://127.0.0.1:4096", ws)
	cmd.Dir = ws
	cmd.Env = append(append([]string(nil), env...), "OPENCODE_PASSWORD="+pwd, "PWD="+ws, "TERM=xterm-256color", "COLORTERM=truecolor")
	cmd.Stdin = slave
	cmd.Stdout = slave
	cmd.Stderr = slave
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Credential: &syscall.Credential{Uid: 1000, Gid: 1000, Groups: []uint32{}},
		Setsid:     true,
		Setctty:    true,
		Ctty:       0,
	}
	if err := cmd.Start(); err != nil {
		slave.Close()
		_, _ = stream.Write([]byte("Erro ao iniciar OpenCode Harness: " + err.Error() + "\r\n"))
		return
	}
	slave.Close()

	done := make(chan struct{}, 2)
	go func() {
		_, _ = io.Copy(stream, ptmx)
		done <- struct{}{}
	}()
	go func() {
		var tag [1]byte
		var sz [2]byte
		var rsz [4]byte
		buf := make([]byte, 4096)
		for {
			if _, err := io.ReadFull(stream, tag[:]); err != nil {
				break
			}
			switch tag[0] {
			case 0x00:
				if _, err := io.ReadFull(stream, sz[:]); err != nil {
					goto end
				}
				n := int(binary.BigEndian.Uint16(sz[:]))
				if n > len(buf) {
					buf = make([]byte, n)
				}
				if _, err := io.ReadFull(stream, buf[:n]); err != nil {
					goto end
				}
				if _, err := ptmx.Write(buf[:n]); err != nil {
					goto end
				}
			case 0x01:
				if _, err := io.ReadFull(stream, rsz[:]); err != nil {
					goto end
				}
				c := binary.BigEndian.Uint16(rsz[0:2])
				r := binary.BigEndian.Uint16(rsz[2:4])
				if c > 0 && r > 0 {
					w := winsize{row: r, col: c}
					_, _, _ = syscall.Syscall(syscall.SYS_IOCTL, ptmx.Fd(), tiocswinsz, uintptr(unsafe.Pointer(&w)))
				}
			default:
				goto end
			}
		}
	end:
		done <- struct{}{}
	}()

	go func() {
		_ = cmd.Wait()
		_ = ptmx.Close()
	}()

	<-done
	if cmd.Process != nil {
		_ = cmd.Process.Kill()
	}
}

func startForwarder(addr string, tag byte, s *yamux.Session) error {
	ln, err := net.Listen("tcp4", addr)
	if err != nil {
		return err
	}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				p, err := s.Open()
				if err != nil {
					conn.Close()
					return
				}
				if _, err := p.Write([]byte{tag}); err != nil {
					p.Close()
					conn.Close()
					return
				}
				bridge(conn, p)
			}(c)
		}
	}()
	return nil
}

func main() {
	var port *os.File
	for i := 0; i < 60; i++ {
		paths, _ := filepath.Glob("/dev/vport*")
		if len(paths) == 1 {
			port, _ = os.OpenFile(paths[0], os.O_RDWR, 0)
			if port != nil {
				break
			}
		}
		time.Sleep(150 * time.Millisecond)
	}
	if port == nil {
		fmt.Println("no virtio port")
		return
	}
	port.Write([]byte("PBX1"))
	cfg := yamux.DefaultConfig()
	cfg.EnableKeepAlive = false
	cfg.LogOutput = io.Discard
	cfg.ConnectionWriteTimeout = time.Minute
	s, e := yamux.Server(wire.Unescape(port), cfg)
	if e != nil {
		return
	}
	init, e := s.Accept()
	if e != nil {
		return
	}
	var hdr [2]byte
	if _, e = io.ReadFull(init, hdr[:]); e != nil || hdr[0] != 'I' || (hdr[1] != 'F' && hdr[1] != 'R') {
		fmt.Println("bad init header")
		return
	}
	writable := hdr[1] == 'F'
	ws := randomWorkspace()
	if unpack(flate.NewReader(init), ws, writable) != nil {
		fmt.Println("import failed")
		return
	}
	// Public HTTP/HTTPS proxy on 127.0.0.1:8080 (tunneled to host public-only proxy)
	if startForwarder("127.0.0.1:8080", 'P', s) != nil {
		fmt.Println("proxy bind failed")
		return
	}
	// Direct SNI TLS fallback on 127.0.0.2:443 (opencode.ai / models.opencode.ai)
	if startForwarder("127.0.0.2:443", 'S', s) != nil {
		fmt.Println("sni bind failed")
		return
	}

	cfgPath := "/etc/opencode-free.jsonc"
	if !writable {
		cfgPath = "/etc/opencode-ro.jsonc"
	}
	proxyURL := "http://127.0.0.1:8080"
	noProxy := "127.0.0.1,localhost"
	baseEnv := append(os.Environ(),
		"OPENCODE_CONFIG="+cfgPath,
		"HTTP_PROXY="+proxyURL,
		"HTTPS_PROXY="+proxyURL,
		"http_proxy="+proxyURL,
		"https_proxy="+proxyURL,
		"NO_PROXY="+noProxy,
		"no_proxy="+noProxy,
	)

	var secret [32]byte
	rand.Read(secret[:])
	pwd := hex.EncodeToString(secret[:])
	cmd := exec.Command("/bin/opencode", "serve", "--hostname", "127.0.0.1", "--port", "4096")
	cmd.Dir = ws
	cmd.Env = append(append([]string(nil), baseEnv...), "OPENCODE_PASSWORD="+pwd, "PWD="+ws)
	cmd.SysProcAttr = &syscall.SysProcAttr{Credential: &syscall.Credential{Uid: 1000, Gid: 1000, Groups: []uint32{}}}
	if cmd.Start() != nil {
		fmt.Println("start failed")
		return
	}
	go func() { cmd.Wait(); fmt.Println("server exit"); s.Close(); os.Exit(1) }()
	init.Write([]byte(pwd))
	init.Close()

	for {
		p, e := s.Accept()
		if e != nil {
			return
		}
		go func(stream net.Conn) {
			var k [1]byte
			if _, e := io.ReadFull(stream, k[:]); e != nil {
				stream.Close()
				return
			}
			switch k[0] {
			case 'W':
				c, e := net.DialTimeout("tcp4", "127.0.0.1:4096", time.Second)
				if e == nil {
					bridge(stream, c)
				} else {
					stream.Close()
				}
			case 'T':
				serveHarness(stream, ws, pwd, baseEnv)
			default:
				stream.Close()
			}
		}(p)
	}
}
