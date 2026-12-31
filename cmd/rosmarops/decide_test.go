package main

import (
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/qtorb/rosmarops/internal/config"
	"github.com/qtorb/rosmarops/internal/guard"
	"github.com/qtorb/rosmarops/internal/hash"
	"github.com/qtorb/rosmarops/internal/report"
	"github.com/qtorb/rosmarops/internal/state"
)

// decideSetup is the findings window's test home with its latest review,
// and the ids of that review's problems.
func decideSetup(t *testing.T) (cfgPath, stPath string, problems []string) {
	t.Helper()
	cfgPath, stPath, reports := bv184CmdSetup(t)
	v, err := report.ReadV2(report.DataDir(reports), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	problems = report.ProblemIDs(v)
	if len(problems) == 0 {
		t.Fatal("the fixture has no problems")
	}
	return cfgPath, stPath, problems
}

func readAllow(t *testing.T, cfgPath string) config.AllowList {
	t.Helper()
	cfg, err := config.LoadConfig(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	return cfg.AllowList
}

// A link's id that is malformed, or not in the latest review, opens nothing
// and says why; opening a valid one writes nothing.
func TestDecideRefusals(t *testing.T) {
	cfgPath, stPath, problems := decideSetup(t)
	before, _ := os.ReadFile(cfgPath)
	for _, c := range []struct {
		name string
		load func() *decideRefusal
		want string
	}{
		{"bad problem", func() *decideRefusal {
			_, r := loadProblemDecision("en", cfgPath, stPath, guard.ProblemAccept, "p_XYZ")
			return r
		}, "guard.link.invalid"},
		{"unknown problem", func() *decideRefusal {
			_, r := loadProblemDecision("en", cfgPath, stPath, guard.ProblemDismiss, "p_0000000000000000")
			return r
		}, "guard.link.not_found"},
		{"bad finding", func() *decideRefusal {
			_, r := loadFixDecision("en", cfgPath, stPath, "f_x")
			return r
		}, "guard.link.invalid"},
		{"unknown finding", func() *decideRefusal {
			_, r := loadFixDecision("en", cfgPath, stPath, "f_0000000000000000")
			return r
		}, "guard.link.not_found"},
		{"opened", func() *decideRefusal {
			_, r := loadProblemDecision("en", cfgPath, stPath, guard.ProblemAccept, problems[0])
			return r
		}, ""},
	} {
		r := c.load()
		got := ""
		if r != nil {
			got = r.key
		}
		if got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	if after, _ := os.ReadFile(cfgPath); string(after) != string(before) {
		t.Error("opening a link wrote config.json")
	}
}

// Accepting a problem shows the file and the entries it adds, accepts every
// pending notice of it and nothing else, and Undo puts the lists back.
func TestDecideAcceptAndUndo(t *testing.T) {
	cfgPath, stPath, problems := decideSetup(t)
	d, r := loadProblemDecision("en", cfgPath, stPath, guard.ProblemAccept, problems[0])
	if r != nil {
		t.Fatal(r.key)
	}
	v := d.confirmView()
	if v.Box == nil || v.Notice == nil || v.Primary == nil || len(v.Secondary) != 1 || v.Secondary[0].ID != decideBtnNotNow {
		t.Fatalf("confirmation %+v", v)
	}
	if v.Box.Adds[0] != "allow_list.accepted" || len(v.Box.Adds) != 1+len(d.ids) {
		t.Errorf("adds %v for %v", v.Box.Adds, d.ids)
	}
	if many := len(d.ids) > 1; many != strings.Contains(strings.Join(v.Lines, "\n"), " notices") {
		t.Errorf("%d notices, lines %v", len(d.ids), v.Lines)
	}
	before := readAllow(t, cfgPath)
	now := time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC)
	done := d.apply(now)
	if done.Primary == nil || done.Primary.ID != decideBtnCheck {
		t.Fatalf("after %+v", done)
	}
	al := readAllow(t, cfgPath)
	var got []string
	for _, e := range al.Accepted {
		got = append(got, e.ID)
	}
	// What config.json already accepted stays accepted.
	want := map[string]bool{}
	for _, id := range d.ids {
		want[id] = true
	}
	for _, e := range before.Accepted {
		want[e.ID] = true
	}
	gotSet := map[string]bool{}
	for _, id := range got {
		gotSet[id] = true
	}
	if !reflect.DeepEqual(gotSet, want) || len(al.Dismissed) != 0 {
		t.Errorf("accepted %v dismissed %v, want %v", got, al.Dismissed, d.ids)
	}
	// The integrity reference follows the file: the next command does not
	// ask «configuration changed».
	raw, _ := os.ReadFile(cfgPath)
	if st, err := state.LoadState(stPath); err != nil || st.Integrity.ConfigSHA256 != hash.Bytes(raw) {
		t.Errorf("the integrity reference does not follow config.json: %v", err)
	}
	d.undo(now)
	if al := readAllow(t, cfgPath); !reflect.DeepEqual(al.Accepted, before.Accepted) || !reflect.DeepEqual(al.Dismissed, before.Dismissed) {
		t.Errorf("undo left %+v, want %+v", al, before)
	}
}

// Dismissing a problem with an accepted notice dismisses it too, and keeps
// the other accepted findings accepted.
func TestDecideDismissKeepsOthers(t *testing.T) {
	cfgPath, stPath, problems := decideSetup(t)
	if len(problems) < 2 {
		t.Skip("the fixture has one problem")
	}
	now := time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC)
	a, _ := loadProblemDecision("en", cfgPath, stPath, guard.ProblemAccept, problems[1])
	a.apply(now)
	d, r := loadProblemDecision("en", cfgPath, stPath, guard.ProblemDismiss, problems[0])
	if r != nil {
		t.Fatal(r.key)
	}
	if d.confirmView().Box.Adds[0] != "allow_list.dismissed" {
		t.Errorf("box %v", d.confirmView().Box)
	}
	d.apply(now)
	al := readAllow(t, cfgPath)
	acc := map[string]bool{}
	for _, e := range al.Accepted {
		acc[e.ID] = true
	}
	for _, id := range a.ids {
		if !acc[id] {
			t.Errorf("%s lost its acceptance", id)
		}
	}
	if len(al.Dismissed) != len(d.ids) {
		t.Errorf("accepted %v dismissed %v", al.Accepted, al.Dismissed)
	}
}

// The window host writes only on «confirm»: «Not now» and the X write
// nothing, and the buttons are off while it writes.
func TestDecideHostWritesOnlyOnConfirm(t *testing.T) {
	cfgPath, stPath, problems := decideSetup(t)
	before, _ := os.ReadFile(cfgPath)
	for _, ev := range []string{"press " + decideBtnNotNow, "closed"} {
		d, _ := loadProblemDecision("en", cfgPath, stPath, guard.ProblemAccept, problems[0])
		ui := newFakeUI()
		ui.ev <- ev
		(&decideHost{d: &d, ui: ui, now: time.Now}).run()
		if after, _ := os.ReadFile(cfgPath); string(after) != string(before) {
			t.Fatalf("%s wrote config.json", ev)
		}
	}
	d, _ := loadProblemDecision("en", cfgPath, stPath, guard.ProblemAccept, problems[0])
	checked := false
	ui := newFakeUI()
	ui.ev <- "press " + decideBtnConfirm
	ui.ev <- "press " + decideBtnCheck
	(&decideHost{d: &d, ui: ui, now: time.Now, checkNow: func() { checked = true }}).run()
	if len(readAllow(t, cfgPath).Accepted) == 0 || !checked {
		t.Fatalf("confirm did not write, or «Check it now» did not open the start window")
	}
	views := ui.views
	if len(views) < 3 || views[1].Primary == nil || views[1].Primary.Enabled || views[1].Secondary[0].Enabled {
		t.Errorf("the buttons were not off while writing: %+v", views)
	}
}

// Only a problem link of the exact form becomes a command, and it carries
// only the id.
func TestProblemLinkArgs(t *testing.T) {
	got, ok := problemLinkArgs([]string{"rosmarops://dismiss/p_0123456789abcdef"})
	if !ok || !reflect.DeepEqual(got, []string{"findings", "--dismiss", "p_0123456789abcdef"}) {
		t.Errorf("%v %v", got, ok)
	}
	for _, args := range [][]string{
		{"rosmarops://accept/p_0123456789abcdef", "--x"},
		{"rosmarops://accept/p_0123456789abcdeF"},
		{"rosmarops://fix/p_0123456789abcdef"},
	} {
		if _, ok := problemLinkArgs(args); ok {
			t.Errorf("%v accepted", args)
		}
	}
}
