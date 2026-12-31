package repos

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/qtorb/rosmarops/internal/finding"
	"github.com/qtorb/rosmarops/internal/scan/secrets"
)

// manyFilesFamily is a repository of n tracked files and three worktrees of
// it: binary files with no listed extension (a NUL byte), text files that
// repeat the same content, unique text files, one secret, and, in the
// worktrees, what the index cannot vouch for: an uncommitted change with a
// secret, a change with the same size, and an assume-unchanged file changed
// on disk.
func manyFilesFamily(t *testing.T, n int) []string {
	t.Helper()
	base := t.TempDir()
	origin := filepath.Join(base, "origin")
	if err := os.MkdirAll(origin, 0o755); err != nil {
		t.Fatal(err)
	}
	gitT(t, origin, "init", "-q")
	for i := 0; i < n; i++ {
		var path, body string
		switch {
		case i%8 < 3: // binary, 1 in 5 contents repeated
			path, body = fmt.Sprintf("bin/b%05d.dat", i), fmt.Sprintf("\x00blob %d\n", i%(n/8+1))
		case i%8 < 6: // text, repeated
			path, body = fmt.Sprintf("text/t%05d.txt", i), fmt.Sprintf("shared line %d\n", i%(n/10+1))
		default:
			path, body = fmt.Sprintf("uniq/u%05d.go", i), fmt.Sprintf("package u // %d\n", i)
		}
		writeT(t, filepath.Join(origin, filepath.FromSlash(path)), body)
	}
	writeT(t, filepath.Join(origin, "config", "app.txt"), "token = "+token(1)+"\n")
	writeT(t, filepath.Join(origin, "config", "same.txt"), "value = "+strings.Repeat("x", len(token(3)))+"\n")
	writeT(t, filepath.Join(origin, "config", "hidden.txt"), "nothing\n")
	gitT(t, origin, "add", "-A")
	gitT(t, origin, "commit", "-qm", "files")

	roots := []string{origin}
	for i := 1; i <= 3; i++ {
		wt := filepath.Join(base, fmt.Sprintf("wt%d", i))
		gitT(t, origin, "worktree", "add", "-q", "-b", fmt.Sprintf("wt%d", i), wt)
		roots = append(roots, wt)
	}
	// Let the clock move past the index files' times, then change files the
	// index still describes as before: the disk, not the blob, decides.
	time.Sleep(20 * time.Millisecond)
	writeT(t, filepath.Join(base, "wt1", "config", "app.txt"), "token = "+token(2)+"\n")
	writeT(t, filepath.Join(base, "wt2", "config", "same.txt"), "value = "+token(3)+"\n") // same size
	gitT(t, filepath.Join(base, "wt3"), "update-index", "--assume-unchanged", "config/hidden.txt")
	time.Sleep(20 * time.Millisecond)
	writeT(t, filepath.Join(base, "wt3", "config", "hidden.txt"), "hidden = "+token(4)+"\n")
	return roots
}

var repoDoneRE = regexp.MustCompile(`msg="repos: repo done" .*files_opened=(\d+) blob_id_hits=(\d+) .*read_ms=(\d+)`)

// scanCounting scans roots with or without answering vouched files by blob
// id, and returns the findings and, summed over the repositories, the files
// opened, the blob id answers and read_ms.
func scanCounting(t *testing.T, roots []string, byID bool) (fs []finding.Finding, opened, idHits, readMs int) {
	t.Helper()
	prev := trackedByBlobID
	t.Cleanup(func() { trackedByBlobID = prev })
	trackedByBlobID = byID
	buf := captureLog(t)
	fs, _, errs := ScanAllRepos(context.Background(), roots, nil, ScanConfig{Patterns: secrets.BuiltinPatterns()})
	trackedByBlobID = prev
	if len(errs) > 0 {
		t.Fatalf("scan errors: %+v", errs)
	}
	ms := repoDoneRE.FindAllStringSubmatch(buf.String(), -1)
	if len(ms) != len(roots) {
		t.Fatalf("%d repo lines in the log, want %d:\n%s", len(ms), len(roots), buf.String())
	}
	for _, m := range ms {
		o, _ := strconv.Atoi(m[1])
		h, _ := strconv.Atoi(m[2])
		r, _ := strconv.Atoi(m[3])
		opened, idHits, readMs = opened+o, idHits+h, readMs+r
	}
	for i := range fs {
		fs[i].FirstSeen = ""
	}
	sort.Slice(fs, func(i, j int) bool { return fs[i].ID < fs[j].ID })
	return fs, opened, idHits, readMs
}

