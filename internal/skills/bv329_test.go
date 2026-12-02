package skills_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/qtorb/rosmarops/internal/skills"
)

// Antigravity CLI discovers user-global skills in ~/.agents/skills since
// v1.5.16 (changelog of 24-11-2026: «Added discovery of user-global skills in
// ~/.agents/skills»). A skill there, with a script, is one of its
// instructions and executables, as it already was for Cursor, Codex,
// Copilot, Gemini CLI and Cline: the same shared folder, one entry per
// agent. A skill in its own ~/.gemini/antigravity-cli/skills stays its
// alone.
func TestDiscover_AntigravityCLIReadsUserAgentsSkills(t *testing.T) {
	tmp := t.TempDir()
	home := filepath.Join(tmp, "home")
	write(t, filepath.Join(home, ".agents", "skills", "shared", "SKILL.md"), 1)
	write(t, filepath.Join(home, ".agents", "skills", "shared", "scripts", "run.sh"), 1)
	write(t, filepath.Join(home, ".gemini", "antigravity-cli", "skills", "own", "SKILL.md"), 1)
	scan := skills.Discover(context.Background(), home, envOf(nil), nil)
	equal(t, "instructions", listed(tmp, scan.Instructions), []string{
		"antigravity-cli home/.agents/skills/shared/SKILL.md",
		"antigravity-cli home/.gemini/antigravity-cli/skills/own/SKILL.md",
		"cline home/.agents/skills/shared/SKILL.md",
		"codex home/.agents/skills/shared/SKILL.md",
		"cursor home/.agents/skills/shared/SKILL.md",
		"gemini-cli home/.agents/skills/shared/SKILL.md",
		"github-copilot home/.agents/skills/shared/SKILL.md",
	})
	equal(t, "executables", listed(tmp, scan.Executables), []string{
		"antigravity-cli home/.agents/skills/shared/scripts/run.sh",
		"cline home/.agents/skills/shared/scripts/run.sh",
		"codex home/.agents/skills/shared/scripts/run.sh",
		"cursor home/.agents/skills/shared/scripts/run.sh",
		"gemini-cli home/.agents/skills/shared/scripts/run.sh",
		"github-copilot home/.agents/skills/shared/scripts/run.sh",
	})
	equal(t, "failed", failures(tmp, scan.Failed), nil)
}
