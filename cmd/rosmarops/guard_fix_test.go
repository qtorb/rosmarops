package main

import (
	"bytes"
	"errors"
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

// The window's «fix» and «undo» lines apply and undo the recipe, with the
// signed texts; any other line is not the fix's.
func TestFixOfferHandle(t *testing.T) {
	cat, err := catalog.Load("en")
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	path := filepath.Join(home, ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	orig := "{\n  \"model\": \"opus\"\n}\n"
	if err := os.WriteFile(path, []byte(orig), 0o600); err != nil {
		t.Fatal(err)
	}
	p := guard.Plan{
		FindingID: "f_1", Recipe: rules.ActionManualDefaultMode, Agent: "Claude Code", Home: home, Path: path,
		Change: guard.Change{Key: "permissions.defaultMode", Value: "default"},
	}
	o := &fixOffer{cat: cat, plans: map[string]guard.Plan{"f_1": p}, now: time.Now}

	body, file, ok := o.confirm("f_1")
	if !ok || file != filepath.Join("~", ".claude", "settings.json") ||
		body != "RosmarOps will change one setting in "+file+" so that Claude Code will ask you before every change it makes (manual mode). Nothing else in the file changes, and you can undo it from here." {
		t.Fatalf("confirm = %q, %q, %v", body, file, ok)
	}
	if _, _, ok := o.confirm("f_2"); ok {
		t.Fatal("a finding without a recipe offers a fix")
	}
	if _, _, ok := (*fixOffer)(nil).confirm("f_1"); ok {
		t.Fatal("no offer, yet a fix")
	}

	if _, ok := o.handle("save"); ok {
		t.Fatal("«save» taken as a fix line")
	}
	r, ok := o.handle("fix f_1")
	if !ok || r.Text != "Done. Claude Code uses the new setting the next time you open it." || !r.Undo {
		t.Fatalf("fix = %+v, %v", r, ok)
	}
	if got, _ := os.ReadFile(path); string(got) == orig {
		t.Fatal("not fixed")
	}
	r, ok = o.handle("undo f_1")
	if !ok || r.Text != "Undone. The setting is back as it was before the fix." || r.Undo {
		t.Fatalf("undo = %+v, %v", r, ok)
	}
	if got, _ := os.ReadFile(path); string(got) != orig {
		t.Fatalf("undo not exact:\n%s", got)
	}
}

// Every fix recipe has its visible text, in every language, and it fits after
// «so that {agent} will» / «para que {agent}»: a {target} only for the ask
// rules, nothing else to fill.
func TestEveryRecipeHasItsText(t *testing.T) {
	for _, lang := range catalog.Langs() {
		cat, err := catalog.Load(lang)
		if err != nil {
			t.Fatal(err)
		}
		for _, code := range guard.Recipes {
			key := "guard.recipe." + code
			if !cat.Has(key) {
				t.Errorf("%s: no %s", lang, key)
				continue
			}
			text := cat.Text(key, map[string]string{"target": "~/x"})
			if strings.ContainsAny(text, "{}") {
				t.Errorf("%s: %s leaves a placeholder: %q", lang, key, text)
			}
		}
	}
	if len(guard.Recipes) != 6 {
		t.Errorf("recipes = %v; each new recipe needs the owner's sign-off", guard.Recipes)
	}
}

// settingsIn writes Claude Code's user settings in a new home folder.
func settingsIn(t *testing.T, content string) (home, path string) {
	t.Helper()
	home = t.TempDir()
	path = filepath.Join(home, ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return home, path
}

// A change that only lowers the exposure is not «Fix it»: its button has
// another name, the window says before and after that the notice stays, it
// is not fixable, and it can be undone.
func TestFixOfferReduce(t *testing.T) {
	cat, _ := catalog.Load("en")
	home, path := settingsIn(t, "{}\n")
	p := guard.Plan{
		FindingID: "f_1", Recipe: rules.ActionAskEditRule, Agent: "Claude Code", Home: home, Path: path,
		Change:  guard.Change{Key: "permissions.ask", Rules: []string{"Edit(//h/.codex/config.toml)"}},
		Targets: []string{"~/.codex/config.toml"},
	}
	o := &fixOffer{cat: cat, plans: map[string]guard.Plan{"f_1": p}, kinds: map[string]string{"f_1": guard.OfferReduce}, now: time.Now}
	c := o.card("f_1")
	if !c.Offer || c.Fixable || c.Label != "Apply it" || c.Note != "This lowers the exposure but does not remove the notice." || c.Applied != "" {
		t.Fatalf("card = %+v", c)
	}
	if !strings.Contains(c.Body, c.File) {
		t.Errorf("the body does not name the file: %q", c.Body)
	}
	r, ok := o.handle("fix f_1")
	// The finding shows no line about console commands below: the text does
	// not point to one.
	if !ok || r.State != "reduced" || r.Text != "Applied. The notice stays: this change lowers the exposure but does not remove it." || !r.Undo || len(r.Also) != 0 {
		t.Fatalf("fix = %+v, %v", r, ok)
	}
	if got, _ := os.ReadFile(path); !strings.Contains(string(got), "Edit(//h/.codex/config.toml)") {
		t.Fatalf("the rule was not written: %s", got)
	}
	r, ok = o.handle("undo f_1")
	if !ok || r.State != "undone" {
		t.Fatalf("undo = %+v, %v", r, ok)
	}
	if got, _ := os.ReadFile(path); strings.Contains(string(got), "Edit(") {
		t.Fatalf("the rule is still there after Undo: %s", got)
	}
	// With that line below the text, it says where to look.
	o.why = map[string]bool{"f_1": true}
	if r, ok = o.handle("fix f_1"); !ok || r.State != "reduced" || r.Text != "Applied. The notice stays: see why below." {
		t.Fatalf("fix on a finding with the line below = %+v, %v", r, ok)
	}
}

// «Check it now»: the window closes asking for a review, the review runs,
// and the window opens again on what it found with the line that says how
// many findings fewer there are. Nothing is saved on the way.
func TestCheckItNowRunsAReviewAndOpensAgain(t *testing.T) {
	cat, _ := catalog.Load("en")
	card := func(id string) report.FindingCard { return report.FindingCard{ID: id} }
	offers := []dismissOffer{
		{cat: cat, cards: []report.FindingCard{card("f_1"), card("f_2"), card("f_3")}},
		{cat: cat, cards: []report.FindingCard{card("f_3")}},
		{cat: cat, cards: []report.FindingCard{card("f_3")}},
	}
	loads, reviews, shown := 0, 0, 0
	var lines []checkedLine
	prevOffer, prevReview, prevUI := dismissOfferHook, reviewAgainHook, dismissUIHook
	defer func() {
		dismissOfferHook, reviewAgainHook, dismissUIHook = prevOffer, prevReview, prevUI
		windowChecked, windowCheckAsked = checkedLine{}, false
	}()
	dismissOfferHook = func(string, string, bool) (dismissOffer, bool) { loads++; return offers[loads-1], true }
	reviewAgainHook = func(lang string) error {
		if lang != "en" {
			t.Errorf("the review ran in %q", lang)
		}
		reviews++
		return nil
	}
	dismissUIHook = func(cards []report.FindingCard, _ catalog.Catalog, _ func() report.WindowMap) (findingChoice, bool) {
		shown++
		lines = append(lines, windowChecked)
		if want := len(offers[shown-1].cards); len(cards) != want {
			t.Errorf("window %d shows %d findings, want %d", shown, len(cards), want)
		}
		// The person presses «Check it now» in the first two windows and
		// «Not now» in the third.
		windowCheckAsked = shown < 3
		return findingChoice{}, false
	}
	offerDismissAfterReport("en", filepath.Join(t.TempDir(), "config.json"), "", false, time.Now())
	if shown != 3 || reviews != 2 || loads != 3 {
		t.Fatalf("windows %d, reviews %d, reads %d; want 3, 2, 3", shown, reviews, loads)
	}
	want := []checkedLine{{}, {Text: "Checked again: 2 fewer notices.", Fewer: true}, {Text: "Checked again: the notices are the same."}}
	for i := range want {
		if lines[i] != want[i] {
			t.Errorf("window %d says %+v, want %+v", i+1, lines[i], want[i])
		}
	}
	if windowChecked != (checkedLine{}) || windowCheckAsked {
		t.Errorf("the line or the request outlived the windows: %+v, %v", windowChecked, windowCheckAsked)
	}
}

// A review that does not finish after «Check it now» opens no window again.
func TestCheckItNowReviewFails(t *testing.T) {
	cat, _ := catalog.Load("en")
	shown := 0
	prevOffer, prevReview, prevUI := dismissOfferHook, reviewAgainHook, dismissUIHook
	defer func() {
		dismissOfferHook, reviewAgainHook, dismissUIHook = prevOffer, prevReview, prevUI
		windowChecked, windowCheckAsked = checkedLine{}, false
	}()
	dismissOfferHook = func(string, string, bool) (dismissOffer, bool) {
		return dismissOffer{cat: cat, cards: []report.FindingCard{{ID: "f_1"}}}, true
	}
	reviewAgainHook = func(string) error { return errors.New("no") }
	dismissUIHook = func([]report.FindingCard, catalog.Catalog, func() report.WindowMap) (findingChoice, bool) {
		shown++
		windowCheckAsked = true
		return findingChoice{}, false
	}
	offerDismissAfterReport("en", filepath.Join(t.TempDir(), "config.json"), "", false, time.Now())
	if shown != 1 {
		t.Fatalf("%d windows after a review that did not finish, want 1", shown)
	}
}

// The window's last line «check» asks for a review only in a window that
// can fix; it is never a «save».
func TestWindowCheckLine(t *testing.T) {
	defer func() { windowCheckAsked = false }()
	var reply bytes.Buffer
	if _, saved := driveMapWindow(strings.NewReader("check\n"), &mapWindowSession{fix: &fixOffer{}}, &reply); saved || !windowCheckAsked {
		t.Fatalf("check in a window that can fix: saved %v, asked %v", saved, windowCheckAsked)
	}
	windowCheckAsked = false
	if _, saved := driveMapWindow(strings.NewReader("check\n"), &mapWindowSession{}, &reply); saved || windowCheckAsked {
		t.Fatalf("check in a window that cannot fix: saved %v, asked %v", saved, windowCheckAsked)
	}
}

// A change that is already in the file has no button: only the line that
// says so. Its finding is still one the window opens on.
func TestFixOfferApplied(t *testing.T) {
	cat, _ := catalog.Load("en")
	home, _ := settingsIn(t, `{"permissions": {"ask": ["Edit(//h/.codex/config.toml)"]}}`+"\n")
	f := rules.Finding{ID: "f_0123456789abcdef", Rule: rules.RuleForeignAgentConfigWritable}
	f.Params.Agent = "Claude Code"
	f.Actions = []rules.Action{{
		Code: rules.ActionAskEditRule, Completeness: rules.CompletenessPartial,
		File: filepath.Join(home, ".claude", "settings.json"), Rules: []string{"Edit(//h/.codex/config.toml)"},
	}}
	o := newFixOffer(cat, report.V2{Findings: []rules.Finding{f}}, home)
	c := o.card(f.ID)
	if c.Offer || c.Fixable || c.Label != "" || c.Body != "" || c.Applied != "Already applied: Claude Code asks you before editing this with its file tools." {
		t.Fatalf("card = %+v", c)
	}
	if !o.known(f.ID) || o.known("f_other") {
		t.Error("known is wrong")
	}
	before, _ := os.ReadFile(filepath.Join(home, ".claude", "settings.json"))
	if r, ok := o.handle("fix " + f.ID); !ok || r.Text != "" || r.State != "" {
		t.Fatalf("a fix line for an applied change did something: %+v", r)
	}
	if after, _ := os.ReadFile(filepath.Join(home, ".claude", "settings.json")); string(after) != string(before) {
		t.Error("the settings changed")
	}
	// For reading: its own line.
	f.Actions[0].Code = rules.ActionAskReadRule
	f.Actions[0].Rules = []string{"Read(//h/.codex/config.toml)"}
	path := filepath.Join(home, ".claude", "settings.json")
	if err := os.WriteFile(path, []byte(`{"permissions": {"ask": ["Read(//h/.codex/config.toml)"]}}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	o = newFixOffer(cat, report.V2{Findings: []rules.Finding{f}}, home)
	if c := o.card(f.ID); c.Applied != "Already applied: Claude Code asks you before reading this with its file tools." {
		t.Fatalf("read card = %+v", c)
	}
}

// One change that fixes several findings says so before and after, marks
// all of them, and Undo from any of them puts all of them back. A finding
// the same change only lowers the exposure of is not one of them.
func TestFixOfferOneChangeSeveralFindings(t *testing.T) {
	cat, _ := catalog.Load("en")
	home, path := settingsIn(t, `{"permissions": {"defaultMode": "auto"}}`+"\n")
	plan := func(id string) guard.Plan {
		return guard.Plan{
			FindingID: id, Recipe: rules.ActionManualDefaultMode, Agent: "Claude Code", Home: home, Path: path,
			Change: guard.Change{Key: "permissions.defaultMode", Value: "default"},
		}
	}
	other := plan("f_4")
	other.Change.Value = "plan"
	o := &fixOffer{
		cat: cat, now: time.Now,
		plans: map[string]guard.Plan{"f_1": plan("f_1"), "f_2": plan("f_2"), "f_3": plan("f_3"), "f_4": other},
		kinds: map[string]string{"f_1": guard.OfferFix, "f_2": guard.OfferFix, "f_3": guard.OfferReduce, "f_4": guard.OfferFix},
	}
	if c := o.card("f_1"); !c.Fixable || c.Label != "Fix it" || c.Note != "This one change fixes 2 notices." {
		t.Fatalf("card f_1 = %+v", c)
	}
	if c := o.card("f_4"); !c.Fixable || c.Note != "" {
		t.Fatalf("card f_4 = %+v", c)
	}
	if c := o.card("f_3"); c.Fixable || c.Note != "This lowers the exposure but does not remove the notice." {
		t.Fatalf("card f_3 = %+v", c)
	}
	r, ok := o.handle("fix f_1")
	if !ok || r.State != "done" || len(r.Also) != 1 || r.Also[0] != "f_2" ||
		r.Text != "Done. This one change fixes 2 notices. Claude Code uses the new setting the next time you open it." {
		t.Fatalf("fix = %+v, %v", r, ok)
	}
	// Undo from the other finding undoes the one change.
	r, ok = o.handle("undo f_2")
	if !ok || r.State != "undone" || len(r.Also) != 1 || r.Also[0] != "f_1" {
		t.Fatalf("undo = %+v, %v", r, ok)
	}
	if got, _ := os.ReadFile(path); !strings.Contains(string(got), `"auto"`) {
		t.Fatalf("not undone: %s", got)
	}
}
