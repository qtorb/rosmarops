//go:build windows

package guard

import (
	"io/fs"
	"syscall"
)

// isLink reports a symbolic link, a junction or any other reparse point
// (OneDrive placeholders included).
func isLink(fi fs.FileInfo) bool {
	if fi.Mode()&(fs.ModeSymlink|fs.ModeIrregular) != 0 {
		return true
	}
	if d, ok := fi.Sys().(*syscall.Win32FileAttributeData); ok {
		return d.FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0
	}
	return false
}

// ownedByOther: on Windows the file must be inside the person's own folder
// (checkPath); the owner itself is not read.
func ownedByOther(fs.FileInfo) error { return nil }
