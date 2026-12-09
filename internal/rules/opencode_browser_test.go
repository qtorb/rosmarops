package rules_test

import (
	"testing"

	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/knowledge"
	"github.com/qtorb/rosmarops/internal/platform"
	"github.com/qtorb/rosmarops/internal/rules"
)

const ocProfile = home + "/.config/ai.opencode.desktop/Partitions/opencode-browser"

// ocBrowserFindings runs an OpenCode scan through the graph and the rules
// and returns its opencode_browser_available findings.
func ocBrowserFindings(t *testing.T, scan platform.OpenCodeScan) []rules.Finding {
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
	res := rules.Evaluate(rules.Input{Graph: g, Base: bases[knowledge.ClaudeCodeProduct], Bases: bases, Home: home, Now: now, OpenCode: []platform.OpenCodeScan{scan}})
	var out []rules.Finding
	for _, f := range res.Findings {
		if f.Rule == rules.RuleOpenCodeBrowserAvailable {
			out = append(out, f)
		}
	}
	return out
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
