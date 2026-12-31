package repos

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/qtorb/rosmarops/internal/scan/secrets"
)

// TestTrackedCache_AutocrlfWorktreesShare: two worktrees of a repository
// with core.autocrlf=true hold CRLF files whose bytes differ from the LF
// blobs in the index. The cache key is the SHA-256 of the bytes read, so the
// second worktree is served from the cache, with the same findings, and its
// files are not matched again.
func TestTrackedCache_AutocrlfWorktreesShare(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	r := t.TempDir()
	gitT(t, r, "init", "-q")
	writeT(t, filepath.Join(r, "deploy.sh"), "#!/bin/sh\nexport TOKEN="+token(7)+"\necho done\n")
	writeT(t, filepath.Join(r, "README.md"), "demo\nsecond line\n")
	gitT(t, r, "add", "-A")
	gitT(t, r, "commit", "-qm", "init")
	gitT(t, r, "config", "core.autocrlf", "true")

	base := t.TempDir()
	wt1, wt2 := filepath.Join(base, "wt1"), filepath.Join(base, "wt2")
	// gitT forces core.autocrlf=false on its own command line; the checkout
	// must follow the repository's setting, so these run without it.
	for _, wt := range []string{wt1, wt2} {
		cmd := exec.Command("git", "-c", "core.autocrlf=true", "worktree", "add", "-q", "--detach", wt)
		cmd.Dir = r
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("worktree add: %v\n%s", err, out)
		}
	}
	raw, err := os.ReadFile(filepath.Join(wt1, "deploy.sh"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(raw, []byte("\r\n")) {
		t.Fatalf("the worktree has no CRLF lines: the test would prove nothing:\n%q", raw)
	}

	ctx := withCache(context.Background(), newContentCache())
	patterns := secrets.BuiltinPatterns()
	t1, t2 := &repoTrace{}, &repoTrace{}
	f1 := checkTrackedSecrets(withTrace(ctx, t1), wt1, patterns)
	f2 := checkTrackedSecrets(withTrace(ctx, t2), wt2, patterns)
	if len(f1) != 1 {
		t.Fatalf("first worktree: %d findings, want 1", len(f1))
	}
	if t1.blobMisses != 2 || t1.blobHits != 0 {
		t.Errorf("first worktree: %d hits, %d misses; want 0 and 2", t1.blobHits, t1.blobMisses)
	}
	// The second worktree is answered from the cache: by the bytes' hash, or,
	// where the file system's times let the index vouch for the files, by
	// their blob id without reading them. Either way nothing is scanned again.
	if t2.blobHits+t2.blobIDHits != 2 || t2.blobMisses != 0 || t2.filesRead != 0 {
		t.Errorf("second worktree: %d hits, %d by blob id, %d misses, %d scanned; want 2 answered from the cache and none scanned", t2.blobHits, t2.blobIDHits, t2.blobMisses, t2.filesRead)
	}
	if len(f2) != 1 || f1[0].Evidence.Line != f2[0].Evidence.Line || f1[0].Evidence.RedactedPreview != f2[0].Evidence.RedactedPreview {
		t.Errorf("second worktree's findings differ:\n%+v\n%+v", f1, f2)
	}
}
