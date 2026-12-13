package flowise

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// theKey is an obviously fake Flowise key. The scanner never opens the file
// that holds it, so it can never reach any output.
const theKey = "FAKE-flowise-encryption-key-0123456789NEVER-LEAKED"

func writeFlowise(t *testing.T, withKey, withDB bool) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), ".flowise")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if withKey {
		if err := os.WriteFile(filepath.Join(dir, KeyFile), []byte(theKey), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if withDB {
		if err := os.WriteFile(filepath.Join(dir, DBFile), []byte("SQLite format 3\x00"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestScan_KeyWithData(t *testing.T) {
	dir := writeFlowise(t, true, true)
	res, errs := Scan(dir)
	if len(errs) != 0 {
		t.Fatalf("errors: %v", errs)
	}
	if !res.Present || !res.KeyPresent || !res.DBPresent || !res.KeyAndData() {
		t.Fatalf("want present, key, database and both together, got %+v", res)
	}
	if res.Path != dir || res.KeyPath != filepath.Join(dir, KeyFile) {
		t.Fatalf("paths: %+v", res)
	}
	if runtime.GOOS != "windows" && (res.KeyMode != "0600" || res.KeyOwner != "current_user") {
		t.Fatalf("owner and mode: %q %q", res.KeyOwner, res.KeyMode)
	}
}

func TestScan_DBOnly(t *testing.T) {
	res, errs := Scan(writeFlowise(t, false, true))
	if len(errs) != 0 {
		t.Fatalf("errors: %v", errs)
	}
	if !res.Present || res.KeyPresent || !res.DBPresent || res.KeyAndData() {
		t.Fatalf("database only: %+v", res)
	}
}

func TestScan_KeyOnly(t *testing.T) {
	res, _ := Scan(writeFlowise(t, true, false))
	if !res.Present || !res.KeyPresent || res.DBPresent || res.KeyAndData() {
		t.Fatalf("key only: %+v", res)
	}
}

func TestScan_FolderAbsent(t *testing.T) {
	res, errs := Scan(filepath.Join(t.TempDir(), ".flowise"))
	if len(errs) != 0 || res.Present || res.KeyAndData() {
		t.Fatalf("absent folder: %+v %v", res, errs)
	}
	if res, errs := Scan(""); len(errs) != 0 || res.Present {
		t.Fatalf("empty path: %+v %v", res, errs)
	}
}

// A folder named like the key is not the key: only a regular file counts.
func TestScan_KeyIsAFolder(t *testing.T) {
	dir := writeFlowise(t, false, true)
	if err := os.Mkdir(filepath.Join(dir, KeyFile), 0o700); err != nil {
		t.Fatal(err)
	}
	if res, _ := Scan(dir); res.KeyPresent || res.KeyAndData() {
		t.Fatalf("a folder counted as the key: %+v", res)
	}
}

// The key file is never opened: a key the program could not read is found
// all the same, and its value appears nowhere in the result.
func TestScan_KeyNeverOpened(t *testing.T) {
	dir := writeFlowise(t, true, true)
	if runtime.GOOS != "windows" {
		if err := os.Chmod(filepath.Join(dir, KeyFile), 0); err != nil {
			t.Fatal(err)
		}
	}
	res, errs := Scan(dir)
	if len(errs) != 0 || !res.KeyAndData() {
		t.Fatalf("an unreadable key must still be found by its metadata: %+v %v", res, errs)
	}
	if runtime.GOOS != "windows" && res.KeyMode != "0000" {
		t.Fatalf("mode: %q", res.KeyMode)
	}
	if s := strings.Join([]string{res.Path, res.KeyPath, res.KeyOwner, res.KeyMode}, " "); strings.Contains(s, theKey) {
		t.Fatal("the key's value reached the result")
	}
}
