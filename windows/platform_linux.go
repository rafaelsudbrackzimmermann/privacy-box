//go:build linux

package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

const lab = true

func single(f *os.File, i os.FileInfo) bool { return i.Sys().(*syscall.Stat_t).Nlink == 1 }
func special(i os.FileInfo) bool            { return i.Mode()&os.ModeSymlink != 0 }
func specialDir(i os.FileInfo) bool         { return special(i) }
func pick() (string, error)                 { return os.Getenv("BOX_LAB_FOLDER"), nil }
func openBrowser(u string) error            { fmt.Println(u); return nil }
func openAppWindow(u, profileDir string, width, height int) error {
	fmt.Println("APP", u)
	return nil
}
func closeAppWindows(profileDir string) {}
func removeProfileDir(profileDir string) error {
	if profileDir == "" {
		return nil
	}
	return os.RemoveAll(profileDir)
}
func cleanupOrphans(runtimeDir string)     {}
func acquireSingleInstance() (func(), bool) { return func() {}, true }
func openHarness(addr, token string) error {
	fmt.Println("HARNESS", addr, token)
	return nil
}
func alert(s string) { fmt.Fprintln(os.Stderr, s) }
func launch(ctx context.Context, dir string, args []string) (*runner, error) {
	q := os.Getenv("BOX_QEMU")
	if q == "" {
		return nil, fmt.Errorf("defina BOX_QEMU para o laboratório")
	}
	args = append([]string(nil), args...)
	cmd := exec.CommandContext(ctx, q, args...)
	cmd.Dir = dir
	cmd.Env = []string{"PATH=/usr/bin", "LANG=C", "LD_LIBRARY_PATH=" + os.Getenv("BOX_LIB")}
	if os.Getenv("BOX_DEBUG") == "1" {
		for i := range args {
			if args[i] == "-serial" {
				cmd.Args[i+2] = "file:" + filepath.Join(dir, "..", "console.log")
			}
		}
	}
	in, e := cmd.StdinPipe()
	if e != nil {
		return nil, e
	}
	out, e := cmd.StdoutPipe()
	if e != nil {
		return nil, e
	}
	cmd.Stderr = os.Stderr
	if e = cmd.Start(); e != nil {
		return nil, e
	}
	return &runner{in, out, cmd.Wait, func() error { return cmd.Process.Kill() }}, nil
}
func probe() error { return nil }
func child()       {}
