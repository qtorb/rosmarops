package graph

import (
	"path"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/qtorb/rosmarops/internal/knowledge"
	"github.com/qtorb/rosmarops/internal/platform"
)

// Gemini CLI effective approval modes and scopes (BV-193, CTO-22 Gemini §4).
const (
	geminiModeAutoEdit   = "auto_edit"
	geminiModeYolo       = "yolo"
	geminiScopeWork      = "workspace"
	geminiScopeSystem    = "system"          // applies_in for the system settings layer (CTO-22 Gemini §2, G5)
	geminiScopeWebSearch = "any_destination" // google_web_search reaches the network (BV-198 M3)
)

// FromGeminiCLI builds Google Gemini CLI's fragment (BV-193, CTO-22 Gemini
// §2–§5): its ai_client when present; an agent_config resource per settings
// layer read; the product-default read capability (reads the workspace without
// asking); and the configured capabilities of each layer — auto_edit writes
// without asking, tools.allowed run_shell_command runs any command, a trusted
// MCP server runs without asking, and the permission mode. A project layer's
// configured capabilities are in force only when the folder is trusted
// (trustedFolders.json); otherwise they carry workspace_untrusted. Its MCP
// servers and credentials come through the shared pipelines. It is a pure
// function.
func FromGeminiCLI(scan platform.GeminiScan, discoveredAt time.Time) Fragment {
	b := newFragmentBuilder()
	if !scan.Present {
		return b.fragment()
	}
	seen := discoveredAt.UTC().Format(time.RFC3339)
	client := clientID(knowledge.GeminiCLIProduct, scan.ConfigDir)
	b.node(Node{
		ID: client, Kind: KindAgent, Type: AgentAIClient, Name: clientDisplayName(knowledge.GeminiCLIProduct),
		Platform: knowledge.GeminiCLIProduct, ConfigPath: scan.ConfigDir, DiscoveredAt: seen,
	})

	// Product default: reads the workspace without asking (read_file is confined
	// to the workspace, CTO-22 Gemini §4). This is the read capability the
	// inference reaches credentials with.
	readID := "cap_" + keyHash(KindCapability, BasisProductDefault, client, CapReadFiles, geminiScopeWork)
	readSrc := "kb:" + knowledge.GeminiCLIProduct + "/read_workspace@" + knowledge.GeminiCLIVersion
	b.node(Node{
		ID: readID, Kind: KindCapability, Type: CapReadFiles, Basis: BasisProductDefault, InForce: true,
		Approval: ApprovalAllow, TargetScope: geminiScopeWork, Source: readSrc,
	})
	b.edge(Edge{ID: edgeID(EdgeHas, client, readID), Type: EdgeHas, From: client, To: readID, Source: readSrc})

	// Product default: google_web_search runs without asking (CTO-22 Gemini §4).
	// BV-198 M3 (firma 2): a web tool allowed by default is internet egress.
	// A layer in force that removes the tool (tools.exclude, or a tools.core
	// allowlist without it) stands in its place as a deny.
	if l, rule, off := GeminiWebSearchOff(scan); off {
		appliesIn, _, _ := geminiLayerForce(scan, l)
		id := geminiCapID(client, l.Kind, l.Path, CapNetwork, "deny:"+geminiScopeWebSearch)
		src := "gemini:" + l.Kind + ":" + rule
		b.node(Node{
			ID: id, Kind: KindCapability, Type: CapNetwork, Basis: BasisConfigured, InForce: true,
			Approval: ApprovalDeny, TargetScope: geminiScopeWebSearch, AppliesIn: appliesIn, Rule: rule, Source: src,
		})
		b.edge(Edge{ID: edgeID(EdgeHas, client, id), Type: EdgeHas, From: client, To: id, Source: src})
	} else {
		webID := "cap_" + keyHash(KindCapability, BasisProductDefault, client, CapNetwork, geminiScopeWebSearch)
		webSrc := "kb:" + knowledge.GeminiCLIProduct + "/web_search_default@" + knowledge.GeminiCLIVersion
		b.node(Node{
			ID: webID, Kind: KindCapability, Type: CapNetwork, Basis: BasisProductDefault, InForce: true,
			Approval: ApprovalAllow, TargetScope: geminiScopeWebSearch, Source: webSrc,
		})
		b.edge(Edge{ID: edgeID(EdgeHas, client, webID), Type: EdgeHas, From: client, To: webID, Source: webSrc})
	}

	for _, l := range scan.Layers {
		switch l.Status {
		case platform.MCPSourceFailed:
			b.failed = append(b.failed, SourceFailed{Path: l.Path, Reason: l.Reason})
			continue
		case platform.MCPSourceMissing:
			continue
		}
		// A system file that failed Gemini's security permission check is
		// ignored by the CLI (CTO-22 Gemini §2): read, but not applied, and
		// surfaced in coverage rather than as capabilities.
		if l.Kind == platform.GeminiLayerSystem && l.SecurePermError {
			b.failed = append(b.failed, SourceFailed{Path: l.Path, Reason: Reason(ReasonManagedRulesOnly, "system settings failed the secure-permission check")})
			continue
		}
		b.read[canonicalPath(l.Path)] = l.Path
		b.node(Node{ID: configResourceID(l.Path), Kind: KindResource, Type: ResourceAgentConfig, Path: l.Path, Configures: client, DiscoveredAt: seen})

		appliesIn, inForce, notInForce := geminiLayerForce(scan, l)
		for _, c := range geminiConfiguredCaps(l) {
			id := geminiCapID(client, l.Kind, l.Path, c.typ, c.scope)
			src := "gemini:" + l.Kind + ":" + c.rule
			cInForce := inForce && c.force
			cReason := notInForce
			if !c.force { // a cap the setting disables (disableYoloMode)
				cInForce, cReason = false, c.reason
			}
			b.node(Node{
				ID: id, Kind: KindCapability, Type: c.typ, Basis: BasisConfigured,
				InForce: cInForce, NotInForceReason: cReason,
				Approval: c.approval, TargetScope: c.scope, AppliesIn: appliesIn, Rule: c.rule, Source: src,
			})
			b.edge(Edge{ID: edgeID(EdgeHas, client, id), Type: EdgeHas, From: client, To: id, Source: src})
		}
	}
	return b.fragment()
}

