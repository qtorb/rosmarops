package repos

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

const teamRemoteClean = "github.com/team/config"

// teamRepoT is a committed repository whose origin is the team's, with a
// token in the address, and the given files committed.
func teamRepoT(t *testing.T, remote string, files map[string]string) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	r := t.TempDir()
	gitT(t, r, "init", "-q")
	gitT(t, r, "remote", "add", "origin", remote)
	for p, c := range files {
		writeT(t, filepath.Join(r, filepath.FromSlash(p)), c)
		gitT(t, r, "add", "--", p)
	}
	gitT(t, r, "commit", "-qm", "init")
	return r
}

var teamFiles = map[string]string{
	"CLAUDE.md":             "# rules\nuse tabs\n",
	".mcp.json":             "{}\n",
	".claude/settings.json": "{\"permissions\":{}}\n",
	"README.md":             "hello\n",
}

func runTeamCheck(t *testing.T, r string) *TeamRepo {
	t.Helper()
	trace := &repoTrace{}
	ctx := withTrace(context.Background(), trace)
	tr := checkTeamRepository(ctx, r, map[string]bool{teamRemoteClean: true})
	if f := trace.failedCheckNames(); len(f) != 0 {
		t.Fatalf("failed checks: %v", f)
	}
	return tr
}

func TestTeamRepo_Fires(t *testing.T) {
	cases := []struct {
		name   string
		change func(t *testing.T, r string)
		files  []string
		staged bool
	}{
		{"edited CLAUDE.md", func(t *testing.T, r string) {
			writeT(t, filepath.Join(r, "CLAUDE.md"), "# rules\nuse spaces\n")
		}, []string{"CLAUDE.md"}, false},
		{".mcp.json staged", func(t *testing.T, r string) {
			writeT(t, filepath.Join(r, ".mcp.json"), "{\"mcpServers\":{}}\n")
			gitT(t, r, "add", ".mcp.json")
		}, []string{".mcp.json"}, true},
		{"settings deleted", func(t *testing.T, r string) {
			if err := os.Remove(filepath.Join(r, ".claude", "settings.json")); err != nil {
				t.Fatal(err)
			}
		}, []string{".claude/settings.json"}, false},
		{"new agent file added to the index", func(t *testing.T, r string) {
			writeT(t, filepath.Join(r, "sub", "AGENTS.md"), "x\n")
			gitT(t, r, "add", "sub/AGENTS.md")
		}, []string{"sub/AGENTS.md"}, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := teamRepoT(t, "https://albert:ghp_FAKEFAKEFAKE@github.com/Team/config.git", teamFiles)
			c.change(t, r)
			tr := runTeamCheck(t, r)
			if tr == nil || !tr.Checked {
				t.Fatalf("not checked: %+v", tr)
			}
			if tr.Remote != teamRemoteClean || !isCommitID(tr.HeadCommit) {
				t.Errorf("remote %q commit %q", tr.Remote, tr.HeadCommit)
			}
			if !reflect.DeepEqual(tr.Uncommitted, c.files) || tr.Staged != c.staged {
				t.Errorf("got %v staged=%v, want %v staged=%v", tr.Uncommitted, tr.Staged, c.files, c.staged)
			}
		})
	}
}

