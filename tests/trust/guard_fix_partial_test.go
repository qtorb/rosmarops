package trust_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/guard"
	"github.com/qtorb/rosmarops/internal/report"
	"github.com/qtorb/rosmarops/internal/rules"
)

// A change that only lowers the exposure, from end to end with the binary:
// Claude Code may run console commands without asking (a broad Bash rule),
// so asking before its file tools edit another agent's settings does not
// remove the finding. `rosmarops fix` says so before and after, never
// «Done»; the next review does not offer the same change again, does not
// count the finding as fixable, and the finding says why it still stands
// and in which settings file those permissions are.
func TestFixThatOnlyLowersExposureIsNotOfferedAgain(t *testing.T) {
	s := newSandbox(t)
	for _, d := range []string{".claude", ".codex"} {
		if err := os.MkdirAll(filepath.Join(s.home, d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	settings := filepath.Join(s.home, ".claude", "settings.json")
	mustWrite(t, settings, `{"permissions": {"allow": ["Bash(node -e *)"]}}`+"\n")
	mustWrite(t, filepath.Join(s.home, ".codex", "config.toml"), "model = \"gpt-5.5\"\n")
	s.runAll(t, nil)
	cat, err := catalog.Load("en")
	if err != nil {
		t.Fatal(err)
	}
	g := &guardSandbox{sandbox: s, cat: cat}
	noEnv := func(string) string { return "" }
	dataDir := report.DataDir(report.DefaultReportDirIn(s.home))
	review := func() report.V2 {
		t.Helper()
		v, err := report.ReadV2(dataDir, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}

	// The finding: Claude Code can change Codex's settings, and the change
	// RosmarOps has for it only lowers the exposure.
	var f rules.Finding
	var offer guard.Offer
	for _, c := range review().Findings {
		if c.Rule != rules.RuleForeignAgentConfigWritable || c.Params.Agent != "Claude Code" || c.Params.TargetAgent != "Codex" {
			continue
		}
		o, err := guard.OfferFor(c, s.home, noEnv)
		if err != nil {
			t.Fatalf("%s has no recipe: %v", c.ID, err)
		}
		f, offer = c, o
	}
	if f.ID == "" {
		t.Fatal("the review has no «Claude Code can change Codex's settings»")
	}
	if offer.Kind != guard.OfferReduce || offer.Plan.Recipe != rules.ActionAskEditRule {
		t.Fatalf("offer = %s %s, want reduce ask_edit_rule", offer.Kind, offer.Plan.Recipe)
	}
	why := cat.Text("finding.why.shell", map[string]string{"agent": "Claude Code", "files": "~/.claude/settings.json"})
	page := func() string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(report.DefaultReportDirIn(s.home), report.LangFileName("en")))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	if !strings.Contains(page(), why) {
		t.Errorf("the report does not say why the finding stands: %q", why)
	}

	// Applying it: the truth before and after, and the rule is written.
	out := g.fix(t, nil, "y\n", nil, f.ID)
	if !strings.Contains(out, cat.Text("guard.reduce.confirm", nil)) {
		t.Errorf("no «does not remove the notice» before the question:\n%s", out)
	}
	if !strings.Contains(out, cat.Text("guard.reduce.done.plain", nil)) {
		t.Errorf("no «Applied. The notice stays» after it:\n%s", out)
	}
	if strings.Contains(out, "Done.") {
		t.Errorf("it says «Done» for a change that does not remove the notice:\n%s", out)
	}
	after, err := os.ReadFile(settings)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range offer.Plan.Change.Rules {
		if !strings.Contains(string(after), r) {
			t.Fatalf("the rule %s was not written:\n%s", r, after)
		}
	}

	// The next review.
	rerun := exec.Command(s.binary, "run")
	rerun.Dir, rerun.Env = s.work, s.env
	_, _ = rerun.CombinedOutput() // a yellow or red review exits non-zero
	var again rules.Finding
	for _, c := range review().Findings {
		if c.ID == f.ID {
			again = c
		}
	}
	if again.ID == "" {
		t.Fatalf("the finding went away: the change removed it, so this test no longer tests a change that does not")
	}
	o, err := guard.OfferFor(again, s.home, noEnv)
	if err != nil {
		t.Fatalf("after the review: %v", err)
	}
	if o.Kind != guard.OfferApplied {
		t.Errorf("after the review the offer is %q, want applied: the same change is offered again", o.Kind)
	}
	html := page()
	if strings.Contains(html, `href="rosmarops://fix/`+f.ID+`"`) {
		t.Error("the report still has a link to apply the change")
	}
	if !strings.Contains(html, cat.Text("guard.applied", map[string]string{"agent": "Claude Code"})) {
		t.Error("the report does not say the change is already applied")
	}
	if !strings.Contains(html, why) {
		t.Error("after the change the report no longer says why the finding stands")
	}
	// Asking again changes nothing and asks nothing: it says it is applied.
	before := after
	out = g.fix(t, nil, "", nil, f.ID)
	if !strings.Contains(out, cat.Text("guard.applied", map[string]string{"agent": "Claude Code"})) || strings.Contains(out, "[y/N]") {
		t.Errorf("a second `rosmarops fix`:\n%s", out)
	}
	if now, _ := os.ReadFile(settings); string(now) != string(before) {
		t.Error("a second `rosmarops fix` changed the settings")
	}
	// Undo still puts the setting back.
	out = g.fix(t, nil, "", nil, "--undo", f.ID)
	if !strings.Contains(out, cat.Text("guard.fix.undone", nil)) {
		t.Errorf("undo:\n%s", out)
	}
	if now, _ := os.ReadFile(settings); strings.Contains(string(now), "Edit(") {
		t.Errorf("the rule is still there after Undo:\n%s", now)
	}
}
