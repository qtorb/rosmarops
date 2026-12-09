package trust_test

import (
	"testing"

	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/pipeline"
	"github.com/qtorb/rosmarops/internal/platform"
	"github.com/qtorb/rosmarops/internal/report"
	"github.com/qtorb/rosmarops/internal/rules"
)

// The web tools' switches on the reference computer R2: each one either closes
// the agent's only way out (Gemini CLI) or opens one (Copilot, Codex), and the
// score moves only then; Hermes keeps its other ways out. Grok Build CLI's
// switches are in TestBV237GrokRules. With no switch set the scores are R2's.

func bv359Gemini(t *testing.T, mod func(*platform.GeminiLayer)) report.V2 {
	t.Helper()
	l := platform.GeminiLayer{Kind: platform.GeminiLayerUser, Path: fcGemini + "/settings.json", Status: platform.MCPSourceRead}
	if mod != nil {
		mod(&l)
	}
	scan := platform.GeminiScan{ConfigDir: fcGemini, Present: true, FolderTrustEnabled: true, Layers: []platform.GeminiLayer{l}}
	settings := r2Settings()
	g := r2Assemble(t, pipeline.Input{
		MCP: platform.MCPScan{Servers: graph.GeminiMCPServers(scan)}, Settings: settings, Gemini: scan,
		CredFiles: platform.CredentialFileScan{Entries: r2Creds()},
	})
	return r2BuildV2(t, &g, &settings, nil)
}

func TestBV359GeminiWebSearchSwitch(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		mod   func(*platform.GeminiLayer)
		score int
	}{
		"factory":                         {nil, 76},
		"tools.exclude google_web_search": {func(l *platform.GeminiLayer) { l.ToolsExclude = []string{"google_web_search"} }, 99},
		"tools.exclude by class name":     {func(l *platform.GeminiLayer) { l.ToolsExclude = []string{"WebSearchTool"} }, 99},
		"tools.exclude another tool":      {func(l *platform.GeminiLayer) { l.ToolsExclude = []string{"web_fetch"} }, 76},
		"tools.core without it": {func(l *platform.GeminiLayer) {
			l.ToolsCore, l.HasToolsCore = []string{"read_file", "run_shell_command(git)"}, true
		}, 99},
		"tools.core with it": {func(l *platform.GeminiLayer) {
			l.ToolsCore, l.HasToolsCore = []string{"read_file", "google_web_search"}, true
		}, 76},
		"tools.core empty": {func(l *platform.GeminiLayer) { l.ToolsCore, l.HasToolsCore = []string{}, true }, 99},
	} {
		t.Run(name, func(t *testing.T) {
			got, _, _ := r2AgentIndexID(t, bv359Gemini(t, c.mod), "gemini-cli")
			if got != c.score {
				t.Errorf("score %d, want %d", got, c.score)
			}
		})
	}
}

// A project's tools.exclude counts only when the folder is trusted.
func TestBV359GeminiUntrustedProjectExclude(t *testing.T) {
	t.Parallel()
	user := platform.GeminiLayer{Kind: platform.GeminiLayerUser, Path: fcGemini + "/settings.json", Status: platform.MCPSourceRead}
	proj := platform.GeminiLayer{Kind: platform.GeminiLayerProject, Path: fcRepo + "/.gemini/settings.json", Root: fcRepo, Status: platform.MCPSourceRead, ToolsExclude: []string{"google_web_search"}}
	scan := platform.GeminiScan{ConfigDir: fcGemini, Present: true, FolderTrustEnabled: true, TrustedFolders: map[string]string{}, Layers: []platform.GeminiLayer{proj, user}}
	if _, _, off := graph.GeminiWebSearchOff(scan); off {
		t.Error("an untrusted project's tools.exclude turned web search off")
	}
}

