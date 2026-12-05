package report

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/rules"
)

// foldedTitles are the titles of a page's folded problems.
var foldedTitleRe = regexp.MustCompile(`<span class="r3-fold-t">(.*?)</span>`)

// A folded problem shows only its title, so the title of a single row of
// several agents is its sentence without the list of agents (literal
// .short texts), and no folded title ends in a colon.
func TestBV317FoldedTitles(t *testing.T) {
	yellow := rules.SeverityYellow
	for _, lang := range []string{"en", "es"} {
		cat, _ := catalog.Load(lang)
		var fs []rules.Finding
		for _, a := range []string{"Cline", "Codex", "Grok Build (ex Cursor)", "Gemini"} {
			fs = append(fs, ownFinding(rules.RuleOwnInstructionsWritable, a, yellow, graph.ResourceAgentInstructions))
			fs = append(fs, ownFinding(rules.RuleOwnConfigWritable, a, yellow, graph.ResourceAgentConfig))
			fs = append(fs, ownFinding(rules.RuleActsWithoutYou, a, yellow, "hook"))
		}
		c, _ := detailCtx(cat, fs, nil)
		iss := c.issues()
		for _, is := range iss {
			if is.kind != issueOwnMany {
				continue
			}
			key := ownManyKey[is.findings[0].Rule] + ".short"
			want := escapeHTML(cat.Text(key, map[string]string{"n": strconv.Itoa(len(is.parts))}))
			if got := c.foldedTitle(is); got != want {
				t.Errorf("%s: %s folded title %q, want %q", lang, key, got, want)
			}
		}
		// Several agents that can change other agents' settings: one row.
		for _, a := range []string{"agent_cc", "agent_cline", "agent_codex"} {
			for _, target := range []string{"agent_cursor", "agent_hermes"} {
				fs = append(fs, rules.Finding{
					ID: "cfg_" + a + target, Rule: rules.RuleForeignAgentConfigWritable, Severity: rules.SeverityRed,
					Params:   rules.Params{Agent: a, TargetAgent: target, ResourceType: graph.ResourceAgentConfig},
					Evidence: rules.Evidence{Nodes: []string{a, target, "cap_w"}, Locations: []string{"/h/" + target + "/config"}},
				})
			}
		}
		c, sb := detailCtx(cat, fs, nil)
		iss = c.issues()
		many := false
		for _, is := range iss {
			if is.kind != issueConfigMany {
				continue
			}
			many = true
			want := escapeHTML(cat.Text("html.r3.issue.config_many.short", map[string]string{"n": strconv.Itoa(len(is.parts))}))
			if got := c.foldedTitle(is); got != want {
				t.Errorf("%s: config_many folded title %q, want %q", lang, got, want)
			}
		}
		if !many {
			t.Fatalf("%s: no «change other agents' settings» single row", lang)
		}
		// Every problem folded, as the detail draws them.
		for i, is := range iss {
			c.renderFoldedHead(i+1, is, false)
		}
		bigFs, svc := bigReport()
		b, bsb := detailCtx(cat, bigFs, svc)
		b.renderR3Steps(b.issues())
		page := sb.String() + bsb.String()
		titles := foldedTitleRe.FindAllStringSubmatch(page, -1)
		if len(titles) < 3 {
			t.Fatalf("%s: %d folded titles, want the three rows and more", lang, len(titles))
		}
		for _, m := range titles {
			if strings.HasSuffix(strings.TrimSpace(m[1]), ":") {
				t.Errorf("%s: folded title ends in a colon: %q", lang, m[1])
			}
		}
	}
}

// The literal texts of block 239 (§2.2).
func TestBV317ShortTexts(t *testing.T) {
	want := map[string][2]string{
		"html.r3.issue.own_instructions_many.short": {"{n} de tus agentes pueden reescribir sus propias instrucciones.", "{n} of your agents can rewrite their own instructions."},
		"html.r3.issue.own_config_many.short":       {"{n} de tus agentes pueden cambiar su propia configuración.", "{n} of your agents can change their own settings."},
		"html.r3.issue.config_many.short":           {"{n} de tus agentes pueden cambiar la configuración de otros.", "{n} of your agents can change other agents' settings."},
		"html.r3.issue.acts_many.short":             {"{n} de tus agentes pueden actuar sin ti.", "{n} of your agents can act without you."},
	}
	es, _ := catalog.Load("es")
	en, _ := catalog.Load("en")
	for k, w := range want {
		if got := es.Text(k, nil); got != w[0] {
			t.Errorf("es %s = %q, want %q", k, got, w[0])
		}
		if got := en.Text(k, nil); got != w[1] {
			t.Errorf("en %s = %q, want %q", k, got, w[1])
		}
	}
}
