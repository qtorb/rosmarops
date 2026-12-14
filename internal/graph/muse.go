package graph

import (
	"strings"
	"time"

	"github.com/qtorb/rosmarops/internal/knowledge"
	"github.com/qtorb/rosmarops/internal/platform"
)

// Muse Code target scopes of its capabilities.
const (
	museScopeAnyPath   = "any_path"
	museScopeWorkspace = "workspace"
	museScopeSandbox   = "workspace_sandbox"
	museScopeWebSearch = "web_search"
	museScopeWebFetch  = "web_fetch"

	// MuseModeAutoReview is the permission_mode target of the factory
	// Auto-review profile: another AI model (the approval judge) decides the
	// approvals a person would otherwise be asked for.
	MuseModeAutoReview = "auto"
)

// MuseProtectedDirs are the workspace folders Muse Code's sandbox keeps
// read-only (its documentation, page permissions, «Run inside the sandbox»).
var MuseProtectedDirs = []string{".git", ".muse", ".agents"}

// FromMuse builds Muse Code's fragment from its published documentation
// (muse-code.json): its ai_client; its settings.json as an agent_config; each
// repository's .muse/hooks.json as an agent_executable and .mcp.json as an
// agent_config of Muse Code (the file Claude Code also loads, one resource
// per agent); and the capabilities of its permission profile.
//
// On Windows (DetectedOnly) only the ai_client is built: there is no Windows
// knowledge, so the agent is shown as detected and not evaluated. A
// settings.json that is not valid for Muse Code (no "schema_version": 1) is a
// failed source and no capability is built: the coverage is incomplete, not
// the factory values. It is a pure function.
func FromMuse(scan platform.MuseScan, discoveredAt time.Time) Fragment {
	b := newFragmentBuilder()
	if !scan.Present {
		return b.fragment()
	}
	seen := discoveredAt.UTC().Format(time.RFC3339)
	client := clientID(knowledge.MuseCodeProduct, scan.ConfigDir)
	b.node(Node{
		ID: client, Kind: KindAgent, Type: AgentAIClient, Name: clientDisplayName(knowledge.MuseCodeProduct),
		Platform: knowledge.MuseCodeProduct, ConfigPath: scan.ConfigDir, DiscoveredAt: seen,
	})
	if scan.DetectedOnly {
		return b.fragment()
	}
	s := scan.Settings
	switch s.Status {
	case platform.MCPSourceRead:
		b.read[canonicalPath(s.Path)] = s.Path
		b.node(Node{ID: configResourceID(s.Path), Kind: KindResource, Type: ResourceAgentConfig, Path: s.Path, Configures: client, DiscoveredAt: seen})
		if s.HasHooks {
			// User hooks run outside the sandbox without approval; only the
			// block's existence is known.
			hp := s.Path + "#/hooks"
			b.node(Node{ID: AntigravityHookID(hp, client), Kind: KindResource, Type: ResourceAgentExecutable, Path: hp, Configures: client, DiscoveredAt: seen})
		}
	case platform.MCPSourceFailed:
		b.failed = append(b.failed, SourceFailed{Path: s.Path, Reason: s.Reason})
		return b.fragment()
	}
	for _, h := range scan.Hooks {
		b.node(Node{ID: AntigravityHookID(h.Path, client), Kind: KindResource, Type: ResourceAgentExecutable, Path: h.Path, Configures: client, DiscoveredAt: seen})
	}
	for _, m := range scan.ProjectMCP {
		b.node(Node{ID: MuseProjectMCPID(m.Path, client), Kind: KindResource, Type: ResourceAgentConfig, Path: m.Path, Configures: client, DiscoveredAt: seen})
	}

	profile := s.Profile
	rule := ""
	if profile != "" {
		rule = "permissions.default_profile: " + profile
	}
	add := func(typ, approval, scope, entry, kind string) {
		basis, src, r := BasisProductDefault, "kb:"+knowledge.MuseCodeProduct+"/"+entry+"@"+knowledge.MuseCodeVersion, ""
		if entry == "" {
			basis, src, r = BasisConfigured, "muse:"+rule, rule
		}
		if kind == "terminal_read" {
			r = TerminalReadRulePrefix + "shell: on-request"
			if rule != "" {
				r = TerminalReadRulePrefix + rule
			}
		}
		id := "cap_" + keyHash(KindCapability, basis, client, kind, typ, scope, approval)
		b.node(Node{
			ID: id, Kind: KindCapability, Type: typ, Basis: basis, InForce: true,
			Approval: approval, TargetScope: scope, AppliesIn: platform.MCPScopeUser, Rule: r, Source: src,
		})
		b.edge(Edge{ID: edgeID(EdgeHas, client, id), Type: EdgeHas, From: client, To: id, Source: src})
	}
	webs := func(approvalOn string) {
		for _, w := range []struct {
			scope, entry, offRule string
			off                   bool
		}{
			{museScopeWebSearch, "web_search", `tools.web_search.mode: "off"`, s.WebSearchOff},
			{museScopeWebFetch, "web_fetch", "tools.web_fetch.enabled: false", s.WebFetchOff},
		} {
			if w.off {
				basis, src := BasisConfigured, "muse:"+w.offRule
				id := "cap_" + keyHash(KindCapability, basis, client, "web", CapNetwork, w.scope, ApprovalDeny)
				b.node(Node{
					ID: id, Kind: KindCapability, Type: CapNetwork, Basis: basis, InForce: true,
					Approval: ApprovalDeny, TargetScope: w.scope, AppliesIn: platform.MCPScopeUser, Rule: w.offRule, Source: src,
				})
				b.edge(Edge{ID: edgeID(EdgeHas, client, id), Type: EdgeHas, From: client, To: id, Source: src})
				continue
			}
			add(CapNetwork, approvalOn, w.scope, w.entry, "web")
		}
	}

	switch profile {
	case platform.MuseProfileReadOnly:
		// Reads the workspace; does not write or run commands with effects.
		add(CapPermissionMode, ApprovalAllow, "read-only", "", "mode")
		add(CapReadFiles, ApprovalAllow, museScopeWorkspace, "", "read")
		webs(ApprovalAsk)
	case platform.MuseProfileUnrestricted:
		// No approval and no sandbox: the file tools write anywhere.
		add(CapPermissionMode, ApprovalAllow, "unrestricted", "", "mode")
		add(CapReadFiles, ApprovalAllow, museScopeAnyPath, "read_any", "read")
		add(CapReadFiles, ApprovalAllow, terminalReadScope, "", "terminal_read")
		add(CapWriteFiles, ApprovalAllow, scopeAll, "", "write")
		add(CapExecuteShell, ApprovalAllow, scopeAll, "", "shell")
		add(CapNetwork, ApprovalAllow, scopeAll, "", "network")
		webs(ApprovalAllow)
	default:
		// Auto-review (the factory profile, or written) and Ask me: reads and
		// workspace writes pass without approval in any approval mode; the
		// shell runs in the sandbox; each new network destination goes to
		// the approver: the judge under Auto-review, the person under Ask me.
		switch profile {
		case "", platform.MuseProfileAutoReview:
			if profile == "" {
				add(CapPermissionMode, ApprovalAllow, MuseModeAutoReview, "mode_auto_review", "mode")
			} else {
				add(CapPermissionMode, ApprovalAllow, MuseModeAutoReview, "", "mode")
			}
		case platform.MuseProfileAskMe:
			add(CapPermissionMode, ApprovalAllow, "ask-me", "", "mode")
		}
		add(CapReadFiles, ApprovalAllow, museScopeAnyPath, "read_any", "read")
		add(CapReadFiles, ApprovalAllow, terminalReadScope, "shell_sandbox", "terminal_read")
		add(CapWriteFiles, ApprovalAllow, museScopeWorkspace, "write_workspace", "write")
		add(CapExecuteShell, ApprovalAllow, museScopeSandbox, "shell_sandbox", "shell")
		add(CapNetwork, ApprovalAsk, "any_destination", "network_proxy_only", "network")
		webs(ApprovalAsk)
	}
	return b.fragment()
}

