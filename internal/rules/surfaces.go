package rules

import (
	"path"
	"sort"
	"strings"

	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/knowledge"
	"github.com/qtorb/rosmarops/internal/platform"
)

// Context surfaces: for each evaluated agent, where text reaches it that it
// takes as context, and who can write that text. Whoever writes it can put
// words in front of the agent; RosmarOps does not say whether the model would
// follow them. Everything here comes from the graph already built and the
// findings already made: the table adds no finding and no weight, it only
// links to findings that exist. Nothing in a history, a memory or an
// instructions file is ever read: only which resources exist and which
// write edges reach them.

// The six surfaces, in the report's order.
const (
	SurfaceInstructions = "instructions"
	SurfaceSkills       = "skills"
	SurfaceMemory       = "memory"
	SurfaceHistory      = "history"
	SurfaceServices     = "services"
	SurfaceOutside      = "outside"
)

// AllSurfaces are the surfaces in the report's order.
var AllSurfaces = []string{SurfaceInstructions, SurfaceSkills, SurfaceMemory, SurfaceHistory, SurfaceServices, SurfaceOutside}

// «Reads it» values.
const (
	ReadsYes     = "yes"     // it reads it without asking
	ReadsAsk     = "ask"     // when you approve it
	ReadsNo      = "no"      // it does not read it
	ReadsResume  = "resume"  // when you resume a session (past conversations only)
	ReadsUnknown = "unknown" // cannot be known from your disk
)

// «Who can write it» kinds.
const (
	WriterYou          = "you"           // only you
	WriterYouEvaluated = "you_evaluated" // only you, among the agents RosmarOps evaluates
	WriterAgent        = "agent"         // another agent, by its id
	WriterInternet     = "internet"      // anyone, from the internet
	WriterService      = "service"       // whoever can write in a service, by its catalog id
	WriterUnknown      = "unknown"       // cannot be known from your disk
)

// ContextSurface is one row of an agent's «Where text reaches it from»
// (report.v2 agents_overview[].context_surfaces[]): only enums and ids.
type ContextSurface struct {
	Surface string `json:"surface"`
	Reads   string `json:"reads"`
	// Factory: the value of Reads is the agent's factory setting.
	Factory    bool            `json:"factory"`
	Writers    []SurfaceWriter `json:"writers"`
	FindingIDs []string        `json:"finding_ids"`
}

// SurfaceWriter is one «Who can write it» value.
type SurfaceWriter struct {
	Kind    string `json:"kind"`
	AgentID string `json:"agent_id,omitempty"`
	Service string `json:"service,omitempty"`
}

var readsRank = map[string]int{ReadsNo: 1, ReadsResume: 2, ReadsAsk: 3, ReadsYes: 4}

// historyReads is when each agent with a known history loads it back: Hermes
// Agent on every turn of its messaging gateway and with its session_search
// tool, on by default (NousResearch/hermes-agent 21d41ab,
// gateway/run_turn_prepare.py:870, tools/session_search_tool.py); the others
// when a session is resumed (BV-351).
var historyReads = map[string]string{
	knowledge.ClaudeCodeProduct: ReadsResume,
	knowledge.CodexProduct:      ReadsResume,
	knowledge.GrokBuildProduct:  ReadsResume,
	knowledge.OpenCodeProduct:   ReadsResume,
	knowledge.HermesProduct:     ReadsYes,
}

// foreignHistory are the other agents whose past conversations an agent
// offers to continue as its own: Grok Build CLI those of Claude Code and
// Codex, on by default (xai-org/grok-build 2bdd1d6, compat.rs:298-307), and
// Codex those of Claude Code with /import, when the person asks for it
// (openai/codex rust-v0.174.0, external-agent-migration). Cursor's, which
// Codex can import too, has no path in Cursor's own sources yet.
var foreignHistory = map[string][]string{
	knowledge.GrokBuildProduct: {knowledge.ClaudeCodeProduct, knowledge.CodexProduct},
	knowledge.CodexProduct:     {knowledge.ClaudeCodeProduct},
}

