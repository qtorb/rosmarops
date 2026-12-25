package readscope

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func tempDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// Without a limit the package is the standard library.
func TestNoLimitIsTheStandardLibrary(t *testing.T) {
	dir := tempDir(t)
	file := filepath.Join(dir, "a.txt")
	write(t, file, "a")
	if b, err := ReadFile(file); err != nil || string(b) != "a" {
		t.Errorf("ReadFile: %q, %v", b, err)
	}
	if _, err := Stat(file); err != nil {
		t.Errorf("Stat: %v", err)
	}
	if es, err := ReadDir(dir); err != nil || len(es) != 1 {
		t.Errorf("ReadDir: %v, %v", es, err)
	}
	t.Setenv("READSCOPE_TEST", "x")
	if Getenv("READSCOPE_TEST") != "x" {
		t.Error("Getenv does not read the environment")
	}
	if home, err := UserHomeDir(); err != nil || home == NoHome {
		t.Errorf("UserHomeDir: %q, %v", home, err)
	}
	if Limited() || LinksOutside() != nil {
		t.Error("limited without Limit")
	}
}

// With a limit: what is outside the folder does not exist, the person's
// folder is a path that cannot be read, and no variable is set.
func TestLimit(t *testing.T) {
	root, other := tempDir(t), tempDir(t)
	inside, outside := filepath.Join(root, "in", "a.txt"), filepath.Join(other, "b.txt")
	write(t, inside, "a")
	write(t, outside, "b")
	t.Setenv("READSCOPE_TEST", "x")

	release, err := Limit(root)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := ReadFile(inside); err != nil || string(b) != "a" {
		t.Errorf("inside: %q, %v", b, err)
	}
	if es, err := ReadDir(filepath.Join(root, "in")); err != nil || len(es) != 1 {
		t.Errorf("ReadDir inside: %v, %v", es, err)
	}
	for name, err := range map[string]error{
		"ReadFile": second(ReadFile(outside)),
		"Open":     second(Open(outside)),
		"Stat":     second(Stat(outside)),
		"Lstat":    second(Lstat(outside)),
		"ReadDir":  second(ReadDir(other)),
		"parent":   second(ReadDir(filepath.Dir(root))),
		"dotdot":   second(ReadFile(filepath.Join(root, "..", filepath.Base(other), "b.txt"))),
	} {
		if !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("%s outside the folder: %v, want not exist", name, err)
		}
	}
	if _, err := fs.ReadDir(DirFS(other), "."); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("DirFS outside: %v", err)
	}
	if home, _ := UserHomeDir(); home != NoHome {
		t.Errorf("UserHomeDir: %q", home)
	}
	if _, err := Stat(NoHome); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the stand-in user folder can be read: %v", err)
	}
	if v, ok := LookupEnv("READSCOPE_TEST"); ok || v != "" || Getenv("PATH") != "" {
		t.Error("the environment is read under a limit")
	}
	if got := LinksOutside(); len(got) != 0 {
		t.Errorf("links outside: %v, want none (no link was met)", got)
	}
	release()
	if _, err := ReadFile(outside); err != nil || Limited() {
		t.Errorf("after release: %v", err)
	}
}

func second[T any](_ T, err error) error { return err }

// Links: one that stays inside is followed; one that leads outside is not
// opened, is noted once as the link itself, and can still be seen as a link.
func TestLimitLinks(t *testing.T) {
	root, other := tempDir(t), tempDir(t)
	write(t, filepath.Join(root, "real", "a.txt"), "a")
	write(t, filepath.Join(other, "dir", "b.txt"), "b")
	link := func(target, name string) {
		t.Helper()
		if err := os.Symlink(target, filepath.Join(root, name)); err != nil {
			t.Skipf("no symbolic links here: %v", err)
		}
	}
	link(filepath.Join(root, "real"), "abs-in")
	link("real", "rel-in")
	link(filepath.Join(other, "dir"), "abs-out")
	link(filepath.Join("..", filepath.Base(other), "dir", "b.txt"), "rel-out")
	link(filepath.Join(other, "missing"), "dangling-out")
	link("abs-out", "chain-out")
	link("loop", "loop")

	release, err := Limit(root)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	for _, name := range []string{"abs-in", "rel-in"} {
		if b, err := ReadFile(filepath.Join(root, name, "a.txt")); err != nil || string(b) != "a" {
			t.Errorf("%s: %q, %v", name, b, err)
		}
	}
	for _, p := range []string{
		filepath.Join("abs-out", "b.txt"), filepath.Join("abs-out", "not-there"), "abs-out",
		"rel-out", "dangling-out", filepath.Join("chain-out", "b.txt"), "loop",
	} {
		if _, err := ReadFile(filepath.Join(root, p)); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("ReadFile %s: %v, want not exist", p, err)
		}
		if _, err := Stat(filepath.Join(root, p)); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("Stat %s: %v, want not exist", p, err)
		}
	}
	if _, err := ReadDir(filepath.Join(root, "abs-out")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("ReadDir through a link outside: %v", err)
	}
	if info, err := Lstat(filepath.Join(root, "abs-out")); err != nil || info.Mode()&fs.ModeSymlink == 0 {
		t.Errorf("Lstat of the link itself: %v", err)
	}
	want := []string{
		filepath.Join(root, "abs-out"), filepath.Join(root, "dangling-out"), filepath.Join(root, "rel-out"),
	}
	got := LinksOutside()
	if len(got) != len(want) {
		t.Fatalf("links outside: %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("links outside: %v, want %v", got, want)
			break
		}
	}
}
