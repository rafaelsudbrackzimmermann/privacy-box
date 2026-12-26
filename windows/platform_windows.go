package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"golang.org/x/sys/windows"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"privacybox/host/sandbox"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

const lab = false

var (
	shell    = windows.NewLazySystemDLL("shell32.dll")
	ole32    = windows.NewLazySystemDLL("ole32.dll")
	user32   = windows.NewLazySystemDLL("user32.dll")
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
)

func ptr(s string) *uint16 { p, _ := windows.UTF16PtrFromString(s); return p }
func single(f *os.File, i os.FileInfo) bool {
	var v windows.ByHandleFileInformation
	return windows.GetFileInformationByHandle(windows.Handle(f.Fd()), &v) == nil && v.NumberOfLinks == 1
}
func special(i os.FileInfo) bool {
	return i.Sys().(*syscall.Win32FileAttributeData).FileAttributes&(windows.FILE_ATTRIBUTE_REPARSE_POINT|windows.FILE_ATTRIBUTE_SYSTEM|windows.FILE_ATTRIBUTE_HIDDEN|windows.FILE_ATTRIBUTE_OFFLINE) != 0
}
func specialDir(i os.FileInfo) bool {
	// Standard Windows folders (Documents, Desktop, customized folders) commonly carry FILE_ATTRIBUTE_SYSTEM
	// for desktop.ini icons; block only reparse points (symlinks/junctions), hidden and offline folders.
	return i.Sys().(*syscall.Win32FileAttributeData).FileAttributes&(windows.FILE_ATTRIBUTE_REPARSE_POINT|windows.FILE_ATTRIBUTE_HIDDEN|windows.FILE_ATTRIBUTE_OFFLINE) != 0
}

type comVTable struct {
	methods [32]uintptr
}

type comObject struct {
	vtbl *comVTable
}

func pickModernFolder() (string, error) {
	clsidFileOpenDialog := windows.GUID{
		Data1: 0xDC1C5A9C, Data2: 0xE88A, Data3: 0x4DDE,
		Data4: [8]byte{0xA5, 0xA1, 0x60, 0xF8, 0x2A, 0x20, 0xAE, 0xF7},
	}
	iidIFileDialog := windows.GUID{
		Data1: 0x42F85136, Data2: 0xDB7E, Data3: 0x439C,
		Data4: [8]byte{0x85, 0xF1, 0xE4, 0x07, 0x5D, 0x13, 0x5F, 0xC8},
	}
	const (
		clsctxInprocServer  = 0x1
		fosNoChangeDir      = 0x00000008
		fosPickFolders      = 0x00000020
		fosForceFileSystem  = 0x00000040
		fosPathMustExist    = 0x00000800
		sigdnFileSysPath    = 0x80058000
		hrCancelled         = 0x800704C7
		wsExTopmost         = 0x00000008
	)

	var dlg *comObject
	hr, _, _ := ole32.NewProc("CoCreateInstance").Call(
		uintptr(unsafe.Pointer(&clsidFileOpenDialog)),
		0,
		clsctxInprocServer,
		uintptr(unsafe.Pointer(&iidIFileDialog)),
		uintptr(unsafe.Pointer(&dlg)),
	)
	if int32(hr) < 0 || dlg == nil {
		return "", fmt.Errorf("CoCreateInstance 0x%08x", uint32(hr))
	}
	defer syscall.SyscallN(dlg.vtbl.methods[2], uintptr(unsafe.Pointer(dlg))) // Release

	var opts uint32
	hr, _, _ = syscall.SyscallN(dlg.vtbl.methods[10], uintptr(unsafe.Pointer(dlg)), uintptr(unsafe.Pointer(&opts))) // GetOptions
	if int32(hr) >= 0 {
		opts |= fosPickFolders | fosForceFileSystem | fosPathMustExist | fosNoChangeDir
		_, _, _ = syscall.SyscallN(dlg.vtbl.methods[9], uintptr(unsafe.Pointer(dlg)), uintptr(opts)) // SetOptions
	}
	_, _, _ = syscall.SyscallN(dlg.vtbl.methods[17], uintptr(unsafe.Pointer(dlg)), uintptr(unsafe.Pointer(ptr("Escolha a pasta para entrar na bolha")))) // SetTitle
	_, _, _ = syscall.SyscallN(dlg.vtbl.methods[18], uintptr(unsafe.Pointer(dlg)), uintptr(unsafe.Pointer(ptr("Selecionar esta pasta"))))               // SetOkButtonLabel

	// Create a hidden topmost owner window so the modern Explorer picker always appears in front of Edge.
	owner, _, _ := user32.NewProc("CreateWindowExW").Call(
		wsExTopmost,
		uintptr(unsafe.Pointer(ptr("STATIC"))),
		0, 0, 0, 0, 0, 0, 0, 0, 0, 0,
	)
	if owner != 0 {
		defer user32.NewProc("DestroyWindow").Call(owner)
		user32.NewProc("SetForegroundWindow").Call(owner)
	}

	hr, _, _ = syscall.SyscallN(dlg.vtbl.methods[3], uintptr(unsafe.Pointer(dlg)), owner) // Show
	if uint32(hr) == hrCancelled {
		return "", nil
	}
	if int32(hr) < 0 {
		return "", fmt.Errorf("Show 0x%08x", uint32(hr))
	}

	var item *comObject
	hr, _, _ = syscall.SyscallN(dlg.vtbl.methods[20], uintptr(unsafe.Pointer(dlg)), uintptr(unsafe.Pointer(&item))) // GetResult
	if int32(hr) < 0 || item == nil {
		return "", fmt.Errorf("GetResult 0x%08x", uint32(hr))
	}
	defer syscall.SyscallN(item.vtbl.methods[2], uintptr(unsafe.Pointer(item))) // Release

	var psz *uint16
	hr, _, _ = syscall.SyscallN(item.vtbl.methods[5], uintptr(unsafe.Pointer(item)), sigdnFileSysPath, uintptr(unsafe.Pointer(&psz))) // GetDisplayName
	if int32(hr) < 0 || psz == nil {
		return "", fmt.Errorf("GetDisplayName 0x%08x", uint32(hr))
	}
	defer windows.CoTaskMemFree(unsafe.Pointer(psz))
	return windows.UTF16PtrToString(psz), nil
}

