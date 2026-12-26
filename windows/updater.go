package main

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	cpioModeExec = 0o100755 // S_IFREG | 0755
	cpioModeFile = 0o100644 // S_IFREG | 0644
)

var (
	releaseAPIURL        = "https://api.github.com/repos/anomalyco/opencode/releases/latest"
	modelsAPIURL         = "https://models.opencode.ai/api.json"
	requireHTTPSDownload = true
	minOpencodeBinaryLen = int64(10 << 20) // 10 MB sanity floor for real OpenCode ELF
	minProvidersCount    = 50
)

type updateResult struct {
	PreviousVersion string
	NewVersion      string
	BinaryUpdated   bool
	ProvidersCount  int
}

type cpioReplacement struct {
	Path string
	Size int64
	Mode uint32
}

func runtimeDirPath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(exe), "runtime"), nil
}

func readInstalledOpencodeVersion(runtimeDir string) string {
	b, err := os.ReadFile(filepath.Join(runtimeDir, "opencode-version.txt"))
	if err != nil {
		return ""
	}
	return strings.TrimPrefix(strings.TrimSpace(string(b)), "v")
}

func renameWithRetry(oldPath, newPath string) error {
	var lastErr error
	for i := 0; i < 10; i++ {
		lastErr = os.Rename(oldPath, newPath)
		if lastErr == nil {
			return nil
		}
		time.Sleep(250 * time.Millisecond)
	}
	return lastErr
}

func friendlyUpdateError(err error) error {
	if err == nil {
		return nil
	}
	msg := err.Error()
	low := strings.ToLower(msg)
	switch {
	case strings.Contains(low, "no space left") || strings.Contains(low, "file too large") || strings.Contains(low, "disk full") || strings.Contains(low, "not enough space"):
		return errors.New("espaço insuficiente ou limite de gravação no disco. Libere espaço e tente novamente.")
	case strings.Contains(low, "is a directory") || strings.Contains(low, "permission denied") || strings.Contains(low, "access is denied") || strings.Contains(low, "read-only file system"):
		return errors.New("não foi possível gravar na pasta do aplicativo. Feche janelas abertas, verifique permissões e tente novamente.")
	case strings.Contains(low, "unexpected eof") || low == "eof" || strings.Contains(low, "connection reset"):
		return errors.New("o download foi interrompido antes do fim. Confira a conexão e tente novamente.")
	case strings.Contains(low, "timeout") || strings.Contains(low, "deadline exceeded"):
		return errors.New("tempo esgotado ao baixar a atualização. Confira a internet e tente novamente.")
	default:
		return err
	}
}

func stageInstalledOpencodeVersion(runtimeDir, ver string) (tmpPath, dstPath string, err error) {
	ver = strings.TrimPrefix(strings.TrimSpace(ver), "v")
	if ver == "" {
		return "", "", errors.New("versão vazia")
	}
	dstPath = filepath.Join(runtimeDir, "opencode-version.txt")
	tmpPath = dstPath + ".tmp"
	if st, serr := os.Lstat(tmpPath); serr == nil && st.IsDir() {
		return "", "", friendlyUpdateError(errors.New("is a directory"))
	}
	if err := os.WriteFile(tmpPath, []byte(ver+"\n"), 0o644); err != nil {
		return "", "", friendlyUpdateError(err)
	}
	return tmpPath, dstPath, nil
}

func writeInstalledOpencodeVersion(runtimeDir, ver string) error {
	tmp, dst, err := stageInstalledOpencodeVersion(runtimeDir, ver)
	if err != nil {
		return err
	}
	if err := renameWithRetry(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return friendlyUpdateError(err)
	}
	return nil
}

func updaterHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{
		Timeout: timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return errors.New("muitos redirecionamentos")
			}
			if requireHTTPSDownload && !strings.EqualFold(req.URL.Scheme, "https") {
				return errors.New("redirecionamento fora de HTTPS bloqueado")
			}
			return nil
		},
	}
}

