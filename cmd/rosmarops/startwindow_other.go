//go:build !windows

package main

import "io"

// startWindowAvailable: the start window is Windows' own. Elsewhere no
// arguments keeps the double click's review, and rosmarops://run, which only
// the Windows package registers, is refused like any other unknown link.
func startWindowAvailable() bool { return false }

// runStartWindow is never called off Windows: startWindowAvailable is
// false.
func runStartWindow() int { return 1 }

// questionConsoleAvailable: off Windows the start window has no child.
const questionConsoleAvailable = false

func openQuestionConsole() (in, out io.ReadWriteCloser, ok bool) { return nil, nil, false }

func freeQuestionConsole() {}