// Fallback legacy picker only if IFileOpenDialog fails on a stripped system.
var pickerInit = windows.NewCallback(func(hwnd uintptr, msg uint32, data, param uintptr) uintptr {
	if msg == 1 { // BFFM_INITIALIZED
		user32.NewProc("SetWindowPos").Call(hwnd, ^uintptr(0), 0, 0, 0, 0, 0x43)
		user32.NewProc("SetForegroundWindow").Call(hwnd)
	}
	return 0
})

func pickLegacyFolder() (string, error) {
	var buf [windows.MAX_PATH]uint16
	type info struct {
		owner, root     uintptr
		name, title     *uint16
		flags           uint32
		callback, param uintptr
		image           int32
	}
	i := info{name: &buf[0], title: ptr("Escolha uma pasta local para copiar para a bolha"), callback: pickerInit, flags: 0x01 | 0x10 | 0x40 | 0x200}
	id, _, _ := shell.NewProc("SHBrowseForFolderW").Call(uintptr(unsafe.Pointer(&i)))
	if id == 0 {
		return "", nil
	}
	defer windows.CoTaskMemFree(unsafe.Pointer(id))
	ok, _, _ := shell.NewProc("SHGetPathFromIDListW").Call(id, uintptr(unsafe.Pointer(&buf[0])))
	if ok == 0 {
		return "", errors.New("Escolha uma pasta local com caminho mais curto.")
	}
	return windows.UTF16ToString(buf[:]), nil
}

func pick() (string, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// COINIT_APARTMENTTHREADED (0x2) | COINIT_DISABLE_OLE1DDE (0x4)
	err := windows.CoInitializeEx(0, 0x2|0x4)
	if err != nil && err != syscall.Errno(1) { // S_FALSE (1) means COM is already initialized on this STA thread
		return "", err
	}
	defer windows.CoUninitialize()
	path, err := pickModernFolder()
	if err == nil {
		return path, nil
	}
	return pickLegacyFolder()
}

