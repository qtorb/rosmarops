package windows_test

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	windows "github.com/qtorb/rosmarops/adapters/windows"
	"github.com/qtorb/rosmarops/internal/graph"
)

// sourceLabelExprs are the distinct expressions this package's code gives
// as the client label of an MCP source (the client field of a sourceSpec),
// as written: "claude-code", agentdirs.Continue... The parameter of specFor,
// which only passes a caller's label on, is left out.
func sourceLabelExprs(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	seen := map[string]bool{}
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			lit, ok := n.(*ast.CompositeLit)
			if !ok {
				return true
			}
			if id, ok := lit.Type.(*ast.Ident); !ok || id.Name != "sourceSpec" {
				return true
			}
			for _, e := range lit.Elts {
				kv, ok := e.(*ast.KeyValueExpr)
				if !ok {
					continue
				}
				if k, ok := kv.Key.(*ast.Ident); !ok || k.Name != "client" {
					continue
				}
				switch v := kv.Value.(type) {
				case *ast.BasicLit:
					seen[v.Value] = true
				case *ast.SelectorExpr:
					seen[v.X.(*ast.Ident).Name+"."+v.Sel.Name] = true
				}
			}
			return true
		})
	}
	var out []string
	for e := range seen {
		out = append(out, e)
	}
	sort.Strings(out)
	return out
}

// Every client label the Windows scanner can give an MCP source has a name
// of its own in the graph's display names: the start window's progress line
// shows these names, and a label without one would be shown as it is
// («claude-code-project»). Every agent whose sources the scanner reads is
// made present, so the scan gives every label the code can write; the count
// of distinct labels written in the code keeps the two in step.
func TestEveryWindowsSourceLabelHasADisplayName(t *testing.T) {
	e := newNewAgentsEnv(t)
	writeFile(t, filepath.Join(e.appData, "Claude", "claude_desktop_config.json"), `{"mcpServers": {}}`)
	writeFile(t, filepath.Join(e.home, ".gemini", "config", "mcp_config.json"), `{"mcpServers": {}}`)
	if err := os.MkdirAll(filepath.Join(e.home, ".continue"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CONTINUE_GLOBAL_DIR", "")

	scan, err := windows.New().ListMCPServers(context.Background(), []string{e.repo})
	if err != nil {
		t.Fatal(err)
	}
	labels := map[string]bool{}
	for _, s := range scan.Sources {
		labels[s.Platform] = true
	}
	exprs := sourceLabelExprs(t)
	if len(labels) != len(exprs) {
		t.Fatalf("the scan gave %d labels %v, the code writes %d: %v", len(labels), labels, len(exprs), exprs)
	}
	for l := range labels {
		if name := graph.ClientDisplayName(l); name == l || name == "" {
			t.Errorf("label %q has no display name (shown as %q)", l, name)
		}
	}
}
