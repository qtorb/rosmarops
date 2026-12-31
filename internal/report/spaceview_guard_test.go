package report_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/guard"
	"github.com/qtorb/rosmarops/internal/report"
	"github.com/qtorb/rosmarops/internal/rules"
)

// guardScenario is the golden report with its one-click finding retargeted
// to home, so Guard plans its fix there; it returns the report and that
// finding.
func guardScenario(t *testing.T, home string) (report.V2, rules.Finding) {
	t.Helper()
	g := v2Graph(t)
	v := buildV2(t, &g, report.Build("t", nil, nil, 0, 0, 0, 0, nil))
	v.OS = "windows"
	f := guardFinding(t, v)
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
	return v, f
}

// spaceViewJSON builds the package content and checks it against the
// program's space-view.v1.
func spaceViewJSON(t *testing.T, v report.V2, home string) (report.SpaceView, string) {
	t.Helper()
	g := v2Graph(t)
	sv, err := report.BuildSpaceView(v, &g, home, "0.26.0")
	if err != nil {
		t.Fatal(err)
	}
	js, err := report.RenderSpaceViewJSON(sv)
	if err != nil {
		t.Fatalf("space view does not validate: %v", err)
	}
	return sv, string(js)
}

// writeGuardLog writes the fix log of home with recs, one per line.
func writeGuardLog(t *testing.T, home string, recs ...guard.Record) {
	t.Helper()
	var b []byte
	for _, r := range recs {
		line, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		b = append(append(b, line...), '\n')
	}
	if err := os.MkdirAll(guard.Dir(home), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(guard.Dir(home), guard.LogName), b, 0o600); err != nil {
		t.Fatal(err)
	}
}

// A finding whose recipe applies on this computer is fixable: true; the
// others carry fixable: false, never leave it out.
func TestBuildSpaceView_Fixable(t *testing.T) {
	home := t.TempDir()
	v, f := guardScenario(t, home)
	sv, js := spaceViewJSON(t, v, home)
	seen := false
	for _, sf := range sv.Findings {
		want := sf.ID == f.ID
		if sf.Fixable != want {
			t.Errorf("%s (%s): fixable %v, want %v", sf.ID, sf.Rule, sf.Fixable, want)
		}
		seen = seen || want
	}
	if !seen {
		t.Fatal("the fixable finding is not in the package")
	}
	if n, want := strings.Count(js, `"fixable":`), len(sv.Findings); n != want {
		t.Errorf("fixable written %d times, want %d (one per finding)", n, want)
	}
	// fix_kind says the same, on every finding: "removes" for the one whose
	// recipe takes it away, "none" for the others here.
	for _, sf := range sv.Findings {
		want := report.FixKindNone
		if sf.ID == f.ID {
			want = report.FixKindRemoves
		}
		if sf.FixKind != want {
			t.Errorf("%s (%s): fix_kind %q, want %q", sf.ID, sf.Rule, sf.FixKind, want)
		}
	}
	if n, want := strings.Count(js, `"fix_kind":`), len(sv.Findings); n != want {
		t.Errorf("fix_kind written %d times, want %d (one per finding)", n, want)
	}
}

// A computer with nothing fixable and nothing fixed still carries
// guard_fixed: [] and fixable: false on every finding, so the space tells
// «0» from «no source».
func TestBuildSpaceView_NothingFixable(t *testing.T) {
	home := t.TempDir() // the recipes name /h, not this home
	g := v2Graph(t)
	v := buildV2(t, &g, report.Build("t", nil, nil, 0, 0, 0, 0, nil))
	v.OS = "windows"
	sv, js := spaceViewJSON(t, v, home)
	if len(sv.Findings) == 0 {
		t.Fatal("no findings: the test would be vacuous")
	}
	for _, sf := range sv.Findings {
		if sf.Fixable {
			t.Errorf("%s is fixable with no recipe for this home", sf.ID)
		}
	}
	if !strings.Contains(js, `"guard_fixed":[]`) {
		t.Error(`guard_fixed is not written as []`)
	}
	if n := strings.Count(js, `"fixable":false`); n != len(sv.Findings) {
		t.Errorf("fixable:false written %d times, want %d", n, len(sv.Findings))
	}
}

// A finding fixed with «Fix it» that went away since the last check is in
// guard_fixed, with its rule, agent and texts; after an Undo it is not. The
// value the fix log keeps from before the fix never reaches the package.
func TestBuildSpaceView_GuardFixed(t *testing.T) {
	home := t.TempDir()
	v, f := guardScenario(t, home)
	plan, err := guard.PlanFor(f, home, os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	report.MarkResolved(&v, f.ID)

	// Gone, but no fix in the log: not fixed by RosmarOps.
	if sv, _ := spaceViewJSON(t, v, home); len(sv.GuardFixed) != 0 {
		t.Fatalf("guard_fixed with no fix in the log: %+v", sv.GuardFixed)
	}

	const before = "BEFORE-VALUE-ghp_PREVIOUSVALUE0123456789"
	fix := guard.Record{
		Time: "2026-12-20T10:00:00Z", Op: "fix", Finding: f.ID, Recipe: plan.Recipe, Path: plan.Path,
		Key: plan.Change.Key, Before: guard.Before{Existed: true, Value: before},
	}
	writeGuardLog(t, home, fix)
	sv, js := spaceViewJSON(t, v, home)
	if len(sv.GuardFixed) != 1 {
		t.Fatalf("guard_fixed: %+v, want the fixed finding", sv.GuardFixed)
	}
	gf := sv.GuardFixed[0]
	if gf.ID != f.ID || gf.Rule != f.Rule {
		t.Errorf("guard_fixed[0] = %s %s, want %s %s", gf.ID, gf.Rule, f.ID, f.Rule)
	}
	if gf.AgentID == nil || *gf.AgentID == "" {
		t.Error("guard_fixed[0] has no agent")
	}
	for _, lang := range []string{"en", "es"} {
		if gf.Text[lang].Title == "" {
			t.Errorf("guard_fixed[0] has no %s title", lang)
		}
	}
	if strings.Contains(js, "BEFORE-VALUE") || strings.Contains(js, "PREVIOUSVALUE") {
		t.Error("the value the fix log keeps reached the package")
	}

	// Fixed, then undone before the review: it does not count.
	undo := fix
	undo.Op = "undo"
	undo.Time = "2026-12-20T10:05:00Z"
	writeGuardLog(t, home, fix, undo)
	if sv, _ := spaceViewJSON(t, v, home); len(sv.GuardFixed) != 0 {
		t.Fatalf("guard_fixed after Undo: %+v", sv.GuardFixed)
	}
}