func findAppBrowser() string {
	pf86 := os.Getenv("ProgramFiles(x86)")
	pf := os.Getenv("ProgramFiles")
	local := os.Getenv("LOCALAPPDATA")
	candidates := []string{
		filepath.Join(pf86, "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(pf, "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(local, "Microsoft", "Edge", "Application", "msedge.exe"),
		filepath.Join(pf, "Google", "Chrome", "Application", "chrome.exe"),
		filepath.Join(pf86, "Google", "Chrome", "Application", "chrome.exe"),
		filepath.Join(local, "Google", "Chrome", "Application", "chrome.exe"),
		filepath.Join(pf, "BraveSoftware", "Brave-Browser", "Application", "brave.exe"),
	}
	for _, p := range candidates {
		if p != "" {
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p
			}
		}
	}
	return ""
}

var (
	browserMu  sync.Mutex
	browserJob windows.Handle
)

const profileOwnerMarker = ".privacybox-owner"

func ensureBrowserJobLocked() windows.Handle {
	if browserJob != 0 {
		return browserJob
	}
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return 0
	}
	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); err != nil {
		_ = windows.CloseHandle(job)
		return 0
	}
	browserJob = job
	return browserJob
}

func prepareBrowserProfile(profileDir string) {
	if profileDir == "" {
		return
	}
	_ = os.WriteFile(filepath.Join(profileDir, profileOwnerMarker), []byte(fmt.Sprintf("%d\n", os.Getpid())), 0o600)
	defDir := filepath.Join(profileDir, "Default")
	if os.MkdirAll(defDir, 0o700) != nil {
		return
	}
	prefsPath := filepath.Join(defDir, "Preferences")
	if _, err := os.Stat(prefsPath); err == nil {
		return
	}
	// Disable Edge/Chromium cloud spellchecking, Microsoft Editor, autofill and session restore
	// so typed prompts are neither sent to cloud spelling services nor retained across exits.
	prefs := map[string]any{
		"browser": map[string]any{
			"enable_spellchecking": false,
		},
		"spellcheck": map[string]any{
			"use_spelling_service": false,
			"dictionaries":         []string{},
			"dictionary":           "",
		},
		"editor": map[string]any{
			"enabled":            false,
			"grammar_enabled":    false,
			"spellcheck_enabled": false,
		},
		"edge": map[string]any{
			"editor":   map[string]any{"enabled": false},
			"spelling": map[string]any{"enabled": false},
		},
		"autofill": map[string]any{
			"enabled":             false,
			"profile_enabled":     false,
			"credit_card_enabled": false,
		},
		"profile": map[string]any{
			"exit_type":      "Normal",
			"exited_cleanly": true,
		},
		"session": map[string]any{
			"restore_on_startup": 5,
		},
	}
	if b, err := json.Marshal(prefs); err == nil {
		_ = os.WriteFile(prefsPath, b, 0o600)
	}
}

func openAppWindow(u, profileDir string, width, height int) error {
	prepareBrowserProfile(profileDir)
	if browser := findAppBrowser(); browser != "" {
		args := []string{
			"--app=" + u,
			"--new-window",
			"--no-first-run",
			"--no-default-browser-check",
			"--disable-background-mode",
			"--no-service-autorun",
			"--disable-sync",
			"--disable-features=msEdgeSidebarV2,msEdgeSpellingAndGrammar,msEdgeEditor",
			fmt.Sprintf("--window-size=%d,%d", width, height),
		}
		if profileDir != "" {
			args = append(args, "--user-data-dir="+profileDir)
		}
		cmd := exec.Command(browser, args...)
		if err := cmd.Start(); err == nil {
			browserMu.Lock()
			if job := ensureBrowserJobLocked(); job != 0 && cmd.Process != nil {
				if h, herr := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid)); herr == nil {
					_ = windows.AssignProcessToJobObject(job, h)
					_ = windows.CloseHandle(h)
				}
			}
			browserMu.Unlock()
			return nil
		}
	}
	return windows.ShellExecute(0, ptr("open"), ptr(u), nil, nil, windows.SW_SHOWNORMAL)
}

func terminateBrowsersForProfile(profileDir string) {
	if profileDir == "" {
		return
	}
	safe := strings.ReplaceAll(profileDir, "'", "''")
	script := fmt.Sprintf(
		"$p = '%s'; Get-CimInstance Win32_Process -Filter \"Name='msedge.exe' OR Name='chrome.exe' OR Name='brave.exe'\" -ErrorAction SilentlyContinue | Where-Object { $_.CommandLine -and $_.CommandLine.IndexOf($p, [StringComparison]::OrdinalIgnoreCase) -ge 0 } | ForEach-Object { Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue }",
		safe,
	)
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	_ = cmd.Run()
}