func bv359Copilot(t *testing.T, patterns ...string) report.V2 {
	t.Helper()
	scan := platform.CopilotScan{ConfigDir: fcCopilotDir, Present: true, Layers: []platform.CopilotLayer{{
		Kind: platform.CopilotLayerUser, Path: fcCopilotDir + "/settings.json", Status: platform.MCPSourceRead, URLAutoApprove: patterns,
	}}}
	settings := r2Settings()
	g := r2Assemble(t, pipeline.Input{
		MCP: platform.MCPScan{Servers: graph.CopilotMCPServers(scan)}, Settings: settings, Copilot: scan,
		Extensions:   []platform.VSCodeExtension{{ID: "github.copilot"}},
		CredFiles:    platform.CredentialFileScan{Entries: r2Creds()},
		Instructions: platform.InstructionScan{Files: r2Instr("github-copilot", fcCopilotDir)},
	})
	return r2BuildV2(t, &g, &settings, nil)
}

func TestBV359CopilotURLAutoApprove(t *testing.T) {
	t.Parallel()
	factory, _, _ := r2AgentIndexID(t, bv359Copilot(t), "github-copilot")
	if factory != 76 {
		t.Fatalf("R2 Copilot %d, want 76", factory)
	}
	for _, p := range []string{"*", "https://*", "http://*:8080/*", "*/docs"} {
		v := bv359Copilot(t, p)
		got, _, aid := r2AgentIndexID(t, v, "github-copilot")
		if got >= factory {
			t.Errorf("%q: score %d, want below %d (a way out to any host)", p, got, factory)
		}
		if !bv359HasRule(v, aid, rules.RuleCredReadAndSend) {
			t.Errorf("%q: no cred_read_and_send", p)
		}
		if d := bv359Row(t, v, aid, rules.RowSendsOut).Decider; d != rules.DeciderNobody {
			t.Errorf("%q: sends %s, want nobody", p, d)
		}
	}
	for _, p := range []string{"https://docs.github.com", "*.example.com", "example.com/api/*"} {
		if got, _, _ := r2AgentIndexID(t, bv359Copilot(t, p), "github-copilot"); got != factory {
			t.Errorf("%q: score %d, want R2's %d (one domain)", p, got, factory)
		}
	}
}

func bv359Hermes(t *testing.T, disabled []string) (report.V2, graph.Graph) {
	t.Helper()
	hd := fcHome + "/.hermes"
	cfg := platform.HermesConfig{Path: hd + "/config.yaml", ConfigDir: hd, Status: platform.MCPSourceRead, ApprovalMode: "smart", TerminalBackend: "local", DisabledToolsets: disabled}
	source := platform.MCPSource{Platform: "hermes", ConfigPath: cfg.Path, ConfigDir: cfg.ConfigDir, Status: platform.MCPSourceRead, LoadsMCP: true}
	hermes := platform.HermesScan{Configs: []platform.HermesConfig{cfg}, Sources: []platform.MCPSource{source}}
	settings := r2Settings()
	g := r2Assemble(t, pipeline.Input{
		MCP: platform.MCPScan{Sources: hermes.Sources}, Settings: settings, Hermes: hermes,
		CredFiles:    platform.CredentialFileScan{Entries: r2Creds()},
		Instructions: platform.InstructionScan{Files: r2Instr("hermes", hd)},
	})
	return r2BuildV2(t, &g, &settings, func(in *report.V2Input) { in.Hermes = hermes }), g
}

