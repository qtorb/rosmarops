package pipeline

import (
	"slices"

	"github.com/qtorb/rosmarops/internal/declared"
	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/platform"
	"github.com/qtorb/rosmarops/internal/rules"
)

// Factory is in with every agent at its product defaults (BV-235, R1; CTO-48
// §3.2): the same computer with the person's settings taken out.
//
// Taken out, for every agent: permission rules, modes, the env variables that
// are settings (Claude Code's model provider), the managed policy, VS Code's
// Claude Code mode, Cursor's sandbox.json, terminalAllowlist, mcpAllowlist and
// cli-config.json, and the approval, sandbox and rule settings of Codex, Grok
// Build, GitHub Copilot, Gemini CLI, Antigravity CLI, Cline and Hermes Agent.
//
// Kept: the credentials found (env blocks, MCP server env and headers, API
// keys), the repositories and roots, the MCP servers and their .mcp.json
// approvals, the extensions, hooks and other programs the settings run, the
// instruction and memory files, and the project trust.
//
// Factory never changes in: every slice it edits is a copy.
func Factory(in Input) Input {
	out := in
	out.Settings = FactorySettings(in.Settings)
	out.Cursor = factoryCursor(in.Cursor)
	out.Hermes = FactoryHermes(in.Hermes)
	out.Codex = FactoryCodex(in.Codex)
	out.Grok = FactoryGrok(in.Grok)
	out.Copilot = factoryCopilot(in.Copilot)
	out.Antigravity = factoryAntigravity(in.Antigravity)
	out.Gemini = factoryGemini(in.Gemini)
	out.Cline = FactoryCline(in.Cline)
	out.OpenCode = factoryOpenCode(in.OpenCode)
	out.Muse = factoryMuse(in.Muse)
	out.Strix = FactoryStrix(in.Strix)
	out.Artex = FactoryArtex(in.Artex)
	out.ClaudeDesktop = FactoryClaudeDesktop(in.ClaudeDesktop)
	// BV-251: inbound channels and scheduled tasks are set up by the person,
	// not defaults: taken out. The memory files stay, like the instruction
	// files. (A Telegram or Discord token in Hermes's .env is a credential,
	// kept: with it, Hermes turns the platform on by default.)
	out.AlwaysOn = platform.AlwaysOnScan{Memory: in.AlwaysOn.Memory, Failed: in.AlwaysOn.Failed}
	// BV-248: Grok Bot, when the person uses it, at its factory answers.
	// Its settings.json values are settings: they are taken out, and its app
	// folder is kept.
	out.Declared = nil
	out.GrokBot = platform.GrokBotScan{Present: in.GrokBot.Present}
	if declared.ResolveGrokBot(graph.GrokBotFacts(in.GrokBot), in.Declared[declared.GrokBot]).Present {
		out.Declared = map[string]map[string]string{declared.GrokBot: declared.Factory(declared.GrokBot)}
	}
	return out
}

// FactorySettings is Claude Code's settings scan at its product defaults:
// every file keeps its place, status, env credentials, programs and .mcp.json
// approvals, without permissions; the managed sources keep only their env
// (the credentials, which the engine takes from every admin source) and carry
// no policy; VS Code's mode is gone.
func FactorySettings(s platform.ClaudeSettingsScan) platform.ClaudeSettingsScan {
	providers := rules.ProviderEnvKeys()
	file := func(f platform.ClaudeSettingsFile) platform.ClaudeSettingsFile {
		f.Permissions = platform.ClaudePermissions{}
		f.AllowManagedPermissionRulesOnly = false
		f.ManagedSourcesBehavior = ""
		f.HasPolicyKey = false
		var env []platform.EnvVar
		for _, ev := range f.Env {
			if !slices.Contains(providers, ev.Key) {
				env = append(env, ev)
			}
		}
		f.Env = env
		return f
	}
	out := s
	out.Files = make([]platform.ClaudeSettingsFile, len(s.Files))
	for i, f := range s.Files {
		out.Files[i] = file(f)
	}
	out.Managed = make([]platform.ManagedSource, len(s.Managed))
	for i, m := range s.Managed {
		files := make([]platform.ClaudeSettingsFile, len(m.Files))
		for j, f := range m.Files {
			f = file(f)
			f.Executables, f.HookScripts, f.OwnHooks = nil, nil, nil // policy programs go with the policy
			files[j] = f
		}
		out.Managed[i] = platform.ManagedSource{Kind: m.Kind, Files: files}
	}
	if len(s.Managed) == 0 {
		out.Managed = s.Managed
	}
	out.VSCode = nil
	return out
}