func closeAppWindows(profileDir string) {
	browserMu.Lock()
	job := browserJob
	browserJob = 0
	browserMu.Unlock()
	if job != 0 {
		_ = windows.TerminateJobObject(job, 0)
		_ = windows.CloseHandle(job)
	}
	if profileDir != "" {
		terminateBrowsersForProfile(profileDir)
	}
}

func removeProfileDir(profileDir string) error {
	if profileDir == "" {
		return nil
	}
	var lastErr error
	for i := 0; i < 25; i++ {
		lastErr = os.RemoveAll(profileDir)
		if lastErr == nil {
			if _, statErr := os.Stat(profileDir); os.IsNotExist(statErr) {
				return nil
			}
		}
		if i == 5 {
			terminateBrowsersForProfile(profileDir)
		}
		time.Sleep(200 * time.Millisecond)
	}
	if lastErr != nil {
		// Re-stamp owner marker if directory still exists after a partial removal
		// so future startup/installer cleanup still sweeps this folder.
		if st, err := os.Stat(profileDir); err == nil && st.IsDir() {
			_ = os.WriteFile(filepath.Join(profileDir, profileOwnerMarker), []byte(fmt.Sprintf("%d\n", os.Getpid())), 0o600)
		}
	}
	return lastErr
}

func cleanupStaleProfiles() {
	tmp := os.TempDir()
	entries, err := os.ReadDir(tmp)
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), "PrivacyBoxUI-") {
			continue
		}
		dir := filepath.Join(tmp, e.Name())
		// Only clean up profiles marked by 0.1.6+ so pre-existing user profiles are never touched unexpectedly.
		if _, err := os.Stat(filepath.Join(dir, profileOwnerMarker)); err != nil {
			continue
		}
		terminateBrowsersForProfile(dir)
		_ = removeProfileDir(dir)
	}
}

func cleanupOrphans(runtimeDir string) {
	cleanupStaleProfiles()
	sandbox.CleanupOrphans(runtimeDir)
}

func acquireSingleInstance() (func(), bool) {
	h, err := windows.CreateMutex(nil, false, ptr("Local\\PrivacyBoxSingleInstance"))
	if err == windows.ERROR_ALREADY_EXISTS {
		if h != 0 {
			_ = windows.CloseHandle(h)
		}
		focusExistingWindow()
		return nil, false
	}
	if err != nil {
		return func() {}, true
	}
	return func() { _ = windows.CloseHandle(h) }, true
}

func focusExistingWindow() {
	var found windows.HWND
	cb := syscall.NewCallback(func(hwnd uintptr, lparam uintptr) uintptr {
		vis, _, _ := user32.NewProc("IsWindowVisible").Call(hwnd)
		if vis == 0 {
			return 1
		}
		var buf [256]uint16
		n, _, _ := user32.NewProc("GetWindowTextW").Call(hwnd, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		if n > 0 {
			title := windows.UTF16ToString(buf[:n])
			if strings.HasPrefix(title, "Privacy Box") {
				found = windows.HWND(hwnd)
				return 0
			}
		}
		return 1
	})
	_, _, _ = user32.NewProc("EnumWindows").Call(cb, 0)
	if found != 0 {
		_, _, _ = user32.NewProc("ShowWindow").Call(uintptr(found), 9) // SW_RESTORE
		_, _, _ = user32.NewProc("SetForegroundWindow").Call(uintptr(found))
		return
	}
	alert("A Privacy Box já está aberta.")
}

func attachParentConsoleForDiagnostic() {
	hOut, err := windows.GetStdHandle(windows.STD_OUTPUT_HANDLE)
	if err == nil && hOut != 0 && hOut != windows.InvalidHandle {
		var ft uint32
		if t, terr := windows.GetFileType(hOut); terr == nil && t != windows.FILE_TYPE_UNKNOWN {
			ft = t
		}
		if ft != 0 {
			return
		}
	}
	const attachParentProcess = ^uintptr(0)
	ok, _, _ := kernel32.NewProc("AttachConsole").Call(attachParentProcess)
	if ok == 0 {
		return
	}
	_, _, _ = kernel32.NewProc("SetConsoleOutputCP").Call(65001)
	if f, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
		os.Stdout = f
		os.Stderr = f
	}
}

