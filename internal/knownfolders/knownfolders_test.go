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

// Inside is true for a path below the folder, never for the folder itself
// or a sibling that shares its prefix; case folds on Windows only.
func TestInside(t *testing.T) {
	lin := New("linux", "/home/a", "/home/a/Downloads", "", nil)
	for p, want := range map[string]bool{
		"/home/a/AppData/Roaming/Signal": true, "/home/a/x/": true, "/home/a": false, "/home/a/": false,
		"/home/ab/x": false, "/home/A/x": false, "": false, "/other": false,
	} {
		if got := lin.Inside(Home, p); got != want {
			t.Errorf("linux %q: %v, want %v", p, got, want)
		}
	}
	if lin.Inside(Desktop, "/home/a/Desktop/x") {
		t.Error("an unresolved Desktop contains nothing")
	}
	if !lin.Inside(Downloads, "/home/a/Downloads/x") || lin.Inside("other", "/home/a/x") {
		t.Error("Downloads or an unknown code")
	}
	win := New("windows", `C:\Users\A`, "", "", nil)
	for p, want := range map[string]bool{
		`C:\Users\A\AppData\Roaming\Signal`: true, `c:/users/a/documents/Outlook Files`: true,
		`D:\Documents\Outlook Files`: false, `C:\Users\AB\x`: false,
	} {
		if got := win.Inside(Home, p); got != want {
			t.Errorf("windows %q: %v, want %v", p, got, want)
		}
	}
	// A folder reached through a link: its resolved form also counts.
	res := New("linux", "/link/a", "", "", func(p string) (string, error) {
		if p == "/link/a" {
			return "/real/a", nil
		}
		return p, nil
	})
	if !res.Inside(Home, "/real/a/x") || !res.Inside(Home, "/link/a/x") {
		t.Error("link and resolved form")
	}
}

// A network path is told by its form alone.
func TestIsUNC(t *testing.T) {
	for p, want := range map[string]bool{
		`\\server\share\Documents`: true, `\\?\UNC\server\share`: true, "//server/share": true,
		`C:\Users\A`: false, "/home/a": false, "": false,
	} {
		if got := IsUNC(p); got != want {
			t.Errorf("%q: %v, want %v", p, got, want)
		}
	}
}
