//go:build windows

package sandbox

import (
	"context"
	"crypto/rand"
	"fmt"
	w "golang.org/x/sys/windows"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

type Process struct {
	In, Out, Err *os.File
	handle, job  w.Handle
	once         sync.Once
	cleanup      func()
}

func (p *Process) Close() error { p.once.Do(func() { w.CloseHandle(p.job) }); return nil }
func (p *Process) Wait() error {
	defer p.cleanup()
	defer w.CloseHandle(p.handle)
	_, e := w.WaitForSingleObject(p.handle, w.INFINITE)
	if e != nil {
		return e
	}
	var exit uint32
	if e = w.GetExitCodeProcess(p.handle, &exit); e != nil {
		return e
	}
	if exit != 0 {
		return fmt.Errorf("QEMU 0x%x", exit)
	}
	return nil
}

var userenv = w.NewLazySystemDLL("userenv.dll")

func profile() (sid *w.SID, free func(), err error) {
	var nonce [12]byte
	rand.Read(nonce[:])
	name, _ := w.UTF16PtrFromString(fmt.Sprintf("PrivacyBox.%x", nonce))
	addr := uintptr(unsafe.Pointer(name))
	hr, _, _ := userenv.NewProc("CreateAppContainerProfile").Call(addr, addr, addr, 0, 0, uintptr(unsafe.Pointer(&sid)))
	if int32(hr) < 0 || sid == nil {
		return nil, nil, fmt.Errorf("AppContainer HRESULT %08x", hr)
	}
	return sid, func() {
		userenv.NewProc("DeleteAppContainerProfile").Call(uintptr(unsafe.Pointer(name)))
		w.FreeSid(sid)
	}, nil
}
func grant(dir string, sid *w.SID) error {
	sd, e := w.GetNamedSecurityInfo(dir, w.SE_FILE_OBJECT, w.DACL_SECURITY_INFORMATION)
	if e != nil {
		return e
	}
	old, _, e := sd.DACL()
	if e != nil {
		return e
	}
	acl, e := w.ACLFromEntries([]w.EXPLICIT_ACCESS{{
		AccessPermissions: w.FILE_GENERIC_READ | w.FILE_GENERIC_EXECUTE,
		AccessMode:        w.GRANT_ACCESS, Inheritance: w.CONTAINER_INHERIT_ACE | w.OBJECT_INHERIT_ACE,
		Trustee: w.TRUSTEE{TrusteeForm: w.TRUSTEE_IS_SID, TrusteeValue: w.TrusteeValueFromSID(sid)},
	}}, old)
	if e != nil {
		return e
	}
	return w.SetNamedSecurityInfo(dir, w.SE_FILE_OBJECT, w.DACL_SECURITY_INFORMATION, nil, nil, acl, nil)
}
func revoke(dir string, sid *w.SID) error {
	sd, e := w.GetNamedSecurityInfo(dir, w.SE_FILE_OBJECT, w.DACL_SECURITY_INFORMATION)
	if e != nil {
		return e
	}
	old, _, e := sd.DACL()
	if e != nil {
		return e
	}
	acl, e := w.ACLFromEntries([]w.EXPLICIT_ACCESS{{
		AccessMode: w.REVOKE_ACCESS,
		Trustee:    w.TRUSTEE{TrusteeForm: w.TRUSTEE_IS_SID, TrusteeValue: w.TrusteeValueFromSID(sid)},
	}}, old)
	if e != nil {
		return e
	}
	return w.SetNamedSecurityInfo(dir, w.SE_FILE_OBJECT, w.DACL_SECURITY_INFORMATION, nil, nil, acl, nil)
}
func verify(h w.Handle, sid *w.SID) error {
	var tok w.Token
	if err := w.OpenProcessToken(h, w.TOKEN_QUERY, &tok); err != nil {
		return err
	}
	defer tok.Close()
	const isContainer = 29
	const caps = 30
	const containerSID = 31
	for _, query := range []uint32{isContainer, caps, containerSID} {
		var b [128]uintptr
		var n uint32
		p := unsafe.Pointer(&b[0])
		if e := w.GetTokenInformation(tok, query, (*byte)(p), uint32(unsafe.Sizeof(b)), &n); e != nil {
			return e
		}
		switch query {
		case isContainer:
			if *(*uint32)(p) != 1 {
				return fmt.Errorf("AppContainer ausente")
			}
		case caps:
			if *(*uint32)(p) != 0 {
				return fmt.Errorf("capacidades inesperadas")
			}
		case containerSID:
			s := *(**w.SID)(p)
			if s == nil || !s.Equals(sid) {
				return fmt.Errorf("SID incorreto")
			}
		}
	}
	return nil
}
func Start(ctx context.Context, src string, args []string) (*Process, error) {
	return start(ctx, src, args, false)
}
func start(ctx context.Context, src string, args []string, probe bool) (p *Process, err error) {
	info, e := os.Lstat(src)
	if e != nil {
		return nil, fmt.Errorf("runtime: %w", e)
	}
	if !info.IsDir() || info.Sys().(*syscall.Win32FileAttributeData).FileAttributes&w.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return nil, fmt.Errorf("runtime inválido")
	}
	exe := filepath.Join(src, "qemu-system-x86_64.exe")
	if ei, e := os.Lstat(exe); e != nil || !ei.Mode().IsRegular() || ei.Sys().(*syscall.Win32FileAttributeData).FileAttributes&w.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return nil, fmt.Errorf("runtime incompleto")
	}
	sid, free, e := profile()
	if e != nil {
		return nil, e
	}
	dir := src
	cleanup := func() { _ = revoke(dir, sid); free() }
	defer func() {
		if err != nil {
			cleanup()
		}
	}()
	if e = grant(dir, sid); e != nil {
		return nil, fmt.Errorf("ACL: %w", e)
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	job, e := w.CreateJobObject(nil, nil)
	if e != nil {
		return nil, e
	}
	defer func() {
		if err != nil {
			w.CloseHandle(job)
		}
	}()
	var limits w.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	limits.BasicLimitInformation.LimitFlags = w.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE | w.JOB_OBJECT_LIMIT_ACTIVE_PROCESS
	limits.BasicLimitInformation.ActiveProcessLimit = 1
	if _, e = w.SetInformationJobObject(job, w.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); e != nil {
		return nil, e
	}
	var pipes [3]*os.File
	var handles [3]w.Handle
	for i := range handles {
		a, b, e := os.Pipe()
		if e != nil {
			return nil, e
		}
		if i != 0 {
			a, b = b, a
		}
		defer a.Close()
		pipes[i] = b
		defer func() {
			if err != nil {
				b.Close()
			}
		}()
		handles[i] = w.Handle(a.Fd())
		if e = w.SetHandleInformation(handles[i], w.HANDLE_FLAG_INHERIT, w.HANDLE_FLAG_INHERIT); e != nil {
			return nil, e
		}
	}
	attrs, e := w.NewProcThreadAttributeList(2)
	if e != nil {
		return nil, e
	}
	defer attrs.Delete()
	if e = attrs.Update(w.PROC_THREAD_ATTRIBUTE_HANDLE_LIST, unsafe.Pointer(&handles[0]), unsafe.Sizeof(handles)); e != nil {
		return nil, e
	}
	sc := struct {
		SID             *w.SID
		Capabilities    uintptr
		Count, Reserved uint32
	}{SID: sid}
	if e = attrs.Update(0x20009, unsafe.Pointer(&sc), unsafe.Sizeof(sc)); e != nil {
		return nil, e
	}
	var si w.StartupInfoEx
	si.Cb = uint32(unsafe.Sizeof(si))
	si.Flags = w.STARTF_USESTDHANDLES
	si.StdInput = handles[0]
	si.StdOutput = handles[1]
	si.StdErr = handles[2]
	si.ProcThreadAttributeList = attrs.List()
	var sess uint32
	if e = w.ProcessIdToSessionId(uint32(os.Getpid()), &sess); e != nil {
		return nil, e
	}
	var nonce [16]byte
	rand.Read(nonce[:])
	name := fmt.Sprintf("pb-%x", nonce)
	args = append([]string(nil), args...)
	for i, x := range args {
		if x == "stdio,id=wire,signal=off" {
			args[i] = "pipe,id=wire,path=LOCAL\\" + name
		}
	}
	app, e := w.UTF16PtrFromString(exe)
	if e != nil {
		return nil, e
	}
	cmd, e := w.UTF16PtrFromString(w.ComposeCommandLine(append([]string{exe}, args...)))
	if e != nil {
		return nil, e
	}
	cwd, _ := w.UTF16PtrFromString(dir)
	sys, e := w.GetWindowsDirectory()
	if e != nil {
		return nil, e
	}
	var env []uint16
	for _, v := range []string{"APPDATA=" + os.Getenv("APPDATA"), "LOCALAPPDATA=" + os.Getenv("LOCALAPPDATA"), "USERPROFILE=" + os.Getenv("USERPROFILE"), "TEMP=" + os.TempDir(), "TMP=" + os.TempDir(), "LANG=C", "PATH=" + sys + "\\System32", "SystemRoot=" + sys, "WINDIR=" + sys} {
		u, e := w.UTF16FromString(v)
		if e != nil || strings.Contains(v, "\x00") {
			return nil, fmt.Errorf("ambiente inválido")
		}
		env = append(env, u...)
	}
	env = append(env, 0)
	var pi w.ProcessInformation
	flags := uint32(w.CREATE_SUSPENDED | w.EXTENDED_STARTUPINFO_PRESENT | w.CREATE_NO_WINDOW | w.CREATE_UNICODE_ENVIRONMENT)
	e = w.CreateProcess(app, cmd, nil, nil, true, flags, &env[0], cwd, &si.StartupInfo, &pi)
	runtime.KeepAlive(sc)
	runtime.KeepAlive(handles)
	if e != nil {
		return nil, fmt.Errorf("CreateProcess: %w", e)
	}
	defer w.CloseHandle(pi.Thread)
	defer func() {
		if err != nil {
			w.TerminateProcess(pi.Process, 1)
			w.WaitForSingleObject(pi.Process, 3000)
			w.CloseHandle(pi.Process)
		}
	}()
	if e = w.AssignProcessToJobObject(job, pi.Process); e != nil {
		return nil, fmt.Errorf("job: %w", e)
	}
	if e = verify(pi.Process, sid); e != nil {
		return nil, fmt.Errorf("token: %w", e)
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if _, e = w.ResumeThread(pi.Thread); e != nil {
		return nil, e
	}
	p = &Process{In: pipes[0], Out: pipes[1], Err: pipes[2], handle: pi.Process, job: job, cleanup: cleanup}
	go func() { defer pipes[2].Close(); io.Copy(os.Stderr, pipes[2]) }()
	if probe {
		return p, nil
	}
	pipePath := fmt.Sprintf(`\\.\pipe\Sessions\%d\AppContainerNamedObjects\%s\%s`, sess, sid.String(), name)
	for i := 0; i < 2400; i++ {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if state, _ := w.WaitForSingleObject(pi.Process, 50); state == w.WAIT_OBJECT_0 {
			return nil, fmt.Errorf("QEMU encerrou antes do canal")
		}
		for _, path := range []string{pipePath, `\\.\pipe\LOCAL\` + name, `\\.\pipe\` + name} {
			ptr, _ := w.UTF16PtrFromString(path)
			h, e := w.CreateFile(ptr, w.GENERIC_READ|w.GENERIC_WRITE, 0, nil, w.OPEN_EXISTING, w.SECURITY_SQOS_PRESENT|w.SECURITY_ANONYMOUS|w.FILE_FLAG_OVERLAPPED, 0)
			if e != nil {
				continue
			}
			var pid uint32
			if w.GetNamedPipeServerProcessId(h, &pid) != nil || pid != pi.ProcessId {
				w.CloseHandle(h)
				return nil, fmt.Errorf("origem incorreta")
			}
			p.In = os.NewFile(uintptr(h), "channel")
			p.Out = p.In
			pipes[0].Close()
			pipes[1].Close()
			return p, nil
		}
	}
	return nil, fmt.Errorf("canal privado indisponível")
}

// CleanupOrphans removes any leftover PrivacyBox.<hex> AppContainer profiles and revokes their
// DACL ACEs from runtimeDir (e.g. left behind after a forced process termination or upgrade).
// Must only be called when no PrivacyBox VM is running (e.g. under single-instance lock or uninstall).
func CleanupOrphans(runtimeDir string) {
	sub, err := w.UTF16PtrFromString(`Software\Classes\Local Settings\Software\Microsoft\Windows\CurrentVersion\AppContainer\Mappings`)
	if err != nil {
		return
	}
	var rootKey w.Handle
	if w.RegOpenKeyEx(w.HKEY_CURRENT_USER, sub, 0, w.KEY_ENUMERATE_SUB_KEYS|w.KEY_QUERY_VALUE, &rootKey) != nil {
		return
	}
	defer w.RegCloseKey(rootKey)

	type target struct {
		sidStr  string
		moniker string
	}
	var targets []target
	for idx := uint32(0); ; idx++ {
		var nameBuf [256]uint16
		nameLen := uint32(len(nameBuf))
		err := w.RegEnumKeyEx(rootKey, idx, &nameBuf[0], &nameLen, nil, nil, nil, nil)
		if err != nil {
			break
		}
		sidStr := w.UTF16ToString(nameBuf[:nameLen])
		if !strings.HasPrefix(strings.ToUpper(sidStr), "S-1-15-2-") {
			continue
		}
		kPtr, err := w.UTF16PtrFromString(sidStr)
		if err != nil {
			continue
		}
		var subKey w.Handle
		if w.RegOpenKeyEx(rootKey, kPtr, 0, w.KEY_QUERY_VALUE, &subKey) != nil {
			continue
		}
		valPtr, _ := w.UTF16PtrFromString("Moniker")
		var typ uint32
		var valBuf [512]byte
		valLen := uint32(len(valBuf))
		if w.RegQueryValueEx(subKey, valPtr, nil, &typ, &valBuf[0], &valLen) == nil && typ == w.REG_SZ && valLen >= 2 {
			u16 := unsafe.Slice((*uint16)(unsafe.Pointer(&valBuf[0])), valLen/2)
			moniker := w.UTF16ToString(u16)
			if strings.HasPrefix(strings.ToLower(moniker), "privacybox.") {
				targets = append(targets, target{sidStr: sidStr, moniker: moniker})
			}
		}
		w.RegCloseKey(subKey)
	}

	for _, t := range targets {
		if runtimeDir != "" {
			if sid, err := w.StringToSid(t.sidStr); err == nil && sid != nil {
				_ = revoke(runtimeDir, sid)
			}
		}
		if mp, err := w.UTF16PtrFromString(t.moniker); err == nil {
			_, _, _ = userenv.NewProc("DeleteAppContainerProfile").Call(uintptr(unsafe.Pointer(mp)))
		}
	}

	// Remove empty residual package folders matching exact PrivacyBox.<hex> naming.
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		pkgDir := filepath.Join(local, "Packages")
		if entries, err := os.ReadDir(pkgDir); err == nil {
			for _, e := range entries {
				name := e.Name()
				low := strings.ToLower(name)
				if !e.IsDir() || !strings.HasPrefix(low, "privacybox.") {
					continue
				}
				suffix := low[len("privacybox."):]
				if len(suffix) != 24 {
					continue
				}
				hexOK := true
				for i := 0; i < len(suffix); i++ {
					c := suffix[i]
					if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
						hexOK = false
						break
					}
				}
				if hexOK {
					_ = os.RemoveAll(filepath.Join(pkgDir, name))
				}
			}
		}
	}
}
