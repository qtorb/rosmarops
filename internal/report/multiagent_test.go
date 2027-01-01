package report_test

import (
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/index"
	"github.com/qtorb/rosmarops/internal/knowledge"
	"github.com/qtorb/rosmarops/internal/memory"
	"github.com/qtorb/rosmarops/internal/platform"
	"github.com/qtorb/rosmarops/internal/report"
	"github.com/qtorb/rosmarops/internal/rules"
	"github.com/qtorb/rosmarops/internal/scan/secrets"
)

// twoAgents is a report of Claude Code and Cursor over the same key, Cursor
// with the lower score, after two earlier runs (so the memory shows each
// agent's evolution); the findings are put in an order where Claude Code's
// come first in each group, so that only v3 §10 can bring Cursor's up.
func twoAgents(t *testing.T) report.V2 {
	t.Helper()
	return twoAgentsAfter(t, 35, 29)
}

// twoAgentsAfter is twoAgents with the previous run's scores prevCC (Claude
// Code) and prevCU (Cursor).
func twoAgentsAfter(t *testing.T, prevCC, prevCU int) report.V2 {
	t.Helper()
	g := v2GraphFull(t, []platform.CredentialEntry{
		{Path: "/src/a/dashboard/.env.local", Line: 4, Key: "SUPABASE_SERVICE_ROLE_KEY", Value: secrets.NewSecretValue(serviceRoleJWT)},
	}, []string{"/src/a/CLAUDE.md"})
	bases, _ := knowledge.All()
	n := func(v int) *int { return &v }
	entry := func(day string, cc, cu int) index.Entry {
		return index.Entry{
			Date: day, IndexVersion: index.Version, RulesVersion: rules.Version, KnowledgeVersion: knowledge.CompositeOf(bases),
			Agents: []index.EntryAgent{{Agent: "Claude Code", Value: n(cc)}, {Agent: "Grok Build (ex Cursor)", Value: n(cu)}},
			Scope:  index.EntryScope{Agents: []string{"Claude Code", "Grok Build (ex Cursor)"}, Repos: 2},
		}
	}
	history := []index.Entry{entry("2026-10-20", 41, 33), entry("2026-10-22", prevCC, prevCU)}
	v, _ := report.BuildV2(report.V2Input{
		Graph: &g, GraphSHA256: strings.Repeat("ab", 32), Bases: bases, Base: bases[knowledge.ClaudeCodeProduct],
		RepoRoots: []string{"/src/a", "/src/b"}, Families: [][]string{{"/src/a"}, {"/src/b"}},
		V1: report.Build("t", nil, nil, 0, 0, 0, 0, nil), GeneratedAt: v2Now,
		History: history, Previous: &history[1], Memory: memory.File{SchemaVersion: 1, Runs: 2}, Salt: []byte("0123456789abcdef0123456789abcdef"),
	})
	v = cloneV2(v)
	// Claude Code's findings first in each severity (a stable reorder).
	var cc, rest []rules.Finding
	for _, f := range v.Findings {
		if f.Params.Agent == "Claude Code" {
			cc = append(cc, f)
		} else {
			rest = append(rest, f)
		}
	}
	v.Findings = append(cc, rest...)
	sev := map[string]int{rules.SeverityRed: 0, rules.SeverityYellow: 1}
	for i := 1; i < len(v.Findings); i++ {
		for j := i; j > 0 && sev[v.Findings[j].Severity] < sev[v.Findings[j-1].Severity]; j-- {
			v.Findings[j], v.Findings[j-1] = v.Findings[j-1], v.Findings[j]
		}
	}
	return v
}

