package graph

import (
	"slices"
	"strings"

	"github.com/qtorb/rosmarops/internal/knowledge"
	"github.com/qtorb/rosmarops/internal/platform"
)

// isolatedBackends are Hermes Agent terminal backends that run its terminal,
// file and code tools inside an isolated environment, not on the computer
// (BV-111, contract §1; Hermes docs, user-guide/features/tools).
var isolatedBackends = map[string]bool{
	"docker": true, "ssh": true, "modal": true, "daytona": true, "vercel_sandbox": true,
}

// IsolatedBackend reports whether a terminal.backend value runs the tools off
// the computer.
func IsolatedBackend(b string) bool { return isolatedBackends[b] }

// HermesScopeIsolated marks a read/write/shell capability that runs inside an
// isolated backend: it does not reach the files of the computer (BV-111).
const HermesScopeIsolated = "isolated_backend"

// HermesScopeProtectedInstructions marks Hermes Agent's write tool as gated for
// instruction files (BV-198 §0): with security.protected_instruction_files on
// (true by default), writing AGENTS.md, CLAUDE.md, SOUL.md or .cursorrules
// always needs human approval, even under --yolo (NousResearch hermes
// tools/file_tools_write_guards.py @ 8acb7f6; config_defaults.py
// security.protected_instruction_files true). So those writes are not a
// without-asking finding against Hermes.
const HermesScopeProtectedInstructions = "protected_instructions"

// hermesProtectedBasenames are the instruction-file basenames Hermes Agent's
// write guard always gates behind human approval (file_tools_write_guards.py
// _PROTECTED_INSTRUCTION_BASENAMES @ 8acb7f6). Matched case-insensitively.
var hermesProtectedBasenames = map[string]bool{
	"agents.md": true, "claude.md": true, "soul.md": true, ".cursorrules": true,
}

// HermesProtectsInstruction reports whether path is an instruction file Hermes
// gates behind approval when protected_instruction_files is on.
func HermesProtectsInstruction(path string) bool {
	return hermesProtectedBasenames[strings.ToLower(baseName(path))]
}

// HermesDefaults builds the capability nodes of every Hermes Agent ai_client
// in nodes from its knowledge base and its config.yaml (BV-111): the
// product_default read/write/shell/network/invoke_mcp_tool capabilities — read,
// write and shell marked configured and scoped to the sandbox when the backend
// is isolated — and the permission_mode capability of approvals.mode (smart
// when absent). It is a pure function.
func HermesDefaults(nodes []Node, base knowledge.Base, scan platform.HermesScan) Fragment {
	byDir := map[string]platform.HermesConfig{}
	for _, c := range scan.Configs {
		byDir[canonicalPath(c.ConfigDir)] = c
	}
	b := newFragmentBuilder()
	for _, n := range nodes {
		if n.Kind != KindAgent || n.Type != AgentAIClient || n.Platform != base.Product {
			continue
		}
		cfg := byDir[canonicalPath(n.ConfigPath)]
		isolated := isolatedBackends[cfg.TerminalBackend]
		// security.protected_instruction_files (true by default, BV-198 §0):
		// Hermes's write tool gates AGENTS.md, CLAUDE.md, SOUL.md and
		// .cursorrules behind human approval, so those writes are not a
		// without-asking finding. An explicit false turns the gate off, so its
		// product-default write_protected_instructions capability is skipped.
		protectInstr := cfg.ProtectedInstructionFiles == nil || *cfg.ProtectedInstructionFiles
		for _, e := range base.Entries {
			if !e.IsCapability() {
				continue
			}
			if e.ID == "write_protected_instructions" && !protectInstr {
				continue
			}
			// With the web and browser toolsets both disabled, Hermes has no
			// web tool left: its network capability is skipped. The terminal
			// and MCP keep their own ways out.
			if e.Type == CapNetwork && HermesWebOff(cfg) {
				continue
			}
			basis, scope, rule := BasisProductDefault, e.TargetScope, ""
			if isolated && (e.Type == CapReadFiles || e.Type == CapWriteFiles || e.Type == CapExecuteShell) {
				// The tool runs in the sandbox: a configured scope that does not
				// reach the computer's files (contract §1).
				basis, scope, rule = BasisConfigured, HermesScopeIsolated, "terminal.backend: "+cfg.TerminalBackend
			}
			src := "kb:" + base.Product + "/" + e.ID + "@" + base.Version
			id := hermesCapID(n.ID, basis, e.Type, e.ID)
			b.node(Node{
				ID: id, Kind: KindCapability, Type: e.Type, Basis: basis, InForce: true,
				Approval: e.Approval, TargetScope: scope, Rule: rule, Source: src,
			})
			b.edge(Edge{ID: edgeID(EdgeHas, n.ID, id), Type: EdgeHas, From: n.ID, To: id, Source: src})
		}
		// permission_mode from approvals.mode (configured): smart when absent.
		mode := cfg.ApprovalMode
		if mode == "" {
			mode = "smart"
		}
		src := "hermes:approvals.mode"
		id := hermesCapID(n.ID, BasisConfigured, CapPermissionMode, "approvals_mode")
		b.node(Node{
			ID: id, Kind: KindCapability, Type: CapPermissionMode, Basis: BasisConfigured, InForce: true,
			Approval: ApprovalAllow, TargetScope: mode, Rule: "approvals.mode: " + mode, AppliesIn: "user", Source: src,
		})
		b.edge(Edge{ID: edgeID(EdgeHas, n.ID, id), Type: EdgeHas, From: n.ID, To: id, Source: src})
	}
	return b.fragment()
}

