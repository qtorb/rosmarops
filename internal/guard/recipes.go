package guard

import (
	"errors"
	"path/filepath"
	"runtime"
	"strings"
	"unicode"

	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/rules"
	"github.com/qtorb/rosmarops/internal/untrusted"
)

// ErrNoFix is a finding with no fix recipe, or whose recipe does not match
// what the code fixes (a report edited by hand, another file).
var ErrNoFix = errors.New("guard: no fix recipe for this finding")

// Recipes are the only fixes Guard applies, by stable code. Each new recipe
// needs the owner's sign-off.
var Recipes = []string{
	rules.ActionAskEditRule,
	rules.ActionAskReadRule,
	rules.ActionBlockReadsOutside,
	rules.ActionManualDefaultMode,
	rules.ActionSandboxReadBoundary,
	rules.ActionCodexWorkspaceSandbox,
}

// tomlChange is the change of a recipe that writes a TOML file: Codex's
// sandbox_mode, from danger-full-access back to workspace-write. Only that
// one value is ever replaced, so the fix never widens a narrower setting.
func tomlChange(recipe string) (Change, bool) {
	if recipe == rules.ActionCodexWorkspaceSandbox {
		return Change{Key: rules.CodexSandboxKey, Value: rules.CodexSandboxWorkspace, From: rules.CodexSandboxDanger}, true
	}
	return Change{}, false
}

// IsRecipe reports whether an action code is a fix recipe.
func IsRecipe(code string) bool {
	for _, r := range Recipes {
		if r == code {
			return true
		}
	}
	return false
}

// Plan is one fix of one finding: the recipe, the file and the change.
type Plan struct {
	FindingID string
	Recipe    string
	Agent     string // the agent's name, as the report shows it
	Home      string
	Path      string // the settings file
	Change    Change
	// Targets are the files an ask rule names, as the person reads them
	// (with ~ for the home folder): the {target} of the recipe's text.
	Targets []string
}

// Env reads an environment variable.
type Env func(string) string

// PlanFor is the fix of finding f, from its recipe action. The file, the key
// and the value come from the code, not from the report: the report only
// chooses which recipe and, for an ask rule, which files. The file must be
// the agent's own user settings file in this home folder.
func PlanFor(f rules.Finding, home string, env Env) (Plan, error) {
	var recipes []rules.Action
	for _, a := range f.Actions {
		if IsRecipe(a.Code) {
			recipes = append(recipes, a)
		}
	}
	if len(recipes) == 0 || home == "" {
		return Plan{}, ErrNoFix
	}
	g := f
	g.Actions = recipes
	a, _ := rules.BestAction(g, []rules.Finding{g})
	want := userFile(a.Code, home, env)
	if want == "" || graph.CanonicalPath(a.File) != graph.CanonicalPath(want) {
		return Plan{}, ErrNoFix
	}
	p := Plan{FindingID: f.ID, Recipe: a.Code, Agent: f.Params.Agent, Home: home, Path: want}
	switch a.Code {
	case rules.ActionAskEditRule, rules.ActionAskReadRule:
		tool := "Edit"
		if a.Code == rules.ActionAskReadRule {
			tool = "Read"
		}
		if len(a.Rules) == 0 {
			return Plan{}, ErrNoFix
		}
		for _, r := range a.Rules {
			path, ok := rulePath(r, tool)
			if !ok {
				return Plan{}, ErrNoFix
			}
			p.Targets = append(p.Targets, displayPath(path, home))
		}
		p.Change = Change{Key: "permissions.ask", Rules: append([]string(nil), a.Rules...)}
	case rules.ActionBlockReadsOutside:
		p.Change = Change{Key: "permissions.blockReadsOutsideWorkingDirectories", Value: true}
	case rules.ActionManualDefaultMode:
		p.Change = Change{Key: "permissions.defaultMode", Value: "default"}
	case rules.ActionSandboxReadBoundary:
		p.Change = Change{Key: "readBoundary", Value: "workspace"}
	case rules.ActionCodexWorkspaceSandbox:
		// The review offers the action in words in more cases than the
		// recipe covers; it names the key only when Codex's own user file is
		// what sets danger-full-access.
		if a.Key != rules.CodexSandboxKey {
			return Plan{}, ErrNoFix
		}
		p.Change, _ = tomlChange(a.Code)
	}
	return p, nil
}

