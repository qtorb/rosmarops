//go:build windows

package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/guard"
	"github.com/qtorb/rosmarops/internal/report"
	"github.com/qtorb/rosmarops/internal/rules"
)

// TestFixFromWindowAfterReview opens the real findings window through the
// path a double-click review takes (offerDismissAfterReport with onlyIfNew),
// on the sample review, with «Fix it» planned on a Claude Code settings file
// in a temporary home. Opened and closed without pressing anything, nothing
// in the home changes. With «Fix it» pressed on the first line with a blue
// dot, the real fix engine runs: only that settings file changes, and the
// fix is the one line of ~/.rosmarops/guard/log.jsonl. It also captures the
// window as it opens after a review, with a line chosen (blue dots and
// «Fix it»), in English and Spanish at 100 %. Gated on
// ROSMAROPS_FINDINGS_WINDOW_SELFTEST_RUN (a Windows desktop session).
func TestFixFromWindowAfterReview(t *testing.T) {
	if os.Getenv("ROSMAROPS_FINDINGS_WINDOW_SELFTEST_RUN") == "" {
		t.Skip("set ROSMAROPS_FINDINGS_WINDOW_SELFTEST_RUN=1 on a Windows runner with a desktop session")
	}
	shotDir := os.Getenv("ROSMAROPS_FINDINGS_WINDOW_SHOT_DIR")
	if shotDir == "" {
		shotDir = t.TempDir()
	}
	for _, c := range []struct{ lang, state, name string }{
		{"en", "select", "map-en-100-after-review"},
		{"es", "select", "map-es-100-after-review"},
		{"es", "done", "after-review-fix"},
	} {
		t.Run(c.name, func(t *testing.T) {
			home, settings, offer := reviewOffer(t, c.lang)
			before := snapshotTree(t, home)
			out := filepath.Join(shotDir, c.name+".png")
			t.Setenv("ROSMAROPS_FINDINGS_WINDOW_SHOT", out)
			t.Setenv("ROSMAROPS_FINDINGS_WINDOW_SHOT_SCALE", "1")
			t.Setenv("ROSMAROPS_FINDINGS_WINDOW_SHOT_SIZE", "")
			t.Setenv("ROSMAROPS_FINDINGS_WINDOW_SHOT_STATE", c.state)
			t.Setenv("ROSMAROPS_FINDINGS_WINDOW_SHOT_REPLY", "") // the program answers «fix»
			var askedOnlyIfNew bool
			old := dismissOfferHook
			dismissOfferHook = func(_, _ string, onlyIfNew bool) (dismissOffer, bool) {
				askedOnlyIfNew = onlyIfNew
				return offer, true
			}
			defer func() { dismissOfferHook = old }()
			done := make(chan struct{})
			go func() {
				defer close(done)
				// The call firstrun.go makes after a double-click review.
				offerDismissAfterReport(c.lang, filepath.Join(home, ".rosmarops", "config.json"), "", true, time.Now())
			}()
			select {
			case <-done:
			case <-time.After(90 * time.Second):
				t.Fatal("the window did not close")
			}
			if !askedOnlyIfNew {
				t.Fatal("not the path a review takes (onlyIfNew)")
			}
			if fi, err := os.Stat(out); err != nil || fi.Size() == 0 {
				t.Errorf("no capture at %s (err=%v)", out, err)
			}
			after := snapshotTree(t, home)
			if c.state != "done" {
				if diff := changedPaths(before, after); len(diff) != 0 {
					t.Fatalf("the window changed files without «Fix it» pressed: %v", diff)
				}
				return
			}
			logPath := filepath.Join(guard.Dir(home), guard.LogName)
			diff := changedPaths(before, after)
			for _, p := range diff {
				if p != settings && p != logPath {
					t.Errorf("«Fix it» changed %s; only %s and the log may change", p, settings)
				}
			}
			b, err := os.ReadFile(settings)
			if err != nil || !strings.Contains(string(b), "blockReadsOutsideWorkingDirectories") {
				t.Errorf("the settings file was not fixed (err=%v):\n%s", err, b)
			}
			recs := readGuardLog(t, logPath)
			if len(recs) != 1 || recs[0].Op != "fix" || recs[0].Path != settings || offer.fix.plans[recs[0].Finding].FindingID == "" {
				t.Errorf("the log does not hold exactly this fix: %+v", recs)
			}
		})
	}
}

// reviewOffer is the findings offer of the sample review in lang, as
// loadDismissOffer builds it after a review, with every finding the map
// marks as fixable planned on ~/.claude/settings.json in a new home.
func reviewOffer(t *testing.T, lang string) (home, settings string, o dismissOffer) {
	t.Helper()
	cat, err := catalog.Load(lang)
	if err != nil {
		t.Fatal(err)
	}
	reports := t.TempDir()
	data := report.DataDir(reports)
	if err := os.MkdirAll(data, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"graph.v2.json", "report.v2.json"} {
		b, err := os.ReadFile(filepath.Join("testdata", "mapreview", f))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(data, f), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	v, err := report.ReadV2(data, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	home = t.TempDir()
	settings = filepath.Join(home, ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(settings), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(settings, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	mv := v
	if err := mv.LoadMapGraph(data); err != nil {
		t.Fatal(err)
	}
	wm := report.BuildWindowMap(mv, cat, "/h", nil, windowMapWidth)
	fix := &fixOffer{cat: cat, now: time.Now, plans: map[string]guard.Plan{}}
	for id, f := range wm.Findings {
		if f.Fixable {
			fix.plans[id] = guard.Plan{
				FindingID: id, Recipe: rules.ActionBlockReadsOutside, Agent: "Claude Code", Home: home, Path: settings,
				Change: guard.Change{Key: "permissions.blockReadsOutsideWorkingDirectories", Value: true},
			}
		}
	}
	if len(fix.plans) == 0 {
		t.Fatal("no fixable finding in the sample review")
	}
	return home, settings, dismissOffer{cat: cat, reportDir: reports, cards: report.FindingCards(v, cat, "/h"), v: v, home: "/h", fix: fix}
}

// snapshotTree is the SHA-256 of every file under root, by path.
func snapshotTree(t *testing.T, root string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		s := sha256.Sum256(b)
		out[p] = hex.EncodeToString(s[:])
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// changedPaths are the files added, removed or changed between snapshots.
func changedPaths(before, after map[string]string) []string {
	var out []string
	for p, h := range after {
		if before[p] != h {
			out = append(out, p)
		}
	}
	for p := range before {
		if _, ok := after[p]; !ok {
			out = append(out, p)
		}
	}
	return out
}

// readGuardLog reads the Guard log's lines.
func readGuardLog(t *testing.T, path string) []guard.Record {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("no Guard log: %v", err)
	}
	defer f.Close()
	var recs []guard.Record
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var r guard.Record
		if err := json.Unmarshal(sc.Bytes(), &r); err != nil {
			t.Fatalf("log line %q: %v", sc.Text(), err)
		}
		recs = append(recs, r)
	}
	return recs
}
