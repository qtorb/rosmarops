// Package readscope is the one door the agent readers use to reach the file
// system. In an ordinary review it is the standard library and nothing else.
// In a repository review (`rosmarops repo`) it is limited to one folder: a
// path outside it does not exist for the readers, and a symbolic link inside
// it whose target is outside is noted and never opened. The readers were
// written for a whole computer, so the limit is set here, once, instead of in
// each of them.
package readscope

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// scope is the folder a repository review may read, as given and with its
// own links resolved, and the links found leaving it.
type scope struct {
	root, real string
	mu         sync.Mutex
	outside    map[string]bool
}

var (
	mu      sync.RWMutex
	current *scope
)

// Limit makes root the only folder the readers can read until the returned
// function is called. root must exist.
func Limit(root string) (release func(), err error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return nil, err
	}
	mu.Lock()
	current = &scope{root: filepath.Clean(abs), real: real, outside: map[string]bool{}}
	mu.Unlock()
	return func() {
		mu.Lock()
		current = nil
		mu.Unlock()
	}, nil
}

// LinksOutside are the paths inside the limited folder that were asked for
// and lead outside it through a symbolic link, sorted. They were not opened.
func LinksOutside() []string {
	mu.RLock()
	s := current
	mu.RUnlock()
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]string, 0, len(s.outside))
	for p := range s.outside {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

// within reports that p is dir or below it.
func within(p, dir string) bool {
	rel, err := filepath.Rel(dir, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

func notExist(op, path string) error {
	return &fs.PathError{Op: op, Path: path, Err: fs.ErrNotExist}
}

// check answers nil when path may be read. final says whether the last
// element is followed if it is a link (Stat, ReadFile, Open, ReadDir) or not
// (Lstat).
func check(op, path string, final bool) error {
	mu.RLock()
	s := current
	mu.RUnlock()
	if s == nil {
		return nil
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return notExist(op, path)
	}
	abs = filepath.Clean(abs)
	if !s.holds(abs) {
		return notExist(op, path)
	}
	if !final {
		// Lstat does not follow the last element: only the folder it is in.
		abs = filepath.Dir(abs)
		if !s.holds(abs) {
			return nil // the folder itself
		}
	}
	if link, leaves := s.leaves(abs); leaves {
		if link != "" {
			s.mu.Lock()
			s.outside[link] = true
			s.mu.Unlock()
		}
		return notExist(op, path)
	}
	return nil
}

// holds reports that p is written as a path of the limited folder.
func (s *scope) holds(p string) bool { return within(p, s.root) || within(p, s.real) }

// maxLinks is how many links one path may go through.
const maxLinks = 40

// leaves reports that following p, a path of the folder, leads outside it,
// and through which link. It walks p one element at a time and reads where
// each link points without ever asking the system about the target: a link
// that points outside is refused before anything outside is touched, even
// to see whether it exists.
func (s *scope) leaves(p string) (link string, leaves bool) {
	base := s.root
	if !within(p, base) {
		base = s.real
	}
	rel, err := filepath.Rel(base, p)
	if err != nil {
		return p, true
	}
	rest := strings.Split(rel, string(filepath.Separator))
	at, links := s.real, 0
	for len(rest) > 0 {
		part := rest[0]
		rest = rest[1:]
		if part == "." || part == "" {
			continue
		}
		next := filepath.Join(at, part)
		if !within(next, s.real) {
			return next, true
		}
		info, err := os.Lstat(next)
		if err != nil {
			return "", false // not there: nothing further to follow
		}
		if info.Mode()&(os.ModeSymlink|os.ModeIrregular) == 0 {
			at = next
			continue
		}
		// A symbolic link, or on Windows a junction or another reparse point.
		target, err := os.Readlink(next)
		if links++; err != nil || links > maxLinks {
			// A link that cannot be read, or links that go round in a
			// circle: not followed, and not a link outside either.
			return "", true
		}
		if !filepath.IsAbs(target) {
			target = filepath.Join(at, target)
		}
		target = filepath.Clean(target)
		if !within(target, s.real) {
			return next, true
		}
		into, err := filepath.Rel(s.real, target)
		if err != nil {
			return next, true
		}
		rest = append(strings.Split(into, string(filepath.Separator)), rest...)
		at = s.real
	}
	return "", false
}

// ReadFile is os.ReadFile within the limit.
func ReadFile(path string) ([]byte, error) {
	if err := check("open", path, true); err != nil {
		return nil, err
	}
	return os.ReadFile(path)
}

// Open is os.Open within the limit.
func Open(path string) (*os.File, error) {
	if err := check("open", path, true); err != nil {
		return nil, err
	}
	return os.Open(path)
}

// Stat is os.Stat within the limit.
func Stat(path string) (fs.FileInfo, error) {
	if err := check("stat", path, true); err != nil {
		return nil, err
	}
	return os.Stat(path)
}

// Lstat is os.Lstat within the limit: a link that leads outside can still be
// seen as a link, since seeing it opens nothing.
func Lstat(path string) (fs.FileInfo, error) {
	if err := check("lstat", path, false); err != nil {
		return nil, err
	}
	return os.Lstat(path)
}

// ReadDir is os.ReadDir within the limit.
func ReadDir(path string) ([]fs.DirEntry, error) {
	if err := check("open", path, true); err != nil {
		return nil, err
	}
	return os.ReadDir(path)
}

// WalkDir is filepath.WalkDir within the limit. WalkDir does not follow the
// links it finds; what a walk function reads goes through this package too.
func WalkDir(root string, fn fs.WalkDirFunc) error {
	if err := check("lstat", root, true); err != nil {
		return fn(root, nil, err)
	}
	return filepath.WalkDir(root, fn)
}

// DirFS is os.DirFS within the limit: a folder that may not be read is an
// empty file system.
func DirFS(dir string) fs.FS {
	if err := check("open", dir, true); err != nil {
		return noFS{}
	}
	return os.DirFS(dir)
}

// noFS is a file system with nothing in it.
type noFS struct{}

func (noFS) Open(name string) (fs.File, error) { return nil, notExist("open", name) }

// NoHome is the user folder the readers are given while the limit is set: a
// path that is outside every folder a review can be limited to, so nothing
// under it is ever read.
var NoHome = filepath.Join(string(filepath.Separator)+"rosmarops-no-home", "repository-review")

// Limited reports that the readers are limited to one folder.
func Limited() bool {
	mu.RLock()
	defer mu.RUnlock()
	return current != nil
}

// UserHomeDir is os.UserHomeDir, or NoHome while the limit is set: a
// repository review never learns where the person's folder is.
func UserHomeDir() (string, error) {
	if Limited() {
		return NoHome, nil
	}
	return os.UserHomeDir()
}

// LookupEnv is os.LookupEnv; while the limit is set no variable is set. A
// runner's environment holds tokens and paths that are not the repository's.
func LookupEnv(name string) (string, bool) {
	if Limited() {
		return "", false
	}
	return os.LookupEnv(name)
}

// Getenv is os.Getenv; while the limit is set every variable is empty.
func Getenv(name string) string {
	v, _ := LookupEnv(name)
	return v
}
