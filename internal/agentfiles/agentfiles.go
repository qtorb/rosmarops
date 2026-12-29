// Package agentfiles is the one list of agent settings and instruction files
// a repository can carry: the paths the agent adapters read inside a project,
// written as git paths relative to the repository root. The team-repository
// check uses it to decide which tracked files count; a test keeps it in step
// with the adapters.
package agentfiles

import "strings"

// Patterns are git paths relative to the repository root, with "/" as the
// separator and git's case. Three forms:
//   - "dir/**": any file below dir;
//   - "**/NAME": a file called NAME at any depth, the root included;
//   - anything else: that exact path.
//
// Not listed, on purpose: .github/workflows, package.json, git hooks (they
// are not in the repository) and .claude/commands, which no adapter reads.
var Patterns = []string{
	// Claude Code
	"CLAUDE.md",
	".claude/CLAUDE.md",
	"CLAUDE.local.md",
	".claude/rules/**",
	".claude/settings.json",
	".claude/settings.local.json",
	".claude/agents/**",
	".claude/skills/**",
	".mcp.json",
	// Read by several agents
	"**/AGENTS.md",
	"GEMINI.md",
	".agents/**",
	// Cursor and Grok Build
	".cursorrules",
	".cursor/rules/**",
	".cursor/mcp.json",
	".cursor/skills/**",
	".cursor/permissions.json",
	".cursor/sandbox.json",
	".cursor/cli.json",
	// Muse Code
	".muse/hooks.json",
	".cursor/hooks.json",
	// Others
	".gemini/settings.json",
	".codex/**",
	".grok/**",
	".clinerules/**",
	".cline/**",
	".continue/mcpServers/**",
	".vscode/settings.json",
	".vscode/mcp.json",
	".github/skills/**",
	".agent/skills/**",
	".hermes/skills/**",
	// Hermes's instruction candidates (AGENTS.md, CLAUDE.md and
	// .cursorrules are above)
	".hermes.md",
	"HERMES.md",
}

// Match reports whether rel, a git path relative to the repository root,
// is an agent file.
func Match(rel string) bool {
	rel = strings.TrimPrefix(rel, "./")
	for _, p := range Patterns {
		if matchOne(p, rel) {
			return true
		}
	}
	return false
}

func matchOne(p, rel string) bool {
	switch {
	case strings.HasSuffix(p, "/**"):
		dir := strings.TrimSuffix(p, "**")
		return strings.HasPrefix(rel, dir) && len(rel) > len(dir)
	case strings.HasPrefix(p, "**/"):
		name := strings.TrimPrefix(p, "**/")
		return rel == name || strings.HasSuffix(rel, "/"+name)
	}
	return rel == p
}
