package trust_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestStrixShannonReadOnlyTheirFiles proves, from the readers' source, that
// they name only the files they may read: Strix's bin/strix, cli-config.json,
// platform-auth.json and subscription-auth.json (this one only through its
// metadata), and Shannon's config.toml. Strix's mcp-servers.json and
// strix_runs/, and Shannon's configs/, workspaces/, a repository's .shannon
// folder and its plugin, never appear in them.
func TestStrixShannonReadOnlyTheirFiles(t *testing.T) {
	allowed := map[string]map[string]bool{
		"strix.go":   {"bin": true, "strix": true, "cli-config.json": true, "platform-auth.json": true, "subscription-auth.json": true, "api_token": true},
		"shannon.go": {"config.toml": true},
	}
	forbidden := []string{"mcp-servers", "strix_runs", "configs", "workspaces", "plugin", "session.json", ".playwright", "approval-history", "resume-mounts"}
	for name, ok := range allowed {
		src := filepath.Join("..", "..", "adapters", "windows", name)
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, src, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			lit, isLit := n.(*ast.BasicLit)
			if !isLit || lit.Kind != token.STRING {
				return true
			}
			v, err := strconv.Unquote(lit.Value)
			if err != nil {
				return true
			}
			for _, f := range forbidden {
				if strings.Contains(v, f) {
					t.Errorf("%s names %q", name, v)
				}
			}
			if strings.Contains(v, ".json") || strings.Contains(v, ".toml") {
				if !ok[v] {
					t.Errorf("%s names a file it may not read: %q", name, v)
				}
			}
			return true
		})
		// The account file read through its metadata only: statStrixFile
		// opens nothing.
		for _, decl := range file.Decls {
			fn, isFn := decl.(*ast.FuncDecl)
			if !isFn || fn.Name.Name != "statStrixFile" {
				continue
			}
			ast.Inspect(fn, func(n ast.Node) bool {
				if call, isCall := n.(*ast.CallExpr); isCall {
					var called string
					switch f := call.Fun.(type) {
					case *ast.SelectorExpr:
						called = f.Sel.Name
					case *ast.Ident:
						called = f.Name
					}
					switch called {
					case "Open", "OpenFile", "ReadFile", "readBounded", "ReadAll", "ReadDir":
						t.Errorf("statStrixFile calls %s", called)
					}
				}
				return true
			})
		}
	}
}