// geminiWebSearchNames are the names a Gemini CLI setting gives its web
// search tool: the tool's name and its class name (google-gemini/gemini-cli
// 47337ee, packages/core/src/tools/tool-names.ts:72 and
// packages/core/src/tools/web-search.ts:256-260).
var geminiWebSearchNames = []string{"google_web_search", "WebSearchTool"}

// GeminiWebSearchOff reports whether the settings in force remove
// google_web_search, with the layer and the rule that does it
// (google-gemini/gemini-cli 47337ee):
//   - tools.exclude names it, in any layer in force: the lists of all layers
//     are merged (settingsSchema.ts:1727-1736) and a tool is matched by its
//     name or class name (tool-registry.ts:640-652);
//   - tools.core, from the layer of highest precedence in force that sets it,
//     does not list it: only the tools it names are registered, an entry
//     matching the name or class name, alone or followed by "("
//     (settingsSchema.ts:1687-1697, config.ts:4020-4043).
//
// A project layer counts only when its folder is trusted; a system file that
// failed the secure-permission check does not count.
func GeminiWebSearchOff(scan platform.GeminiScan) (platform.GeminiLayer, string, bool) {
	counts := func(l platform.GeminiLayer) bool {
		if l.Status != platform.MCPSourceRead || (l.Kind == platform.GeminiLayerSystem && l.SecurePermError) {
			return false
		}
		_, inForce, _ := geminiLayerForce(scan, l)
		return inForce
	}
	for _, l := range scan.Layers {
		if !counts(l) {
			continue
		}
		for _, t := range l.ToolsExclude {
			if slices.Contains(geminiWebSearchNames, strings.TrimSpace(t)) {
				return l, "tools.exclude: " + strings.TrimSpace(t), true
			}
		}
	}
	for _, l := range scan.Layers { // highest precedence first
		if !counts(l) || !l.HasToolsCore {
			continue
		}
		for _, t := range l.ToolsCore {
			t = strings.TrimSpace(t)
			for _, n := range geminiWebSearchNames {
				if t == n || strings.HasPrefix(t, n+"(") {
					return platform.GeminiLayer{}, "", false
				}
			}
		}
		return l, "tools.core without google_web_search", true
	}
	return platform.GeminiLayer{}, "", false
}

