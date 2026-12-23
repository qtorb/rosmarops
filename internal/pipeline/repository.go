package pipeline

import (
	"path/filepath"
	"strings"

	"github.com/qtorb/rosmarops/internal/agentdirs"
	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/platform"
)

// Repository is the input of a repository review (`rosmarops repo`): what the
// readers found in one folder, read as the configuration somebody gets once
// they open that repository and trust it. Two things differ from a review of
// a computer, and both are done here, on the scans, so the builders and the
// rules stay the same for both:
//
//   - An agent's project file is enough for the agent to exist. On a
//     computer an agent exists when it is installed (its folder in the
//     person's home). A repository review has no home, so an agent exists
//     when the repository carries a settings file of its own for it.
//   - The folder counts as trusted. A project's allow rules, its MCP servers
//     and its hooks apply only in a folder the person trusted; nobody has
//     trusted anything yet, so the review answers what would be in force
//     once they do. The report says the trust was assumed.
//
// Hermes Agent keeps no settings file in a repository. Its own instruction
// file (.hermes.md or HERMES.md) is what shows the repository was prepared
// for it; AGENTS.md, CLAUDE.md and .cursorrules, which it also loads, belong
// to other agents and show nothing about Hermes.
func Repository(in Input, root string) Input {
	out := in
	key := graph.CanonicalPath(root)
	read := func(s platform.MCPSourceStatus) bool { return s == platform.MCPSourceRead }

	// Claude Code: the trust dialog accepted for this folder.
	out.Settings.Trust = append(append([]platform.ProjectTrust{}, in.Settings.Trust...),
		platform.ProjectTrust{Path: root, Accepted: true})

	// Cursor: its permissions, sandbox, CLI and hooks files.
	for _, f := range in.Cursor.Files {
		if f.Root != "" && read(f.Status) {
			out.Cursor.Exists = true
		}
	}
	out.Cursor.WorkspaceTrusted = append(append([]string{}, in.Cursor.WorkspaceTrusted...), root)

	// Codex: .codex/config.toml, in force as in a trusted project.
	out.Codex.Layers = append([]platform.CodexLayer{}, in.Codex.Layers...)
	for i, l := range out.Codex.Layers {
		if l.Kind != platform.CodexLayerProject || !read(l.Status) {
			continue
		}
		out.Codex.Exists = true
		out.Codex.Layers[i].Trusted, out.Codex.Layers[i].TrustLevel = true, "trusted"
	}

	// Grok Build: .grok/config.toml, its hooks and its sandbox file.
	out.Grok.Trusted = append(append([]string{}, in.Grok.Trusted...), key)
	out.Grok.Layers = append([]platform.GrokLayer{}, in.Grok.Layers...)
	for i, l := range out.Grok.Layers {
		if l.Root == "" || !read(l.Status) {
			continue
		}
		out.Grok.Exists = true
		out.Grok.Layers[i].Trusted = true
	}
	out.Grok.Hooks = append([]platform.GrokHookFile{}, in.Grok.Hooks...)
	for i, h := range out.Grok.Hooks {
		if h.Root == "" || !read(h.Status) {
			continue
		}
		out.Grok.Exists = true
		out.Grok.Hooks[i].Trusted = true
	}
	for _, s := range in.Grok.Sandboxes {
		if s.Root != "" && read(s.Status) {
			out.Grok.Exists = true
		}
	}

	// Gemini CLI: .gemini/settings.json, in a folder trusted by name.
	for _, l := range in.Gemini.Layers {
		if l.Kind == platform.GeminiLayerProject && read(l.Status) {
			out.Gemini.Present = true
		}
	}
	out.Gemini.TrustedFolders = map[string]string{}
	for p, v := range in.Gemini.TrustedFolders {
		out.Gemini.TrustedFolders[p] = v
	}
	out.Gemini.TrustedFolders[root] = "TRUST_FOLDER"

	// Cline: the hooks it runs from the repository.
	if len(in.Cline.Hooks) > 0 {
		out.Cline.Present = true
	}

	// Antigravity CLI: the repository's .agents/mcp_config.json, or a hook.
	for _, s := range in.MCP.Sources {
		if s.Platform == agentdirs.AntigravityCLI && read(s.Status) && inside(s.ConfigPath, root) {
			out.Antigravity.Present = true
		}
	}
	for _, h := range in.Antigravity.Hooks {
		if h.Root != "" {
			out.Antigravity.Present = true
		}
	}

	// Hermes Agent: its own instruction file. The agent is only known to be
	// there; it has no settings in the repository to read.
	out.MCP.Present = append([]platform.AgentPresence{}, in.MCP.Present...)
	for _, f := range in.Instructions.Files {
		name := filepath.Base(f.Path)
		if f.Product == agentdirs.Hermes && (name == ".hermes.md" || name == "HERMES.md") && inside(f.Path, root) {
			out.MCP.Present = append(out.MCP.Present, platform.AgentPresence{Platform: agentdirs.Hermes, ConfigDir: f.ConfigDir, Marker: f.Path})
		}
	}
	return out
}

// inside reports that path is root or below it.
func inside(path, root string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}
