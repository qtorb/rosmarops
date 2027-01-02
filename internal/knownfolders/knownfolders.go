// Package knownfolders finds the person's home, Downloads and Desktop
// folders, so a rule can tell when an agent trusts one of them as a whole.
//
// It only resolves the folders' paths. It never lists or opens anything
// inside them: the one file it reads is ~/.config/user-dirs.dirs on Linux,
// where the desktop keeps the names of those folders.
package knownfolders

import (
	"path"
	"path/filepath"
	"runtime"
	"strings"
)

// Folder codes, in the order the report lists them. They are the stable
// codes of the finding's folder parameter and of the catalog labels
// folder.<code>.
const (
	Home      = "home"
	Downloads = "downloads"
	Desktop   = "desktop"
)

// Folders are the person's home, Downloads and Desktop folders. A folder
// that could not be resolved is empty.
type Folders struct {
	Home      string
	Downloads string
	Desktop   string

	// goos decides the case rule of the comparison; empty means the running
	// system. Only tests set it.
	goos string
	// resolve resolves links in a path; nil means filepath.EvalSymlinks.
	resolve func(string) (string, error)
}

// Resolve finds the folders of the running system for the home folder
// given (the same home the rest of the review uses).
func Resolve(home string) Folders {
	if home == "" {
		return Folders{}
	}
	f := Folders{Home: home}
	f.Downloads, f.Desktop = platformFolders(home)
	return f
}

// New builds Folders for a given system with a given link resolver; for
// tests and for callers that already know the paths. A nil resolve means
// no link is resolved.
func New(goos, home, downloads, desktop string, resolve func(string) (string, error)) Folders {
	if resolve == nil {
		resolve = func(p string) (string, error) { return p, nil }
	}
	return Folders{Home: home, Downloads: downloads, Desktop: desktop, goos: goos, resolve: resolve}
}

// Match returns the code of the folder that p names, compared in canonical
// form: separators as "/", no trailing separator, links resolved, and case
// folded on Windows and macOS, whose file systems ignore it by default. Only
// the folder itself matches: a folder inside it does not. When two folders
// are the same (a Desktop set to the home folder), the first in the order
// home, Downloads, Desktop wins.
func (f Folders) Match(p string) (string, bool) {
	c := f.canonical(p)
	if c == "" {
		return "", false
	}
	for _, k := range []struct{ code, path string }{{Home, f.Home}, {Downloads, f.Downloads}, {Desktop, f.Desktop}} {
		if k.path != "" && f.canonical(k.path) == c {
			return k.code, true
		}
	}
	return "", false
}

func (f Folders) system() string {
	if f.goos != "" {
		return f.goos
	}
	return runtime.GOOS
}

// canonical is the form two paths are compared in. Resolving links only
// asks the file system about each element of the path; it never lists a
// folder or opens a file.
func (f Folders) canonical(p string) string {
	p = strings.TrimSpace(p)
	if p == "" {
		return ""
	}
	resolve := f.resolve
	if resolve == nil {
		resolve = filepath.EvalSymlinks
	}
	if r, err := resolve(p); err == nil && r != "" {
		p = r
	}
	goos := f.system()
	p = strings.ReplaceAll(p, `\`, "/")
	p = cleanSlash(p)
	if goos == "windows" || goos == "darwin" {
		p = strings.ToLower(p)
	}
	return p
}

// cleanSlash cleans a "/"-separated path the same way on every system, and
// drops a trailing "/" except on a root ("/" or "c:/").
func cleanSlash(p string) string {
	vol := ""
	if len(p) >= 2 && p[1] == ':' {
		vol, p = p[:2], p[2:]
	}
	if p == "" {
		return vol
	}
	return vol + path.Clean(p)
}

// Inside reports whether p is inside the folder that code names (Home,
// Downloads or Desktop), not the folder itself. The folder is compared in
// canonical form, links resolved; p is only cleaned, never resolved, so
// nothing is asked of the file system about it.
func (f Folders) Inside(code, p string) bool {
	var dir string
	switch code {
	case Home:
		dir = f.Home
	case Downloads:
		dir = f.Downloads
	case Desktop:
		dir = f.Desktop
	}
	if dir == "" || strings.TrimSpace(p) == "" {
		return false
	}
	c := f.plain(p)
	for _, d := range []string{f.canonical(dir), f.plain(dir)} {
		if d == "" {
			continue
		}
		prefix := strings.TrimSuffix(d, "/") + "/"
		if strings.HasPrefix(c, prefix) {
			return true
		}
	}
	return false
}

// plain is canonical without resolving links.
func (f Folders) plain(p string) string {
	p = strings.ReplaceAll(strings.TrimSpace(p), `\`, "/")
	p = cleanSlash(p)
	if g := f.system(); g == "windows" || g == "darwin" {
		p = strings.ToLower(p)
	}
	return p
}

// AppFolders are the folders where Windows apps keep the person's data:
// the roaming and local application data folders and Documents. A folder
// that could not be resolved, or that is on the network, is empty. They are
// only resolved on Windows; elsewhere all three are empty.
type AppFolders struct {
	Roaming   string
	Local     string
	Documents string
}

// ResolveApps finds the running system's AppFolders.
func ResolveApps() AppFolders {
	a := platformAppFolders()
	for _, p := range []*string{&a.Roaming, &a.Local, &a.Documents} {
		if IsUNC(*p) {
			*p = ""
		}
	}
	return a
}

// IsUNC reports a network path by its form: \\server\share, or the same
// with forward slashes (\\?\UNC\… included). Asking about such a path
// would open a connection to that server.
func IsUNC(p string) bool {
	return strings.HasPrefix(p, `\\`) || strings.HasPrefix(p, "//")
}
