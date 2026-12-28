//go:build windows

// Package winclose closes a RosmarOps window from outside, as a person does
// with its X: it posts WM_CLOSE to the window, which then ends the way the X
// ends it. The journeys use it for a window that a published version never
// lets answer by itself.
package winclose

import (
	"sync"
	"syscall"
	"time"
	"unsafe"
)

var (
	user32               = syscall.NewLazyDLL("user32.dll")
	procEnumWindows      = user32.NewProc("EnumWindows")
	procEnumChildWindows = user32.NewProc("EnumChildWindows")
	procGetWindowTextW   = user32.NewProc("GetWindowTextW")
	procIsWindowVisible  = user32.NewProc("IsWindowVisible")
	procPostMessageW     = user32.NewProc("PostMessageW")
)

const wmClose = 0x0010

// Title is the caption of every RosmarOps window.
const Title = "RosmarOps"

var (
	mu      sync.Mutex
	want    string
	found   []uintptr
	child   bool
	topCB   = syscall.NewCallback(eachTop)
	childCB = syscall.NewCallback(eachChild)
)

func text(h uintptr) string {
	buf := make([]uint16, 512)
	n, _, _ := procGetWindowTextW.Call(h, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return syscall.UTF16ToString(buf[:n])
}

func eachChild(h, _ uintptr) uintptr {
	if text(h) == want {
		child = true
		return 0
	}
	return 1
}

func eachTop(h, _ uintptr) uintptr {
	if v, _, _ := procIsWindowVisible.Call(h); v == 0 || text(h) != Title {
		return 1
	}
	child = false
	procEnumChildWindows.Call(h, childCB, 0)
	if child {
		found = append(found, h)
	}
	return 1
}

// Find is the visible RosmarOps windows that hold a control whose text is
// exactly label.
func Find(label string) []uintptr {
	mu.Lock()
	defer mu.Unlock()
	want, found = label, nil
	procEnumWindows.Call(topCB, 0)
	return found
}

// settle is how long a window is left on the screen before it is closed: a
// window closed before it has painted would count as one that never showed.
const settle = time.Second

// Watch closes each such window once it has been on the screen for a
// second, until stop is closed, and calls closed for each one.
func Watch(label string, stop <-chan struct{}, closed func()) {
	first := map[uintptr]time.Time{}
	done := map[uintptr]bool{}
	t := time.NewTicker(250 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
		}
		for _, h := range Find(label) {
			if done[h] {
				continue
			}
			if _, ok := first[h]; !ok {
				first[h] = time.Now()
			}
			if time.Since(first[h]) < settle {
				continue
			}
			done[h] = true
			procPostMessageW.Call(h, wmClose, 0, 0)
			if closed != nil {
				closed()
			}
		}
	}
}
