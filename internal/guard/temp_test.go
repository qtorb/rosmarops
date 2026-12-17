//go:build !windows

package guard

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCreateTempHasTheOriginalsMode(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	for _, mode := range []os.FileMode{0o600, 0o640} {
		f, err := createTemp(path, mode, true)
		if err != nil {
			t.Fatal(err)
		}
		fi, err := f.Stat()
		if err != nil {
			t.Fatal(err)
		}
		_ = f.Close()
		if got := fi.Mode().Perm(); got != mode {
			t.Errorf("mode %o, want %o", got, mode)
		}
		if filepath.Dir(f.Name()) != dir || !strings.HasPrefix(filepath.Base(f.Name()), ".settings.json.rosmarops-") {
			t.Errorf("temporary file %s", f.Name())
		}
		_ = os.Remove(f.Name())
	}
}
