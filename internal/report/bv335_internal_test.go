package report

import (
	"strconv"
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/rules"
)

// openFolds are the numbers of the detail's problems drawn open.
func openFolds(page string) []string {
	var out []string
	for _, part := range strings.Split(page, `<details class="r3-fold" open><summary><span class="r3-n">`)[1:] {
		n, _, _ := strings.Cut(part, `<`)
		out = append(out, n)
	}
	return out
}

// With twelve problems or more and a key saved in git, every problem is
// folded but the one «Start here» leads to, the key's, which its button
// names.
func TestFoldedDetailOpensStartHere(t *testing.T) {
	for _, lang := range []string{"en", "es"} {
		cat, _ := catalog.Load(lang)
		fs, _ := bigReport()
		// Problems of their own with one row each, to pass twelve.
		i := 0
		for _, rule := range []string{rules.RuleOwnConfigWritable, rules.RuleOwnInstructionsWritable} {
			for _, sev := range []string{rules.SeverityRed, rules.SeverityYellow} {
				for _, a := range []string{"Gemini CLI", "Kilo Code"} {
					fs = append(fs, soleFinding("o"+strconv.Itoa(i), rule, a, sev, nil))
					i++
				}
			}
		}
		fs = append(fs, rules.Finding{ID: "git", Rule: rules.RuleCredInGit, Severity: rules.SeverityRed, Params: rules.Params{CredID: "cred_g", Count: 1}, Evidence: rules.Evidence{Nodes: []string{"cred_g"}}})
		svc := map[string]credService{"cred_g": {service: "github"}}
		c, sb := detailCtx(cat, fs, svc)
		iss := c.issues()
		if len(iss) < 12 {
			t.Fatalf("%s: %d problems, want 12 or more", lang, len(iss))
		}
		pick := c.startPick(iss)
		if pick.template || pick.service == "" || pick.problem < 1 || c.issueGitService(iss[pick.problem-1]) == "" {
			t.Fatalf("%s: «Start here» does not lead to the key in git: %+v", lang, pick)
		}
		c.renderR3Start(iss)
		card := sb.String()
		sb.Reset()
		c.renderR3Steps(iss)
		page := sb.String()
		n := strconv.Itoa(pick.problem)
		if !strings.Contains(card, `<a class="r3-btn" href="#p-`+n+`">`) {
			t.Errorf("%s: the card does not lead to problem %s: %s", lang, n, card)
		}
		if got := openFolds(page); len(got) != 1 || got[0] != n {
			t.Errorf("%s: open problems %v, want only %s", lang, got, n)
		}
		if got := strings.Count(page, `<details class="r3-fold"`); got != len(iss) {
			t.Errorf("%s: %d folded lines, want %d", lang, got, len(iss))
		}
	}
}

// When «Start here» proposes a template it leads to no problem, and none
// is open.
func TestFoldedDetailTemplateOpensNone(t *testing.T) {
	for _, lang := range []string{"en", "es"} {
		cat, _ := catalog.Load(lang)
		fs, svc := albertCase()
		c, sb := detailCtx(cat, fs, svc)
		c.v.templateFixes["c1"], c.v.templateFixes["c2"] = true, true
		iss := c.issues()
		c.renderR3Start(iss)
		card := sb.String()
		if !strings.Contains(card, `href="#v-pc"`) || !c.startPick(iss).template || c.startPick(iss).problem != 0 {
			t.Fatalf("%s: not the template case: %s", lang, card)
		}
		sb.Reset()
		c.renderR3Steps(iss)
		if got := openFolds(sb.String()); len(got) != 0 {
			t.Errorf("%s: open problems %v, want none", lang, got)
		}
		if got := strings.Count(sb.String(), `<details class="r3-fold">`); got != len(iss) {
			t.Errorf("%s: %d folded lines, want %d", lang, got, len(iss))
		}
	}
}
