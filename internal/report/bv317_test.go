package report_test

import (
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/report"
	"github.com/qtorb/rosmarops/internal/rules"
)

// What the sandbox does not cover (block 239 §1): a sandboxed «runs any
// command» says the sandbox only covers terminal commands, and, when the
// agent has a local MCP server or a command hook, a line under it says
// those run with your permissions. No other cell gets the line.
func TestBV317SandboxOutside(t *testing.T) {
	texts := map[string][2]string{
		"es": {"dentro de su sandbox, que solo cubre las órdenes de terminal", "El sandbox no cubre sus servidores MCP ni sus hooks: corren con tus permisos."},
		"en": {"inside its sandbox, which only covers terminal commands", "The sandbox does not cover its MCP servers or hooks: they run with your permissions."},
	}
	for lang, w := range texts {
		cat, _ := catalog.Load(lang)
		if got := cat.Text("html.ov.scope.commands.sandbox", nil); got != w[0] {
			t.Errorf("%s scope = %q, want %q", lang, got, w[0])
		}
		if got := cat.Text("html.ov.scope.sandbox.outside", nil); got != w[1] {
			t.Errorf("%s outside = %q, want %q", lang, got, w[1])
		}
		line := "<em>" + htmlEscape(w[1]) + "</em>"
		for _, c := range []struct {
			name    string
			scope   string
			outside bool
			want    bool
		}{
			{"sandbox with MCP or hook", rules.ScopeSandbox, true, true},
			{"sandbox without", rules.ScopeSandbox, false, false},
			{"no sandbox, with MCP", rules.ScopeMachine, true, false},
		} {
			cell := ovc(rules.DeciderYou, c.scope, rules.OriginConfigured)
			v := ovReport(t, map[string]rules.OverviewCell{rules.RowRunsCommands: cell}, nil, func(v *report.V2) {
				for i := range v.AgentsOverview {
					if v.AgentsOverview[i].Agent != "Grok Build (ex Cursor)" && v.AgentsOverview[i].Evaluated {
						v.AgentsOverview[i].RunsOutsideSandbox = c.outside
					}
				}
			})
			sec := ovSection(t, renderHTML(t, lang, v))
			if got := strings.Contains(sec, line); got != c.want {
				t.Errorf("%s %s: outside line %v, want %v", lang, c.name, got, c.want)
			}
			if c.scope == rules.ScopeSandbox && !strings.Contains(sec, htmlEscape(w[0])) {
				t.Errorf("%s %s: no %q", lang, c.name, w[0])
			}
			if c.want && strings.Count(sec, line) != 1 {
				t.Errorf("%s %s: the line shows %d times, want once (only under «runs any command»)", lang, c.name, strings.Count(sec, line))
			}
		}
	}
}
