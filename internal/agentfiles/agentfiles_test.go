package agentfiles

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

func TestMatch(t *testing.T) {
	yes := []string{
		"CLAUDE.md", ".claude/CLAUDE.md", ".claude/rules/a/b.md", ".mcp.json",
		"AGENTS.md", "pkg/sub/AGENTS.md", ".agents/skills/x/SKILL.md", ".cursorrules",
		".cursor/rules/x.mdc", ".cursor/hooks.json", ".codex/config.toml", ".grok/hooks/h.sh",
		".vscode/settings.json", ".github/skills/s/SKILL.md", "HERMES.md", ".continue/mcpServers/a.yaml",
	}
	no := []string{
		"README.md", ".github/workflows/ci.yml", "package.json", ".claude/commands/x.md",
		"sub/CLAUDE.md", "XAGENTS.md", ".claude/rules", ".cursor/other.json", ".vscode/launch.json",
		"agents.md", ".gemini/other.json",
	}
	for _, p := range yes {
		if !Match(p) {
			t.Errorf("%s: not matched", p)
		}
	}
	for _, p := range no {
		if Match(p) {
			t.Errorf("%s: matched", p)
		}
	}
}

// outsideList are the paths an adapter reads inside a project that are not
// agent settings or instruction files of the signed list: memory, scheduled
// tasks, a Python environment, Cursor's trust marker, Paperclip's company
// file, and the go.mod and .env of a clone of ARTEX (which every project
// may have for its own reasons). They do not count for the team-repository
// check.
var outsideList = map[string]bool{
	".github/copilot-memories.jsonl": true,
	".claude/scheduled_tasks.json":   true,
	"memory-bank":                    true,
	".venv/Lib/site-packages":        true,
	"venv/Lib/site-packages":         true,
	".cursor/.workspace-trusted":     true,
	".paperclip.yaml":                true,
	"go.mod":                         true,
	".env":                           true,
}

// TestAdaptersReadOnlyListedFiles: every project path the adapters build as
// filepath.Join(<project root>, "literal", ...), directly or through a
// variable holding such a join, is in Patterns (a file, or a folder whose
// files are) or in outsideList. A new per-project read fails here until the
// list says whether it counts.
func TestAdaptersReadOnlyListedFiles(t *testing.T) {
	files, _ := filepath.Glob("../../adapters/windows/*.go")
	files = append(files, "../skills/skills.go")
	var found []string
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		found = append(found, projectJoins(t, f)...)
	}
	if len(found) < 30 {
		t.Fatalf("only %d project paths found: the scan no longer sees the adapters", len(found))
	}
	sort.Strings(found)
	for i, p := range found {
		// A folder joined only to build the paths below it (Cursor's
		// workspace folder) is not itself read.
		if i+1 < len(found) && strings.HasPrefix(found[i+1], p+"/") {
			continue
		}
		if outsideList[p] {
			continue
		}
		if !Match(p) && !Match(p+"/x") {
			t.Errorf("%s: an adapter reads it inside a project, but it is neither in Patterns nor in outsideList", p)
		}
	}
}

// projectRoots are the names the adapters give a project's root.
var projectRoots = map[string]bool{"root": true, "r": true, "repo": true}

// projectJoins are the repository-relative paths of the file's
// filepath.Join calls on a project root.
func projectJoins(t *testing.T, file string) []string {
	t.Helper()
	fset := token.NewFileSet()
	af, err := parser.ParseFile(fset, file, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, d := range af.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		alias := map[string]string{} // variable → its project-relative path
		join := func(call *ast.CallExpr) (string, bool) {
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "Join" || len(call.Args) < 2 {
				return "", false
			}
			if x, ok := sel.X.(*ast.Ident); !ok || x.Name != "filepath" {
				return "", false
			}
			first, ok := call.Args[0].(*ast.Ident)
			if !ok {
				return "", false
			}
			var parts []string
			switch {
			case projectRoots[first.Name]:
			case alias[first.Name] != "":
				parts = append(parts, alias[first.Name])
			default:
				return "", false
			}
			for _, a := range call.Args[1:] {
				lit, ok := a.(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					return "", false
				}
				s, _ := strconv.Unquote(lit.Value)
				parts = append(parts, s)
			}
			return strings.Join(parts, "/"), true
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.AssignStmt:
				if len(n.Lhs) == 1 && len(n.Rhs) == 1 {
					if id, ok := n.Lhs[0].(*ast.Ident); ok {
						if call, ok := n.Rhs[0].(*ast.CallExpr); ok {
							if p, ok := join(call); ok {
								alias[id.Name] = p
							}
						}
					}
				}
			case *ast.CallExpr:
				if p, ok := join(n); ok {
					out = append(out, p)
				}
			}
			return true
		})
	}
	return out
}
