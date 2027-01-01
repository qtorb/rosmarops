// Package pipeline assembles the v2 capability graph the way `rosmarops run`
// does.
//
// E3 (CTO-24 engineering standard): the graph assembly — the agent readers,
// Build, Infer, the Cross* steps, the Add* steps and Encode — lives in one
// exported function. The real run, the full-machine test and the factory-note
// test all call it, so no test builds the graph on a path of its own. BV-201
// and BV-202 were the same class of failure: a bug that `rosmarops run` hit on
// a real machine slipped past tests that assembled the graph by hand.
package pipeline

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/qtorb/rosmarops/internal/declared"
	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/intel"
	"github.com/qtorb/rosmarops/internal/knowledge"
	"github.com/qtorb/rosmarops/internal/platform"
)

// Input is every scan and context value the graph assembly reads. The zero
// value of any agent scan leaves that agent absent from the graph, so a
// single-agent build (a factory-note case) populates only its own fields.
type Input struct {
	// Agent readers, in the shapes the collectors produce.
	MCP         platform.MCPScan
	Settings    platform.ClaudeSettingsScan
	Cursor      platform.CursorScan
	Hermes      platform.HermesScan
	Codex       platform.CodexScan
	Grok        platform.GrokScan
	Copilot     platform.CopilotScan
	Antigravity platform.AntigravityScan
	Gemini      platform.GeminiScan
	// OpenCode are OpenCode and Kilo Code at rest (BV-276).
	OpenCode []platform.OpenCodeScan
	// ClaudeDesktop is Claude Desktop's extensions and managed policy
	// (BV-277); its MCP servers are in MCP.
	ClaudeDesktop platform.ClaudeDesktopScan
	// Muse is Meta's Muse Code at rest; on Windows it is only detected.
	Muse platform.MuseScan
	// Strix and Shannon, the penetration-testing agents: their settings and
	// which credentials they keep, by path only.
	Strix   platform.StrixScan
	Shannon platform.ShannonScan
	// ARTEX: the clones of it among the repositories, and what was read of
	// each clone's .env.
	Artex        platform.ArtexScan
	Cline        platform.ClineScan
	Instructions platform.InstructionScan
	Skills       platform.SkillScan
	CredFiles    platform.CredentialFileScan
	Extensions   []platform.VSCodeExtension
	Repos        graph.Repos

	// Context.
	Provenance graph.Provenance
	Salt       []byte
	RepoRoots  []string
	Home       string
	Now        time.Time

	// Declared are the person's answers about the settings RosmarOps cannot
	// read at rest (BV-248, CTO-56), product → question → option code, from
	// state.json; nil when none (the least controlled case is assumed).
	Declared map[string]map[string]string
	// GrokBot is the Grok Bot scan (BV-248, CTO-57).
	GrokBot platform.GrokBotScan
	// AlwaysOn is what can wake an agent without the person and the memory
	// it writes (BV-251, CTO-62 §1, §4).
	AlwaysOn platform.AlwaysOnScan
	// Paperclip is the Paperclip orchestrator at rest (BV-264, CTO-75).
	Paperclip platform.PaperclipScan
	// Orchestrators are Paseo, Claude Squad, Orca, OpenBot Desktop and Claude Code's
	// subagents at rest (BV-268, CTO-76).
	Orchestrators platform.OrchestratorScan

	// Crosses.
	Matcher    *intel.Matcher
	PkgObs     []graph.PackageObservation
	N8NFolder  string
	N8NKeyData bool
	// Wallets are the desktop wallet folders that exist.
	Wallets []platform.WalletFolder
}

// Result is the assembled graph and its validated encoding.
type Result struct {
	Graph   graph.Graph
	Encoded []byte
	Stats   graph.PermissionStats
}