func validateDownloadURL(u string) error {
	if !requireHTTPSDownload {
		return nil
	}
	if !strings.HasPrefix(u, "https://github.com/anomalyco/opencode/releases/download/") {
		return fmt.Errorf("URL de download fora do repositório oficial: %s", u)
	}
	return nil
}

func parseSHA256Sums(text, assetName string) (string, error) {
	sc := bufio.NewScanner(strings.NewReader(text))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		sum := strings.ToLower(fields[0])
		name := strings.TrimPrefix(fields[1], "*")
		if name == assetName || filepath.Base(name) == assetName {
			if len(sum) != 64 {
				return "", errors.New("SHA-256 inválido em SHA256SUMS")
			}
			if _, err := hex.DecodeString(sum); err != nil {
				return "", errors.New("SHA-256 malformado em SHA256SUMS")
			}
			return sum, nil
		}
	}
	return "", fmt.Errorf("arquivo %s não encontrado no SHA256SUMS oficial", assetName)
}

func fetchModelsCatalog(ctx context.Context, client *http.Client, dstPath string) (int, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", modelsAPIURL, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("User-Agent", "PrivacyBox/0.1.6")
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return 0, fmt.Errorf("falha ao baixar catálogo de provedores: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return 0, fmt.Errorf("catálogo de provedores retornou HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return 0, fmt.Errorf("falha ao ler catálogo de provedores: %w", err)
	}
	var parsed map[string]json.RawMessage
	if err := json.Unmarshal(data, &parsed); err != nil {
		return 0, errors.New("catálogo de provedores recebido não é um JSON válido")
	}
	if len(parsed) < minProvidersCount {
		return 0, fmt.Errorf("catálogo de provedores incompleto (%d provedores)", len(parsed))
	}
	if err := os.WriteFile(dstPath, data, 0o644); err != nil {
		return 0, err
	}
	return len(parsed), nil
}

func extractOpencodeFromTarGz(tarGzPath, dstBinPath string) (int64, error) {
	f, err := os.Open(tarGzPath)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return 0, fmt.Errorf("arquivo compactado inválido: %w", err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return 0, errors.New("binário opencode não encontrado no pacote oficial")
		}
		if err != nil {
			return 0, fmt.Errorf("falha ao ler pacote tar.gz: %w", err)
		}
		if h.Typeflag != tar.TypeReg {
			continue
		}
		if filepath.Base(h.Name) != "opencode" {
			continue
		}
		if h.Size < minOpencodeBinaryLen || h.Size > (1<<30) {
			return 0, fmt.Errorf("tamanho inesperado do binário opencode (%d bytes)", h.Size)
		}
		var magic [4]byte
		if _, err := io.ReadFull(tr, magic[:]); err != nil {
			return 0, errors.New("falha ao ler cabeçalho ELF do OpenCode")
		}
		if !bytes.Equal(magic[:], []byte{0x7f, 'E', 'L', 'F'}) {
			return 0, errors.New("binário extraído não é um executável ELF Linux válido")
		}
		out, err := os.OpenFile(dstBinPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o755)
		if err != nil {
			return 0, err
		}
		if _, err := out.Write(magic[:]); err != nil {
			out.Close()
			return 0, err
		}
		n, err := io.CopyN(out, tr, h.Size-4)
		cerr := out.Close()
		if err != nil {
			return 0, err
		}
		if cerr != nil {
			return 0, cerr
		}
		return n + 4, nil
	}
}

func pad4(n int64) int64 {
	return (4 - (n % 4)) % 4
}

