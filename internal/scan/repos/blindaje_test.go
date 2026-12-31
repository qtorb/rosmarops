package repos

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/scan/secrets"
)

// BV-93, B1. These tests prove the hardening invariant: a scan reads a
// repository without ever running a program the repository names, and resolves
// the repository's real hooks directory even while every other git call is
// forbidden from executing hooks.

// TestTrackedSecrets_NoCleanFilterRuns: the tracked-files check reads the
// working tree itself and never asks git whether a file differs from the
// index, because `git ls-files -m` applies the repository's clean filter — a
// program the repository chose. A clean filter that drops a witness file
// proves the point: after the check, the witness is absent, and the secret in
// the modified file is still found.
func TestTrackedSecrets_NoCleanFilterRuns(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the clean filter is a POSIX shell script")
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	r := t.TempDir()
	gitT(t, r, "init", "-q")
	writeT(t, filepath.Join(r, "data.txt"), "one\n")
	gitT(t, r, "add", "data.txt")
	gitT(t, r, "commit", "-qm", "init")

	// A clean filter that writes a witness whenever git runs it.
	witness := filepath.Join(t.TempDir(), "clean-ran")
	clean := filepath.Join(t.TempDir(), "clean.sh")
	writeT(t, clean, "#!/bin/sh\ntouch '"+witness+"'\ncat\n")
	if err := os.Chmod(clean, 0o700); err != nil {
		t.Fatal(err)
	}
	gitT(t, r, "config", "filter.witness.clean", clean)
	writeT(t, filepath.Join(r, ".gitattributes"), "data.txt filter=witness\n")

	// Modify the tracked file so it differs from the index.
	writeT(t, filepath.Join(r, "data.txt"), "one\nTOKEN="+token(1)+"\n")

	ctx := withCache(context.Background(), newContentCache())
	got := checkTrackedSecrets(ctx, r, secrets.BuiltinPatterns())
	if len(got) == 0 {
		t.Error("the secret in the modified file was not found")
	}
	if _, err := os.Stat(witness); err == nil {
		t.Fatal("the repository's clean filter ran during the tracked-files check")
	}
}

// TestTrackedSecrets_ChangedFileIsScannedAgain: the cache key is the content
// read, so a tracked file changed on disk after another checkout scanned the
// committed content is matched on its new bytes, never served the committed
// content's matches.
func TestTrackedSecrets_ChangedFileIsScannedAgain(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	r := t.TempDir()
	gitT(t, r, "init", "-q")
	writeT(t, filepath.Join(r, "a.env"), "TOKEN="+token(1)+"\n")
	gitT(t, r, "add", "a.env")
	gitT(t, r, "commit", "-qm", "init")
	clone := filepath.Join(t.TempDir(), "clone")
	gitT(t, filepath.Dir(clone), "clone", "-q", r, clone)
	// The clone's file now has no secret; the index still names the old blob.
	writeT(t, filepath.Join(clone, "a.env"), "TOKEN=none\n")

	ctx := withCache(context.Background(), newContentCache())
	if got := checkTrackedSecrets(ctx, r, secrets.BuiltinPatterns()); len(got) != 1 {
		t.Fatalf("original: %d findings, want 1", len(got))
	}
	trace := &repoTrace{}
	if got := checkTrackedSecrets(withTrace(ctx, trace), clone, secrets.BuiltinPatterns()); len(got) != 0 {
		t.Errorf("changed clone: %d findings from the cache, want 0", len(got))
	}
	if trace.blobHits != 0 || trace.blobIDHits != 0 {
		t.Errorf("changed content served from the cache: %d hits, %d by blob id", trace.blobHits, trace.blobIDHits)
	}
}

// TestGitHooksDir_HonoursRedirect: gitHooksDir resolves the repository's real
// hooks directory. A normal repository resolves to .git/hooks; a repository
// that redirects core.hooksPath resolves to that directory — the hardening's
// own core.hooksPath override must not mask it (BV-93, B1/P6), or a redirected
// hooks folder would be invisible.
func TestGitHooksDir_HonoursRedirect(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	r := t.TempDir()
	gitT(t, r, "init", "-q")

	dir, err := gitHooksDir(context.Background(), r)
	if err != nil {
		t.Fatalf("gitHooksDir: %v", err)
	}
	if filepath.ToSlash(dir) != ".git/hooks" {
		t.Errorf("normal repo hooks dir = %q, want .git/hooks", dir)
	}

	gitT(t, r, "config", "core.hooksPath", "my-hooks")
	dir, err = gitHooksDir(context.Background(), r)
	if err != nil {
		t.Fatalf("gitHooksDir (redirected): %v", err)
	}
	if filepath.ToSlash(dir) != "my-hooks" {
		t.Errorf("redirected hooks dir = %q, want my-hooks", dir)
	}
}

// TestGitChildEnv_StripsAndControls: the git child environment carries no GIT_*
// inherited from RosmarOps' own environment, and sets the controlled values
// (no system config, empty global config) (BV-93, B1/P5).
func TestGitChildEnv_StripsAndControls(t *testing.T) {
	t.Setenv("GIT_DIR", "/evil/.git")
	t.Setenv("GIT_CONFIG_PARAMETERS", "'core.pager=evil'")
	t.Setenv("GIT_EXEC_PATH", "/evil/exec")
	env := gitChildEnv()
	for _, kv := range env {
		k, _, _ := strings.Cut(kv, "=")
		switch k {
		case "GIT_DIR", "GIT_CONFIG_PARAMETERS", "GIT_EXEC_PATH":
			t.Errorf("inherited %s leaked into the git child env", k)
		}
	}
	want := map[string]bool{
		"GIT_CONFIG_NOSYSTEM=1": false, "GIT_CONFIG_GLOBAL=": false,
		"GIT_OPTIONAL_LOCKS=0": false, "GIT_TERMINAL_PROMPT=0": false,
	}
	for _, kv := range env {
		if _, ok := want[kv]; ok {
			want[kv] = true
		}
	}
	for kv, seen := range want {
		if !seen {
			t.Errorf("git child env missing %q", kv)
		}
	}
}

// TestGitHardening_SignatureAndHooksPath: the signature-verification programs a
// repository could name are emptied on every call (BV-93, B1/P2), and the
// core.hooksPath override is present on a normal call but absent from the base
// set gitHooksDir uses.
func TestGitHardening_SignatureAndHooksPath(t *testing.T) {
	full := strings.Join(gitHardening(), " ")
	for _, want := range []string{
		"log.showSignature=false", "gpg.program=", "gpg.ssh.program=", "gpg.x509.program=",
		"core.hooksPath=" + gitNoHooksPath,
	} {
		if !strings.Contains(full, want) {
			t.Errorf("gitHardening() missing %q: %s", want, full)
		}
	}
	base := strings.Join(gitHardeningBase, " ")
	if strings.Contains(base, "core.hooksPath") {
		t.Errorf("gitHardeningBase must omit core.hooksPath: %s", base)
	}
	for _, want := range []string{"log.showSignature=false", "gpg.program="} {
		if !strings.Contains(base, want) {
			t.Errorf("gitHardeningBase missing %q: %s", want, base)
		}
	}
}
