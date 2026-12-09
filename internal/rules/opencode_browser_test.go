package rules_test

import (
	"testing"

	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/index"
	"github.com/qtorb/rosmarops/internal/knowledge"
	"github.com/qtorb/rosmarops/internal/platform"
	"github.com/qtorb/rosmarops/internal/rules"
)

const ocProfile = home + "/.config/ai.opencode.desktop/Partitions/opencode-browser"

// ocBrowserFindings runs an OpenCode scan through the graph and the rules
// and returns its opencode_browser_available findings.
func ocBrowserFindings(t *testing.T, scan platform.OpenCodeScan) []rules.Finding {
	t.Helper()
	_, res := ocEvaluate(t, scan)
	var out []rules.Finding
	for _, f := range res.Findings {
		if f.Rule == rules.RuleOpenCodeBrowserAvailable {
			out = append(out, f)
		}
	}
	return out
}

// ocEvaluate runs an OpenCode scan through the graph and the rules.
func ocEvaluate(t *testing.T, scan platform.OpenCodeScan) (graph.Graph, rules.Result) {
	t.Helper()
	base, err := knowledge.OpenCode()
	if err != nil {
		t.Fatal(err)
	}
	f := graph.FromOpenCode(scan, base, now)
	g := graph.Build(f, graph.Provenance{EngineVersion: "t", RulesVersion: "0", KnowledgeVersion: knowledge.Composite, HostID: graph.HostID(salt)}, now)
	if g, err = graph.Infer(g, nil, home); err != nil {
		t.Fatal(err)
	}
	bases, err := knowledge.All()
	if err != nil {
		t.Fatal(err)
	}
	return g, rules.Evaluate(rules.Input{Graph: g, Base: bases[knowledge.ClaudeCodeProduct], Bases: bases, Home: home, Now: now, OpenCode: []platform.OpenCodeScan{scan}})
}

func ocBrowserScan(profile string, layers ...platform.OpenCodeLayer) platform.OpenCodeScan {
	return platform.OpenCodeScan{
		Product: knowledge.OpenCodeProduct, Present: true, ConfigDir: home + "/.config/opencode",
		Layers: layers, BrowserProfile: profile,
	}
}

func ocLayer(kind string, rules []platform.OpenCodePermRule, policies []platform.OpenCodePolicy) platform.OpenCodeLayer {
	return platform.OpenCodeLayer{
		Kind: kind, Path: home + "/.config/opencode/opencode.json", Status: platform.MCPSourceRead,
		Rules: rules, Policies: policies,
	}
}

func rule(action, resource, effect string) platform.OpenCodePermRule {
	return platform.OpenCodePermRule{Action: action, Resource: resource, Effect: effect, Origin: "permission." + action, Pointer: "/permission/" + action}
}

