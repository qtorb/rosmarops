package trust_test

import (
	"testing"

	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/pipeline"
	"github.com/qtorb/rosmarops/internal/platform"
	"github.com/qtorb/rosmarops/internal/scan/secrets"
)

// BV-202 point 4: one machine with every agent the engine knows installed at
// once — with config and, separately, detected without config — plus a project
// whose AGENTS.md and GEMINI.md are present. The graph is assembled through the
// single assembly `rosmarops run` uses (pipeline.Assemble, E3) and then encoded
// and validated against schemas/v2/graph.v2.schema.json. The 0.10.1 bug (5
// nodes failing the node oneOf on Albert's machine) would have been caught by
// this combination.

// allAgentScans are every agent's platform scan. configured=true gives each a
// read config layer; configured=false leaves each detected but unconfigured.
type allAgentScans struct {
	settings    platform.ClaudeSettingsScan
	cursor      platform.CursorScan
	codex       platform.CodexScan
	grok        platform.GrokScan
	hermes      platform.HermesScan
	copilot     platform.CopilotScan
	antigravity platform.AntigravityScan
	gemini      platform.GeminiScan
	cline       platform.ClineScan
	openCode    []platform.OpenCodeScan    // BV-276: OpenCode and Kilo Code
	desktop     platform.ClaudeDesktopScan // BV-277: Claude Desktop
	muse        platform.MuseScan
	strix       platform.StrixScan
	shannon     platform.ShannonScan
	artex       platform.ArtexScan
	instr       platform.InstructionScan
}