func TestTeamRepo_DoesNotFire(t *testing.T) {
	t.Run("only README edited", func(t *testing.T) {
		r := teamRepoT(t, "git@github.com:team/config.git", teamFiles)
		writeT(t, filepath.Join(r, "README.md"), "changed\n")
		if tr := runTeamCheck(t, r); tr == nil || !tr.Checked || len(tr.Uncommitted) != 0 {
			t.Errorf("got %+v", tr)
		}
	})
	t.Run("new skill not added", func(t *testing.T) {
		r := teamRepoT(t, "git@github.com:team/config.git", teamFiles)
		writeT(t, filepath.Join(r, ".claude", "skills", "new", "SKILL.md"), "x\n")
		if tr := runTeamCheck(t, r); tr == nil || len(tr.Uncommitted) != 0 {
			t.Errorf("got %+v", tr)
		}
	})
	t.Run("repository not marked", func(t *testing.T) {
		r := teamRepoT(t, "git@github.com:someone/else.git", teamFiles)
		writeT(t, filepath.Join(r, "CLAUDE.md"), "changed\n")
		if tr := runTeamCheck(t, r); tr != nil {
			t.Errorf("got %+v", tr)
		}
	})
	t.Run("no remote", func(t *testing.T) {
		if _, err := exec.LookPath("git"); err != nil {
			t.Skip("git not available")
		}
		r := t.TempDir()
		gitT(t, r, "init", "-q")
		if tr := runTeamCheck(t, r); tr != nil {
			t.Errorf("got %+v", tr)
		}
	})
	t.Run("no commit", func(t *testing.T) {
		if _, err := exec.LookPath("git"); err != nil {
			t.Skip("git not available")
		}
		r := t.TempDir()
		gitT(t, r, "init", "-q")
		gitT(t, r, "remote", "add", "origin", "https://github.com/team/config")
		writeT(t, filepath.Join(r, "CLAUDE.md"), "x\n")
		gitT(t, r, "add", "CLAUDE.md")
		tr := runTeamCheck(t, r)
		if tr == nil || tr.Checked || tr.HeadCommit != "" || len(tr.Uncommitted) != 0 {
			t.Errorf("got %+v", tr)
		}
	})
	t.Run("LFS pointer", func(t *testing.T) {
		pointer := "version https://git-lfs.github.com/spec/v1\noid sha256:" + strings.Repeat("a", 64) + "\nsize 12\n"
		r := teamRepoT(t, "https://github.com/team/config", map[string]string{"CLAUDE.md": pointer})
		writeT(t, filepath.Join(r, "CLAUDE.md"), "real content\n") // what git-lfs checks out
		if tr := runTeamCheck(t, r); tr == nil || len(tr.Uncommitted) != 0 {
			t.Errorf("got %+v", tr)
		}
	})
	t.Run("over the size limit", func(t *testing.T) {
		r := teamRepoT(t, "https://github.com/team/config", map[string]string{"CLAUDE.md": "x\n"})
		writeT(t, filepath.Join(r, "CLAUDE.md"), strings.Repeat("y", maxTeamFileSize+1))
		if tr := runTeamCheck(t, r); tr == nil || len(tr.Uncommitted) != 0 {
			t.Errorf("got %+v", tr)
		}
	})
	t.Run("only line endings", func(t *testing.T) {
		r := teamRepoT(t, "https://github.com/team/config", map[string]string{"CLAUDE.md": "a\nb\n"})
		writeT(t, filepath.Join(r, "CLAUDE.md"), "a\r\nb\r\n")
		if tr := runTeamCheck(t, r); tr == nil || len(tr.Uncommitted) != 0 {
			t.Errorf("got %+v", tr)
		}
	})
}

// TestTeamRepo_FirstMatchingRemote: with two team remotes, the first in
// alphabetical order is the one recorded.
func TestTeamRepo_FirstMatchingRemote(t *testing.T) {
	r := teamRepoT(t, "https://github.com/team/zeta", teamFiles)
	gitT(t, r, "remote", "add", "upstream", "https://github.com/team/alpha.git")
	ctx := withTrace(context.Background(), &repoTrace{})
	tr := checkTeamRepository(ctx, r, map[string]bool{"github.com/team/zeta": true, "github.com/team/alpha": true})
	if tr == nil || tr.Remote != "github.com/team/alpha" {
		t.Fatalf("got %+v", tr)
	}
}

// TestTeamRepo_NoFilterRuns: the comparison never runs a clean filter the
// repository's .git/config names (git diff-files and git status would).
func TestTeamRepo_NoFilterRuns(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the clean filter is a POSIX shell script")
	}
	r := teamRepoT(t, "https://github.com/team/config", teamFiles)
	witness := filepath.Join(t.TempDir(), "clean-ran")
	clean := filepath.Join(t.TempDir(), "clean.sh")
	writeT(t, clean, "#!/bin/sh\ntouch '"+witness+"'\ncat\n")
	if err := os.Chmod(clean, 0o700); err != nil {
		t.Fatal(err)
	}
	gitT(t, r, "config", "filter.x.clean", clean)
	writeT(t, filepath.Join(r, ".gitattributes"), "* filter=x\n")
	writeT(t, filepath.Join(r, "CLAUDE.md"), "changed\n")
	if tr := runTeamCheck(t, r); tr == nil || !reflect.DeepEqual(tr.Uncommitted, []string{"CLAUDE.md"}) {
		t.Errorf("got %+v", tr)
	}
	if _, err := os.Stat(witness); err == nil {
		t.Fatal("the repository's clean filter ran")
	}
}