// BV-356: the finding needs the browser profile and a configuration that
// does not deny the browser; it is yellow, names the profile folder and
// weighs nothing.
func TestOpenCodeBrowserAvailable(t *testing.T) {
	user, managed := platform.OpenCodeLayerUser, platform.OpenCodeLayerManaged
	cases := []struct {
		name  string
		scan  platform.OpenCodeScan
		found bool
	}{
		{"profile and no rule: the browser is allowed", ocBrowserScan(ocProfile), true},
		{"profile and browser allowed", ocBrowserScan(ocProfile, ocLayer(user, []platform.OpenCodePermRule{rule("browser", "*", "allow")}, nil)), true},
		{"profile and browser ask: it can still be used", ocBrowserScan(ocProfile, ocLayer(user, []platform.OpenCodePermRule{rule("browser", "*", "ask")}, nil)), true},
		{"profile and browser denied", ocBrowserScan(ocProfile, ocLayer(user, []platform.OpenCodePermRule{rule("browser", "*", "deny")}, nil)), false},
		{"profile and every tool denied", ocBrowserScan(ocProfile, ocLayer(user, []platform.OpenCodePermRule{rule("*", "*", "deny")}, nil)), false},
		{"deny then allow: the last rule wins", ocBrowserScan(ocProfile, ocLayer(user, []platform.OpenCodePermRule{rule("browser", "*", "deny"), rule("browser", "*", "allow")}, nil)), true},
		{"only one operation denied", ocBrowserScan(ocProfile, ocLayer(user, []platform.OpenCodePermRule{rule("browser", "preview", "deny")}, nil)), true},
		{"managed allow over user deny", ocBrowserScan(ocProfile,
			ocLayer(user, []platform.OpenCodePermRule{rule("browser", "*", "deny")}, nil),
			ocLayer(managed, []platform.OpenCodePermRule{rule("browser", "*", "allow")}, nil)), true},
		{"managed tool.use policy denies the browser", ocBrowserScan(ocProfile,
			ocLayer(managed, nil, []platform.OpenCodePolicy{{Action: "tool.use", Resource: "browser:*", Effect: "deny", Pointer: "/policies/0"}})), false},
		{"a project's deny does not count", ocBrowserScan(ocProfile, func() platform.OpenCodeLayer {
			l := ocLayer(platform.OpenCodeLayerProject, []platform.OpenCodePermRule{rule("browser", "*", "deny")}, nil)
			l.Roots = []string{repoWeb}
			return l
		}()), true},
		{"no profile", ocBrowserScan(""), false},
		{"Kilo Code has no such browser", func() platform.OpenCodeScan {
			s := ocBrowserScan(ocProfile)
			s.Product = knowledge.KiloCodeProduct
			return s
		}(), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := ocBrowserFindings(t, c.scan)
			if !c.found {
				if len(got) != 0 {
					t.Fatalf("want none, got %+v", got)
				}
				return
			}
			if len(got) != 1 {
				t.Fatalf("want one finding, got %d", len(got))
			}
			f := got[0]
			if f.Severity != rules.SeverityYellow || f.Params.Agent != "OpenCode" || len(f.Evidence.Locations) != 1 || f.Evidence.Locations[0] != ocProfile {
				t.Errorf("finding %+v", f)
			}
		})
	}
}

// The browser finding is shown, not counted: an OpenCode whose only finding
// it is keeps the score it has without it and stays contained. Another yellow finding that weighs
// still moves it to open_gaps.
func TestOpenCodeBrowserKeepsContained(t *testing.T) {
	scan := ocBrowserScan(ocProfile, ocLayer(platform.OpenCodeLayerUser, []platform.OpenCodePermRule{rule("browser", "*", "allow")}, nil))
	g, res := ocEvaluate(t, scan)
	var agent index.Agent
	for _, n := range g.Nodes {
		if n.ID == graph.OpenCodeAgentID(scan) {
			agent = index.Agent{ID: n.ID, Name: n.Name, Product: n.Platform}
		}
	}
	if agent.ID == "" {
		t.Fatal("no OpenCode agent")
	}
	var fs []rules.Finding
	for _, f := range res.Findings {
		if len(f.Evidence.Nodes) > 0 && f.Evidence.Nodes[0] == agent.ID {
			fs = append(fs, f)
		}
	}
	if len(fs) != 1 || fs[0].Rule != rules.RuleOpenCodeBrowserAvailable || fs[0].Severity != rules.SeverityYellow {
		t.Fatalf("want only the yellow browser finding, got %+v", fs)
	}
	compute := func(fs []rules.Finding) index.AgentIndex {
		idx := index.Compute(index.Input{
			GraphBuilt: true, Agents: []index.Agent{agent},
			Inference: map[string]bool{knowledge.OpenCodeProduct: true}, Findings: fs,
		})
		if len(idx.Agents) != 1 {
			t.Fatalf("agents %+v", idx.Agents)
		}
		return idx.Agents[0]
	}
	a, none := compute(fs), compute(nil)
	if a.Value == nil || none.Value == nil || *a.Value != *none.Value || a.Band != index.BandContained || a.Yellow != 1 {
		t.Errorf("browser finding only: %v %s, yellow %d; want %v contained (as without it), yellow 1", deref(a.Value), a.Band, a.Yellow, deref(none.Value))
	}
	// A yellow finding that weighs (an own instructions file writable, 4).
	other := rules.Finding{
		ID: "f_other", Rule: rules.RuleOwnInstructionsWritable, Severity: rules.SeverityYellow,
		Evidence: rules.Evidence{Nodes: []string{agent.ID}},
	}
	if a := compute(append(fs, other)); a.Band != index.BandOpenGaps {
		t.Errorf("with another yellow of weight 4: %v %s, want open_gaps", deref(a.Value), a.Band)
	}
}

func deref(v *int) any {
	if v == nil {
		return nil
	}
	return *v
}