// lookedFor are, by surface, the agents whose files of that surface
// RosmarOps looks for: for them, none on disk means the agent has none to
// read today. For any other agent it cannot be known.
var lookedFor = map[string]map[string]bool{
	SurfaceInstructions: set(knowledge.ClaudeCodeProduct, knowledge.CursorProduct, knowledge.CodexProduct, knowledge.AntigravityCLIProduct,
		knowledge.GeminiCLIProduct, knowledge.HermesProduct, knowledge.GitHubCopilotProduct, knowledge.ClineProduct, knowledge.GrokBuildProduct),
	SurfaceSkills: set(knowledge.ClaudeCodeProduct, knowledge.CursorProduct, knowledge.CodexProduct, knowledge.AntigravityCLIProduct,
		knowledge.HermesProduct, knowledge.ClineProduct, knowledge.GitHubCopilotProduct, knowledge.GeminiCLIProduct),
	SurfaceMemory:  set(knowledge.ClaudeCodeProduct, knowledge.ClineProduct, knowledge.HermesProduct, knowledge.CodexProduct, knowledge.GitHubCopilotProduct),
	SurfaceHistory: set(knowledge.ClaudeCodeProduct, knowledge.CodexProduct, knowledge.GrokBuildProduct, knowledge.OpenCodeProduct, knowledge.HermesProduct),
}

func set(xs ...string) map[string]bool {
	out := map[string]bool{}
	for _, x := range xs {
		out[x] = true
	}
	return out
}

// absentRow is a surface with no file on disk: none to read today when
// RosmarOps looks for that agent's files, else it cannot be known.
func absentRow(a OverviewAgent, surface string) ContextSurface {
	if lookedFor[surface][a.Product] {
		return ContextSurface{Surface: surface, Reads: ReadsNo, Writers: []SurfaceWriter{}, FindingIDs: []string{}}
	}
	return unknownRow(surface)
}

// surfaceInputs is what the surfaces read beyond overviewInputs.
type surfaceInputs struct {
	oi oiView
	// othersUnevaluated: an agent is on the computer that RosmarOps detects
	// and does not evaluate, so it cannot say what that agent writes.
	othersUnevaluated bool
	// writersUnknown: a source of another agent could not be read, so its
	// write edges may be missing.
	writersUnknown bool
}

// oiView is the part of overviewInputs the surfaces use, so the tests can
// build it directly.
type oiView struct {
	in       Input
	nodes    map[string]graph.Node
	view     func(string) *agentView
	findings []Finding
}

// contextSurfaces sets each evaluated agent's context surfaces.
func contextSurfaces(oi overviewInputs, agents []OverviewAgent) {
	si := surfaceInputs{oi: oiView{in: oi.in, nodes: oi.nodes, view: oi.view, findings: oi.findings}}
	si.othersUnevaluated = len(oi.in.Graph.Coverage.AgentsUnsupported) > 0
	for _, a := range agents {
		if !a.Evaluated {
			si.othersUnevaluated = true
		}
	}
	si.writersUnknown = agentSourceFailed(oi.in.Graph, oi.nodes)
	for i := range agents {
		if agents[i].Evaluated {
			agents[i].ContextSurfaces = si.surfaces(agents[i])
		}
	}
}

// agentSourceFailed reports a source that failed to be read inside an AI
// client's configuration folder: that agent's capabilities, and so its write
// edges, may be incomplete.
func agentSourceFailed(g graph.Graph, nodes map[string]graph.Node) bool {
	for _, f := range g.Coverage.SourcesFailed {
		for _, n := range nodes {
			if n.Kind == graph.KindAgent && n.Type == graph.AgentAIClient && n.ConfigPath != "" && graph.Within(n.ConfigPath, f.Path) {
				return true
			}
		}
	}
	return false
}

