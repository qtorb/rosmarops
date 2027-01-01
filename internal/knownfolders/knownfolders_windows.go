//go:build windows

package knownfolders

import (
	"errors"
	"fmt"
	"path/filepath"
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
	// FOLDERID_RoamingAppData {3EB685DB-65F9-4CF6-A03A-E3EF65729F3D},
	// FOLDERID_LocalAppData {F1B32785-6FBA-4FCF-9D55-7B8E7F157091} and
	// FOLDERID_Documents {FDD39AD0-238F-46AF-ADB4-6C85480369C7}.
	folderIDRoamingAppData = syscall.GUID{
		Data1: 0x3EB685DB, Data2: 0x65F9, Data3: 0x4CF6,
		Data4: [8]byte{0xA0, 0x3A, 0xE3, 0xEF, 0x65, 0x72, 0x9F, 0x3D},
	}
	folderIDLocalAppData = syscall.GUID{
		Data1: 0xF1B32785, Data2: 0x6FBA, Data3: 0x4FCF,
		Data4: [8]byte{0x9D, 0x55, 0x7B, 0x8E, 0x7F, 0x15, 0x70, 0x91},
	}
	folderIDDocuments = syscall.GUID{
		Data1: 0xFDD39AD0, Data2: 0x238F, Data3: 0x46AF,
		Data4: [8]byte{0xAD, 0xB4, 0x6C, 0x85, 0x48, 0x03, 0x69, 0xC7},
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

// platformAppFolders asks Windows for the roaming and local application
// data folders and Documents with SHGetKnownFolderPath, never from the
// environment. A folder on a network drive is dropped: asking about a path
// there would open a connection to the server.
func platformAppFolders() AppFolders {
	var a AppFolders
	for _, k := range []struct {
		id  *syscall.GUID
		out *string
	}{{&folderIDRoamingAppData, &a.Roaming}, {&folderIDLocalAppData, &a.Local}, {&folderIDDocuments, &a.Documents}} {
		if p, err := knownFolder(k.id); err == nil && !onNetworkDrive(p) {
			*k.out = p
		}
	}
	return a
}

// driveRemote is GetDriveTypeW's DRIVE_REMOTE.
const driveRemote = 4

// onNetworkDrive reports a path on a mapped network drive. It asks only
// about the drive's root, which Windows answers from its own table without
// reaching the server. A UNC path is dropped by its form, in ResolveApps.
func onNetworkDrive(p string) bool {
	vol := filepath.VolumeName(p)
	if len(vol) != 2 || vol[1] != ':' {
		return false
	}
	kernel32, err := systemDLL("kernel32.dll")
	if err != nil {
		return true // cannot tell: treated as the network
	}
	defer kernel32.Release()
	get, err := kernel32.FindProc("GetDriveTypeW")
	if err != nil {
		return true
	}
	root, err := syscall.UTF16PtrFromString(vol + `\`)
	if err != nil {
		return true
	}
	t, _, _ := get.Call(uintptr(unsafe.Pointer(root)))
	return t == driveRemote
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
