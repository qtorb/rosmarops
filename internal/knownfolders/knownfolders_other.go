//go:build !windows

package knownfolders

import (
	"bufio"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// platformFolders are ~/Downloads and ~/Desktop on macOS, and on Linux the
// folders ~/.config/user-dirs.dirs names, with the same defaults.
func platformFolders(home string) (downloads, desktop string) {
	if runtime.GOOS != "linux" {
		return filepath.Join(home, "Downloads"), filepath.Join(home, "Desktop")
	}
	rc := readUserDirs(home)
	if rc == nil {
		return xdgFolders(home, nil)
	}
	defer rc.Close()
	return xdgFolders(home, rc)
}

// maxUserDirs bounds the read of user-dirs.dirs: the real file is a few
// hundred bytes.
const maxUserDirs = 64 << 10

// xdgFolders reads XDG_DOWNLOAD_DIR and XDG_DESKTOP_DIR from
// ~/.config/user-dirs.dirs, the file xdg-user-dirs writes
// (https://www.freedesktop.org/wiki/Software/xdg-user-dirs/). A value is
// "$HOME/<path>" or an absolute path; anything else is ignored. Missing keys
// fall back to ~/Downloads and ~/Desktop.
func xdgFolders(home string, r io.Reader) (downloads, desktop string) {
	downloads, desktop = filepath.Join(home, "Downloads"), filepath.Join(home, "Desktop")
	if r == nil {
		return downloads, desktop
	}
	data, err := io.ReadAll(io.LimitReader(r, maxUserDirs+1))
	if err != nil || len(data) > maxUserDirs {
		return downloads, desktop
	}
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		dir, ok := xdgValue(home, strings.TrimSpace(val))
		if !ok {
			continue
		}
		switch strings.TrimSpace(key) {
		case "XDG_DOWNLOAD_DIR":
			downloads = dir
		case "XDG_DESKTOP_DIR":
			desktop = dir
		}
	}
	return downloads, desktop
}

// xdgValue decodes one value of user-dirs.dirs: a double-quoted
// "$HOME/<path>" or absolute path.
func xdgValue(home, v string) (string, bool) {
	if len(v) < 2 || v[0] != '"' || v[len(v)-1] != '"' {
		return "", false
	}
	v = v[1 : len(v)-1]
	switch {
	case v == "$HOME" || v == "$HOME/":
		return home, true
	case strings.HasPrefix(v, "$HOME/"):
		return filepath.Join(home, v[len("$HOME/"):]), true
	case strings.HasPrefix(v, "/"):
		return filepath.Clean(v), true
	}
	return "", false
}

// readUserDirs opens ~/.config/user-dirs.dirs if it is a regular file; nil
// otherwise.
func readUserDirs(home string) io.ReadCloser {
	p := filepath.Join(home, ".config", "user-dirs.dirs")
	fi, err := os.Lstat(p)
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > maxUserDirs {
		return nil
	}
	fh, err := os.Open(p)
	if err != nil {
		return nil
	}
	return fh
}

// platformAppFolders: the application data folders are only looked for on
// Windows, so on macOS and Linux none is resolved and nothing under them is
// ever asked about.
func platformAppFolders() AppFolders { return AppFolders{} }
