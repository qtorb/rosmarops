//go:build windows

package guard

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"unsafe"
)

// readMask are the access bits that let an account read a file's content:
// FILE_READ_DATA, GENERIC_READ, GENERIC_ALL and MAXIMUM_ALLOWED.
const readMask = 0x1 | 0x80000000 | 0x10000000 | 0x02000000

// allowedReaders is every SID an allow entry of the file's access list lets
// read the content.
func allowedReaders(t *testing.T, path string) []string {
	t.Helper()
	advapi32, err := systemDLL("advapi32.dll")
	if err != nil {
		t.Fatal(err)
	}
	defer advapi32.Release()
	get, err := advapi32.FindProc("GetNamedSecurityInfoW")
	if err != nil {
		t.Fatal(err)
	}
	p, _ := syscall.UTF16PtrFromString(path)
	var acl *byte
	var sd uintptr
	if r, _, _ := get.Call(uintptr(unsafe.Pointer(p)), seFileObject, daclSecurityInformation,
		0, 0, uintptr(unsafe.Pointer(&acl)), 0, uintptr(unsafe.Pointer(&sd))); r != 0 {
		t.Fatalf("GetNamedSecurityInfoW: error %d", r)
	}
	defer syscall.LocalFree(syscall.Handle(sd))
	if acl == nil {
		t.Fatalf("%s has no access list: everyone can read it", path)
	}
	head := unsafe.Slice(acl, 8)
	b := unsafe.Slice(acl, int(binary.LittleEndian.Uint16(head[2:4])))
	var out []string
	off := 8
	for i := 0; i < int(binary.LittleEndian.Uint16(b[4:6])); i++ {
		typ, size := b[off], int(binary.LittleEndian.Uint16(b[off+2:off+4]))
		if typ == 0 { // ACCESS_ALLOWED_ACE_TYPE
			mask := binary.LittleEndian.Uint32(b[off+4 : off+8])
			sid, err := (*syscall.SID)(unsafe.Pointer(&b[off+8])).String()
			if err != nil {
				t.Fatal(err)
			}
			if mask&readMask != 0 {
				out = append(out, sid)
			}
		}
		off += size
	}
	return out
}

// onlyMe fails if an account other than the one running the test can read
// path.
func onlyMe(t *testing.T, path, me string) {
	t.Helper()
	readers := allowedReaders(t, path)
	if len(readers) == 0 {
		t.Errorf("%s: nobody can read it", path)
	}
	for _, sid := range readers {
		if sid != me {
			t.Errorf("%s: %s can read it (readers %v)", path, sid, readers)
		}
	}
}

// mkdirWith and createWith make a folder or a file with the access list of
// a security descriptor string, as a person's own folders might have.
func mkdirWith(t *testing.T, path, sddl string) {
	t.Helper()
	sd, free, err := sddlSecurity(sddl)
	if err != nil {
		t.Fatal(err)
	}
	defer free()
	p, _ := syscall.UTF16PtrFromString(path)
	sa := syscall.SecurityAttributes{SecurityDescriptor: sd}
	sa.Length = uint32(unsafe.Sizeof(sa))
	if err := syscall.CreateDirectory(p, &sa); err != nil {
		t.Fatal(err)
	}
}

func createWith(t *testing.T, path, sddl string) {
	t.Helper()
	sd, free, err := sddlSecurity(sddl)
	if err != nil {
		t.Fatal(err)
	}
	defer free()
	f, err := createWithSecurity(path, sd)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("{}\n"); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
}

func TestCreateTempACLReadableOnlyByThePerson(t *testing.T) {
	me, err := currentUserSID()
	if err != nil {
		t.Fatal(err)
	}
	// A folder whose new files every account (Everyone) and every local
	// user (Users) could read.
	dir := filepath.Join(t.TempDir(), "open")
	mkdirWith(t, dir, "D:P(A;OICI;FA;;;"+me+")(A;OICI;FR;;;WD)(A;OICI;FR;;;BU)")

	t.Run("the original closed to other accounts", func(t *testing.T) {
		path := filepath.Join(dir, "settings.json")
		createWith(t, path, "D:P(A;;FA;;;"+me+")")
		onlyMe(t, path, me)
		f, err := createTemp(path, 0o600, true)
		if err != nil {
			t.Fatal(err)
		}
		_ = f.Close()
		defer os.Remove(f.Name())
		onlyMe(t, f.Name(), me)
	})

	t.Run("no original", func(t *testing.T) {
		path := filepath.Join(dir, "new.json")
		f, err := createTemp(path, 0o600, false)
		if err != nil {
			t.Fatal(err)
		}
		_ = f.Close()
		defer os.Remove(f.Name())
		onlyMe(t, f.Name(), me)
	})

	t.Run("an atomic write keeps the original's list", func(t *testing.T) {
		path := filepath.Join(dir, "kept.json")
		createWith(t, path, "D:P(A;;FA;;;"+me+")")
		ok := func() error { return nil }
		if err := writeAtomic(path, []byte(`{"a":1}`+"\n"), 0o600, true, ok, nil); err != nil {
			t.Fatal(err)
		}
		onlyMe(t, path, me)
	})
}
