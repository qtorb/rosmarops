package report_test

import (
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

// A change that only lowers the exposure is not «Fix it» in the report: the
// same link under another name, the line that says the notice stays, and no
// fixable mark on the map.
func TestReportReduceIsNotFixIt(t *testing.T) {
	g := v2Graph(t)
	v := buildV2(t, &g, report.Build("t", nil, nil, 0, 0, 0, 0, nil))
	f := reduceFinding(t, v)
	for _, lang := range []string{"en", "es"} {
		cat, _ := catalog.Load(lang)
		page := renderHTML(t, lang, v)
		want := `<p class="fixgo"><a class="fixbtn" href="rosmarops://fix/` + f.ID + `">` + htmlEscape(cat.Text("guard.reduce.button", nil)) + `</a></p>` +
			`<p class="how">` + htmlEscape(cat.Text("guard.html.opens", nil)) + `</p>` +
			`<p class="how">` + htmlEscape(cat.Text("guard.reduce.confirm", nil)) + `</p>`
		if !strings.Contains(page, want) {
			t.Errorf("%s: no «Apply it» and its line for %s", lang, f.ID)
		}
		if strings.Contains(page, `href="rosmarops://fix/`+f.ID+`">`+htmlEscape(cat.Text("guard.fix.button", nil))+`<`) {
			t.Errorf("%s: %s is offered as «Fix it»", lang, f.ID)
		}
		d := mapData(t, page)
		if fd, ok := d["findings"].(map[string]any)[f.ID].(map[string]any); ok && fd["guard"] == true {
			t.Errorf("%s: %s is marked fixable on the map", lang, f.ID)
		}
	}
}

// A change that is already in the agent's file is not offered again: no
// link for that finding, the line that says it is applied, and fixable
// false in the package for the space.
func TestReportAppliedIsNotOfferedAgain(t *testing.T) {
	home := t.TempDir()
	g := v2Graph(t)
	v := buildV2(t, &g, report.Build("t", nil, nil, 0, 0, 0, 0, nil))
	v.OS = "windows"
	var f rules.Finding
	for i := range v.Findings {
		p, err := guard.PlanFor(v.Findings[i], "/h", os.Getenv)
		if err != nil || p.Recipe != rules.ActionAskEditRule {
			continue
		}
		// The recipe's file, in this test's home folder, already holds
		// every rule the recipe would add.
		settings := filepath.Join(home, ".claude", "settings.json")
		var held []string
		for j, a := range v.Findings[i].Actions {
			if a.Code == p.Recipe {
				v.Findings[i].Actions[j].File = settings
				held = a.Rules
			}
		}
		if err := os.MkdirAll(filepath.Dir(settings), 0o700); err != nil {
			t.Fatal(err)
		}
		body := `{"permissions": {"ask": ["` + strings.Join(held, `", "`) + `"]}}` + "\n"
		if err := os.WriteFile(settings, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		f = v.Findings[i]
		break
	}
	if f.ID == "" {
		t.Fatal("no finding with an ask rule recipe")
	}
	if o, err := guard.OfferFor(f, home, os.Getenv); err != nil || o.Kind != guard.OfferApplied {
		t.Fatalf("offer = %+v, %v", o, err)
	}
	for _, lang := range []string{"en", "es"} {
		cat, _ := catalog.Load(lang)
		page := report.RenderHTML(v, cat, home, time.UTC)
		if strings.Contains(page, `href="rosmarops://fix/`+f.ID+`"`) {
			t.Errorf("%s: %s still has a link to fix it", lang, f.ID)
		}
		line := htmlEscape(cat.Text("guard.applied", map[string]string{"agent": f.Params.Agent}))
		if !strings.Contains(page, `<p class="how">`+line+`</p>`) {
			t.Errorf("%s: no «Already applied» line for %s", lang, f.ID)
		}
		d := mapData(t, page)
		if fd, ok := d["findings"].(map[string]any)[f.ID].(map[string]any); ok && fd["guard"] == true {
			t.Errorf("%s: %s is marked fixable on the map", lang, f.ID)
		}
	}
	sv, _ := spaceViewJSON(t, v, home)
	for _, sf := range sv.Findings {
		if sf.ID == f.ID && sf.Fixable {
			t.Errorf("%s is fixable in the package for the space", f.ID)
		}
	}
}

// A finding about a file an agent can change, that rests on console
// commands the agent may run without asking, says so and names the settings
// file those permissions are in: in the report, in the window's card (on
// its own) and in the package for the space. Never a rule's text.
func TestWhyShellLine(t *testing.T) {
	g := v2Graph(t)
	v := buildV2(t, &g, report.Build("t", nil, nil, 0, 0, 0, 0, nil))
	v.OS = "windows"
	shell := map[string]bool{}
	for _, e := range g.Edges {
		for _, a := range e.Assumptions {
			if a == "shell_write_unchecked" || a == "code_launcher_rule" {
				shell[e.ID] = true
			}
		}
	}
	writable := map[string]bool{
		rules.RuleForeignAgentConfigWritable: true, rules.RuleForeignAgentInstructionsWritable: true,
		rules.RuleOwnInstructionsWritable: true, rules.RuleOwnConfigWritable: true,
	}
	sv, _ := spaceViewJSON(t, v, "/h")
	for _, lang := range []string{"en", "es"} {
		cat, _ := catalog.Load(lang)
		page := renderHTML(t, lang, v)
		cards := map[string]report.FindingCard{}
		for _, c := range report.FindingCards(v, cat, "/h") {
			cards[c.ID] = c
		}
		with := 0
		for _, f := range v.Findings {
			rests := false
			for _, id := range f.Evidence.Edges {
				rests = rests || shell[id]
			}
			c := cards[f.ID]
			if !writable[f.Rule] || !rests {
				if c.Why != "" {
					t.Errorf("%s: %s (%s) has a why line: %q", lang, f.ID, f.Rule, c.Why)
				}
				continue
			}
			with++
			want := cat.Text("finding.why.shell", map[string]string{"agent": f.Params.Agent, "files": "~/.claude/settings.json"})
			if c.Why != want {
				t.Errorf("%s: %s: why = %q, want %q", lang, f.ID, c.Why, want)
			}
			if strings.Contains(c.WhatItMeans, want) {
				t.Errorf("%s: %s: the card repeats the line in «what it means»", lang, f.ID)
			}
			if strings.Contains(c.Why, "Bash(") || strings.Contains(c.Why, "#/permissions") {
				t.Errorf("%s: %s: the line shows a rule: %q", lang, f.ID, c.Why)
			}
			if !strings.Contains(page, htmlEscape(want)) {
				t.Errorf("%s: %s: the report does not say why", lang, f.ID)
			}
			for _, sf := range sv.Findings {
				if sf.ID == f.ID && !strings.HasSuffix(sf.Text[lang].WhatItMeans, want) {
					t.Errorf("%s: %s: the package for the space does not say why: %q", lang, f.ID, sf.Text[lang].WhatItMeans)
				}
			}
		}
		if with == 0 {
			t.Fatalf("%s: no finding rests on console commands: the test no longer tests it", lang)
		}
	}
}
