package rules_test

import (
	"testing"

	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/index"
	"github.com/qtorb/rosmarops/internal/knowledge"
	"github.com/qtorb/rosmarops/internal/platform"
	"github.com/qtorb/rosmarops/internal/rules"
)

// makerComponentFindings runs a Claude Desktop scan through the graph and
// the rules and returns its maker_component_present findings.
func makerComponentFindings(t *testing.T, scan platform.ClaudeDesktopScan) []rules.Finding {
	t.Helper()
	base, err := knowledge.ClaudeDesktop()
	if err != nil {
		t.Fatal(err)
	}
	var frag graph.Fragment
	if scan.Present {
		frag = graph.FromClaudeDesktop(scan, base, now)
	}
	g := graph.Build(frag, graph.Provenance{EngineVersion: "t", RulesVersion: "0", KnowledgeVersion: knowledge.Composite, HostID: graph.HostID(salt)}, now)
	if g, err = graph.Infer(g, nil, home); err != nil {
		t.Fatal(err)
	}
	bases, err := knowledge.All()
	if err != nil {
		t.Fatal(err)
	}
	res := rules.Evaluate(rules.Input{Graph: g, Base: bases[knowledge.ClaudeCodeProduct], Bases: bases, Home: home, Now: now, ClaudeDesktop: scan})
	var out []rules.Finding
	for _, f := range res.Findings {
		if f.Rule == rules.RuleMakerComponentPresent {
			out = append(out, f)
		}
	}
	return out
}

func desktopWith(installs ...platform.ClaudeDesktopInstall) platform.ClaudeDesktopScan {
	return platform.ClaudeDesktopScan{Present: true, ConfigDir: home + "/AppData/Roaming/Claude", Installs: installs}
}

func webInstall(v string) platform.ClaudeDesktopInstall {
	return platform.ClaudeDesktopInstall{Via: platform.InstallWeb, System: knowledge.SystemWindows, Version: v, Location: home + "/AppData/Local/AnthropicClaude/app-" + v}
}

func macInstall(v string) platform.ClaudeDesktopInstall {
	return platform.ClaudeDesktopInstall{Via: platform.InstallMacApp, System: knowledge.SystemMacOS, Version: v, Location: "/Applications/Claude.app/Contents/Info.plist"}
}

// A listed version on its own system gives the finding: yellow, weight 0, in
// the agent configuration group, no fix recipe, the version as a parameter.
func TestMakerComponentListedVersion(t *testing.T) {
	for _, in := range []platform.ClaudeDesktopInstall{
		webInstall("19.39161.4"), webInstall("19.39161.7"), webInstall("20.3155.1"), macInstall("20.3155.1"),
		{Via: platform.InstallMSIX, System: knowledge.SystemWindows, Version: "19.39161.7", Location: "msix:Claude_pzs8sxrjxfjjc"},
	} {
		fs := makerComponentFindings(t, desktopWith(in))
		if len(fs) != 1 {
			t.Fatalf("%s %s: %d findings, want 1", in.System, in.Version, len(fs))
		}
		f := fs[0]
		if f.Severity != rules.SeverityYellow || f.Params.Version != in.Version || f.Params.Service != "umber_finch" || f.Params.Agent != "Claude Desktop" {
			t.Errorf("%s: %+v", in.Version, f)
		}
		if len(f.Actions) != 0 || len(f.Evidence.Locations) != 1 || f.Evidence.Locations[0] != in.Location {
			t.Errorf("%s: actions %v, locations %v", in.Version, f.Actions, f.Evidence.Locations)
		}
		if g := index.GroupOf(f.Rule); g != index.GroupOf(rules.RuleOpenBotUsageDataOn) {
			t.Errorf("group %q, want OpenBot's usage data group", g)
		}
	}
}

// A version that is not listed gives nothing, 20.3155.2 (gone according to
// the analysis) included; nor does a version listed for the other system,
// or no Claude Desktop at all.
func TestMakerComponentNothingOtherwise(t *testing.T) {
	for name, scan := range map[string]platform.ClaudeDesktopScan{
		"gone":            desktopWith(webInstall("20.3155.2")),
		"gone on mac":     desktopWith(macInstall("20.3155.2")),
		"not listed":      desktopWith(webInstall("19.39161.8")),
		"newer":           desktopWith(webInstall("21.0.0")),
		"windows only":    desktopWith(macInstall("19.39161.7")),
		"no install read": desktopWith(),
		"no app":          {},
		"not present":     {Installs: []platform.ClaudeDesktopInstall{webInstall("20.3155.1")}},
	} {
		if fs := makerComponentFindings(t, scan); len(fs) != 0 {
			t.Errorf("%s: %d findings", name, len(fs))
		}
	}
}

// Two installs that both carry it give two findings, one per place.
func TestMakerComponentEachInstall(t *testing.T) {
	fs := makerComponentFindings(t, desktopWith(webInstall("20.3155.1"),
		platform.ClaudeDesktopInstall{Via: platform.InstallMSIX, System: knowledge.SystemWindows, Version: "19.39161.7", Location: "msix:Claude_pzs8sxrjxfjjc"}))
	if len(fs) != 2 || fs[0].ID == fs[1].ID {
		t.Fatalf("%d findings: %+v", len(fs), fs)
	}
}
