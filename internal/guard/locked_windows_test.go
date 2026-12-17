//go:build windows

package guard

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// A settings file another program holds open without sharing it is not read
// or replaced: the refusal is ErrLocked, and the file is as it was.
func TestReadSettingsLocked(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	p, _ := syscall.UTF16PtrFromString(path)
	h, err := syscall.CreateFile(p, syscall.GENERIC_READ, 0, nil, syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := readSettings(path); !errors.Is(err, ErrLocked) {
		t.Errorf("read of a locked file: %v, want ErrLocked", err)
	}
	ok := func() error { return nil }
	if err := writeAtomic(path, []byte(`{"a":1}`+"\n"), 0o600, true, ok, nil); !errors.Is(err, ErrLocked) {
		t.Errorf("replace of a locked file: %v, want ErrLocked", err)
	}
	_ = syscall.CloseHandle(h)
	if b, _ := os.ReadFile(path); string(b) != "{}\n" {
		t.Errorf("the locked file changed: %q", b)
	}
}
