//go:build windows

package sandbox

import (
	"context"
	"path/filepath"
	"testing"
)

func TestMissingSource(t *testing.T) {
	if p, e := Start(context.Background(), filepath.Join(t.TempDir(), "missing"), nil); e == nil {
		p.Close()
		p.Wait()
		t.Fatal("missing runtime accepted")
	}
}