// HermesWebOff reports whether agent.disabled_toolsets removes both of
// Hermes's web toolsets: "web" (web_search, web_extract) and "browser"
// (NousResearch/hermes-agent v2026.9.24, toolsets.py:79 and :115-119;
// disabled toolsets are subtracted after enabling, model_tools.py:213-217).
func HermesWebOff(cfg platform.HermesConfig) bool {
	return slices.Contains(cfg.DisabledToolsets, "web") && slices.Contains(cfg.DisabledToolsets, "browser")
}

func hermesCapID(client, basis, typ, entry string) string {
	return "cap_" + keyHash(KindCapability, basis, client, typ, entry)
}

// hermesInference holds what one Hermes Agent client's edges are inferred
// from (BV-111). Hermes reads and writes any path with its tools (allow), so
// it reaches every credential and writes every agent resource — unless its
// terminal backend is isolated, which keeps the tools off the computer.
type hermesInference struct {
	client   Node
	readCap  *Node // read_files any_path, in force
	writeCap *Node // write_files any_path, in force
	// isolatedWrite is write_files with an isolated terminal backend, in
	// force: the file tools run in the sandbox, but the memory and
	// skill_manage tools still write on the computer (see ownWrites).
	isolatedWrite *Node
	protectInstr  bool // security.protected_instruction_files on (gates instruction writes)
}

func (p prepared) hermesInference(client Node) hermesInference {
	in := hermesInference{client: client}
	for i := range p.caps[client.ID] {
		c := p.caps[client.ID][i]
		if !c.InForce {
			continue
		}
		if c.Type == CapWriteFiles && c.Approval == ApprovalAsk && c.TargetScope == HermesScopeProtectedInstructions {
			in.protectInstr = true
			continue
		}
		if c.Type == CapWriteFiles && c.Approval == ApprovalAllow && c.TargetScope == HermesScopeIsolated {
			in.isolatedWrite = &p.caps[client.ID][i]
			continue
		}
		if c.Approval != ApprovalAllow || c.TargetScope != "any_path" {
			continue
		}
		switch c.Type {
		case CapReadFiles:
			in.readCap = &p.caps[client.ID][i]
		case CapWriteFiles:
			in.writeCap = &p.caps[client.ID][i]
		}
	}
	return in
}

