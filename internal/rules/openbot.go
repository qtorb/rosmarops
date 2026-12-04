package rules

import (
	"sort"

	"github.com/qtorb/rosmarops/internal/graph"
)

// OpenBot Desktop's findings, from its files at rest (platform.OpenBotScan).
// OpenBot runs its Bots in its own containers and starts none of the agents
// installed on this computer, so it has no orchestrator_skips_approvals: what
// it leaves on this computer is said by these three.
//   - openbot_usage_data_on: usage-data.json is missing or shares. OpenBot
//     sends errors, hangs, updates and available memory to CopilotKit.
//   - openbot_browser_link: its native host is registered for a browser, so
//     its extension can record what the person does there.
//   - openbot_host_commands_allowed: host-command-approvals.json lets at
//     least one Bot run read-only commands in a folder without asking again.
//
// All three are yellow and weigh 0, as every orchestrator rule: they are
// shown, not counted, so no score and no index version changes.
const (
	RuleOpenBotUsageDataOn         = "openbot_usage_data_on"
	RuleOpenBotBrowserLink         = "openbot_browser_link"
	RuleOpenBotHostCommandsAllowed = "openbot_host_commands_allowed"
)

// openBotFindings are OpenBot Desktop's findings, sorted by id.
func openBotFindings(in Input) []Finding {
	o := in.Orchestrators.OpenBot
	if o == nil {
		return nil
	}
	id := graph.OpenBotAgentID(*o)
	var node graph.Node
	found := false
	for _, n := range in.Graph.Nodes {
		if n.ID == id {
			node, found = n, true
			break
		}
	}
	if !found {
		return nil
	}
	mk := func(rule, key, loc string, p Params) Finding {
		p.Agent = node.Name
		if p.Count == 0 {
			p.Count = 1
		}
		f := Finding{
			ID: findingID(rule, node.ID, key), Rule: rule, RuleVersion: RuleVersion, Severity: SeverityYellow,
			Params: p,
			Evidence: Evidence{
				Nodes: []string{node.ID}, Edges: []string{}, Locations: []string{loc}, Assumptions: []string{},
			},
			Group: group(in, []string{loc}), Actions: []Action{},
		}
		f.Confidence = confidence(f.Evidence.Assumptions)
		return f
	}
	var out []Finding
	if o.ConfigDir != "" && o.UsageDataShared {
		out = append(out, mk(RuleOpenBotUsageDataOn, o.UsageDataPath, o.UsageDataPath, Params{}))
	}
	for _, b := range o.Browsers {
		// The browser's name is a fixed word: target_agent carries it, as the
		// program at the other end.
		out = append(out, mk(RuleOpenBotBrowserLink, b.ManifestPath+"\x00"+b.Browser, b.ManifestPath, Params{TargetAgent: b.Browser}))
	}
	if o.HostCommandFolders > 0 {
		out = append(out, mk(RuleOpenBotHostCommandsAllowed, o.HostCommandsPath, o.HostCommandsPath, Params{Count: o.HostCommandFolders}))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