// Assemble builds the v2 graph from in and is the one assembly `rosmarops run`
// uses (E3). In order: the agent readers and merges, Build, the
// untrusted-root marks, Infer, the threat-intel / MCP-catalog / n8n crosses,
// the n8n key node, and Encode (schema and integrity validated). A graph that
// fails validation is never returned: Encode's error is returned instead.
func Assemble(in Input) (Result, error) {
	frag, stats, err := fragment(in)
	if err != nil {
		return Result{}, err
	}
	g, err := BuildGraph(frag, GraphOpts{
		Provenance: in.Provenance,
		RepoRoots:  in.RepoRoots,
		Home:       in.Home,
		Now:        in.Now,
		Codex:      in.Codex,
		Gemini:     in.Gemini,
		// BV-232 §4: the Claude Code extension for VS Code.
		ClaudeVSCodeExtension: ClaudeCodeExtensionPresent(in.Extensions),
		IntelServers:          in.MCP.Servers,
		IntelPkgs:             in.PkgObs,
		IntelMatcher:          in.Matcher,
	})
	if err != nil {
		return Result{}, err
	}
	// MCP catalog cross (BV-117/BV-121): mark mcp_server nodes of known servers
	// that act outside the machine. In-memory only (ExternalAction).
	catalog, err := knowledge.LoadMCPCatalog()
	if err != nil {
		return Result{}, fmt.Errorf("mcp catalog: %w", err)
	}
	graph.CrossMCPCatalog(&g, in.MCP.Servers, catalog, in.Now)
	// n8n cross (BV-175): mark mcp_server nodes that are n8n instances; when the
	// folder keeps its credential key beside the database, append the folder
	// resource node the n8n_key_with_data finding stands on.
	graph.CrossN8N(&g, in.MCP.Servers, in.Now)
	if in.N8NKeyData {
		graph.AddN8NKeyNode(&g, in.N8NFolder, in.Now)
	}
	out, err := graph.Encode(g)
	if err != nil {
		return Result{}, err
	}
	return Result{Graph: g, Encoded: out, Stats: stats}, nil
}

