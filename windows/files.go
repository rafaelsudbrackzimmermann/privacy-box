package main

import (
	"archive/tar"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	maxFileBytes  int64 = 128 << 20 // 128 MiB per single file
	maxTotalBytes int64 = 512 << 20 // 512 MiB total copied into VM tmpfs (1536 MiB RAM)
	maxFileCount  int   = 5000      // max files per bubble
)

type item struct {
	rel  string
	info fs.FileInfo
	data string
}
type selection struct {
	root         string
	items        []item
	skipped      int
	skippedNames []string
	size         int64
}

func demoFiles() *selection {
	s := &selection{items: []item{{rel: "produtos.csv", data: "id,produto,preco\nA,Caju,7\nB,Uva,9\n"}, {rel: "vendas.csv", data: "lote,id,unidades\nSOL78,A,3\nSOL78,B,2\nSOL78,A,1\n"}}}
	for _, x := range s.items {
		s.size += int64(len(x.data))
	}
	return s
}

func stripAccents(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch r {
		case 'á', 'à', 'â', 'ã', 'ä', 'å':
			b.WriteByte('a')
		case 'Á', 'À', 'Â', 'Ã', 'Ä', 'Å':
			b.WriteByte('A')
		case 'é', 'è', 'ê', 'ë':
			b.WriteByte('e')
		case 'É', 'È', 'Ê', 'Ë':
			b.WriteByte('E')
		case 'í', 'ì', 'î', 'ï':
			b.WriteByte('i')
		case 'Í', 'Ì', 'Î', 'Ï':
			b.WriteByte('I')
		case 'ó', 'ò', 'ô', 'õ', 'ö':
			b.WriteByte('o')
		case 'Ó', 'Ò', 'Ô', 'Õ', 'Ö':
			b.WriteByte('O')
		case 'ú', 'ù', 'û', 'ü':
			b.WriteByte('u')
		case 'Ú', 'Ù', 'Û', 'Ü':
			b.WriteByte('U')
		case 'ç':
			b.WriteByte('c')
		case 'Ç':
			b.WriteByte('C')
		case 'ñ':
			b.WriteByte('n')
		case 'Ñ':
			b.WriteByte('N')
		case 'ý', 'ÿ':
			b.WriteByte('y')
		case 'Ý':
			b.WriteByte('Y')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func isASCIILower(b byte) bool { return b >= 'a' && b <= 'z' }
func isASCIIUpper(b byte) bool { return b >= 'A' && b <= 'Z' }

// splitWords strips Portuguese/Latin accents, splits on any non-letter character
// (separators, punctuation, digits) AND on CamelCase transitions (e.g. MinhasSenhas,
// accessToken, APIKey), returning lowercased ASCII letter tokens.
func splitWords(s string) []string {
	clean := stripAccents(s)
	var out []string
	var cur strings.Builder
	flush := func() {
		if cur.Len() > 0 {
			out = append(out, strings.ToLower(cur.String()))
			cur.Reset()
		}
	}
	for i := 0; i < len(clean); i++ {
		c := clean[i]
		if !isASCIILower(c) && !isASCIIUpper(c) {
			flush()
			continue
		}
		if cur.Len() > 0 && isASCIIUpper(c) {
			prev := clean[i-1]
			nextLower := i+1 < len(clean) && isASCIILower(clean[i+1])
			if isASCIILower(prev) || (isASCIIUpper(prev) && nextLower) {
				flush()
			}
		}
		cur.WriteByte(c)
	}
	flush()
	return out
}

func hasSensitiveToken(s string) bool {
	low := strings.ToLower(stripAccents(s))
	scrubbed := strings.ReplaceAll(strings.ReplaceAll(low, "resenha", ""), "desenha", "")
	if strings.Contains(scrubbed, "senha") {
		return true
	}
	toks := splitWords(s)
	for i, tok := range toks {
		switch tok {
		case "cofre", "cofres", "senha", "senhas", "password", "passwords",
			"token", "tokens", "credential", "credentials", "credencial", "credenciais",
			"secret", "secrets", "keyring", "keychain", "wallet", "passwd",
			"apikey", "privatekey", "sshkey":
			return true
		}
		if strings.HasPrefix(tok, "senha") ||
			strings.HasPrefix(tok, "password") ||
			strings.HasPrefix(tok, "cofre") ||
			strings.HasSuffix(tok, "secret") ||
			strings.HasSuffix(tok, "secrets") ||
			strings.HasSuffix(tok, "password") ||
			strings.HasSuffix(tok, "passwords") ||
			strings.HasSuffix(tok, "token") ||
			strings.HasSuffix(tok, "tokens") {
			return true
		}
		if i+1 < len(toks) {
			next := toks[i+1]
			if (tok == "api" || tok == "private" || tok == "access" || tok == "secret" || tok == "ssh") && (next == "key" || next == "keys") {
				return true
			}
			if tok == "id" && (next == "rsa" || next == "ed" || next == "ecdsa" || next == "dsa") {
				return true
			}
		}
	}
	return false
}

func skipName(name string) bool {
	raw := strings.TrimSpace(name)
	n := strings.ToLower(raw)
	if strings.HasPrefix(n, ".") || strings.ContainsAny(n, "\\:\r\n") || n == "" {
		return true
	}
	switch n {
	case "node_modules", "opencode.json", "opencode.jsonc", "agents.md", "claude.md", "gemini.md",
		"desktop.ini", "appdata", "opencode", "thumbs.db", "recovery",
		"system volume information", "$recycle.bin",
		"auth.json", "id_rsa", "id_ed25519", "id_ecdsa", "id_dsa", "passwd", "shadow":
		return true
	}
	if strings.HasPrefix(n, "id_rsa") || strings.HasPrefix(n, "id_ed25519") ||
		strings.HasPrefix(n, "id_ecdsa") || strings.HasPrefix(n, "id_dsa") ||
		strings.HasPrefix(n, "auth.json.") {
		return true
	}
	switch filepath.Ext(n) {
	case ".key", ".pem", ".p12", ".pfx", ".jks", ".ppk", ".kdbx", ".keystore", ".env", ".ovpn", ".rdp", ".lnk", ".url":
		return true
	}
	rawStem := strings.TrimSuffix(raw, filepath.Ext(raw))
	return hasSensitiveToken(rawStem)
}

func isProtectedRoot(dir string) (bool, string) {
	clean := filepath.Clean(dir)
	if !filepath.IsAbs(clean) || filepath.Dir(clean) == clean || strings.HasPrefix(clean, `\\`) {
		return true, "Escolha uma subpasta local de trabalho (não a raiz do disco)."
	}
	if h, err := os.UserHomeDir(); err == nil && h != "" {
		hc := filepath.Clean(h)
		if strings.EqualFold(hc, clean) {
			return true, "Selecione uma pasta de trabalho específica, sem incluir o perfil inteiro."
		}
		// Reject parent of user profiles (e.g. C:\Users or /home)
		hp := filepath.Dir(hc)
		if hp != hc && strings.EqualFold(hp, clean) {
			return true, "Selecione uma pasta de trabalho específica, sem incluir a pasta de usuários inteira."
		}
	}
	if runtime.GOOS == "windows" {
		low := strings.ToLower(clean)
		sameOrUnder := func(envKey string) bool {
			v := strings.TrimSpace(os.Getenv(envKey))
			if v == "" {
				return false
			}
			vc := strings.ToLower(filepath.Clean(v))
			return low == vc || strings.HasPrefix(low, vc+`\`)
		}
		sameExact := func(envKey string) bool {
			v := strings.TrimSpace(os.Getenv(envKey))
			if v == "" {
				return false
			}
			return low == strings.ToLower(filepath.Clean(v))
		}
		if sameOrUnder("WINDIR") || sameOrUnder("SystemRoot") ||
			sameOrUnder("ProgramFiles") || sameOrUnder("ProgramFiles(x86)") ||
			sameOrUnder("ProgramData") {
			return true, "Escolha uma pasta pessoal de trabalho, fora das pastas do sistema do Windows."
		}
		if sameExact("LOCALAPPDATA") || sameExact("APPDATA") {
			return true, "Selecione uma pasta de trabalho específica, sem incluir AppData."
		}
		// Fallback checks even if env vars are missing/customized
		for _, sys := range []string{`c:\windows`, `c:\users`, `c:\program files`, `c:\program files (x86)`, `c:\programdata`} {
			if low == sys || (sys != `c:\users` && strings.HasPrefix(low, sys+`\`)) {
				return true, "Escolha uma pasta pessoal de trabalho, fora das pastas do sistema do Windows."
			}
		}
	} else {
		for _, sys := range []string{"/etc", "/usr", "/var", "/bin", "/sbin", "/lib", "/lib64", "/proc", "/sys", "/dev", "/boot", "/root", "/home"} {
			if clean == sys || (sys != "/home" && strings.HasPrefix(clean, sys+"/")) {
				return true, "Escolha uma subpasta de trabalho, fora das pastas do sistema."
			}
		}
	}
	baseRaw := strings.TrimSpace(filepath.Base(clean))
	base := strings.ToLower(baseRaw)
	if strings.HasPrefix(base, ".") || base == "" || hasSensitiveToken(baseRaw) || base == "appdata" || base == "$recycle.bin" || base == "system volume information" {
		return true, "Escolha uma subpasta de trabalho sem nome reservado ou de segredos."
	}
	return false, ""
}

var (
	errLimitTotal = errors.New("limit_total")
	errLimitFile  = errors.New("limit_file")
	errLimitCount = errors.New("limit_count")
)

func inspect(dir string) (*selection, error) {
	dir = filepath.Clean(dir)
	if blocked, msg := isProtectedRoot(dir); blocked {
		return nil, errors.New(msg)
	}
	fi, err := os.Lstat(dir)
	if err != nil || !fi.IsDir() || specialDir(fi) {
		return nil, errors.New("Não foi possível ler a pasta local. Evite atalhos, junções ou pastas ocultas.")
	}
	s := &selection{root: dir}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, errors.New("Não foi possível abrir a pasta.")
	}
	defer root.Close()
	var bigFileName string
	err = fs.WalkDir(root.FS(), ".", func(name string, d fs.DirEntry, e error) error {
		if name == "." {
			return e
		}
		ignore := func() error {
			s.skipped++
			if len(s.skippedNames) < 5 {
				s.skippedNames = append(s.skippedNames, name)
			}
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if e != nil || skipName(d.Name()) || d.Type()&fs.ModeSymlink != 0 {
			return ignore()
		}
		inf, e := root.Lstat(filepath.FromSlash(name))
		if e != nil {
			return ignore()
		}
		if inf.IsDir() {
			if specialDir(inf) {
				return ignore()
			}
			return nil
		}
		if special(inf) || !inf.Mode().IsRegular() {
			return ignore()
		}
		f, e := root.Open(filepath.FromSlash(name))
		if e != nil {
			return ignore()
		}
		defer f.Close()
		inf, e = f.Stat()
		if e != nil || !inf.Mode().IsRegular() || !single(f, inf) {
			return ignore()
		}
		if inf.Size() > maxFileBytes {
			bigFileName = name
			return errLimitFile
		}
		if len(s.items)+1 > maxFileCount {
			return errLimitCount
		}
		if s.size+inf.Size() > maxTotalBytes {
			return errLimitTotal
		}
		s.items = append(s.items, item{rel: name, info: inf})
		s.size += inf.Size()
		return nil
	})
	if err != nil {
		switch {
		case errors.Is(err, errLimitFile):
			return nil, fmt.Errorf("O arquivo %q passa do limite de 128 MB por arquivo na memória da bolha. Escolha uma subpasta menor.", bigFileName)
		case errors.Is(err, errLimitCount):
			return nil, fmt.Errorf("A pasta tem mais de %d arquivos (limite da bolha em memória). Escolha uma subpasta menor.", maxFileCount)
		case errors.Is(err, errLimitTotal):
			return nil, errors.New("A pasta passa do limite de 512 MB na memória da bolha. Escolha uma subpasta menor.")
		default:
			return nil, errors.New("Não consegui conferir o conteúdo. Escolha uma pasta legível.")
		}
	}
	if len(s.items) == 0 && s.skipped > 0 {
		return nil, fmt.Errorf("Todos os %d itens dessa pasta foram ignorados pelo filtro de segurança (%s). Escolha outra pasta.", s.skipped, strings.Join(s.skippedNames, ", "))
	}
	return s, nil
}

func (s *selection) previewNames(limit int) []string {
	if s == nil || len(s.items) == 0 {
		return nil
	}
	n := len(s.items)
	if n > limit {
		n = limit
	}
	out := make([]string, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, s.items[i].rel)
	}
	return out
}
func (s *selection) write(dst io.Writer) error {
	var root *os.Root
	var err error
	if s.root != "" {
		root, err = os.OpenRoot(s.root)
		if err != nil {
			return err
		}
		defer root.Close()
	}
	tw := tar.NewWriter(dst)
	for _, x := range s.items {
		if err := func() error {
			var src io.Reader = strings.NewReader(x.data)
			n := int64(len(x.data))
			if root != nil {
				path := filepath.FromSlash(x.rel)
				f, e := root.Open(path)
				if e != nil {
					return e
				}
				defer f.Close()
				inf, e := f.Stat()
				if e != nil || !os.SameFile(x.info, inf) || !single(f, inf) || special(inf) || inf.Size() != x.info.Size() || !x.info.ModTime().Equal(inf.ModTime()) {
					return fmt.Errorf("seleção mudou")
				}
				src = f
				n = inf.Size()
			}
			if e := tw.WriteHeader(&tar.Header{Name: x.rel, Mode: 0444, Size: n, Typeflag: tar.TypeReg}); e != nil {
				return e
			}
			_, e := io.CopyN(tw, src, n)
			return e
		}(); err != nil {
			return err
		}
	}
	return tw.Close()
}
