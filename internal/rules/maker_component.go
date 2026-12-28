package rules

import (
	"sort"

	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/knowledge"
)

// RuleMakerComponentPresent: the installed version of Claude Desktop is one
// of the versions seen to carry a part its maker put there (the knowledge
// base's maker_components), on the same system. Only the version is read,
// so the finding says what the version carries, not whether the part ever
// ran or what it sent. A version that is not listed gives nothing, neither
// this finding nor a clean result. Yellow, weight 0 (as OpenBot's settings):
// shown, not counted, and no index version changes. There is no setting to
// change, so it has no fix recipe; it goes away when the installed version
// is no longer on the list.
const RuleMakerComponentPresent = "maker_component_present"

// makerComponentFindings are the findings of each installed copy of Claude
// Desktop whose version is listed for a component, sorted by id. With the
// web installer's several versions, the scan already kept the newest, the
// one its launcher opens.
func makerComponentFindings(in Input) []Finding {
	s := in.ClaudeDesktop
	if !s.Present || len(s.Installs) == 0 {
		return nil
	}
	base, err := knowledge.ClaudeDesktop()
	if err != nil || len(base.MakerComponents) == 0 {
		return nil
	}
	id := graph.ClientID(knowledge.ClaudeDesktopProduct, s.ConfigDir)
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
	var out []Finding
	for _, c := range base.MakerComponents {
		for _, inst := range s.Installs {
			if !c.Carries(inst.System, inst.Version) {
				continue
			}
			loc := inst.Location
			f := Finding{
				ID: findingID(RuleMakerComponentPresent, node.ID, c.ID+"@"+loc), Rule: RuleMakerComponentPresent, RuleVersion: RuleVersion,
				Severity: SeverityYellow, Params: Params{Agent: node.Name, Service: c.ID, Version: inst.Version, Count: 1},
				Evidence: Evidence{
					Nodes: []string{node.ID}, Edges: []string{}, Locations: []string{loc}, Assumptions: []string{},
				},
				Group: group(in, []string{loc}), Actions: []Action{},
			}
			f.Confidence = confidence(f.Evidence.Assumptions)
			out = append(out, f)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
