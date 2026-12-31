//go:build windows

package main

import (
	"io"

	"github.com/qtorb/rosmarops/internal/winpkg"
)

// writeHarnessIdentity sends the taskbar identity line a window script reads
// first (winpkg.TaskbarScript), for the tests that run a window's script
// from a file, as writeWindow does for the real windows.
func writeHarnessIdentity(stdin io.Writer) {
	_, _ = io.WriteString(stdin, winpkg.Window().Line()+"\n")
}