func allAgents(configured bool) allAgentScans {
	st := platform.MCPSourceRead
	hd := fcHome + "/.hermes"

	s := allAgentScans{
		settings: platform.ClaudeSettingsScan{
			Files: []platform.ClaudeSettingsFile{{Scope: platform.MCPScopeUser, ConfigPath: fcClaudeDir + "/settings.json", ConfigDir: fcClaudeDir, Status: st}},
			Trust: []platform.ProjectTrust{{Path: fcRepo, Accepted: true}},
		},
		cursor:      platform.CursorScan{ConfigDir: fcHome + "/.cursor", Exists: true},
		codex:       platform.CodexScan{ConfigDir: fcCodexDir, Exists: true},
		grok:        platform.GrokScan{ConfigDir: fcGrokDir, Exists: true},
		copilot:     platform.CopilotScan{ConfigDir: fcCopilotDir, Present: true},
		antigravity: platform.AntigravityScan{ConfigDir: fcGemini, Present: true},
		gemini:      platform.GeminiScan{ConfigDir: fcGemini, Present: true, FolderTrustEnabled: true},
		cline:       platform.ClineScan{ConfigDir: fcHome + "/.cline/data", Present: true, GlobalStateStatus: st, HooksEnabled: true, MigrationVersion: 3},
		openCode: []platform.OpenCodeScan{
			{Product: "opencode", ConfigDir: fcHome + "/.config/opencode", Present: true},
			{Product: "kilo-code", ConfigDir: fcHome + "/.config/kilo", Present: true},
		},
		desktop: platform.ClaudeDesktopScan{Present: true, ConfigDir: fcHome + "/AppData/Roaming/Claude", Extensions: []string{"ant.dir.filesystem"}},
		muse:    platform.MuseScan{ConfigDir: fcHome + "/.config/muse", Present: true, Settings: platform.MuseSettings{Path: fcHome + "/.config/muse/settings.json", Status: st}},
		strix: platform.StrixScan{
			ConfigDir: fcHome + "/.strix", Present: true,
			Config:       platform.StrixConfig{Path: fcHome + "/.strix/cli-config.json", Status: st, Mode: "0600", Owner: graph.OwnerCurrentUser, Keys: []string{"LLM_API_KEY", "STRIX_MODEL_CONNECTIONS"}},
			PlatformAuth: platform.StrixFile{Path: fcHome + "/.strix/platform-auth.json", Exists: true, Set: true, Status: st},
		},
		shannon: platform.ShannonScan{
			ConfigDir: fcHome + "/.shannon", Present: true,
			Config: platform.ShannonConfig{Path: fcHome + "/.shannon/config.toml", Status: st, Mode: "0600", Owner: graph.OwnerCurrentUser, Keys: []string{"anthropic.oauth_token", "xai.api_key"}},
		},
	}
	if configured {
		s.codex.Layers = []platform.CodexLayer{
			{Kind: platform.CodexLayerUser, Path: fcCodexCfg, Status: st},
			func() platform.CodexLayer {
				l := platform.CodexLayer{Kind: platform.CodexLayerProject, Path: fcCodexProj, Root: fcRepo, Status: st}
				l.Trusted = true
				return l
			}(),
		}
		s.grok.Layers = []platform.GrokLayer{{Kind: platform.GrokLayerUser, Path: fcGrokCfg, Status: st}}
		s.copilot.Layers = []platform.CopilotLayer{{Kind: platform.CopilotLayerUser, Path: fcCopilotDir + "/settings.json", Status: st}}
		s.gemini.Layers = []platform.GeminiLayer{{Kind: platform.GeminiLayerUser, Path: fcGemini + "/settings.json", Status: st}}
		s.antigravity.Settings = platform.AntigravitySettings{Path: fcGemini + "/antigravity-cli/settings.json", Status: st}
		// OpenCode with a user and a project file (configured capabilities,
		// each with its rule), and Kilo Code with an MCP server.
		s.openCode[0].Layers = []platform.OpenCodeLayer{
			{
				Kind: platform.OpenCodeLayerUser, Path: fcHome + "/.config/opencode/opencode.jsonc", Status: st,
				Permission: map[string]platform.OpenCodeRule{"bash": {Action: "allow"}, "edit": {Action: "ask"}},
				Rules: []platform.OpenCodePermRule{
					{Action: "shell", Resource: "*", Effect: "allow", Origin: "permission.bash", Pointer: "/permission/bash"},
					{Action: "edit", Resource: "*", Effect: "ask", Origin: "permission.edit", Pointer: "/permission/edit"},
				},
			},
			{
				Kind: platform.OpenCodeLayerProject, Path: fcRepo + "/opencode.json", Root: fcRepo, Roots: []string{fcRepo}, Status: st,
				Permission: map[string]platform.OpenCodeRule{"*": {Action: "deny"}},
				Rules:      []platform.OpenCodePermRule{{Action: "*", Resource: "*", Effect: "deny", Origin: "permission.*", Pointer: "/permission/*"}},
			},
		}
		// Claude Desktop with a managed policy that stops persistent «Always
		// allow» approvals: read as data, the capability does not change.
		no := false
		s.desktop.Managed = platform.ClaudeDesktopManaged{Path: `registry:HKLM\SOFTWARE\Policies\Claude`, Status: st, PersistentAlwaysAllow: &no}
		s.openCode[1].Layers = []platform.OpenCodeLayer{{Kind: platform.OpenCodeLayerUser, Path: fcHome + "/.config/kilo/kilo.jsonc", Status: st}}
		s.openCode[1].Servers = []platform.MCPServer{{
			Client: "kilo-code", Name: "fs", Command: "npx", Args: []string{"-y", "fs-mcp"}, ConfigPath: fcHome + "/.config/kilo/kilo.jsonc",
			ConfigDir: fcHome + "/.config/kilo", Pointer: "/mcp/fs", LoadsMCP: true, Scope: platform.MCPScopeUser, Transport: "stdio",
		}}
		// ARTEX with its sandbox off, the mark on tool output off and the
		// console on every interface: configured capabilities, each with
		// its rule, and an inbound channel.
		s.artex = artexScan(func(e *platform.ArtexEnv) {
			e.Sandbox, e.BoundaryOff, e.Bind, e.ExtraBinds = platform.ArtexSandboxOff, true, platform.ArtexBindAll, true
		})
		// Strix with approvals on: a configured permission_mode with its rule.
		s.strix.Config.Approvals = platform.OptTrue
		// Cline auto-approval (BV-202 C5): puts the five capabilities at
		// basis=configured, which must each carry a rule or the encode fails.
		s.cline.HasAutoApproval = true
		s.cline.ReadFiles, s.cline.EditFiles, s.cline.ExecuteSafeCommands, s.cline.UseBrowser, s.cline.UseMcp = true, false, true, true, false
		cfg := platform.HermesConfig{Path: hd + "/config.yaml", ConfigDir: hd, Status: st, ApprovalMode: "smart", TerminalBackend: "local"}
		s.hermes = platform.HermesScan{
			Configs: []platform.HermesConfig{cfg},
			Sources: []platform.MCPSource{{Platform: "hermes", ConfigPath: cfg.Path, ConfigDir: cfg.ConfigDir, Status: st, LoadsMCP: true}},
		}
	}

	if !configured {
		// ARTEX cloned and never set up: no .env.
		s.artex = platform.ArtexScan{Clones: []platform.ArtexClone{{Root: fcArtexRoot, Env: platform.ArtexEnv{
			Path: fcArtexEnv, Status: platform.MCPSourceMissing, Sandbox: platform.ArtexSandboxRequired, Bind: platform.ArtexBindLoopback,
		}}}}
	}

	// The project's AGENTS.md (every agent that loads it) and GEMINI.md (Gemini).
	agentsMD := fcRepo + "/AGENTS.md"
	geminiMD := fcRepo + "/GEMINI.md"
	for _, p := range []struct{ product, dir string }{
		{"claude-code", fcClaudeDir},
		{"cursor", fcHome + "/.cursor"},
		{"codex", fcCodexDir},
		{"grok-build", fcGrokDir},
		{"cline", fcHome + "/.cline/data"},
		{"antigravity-cli", fcGemini},
		{"github-copilot", fcCopilotDir},
		{"hermes", hd},
	} {
		s.instr.Files = append(s.instr.Files, platform.InstructionFile{Product: p.product, ConfigDir: p.dir, Path: agentsMD, Shared: true})
	}
	s.instr.Files = append(s.instr.Files, platform.InstructionFile{Product: "gemini-cli", ConfigDir: fcGemini, Path: geminiMD, Shared: true})
	return s
}