// fragment runs the agent readers and merges in the order `rosmarops run` uses.
func fragment(in Input) (graph.Fragment, graph.PermissionStats, error) {
	// BV-248: Cursor's declared settings travel with its scan; the factory
	// pass already set its factory answers.
	if in.Cursor.Declared == nil {
		in.Cursor.Declared = in.Declared[declared.Cursor]
	}
	// BV-277: Claude Desktop's managed policy decides whether the servers
	// of its configuration file load.
	in.MCP.Servers = graph.ClaudeDesktopServers(in.MCP.Servers, in.ClaudeDesktop)
	frag, stats, err := graph.FromScansWithGrok(in.MCP, in.Settings, in.Cursor, in.CredFiles, in.Repos, in.Hermes, in.Codex, in.Grok, in.Salt, in.Now)
	if err != nil {
		return graph.Fragment{}, graph.PermissionStats{}, err
	}
	// Every ai_client that comes in through its own reader is merged BEFORE
	// AddInstructions and AddSkills, because those attach their shared files
	// (AGENTS.md, a skills folder) only to ai_clients already in the fragment.
	// Merging after them was a latent bug: GitHub Copilot, Antigravity CLI,
	// Gemini CLI and Cline never got their AGENTS.md or skills on a real machine
	// (BV-203; surfaced by the single assembly, cf. BV-201/BV-202).
	//
	// GitHub Copilot's ai_client (BV-140, CTO-16 Copilot). The VS Code
	// extension, added below via AddExtensions, is the other presence signal.
	frag = graph.Merge(frag, graph.FromCopilot(in.Copilot, CopilotExtensionPresent(in.Extensions), in.Now))
	// Google Antigravity CLI (BV-140, CTO-16 Antigravity).
	frag = graph.Merge(frag, graph.FromAntigravityCLI(in.Antigravity, in.Now))
	// Google Gemini CLI (BV-193, CTO-22 Gemini).
	frag = graph.Merge(frag, graph.FromGeminiCLI(in.Gemini, in.Now))
	// The Cline VS Code extension (BV-193, CTO-22 Cline).
	frag = graph.Merge(frag, graph.FromCline(in.Cline, ClineExtensionPresent(in.Extensions), in.Now))
	// Muse Code, before the shared files too: its CLAUDE.md, AGENTS.md and
	// skills folders attach to its ai_client.
	frag = graph.Merge(frag, graph.FromMuse(in.Muse, in.Now))
	// Strix and Shannon: their credentials are identified by path, with the
	// run's salt.
	frag = graph.Merge(frag, graph.FromStrix(in.Strix, in.Salt, in.Now))
	frag = graph.Merge(frag, graph.FromShannon(in.Shannon, in.Salt, in.Now))
	// ARTEX, one agent per clone. It takes the credential files too, so a
	// key of its .env the collector already found is one credential.
	frag = graph.Merge(frag, graph.FromArtex(in.Artex, in.CredFiles, in.Salt, in.Now))
	// OpenCode and Kilo Code (BV-276), before the shared files too.
	for _, s := range in.OpenCode {
		base, err := openCodeBase(s.Product)
		if err != nil {
			return graph.Fragment{}, graph.PermissionStats{}, err
		}
		frag = graph.Merge(frag, graph.FromOpenCode(s, base, in.Now))
	}
	// Claude Desktop (BV-277), before the shared files too.
	if in.ClaudeDesktop.Present {
		base, err := knowledge.ClaudeDesktop()
		if err != nil {
			return graph.Fragment{}, graph.PermissionStats{}, err
		}
		frag = graph.Merge(frag, graph.FromClaudeDesktop(in.ClaudeDesktop, base, in.Now))
	}
	// Shared instruction and skills files, attached to every ai_client now
	// present. Extensions add their own agent nodes and are order-independent.
	frag = graph.AddInstructions(frag, in.Instructions, in.Now)
	frag = graph.AddSkills(frag, in.Skills, in.Now)
	frag = graph.AddExtensions(frag, in.Extensions, filepath.Join(in.Home, ".vscode", "extensions"), in.Now)
	// Grok Bot (BV-248, CTO-56 §2): only when the person said they use it. It
	// loads no instruction or skills file on this computer, so it is merged
	// after them.
	frag = graph.Merge(frag, graph.FromGrokBot(in.GrokBot, in.Declared[declared.GrokBot], in.Now))
	// BV-251: inbound channels, own scheduled tasks and memory, on the
	// ai_clients now present (after the credentials: a Hermes bot token in
	// its .env is a channel, CTO-53 §1.1 option C).
	frag = graph.AddAlwaysOn(frag, in.Hermes, ClaudeChannelPolicy(in.AlwaysOn, in.Settings), in.Now)
	// BV-264: Paperclip, last: its launches and writes_config_of edges point
	// at the agents and skills now present.
	if len(in.Paperclip.Instances) > 0 {
		kb, err := knowledge.LoadPaperclip()
		if err != nil {
			return graph.Fragment{}, graph.PermissionStats{}, err
		}
		frag = graph.AddPaperclip(frag, in.Paperclip, kb, in.Home, in.Salt, in.Now)
	}
	// BV-268: the other orchestrators, last for the same reason.
	if o := in.Orchestrators; o.Paseo != nil || o.ClaudeSquad != nil || o.Orca != nil || o.OpenBot != nil || o.Sleepytoken != nil {
		kb, err := knowledge.LoadOrchestrators()
		if err != nil {
			return graph.Fragment{}, graph.PermissionStats{}, err
		}
		frag = graph.AddOrchestrators(frag, o, kb, in.Salt, in.Now)
	}
	// Wallet folders, credentials by path, before Infer draws the
	// agents' reaches.
	frag = graph.AddWallets(frag, in.Wallets, in.Salt, in.Now)
	return frag, stats, nil
}

// GraphOpts are the finishing steps BuildGraph applies to a fragment: Build,
// the untrusted-root marks of Codex and Gemini, Infer, and the threat-intel
// cross. Assemble uses it, and so does any test that constructs a fragment by
// hand, so Build, Infer and Cross* run in one place and never on a path of
// their own (E3).
type GraphOpts struct {
	Provenance graph.Provenance
	RepoRoots  []string
	Home       string
	Now        time.Time

	// When the scan's agent is present, its untrusted repo roots are marked on
	// the built graph before inference. An absent scan is a no-op.
	Codex  platform.CodexScan
	Gemini platform.GeminiScan

	// ClaudeVSCodeExtension: the Claude Code extension for VS Code is
	// installed, so each project takes the less restrictive of its own mode
	// and the user's (BV-232 §4, graph.MarkClaudeVSCodeModes).
	ClaudeVSCodeExtension bool

	// SkipInfer returns the built-and-marked graph without inferring reaches and
	// writes_config_of edges. For callers that assert on the built graph alone.
	SkipInfer bool

	// Threat-intel cross (BV-100, F0a): applied when a matcher, servers or
	// package observations are given; a nil matcher makes CrossIntel a no-op.
	IntelServers []platform.MCPServer
	IntelPkgs    []graph.PackageObservation
	IntelMatcher *intel.Matcher
}