func writeCPIOEntry(w *bufio.Writer, ino, mode, mtime uint32, name string, r io.Reader, size int64) (int64, error) {
	nameBytes := append([]byte(name), 0)
	if size < 0 || size > 0xffffffff {
		return 0, errors.New("arquivo excede limite do formato CPIO newc")
	}
	hdr := fmt.Sprintf("070701%08x%08x%08x%08x%08x%08x%08x%08x%08x%08x%08x%08x%08x",
		ino, mode, uint32(0), uint32(0), uint32(1), mtime, uint32(size),
		uint32(0), uint32(0), uint32(0), uint32(0), uint32(len(nameBytes)), uint32(0))
	var written int64
	if _, err := w.WriteString(hdr); err != nil {
		return 0, err
	}
	written += int64(len(hdr))
	if _, err := w.Write(nameBytes); err != nil {
		return 0, err
	}
	written += int64(len(nameBytes))
	if p := pad4(int64(len(hdr) + len(nameBytes))); p > 0 {
		var z [4]byte
		if _, err := w.Write(z[:p]); err != nil {
			return 0, err
		}
		written += p
	}
	if size > 0 {
		n, err := io.CopyN(w, r, size)
		if err != nil {
			return 0, err
		}
		written += n
		if p := pad4(size); p > 0 {
			var z [4]byte
			if _, err := w.Write(z[:p]); err != nil {
				return 0, err
			}
			written += p
		}
	}
	return written, nil
}

func parseHex32(b []byte) (uint32, error) {
	v, err := strconv.ParseUint(string(b), 16, 32)
	return uint32(v), err
}