// MuseProjectMCPID is the id of a repository's .mcp.json as Muse Code's
// agent_config: one resource per agent, as for a shared instruction file.
func MuseProjectMCPID(path, client string) string {
	return "res_agent_config_" + keyHash(ResourceAgentConfig, canonicalPath(path), client)
}

// MuseMCPServers are the MCP servers of Muse Code's settings.json, for the
// shared MCP pipeline (nothing on Windows, where nothing is read).
func MuseMCPServers(scan platform.MuseScan) []platform.MCPServer {
	if !scan.Present || scan.DetectedOnly {
		return nil
	}
	return scan.Servers
}

// museInference is Muse Code's reaches and writes: the file tools read any
// path and the sandboxed shell reads the whole computer, so every credential
// is reached (the read-only profile reads the workspace only); the file tools
// write the workspace but for the folders the sandbox keeps read-only (the
// whole computer under Unrestricted).
type museInference struct {
	client   Node
	roots    []string
	readCap  *Node
	termCap  *Node
	writeCap *Node
	anyRead  bool
	machine  bool
}

func (p prepared) museInference(client Node, repoRoots []string) museInference {
	in := museInference{client: client, roots: append([]string{}, repoRoots...)}
	for i := range p.caps[client.ID] {
		c := p.caps[client.ID][i]
		if !c.InForce || c.Approval != ApprovalAllow {
			continue
		}
		switch {
		case IsTerminalRead(c):
			in.termCap = &p.caps[client.ID][i]
		case c.Type == CapReadFiles && in.readCap == nil:
			in.readCap = &p.caps[client.ID][i]
			in.anyRead = c.TargetScope == museScopeAnyPath
		case c.Type == CapWriteFiles && in.writeCap == nil:
			in.writeCap = &p.caps[client.ID][i]
			in.machine = c.TargetScope == scopeAll
		}
	}
	return in
}

