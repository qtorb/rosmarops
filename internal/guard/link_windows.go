//go:build windows

package guard

import (
	"errors"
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

// Windows errors of a file another program holds open.
const (
	errorAccessDenied     = syscall.Errno(5)
	errorSharingViolation = syscall.Errno(32)
	errorLockViolation    = syscall.Errno(33)
)

// isLocked reports a file another program holds open without sharing it, or
// with part of it locked.
func isLocked(err error) bool {
	return errors.Is(err, errorSharingViolation) || errors.Is(err, errorLockViolation)
}

// replaceDenied reports a refusal to replace the settings file with the new
// one. The file was just read and the new one created in the same folder, so
// a denial here is the file being open in another program (an agent that
// keeps its settings open), not a missing permission.
func replaceDenied(err error) bool { return errors.Is(err, errorAccessDenied) }