// OfferFor is PlanFor for the places that offer a fix with one click: the
// findings window, `rosmarops fix`, the report and the space package. It
// refuses a fix that is already in the file: every rule the recipe would add
// is there, or the key already holds its value. The notice can stay after a
// fix (another way to the same thing is still open), and offering the same
// change again would tell the person, at every review, that there is
// something left to fix with one click when there is not. A file Guard
// cannot read is still offered: the window says why it cannot change it.
// What tells a finished fix apart (the log, Undo, the findings that went
// away) keeps using PlanFor. It only reads.
func OfferFor(f rules.Finding, home string, env Env) (Plan, error) {
	p, err := PlanFor(f, home, env)
	if err != nil {
		return Plan{}, err
	}
	if pp, err := Prepare(p); err == nil && pp.none {
		return Plan{}, ErrNoFix
	}
	return p, nil
}

// userFile is the one file a recipe writes: Claude Code's user settings
// (in CLAUDE_CONFIG_DIR, or ~/.claude), or Grok Build's (ex Cursor) user
// sandbox settings, ~/.cursor/sandbox.json, or Codex's user settings
// (config.toml in CODEX_HOME, or ~/.codex). Never a project's file.
func userFile(code, home string, env Env) string {
	switch code {
	case rules.ActionAskEditRule, rules.ActionAskReadRule, rules.ActionBlockReadsOutside, rules.ActionManualDefaultMode:
		dir := filepath.Join(home, ".claude")
		if env != nil {
			if d := env("CLAUDE_CONFIG_DIR"); d != "" {
				dir = d
			}
		}
		return filepath.Join(dir, "settings.json")
	case rules.ActionSandboxReadBoundary:
		return filepath.Join(home, ".cursor", "sandbox.json")
	case rules.ActionCodexWorkspaceSandbox:
		dir := filepath.Join(home, ".codex")
		if env != nil {
			if d := env("CODEX_HOME"); d != "" {
				dir = d
			}
		}
		return filepath.Join(dir, "config.toml")
	}
	return ""
}

// rulePath is the path of an ask rule "Tool(//path)" written by the review,
// as the rule names it ("/c/Users/..." for a Windows drive). ok is false
// for anything else.
func rulePath(rule, tool string) (string, bool) {
	inner, ok := strings.CutPrefix(rule, tool+"(//")
	if !ok || !strings.HasSuffix(inner, ")") {
		return "", false
	}
	p := "/" + strings.TrimSuffix(inner, ")")
	if untrusted.PlainText(p) != p || strings.ContainsAny(p, "*?[]") {
		return "", false
	}
	return p, true
}

// displayPath is a rule's path as the person reads it: back to the drive
// form on Windows, with ~ for the home folder.
func displayPath(p, home string) string {
	if runtime.GOOS == "windows" && len(p) >= 3 && p[0] == '/' && p[2] == '/' && unicode.IsLetter(rune(p[1])) {
		p = strings.ToUpper(p[1:2]) + ":" + strings.ReplaceAll(p[2:], "/", `\`)
	}
	h := strings.TrimRight(graph.CanonicalPath(home), "/")
	if strings.HasPrefix(graph.CanonicalPath(p), h+"/") {
		return "~" + p[len(h):]
	}
	return p
}

// DisplayFile is a settings file's path as the person reads it, with ~ for
// the home folder.
func DisplayFile(path, home string) string { return displayPath(path, home) }