// v3 §10: with Cursor's score the lower, the score is followed by «Cursor ·
// band», the headline is Cursor's first finding, the projection pill names
// the agent of today's finding, the memory has one series per agent in step
// 1's order, and the first row of each group in step 3 is Cursor's.
func TestRenderHTML_MultiAgentReading(t *testing.T) {
	v := twoAgents(t)
	var cursor, claude *index.AgentIndex
	for i := range v.Index.Agents {
		switch v.Index.Agents[i].Agent {
		case "Grok Build (ex Cursor)":
			cursor = &v.Index.Agents[i]
		case "Claude Code":
			claude = &v.Index.Agents[i]
		}
	}
	if cursor == nil || claude == nil || *cursor.Value >= *claude.Value {
		t.Fatalf("scores: %+v %+v", cursor, claude)
	}
	if v.Findings[0].Params.Agent != "Claude Code" {
		t.Fatal("the report does not start with Claude Code's finding: test would be vacuous")
	}
	for _, lang := range []string{"en", "es"} {
		cat, _ := catalog.Load(lang)
		page := renderHTML(t, lang, v)
		// BV-236 §1: the sheet's score is the machine's, Cursor's, in its
		// band's colour, and its label names Cursor (the agent · band line,
		// .sagent, is no longer in the HTML).
		n, band, ok := sheetScore(page)
		if !ok || n != *cursor.Value {
			t.Fatalf("%s: the score is not Grok Build (ex Cursor)'s", lang)
		}
		if want := map[string]string{index.BandExposed: "r", index.BandOpenGaps: "a", index.BandContained: "g"}[cursor.Band]; band != want {
			t.Errorf("%s: the score's colour %q, want %q (Cursor's band %s)", lang, band, want, cursor.Band)
		}
		if lab := sheetLabel(page); !strings.Contains(lab, "Grok Build (ex Cursor)") {
			t.Errorf("%s: the score's label is not Grok Build (ex Cursor)'s: %q", lang, lab)
		}
		// Each problem's steps say how the shown score (the computer's,
		// Cursor's) would move with the problem fixed.
		if !regexp.MustCompile(`<p class="proj">[^<]*` + strconv.Itoa(*cursor.Value) + ` → \d+</p>`).MatchString(page) {
			t.Errorf("%s: no problem's «if you fix this» from Grok Build (ex Cursor)'s %d", lang, *cursor.Value)
		}
		// v3 §17.2: a line per agent whose score changed, in step 1's order;
		// no series.
		ci := strings.Index(page, htmlEscape(cat.Text("html.since.score", map[string]string{"agent": "Grok Build (ex Cursor)", "prev": "29", "now": strconv.Itoa(*cursor.Value)})))
		cl := strings.Index(page, htmlEscape(cat.Text("html.since.score", map[string]string{"agent": "Claude Code", "prev": "35", "now": strconv.Itoa(*claude.Value)})))
		if ci < 0 || cl < 0 || ci > cl || strings.Contains(page, "33 → 29") {
			t.Errorf("%s: score lines Grok Build (ex Cursor) %d, Claude Code %d", lang, ci, cl)
		}
		// In each problem's steps, the rows of the agent with the shown
		// score come first.
		_, steps, _ := strings.Cut(page, `<div class="r3-steps">`)
		for _, sec := range strings.Split(steps, `<section class="r3-p"`)[1:] {
			rows := regexp.MustCompile(`<span class="t">([^<]*)</span>`).FindAllStringSubmatch(sec, -1)
			if len(rows) > 1 && strings.Contains(sec, "Grok Build (ex Cursor)") && !strings.Contains(rows[0][1], "Grok Build (ex Cursor)") {
				t.Errorf("%s: first row of a problem is not Grok Build (ex Cursor)'s: %v", lang, rows[0][1])
			}
		}
	}
}

