//go:build !windows

package guard

import (
	"io/fs"
	"os"
	"syscall"
)

// isLink reports a symbolic link.
func isLink(fi fs.FileInfo) bool { return fi.Mode()&fs.ModeSymlink != 0 }

// ownedByOther refuses a file owned by another account: it is not the
// person's own setting.
func ownedByOther(fi fs.FileInfo) error {
	if st, ok := fi.Sys().(*syscall.Stat_t); ok && int(st.Uid) != os.Geteuid() {
		return ErrManaged
	}
	return nil
}

// isLocked reports a file another program holds open. Only Windows locks
// files that way.
func isLocked(error) bool { return false }

// replaceDenied reports a refusal to replace a file that is in use; only on
// Windows.
func replaceDenied(error) bool { return false }