func openBrowser(u string) error {
	return windows.ShellExecute(0, ptr("open"), ptr(u), nil, nil, windows.SW_SHOWNORMAL)
}

func openHarness(addr, token string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(exe, "--harness", addr, token)
	if err := cmd.Start(); err != nil {
		return err
	}
	browserMu.Lock()
	if job := ensureBrowserJobLocked(); job != 0 && cmd.Process != nil {
		if h, herr := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(cmd.Process.Pid)); herr == nil {
			_ = windows.AssignProcessToJobObject(job, h)
			_ = windows.CloseHandle(h)
		}
	}
	browserMu.Unlock()
	return nil
}

func writeAllConsole(h windows.Handle, data []byte) {
	for len(data) > 0 {
		var written uint32
		if err := windows.WriteFile(h, data, &written, nil); err != nil || written == 0 {
			return
		}
		data = data[written:]
	}
}

func consoleSize(h windows.Handle) (uint16, uint16) {
	var info windows.ConsoleScreenBufferInfo
	if err := windows.GetConsoleScreenBufferInfo(h, &info); err != nil {
		return 120, 35
	}
	cols := int(info.Window.Right-info.Window.Left) + 1
	rows := int(info.Window.Bottom-info.Window.Top) + 1
	if cols < 20 {
		cols = 120
	}
	if rows < 10 {
		rows = 35
	}
	return uint16(cols), uint16(rows)
}

