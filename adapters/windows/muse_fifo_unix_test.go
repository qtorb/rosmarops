//go:build !windows

package windows

import "syscall"

func museMkfifo(p string) error { return syscall.Mkfifo(p, 0o600) }