// A tracked file the index vouches for, whose blob was already read in this
// run, is not opened again; what the scan finds does not change.
func TestTrackedFilesAnsweredByBlobID(t *testing.T) {
	n := 4000
	if runtime.GOOS == "windows" {
		n = 800 // the same check on Windows's file times, in the runner's budget
	}
	roots := manyFilesFamily(t, n)
	before, openedBefore, hitsBefore, readBefore := scanCounting(t, roots, false)
	after, openedAfter, hitsAfter, readAfter := scanCounting(t, roots, true)
	t.Logf("%d tracked files per repository, %d repositories: files opened %d → %d, answered by blob id %d → %d, read_ms %d → %d",
		n+3, len(roots), openedBefore, openedAfter, hitsBefore, hitsAfter, readBefore, readAfter)

	if len(before) != len(after) {
		t.Fatalf("%d findings before, %d after", len(before), len(after))
	}
	for i := range before {
		b, a := before[i], after[i]
		if b.ID != a.ID || b.Evidence.File != a.Evidence.File || b.Evidence.RedactedPreview != a.Evidence.RedactedPreview || b.Category != a.Category {
			t.Fatalf("finding %d differs:\nbefore %+v\nafter  %+v", i, b, a)
		}
	}
	tracked := map[string]bool{}
	for _, f := range after {
		if f.Category == "secret_tracked" {
			tracked[filepath.Base(f.Evidence.RepoPath)+":"+f.Evidence.File+":"+f.Evidence.RedactedPreview] = true
		}
	}
	for _, want := range []string{
		"origin:config/app.txt:" + secrets.Redact(token(1)),
		"wt1:config/app.txt:" + secrets.Redact(token(2)), // uncommitted change
		"wt2:config/app.txt:" + secrets.Redact(token(1)),
		"wt2:config/same.txt:" + secrets.Redact(token(3)),   // changed, same size
		"wt3:config/hidden.txt:" + secrets.Redact(token(4)), // assume-unchanged, changed on disk
	} {
		if !tracked[want] {
			t.Errorf("missing tracked secret %s; have %v", want, tracked)
		}
	}
	if hitsBefore != 0 || hitsAfter == 0 {
		t.Fatalf("blob id answers %d before, %d after", hitsBefore, hitsAfter)
	}
	if openedBefore-openedAfter != hitsAfter {
		t.Fatalf("files opened %d → %d, but %d answered by blob id", openedBefore, openedAfter, hitsAfter)
	}
	// Every repeated content and every worktree after the first is answered
	// without opening: only the distinct contents of the first are read.
	if openedAfter*3 > openedBefore {
		t.Fatalf("files opened %d → %d: not even a third fewer", openedBefore, openedAfter)
	}
}

func TestParseLsFilesStagedDebug(t *testing.T) {
	out := "H 100644 aaaa 0\ta.txt\n  ctime: 1:2\n  mtime: 1798722603:420090787\n  dev: 1\tino: 2\n  uid: 0\tgid: 0\n  size: 17484\tflags: 0\n" +
		"h 100644 bbbb 0\tb.txt\n  mtime: 5:6\n" + // no size line: no stat data
		"H 100755 cccc 0\tc d.sh\n"
	got := parseLsFilesStaged(out)
	if len(got) != 3 {
		t.Fatalf("%d entries: %+v", len(got), got)
	}
	a := got[0]
	if a.tag != "H" || a.blob != "aaaa" || a.path != "a.txt" || !a.hasStat || a.size != 17484 || a.mtimeSec != 1798722603 || a.mtimeNsec != 420090787 {
		t.Errorf("a: %+v", a)
	}
	if got[1].hasStat || got[1].tag != "h" {
		t.Errorf("b: %+v", got[1])
	}
	if got[2].hasStat || got[2].path != "c d.sh" || got[2].mode != "100755" {
		t.Errorf("c: %+v", got[2])
	}
}

// indexBlobKey vouches only for what git itself would not read again.
func TestIndexBlobKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "f.txt")
	writeT(t, path, "hello\n")
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	mt := info.ModTime()
	ok := indexEntry{tag: "H", mode: "100644", blob: "b1", stage: "0", path: "f.txt", hasStat: true, size: 6, mtimeSec: mt.Unix(), mtimeNsec: int64(mt.Nanosecond())}
	later := mt.Add(time.Second)
	if k, vouched := indexBlobKey(ok, info, later); !vouched || k != (blobKey{id: "b1", size: 6}) {
		t.Fatalf("a clean entry is not vouched: %v %+v", vouched, k)
	}
	for name, c := range map[string]struct {
		e     indexEntry
		index time.Time
	}{
		"racy: as new as the index":   {ok, mt},
		"no index time":               {ok, time.Time{}},
		"other size":                  {func() indexEntry { e := ok; e.size = 7; return e }(), later},
		"other time":                  {func() indexEntry { e := ok; e.mtimeNsec++; return e }(), later},
		"assume-unchanged":            {func() indexEntry { e := ok; e.tag = "h"; return e }(), later},
		"skip-worktree":               {func() indexEntry { e := ok; e.tag = "S"; return e }(), later},
		"conflict":                    {func() indexEntry { e := ok; e.stage = "2"; return e }(), later},
		"symbolic link entry":         {func() indexEntry { e := ok; e.mode = "120000"; return e }(), later},
		"size 0, smudged by git":      {func() indexEntry { e := ok; e.size = 0; return e }(), later},
		"no stat data in the listing": {func() indexEntry { e := ok; e.hasStat = false; return e }(), later},
	} {
		if _, vouched := indexBlobKey(c.e, info, c.index); vouched {
			t.Errorf("%s: vouched", name)
		}
	}
}