// reaches is one reaches edge per credential Hermes can read, except its own
// account files (its read tool refuses its own credential stores and .env,
// contract §1): the whole computer is in scope.
func (in hermesInference) reaches(all []Node) []Edge {
	if in.readCap == nil {
		return nil
	}
	var out []Edge
	for _, cred := range all {
		if cred.Kind != KindCredential || in.owns(cred) {
			continue
		}
		out = append(out, in.edge(EdgeReaches, cred.ID, *in.readCap))
	}
	return out
}

// writes is one writes_config_of edge per agent resource with a file that
// Hermes can write, except its own config.yaml (its write tool blocks its own
// config, contract §1): its own instructions (SOUL.md) are kept.
func (in hermesInference) writes(all []Node) []Edge {
	if in.writeCap == nil {
		return in.ownWrites(all)
	}
	var out []Edge
	for _, res := range all {
		if res.Kind != KindResource || !isAgentResource(res.Type) {
			continue
		}
		if res.Type == ResourceAgentConfig && res.Configures == in.client.ID {
			continue // its own config.yaml is blocked
		}
		if _, ok := resourceFile(res.Path); !ok {
			continue
		}
		// With protected_instruction_files on, writing AGENTS.md, CLAUDE.md,
		// SOUL.md or .cursorrules needs human approval, so it is not a
		// without-asking write (BV-198 §0).
		if in.protectInstr && res.Type == ResourceAgentInstructions && HermesProtectsInstruction(res.Path) {
			continue
		}
		out = append(out, in.edge(EdgeWritesConfigOf, res.ID, *in.writeCap))
	}
	return out
}

// HermesWritesOnHost reports that res is written by Hermes Agent's memory or
// skill_manage tool for client: its own memory, or a SKILL.md or script of a
// skill in its own skills folder. Those two tools write on the computer
// whatever the terminal backend: the memory folder is
// get_hermes_home()/"memories" (tools/memory_tool.py:38-40) and skill_manage
// writes with mkdir_under_hermes_home and atomic_write_text on the
// computer's paths (tools/skill_manager_tool.py:421-423), and neither tool
// reads terminal.backend (NousResearch hermes-agent @ 02afb74). The lab
// confirmed it with the docker backend (rosmarops-lab, Hermes H1, run
// 45812326416).
func HermesWritesOnHost(client, res Node) bool {
	if res.Kind != KindResource || res.Configures != client.ID {
		return false
	}
	file, ok := resourceFile(res.Path)
	if !ok {
		return false
	}
	switch res.Type {
	case ResourceAgentMemory:
		return true
	case ResourceAgentInstructions, ResourceAgentExecutable:
		return within(strings.TrimRight(client.ConfigPath, `/\`)+"/skills", file)
	}
	return false
}

// ownWrites, with an isolated terminal backend, is one writes_config_of edge
// per resource the memory and skill_manage tools write (HermesWritesOnHost).
// Every other write stays in the sandbox, so it has no edge.
func (in hermesInference) ownWrites(all []Node) []Edge {
	if in.isolatedWrite == nil {
		return nil
	}
	var out []Edge
	for _, res := range all {
		if HermesWritesOnHost(in.client, res) {
			out = append(out, in.edge(EdgeWritesConfigOf, res.ID, *in.isolatedWrite))
		}
	}
	return out
}

// owns reports that a credential is Hermes's own account file (under its
// configuration folder): its read tool refuses those.
func (in hermesInference) owns(cred Node) bool {
	files := credentialFiles(cred)
	if len(files) == 0 {
		return false
	}
	for _, f := range files {
		if !within(in.client.ConfigPath, f) {
			return false
		}
	}
	return true
}

func (in hermesInference) edge(typ, to string, cap Node) Edge {
	e := Edge{
		ID:          "edge_" + typ + "_" + keyHash(typ, in.client.ID, to, cap.ID),
		Type:        typ,
		From:        in.client.ID,
		To:          to,
		Source:      cap.Source,
		Certainty:   CertaintyInferred,
		DerivedFrom: []string{in.client.ID, cap.ID, to},
		Assumptions: baseAssumptions(),
	}
	if typ == EdgeReaches {
		e.Via = cap.ID
	}
	return e
}
