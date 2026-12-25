package report_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"testing"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/guard"
	"github.com/qtorb/rosmarops/internal/hash"
	"github.com/qtorb/rosmarops/internal/knowledge"
	"github.com/qtorb/rosmarops/internal/report"
)

// savedReview writes a review the way a run leaves it in the reports' data
// folder, graph.v2.json and report.v2.json, and returns the folder and the
// review as built in memory, with its graph.
func savedReview(t *testing.T) (string, report.V2) {
	t.Helper()
	g := v2Graph(t)
	dir := t.TempDir()
	path, err := graph.WriteFile(dir, g)
	if err != nil {
		t.Fatal(err)
	}
	sha, err := hash.File(path)
	if err != nil {
		t.Fatal(err)
	}
	base, err := knowledge.ClaudeCode()
	if err != nil {
		t.Fatal(err)
	}
	v, _ := report.BuildV2(report.V2Input{Graph: &g, GraphSHA256: sha, Base: base, V1: report.Build("t", nil, nil, 0, 0, 0, 0, nil), GeneratedAt: v2Now})
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, report.V2FileName), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return dir, v
}

// pageMap is the map the report's page draws, from its #map-data.
func pageMap(t *testing.T, v report.V2) map[string]json.RawMessage {
	t.Helper()
	page := renderHTML(t, "en", v)
	m := regexp.MustCompile(`id="map-data">(.*?)</script>`).FindStringSubmatch(page)
	if m == nil {
		t.Fatal("the page has no map")
	}
	var out map[string]json.RawMessage
	if err := json.Unmarshal([]byte(m[1]), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// The window's map, from the review and its graph read back, is the page's:
// the same elements, the same lines as drawn and what each choice lights,
// placed for the window's width.
func TestWindowMapIsThePagesMap(t *testing.T) {
	dir, v := savedReview(t)
	back, err := report.ReadV2(dir, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := back.LoadMapGraph(dir); err != nil {
		t.Fatal(err)
	}
	cat, err := catalog.Load("en")
	if err != nil {
		t.Fatal(err)
	}
	wm := report.BuildWindowMap(back, cat, "/h", nil, 704)
	if !wm.Available || wm.Unavailable != "" {
		t.Fatalf("map not available: %q", wm.Unavailable)
	}
	if wm.Layout == nil || wm.Width != 704 {
		t.Fatalf("not placed for 704: %v", wm.Width)
	}
	raw, err := json.Marshal(wm)
	if err != nil {
		t.Fatal(err)
	}
	var win map[string]json.RawMessage
	if err := json.Unmarshal(raw, &win); err != nil {
		t.Fatal(err)
	}
	page := pageMap(t, v)
	for _, k := range []string{"agents", "groups", "outside", "folded", "vis", "lit"} {
		if string(win[k]) != string(page[k]) {
			t.Errorf("%s differs:\nwindow %s\npage   %s", k, win[k], page[k])
		}
	}
	var pageDrawn []struct {
		ID, From, To, Sev string
		Lines             []string
	}
	if err := json.Unmarshal(page["drawn"], &pageDrawn); err != nil {
		t.Fatal(err)
	}
	if len(pageDrawn) != len(wm.Lines) || len(wm.Lines) == 0 {
		t.Fatalf("%d lines in the window, %d in the page", len(wm.Lines), len(pageDrawn))
	}
	for i, d := range pageDrawn {
		l := wm.Lines[i]
		if l.ID != d.ID || l.From != d.From || l.To != d.To || l.Sev != d.Sev || !slices.Equal(l.Lines, d.Lines) {
			t.Errorf("line %d: window %+v, page %+v", i, l, d)
		}
	}
}

// A finding is fixable when «Fix it» makes it go away: its recipe closes
// every way of it. One whose recipe only lowers the exposure is not, and a
// line is fixable when a finding on it is.
func TestWindowMapFixable(t *testing.T) {
	dir, _ := savedReview(t)
	back, err := report.ReadV2(dir, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := back.LoadMapGraph(dir); err != nil {
		t.Fatal(err)
	}
	cat, _ := catalog.Load("en")
	// The saved review's recipes only lower the exposure: one becomes a fix.
	fixed := guardFinding(t, back)
	wm := report.BuildWindowMap(back, cat, "/h", nil, 704)
	fixable, reduce := 0, 0
	for _, f := range back.Findings {
		w, ok := wm.Findings[f.ID]
		if !ok {
			continue
		}
		o, err := guard.OfferFor(f, "/h", os.Getenv)
		want := err == nil && o.Kind == guard.OfferFix
		if w.Fixable != want {
			t.Errorf("%s (%s): fixable %v, want %v", f.ID, o.Plan.Recipe, w.Fixable, want)
		}
		if err == nil && o.Kind == guard.OfferReduce {
			reduce++
		}
		if w.Fixable {
			fixable++
		}
	}
	if w, ok := wm.Findings[fixed.ID]; ok && !w.Fixable {
		t.Errorf("%s: its recipe removes it and it is not fixable", fixed.ID)
	}
	if reduce == 0 {
		t.Error("no finding whose recipe only lowers the exposure: the test no longer tests it")
	}
	if fixable == 0 {
		t.Error("no fixable finding in the review: the test no longer tests it")
	}
	lines := 0
	for _, l := range wm.Lines {
		if l.Fixable {
			lines++
		}
	}
	if lines == 0 {
		t.Error("no fixable line")
	}
}

// Without the review's own graph, absent or another one, the window gets no
// map and the sentence that says so, and nothing is written.
func TestWindowMapNeedsTheReviewsGraph(t *testing.T) {
	cat, _ := catalog.Load("en")
	want := cat.Text("map.window.unavailable", nil)
	if want != "The map is not available for this check. Run RosmarOps again." {
		t.Fatalf("text: %q", want)
	}
	for name, spoil := range map[string]func(string) error{
		"absent": func(p string) error { return os.Remove(p) },
		"another": func(p string) error {
			raw, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			return os.WriteFile(p, append(raw, '\n'), 0o600)
		},
	} {
		t.Run(name, func(t *testing.T) {
			dir, _ := savedReview(t)
			if err := spoil(filepath.Join(dir, graph.FileName)); err != nil {
				t.Fatal(err)
			}
			before := listDir(t, dir)
			back, err := report.ReadV2(dir, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			if err := back.LoadMapGraph(dir); !errors.Is(err, report.ErrMapUnavailable) {
				t.Fatalf("err %v, want ErrMapUnavailable", err)
			}
			wm := report.BuildWindowMap(back, cat, "/h", nil, 704)
			if wm.Available || wm.Unavailable != want || wm.Layout != nil || len(wm.Lines) != 0 {
				t.Errorf("map: %+v", wm)
			}
			if after := listDir(t, dir); !slices.Equal(before, after) {
				t.Errorf("the folder changed: %v → %v", before, after)
			}
		})
	}
	// A review that records no graph has no map either.
	dir, _ := savedReview(t)
	back, _ := report.ReadV2(dir, nil, 0)
	back.Provenance.GraphSHA256 = nil
	if err := back.LoadMapGraph(dir); !errors.Is(err, report.ErrMapUnavailable) {
		t.Errorf("no graph recorded: err %v", err)
	}
}

// listDir is the folder's files with their size and time.
func listDir(t *testing.T, dir string) []string {
	t.Helper()
	es, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range es {
		i, err := e.Info()
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, e.Name()+" "+i.ModTime().String()+" "+strconv.FormatInt(i.Size(), 10))
	}
	return out
}

// Each drawn line carries the findings of the lines it stands for, and a
// line with none of its own says what it means, so the window's panel can
// list them without the page's model.
func TestWindowMapLineFindings(t *testing.T) {
	dir, _ := savedReview(t)
	back, err := report.ReadV2(dir, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := back.LoadMapGraph(dir); err != nil {
		t.Fatal(err)
	}
	cat, _ := catalog.Load("en")
	wm := report.BuildWindowMap(back, cat, "/h", nil, 704)
	seen := map[string]bool{}
	for _, l := range wm.Lines {
		fs, ok := wm.LineFindings[l.ID]
		if !ok {
			t.Errorf("line %s has no findings entry", l.ID)
		}
		for _, id := range fs {
			f, ok := wm.Findings[id]
			if !ok {
				t.Errorf("line %s: finding %s not on the map", l.ID, id)
				continue
			}
			if wm.Vis[f.From] != l.From || wm.Vis[f.To] != l.To {
				t.Errorf("line %s (%s→%s): finding %s is %s→%s", l.ID, l.From, l.To, id, f.From, f.To)
			}
			seen[id] = true
		}
		if len(fs) == 0 && wm.LineText[l.ID] == "" {
			t.Errorf("line %s has neither a finding nor a text", l.ID)
		}
	}
	if len(seen) == 0 {
		t.Error("no finding on any line: the test no longer tests it")
	}
}
