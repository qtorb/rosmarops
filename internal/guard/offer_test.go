package guard

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/qtorb/rosmarops/internal/rules"
)

// askFinding is a finding whose one recipe adds an ask rule on a file of
// another agent to Claude Code's user settings in home.
func askFinding(home, completeness string) rules.Finding {
	f := rules.Finding{ID: "f_0123456789abcdef", Rule: rules.RuleForeignAgentConfigWritable}
	f.Params.Agent = "Claude Code"
	f.Actions = []rules.Action{{
		Code: rules.ActionAskEditRule, Completeness: completeness,
		File:  filepath.Join(home, ".claude", "settings.json"),
		Rules: []string{"Edit(//h/.codex/config.toml)", "Edit(//h/.codex/AGENTS.md)"},
	}}
	return f
}

func writeSettings(t *testing.T, home, content string) {
	t.Helper()
	dir := filepath.Join(home, ".claude")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// «Fix it» is only a change that makes the finding go away; one that only
// lowers the exposure is another offer, and one already in the file is no
// offer at all.
func TestOfferForKinds(t *testing.T) {
	noEnv := func(string) string { return "" }
	for _, tc := range []struct {
		name, completeness, settings, want string
	}{
		{"removes the finding", rules.CompletenessFull, "{}\n", OfferFix},
		{"only lowers the exposure", rules.CompletenessPartial, "{}\n", OfferReduce},
		{"radius only", rules.CompletenessRadiusOnly, "{}\n", OfferReduce},
		{"no settings file yet", rules.CompletenessPartial, "", OfferReduce},
		{"one of the two rules is there", rules.CompletenessPartial, `{"permissions": {"ask": ["Edit(//h/.codex/config.toml)"]}}` + "\n", OfferReduce},
		{"both rules are there", rules.CompletenessPartial, `{"permissions": {"ask": ["Edit(//h/.codex/AGENTS.md)", "Bash(rm *)", "Edit(//h/.codex/config.toml)"]}}` + "\n", OfferApplied},
		{"both rules are there, and it would remove it", rules.CompletenessFull, `{"permissions": {"ask": ["Edit(//h/.codex/config.toml)", "Edit(//h/.codex/AGENTS.md)"]}}` + "\n", OfferApplied},
		// A file RosmarOps cannot rewrite is not taken as already changed.
		{"settings with a comment", rules.CompletenessPartial, "{\n  // mine\n}\n", OfferReduce},
	} {
		home := t.TempDir()
		if tc.settings != "" {
			writeSettings(t, home, tc.settings)
		}
		o, err := OfferFor(askFinding(home, tc.completeness), home, noEnv)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if o.Kind != tc.want {
			t.Errorf("%s: kind %q, want %q", tc.name, o.Kind, tc.want)
		}
		if o.CanApply() != (tc.want != OfferApplied) {
			t.Errorf("%s: CanApply %v", tc.name, o.CanApply())
		}
		if o.Plan.Removes != (tc.completeness == rules.CompletenessFull) {
			t.Errorf("%s: Removes %v", tc.name, o.Plan.Removes)
		}
	}
}

// A key that already holds the recipe's value is applied too.
func TestOfferForAppliedValue(t *testing.T) {
	noEnv := func(string) string { return "" }
	home := t.TempDir()
	f := rules.Finding{ID: "f_0123456789abcdef"}
	f.Actions = []rules.Action{{
		Code: rules.ActionManualDefaultMode, Completeness: rules.CompletenessFull,
		File: filepath.Join(home, ".claude", "settings.json"),
	}}
	writeSettings(t, home, `{"permissions": {"defaultMode": "auto"}}`+"\n")
	if o, err := OfferFor(f, home, noEnv); err != nil || o.Kind != OfferFix {
		t.Fatalf("auto: %+v, %v", o, err)
	}
	writeSettings(t, home, `{"permissions": {"defaultMode": "default"}}`+"\n")
	if o, err := OfferFor(f, home, noEnv); err != nil || o.Kind != OfferApplied {
		t.Fatalf("default: %+v, %v", o, err)
	}
	// Reading the file to know changes nothing in it.
	got, _ := os.ReadFile(filepath.Join(home, ".claude", "settings.json"))
	if string(got) != `{"permissions": {"defaultMode": "default"}}`+"\n" {
		t.Errorf("settings changed: %s", got)
	}
	if _, err := os.Stat(Dir(home)); !os.IsNotExist(err) {
		t.Errorf("the offer wrote the Guard folder: %v", err)
	}
}

// A finding without a recipe has no offer.
func TestOfferForNoRecipe(t *testing.T) {
	f := rules.Finding{ID: "f_0123456789abcdef", Actions: []rules.Action{{Code: "remove_from_disk"}}}
	if _, err := OfferFor(f, t.TempDir(), nil); err != ErrNoFix {
		t.Fatalf("err = %v", err)
	}
}

func TestSameChange(t *testing.T) {
	a := Plan{Path: "/h/.claude/settings.json", Change: Change{Key: "permissions.defaultMode", Value: "default"}}
	b := a
	if !SameChange(a, b) {
		t.Error("the same change is not the same")
	}
	b.Change.Value = "plan"
	if SameChange(a, b) {
		t.Error("another value is the same change")
	}
	b = a
	b.Path = "/h/.cursor/sandbox.json"
	if SameChange(a, b) {
		t.Error("another file is the same change")
	}
	r1 := Plan{Path: "/p", Change: Change{Key: "permissions.ask", Rules: []string{"Edit(a)", "Edit(b)"}}}
	r2 := Plan{Path: "/p", Change: Change{Key: "permissions.ask", Rules: []string{"Edit(b)", "Edit(a)"}}}
	r3 := Plan{Path: "/p", Change: Change{Key: "permissions.ask", Rules: []string{"Edit(a)"}}}
	if !SameChange(r1, r2) || SameChange(r1, r3) {
		t.Error("list entries compared wrong")
	}
}
