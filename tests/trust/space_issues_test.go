package trust_test

// The space package carries the report's problems (issues[]) and each
// finding's problem (findings[].issue), grouped by the report's own rules:
// one problem, one row, in the space as in the report.

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/report"
)

func TestSpaceViewIssues(t *testing.T) {
	v, g := appContractReport(t, nil)
	sv, err := report.BuildSpaceView(v, &g, fcHome, "0.13.0-contract")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := report.RenderSpaceViewJSON(sv); err != nil {
		t.Fatalf("the package with its problems is not valid: %v", err)
	}
	if out := os.Getenv("ROSMAROPS_ISSUES_OUT"); out != "" {
		b, _ := json.MarshalIndent(sv.Issues, "", "  ")
		_ = os.WriteFile(out, b, 0o600)
	}
	if len(sv.Issues) == 0 || len(sv.Issues) >= len(sv.Findings) {
		t.Fatalf("%d problems for %d findings: nothing was grouped", len(sv.Issues), len(sv.Findings))
	}
	byKey := map[string]*report.SVIssue{}
	kinds := map[string]bool{}
	for i := range sv.Issues {
		is := &sv.Issues[i]
		if byKey[is.Key] != nil {
			t.Errorf("problem %s is listed twice", is.Key)
		}
		byKey[is.Key] = is
		kinds[is.Kind] = true
		for _, lang := range []string{"en", "es"} {
			title := is.Text[lang].Title
			if title == "" || strings.ContainsAny(title, "{}<>") || strings.Contains(title, "&amp;") || strings.Contains(title, "&#") {
				t.Errorf("problem %s: title in %s is %q", is.Key, lang, title)
			}
		}
		if strings.Contains(is.Key, "/") || strings.Contains(is.Key, `\`) {
			t.Errorf("problem key %q carries a path or an address", is.Key)
		}
	}
	for _, k := range []string{"cred", "config", "one"} {
		if !kinds[k] {
			t.Errorf("no problem of kind %s: the fixture does not exercise it", k)
		}
	}
	count := map[string]int{}
	red := map[string]bool{}
	for _, f := range sv.Findings {
		if f.AcceptedDate != "" {
			if f.Issue != "" {
				t.Errorf("accepted finding %s is in problem %s", f.ID, f.Issue)
			}
			continue
		}
		is := byKey[f.Issue]
		if is == nil {
			t.Errorf("finding %s (%s): problem %q is not in issues[]", f.ID, f.Rule, f.Issue)
			continue
		}
		count[f.Issue]++
		red[f.Issue] = red[f.Issue] || f.Severity == "red"
		// A problem of its own carries its finding's own title.
		if is.Kind == "one" && is.Key != "one:"+f.ID {
			t.Errorf("finding %s is in %s", f.ID, is.Key)
		}
	}
	for key, is := range byKey {
		if is.Count != count[key] {
			t.Errorf("problem %s says %d findings and has %d", key, is.Count, count[key])
		}
		want := "yellow"
		if red[key] {
			want = "red"
		}
		if is.Severity != want {
			t.Errorf("problem %s is %s and its worst finding is %s", key, is.Severity, want)
		}
	}
	// Grouping lists, it does not count: the findings are all still there.
	if len(sv.Findings) != len(v.Findings) {
		t.Errorf("the package has %d findings and the report %d", len(sv.Findings), len(v.Findings))
	}
}