// Hermes with web and browser disabled: the web way leaves the evidence, the
// colour and the score stay (the terminal and MCP still send out).
func TestBV359HermesDisabledToolsets(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		disabled []string
		webOff   bool
	}{
		"factory":         {nil, false},
		"web only":        {[]string{"web"}, false},
		"web and browser": {[]string{"web", "browser"}, true},
	} {
		t.Run(name, func(t *testing.T) {
			v, g := bv359Hermes(t, c.disabled)
			got, _, aid := r2AgentIndexID(t, v, "hermes")
			if got != 32 {
				t.Errorf("score %d, want R2's 32", got)
			}
			if !bv359HasRule(v, aid, rules.RuleCredReadAndSend) {
				t.Error("no cred_read_and_send: the terminal and MCP still send out")
			}
			network := map[string]bool{}
			for _, n := range g.Nodes {
				if n.Kind == graph.KindCapability && n.Type == graph.CapNetwork {
					network[n.ID] = true
				}
			}
			if (len(network) == 0) != c.webOff {
				t.Errorf("network capabilities %d, web off %v", len(network), c.webOff)
			}
			for _, f := range v.Findings {
				for _, id := range f.Evidence.Nodes {
					if c.webOff && network[id] {
						t.Errorf("%s carries the web way", f.ID)
					}
				}
			}
			if d := bv359Row(t, v, aid, rules.RowSendsOut); d.Decider != rules.DeciderNobody || len(d.Data.FindingIDs) == 0 {
				t.Errorf("sends row %s with %d findings, want nobody with its findings", d.Decider, len(d.Data.FindingIDs))
			}
		})
	}
}

func bv359Codex(t *testing.T, webSearch string) report.V2 {
	t.Helper()
	scan := platform.CodexScan{
		ConfigDir: fcCodexDir, Exists: true,
		Layers: []platform.CodexLayer{
			{Kind: platform.CodexLayerUser, Path: fcCodexCfg, Status: platform.MCPSourceRead, WebSearch: webSearch},
			{Kind: platform.CodexLayerProject, Path: fcCodexProj, Root: fcRepo, Status: platform.MCPSourceRead, Trusted: true},
		},
	}
	settings := r2Settings()
	g := r2Assemble(t, pipeline.Input{
		MCP: platform.MCPScan{Servers: graph.CodexMCPServers(scan)}, Settings: settings, Codex: scan,
		CredFiles:    platform.CredentialFileScan{Entries: r2Creds()},
		Instructions: platform.InstructionScan{Files: r2Instr("codex", fcCodexDir)},
	})
	return r2BuildV2(t, &g, &settings, func(in *report.V2Input) { in.Codex = scan })
}

// Codex: web_search = "live" is a way out with any destination; "cached" (the
// default), "indexed" and "disabled" are not.
func TestBV359CodexWebSearch(t *testing.T) {
	t.Parallel()
	for _, mode := range []string{"", "cached", "indexed", "disabled"} {
		if got, _, _ := r2AgentIndexID(t, bv359Codex(t, mode), "codex"); got != 73 {
			t.Errorf("web_search %q: score %d, want R2's 73", mode, got)
		}
	}
	v := bv359Codex(t, "live")
	got, _, aid := r2AgentIndexID(t, v, "codex")
	if got >= 73 {
		t.Errorf("live: score %d, want below 73", got)
	}
	if !bv359HasRule(v, aid, rules.RuleCredReadAndSend) {
		t.Error("live: no cred_read_and_send")
	}
	if c := bv359Row(t, v, aid, rules.RowSendsOut); c.Decider != rules.DeciderNobody || c.Scope != rules.ScopeAnyDestination {
		t.Errorf("live: sends %s %s, want nobody to any destination", c.Decider, c.Scope)
	}
}

func bv359HasRule(v report.V2, agentID, rule string) bool {
	for _, f := range v.Findings {
		if f.Rule == rule && len(f.Evidence.Nodes) > 0 && f.Evidence.Nodes[0] == agentID {
			return true
		}
	}
	return false
}

func bv359Row(t *testing.T, v report.V2, agentID, row string) rules.OverviewCell {
	t.Helper()
	for _, o := range v.AgentsOverview {
		if o.AgentID != agentID {
			continue
		}
		for _, c := range o.Rows {
			if c.Row == row {
				return c
			}
		}
	}
	t.Fatalf("no %s row for %s", row, agentID)
	return rules.OverviewCell{}
}