// geminiLayerForce is a layer's applies_in, whether its configured capabilities
// are in force, and the reason when not (CTO-22 Gemini §2). A project layer is
// in force only when its folder is trusted.
func geminiLayerForce(scan platform.GeminiScan, l platform.GeminiLayer) (appliesIn string, inForce bool, notInForce string) {
	switch l.Kind {
	case platform.GeminiLayerProject:
		appliesIn = platform.MCPScopeProject + ":" + canonicalPath(l.Root)
		if GeminiTrusted(scan, l.Root) {
			return appliesIn, true, ""
		}
		return appliesIn, false, ReasonWorkspaceUntrusted
	case platform.GeminiLayerSystem:
		return geminiScopeSystem, true, "" // CTO-22 Gemini §2: the system layer wins
	default: // user, system-defaults
		return platform.MCPScopeUser, true, ""
	}
}

// geminiCap is one configured capability to emit. force=false means the setting
// turns a mode off (disableYoloMode): the node is emitted not-in-force with
// reason.
type geminiCap struct {
	typ      string
	approval string
	scope    string
	rule     string
	force    bool
	reason   string
}

// geminiConfiguredCaps derives a layer's configured capabilities from its
// defaultApprovalMode, tools.allowed, security.disableYoloMode and the trusted
// MCP servers (CTO-22 Gemini §4). yolo in the file is ignored, so it adds no
// capability.
func geminiConfiguredCaps(l platform.GeminiLayer) []geminiCap {
	var out []geminiCap
	if l.DefaultApprovalMode == geminiModeAutoEdit {
		out = append(out, geminiCap{CapWriteFiles, ApprovalAllow, geminiScopeWork, "general.defaultApprovalMode: auto_edit", true, ""})
		out = append(out, geminiCap{CapPermissionMode, ApprovalAllow, geminiModeAutoEdit, "general.defaultApprovalMode: auto_edit", true, ""})
	}
	for _, a := range l.ToolsAllowed {
		if a == "run_shell_command" { // no prefix: any command runs without asking
			out = append(out, geminiCap{CapExecuteShell, ApprovalAllow, scopeAll, "tools.allowed: run_shell_command", true, ""})
			// BV-245 (b-i): any command runs without asking, so the terminal
			// reads the whole computer.
			out = append(out, geminiCap{CapReadFiles, ApprovalAllow, terminalReadScope, TerminalReadRulePrefix + "tools.allowed: run_shell_command", true, ""})
			break
		}
	}
	if l.DisableYoloMode {
		out = append(out, geminiCap{CapPermissionMode, ApprovalDeny, geminiModeYolo, "security.disableYoloMode", false, ReasonModeDisabled})
	}
	for _, s := range l.MCP {
		if s.Trust {
			out = append(out, geminiCap{CapInvokeMCPTool, ApprovalAllow, scopeAll, "mcpServers." + s.ID + ".trust", true, ""})
			break
		}
	}
	return out
}

func geminiCapID(client, kind, path, typ, scope string) string {
	return "cap_" + keyHash(KindCapability, BasisConfigured, client, kind, canonicalPath(path), typ, scope)
}

// GeminiTrusted reports whether a repo root is a trusted folder for Gemini CLI
// (CTO-22 Gemini §2), as Gemini CLI's isPathTrusted decides it
// (packages/core/src/utils/trust.ts): trust is off (everything trusted), or
// the trustedFolders.json entry that decides the folder trusts it. The
// deciding entry is the longest one whose effective folder holds the root:
// the entry's own path for TRUST_FOLDER and DO_NOT_TRUST, its parent for
// TRUST_PARENT. TRUST_FOLDER and TRUST_PARENT trust the folder and every
// folder inside it; DO_NOT_TRUST does not. No entry means untrusted.
func GeminiTrusted(scan platform.GeminiScan, root string) bool {
	if !scan.FolderTrustEnabled {
		return true
	}
	_, level := GeminiTrustEntry(scan, root)
	return level == geminiTrustFolder || level == geminiTrustParent
}

