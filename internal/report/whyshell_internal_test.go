package report

import (
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/rules"
)

// The line names the settings files, never the rule, once each, with ~ for
// the home folder and at most three; an edge from the knowledge base or
// without those assumptions names none.
func TestShellWhyFiles(t *testing.T) {
	g := &graph.Graph{Edges: []graph.Edge{
		{ID: "e1", Source: "/h/p1/.claude/settings.local.json#/permissions/allow/3", Assumptions: []string{graph.AssumeShellWriteUnchecked}},
		{ID: "e2", Source: "/h/p1/.claude/settings.local.json#/permissions/allow/7", Assumptions: []string{graph.AssumeCodeLauncherRule}},
		{ID: "e3", Source: "/h/.claude/settings.json#/permissions/allow/0", Assumptions: []string{graph.AssumeCodeLauncherRule, graph.AssumeShellWriteUnchecked}},
		{ID: "e4", Source: "kb:claude-code/builtin_default_mode@2026-12-18", Assumptions: []string{graph.AssumeShellWriteUnchecked}},
		{ID: "e5", Source: "/h/p2/.claude/settings.json#/permissions/allow/1", Assumptions: []string{"auto_mode_available"}},
		{ID: "e6", Source: "/h/p3/.claude/settings.json#/permissions/allow/1", Assumptions: []string{graph.AssumeShellWriteUnchecked}},
		{ID: "e7", Source: "/h/p4/.claude/settings.json#/permissions/allow/1", Assumptions: []string{graph.AssumeShellWriteUnchecked}},
	}}
	cat, _ := catalog.Load("en")
	c := htmlCtx{v: V2{shellSources: shellSourcesOf(g)}, cat: cat, home: "/h"}
	f := rules.Finding{Rule: rules.RuleForeignAgentConfigWritable}
	f.Params.Agent = "Claude Code"
	f.Evidence.Assumptions = []string{graph.AssumeShellWriteUnchecked}
	f.Evidence.Edges = []string{"e1", "e2", "e3", "e4", "e5"}
	got := c.shellWhyFiles(f)
	if strings.Join(got, "|") != "~/.claude/settings.json|~/p1/.claude/settings.local.json" {
		t.Fatalf("files = %v", got)
	}
	want := "Claude Code can still change it with console commands it is allowed to run without asking. Those permissions are in: ~/.claude/settings.json and ~/p1/.claude/settings.local.json."
	if text := c.whyShellText(f); text != want {
		t.Errorf("text = %q", text)
	}
	// More than three files: three are named, and how many more there are.
	f.Evidence.Edges = []string{"e1", "e3", "e6", "e7"}
	text := c.whyShellText(f)
	if strings.Count(text, "settings") != 3 || strings.Contains(text, "p4") {
		t.Errorf("more than three files named: %q", text)
	}
	if !strings.HasSuffix(text, "/.claude/settings.json and 1 more.") {
		t.Errorf("the line does not say how many more files there are: %q", text)
	}
	// Another kind of finding, or one that does not rest on them: no line.
	other := f
	other.Rule = rules.RuleCredReadAndSend
	if text := c.whyShellText(other); text != "" {
		t.Errorf("a finding about reading a key has the line: %q", text)
	}
	f.Evidence.Edges = []string{"e4", "e5"}
	if text := c.whyShellText(f); text != "" {
		t.Errorf("no file, yet a line: %q", text)
	}
	// A review read back without its graph: no line.
	if text := (htmlCtx{cat: cat, home: "/h"}).whyShellText(rules.Finding{Rule: rules.RuleOwnConfigWritable}); text != "" {
		t.Errorf("no graph, yet a line: %q", text)
	}
}
