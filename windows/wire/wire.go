// Windows QEMU stdio consumes carriage returns. Frame the host-to-guest
// direction before writing to the pipe. Compress only the file import.
package wire

import (
	"errors"
	"io"
)

type Escape struct{ io.Writer }

func (w Escape) Write(p []byte) (int, error) {
	b := make([]byte, 0, len(p))
	for _, c := range p {
		switch c {
		case 13:
			b = append(b, 254, 1)
		case 254:
			b = append(b, 254, 2)
		default:
			b = append(b, c)
		}
	}
	n, e := w.Writer.Write(b)
	if e != nil {
		return 0, e
	}
	if n != len(b) {
		return 0, io.ErrShortWrite
	}
	return len(p), nil
}

type Decode struct {
	io.ReadWriteCloser
	partial bool
}

func Unescape(c io.ReadWriteCloser) *Decode { return &Decode{ReadWriteCloser: c} }
func (r *Decode) Read(p []byte) (int, error) {
	for {
		n, e := r.ReadWriteCloser.Read(p)
		j := 0
		for _, c := range p[:n] {
			if r.partial {
				switch c {
				case 1:
					c = 13
				case 2:
					c = 254
				default:
					return 0, errors.New("bad wire data")
				}
				r.partial = false
			} else if c == 254 {
				r.partial = true
				continue
			}
			p[j] = c
			j++
		}
		if j != 0 || e != nil || n == 0 {
			return j, e
		}
	}
}