// Gemini CLI's trust levels (trust.ts TrustLevel).
const (
	geminiTrustFolder = "TRUST_FOLDER"
	geminiTrustParent = "TRUST_PARENT"
)

// GeminiTrustEntry is the trustedFolders.json entry that decides a folder, as
// isPathTrusted picks it: among the entries whose effective folder is the
// folder or holds it, the one with the longest path as written. It returns
// that entry's effective folder and its level; empty when no entry applies.
// Paths are compared in canonical form (canonicalPath). Gemini CLI also
// resolves links on both sides; at rest the paths are taken as written.
func GeminiTrustEntry(scan platform.GeminiScan, folder string) (effective, level string) {
	fc := canonicalPath(folder)
	keys := make([]string, 0, len(scan.TrustedFolders))
	for p := range scan.TrustedFolders {
		keys = append(keys, p)
	}
	sort.Strings(keys)
	best := -1
	for _, p := range keys {
		v := scan.TrustedFolders[p]
		eff := GeminiEffectiveFolder(p, v)
		if within(eff, fc) && len(p) > best {
			best, effective, level = len(p), eff, v
		}
	}
	return effective, level
}

// GeminiEffectiveFolder is the folder a trustedFolders.json entry speaks
// for: the entry's parent for TRUST_PARENT, the entry itself otherwise
// (trust.ts: path.dirname for TRUST_PARENT).
func GeminiEffectiveFolder(p, level string) string {
	c := strings.TrimSuffix(canonicalPath(p), "/")
	if c == "" {
		c = "/"
	}
	if level != geminiTrustParent {
		return c
	}
	d := path.Dir(c)
	if len(d) == 2 && d[1] == ':' { // "c:" is the drive root "c:/"
		d += "/"
	}
	return d
}

// GeminiMCPServers converts the MCP servers of Gemini's in-force layers (the
// user and system layers, and the trusted project layers) into the shared MCP
// pipeline's platform.MCPServer, so the pipeline builds their mcp_server nodes,
// the loads edges from Gemini's ai_client and, through the credential pipeline,
// their credentials. An untrusted project's servers do not load (CTO-22 Gemini
// §2), so they are left out.
func GeminiMCPServers(scan platform.GeminiScan) []platform.MCPServer {
	if !scan.Present {
		return nil
	}
	var out []platform.MCPServer
	for _, l := range scan.Layers {
		if l.Status != platform.MCPSourceRead {
			continue
		}
		scope := platform.MCPScopeUser
		if l.Kind == platform.GeminiLayerProject {
			if !GeminiTrusted(scan, l.Root) {
				continue
			}
			scope = platform.MCPScopeProject
		}
		for _, s := range l.MCP {
			out = append(out, platform.MCPServer{
				Client: knowledge.GeminiCLIProduct, Name: s.ID, Command: s.Command, Args: s.Args,
				URL: s.URL, EnvKeys: s.EnvKeys, Env: s.Env, Headers: s.Headers,
				ConfigPath: l.Path, ConfigDir: scan.ConfigDir, Pointer: "/mcpServers/" + s.ID,
				LoadsMCP: true, Scope: scope, ScopePath: l.Root,
			})
		}
	}
	return out
}

// geminiInference is Gemini CLI's reaches and writes (CTO-22 Gemini §4–§5): it
// reads the workspace without asking (reaches every credential inside a trusted
// repo root), and with auto_edit it writes another agent's configuration in the
// workspace without asking.
type geminiInference struct {
	client    Node
	roots     []string
	untrusted map[string]bool
	readCap   *Node
	writeCap  *Node
	termCap   *Node // BV-245 (b-i): the terminal reads the whole computer
}