func factoryCursor(s platform.CursorScan) platform.CursorScan {
	out := s
	out.Files = make([]platform.CursorFile, len(s.Files))
	for i, f := range s.Files {
		f.TerminalAllowlist, f.HasTerminalAllowlist = nil, false
		f.MCPAllowlist, f.HasMCPAllowlist = nil, false
		f.SandboxType, f.ReadBoundary, f.AdditionalReadwritePaths = "", "", nil
		f.CLIAllow, f.CLIDeny = nil, nil
		f.ApprovalMode = ""
		f.NetworkDefault = ""
		f.CLIApprovalMode, f.CLISandboxMode, f.CLINetworkAccess = "", "", ""
		out.Files[i] = f
	}
	if s.Files == nil {
		out.Files = nil
	}
	// BV-248: the settings inside the app at their factory answers (CTO-56
	// §1.2), never the person's.
	out.Declared = declared.Factory(declared.Cursor)
	return out
}

// FactoryHermes is the Hermes Agent scan without its approval mode, its
// write-protected instructions setting and its terminal backend.
func FactoryHermes(s platform.HermesScan) platform.HermesScan {
	out := s
	out.Configs = make([]platform.HermesConfig, len(s.Configs))
	for i, c := range s.Configs {
		c.ApprovalMode, c.ProtectedInstructionFiles, c.TerminalBackend = "", nil, ""
		c.DisabledToolsets = nil
		// BV-251: the gateway platforms and approvers are settings.
		c.GatewayPlatforms, c.GatewayUnread = nil, false
		c.ApproversSet, c.ApproversAnyone, c.ApproversCount = false, false, 0
		out.Configs[i] = c
	}
	if s.Configs == nil {
		out.Configs = nil
	}
	return out
}

// FactoryCodex is the Codex scan without the requirements (managed) layer and
// without the approval, sandbox, rule, computer-use and model provider
// settings of the other layers; project trust, MCP servers and bearer tokens stay.
func FactoryCodex(s platform.CodexScan) platform.CodexScan {
	out := s
	out.Layers = nil
	for _, l := range s.Layers {
		if l.Kind == platform.CodexLayerRequirements {
			continue
		}
		l.ApprovalPolicy, l.HasApprovalPolicy, l.ApprovalsReviewer = "", false, ""
		l.SandboxMode, l.DefaultPermissions, l.NetworkAccess = "", "", nil
		l.WebSearch = ""
		l.ModelProvider, l.OpenAIBaseURLSet, l.OpenAIBaseURLCustom, l.ProviderBaseURL = "", false, false, nil
		l.WindowsSandbox, l.HasWindowsSandbox = "", false
		l.IgnoreDefaultExcludes, l.HasRulesFiles = nil, false
		l.ComputerUse, l.CUFeatureDisabled, l.CUPersistentApprovalDisabled = nil, false, false
		out.Layers = append(out.Layers, l)
	}
	return out
}

// FactoryGrok is the Grok Build scan without the managed and requirements
// layers and without the permission, sandbox and compat settings of the
// others; the trusted folders, MCP servers and keys stay.
func FactoryGrok(s platform.GrokScan) platform.GrokScan {
	out := s
	out.FolderTrustOff = false
	out.Layers = nil
	for _, l := range s.Layers {
		if l.Kind == platform.GrokLayerManaged || l.Kind == platform.GrokLayerRequirements {
			continue
		}
		l.PermissionMode, l.HasPermissionMode, l.Yolo = "", false, false
		l.SandboxProfile = ""
		l.Allow, l.Deny, l.Ask = nil, nil, nil
		l.Compat, l.ClaudeImported, l.DisableBypass = nil, false, false
		l.FolderTrustEnabled = nil
		l.Rules = nil
		l.DisableWebSearch, l.WebFetch = false, nil
		out.Layers = append(out.Layers, l)
	}
	return out
}

func factoryCopilot(s platform.CopilotScan) platform.CopilotScan {
	out := s
	out.Layers = nil
	for _, l := range s.Layers {
		if l.Kind == platform.CopilotLayerManaged {
			continue
		}
		out.Layers = append(out.Layers, platform.CopilotLayer{Kind: l.Kind, Path: l.Path, Root: l.Root, Status: l.Status, Reason: l.Reason})
	}
	return out
}

