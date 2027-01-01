//go:build !windows

package knownfolders

import (
	"path/filepath"
	"strings"
	"testing"
)

// user-dirs.dirs as xdg-user-dirs writes it: "$HOME/..." and absolute
// values are read; anything else, and a missing key, keeps the default.
func TestXDGFolders(t *testing.T) {
	const home = "/home/a"
	cases := []struct {
		name, file         string
		downloads, desktop string
	}{
		{"no file", "", home + "/Downloads", home + "/Desktop"},
		{"translated names", "# comment\nXDG_DESKTOP_DIR=\"$HOME/Escritorio\"\nXDG_DOWNLOAD_DIR=\"$HOME/Descargas\"\n", home + "/Descargas", home + "/Escritorio"},
		{"absolute", "XDG_DOWNLOAD_DIR=\"/data/dl\"\n", "/data/dl", home + "/Desktop"},
		{"desktop is home", "XDG_DESKTOP_DIR=\"$HOME/\"\n", home + "/Downloads", home},
		{"unquoted or relative is ignored", "XDG_DOWNLOAD_DIR=$HOME/x\nXDG_DESKTOP_DIR=\"rel/dir\"\n", home + "/Downloads", home + "/Desktop"},
	}
	for _, c := range cases {
		var r *strings.Reader
		if c.file != "" {
			r = strings.NewReader(c.file)
		}
		var dl, dt string
		if r == nil {
			dl, dt = xdgFolders(home, nil)
		} else {
			dl, dt = xdgFolders(home, r)
		}
		if filepath.ToSlash(dl) != c.downloads || filepath.ToSlash(dt) != c.desktop {
			t.Errorf("%s: %q %q, want %q %q", c.name, dl, dt, c.downloads, c.desktop)
		}
	}
}

// On macOS and Linux no application data folder is resolved, so no
// personal-data app's folder is ever asked about.
func TestNoAppFoldersOffWindows(t *testing.T) {
	if a := ResolveApps(); a != (AppFolders{}) {
		t.Errorf("ResolveApps: %+v, want none", a)
	}
}
