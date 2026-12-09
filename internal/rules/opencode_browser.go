package rules

import (
	"sort"

	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/knowledge"
)

// RuleOpenCodeBrowserAvailable: the OpenCode desktop app's built-in browser
// has been used (its profile folder exists) and OpenCode's configuration
// does not deny the agent the browser. The browser can import the person's
// sign-ins from other browsers, and the agent can read and drive its pages.
// Whether sign-ins were imported cannot be known without opening the
// profile, which RosmarOps never does, so the finding is yellow and weighs
// 0: it is shown, not counted, and no index version changes.
const RuleOpenCodeBrowserAvailable = "opencode_browser_available"

// openCodeBrowserFindings are the OpenCode browser findings, sorted by id.
func openCodeBrowserFindings(in Input) []Finding {
	var out []Finding
	for _, s := range in.OpenCode {
		if s.Product != knowledge.OpenCodeProduct || s.BrowserProfile == "" || graph.OpenCodeBrowserDenied(s) {
			continue
		}
		id := graph.OpenCodeAgentID(s)
		var node graph.Node
		found := false
		for _, n := range in.Graph.Nodes {
			if n.ID == id {
				node, found = n, true
				break
			}
		}
		if !found {
			continue
		}
		loc := s.BrowserProfile
		f := Finding{
			ID: findingID(RuleOpenCodeBrowserAvailable, node.ID, loc), Rule: RuleOpenCodeBrowserAvailable, RuleVersion: RuleVersion,
			Severity: SeverityYellow, Params: Params{Agent: node.Name, Count: 1},
			Evidence: Evidence{
				Nodes: []string{node.ID}, Edges: []string{}, Locations: []string{loc}, Assumptions: []string{},
			},
			Group: group(in, []string{loc}), Actions: []Action{},
		}
		f.Confidence = confidence(f.Evidence.Assumptions)
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
