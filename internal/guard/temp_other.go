//go:build !windows

package guard

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
)

// createTemp creates the temporary file of an atomic write of path already
// with the original's mode (mode), so the settings it holds, which can include
// keys, are never readable by more accounts than the original allowed, not
// even for an instant. The file is never created with the default mode and
// narrowed afterwards. When the umask removed bits the original has, they are
// put back before any byte is written, so the file ends with the original's
// mode and never with more.
func createTemp(path string, mode fs.FileMode, _ bool) (*os.File, error) {
	for range 10 {
		name, err := tempName(path)
		if err != nil {
			return nil, fmt.Errorf("guard: %w", err)
		}
		f, err := os.OpenFile(name, os.O_RDWR|os.O_CREATE|os.O_EXCL, mode)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("guard: %w", err)
		}
		fi, err := f.Stat()
		if err == nil && fi.Mode().Perm() != mode {
			err = f.Chmod(mode)
		}
		if err != nil {
			_ = f.Close()
			_ = os.Remove(name)
			return nil, fmt.Errorf("guard: %w", err)
		}
		return f, nil
	}
	return nil, fmt.Errorf("guard: %w", fs.ErrExist)
}
