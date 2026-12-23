package report_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/guard"
	"github.com/qtorb/rosmarops/internal/report"
	"github.com/qtorb/rosmarops/internal/rules"
)

// mapData is the page's #map-data.
func mapData(t *testing.T, page string) map[string]any {
	t.Helper()
	m := regexp.MustCompile(`(?s)<script type="application/json" id="map-data">(.*?)</script>`).FindStringSubmatch(page)
	if m == nil {
		t.Fatal("no #map-data")
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(m[1]), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// guardFinding is a finding of the golden page that `rosmarops fix` fixes
// with one click. The page's own recipes only lower the exposure, so the
// test makes the first one a fix the way the review does: its action closes
// every way of the finding (completeness full). It changes that finding in
// v and returns it.
func guardFinding(t *testing.T, v report.V2) rules.Finding {
	t.Helper()
	for i, f := range v.Findings {
		a, ok := rules.BestAction(f, v.Findings)
		if !ok || !guard.IsRecipe(a.Code) {
			continue
		}
		p, err := guard.PlanFor(f, "/h", os.Getenv)
		if err != nil {
			continue
		}
		for j := range f.Actions {
			if f.Actions[j].Code == p.Recipe {
				v.Findings[i].Actions[j].Completeness = rules.CompletenessFull
			}
		}
		if o, err := guard.OfferFor(v.Findings[i], "/h", os.Getenv); err != nil || o.Kind != guard.OfferFix || o.Plan.Recipe != p.Recipe {
			t.Fatalf("%s: a complete %s is not a fix: %+v, %v", f.ID, p.Recipe, o, err)
		}
		return v.Findings[i]
	}
	t.Fatal("no finding with a one-click fix")
	return rules.Finding{}
}

// reduceFinding is a finding of the golden page whose recipe only lowers
// the exposure: the finding stays after it.
func reduceFinding(t *testing.T, v report.V2) rules.Finding {
	t.Helper()
	for _, f := range v.Findings {
		if o, err := guard.OfferFor(f, "/h", os.Getenv); err == nil && o.Kind == guard.OfferReduce {
			return f
		}
	}
	t.Fatal("no finding whose recipe only lowers the exposure")
	return rules.Finding{}
}

// The report's map (option A): a line with a one-click fix carries the blue
// dot (fixable) and its finding the panel's block; «Fine» lines are grey,
// not dotted; the legend is the window's, without «How to read the map».
func TestMapGuardDotAndLegend(t *testing.T) {
	g := v2Graph(t)
	v := buildV2(t, &g, report.Build("t", nil, nil, 0, 0, 0, 0, nil))
	f := guardFinding(t, v)
	for _, lang := range []string{"en", "es"} {
		cat, _ := catalog.Load(lang)
		page := renderHTML(t, lang, v)
		d := mapData(t, page)
		if fd := d["findings"].(map[string]any)[f.ID].(map[string]any); fd["guard"] != true {
			t.Errorf("%s: %s has no guard mark", lang, f.ID)
		}
		dot := false
		for _, l := range d["drawn"].([]any) {
			l := l.(map[string]any)
			for _, id := range l["lines"].([]any) {
				for _, ml := range d["lines"].([]any) {
					ml := ml.(map[string]any)
					if ml["id"] == id {
						fids, _ := ml["findings"].([]any)
						for _, fid := range fids {
							if fid == f.ID && l["fixable"] == true {
								dot = true
							}
						}
					}
				}
			}
		}
		if !dot {
			t.Errorf("%s: no drawn line of %s is fixable", lang, f.ID)
		}
		for _, k := range []string{"guard.legend.red", "guard.legend.amber", "guard.legend.blue", "guard.legend.green", "map.legend.ok", "map.legend.shapes"} {
			if !strings.Contains(page, htmlEscape(cat.Text(k, nil))) {
				t.Errorf("%s: legend has no %s", lang, k)
			}
		}
		if strings.Contains(page, htmlEscape(cat.Text("guard.legend.reopen", nil))) {
			t.Errorf("%s: the report links «How to read the map»", lang)
		}
		if strings.Contains(page, `'stroke-dasharray','2 6');`+"\n") || strings.Contains(page, `if(d.sev==='ok')ln.setAttribute('stroke-dasharray'`) {
			t.Errorf("%s: «Fine» lines still dotted", lang)
		}
	}
}

// A finding fixed with RosmarOps that went away since the last check draws
// its line «Fixed by you» while the fix log has it, not undone; without the
// log entry the line is not marked.
func TestMapFixedByYou(t *testing.T) {
	home := t.TempDir()
	g := v2Graph(t)
	v := buildV2(t, &g, report.Build("t", nil, nil, 0, 0, 0, 0, nil))
	f := guardFinding(t, v)
	// The fixture's home is /h; the fix log must live in a folder the test
	// owns, so the finding's recipe names that home's settings file.
	for i := range v.Findings {
		if v.Findings[i].ID != f.ID {
			continue
		}
		for j, a := range v.Findings[i].Actions {
			if guard.IsRecipe(a.Code) {
				v.Findings[i].Actions[j].File = filepath.Join(home, strings.TrimPrefix(a.File, "/h/"))
			}
		}
		f = v.Findings[i]
	}
	plan, err := guard.PlanFor(f, home, os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	report.MarkResolved(&v, f.ID)
	cat, _ := catalog.Load("en")
	fixedLines := func() int {
		page := report.RenderHTML(v, cat, home, nil)
		n := 0
		for _, l := range mapData(t, page)["drawn"].([]any) {
			if l.(map[string]any)["fixed"] == true {
				n++
			}
		}
		return n
	}
	if n := fixedLines(); n != 0 {
		t.Fatalf("fixed lines with no fix in the log: %d", n)
	}
	rec := guard.Record{Time: "2026-12-16T10:00:00Z", Op: "fix", Finding: f.ID, Recipe: plan.Recipe, Path: plan.Path, Key: "k"}
	b, _ := json.Marshal(rec)
	if err := os.MkdirAll(guard.Dir(home), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(guard.Dir(home), guard.LogName), append(b, '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	if n := fixedLines(); n != 1 {
		t.Fatalf("fixed lines: %d, want 1", n)
	}
	rec.Op = "undo"
	b2, _ := json.Marshal(rec)
	if err := os.WriteFile(filepath.Join(guard.Dir(home), guard.LogName), append(append(b, '\n'), append(b2, '\n')...), 0o600); err != nil {
		t.Fatal(err)
	}
	if n := fixedLines(); n != 0 {
		t.Fatalf("fixed lines after undo: %d", n)
	}
}
