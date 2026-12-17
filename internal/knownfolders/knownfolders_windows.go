//go:build windows

package knownfolders

import (
	"errors"
	"fmt"
	"syscall"
	"unsafe"

	"github.com/qtorb/rosmarops/internal/winpath"
)

// FOLDERID_Downloads {374DE290-123F-4565-9164-39C4925E467B} and
// FOLDERID_Desktop {B4BFCC3A-DB2C-424C-B029-7FE99A87C641}.
var (
	folderIDDownloads = syscall.GUID{
		Data1: 0x374DE290, Data2: 0x123F, Data3: 0x4565,
		Data4: [8]byte{0x91, 0x64, 0x39, 0xC4, 0x92, 0x5E, 0x46, 0x7B},
	}
	folderIDDesktop = syscall.GUID{
		Data1: 0xB4BFCC3A, Data2: 0xDB2C, Data3: 0x424C,
		Data4: [8]byte{0xB0, 0x29, 0x7F, 0xE9, 0x9A, 0x87, 0xC6, 0x41},
	}
)

// platformFolders asks Windows for the Downloads and Desktop folders with
// SHGetKnownFolderPath, which follows the person's moves (to OneDrive or to
// another drive); never from the environment. A folder Windows does not
// give is empty.
func platformFolders(string) (downloads, desktop string) {
	downloads, _ = knownFolder(&folderIDDownloads)
	desktop, _ = knownFolder(&folderIDDesktop)
	return downloads, desktop
}

// systemDLL loads a DLL by its absolute path in the system folder, never by
// a bare name that Windows would look up first in the program's folder.
func systemDLL(name string) (*syscall.DLL, error) {
	sys := winpath.SystemDir()
	if sys == "" {
		return nil, errors.New("no system directory")
	}
	return syscall.LoadDLL(sys + `\` + name)
}

func knownFolder(id *syscall.GUID) (string, error) {
	shell32, err := systemDLL("shell32.dll")
	if err != nil {
		return "", err
	}
	defer shell32.Release()
	ole32, err := systemDLL("ole32.dll")
	if err != nil {
		return "", err
	}
	defer ole32.Release()
	get, err := shell32.FindProc("SHGetKnownFolderPath")
	if err != nil {
		return "", err
	}
	free, err := ole32.FindProc("CoTaskMemFree")
	if err != nil {
		return "", err
	}
	var p *uint16
	hr, _, _ := get.Call(uintptr(unsafe.Pointer(id)), 0, 0, uintptr(unsafe.Pointer(&p)))
	if p != nil {
		defer func() { _, _, _ = free.Call(uintptr(unsafe.Pointer(p))) }()
	}
	if hr != 0 || p == nil {
		return "", fmt.Errorf("SHGetKnownFolderPath: 0x%x", hr)
	}
	// The path ends at its NUL; Windows paths are at most 32,767 characters.
	n := 0
	for s := unsafe.Slice(p, 32768); n < len(s) && s[n] != 0; n++ {
	}
	return syscall.UTF16ToString(unsafe.Slice(p, n)), nil
}
