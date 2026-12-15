package knownfolders

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// Only the folder itself matches, in canonical form: slashes, a trailing
// separator, and case on Windows and macOS but not on Linux.
func TestMatch(t *testing.T) {
	lin := New("linux", "/home/a", "/home/a/Downloads", "/home/a/Desktop", nil)
	for p, want := range map[string]string{
		"/home/a": "home", "/home/a/": "home", "/home/a/Downloads": "downloads", "/home/a/Desktop/": "desktop",
		"/home/a/code": "", "/home/a/Downloads/x": "", "/home/A": "", "/home": "", "": "",
	} {
		if got, _ := lin.Match(p); got != want {
			t.Errorf("linux %q: %q, want %q", p, got, want)
		}
	}
	win := New("windows", `C:\Users\A`, `D:\Downloads`, `C:\Users\A\OneDrive\Desktop`, nil)
	for p, want := range map[string]string{
		`C:\Users\A`: "home", "c:/users/a/": "home", `d:\downloads`: "downloads", "C:/Users/a/OneDrive/Desktop": "desktop",
		`C:\Users\A\Downloads`: "", `C:\Users\A\code`: "",
	} {
		if got, _ := win.Match(p); got != want {
			t.Errorf("windows %q: %q, want %q", p, got, want)
		}
	}
	mac := New("darwin", "/Users/a", "/Users/a/Downloads", "/Users/a/Desktop", nil)
	if got, _ := mac.Match("/users/A/downloads"); got != "downloads" {
		t.Errorf("darwin: case not folded: %q", got)
	}
}

// Links are resolved on both sides: a trusted folder written through a link
// to Downloads is Downloads.
func TestMatchResolvesLinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symbolic links need a privilege on Windows")
	}
	home := t.TempDir()
	real := filepath.Join(home, "Downloads")
	if err := os.Mkdir(real, 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(home, "dl")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	f := Resolve(home)
	if got, _ := f.Match(link); got != Downloads {
		t.Errorf("a link to Downloads: %q, want downloads", got)
	}
	if got, _ := f.Match(filepath.Join(home, "missing")); got != "" {
		t.Errorf("a missing folder: %q", got)
	}
}