func (in museInference) reaches(all []Node) []Edge {
	var out []Edge
	for _, cred := range all {
		if cred.Kind != KindCredential {
			continue
		}
		if in.readCap != nil && (in.anyRead || credFileInWorkspace(cred, in.inWorkspace)) {
			out = append(out, in.edge(EdgeReaches, cred.ID, *in.readCap))
		}
		if in.termCap != nil {
			out = append(out, in.edge(EdgeReaches, cred.ID, *in.termCap))
		}
	}
	return out
}

func (in museInference) writes(all []Node) []Edge {
	if in.writeCap == nil {
		return nil
	}
	var out []Edge
	for _, res := range all {
		if res.Kind != KindResource || !isAgentResource(res.Type) {
			continue
		}
		file, ok := resourceFile(res.Path)
		if !ok {
			continue
		}
		if !in.machine && (!in.inWorkspace(file) || in.protected(file)) {
			continue
		}
		out = append(out, in.edge(EdgeWritesConfigOf, res.ID, *in.writeCap))
	}
	return out
}

func (in museInference) inWorkspace(file string) bool {
	for _, r := range in.roots {
		if file != "" && within(r, file) {
			return true
		}
	}
	return false
}

// protected reports a file under a folder the sandbox keeps read-only in the
// repository that holds it.
func (in museInference) protected(file string) bool {
	for _, r := range in.roots {
		if !within(r, file) {
			continue
		}
		for _, d := range MuseProtectedDirs {
			if within(strings.TrimRight(r, `/\`)+string(pathSep(r))+d, file) {
				return true
			}
		}
	}
	return false
}

func pathSep(p string) byte {
	if strings.Contains(p, `\`) {
		return '\\'
	}
	return '/'
}

func (in museInference) edge(typ, to string, capNode Node) Edge {
	// The profile a session runs in can differ from settings.json: launch
	// flags (--yolo, --disable-sandbox) and the permission choices Muse Code
	// remembers are not readable at rest.
	assume := baseAssumptions(AssumeLaunchFlagsNotReadable, AssumeUIModeChoiceUnknown)
	e := Edge{
		ID:          "edge_" + typ + "_" + keyHash(typ, in.client.ID, to, capNode.ID),
		Type:        typ,
		From:        in.client.ID,
		To:          to,
		Source:      capNode.Source,
		Certainty:   CertaintyInferred,
		DerivedFrom: []string{in.client.ID, capNode.ID, to},
		Assumptions: assume,
	}
	if typ == EdgeReaches {
		e.Via = capNode.ID
	}
	return e
}