// BuildGraph builds frag into a graph, marks the untrusted roots, infers the
// permission edges (unless SkipInfer) and applies the threat-intel cross.
func BuildGraph(frag graph.Fragment, o GraphOpts) (graph.Graph, error) {
	g := graph.Build(frag, o.Provenance, o.Now)
	graph.MarkCodexUntrusted(&g, o.Codex)
	graph.MarkGeminiUntrusted(&g, o.Gemini, o.RepoRoots)
	graph.MarkClaudeVSCodeModes(&g, o.ClaudeVSCodeExtension)
	if !o.SkipInfer {
		var err error
		g, err = graph.Infer(g, o.RepoRoots, o.Home)
		if err != nil {
			return graph.Graph{}, err
		}
	}
	// BV-274: the servers whose launch fetches code without an exact
	// version, parsed in memory from the same server list.
	graph.MarkUnpinned(&g, o.IntelServers)
	// The servers that launch an MCP reference server archived on 29 May
	// 2025, from the same server list.
	graph.MarkArchivedReference(&g, o.IntelServers)
	if o.IntelMatcher != nil || len(o.IntelServers) > 0 || len(o.IntelPkgs) > 0 {
		graph.CrossIntel(&g, o.IntelServers, o.IntelPkgs, o.IntelMatcher, o.Now)
	}
	return g, nil
}

// CopilotExtensionPresent reports the GitHub Copilot VS Code extension among
// the installed extensions (BV-140): a presence signal for the Copilot
// ai_client even when no chat.* configuration is set.
func CopilotExtensionPresent(exts []platform.VSCodeExtension) bool {
	for _, e := range exts {
		switch strings.ToLower(e.ID) {
		case "github.copilot", "github.copilot-chat":
			return true
		}
	}
	return false
}

// ClaudeCodeExtensionPresent reports the Claude Code extension for VS Code
// (anthropic.claude-code) among the installed extensions (BV-232 §4): its
// sessions do not read a project's starting mode.
func ClaudeCodeExtensionPresent(exts []platform.VSCodeExtension) bool {
	for _, e := range exts {
		if strings.EqualFold(e.ID, "anthropic.claude-code") {
			return true
		}
	}
	return false
}

// ClineExtensionPresent reports the Cline VS Code extension (BV-193) among the
// listed VS Code extensions, a presence signal for its ai_client.
func ClineExtensionPresent(exts []platform.VSCodeExtension) bool {
	for _, e := range exts {
		if strings.EqualFold(e.ID, "saoudrizwan.claude-dev") {
			return true
		}
	}
	return false
}

// ClaudeChannelPolicy is ao without the Claude Code channels the managed
// settings turn off (BV-251, CTO-53 §1.2): channelsEnabled false turns them
// all off; allowedChannelPlugins, when set, keeps only the channels it names
// («<name>@<marketplace>», with or without «plugin:»).
func ClaudeChannelPolicy(ao platform.AlwaysOnScan, s platform.ClaudeSettingsScan) platform.AlwaysOnScan {
	off := false
	var allowed map[string]bool
	for _, f := range s.Files {
		if f.Scope != platform.MCPScopeManaged || f.Status != platform.MCPSourceRead {
			continue
		}
		if f.ChannelsEnabled != nil && !*f.ChannelsEnabled {
			off = true
		}
		if f.AllowedChannelPlugins != nil {
			if allowed == nil {
				allowed = map[string]bool{}
			}
			for _, p := range f.AllowedChannelPlugins {
				name, _, _ := strings.Cut(strings.TrimPrefix(strings.TrimSpace(p), "plugin:"), "@")
				allowed[strings.ToLower(name)] = true
			}
		}
	}
	if !off && allowed == nil {
		return ao
	}
	out := ao
	out.Channels = nil
	for _, ch := range ao.Channels {
		if ch.Product == knowledge.ClaudeCodeProduct && (off || !allowed[ch.Platform]) {
			continue
		}
		out.Channels = append(out.Channels, ch)
	}
	return out
}

// openCodeBase is the knowledge base of an OpenCode-family product.
func openCodeBase(product string) (knowledge.Base, error) {
	if product == knowledge.KiloCodeProduct {
		return knowledge.KiloCode()
	}
	return knowledge.OpenCode()
}
