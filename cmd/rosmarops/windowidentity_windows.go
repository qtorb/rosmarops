//go:build windows

package main

import (
	"io"

	"github.com/qtorb/rosmarops/internal/winpkg"
)

// writeWindow sends a window's script with this process's taskbar identity
// (writeWindowWith).
func writeWindow(w io.Writer, script string) error {
	return writeWindowWith(w, script, winpkg.Window())
}