func runHarnessClient(addr, token string) int {
	_, _, _ = kernel32.NewProc("AllocConsole").Call()
	_, _, _ = kernel32.NewProc("SetConsoleTitleW").Call(uintptr(unsafe.Pointer(ptr("Privacy Box · OpenCode Harness"))))
	_, _, _ = kernel32.NewProc("SetConsoleCP").Call(65001)
	_, _, _ = kernel32.NewProc("SetConsoleOutputCP").Call(65001)

	// Go spawns children with STARTF_USESTDHANDLES pointing to NUL when Stdin/Stdout are nil,
	// so AllocConsole does not replace STD_INPUT_HANDLE/STD_OUTPUT_HANDLE. Open CONIN$/CONOUT$ directly.
	// Do NOT defer windows.CloseHandle(hIn): on Windows 11 conhost/condrv.sys, closing hIn
	// while the input goroutine is blocked in synchronous ReadConsoleW deadlocks on exit.
	// The process exits immediately via os.Exit after CancelIoEx + FreeConsole.
	hIn, err := windows.CreateFile(ptr("CONIN$"), windows.GENERIC_READ|windows.GENERIC_WRITE, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return 1
	}
	hOut, err := windows.CreateFile(ptr("CONOUT$"), windows.GENERIC_READ|windows.GENERIC_WRITE, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		return 1
	}
	_ = windows.SetStdHandle(windows.STD_INPUT_HANDLE, hIn)
	_ = windows.SetStdHandle(windows.STD_OUTPUT_HANDLE, hOut)
	_ = windows.SetStdHandle(windows.STD_ERROR_HANDLE, hOut)

	var outMode uint32
	if windows.GetConsoleMode(hOut, &outMode) == nil {
		_ = windows.SetConsoleMode(hOut, outMode|windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING|windows.ENABLE_PROCESSED_OUTPUT)
	}
	var inMode uint32
	if windows.GetConsoleMode(hIn, &inMode) == nil {
		raw := (inMode &^ (windows.ENABLE_ECHO_INPUT | windows.ENABLE_LINE_INPUT | windows.ENABLE_PROCESSED_INPUT | windows.ENABLE_QUICK_EDIT_MODE)) | windows.ENABLE_VIRTUAL_TERMINAL_INPUT | windows.ENABLE_EXTENDED_FLAGS
		_ = windows.SetConsoleMode(hIn, raw)
	}

	cols, rows := consoleSize(hOut)
	conn, err := net.DialTimeout("tcp4", addr, 10*time.Second)
	if err != nil {
		return 1
	}
	defer conn.Close()

	var initBuf [68]byte
	if len(token) != 64 {
		return 1
	}
	copy(initBuf[0:64], token)
	binary.BigEndian.PutUint16(initBuf[64:66], cols)
	binary.BigEndian.PutUint16(initBuf[66:68], rows)
	if _, err := conn.Write(initBuf[:]); err != nil {
		return 1
	}

	var wmu sync.Mutex
	done := make(chan struct{})

	// Guest PTY stdout -> Windows console
	go func() {
		defer close(done)
		buf := make([]byte, 8192)
		for {
			n, err := conn.Read(buf)
			if n > 0 {
				writeAllConsole(hOut, buf[:n])
			}
			if err != nil {
				return
			}
		}
	}()

	// Console resize watcher -> framed resize packet [0x01, cols, rows]
	go func() {
		ticker := time.NewTicker(250 * time.Millisecond)
		defer ticker.Stop()
		lastC, lastR := cols, rows
		for {
			select {
			case <-done:
				return
			case <-ticker.C:
				c, r := consoleSize(hOut)
				if c != lastC || r != lastR {
					lastC, lastR = c, r
					var pkt [5]byte
					pkt[0] = 0x01
					binary.BigEndian.PutUint16(pkt[1:3], c)
					binary.BigEndian.PutUint16(pkt[3:5], r)
					wmu.Lock()
					_, err := conn.Write(pkt[:])
					wmu.Unlock()
					if err != nil {
						return
					}
				}
			}
		}
	}()

	// Windows console stdin -> framed UTF-8 input packet [0x00, len, data].
	// Uses ReadConsoleW (not ReadFile) because Windows 10 conhost ReadFile in CP 65001
	// replaces non-ASCII characters (ç, ã, é, etc.) with NUL bytes (Microsoft Terminal #4551).
	go func() {
		wbuf := make([]uint16, 512)
		var pendingHigh uint16
		for {
			var n uint32
			err := windows.ReadConsole(hIn, &wbuf[0], uint32(len(wbuf)), &n, nil)
			if err != nil && err != io.EOF {
				conn.Close()
				return
			}
			if n > 0 {
				var chunk []uint16
				if pendingHigh != 0 {
					chunk = make([]uint16, 0, int(n)+1)
					chunk = append(chunk, pendingHigh)
					chunk = append(chunk, wbuf[:n]...)
					pendingHigh = 0
				} else {
					chunk = wbuf[:n]
				}
				if len(chunk) > 0 {
					last := chunk[len(chunk)-1]
					if last >= 0xD800 && last <= 0xDBFF {
						pendingHigh = last
						chunk = chunk[:len(chunk)-1]
					}
				}
				if len(chunk) > 0 {
					data := []byte(string(utf16.Decode(chunk)))
					for len(data) > 0 {
						part := data
						if len(part) > 4096 {
							part = part[:4096]
						}
						pkt := make([]byte, 3+len(part))
						pkt[0] = 0x00
						binary.BigEndian.PutUint16(pkt[1:3], uint16(len(part)))
						copy(pkt[3:], part)
						wmu.Lock()
						_, werr := conn.Write(pkt)
						wmu.Unlock()
						if werr != nil {
							return
						}
						data = data[len(part):]
					}
				}
			}
			if err == io.EOF {
				conn.Close()
				return
			}
			if n == 0 {
				time.Sleep(10 * time.Millisecond)
			}
		}
	}()

	<-done
	_ = conn.Close()
	_ = windows.CancelIoEx(hIn, nil)
	return 0
}

func alert(s string) { windows.MessageBox(0, ptr(s), ptr("Privacy Box"), windows.MB_ICONERROR) }
func launch(ctx context.Context, dir string, args []string) (*runner, error) {
	p, e := sandbox.Start(ctx, dir, args)
	if e != nil {
		return nil, e
	}
	return &runner{p.In, p.Out, p.Wait, p.Close}, nil
}
func probe() error {
	return sandbox.Diagnostic()
}
func child() {
	if len(os.Args) == 4 && os.Args[1] == "--probe" {
		os.Exit(sandbox.TestChild(os.Args[2], os.Args[3]))
	}
	if len(os.Args) == 4 && os.Args[1] == "--harness" {
		os.Exit(runHarnessClient(os.Args[2], os.Args[3]))
	}
	if len(os.Args) == 2 && os.Args[1] == "--limpar" {
		rtDir, _ := runtimeDirPath()
		cleanupOrphans(rtDir)
		os.Exit(0)
	}
	if len(os.Args) == 2 && os.Args[1] == "--diagnostico" {
		attachParentConsoleForDiagnostic()
	}
}
