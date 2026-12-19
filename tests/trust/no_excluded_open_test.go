package trust_test

// Invariant 5 and the binary rule of the repository scan, proven on the real
// binary: a review never opens a tracked file inside a forced-exclusion
// folder, nor a tracked file whose extension marks it as binary, and it opens
// every other tracked file of the repository at most once. The opens are
// recorded with strace; the opens of child processes (git) are not the
// program's own and are left out.

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

// tracedOpen is one open of the program's own processes and the path opened.
var tracedOpen = regexp.MustCompile(`^(\d+)\s+open(?:at)?\((?:AT_FDCWD|-?\d+), "([^"]+)"`)

// tracedExec is one execve and the program it runs.
var tracedExec = regexp.MustCompile(`^(\d+)\s+execve\("([^"]+)"`)

func TestReviewNeverOpensExcludedOrBinaryTrackedFiles(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("strace runs on Linux")
	}
	strace, err := exec.LookPath("strace")
	if err != nil {
		t.Skip("strace not available")
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	s := newSandbox(t)

	// Tracked files the review must never open: one inside each of a few
	// forced-exclusion folders, and binaries by extension. Their content
	// would match a secret pattern if it were ever read.
	never := []string{
		"node_modules/pkg/index.js",
		"node_modules/pkg/package.json",
		"dist/.env",
		"dist/bundle.js",
		"vendor/build/out.js",
		".venv/lib/site.py",
		"assets/logo.png",
		"fonts/face.woff2",
	}
	for _, rel := range never {
		mustMkdir(t, filepath.Dir(filepath.Join(s.repo, rel)))
		mustWrite(t, filepath.Join(s.repo, rel), "export TOKEN="+fakeCommittedToken+"\n")
	}
	// Tracked files it reads, each at most once.
	once := []string{"README.md", "deploy.sh", "wallet.env", "src/app.js"}
	mustMkdir(t, filepath.Join(s.repo, "src"))
	mustWrite(t, filepath.Join(s.repo, "src", "app.js"), "console.log(1)\n")
	gitIn(t, s, append([]string{"add", "-f"}, append(never, "src/app.js")...)...)
	gitIn(t, s, "-c", "user.name=trust", "-c", "user.email=trust@example.invalid", "-c", "maintenance.auto=false", "-c", "gc.auto=0", "commit", "-q", "-m", "more")

	s.initPerson(t)
	s.setRepoRoots(t)
	base := exec.Command(s.binary, "baseline")
	base.Dir, base.Env = s.work, s.env
	if b, err := base.CombinedOutput(); err != nil {
		t.Fatalf("baseline: %v\n%s", err, b)
	}

	out := filepath.Join(t.TempDir(), "review.strace")
	cmd := exec.Command(strace, "-f", "-qq", "-e", "trace=open,openat,execve", "-o", out, s.binary, "run", "--unattended")
	cmd.Dir, cmd.Env = s.work, s.env
	if b, err := cmd.CombinedOutput(); err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			t.Fatalf("review under strace: %v\n%s", err, b)
		}
		t.Logf("review exit %d\n%s", exitErr.ExitCode(), b)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}

	// The pids that ran another program (git) are child processes; the
	// first execve of the trace is rosmarops itself.
	child := map[string]bool{}
	for _, line := range strings.Split(string(raw), "\n") {
		if m := tracedExec.FindStringSubmatch(line); m != nil && m[2] != s.binary {
			child[m[1]] = true
		}
	}
	counts := map[string]int{}
	for _, line := range strings.Split(string(raw), "\n") {
		m := tracedOpen.FindStringSubmatch(line)
		if m == nil || child[m[1]] {
			continue
		}
		counts[m[2]]++
	}
	if len(counts) == 0 {
		t.Fatalf("no open recorded:\n%s", raw)
	}
	for _, rel := range never {
		if n := counts[filepath.Join(s.repo, rel)]; n > 0 {
			t.Errorf("the review opened %s %d times; it must never open it", rel, n)
		}
	}
	for _, rel := range once {
		n := counts[filepath.Join(s.repo, rel)]
		if n == 0 {
			t.Errorf("the review never opened %s: the check proves nothing", rel)
		}
		if n > 1 {
			t.Errorf("the review opened %s %d times; at most once", rel, n)
		}
	}
}

// gitIn runs git in the sandbox repository.
func gitIn(t *testing.T, s *sandbox, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir, cmd.Env = s.repo, s.env
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}