// rewriteCPIO streams srcPath into dstPath replacing or adding entries in replacements,
// then closes both files and atomically renames dstPath over srcPath.
func rewriteCPIO(srcPath, dstPath string, replacements map[string]cpioReplacement) error {
	src, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	dst, err := os.OpenFile(dstPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		src.Close()
		return err
	}
	cleanup := true
	defer func() {
		if cleanup {
			src.Close()
			dst.Close()
			_ = os.Remove(dstPath)
		}
	}()

	br := bufio.NewReaderSize(src, 256<<10)
	bw := bufio.NewWriterSize(dst, 256<<10)
	var totalOut int64
	var maxIno uint32
	written := make(map[string]bool, len(replacements))
	now := uint32(time.Now().Unix())
	copyBuf := make([]byte, 256<<10)

	var hdr [110]byte
	for {
		if _, err := io.ReadFull(br, hdr[:]); err != nil {
			return fmt.Errorf("CPIO truncado: %w", err)
		}
		if string(hdr[0:6]) != "070701" {
			return errors.New("cabeçalho CPIO inválido")
		}
		ino, err := parseHex32(hdr[6:14])
		if err != nil {
			return err
		}
		if ino > maxIno {
			maxIno = ino
		}
		fsizeU, err := parseHex32(hdr[54:62])
		if err != nil {
			return err
		}
		nsizeU, err := parseHex32(hdr[94:102])
		if err != nil {
			return err
		}
		if nsizeU == 0 || nsizeU > 65536 {
			return errors.New("nome CPIO inválido")
		}
		nameRaw := make([]byte, nsizeU)
		if _, err := io.ReadFull(br, nameRaw); err != nil {
			return err
		}
		namePadLen := pad4(int64(110 + nsizeU))
		var namePad [4]byte
		if namePadLen > 0 {
			if _, err := io.ReadFull(br, namePad[:namePadLen]); err != nil {
				return err
			}
		}
		name := strings.TrimRight(string(nameRaw), "\x00")
		if name == "TRAILER!!!" {
			break
		}
		key := strings.TrimPrefix(strings.TrimPrefix(name, "./"), "/")
		fsize := int64(fsizeU)
		dataPadLen := pad4(fsize)

		if rep, ok := replacements[key]; ok {
			if _, err := io.CopyN(io.Discard, br, fsize+dataPadLen); err != nil {
				return err
			}
			rf, err := os.Open(rep.Path)
			if err != nil {
				return err
			}
			n, werr := writeCPIOEntry(bw, ino, rep.Mode, now, key, rf, rep.Size)
			rf.Close()
			if werr != nil {
				return werr
			}
			totalOut += n
			written[key] = true
			continue
		}

		// Copy entry verbatim
		if _, err := bw.Write(hdr[:]); err != nil {
			return err
		}
		if _, err := bw.Write(nameRaw); err != nil {
			return err
		}
		if namePadLen > 0 {
			if _, err := bw.Write(namePad[:namePadLen]); err != nil {
				return err
			}
		}
		totalOut += int64(110) + int64(nsizeU) + namePadLen
		rem := fsize + dataPadLen
		for rem > 0 {
			chunk := int64(len(copyBuf))
			if rem < chunk {
				chunk = rem
			}
			n, rerr := io.ReadFull(br, copyBuf[:chunk])
			if rerr != nil {
				return rerr
			}
			if _, werr := bw.Write(copyBuf[:n]); werr != nil {
				return werr
			}
			totalOut += int64(n)
			rem -= int64(n)
		}
	}

	// Append any replacement entries not already present in the archive
	keys := make([]string, 0, len(replacements))
	for k := range replacements {
		if !written[k] {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		rep := replacements[k]
		maxIno++
		rf, err := os.Open(rep.Path)
		if err != nil {
			return err
		}
		n, werr := writeCPIOEntry(bw, maxIno, rep.Mode, now, k, rf, rep.Size)
		rf.Close()
		if werr != nil {
			return werr
		}
		totalOut += n
	}

	// Write TRAILER!!! and pad to 512-byte boundary
	maxIno++
	n, err := writeCPIOEntry(bw, maxIno, 0, 0, "TRAILER!!!", nil, 0)
	if err != nil {
		return err
	}
	totalOut += n
	if pad512 := (512 - (totalOut % 512)) % 512; pad512 > 0 {
		zeros := make([]byte, pad512)
		if _, err := bw.Write(zeros); err != nil {
			return err
		}
	}
	if err := bw.Flush(); err != nil {
		return err
	}
	if err := dst.Sync(); err != nil {
		return err
	}
	// Close both handles explicitly BEFORE os.Rename (required on Windows!)
	if err := dst.Close(); err != nil {
		src.Close()
		return err
	}
	if err := src.Close(); err != nil {
		return err
	}
	if err := renameWithRetry(dstPath, srcPath); err != nil {
		_ = os.Remove(dstPath)
		return err
	}
	cleanup = false
	return nil
}

// buildRewrittenCPIO creates dstPath with replacements applied, without swapping srcPath yet,
// allowing atomic multi-file commit + rollback with opencode-version.txt.
func buildRewrittenCPIO(srcPath, dstPath string, replacements map[string]cpioReplacement) error {
	src, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer src.Close()
	dst, err := os.OpenFile(dstPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	cleanup := true
	defer func() {
		if cleanup {
			dst.Close()
			_ = os.Remove(dstPath)
		}
	}()

	br := bufio.NewReaderSize(src, 256<<10)
	bw := bufio.NewWriterSize(dst, 256<<10)
	written := map[string]bool{}
	var totalOut int64
	var maxIno uint32
	now := uint32(time.Now().Unix())
	copyBuf := make([]byte, 256<<10)

	for {
		var hdr [110]byte
		if _, err := io.ReadFull(br, hdr[:]); err != nil {
			return fmt.Errorf("cabeçalho CPIO inválido: %w", err)
		}
		if string(hdr[0:6]) != "070701" {
			return fmt.Errorf("formato CPIO não suportado: %q", string(hdr[0:6]))
		}
		ino, err := parseHex32(hdr[6:14])
		if err != nil {
			return err
		}
		if ino > maxIno {
			maxIno = ino
		}
		fsizeU, err := parseHex32(hdr[54:62])
		if err != nil {
			return err
		}
		nsizeU, err := parseHex32(hdr[94:102])
		if err != nil || nsizeU == 0 || nsizeU > 65536 {
			return errors.New("nome CPIO inválido")
		}
		nameRaw := make([]byte, nsizeU)
		if _, err := io.ReadFull(br, nameRaw); err != nil {
			return err
		}
		namePadLen := pad4(110 + int64(nsizeU))
		var namePad [4]byte
		if namePadLen > 0 {
			if _, err := io.ReadFull(br, namePad[:namePadLen]); err != nil {
				return err
			}
		}
		name := strings.TrimRight(string(nameRaw), "\x00")
		if name == "TRAILER!!!" {
			break
		}
		key := strings.TrimPrefix(strings.TrimPrefix(name, "./"), "/")
		fsize := int64(fsizeU)
		dataPadLen := pad4(fsize)

		if rep, ok := replacements[key]; ok {
			if _, err := io.CopyN(io.Discard, br, fsize+dataPadLen); err != nil {
				return err
			}
			rf, err := os.Open(rep.Path)
			if err != nil {
				return err
			}
			n, werr := writeCPIOEntry(bw, ino, rep.Mode, now, key, rf, rep.Size)
			rf.Close()
			if werr != nil {
				return werr
			}
			totalOut += n
			written[key] = true
			continue
		}

		if _, err := bw.Write(hdr[:]); err != nil {
			return err
		}
		if _, err := bw.Write(nameRaw); err != nil {
			return err
		}
		if namePadLen > 0 {
			if _, err := bw.Write(namePad[:namePadLen]); err != nil {
				return err
			}
		}
		totalOut += int64(110) + int64(nsizeU) + namePadLen
		rem := fsize + dataPadLen
		for rem > 0 {
			chunk := int64(len(copyBuf))
			if rem < chunk {
				chunk = rem
			}
			n, rerr := io.ReadFull(br, copyBuf[:chunk])
			if rerr != nil {
				return rerr
			}
			if _, werr := bw.Write(copyBuf[:n]); werr != nil {
				return werr
			}
			totalOut += int64(n)
			rem -= int64(n)
		}
	}

	keys := make([]string, 0, len(replacements))
	for k := range replacements {
		if !written[k] {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		rep := replacements[k]
		maxIno++
		rf, err := os.Open(rep.Path)
		if err != nil {
			return err
		}
		n, werr := writeCPIOEntry(bw, maxIno, rep.Mode, now, k, rf, rep.Size)
		rf.Close()
		if werr != nil {
			return werr
		}
		totalOut += n
	}

	maxIno++
	n, err := writeCPIOEntry(bw, maxIno, 0, 0, "TRAILER!!!", nil, 0)
	if err != nil {
		return err
	}
	totalOut += n
	if pad512 := (512 - (totalOut % 512)) % 512; pad512 > 0 {
		if _, err := bw.Write(make([]byte, pad512)); err != nil {
			return err
		}
	}
	if err := bw.Flush(); err != nil {
		return err
	}
	if err := dst.Sync(); err != nil {
		return err
	}
	if err := dst.Close(); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// recoverGuestBackup restores runtime/guest.cpio from guest.cpio.bak if a crash or
// power loss occurred during the transactional rename window.
func recoverGuestBackup(runtimeDir string) {
	if runtimeDir == "" {
		return
	}
	guestPath := filepath.Join(runtimeDir, "guest.cpio")
	bakPath := filepath.Join(runtimeDir, "guest.cpio.bak")
	bakSt, bakErr := os.Stat(bakPath)
	if bakErr != nil || bakSt.IsDir() || bakSt.Size() == 0 {
		return
	}
	if st, err := os.Stat(guestPath); err != nil || st.IsDir() || st.Size() == 0 {
		_ = os.Remove(guestPath)
		_ = renameWithRetry(bakPath, guestPath)
		return
	}
	// Both exist and guest.cpio is non-empty: remove stale backup from completed swap.
	_ = os.Remove(bakPath)
}

func updateOpenCode(ctx context.Context, runtimeDir string, progress func(string)) (*updateResult, error) {
	recoverGuestBackup(runtimeDir)
	guestPath := filepath.Join(runtimeDir, "guest.cpio")
	if st, err := os.Stat(guestPath); err != nil || st.IsDir() {
		return nil, errors.New("imagem runtime/guest.cpio não encontrada")
	}
	prevVer := readInstalledOpencodeVersion(runtimeDir)
	metaClient := updaterHTTPClient(45 * time.Second)
	dlClient := updaterHTTPClient(15 * time.Minute)

	progress("Consultando versão oficial mais recente do OpenCode no GitHub…")
	req, err := http.NewRequestWithContext(ctx, "GET", releaseAPIURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "PrivacyBox/0.1.6")
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := metaClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("não foi possível consultar o GitHub do OpenCode: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("GitHub retornou HTTP %d ao consultar lançamentos do OpenCode", resp.StatusCode)
	}
	var rel struct {
		TagName string `json:"tag_name"`
		Assets  []struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
			Size int64  `json:"size"`
		} `json:"assets"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&rel); err != nil {
		return nil, fmt.Errorf("resposta inválida do GitHub: %w", err)
	}
	latestVer := strings.TrimPrefix(strings.TrimSpace(rel.TagName), "v")
	if latestVer == "" {
		return nil, errors.New("versão oficial não identificada no lançamento do GitHub")
	}

	var sumsURL, tarURL, tarName string
	var tarSize int64
	for _, a := range rel.Assets {
		switch a.Name {
		case "SHA256SUMS":
			sumsURL = a.URL
		case "opencode-linux-x64-baseline.tar.gz":
			tarURL, tarName, tarSize = a.URL, a.Name, a.Size
		case "opencode-linux-x64.tar.gz":
			if tarURL == "" {
				tarURL, tarName, tarSize = a.URL, a.Name, a.Size
			}
		}
	}

	modelsTmp := filepath.Join(runtimeDir, ".models.json.tmp")
	defer os.Remove(modelsTmp)
	progress("Atualizando catálogo completo de provedores…")
	providersCount, err := fetchModelsCatalog(ctx, metaClient, modelsTmp)
	if err != nil {
		return nil, err
	}
	modelsInfo, err := os.Stat(modelsTmp)
	if err != nil {
		return nil, err
	}

	replacements := map[string]cpioReplacement{
		"etc/models.json": {Path: modelsTmp, Size: modelsInfo.Size(), Mode: cpioModeFile},
	}

	binaryUpdated := false
	needBinary := prevVer == "" || prevVer != latestVer
	if needBinary {
		if sumsURL == "" || tarURL == "" {
			return nil, errors.New("lançamento do GitHub não contém o pacote Linux x64 ou SHA256SUMS")
		}
		if err := validateDownloadURL(sumsURL); err != nil {
			return nil, err
		}
		if err := validateDownloadURL(tarURL); err != nil {
			return nil, err
		}

		progress("Baixando SHA256SUMS oficial do OpenCode " + latestVer + "…")
		sreq, err := http.NewRequestWithContext(ctx, "GET", sumsURL, nil)
		if err != nil {
			return nil, err
		}
		sreq.Header.Set("User-Agent", "PrivacyBox/0.1.6")
		sresp, err := metaClient.Do(sreq)
		if err != nil {
			return nil, fmt.Errorf("falha ao baixar SHA256SUMS: %w", err)
		}
		sumsBody, rerr := io.ReadAll(io.LimitReader(sresp.Body, 1<<20))
		sresp.Body.Close()
		if rerr != nil || sresp.StatusCode != 200 {
			return nil, fmt.Errorf("falha ao ler SHA256SUMS (HTTP %d)", sresp.StatusCode)
		}
		wantSum, err := parseSHA256Sums(string(sumsBody), tarName)
		if err != nil {
			return nil, err
		}

		tarTmp := filepath.Join(runtimeDir, ".opencode.tar.gz.tmp")
		defer os.Remove(tarTmp)
		binTmp := filepath.Join(runtimeDir, ".opencode.bin.tmp")
		defer os.Remove(binTmp)

		progress("Baixando OpenCode " + latestVer + "…")
		treq, err := http.NewRequestWithContext(ctx, "GET", tarURL, nil)
		if err != nil {
			return nil, err
		}
		treq.Header.Set("User-Agent", "PrivacyBox/0.1.6")
		tresp, err := dlClient.Do(treq)
		if err != nil {
			return nil, fmt.Errorf("falha ao baixar OpenCode %s: %w", latestVer, err)
		}
		if tresp.StatusCode != 200 {
			tresp.Body.Close()
			return nil, fmt.Errorf("download do OpenCode retornou HTTP %d", tresp.StatusCode)
		}
		totalBytes := tresp.ContentLength
		if totalBytes <= 0 {
			totalBytes = tarSize
		}
		tf, err := os.OpenFile(tarTmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
		if err != nil {
			tresp.Body.Close()
			return nil, err
		}
		h := sha256.New()
		buf := make([]byte, 128<<10)
		var got int64
		lastReport := time.Now()
		for {
			n, rerr := tresp.Body.Read(buf)
			if n > 0 {
				if _, werr := tf.Write(buf[:n]); werr != nil {
					tf.Close()
					tresp.Body.Close()
					return nil, friendlyUpdateError(werr)
				}
				h.Write(buf[:n])
				got += int64(n)
				if got > (512 << 20) {
					tf.Close()
					tresp.Body.Close()
					return nil, errors.New("pacote excede tamanho máximo permitido")
				}
				if time.Since(lastReport) >= 400*time.Millisecond {
					lastReport = time.Now()
					if totalBytes > 0 {
						progress(fmt.Sprintf("Baixando OpenCode %s (%.0f / %.0f MB)…", latestVer, float64(got)/(1<<20), float64(totalBytes)/(1<<20)))
					} else {
						progress(fmt.Sprintf("Baixando OpenCode %s (%.0f MB)…", latestVer, float64(got)/(1<<20)))
					}
				}
			}
			if rerr == io.EOF {
				break
			}
			if rerr != nil {
				tf.Close()
				tresp.Body.Close()
				return nil, friendlyUpdateError(fmt.Errorf("download interrompido: %w", rerr))
			}
		}
		tresp.Body.Close()
		if err := tf.Close(); err != nil {
			return nil, err
		}

		gotSum := hex.EncodeToString(h.Sum(nil))
		if subtle.ConstantTimeCompare([]byte(gotSum), []byte(wantSum)) != 1 {
			return nil, errors.New("verificação SHA-256 falhou — atualização abortada por segurança")
		}

		progress("Extraindo e validando OpenCode " + latestVer + "…")
		binSize, err := extractOpencodeFromTarGz(tarTmp, binTmp)
		if err != nil {
			return nil, err
		}
		replacements["bin/opencode"] = cpioReplacement{Path: binTmp, Size: binSize, Mode: cpioModeExec}
		binaryUpdated = true
	}

	progress("Gravando atualização na imagem da bolha…")
	// Stage opencode-version.txt.tmp BEFORE modifying guest.cpio so metadata write failures
	// abort cleanly with zero change to guest.cpio.
	verTmp, verDst, err := stageInstalledOpencodeVersion(runtimeDir, latestVer)
	if err != nil {
		return nil, err
	}
	defer os.Remove(verTmp)

	cpioTmp := filepath.Join(runtimeDir, "guest.cpio.tmp")
	if err := buildRewrittenCPIO(guestPath, cpioTmp, replacements); err != nil {
		return nil, friendlyUpdateError(err)
	}
	defer os.Remove(cpioTmp)

	// Transactional swap with rollback: guest.cpio -> .bak, .tmp -> guest.cpio, ver.tmp -> ver.txt
	cpioBak := filepath.Join(runtimeDir, "guest.cpio.bak")
	_ = os.Remove(cpioBak)
	if err := renameWithRetry(guestPath, cpioBak); err != nil {
		return nil, friendlyUpdateError(err)
	}
	if err := renameWithRetry(cpioTmp, guestPath); err != nil {
		_ = renameWithRetry(cpioBak, guestPath)
		return nil, friendlyUpdateError(err)
	}
	if err := renameWithRetry(verTmp, verDst); err != nil {
		// Roll back guest.cpio so image and version file never diverge
		_ = os.Remove(guestPath)
		_ = renameWithRetry(cpioBak, guestPath)
		return nil, friendlyUpdateError(err)
	}
	_ = os.Remove(cpioBak)
	return &updateResult{
		PreviousVersion: prevVer,
		NewVersion:      latestVer,
		BinaryUpdated:   binaryUpdated,
		ProvidersCount:  providersCount,
	}, nil
}