// buildAllAgentsGraph assembles the graph through pipeline.Assemble (E3), the
// single assembly `rosmarops run` uses. Copilot and Cline list their VS Code
// extension, as a real machine with them configured would.
func buildAllAgentsGraph(t *testing.T, s allAgentScans) graph.Graph {
	t.Helper()
	var servers []platform.MCPServer
	servers = append(servers, graph.CodexMCPServers(s.codex)...)
	servers = append(servers, graph.GrokMCPServers(s.grok)...)
	servers = append(servers, graph.CopilotMCPServers(s.copilot)...)
	servers = append(servers, graph.GeminiMCPServers(s.gemini)...)
	for _, o := range s.openCode {
		servers = append(servers, graph.OpenCodeMCPServers(o)...)
	}
	servers = append(servers, platform.MCPServer{
		Client: "claude-desktop", Name: "fs", Command: "npx", Args: []string{"-y", "@modelcontextprotocol/server-filesystem@2025.8.21"},
		ConfigPath: s.desktop.ConfigDir + "/claude_desktop_config.json", Pointer: "/mcpServers/fs", LoadsMCP: true,
		ConfigDir: s.desktop.ConfigDir, Scope: platform.MCPScopeUser, Transport: "stdio",
	})
	mcp := platform.MCPScan{Servers: servers, Sources: s.hermes.Sources}
	creds := platform.CredentialFileScan{Entries: []platform.CredentialEntry{
		{Path: fcHome + "/.aws/credentials", Line: 1, Key: "AWS_ACCESS_KEY_ID", Value: secrets.NewSecretValue("AKIAABCDEFGHIJ123456")},
	}}

	res, err := pipeline.Assemble(pipeline.Input{
		MCP:           mcp,
		Settings:      s.settings,
		Cursor:        s.cursor,
		Hermes:        s.hermes,
		Codex:         s.codex,
		Grok:          s.grok,
		Copilot:       s.copilot,
		Antigravity:   s.antigravity,
		Gemini:        s.gemini,
		Cline:         s.cline,
		OpenCode:      s.openCode,
		ClaudeDesktop: s.desktop,
		Muse:          s.muse,
		Strix:         s.strix,
		Shannon:       s.shannon,
		Artex:         s.artex,
		Instructions:  s.instr,
		CredFiles:     creds,
		Extensions:    []platform.VSCodeExtension{{ID: "github.copilot"}, {ID: "saoudrizwan.claude-dev"}},
		Repos:         graph.Repos{},
		Provenance:    r2Prov(),
		Salt:          fcSalt,
		RepoRoots:     []string{fcRepo},
		Home:          fcHome,
		Now:           fcNow,
	})
	if err != nil {
		t.Fatalf("pipeline.Assemble: %v", err)
	}
	return res.Graph
}

func TestAllAgentsGraphValidates(t *testing.T) {
	for _, configured := range []bool{true, false} {
		name := "detected_no_config"
		if configured {
			name = "with_config"
		}
		t.Run(name, func(t *testing.T) {
			g := buildAllAgentsGraph(t, allAgents(configured))
			// The combination must have produced a non-trivial graph.
			if len(g.Nodes) < 8 {
				t.Fatalf("only %d nodes — the all-agents fixture is not exercising the engine", len(g.Nodes))
			}
			var clients int
			for _, n := range g.Nodes {
				if n.Type == graph.AgentAIClient {
					clients++
				}
			}
			if clients < 8 {
				t.Errorf("only %d ai_client nodes for an all-agents machine", clients)
			}
			// The contract: the encoded graph validates against the v2 schema.
			if _, err := graph.Encode(g); err != nil {
				t.Fatalf("all-agents graph fails graph.v2 schema validation (%s): %v", name, err)
			}
		})
	}
}