// FactoryAntigravity is the Antigravity CLI scan at its product defaults, as
// the factory graph builds it (BV-244: the factory pass's overview reads it).
func FactoryAntigravity(s platform.AntigravityScan) platform.AntigravityScan {
	return factoryAntigravity(s)
}

func factoryAntigravity(s platform.AntigravityScan) platform.AntigravityScan {
	out := s
	st := s.Settings
	out.Settings = platform.AntigravitySettings{Path: st.Path, Status: st.Status, Reason: st.Reason}
	return out
}

func factoryGemini(s platform.GeminiScan) platform.GeminiScan {
	out := s
	out.Layers = nil
	for _, l := range s.Layers {
		if l.Kind == platform.GeminiLayerSystem || l.Kind == platform.GeminiLayerSystemDefaults {
			// The system layers are the managed policy; their MCP servers stay.
			if len(l.MCP) == 0 {
				continue
			}
			l = platform.GeminiLayer{Kind: l.Kind, Path: l.Path, Root: l.Root, Status: l.Status, Reason: l.Reason, MCP: l.MCP}
			out.Layers = append(out.Layers, l)
			continue
		}
		l.DefaultApprovalMode, l.ToolsAllowed, l.DisableYoloMode = "", nil, false
		out.Layers = append(out.Layers, l)
	}
	return out
}

// FactoryCline is the Cline scan without its auto-approve and YOLO settings.
func FactoryCline(s platform.ClineScan) platform.ClineScan {
	out := s
	out.HasAutoApproval = false
	out.ReadFiles, out.EditFiles, out.ExecuteSafeCommands, out.UseBrowser, out.UseMcp = false, false, false, false, false
	out.Yolo, out.YoloKey = false, ""
	return out
}

// factoryOpenCode is OpenCode and Kilo Code at their factory permissions
// (BV-276): every file's permission taken out (the 1.x map, and OpenCode
// 2.x's ordered rules and policies); the files, and their MCP servers, stay.
// The browser profile is what the person did, not a default: it goes too.
func factoryOpenCode(in []platform.OpenCodeScan) []platform.OpenCodeScan {
	out := make([]platform.OpenCodeScan, len(in))
	for i, s := range in {
		out[i] = s
		out[i].BrowserProfile = ""
		out[i].Layers = make([]platform.OpenCodeLayer, len(s.Layers))
		for j, l := range s.Layers {
			l.Permission, l.Rules, l.Policies = nil, nil, nil
			out[i].Layers[j] = l
		}
	}
	return out
}

// FactoryClaudeDesktop is Claude Desktop at its factory settings (BV-277):
// the managed policy taken out; the extensions, and the MCP servers of its
// configuration file, stay.
func FactoryClaudeDesktop(s platform.ClaudeDesktopScan) platform.ClaudeDesktopScan {
	s.Managed = platform.ClaudeDesktopManaged{}
	return s
}

// factoryMuse is Muse Code at its factory profile: the profile and the web
// tool switches taken out; the file, its MCP servers, the hook files and the
// project .mcp.json stay. A settings.json that is not valid stays failed.
func factoryMuse(s platform.MuseScan) platform.MuseScan {
	out := s
	st := s.Settings
	out.Settings = platform.MuseSettings{Path: st.Path, Status: st.Status, Reason: st.Reason, HasHooks: st.HasHooks}
	return out
}

// FactoryArtex is each clone of ARTEX as it comes: the sandbox required, the
// mark on tool output on, the console on this computer only and no extra
// folder for the tasks. The .env and the credentials it holds stay.
func FactoryArtex(s platform.ArtexScan) platform.ArtexScan {
	out := platform.ArtexScan{Clones: append([]platform.ArtexClone{}, s.Clones...)}
	for i := range out.Clones {
		e := &out.Clones[i].Env
		e.Sandbox, e.BoundaryOff, e.Bind, e.ExtraBinds = platform.ArtexSandboxRequired, false, platform.ArtexBindLoopback, false
	}
	if len(out.Clones) == 0 {
		out.Clones = nil
	}
	return out
}

// FactoryStrix is Strix as it comes: STRIX_ACTION_APPROVALS and
// STRIX_TELEMETRY taken out; the file and the credentials it holds stay.
// Shannon has no setting of its own to take out.
func FactoryStrix(s platform.StrixScan) platform.StrixScan {
	s.Config.Approvals = platform.OptAbsent
	s.Config.Telemetry, s.Config.TelemetrySet = "", false
	return s
}