// TestTeamRepo_TwoClones: two clones of one remote, one edited: one with a
// file, one clean, both reported, in repoRoots order.
func TestTeamRepo_TwoClones(t *testing.T) {
	a := teamRepoT(t, "https://github.com/team/config", teamFiles)
	b := teamRepoT(t, "git@github.com:team/config.git", teamFiles)
	writeT(t, filepath.Join(b, "CLAUDE.md"), "changed\n")
	var got []TeamRepo
	ScanAllRepos(context.Background(), []string{a, b}, nil, ScanConfig{
		TeamRemotes: []string{teamRemoteClean},
		OnTeamRepos: func(tr []TeamRepo) { got = tr },
	})
	if len(got) != 2 || got[0].Root != a || got[1].Root != b {
		t.Fatalf("got %+v", got)
	}
	if len(got[0].Uncommitted) != 0 || !reflect.DeepEqual(got[1].Uncommitted, []string{"CLAUDE.md"}) {
		t.Errorf("got %+v", got)
	}
}

func TestSameAsBlob(t *testing.T) {
	lf := []byte("one\ntwo\n")
	blob := gitBlobID(lf, 40)
	if !sameAsBlob([]byte("one\r\ntwo\r\n"), blob) {
		t.Error("CRLF checkout of an LF blob counted as different")
	}
	if sameAsBlob([]byte("one\r\nTWO\r\n"), blob) {
		t.Error("a changed word counted as the same")
	}
	bin := []byte("a\x00\r\nb")
	binBlob := gitBlobID([]byte("a\x00\nb"), 40)
	if sameAsBlob(bin, binBlob) {
		t.Error("a binary file was normalised")
	}
	if got := gitBlobID([]byte("hello\n"), 40); got != "ce013625030ba8dba906f756967f9e9ca394464a" {
		t.Errorf("sha1 blob id %s", got)
	}
}

// TestTeamRepo_AutoCRLF is the line-ending case of the signed decision, run by
// name on Windows in CI: core.autocrlf=true in the repository's own
// .git/config (the hardened git reads no global configuration), a CLAUDE.md
// committed with LF and checked out with CRLF does not count as uncommitted;
// a changed word does.
func TestTeamRepo_AutoCRLF(t *testing.T) {
	r := teamRepoT(t, "https://github.com/team/config.git", map[string]string{"README.md": "x\n"})
	gitT(t, r, "config", "core.autocrlf", "true")
	// gitT pins core.autocrlf=false on its command line; these calls must
	// follow the repository's own setting instead.
	localGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@t"}, args...)...)
		cmd.Dir = r
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	writeT(t, filepath.Join(r, "CLAUDE.md"), "# rules\nuse tabs\n")
	localGit("add", "CLAUDE.md")
	localGit("commit", "-qm", "claude")
	if err := os.Remove(filepath.Join(r, "CLAUDE.md")); err != nil {
		t.Fatal(err)
	}
	localGit("checkout", "--", "CLAUDE.md")
	got, err := os.ReadFile(filepath.Join(r, "CLAUDE.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "# rules\r\nuse tabs\r\n" {
		t.Fatalf("checkout did not give CRLF: %q", got)
	}
	if tr := runTeamCheck(t, r); tr == nil || !tr.Checked || len(tr.Uncommitted) != 0 {
		t.Fatalf("CRLF checkout of an LF commit counted as uncommitted: %+v", tr)
	}
	writeT(t, filepath.Join(r, "CLAUDE.md"), "# rules\r\nuse spaces\r\n")
	if tr := runTeamCheck(t, r); tr == nil || !reflect.DeepEqual(tr.Uncommitted, []string{"CLAUDE.md"}) {
		t.Fatalf("a changed word was not counted: %+v", tr)
	}
}
