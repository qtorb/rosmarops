package rules

import (
	"path/filepath"
	"sort"
	"strings"

	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/knowledge"
)

// RuleHomeFolderTrusted: an agent has the person's home, Downloads or
// Desktop folder on its list of trusted folders. A session opened there
// reaches everything inside it and loads any instruction file it finds
// there, a downloaded one included. RosmarOps only reads the agent's list,
// never the folder, so it cannot know what the folder holds: the finding is
// yellow and weighs 0 (shown, not counted; no index version changes).
//
// Only the folder itself counts: a project folder inside it does not. The
// lists read are the ones the review already reads: Claude Code's
// ~/.claude.json projects accepted in the trust dialog and its
// additionalDirectories in force, Gemini CLI's trustedFolders.json, Grok
// Build's trusted_folders.toml and Codex's [projects] trust_level.
const RuleHomeFolderTrusted = "home_folder_trusted"

// homeTrust is one trusted folder of one agent: the agent's ai_client id,
// the folder as the list writes it, and the file the list was read from.
type homeTrust struct {
	agent, folder, file string
}

// homeFolderFindings are the home_folder_trusted findings, one per agent
// and folder, sorted by id.
func homeFolderFindings(in Input) []Finding {
	f := in.KnownFolders
	if f.Home == "" {
		return nil
	}
	nodes := map[string]graph.Node{}
	for _, n := range in.Graph.Nodes {
		nodes[n.ID] = n
	}
	type key struct{ agent, code string }
	locs := map[key][]string{}
	for _, t := range homeTrusts(in) {
		code, ok := f.Match(t.folder)
		if !ok {
			continue
		}
		if _, ok := nodes[t.agent]; !ok {
			continue
		}
		k := key{t.agent, code}
		locs[k] = append(locs[k], t.file)
	}
	var out []Finding
	for k, l := range locs {
		node := nodes[k.agent]
		l = sortedUnique(l)
		fd := Finding{
			ID: findingID(RuleHomeFolderTrusted, node.ID, k.code), Rule: RuleHomeFolderTrusted, RuleVersion: RuleVersion,
			Severity: SeverityYellow, Params: Params{Agent: node.Name, Scope: k.code, Count: 1, Apps: appsInside(in, k.code)},
			Evidence: Evidence{
				Nodes: []string{node.ID}, Edges: []string{}, Locations: l, Assumptions: []string{},
			},
			Group: group(in, l), Actions: []Action{},
		}
		fd.Confidence = confidence(fd.Evidence.Assumptions)
		out = append(out, fd)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// appsInside are the codes of the personal-data apps whose folder is inside
// the person's folder code, each once, in the list's order.
func appsInside(in Input, code string) []string {
	var out []string
	seen := map[string]bool{}
	for _, a := range in.PersonalApps {
		if a.App == "" || seen[a.App] || !in.KnownFolders.Inside(code, a.Path) {
			continue
		}
		seen[a.App] = true
		out = append(out, a.App)
	}
	return out
}

// homeTrusts are every trusted folder of every agent read, before matching
// them against the person's folders.
func homeTrusts(in Input) []homeTrust {
	var out []homeTrust

	// Claude Code: the projects accepted in the trust dialog, and the
	// additionalDirectories in force.
	if s := in.ClaudeSettings; s != nil {
		if agent := claudeCodeClient(in); agent != "" && in.Home != "" {
			file := filepath.Join(in.Home, ".claude.json")
			for _, t := range s.Trust {
				if t.Accepted {
					out = append(out, homeTrust{agent, t.Path, file})
				}
			}
		}
	}
	has := map[string]string{} // capability id → its agent
	for _, e := range in.Graph.Edges {
		if e.Type == graph.EdgeHas {
			has[e.To] = e.From
		}
	}
	for _, c := range in.Graph.Nodes {
		if c.Kind != graph.KindCapability || !c.InForce {
			continue
		}
		dir, ok := graph.AdditionalDirectory(c, in.Home)
		if !ok || has[c.ID] == "" {
			continue
		}
		file, _, _ := strings.Cut(c.Source, "#")
		out = append(out, homeTrust{has[c.ID], dir, file})
	}

	// Gemini CLI: each entry's effective folder, when the entry that
	// decides that folder trusts it. With folder trust switched off every
	// folder is trusted, which is a different situation this rule does not
	// report.
	if g := in.Gemini; g.Present && g.FolderTrustEnabled {
		agent := graph.ClientID(knowledge.GeminiCLIProduct, g.ConfigDir)
		file := filepath.Join(g.ConfigDir, "trustedFolders.json")
		for p, level := range g.TrustedFolders {
			eff := graph.GeminiEffectiveFolder(p, level)
			if graph.GeminiTrusted(g, eff) {
				if e, _ := graph.GeminiTrustEntry(g, eff); e == eff {
					out = append(out, homeTrust{agent, eff, file})
				}
			}
		}
	}

	// Grok Build: trusted_folders.toml, unless folder trust is off.
	if g := in.Grok; g.Exists && !g.FolderTrustOff {
		agent := graph.ClientID(knowledge.GrokBuildProduct, g.ConfigDir)
		file := filepath.Join(g.ConfigDir, "trusted_folders.toml")
		for _, p := range g.Trusted {
			out = append(out, homeTrust{agent, p, file})
		}
	}

	// Codex: [projects."<path>"] trust_level = "trusted" in the user layer.
	if c := in.Codex; c.Exists {
		agent := graph.ClientID(knowledge.CodexProduct, c.ConfigDir)
		for _, l := range c.Layers {
			for p, level := range l.Projects {
				if level == "trusted" {
					out = append(out, homeTrust{agent, p, l.Path})
				}
			}
		}
	}
	return out
}

// claudeCodeClient is the id of Claude Code's ai_client node: the one of
// its configuration folder, else the only Claude Code agent of the graph.
func claudeCodeClient(in Input) string {
	if s := in.ClaudeSettings; s != nil {
		for _, f := range s.Files {
			if f.ConfigDir != "" {
				return graph.ClientID(knowledge.ClaudeCodeProduct, f.ConfigDir)
			}
		}
	}
	id := ""
	for _, n := range in.Graph.Nodes {
		if n.Kind == graph.KindAgent && n.Type == graph.AgentAIClient && n.Platform == knowledge.ClaudeCodeProduct {
			if id != "" {
				return ""
			}
			id = n.ID
		}
	}
	return id
}