// BV-51 point 7: with one agent, the HTML is the golden page (rendered at
// BV-56, after the signed wording of v3 §13, at BV-59 the card's method
// v3, at BV-61 with v3 §11's section, checked to be the only change, and at
// BV-62 the launchers' one/other line, at BV-63 with the changes of v3 §15,
// at BV-64 with the launcher's write way (own_config_writable, score 27),
// at BV-66 with §11 folded into a summary and a window (v3 §16), at BV-68
// with the bottom strip of v3 §17 (checked: nothing else changes), at
// BV-69 with the plan B pitch and the agent note's style (checked), at
// BV-75 with the header's link to the other language (v3 §19, checked), at
// BV-94 with ai.untrusted_data and the export's ```text location blocks
// (blindaje B7, checked: nothing else changes), at BV-148 with the knowledge
// review date line in step 1's meta (checked: the one added line), at
// BV-236 with the sheet, the profile views and the bar in place of the
// header and step 1 (signed, reviewed against prototipo-v6), at BV-238
// with the guided profiles (Grok Bot's row and view are always there), at
// BV-239 with Grok Bot's texts and G4's dates, at BV-248 with the knowledge
// review date 14-11 (checked: the one changed date), at BV-249 with «template»
// for «profile» and without «protects» (checked: only the signed texts), the
// four-card grid's CSS (checked: the two CSS lines), «Try it just this
// once»'s CSS and list script (checked: one CSS line, one script line) and
// the test-environment tag's style rule (checked: the one added CSS line),
// at BV-251 with the agent's «Who can give it orders» line in the agents
// window (checked: the one added block), at BV-260 with the first screen in
// three blocks (signed design of 18-11) in place of the sheet and of «What
// to do first» / «What remains», and each problem's steps below it, at
// BV-266 with «<task>» in the English launch command (checked: the two
// lines of P3's command), at BV-273 with the CSS of «Since the last check»
// and of the green «In use» pill (checked: only those style rules; the page
// has nothing fixed and no template in use), at BV-275 with the knowledge
// review date (checked: only «22» for «14» in that date), at BV-278 with
// the CSS of «Your orchestrators», «To understand», the «Key» tag and the
// frontier, the frontier above main and the «Key» tag on the page's
// credential problem, in the table and in its steps (checked: only those),
// at BV-282 with the header in two lines at 700 px or less (checked: the
// one added CSS line), at BV-289 with the verdict and the «Start here» card
// in block 1 and their CSS (checked: only those, and block 1's sentence at
// 15 px in the second ink);
// at BV-292 with each problem's family box and name, in the table, the
// detail headers (not the findings' rows), the «Key» tag gone from both, and
// their CSS (checked: only those);
// at BV-294 with the «Start here» card's family box, the detail's CSS and
// the local script that opens a folded problem on a link (checked: only
// those; four problems, none folded);
// at BV-307 with the header's verdict CSS and the two problems of one row
// drawn open under their header, with no title of their own (checked: only
// those);
// at BV-311 with the 12 px CSS after the projects not finished (checked:
// only that line);
// at BV-328 with Cursor shown as «Grok Build (ex Cursor)» (checked: only
// the name);
// at BV-335 with every problem folded but the one «Start here» leads to,
// each «How to fix it» a folded box open only when it is its problem's
// first, the «other problems» title gone, no gap between the folded lines
// and their CSS (checked: only those;
// the four problems keep their text, each folded line as before);
// with Claude Code's knowledge read again on 9 December 2026 (checked: only
// its date, once on each page);
// with the report as a map above the list: the map's section, its CSS, its
// script and its data, and the list wrapped in the block the «Map»/«List»
// buttons show and hide (checked: only those; the list keeps its text);
// with the map's Spanish texts, signed (checked: only the Spanish page's
// map texts);
// with the map's «My computer / My home» tabs, the home view in the
// script, its CSS and its data, and «Your home» at the end of the list,
// off here (checked: only those);
// with the home view's Spanish texts, signed (checked: only the Spanish
// page's home texts);
// with the home view's «not read» text and the script line that shows it,
// for a scan method that could not be kept on the network (checked: only
// those);
// with guard.html.console under the fix box of each action that
// `rosmarops fix` applies with one click (checked: only that line, in the
// box and in the map's data);
// with «Fix it» (a link to rosmarops://fix/<id>) and the line under it,
// above that command, in the box and in the map's level 3 (checked: only
// those, and the two texts in the map's data);
// with «Fix it», its line and the command (now «If the button doesn't open
// RosmarOps…») first in the box, above the instructions and «by hand»
// (checked: only that move and that text);
// with «Apply it» and «This lowers the exposure but does not remove the
// notice.» in place of «Fix it» where the change does not remove the
// finding, which is then not marked as fixable on the map, and the line
// that says a finding rests on console commands allowed without asking
// (checked: only those);
// with the logo of 27 December in the bar, 30 px tall and with no negative
// margin (checked: only the logo and its rule);
// with the empty «My home» button that opens the «Scan my network» window
// (the review's code below), its legend only once there is a scan, and the
// methodology moved from the footer into «How the score is worked out»
// (checked: only those);
// with the texts of «Scan again» and of a scan that did not finish in the
// map's data, and the map script that draws them once there is a scan
// (checked: only those);
// with what Claude Code sends to Anthropic (usage statistics and error
// reports, on as it comes) and its source line, after the other lines of
// its «model provider» cell (checked: only those three lines);
// with the knowledge review date of 29 December 2026, the day Muse Code's
// base was read (checked: only that date, once on each page);
// with the knowledge review date of 31 December 2026, the day ARTEX's base
// was read (checked: only that date, once on each page);
// before, at 7b41e35 with the changes of BV-51 and BV-54). A change to it
// is a change to review.
// goldenScanCode is the golden page's review code: every real review has
// one, so the page shows the button that opens the «Scan my network» window.
const goldenScanCode = "0123456789abcdef"

func TestRenderHTML_OneAgentUnchanged(t *testing.T) {
	g := v2Graph(t)
	v1 := report.Build("t", nil, nil, 0, 0, 0, 0, nil)
	v1.GeneratedAt = "2026-10-25T12:00:00Z" // the day the golden page was rendered (its report name)
	v := buildV2(t, &g, v1)
	v.OS = "windows" // the golden page is the Windows one on every system (BV-215: «Your space» differs off Windows)
	v.ScanCode = goldenScanCode
	for _, lang := range []string{"en", "es"} {
		raw, err := os.ReadFile("testdata/html_one_agent_bv56." + lang + ".html")
		if err != nil {
			t.Fatal(err)
		}
		want := string(raw)
		if got := renderHTML(t, lang, v); got != want {
			i := 0
			for i < len(got) && i < len(want) && got[i] == want[i] {
				i++
			}
			t.Errorf("%s: differs at %d:\ngot  %.200s\nwant %.200s", lang, i, got[i:], want[i:])
		}
	}
}