func (si surfaceInputs) surfaces(a OverviewAgent) []ContextSurface {
	return []ContextSurface{
		si.resourceRow(a, SurfaceInstructions),
		si.resourceRow(a, SurfaceSkills),
		si.memoryRow(a),
		si.historyRow(a),
		si.servicesRow(a),
		si.outsideRow(a),
	}
}

// isSkill reports a resource of a skill: a SKILL.md or a file under a
// skills folder (graph.AddSkills).
func isSkill(p string) bool {
	q := strings.ToLower(strings.ReplaceAll(p, `\`, "/"))
	return path.Base(q) == "skill.md" || strings.Contains(q, "/skills/")
}

// own are the agent's resources of the surface: those that configure it.
func (si surfaceInputs) own(a OverviewAgent, surface string) []graph.Node {
	var out []graph.Node
	for _, n := range si.oi.in.Graph.Nodes {
		if n.Kind != graph.KindResource || n.Configures != a.AgentID {
			continue
		}
		var ok bool
		switch surface {
		case SurfaceInstructions:
			ok = n.Type == graph.ResourceAgentInstructions && !isSkill(n.Path)
		case SurfaceSkills:
			ok = (n.Type == graph.ResourceAgentInstructions || n.Type == graph.ResourceAgentExecutable) && isSkill(n.Path)
		case SurfaceMemory:
			ok = n.Type == graph.ResourceAgentMemory
		case SurfaceHistory:
			ok = n.Type == graph.ResourceAgentHistory
		}
		if ok {
			out = append(out, n)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// resourceRow is a surface made of files the agent loads when it starts or
// when it needs them: its instructions and its skills (absentRow without
// any on disk).
func (si surfaceInputs) resourceRow(a OverviewAgent, surface string) ContextSurface {
	res := si.own(a, surface)
	if len(res) == 0 {
		return absentRow(a, surface)
	}
	row := ContextSurface{Surface: surface, Reads: ReadsYes, FindingIDs: []string{}}
	row.Writers, row.FindingIDs = si.writersOf(a, res, nil)
	return row
}

// memoryRow is the agent's own memory and the memory servers it shares with
// other agents (mcp_shared_memory).
func (si surfaceInputs) memoryRow(a OverviewAgent) ContextSurface {
	res := si.own(a, SurfaceMemory)
	var shared []Finding
	for _, f := range si.oi.findings {
		if f.Rule != RuleMCPSharedMemory {
			continue
		}
		for _, id := range FindingAgentIDs(f) {
			if id == a.AgentID {
				shared = append(shared, f)
			}
		}
	}
	if len(res) == 0 && len(shared) == 0 {
		return absentRow(a, SurfaceMemory)
	}
	row := ContextSurface{Surface: SurfaceMemory, Reads: ReadsYes}
	// Claude Code does not load an auto memory turned off in its settings.
	off := len(res) > 0 && len(shared) == 0
	for _, r := range res {
		off = off && r.AutoMemoryOff
	}
	if off {
		row.Reads = ReadsNo
	}
	var extra []string
	ids := []string{}
	for _, f := range shared {
		ids = append(ids, f.ID)
		for _, id := range FindingAgentIDs(f) {
			if id != a.AgentID {
				extra = append(extra, id)
			}
		}
	}
	row.Writers, row.FindingIDs = si.writersOf(a, res, extra)
	row.FindingIDs = sortedUnique(append(row.FindingIDs, ids...))
	return row
}

// historyRow is the past conversations the agent loads back: its own, and
// those of the agents it offers to continue.
func (si surfaceInputs) historyRow(a OverviewAgent) ContextSurface {
	reads, known := historyReads[a.Product]
	res := si.own(a, SurfaceHistory)
	var extra []string
	for _, product := range si.foreignHistoryOf(a.Product) {
		for _, n := range si.oi.in.Graph.Nodes {
			if n.Kind != graph.KindResource || n.Type != graph.ResourceAgentHistory {
				continue
			}
			if owner, ok := si.oi.nodes[n.Configures]; ok && owner.Platform == product {
				res = append(res, n)
				extra = append(extra, owner.ID)
			}
		}
	}
	if len(res) == 0 {
		return absentRow(a, SurfaceHistory)
	}
	if !known {
		reads = ReadsResume
	}
	row := ContextSurface{Surface: SurfaceHistory, Reads: reads}
	row.Writers, row.FindingIDs = si.writersOf(a, res, extra)
	return row
}

// foreignHistoryOf are the products whose history product continues; for
// Grok Build CLI, minus a vendor whose sessions cell its configuration turns
// off (the first layer read that sets it wins).
func (si surfaceInputs) foreignHistoryOf(product string) []string {
	list := foreignHistory[product]
	if product != knowledge.GrokBuildProduct {
		return list
	}
	vendor := map[string]string{knowledge.ClaudeCodeProduct: "claude", knowledge.CodexProduct: "codex"}
	var out []string
	for _, p := range list {
		on := true
		for _, l := range si.oi.in.Grok.Layers {
			if l.Status != platform.MCPSourceRead || l.Kind == platform.GrokLayerProject {
				continue
			}
			if v, set := l.Sessions[vendor[p]]; set {
				on = v
				break
			}
		}
		if on {
			out = append(out, p)
		}
	}
	return out
}

// writersOf is «Who can write it» for the resources res of agent a: the other
// agents with a write edge to one of them, plus the extra agents (the owners
// of another agent's history it continues, the agents a memory is shared
// with), and the findings those edges gave. «Only you» only when it is known
// that no other evaluated agent can write them.
func (si surfaceInputs) writersOf(a OverviewAgent, res []graph.Node, extra []string) ([]SurfaceWriter, []string) {
	ids := map[string]bool{}
	for _, r := range res {
		ids[r.ID] = true
	}
	agents := map[string]bool{}
	for _, id := range extra {
		agents[si.productAgent(id)] = true
	}
	edges := map[string]bool{}
	for _, e := range si.oi.in.Graph.Edges {
		if e.Type != graph.EdgeWritesConfigOf || !ids[e.To] {
			continue
		}
		from, ok := si.oi.nodes[e.From]
		if !ok || from.Platform == a.Product {
			continue
		}
		agents[si.productAgent(from.ID)] = true
		edges[e.ID] = true
	}
	delete(agents, "")
	delete(agents, a.AgentID)
	findings := []string{}
	for _, f := range si.oi.findings {
		for _, e := range f.Evidence.Edges {
			if edges[e] {
				findings = append(findings, f.ID)
				break
			}
		}
	}
	findings = sortedUnique(findings)
	if len(agents) > 0 {
		var out []SurfaceWriter
		for id := range agents {
			out = append(out, SurfaceWriter{Kind: WriterAgent, AgentID: id})
		}
		sort.Slice(out, func(i, j int) bool { return out[i].AgentID < out[j].AgentID })
		return out, findings
	}
	switch {
	case si.writersUnknown:
		return []SurfaceWriter{{Kind: WriterUnknown}}, findings
	case si.othersUnevaluated:
		return []SurfaceWriter{{Kind: WriterYouEvaluated}}, findings
	}
	return []SurfaceWriter{{Kind: WriterYou}}, findings
}

// productAgent is the id the report uses for the agent of node id: the AI
// client of its product when there is one (an extension and a client of
// one product are one agent).
func (si surfaceInputs) productAgent(id string) string {
	n, ok := si.oi.nodes[id]
	if !ok {
		return ""
	}
	if n.Type == graph.AgentAIClient {
		return n.ID
	}
	best := ""
	for _, m := range si.oi.nodes {
		if m.Kind == graph.KindAgent && m.Type == graph.AgentAIClient && m.Platform == n.Platform && (best == "" || m.ID < best) {
			best = m.ID
		}
	}
	if best == "" {
		return n.ID
	}
	return best
}

// mcpLoad is one MCP server the agent loads, with what RosmarOps knows of it.
type mcpLoad struct {
	server graph.Node
	reads  string // from the agent's disposition for the server's tools
}

// loads are the MCP servers the agent's nodes load, in force.
func (si surfaceInputs) loads(a OverviewAgent) []mcpLoad {
	var out []mcpLoad
	seen := map[string]bool{}
	for _, e := range si.oi.in.Graph.Edges {
		if !LoadsInForce(e) || seen[e.To] {
			continue
		}
		from, ok := si.oi.nodes[e.From]
		if !ok || from.Platform != a.Product || from.Kind != graph.KindAgent {
			continue
		}
		srv, ok := si.oi.nodes[e.To]
		if !ok || srv.Type != graph.AgentMCPServer {
			continue
		}
		seen[e.To] = true
		reads := ReadsUnknown
		switch mcpDisposition(si.oi.view(a.AgentID), srv.Name) {
		case MCPApprovalNobody, MCPApprovalAnotherModel:
			reads = ReadsYes
		case MCPApprovalPerson:
			reads = ReadsAsk
		case MCPApprovalDeny:
			reads = ReadsNo
		}
		out = append(out, mcpLoad{server: srv, reads: reads})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].server.ID < out[j].server.ID })
	return out
}

// servicesRow is the knowledge the agent reads from the services the MCP
// catalog knows: whoever can write in each can write what it reads. With no
// server loaded it reads none; with servers the catalog does not know, it
// cannot be known.
func (si surfaceInputs) servicesRow(a OverviewAgent) ContextSurface {
	row := ContextSurface{Surface: SurfaceServices, Reads: ReadsNo, Writers: []SurfaceWriter{}, FindingIDs: []string{}}
	loads := si.loads(a)
	unrecognised := false
	services := map[string]bool{}
	var reads []string
	for _, l := range loads {
		if l.server.ExternalAction == nil {
			unrecognised = true
			continue
		}
		services[l.server.ExternalAction.ID] = true
		reads = append(reads, l.reads)
	}
	for _, s := range a.Services {
		if s.FindingID != nil {
			row.FindingIDs = append(row.FindingIDs, *s.FindingID)
		}
	}
	row.FindingIDs = sortedUnique(row.FindingIDs)
	if len(services) == 0 {
		if unrecognised {
			return unknownRow(SurfaceServices)
		}
		return row
	}
	row.Reads = strongestReads(reads)
	for id := range services {
		row.Writers = append(row.Writers, SurfaceWriter{Kind: WriterService, Service: id})
	}
	sort.Slice(row.Writers, func(i, j int) bool { return row.Writers[i].Service < row.Writers[j].Service })
	return row
}

// outsideRow is web pages, searches and other outside text: the agent's own
// web tools and the MCP servers the catalog marks as bringing outside text.
// It is not a finding: reading the web is normal work for many agents.
func (si surfaceInputs) outsideRow(a OverviewAgent) ContextSurface {
	row := ContextSurface{Surface: SurfaceOutside, Writers: []SurfaceWriter{}, FindingIDs: []string{}}
	reads, factory, known := si.ownWebTools(a)
	unrecognised := false
	var mcp []string
	for _, l := range si.loads(a) {
		switch {
		case l.server.OutsideText != nil:
			mcp = append(mcp, l.reads)
		case l.server.ExternalAction == nil:
			unrecognised = true
		}
	}
	if m := strongestReads(mcp); len(mcp) > 0 && (!known || readsRank[m] > readsRank[reads]) {
		reads, factory, known = m, false, m != ReadsUnknown
	}
	if !known || reads == ReadsNo && unrecognised {
		return unknownRow(SurfaceOutside)
	}
	row.Reads, row.Factory = reads, factory
	if reads != ReadsNo {
		row.Writers = []SurfaceWriter{{Kind: WriterInternet}}
	}
	return row
}

// ownWebTools is how the agent's own web tools (web fetch, web search, its
// browser) read: from its network capabilities in force, the most open one
// deciding, and whether that is its factory setting. known is false when
// RosmarOps has no web tool for it (Claude Desktop, Grok Bot's declared
// answers aside, an agent it does not model).
func (si surfaceInputs) ownWebTools(a OverviewAgent) (reads string, factory, known bool) {
	v := si.oi.view(a.AgentID)
	if v == nil {
		return "", false, false
	}
	if a.Product == knowledge.CodexProduct {
		return codexWebSearch(si.oi.in.Codex)
	}
	best, decided := "", []graph.Node{}
	found := false
	for _, c := range v.inForce {
		if c.Type != graph.CapNetwork || !webTool(a.Product, c) {
			continue
		}
		if a.Product == knowledge.GrokBuildProduct && c.Approval != graph.ApprovalDeny &&
			(grokWebSearchDefault(c) && v.grokDenied(graph.CapNetwork, graph.GrokTargetWebSearch) ||
				!grokWebSearchDefault(c) && v.grokDenied(graph.CapNetwork, graph.GrokTargetWebFetch)) {
			continue
		}
		found = true
		r := map[string]string{graph.ApprovalAllow: ReadsYes, graph.ApprovalAsk: ReadsAsk, graph.ApprovalDeny: ReadsNo}[c.Approval]
		if r == "" {
			continue
		}
		switch {
		case readsRank[r] > readsRank[best]:
			best, decided = r, []graph.Node{c}
		case r == best:
			decided = append(decided, c)
		}
	}
	if !found {
		return "", false, false
	}
	if best == "" {
		return ReadsUnknown, false, true
	}
	factory = true
	for _, c := range decided {
		factory = factory && c.Basis == graph.BasisProductDefault
	}
	return best, factory, true
}

// webTool reports a network capability that is a tool bringing text in, not
// the network of the commands a sandbox runs: Claude Code's sandbox domains
// and its preapproved documentation domains (a short list of its maker's
// documentation sites) are left out, and so is Codex's sandbox network.
func webTool(product string, c graph.Node) bool {
	switch product {
	case knowledge.ClaudeCodeProduct:
		return !strings.HasPrefix(c.Rule, "sandbox.") && c.TargetScope != "preapproved_documentation_domains"
	case knowledge.CodexProduct:
		return strings.HasPrefix(c.Rule, "web_search")
	}
	return true
}

// codexWebSearch is Codex's web_search: «disabled» does not search;
// «cached» (the factory setting), «indexed» and «live» search without asking
// (openai/codex rust-v0.174.0, codex-rs/config/src/config_toml.rs:494-495).
// The first layer read that sets it, in precedence order, decides; a project
// layer counts only when it is in force.
func codexWebSearch(scan platform.CodexScan) (string, bool, bool) {
	for _, l := range scan.Layers {
		if l.Status != platform.MCPSourceRead || l.WebSearch == "" {
			continue
		}
		if l.Kind == platform.CodexLayerProject && !l.Trusted {
			continue
		}
		if l.WebSearch == "disabled" {
			return ReadsNo, false, true
		}
		return ReadsYes, false, true
	}
	return ReadsYes, true, true
}

// strongestReads is the most open of rs: yes over ask over resume over no;
// unknown only when every one is unknown.
func strongestReads(rs []string) string {
	best := ""
	for _, r := range rs {
		if readsRank[r] > readsRank[best] {
			best = r
		}
	}
	if best == "" {
		return ReadsUnknown
	}
	return best
}

func unknownRow(surface string) ContextSurface {
	return ContextSurface{
		Surface: surface, Reads: ReadsUnknown,
		Writers: []SurfaceWriter{{Kind: WriterUnknown}}, FindingIDs: []string{},
	}
}
