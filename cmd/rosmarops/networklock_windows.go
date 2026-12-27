//go:build windows

package main

import (
	"syscall"
	"unsafe"
)

// networkWindowMutex names the lock that keeps one «Scan my network» window
// at a time on this computer, for this user's session. It is a named
// kernel object that Windows removes when the program ends: nothing is
// written to disk or to the registry.
const networkWindowMutex = `Local\RosmarOps.ScanMyNetwork`

// errorAlreadyExists is ERROR_ALREADY_EXISTS.
const errorAlreadyExists = 183

// lockNetworkWindow takes the lock; false when another «Scan my network»
// is already open, or the lock cannot be made. release gives it back.
// https://learn.microsoft.com/windows/win32/api/synchapi/nf-synchapi-createmutexw
func lockNetworkWindow() (release func(), ok bool) {
	k := syscall.NewLazyDLL("kernel32.dll")
	create, closeHandle := k.NewProc("CreateMutexW"), k.NewProc("CloseHandle")
	if create.Find() != nil || closeHandle.Find() != nil {
		return func() {}, false
	}
	name, err := syscall.UTF16PtrFromString(networkWindowMutex)
	if err != nil {
		return func() {}, false
	}
	h, _, callErr := create.Call(0, 0, uintptr(unsafe.Pointer(name)))
	if h == 0 {
		return func() {}, false
	}
	if errno, isErrno := callErr.(syscall.Errno); isErrno && errno == errorAlreadyExists {
		_, _, _ = closeHandle.Call(h)
		return func() {}, false
	}
	return func() { _, _, _ = closeHandle.Call(h) }, true
}

// leaveOwnConsole closes the program's own console when it came from the
// report's link: Windows gives the link a console of its own, and the
// conversation is all in the window. A console the person typed in is left
// as it is.
func leaveOwnConsole() {
	if ownConsole() {
		freeConsole()
	}
}
