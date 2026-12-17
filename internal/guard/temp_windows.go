//go:build windows

package guard

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"syscall"
	"unsafe"

	"github.com/qtorb/rosmarops/internal/winpath"
)

const (
	seFileObject              = 1
	daclSecurityInformation   = 0x4
	seDACLProtected           = 0x1000
	sddlRevision1             = 1
	errorFileExists           = syscall.Errno(80)
	fileAttributeNormal       = 0x80
	createNew                 = 1
	genericRead, genericWrite = 0x80000000, 0x40000000
)

// systemDLL loads a DLL by its absolute path in the system folder, never by a
// bare name that Windows would look up first in the program's folder.
func systemDLL(name string) (*syscall.DLL, error) {
	sys := winpath.SystemDir()
	if sys == "" {
		return nil, errors.New("no system directory")
	}
	return syscall.LoadDLL(sys + `\` + name)
}

// createTemp creates the temporary file of an atomic write of path already
// with its final access list, passed to CreateFile, so the settings it holds,
// which can include keys, are never readable by more accounts than the
// original allowed, not even for an instant. The file is never created with
// the folder's default access and narrowed afterwards.
//
// The access list is the original's own, protected: the folder's inheritable
// entries are not added, so a file the person had closed to other accounts
// stays closed in a folder that is open. For a file that does not exist yet,
// it is a list that gives access only to the person running RosmarOps.
// After the rename the settings file keeps that list.
func createTemp(path string, _ fs.FileMode, exists bool) (*os.File, error) {
	sd, free, err := tempSecurity(path, exists)
	if err != nil {
		return nil, fmt.Errorf("guard: access list: %w", err)
	}
	defer free()
	for range 10 {
		name, err := tempName(path)
		if err != nil {
			return nil, fmt.Errorf("guard: %w", err)
		}
		f, err := createWithSecurity(name, sd)
		if errors.Is(err, errorFileExists) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("guard: %w", err)
		}
		return f, nil
	}
	return nil, fmt.Errorf("guard: %w", fs.ErrExist)
}

// createWithSecurity creates a new file with the security descriptor sd.
func createWithSecurity(name string, sd uintptr) (*os.File, error) {
	p, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return nil, err
	}
	sa := syscall.SecurityAttributes{SecurityDescriptor: sd}
	sa.Length = uint32(unsafe.Sizeof(sa))
	h, err := syscall.CreateFile(p, genericRead|genericWrite, 0, &sa, createNew, fileAttributeNormal, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(h), name), nil
}

// tempSecurity is the security descriptor for the temporary file of path, and
// the function that frees it.
func tempSecurity(path string, exists bool) (uintptr, func(), error) {
	if !exists {
		return personOnly()
	}
	advapi32, err := systemDLL("advapi32.dll")
	if err != nil {
		return 0, nil, err
	}
	get, err := advapi32.FindProc("GetNamedSecurityInfoW")
	if err != nil {
		advapi32.Release()
		return 0, nil, err
	}
	setControl, err := advapi32.FindProc("SetSecurityDescriptorControl")
	if err != nil {
		advapi32.Release()
		return 0, nil, err
	}
	p, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		advapi32.Release()
		return 0, nil, err
	}
	var dacl, sd uintptr
	r, _, _ := get.Call(uintptr(unsafe.Pointer(p)), seFileObject, daclSecurityInformation,
		0, 0, uintptr(unsafe.Pointer(&dacl)), 0, uintptr(unsafe.Pointer(&sd)))
	free := func() {
		if sd != 0 {
			_, _ = syscall.LocalFree(syscall.Handle(sd))
		}
		advapi32.Release()
	}
	if r != 0 {
		free()
		return 0, nil, fmt.Errorf("GetNamedSecurityInfoW: error %d", r)
	}
	if dacl == 0 {
		// A file with no access list at all is open to everyone; the
		// temporary file is not: only the person.
		free()
		return personOnly()
	}
	if ok, _, e := setControl.Call(sd, seDACLProtected, seDACLProtected); ok == 0 {
		free()
		return 0, nil, fmt.Errorf("SetSecurityDescriptorControl: %w", e)
	}
	return sd, free, nil
}

// personOnly is a security descriptor whose protected access list gives full
// access only to the account running RosmarOps.
func personOnly() (uintptr, func(), error) {
	sid, err := currentUserSID()
	if err != nil {
		return 0, nil, err
	}
	return sddlSecurity("D:P(A;;FA;;;" + sid + ")")
}

// currentUserSID is the SID of the account running RosmarOps, from the
// process token.
func currentUserSID() (string, error) {
	tok, err := syscall.OpenCurrentProcessToken()
	if err != nil {
		return "", err
	}
	defer tok.Close()
	u, err := tok.GetTokenUser()
	if err != nil {
		return "", err
	}
	return u.User.Sid.String()
}

// sddlSecurity converts a security descriptor string into a security
// descriptor, with the function that frees it.
func sddlSecurity(sddl string) (uintptr, func(), error) {
	advapi32, err := systemDLL("advapi32.dll")
	if err != nil {
		return 0, nil, err
	}
	conv, err := advapi32.FindProc("ConvertStringSecurityDescriptorToSecurityDescriptorW")
	if err != nil {
		advapi32.Release()
		return 0, nil, err
	}
	s, err := syscall.UTF16PtrFromString(sddl)
	if err != nil {
		advapi32.Release()
		return 0, nil, err
	}
	var sd uintptr
	if ok, _, e := conv.Call(uintptr(unsafe.Pointer(s)), sddlRevision1, uintptr(unsafe.Pointer(&sd)), 0); ok == 0 {
		advapi32.Release()
		return 0, nil, fmt.Errorf("ConvertStringSecurityDescriptorToSecurityDescriptorW: %w", e)
	}
	return sd, func() {
		_, _ = syscall.LocalFree(syscall.Handle(sd))
		advapi32.Release()
	}, nil
}