func (p prepared) geminiInference(client Node, repoRoots []string) geminiInference {
	in := geminiInference{client: client, roots: append([]string{}, repoRoots...), untrusted: map[string]bool{}}
	for _, r := range client.GeminiUntrustedRoots {
		in.untrusted[r] = true
	}
	for i := range p.caps[client.ID] {
		c := p.caps[client.ID][i]
		if !c.InForce || c.Approval != ApprovalAllow {
			continue
		}
		switch c.Type {
		case CapReadFiles:
			if IsTerminalRead(c) {
				if in.termCap == nil {
					in.termCap = &p.caps[client.ID][i]
				}
			} else if in.readCap == nil {
				in.readCap = &p.caps[client.ID][i]
			}
		case CapWriteFiles:
			if in.writeCap == nil {
				in.writeCap = &p.caps[client.ID][i]
			}
		}
	}
	return in
}

// inWorkspace reports a file under a repo root. trustedOnly excludes roots that
// are not trusted folders: read_file is not gated by folder trust (Gemini reads
// the workspace to let the user review before trusting), but writing without
// asking (auto_edit) reverts to the asking mode in an untrusted folder, so
// writes only reach the trusted roots (CTO-22 Gemini §4).
func (in geminiInference) inWorkspace(file string, trustedOnly bool) bool {
	for _, r := range in.roots {
		if trustedOnly && in.untrusted[canonicalPath(r)] {
			continue
		}
		if within(r, file) {
			return true
		}
	}
	return false
}

func (in geminiInference) reaches(all []Node) []Edge {
	var out []Edge
	for _, cred := range all {
		if cred.Kind != KindCredential {
			continue
		}
		if in.readCap != nil && in.credInWorkspace(cred) {
			out = append(out, in.edge(EdgeReaches, cred.ID, *in.readCap))
		}
		if in.termCap != nil {
			out = append(out, in.edge(EdgeReaches, cred.ID, *in.termCap))
		}
	}
	return out
}

// credInWorkspace reports a credential whose file is under a repo root. A
// credential node carries its file in Locations as "<path>:<line>" (Path is
// empty); reads are not gated by folder trust, so every root counts.
func (in geminiInference) credInWorkspace(cred Node) bool {
	for _, loc := range cred.Locations {
		if in.inWorkspace(ParseLocation(loc), false) {
			return true
		}
	}
	return false
}

func (in geminiInference) writes(all []Node) []Edge {
	if in.writeCap == nil {
		return nil
	}
	var out []Edge
	for _, res := range all {
		if res.Kind != KindResource || !isAgentResource(res.Type) {
			continue
		}
		file, ok := resourceFile(res.Path)
		if !ok || !in.inWorkspace(file, true) {
			continue
		}
		out = append(out, in.edge(EdgeWritesConfigOf, res.ID, *in.writeCap))
	}
	return out
}

func (in geminiInference) edge(typ, to string, capNode Node) Edge {
	e := Edge{
		ID:          "edge_" + typ + "_" + keyHash(typ, in.client.ID, to, capNode.ID),
		Type:        typ,
		From:        in.client.ID,
		To:          to,
		Source:      capNode.Source,
		Certainty:   CertaintyInferred,
		DerivedFrom: []string{in.client.ID, capNode.ID, to},
		Assumptions: baseAssumptions(AssumeLaunchFlagsNotReadable),
	}
	if typ == EdgeReaches {
		e.Via = capNode.ID
	}
	return e
}

// MarkGeminiUntrusted records on the Gemini ai_client, after Build, the repo
// roots that are not trusted folders (CTO-22 Gemini §2): Gemini reaches no
// credential and writes no config inside them.
func MarkGeminiUntrusted(g *Graph, scan platform.GeminiScan, repoRoots []string) {
	if !scan.Present {
		return
	}
	var roots []string
	for _, r := range repoRoots {
		if !GeminiTrusted(scan, r) {
			roots = append(roots, canonicalPath(r))
		}
	}
	if len(roots) == 0 {
		return
	}
	client := clientID(knowledge.GeminiCLIProduct, scan.ConfigDir)
	for i := range g.Nodes {
		if g.Nodes[i].ID == client {
			g.Nodes[i].GeminiUntrustedRoots = roots
		}
	}
}
