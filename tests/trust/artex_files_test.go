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

// TestArtexReaderOpensOnlyGoModAndEnv proves, from the reader's source, that
// it names two files and no other: go.mod and .env at the root of a clone.
// ARTEX's keys folder, its config.json, its data and skills folders and its
// compose file are never named, and the reader lists no folder.
func TestArtexReaderOpensOnlyGoModAndEnv(t *testing.T) {
	src := filepath.Join("..", "..", "adapters", "windows", "artex.go")
	file, err := parser.ParseFile(token.NewFileSet(), src, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	named := map[string]bool{}
	ast.Inspect(file, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.BasicLit:
			if x.Kind != token.STRING {
				return true
			}
			v, err := strconv.Unquote(x.Value)
			if err != nil {
				return true
			}
			for _, f := range []string{"keys", "config.json", "data", "skills", "compose", ".yml", ".yaml", ".pem", ".db", ".sqlite", "postgres"} {
				if strings.Contains(strings.ToLower(v), f) {
					t.Errorf("the reader names %q", v)
				}
			}
			if v == "go.mod" || v == ".env" {
				named[v] = true
			}
		case *ast.CallExpr:
			var called string
			switch f := x.Fun.(type) {
			case *ast.SelectorExpr:
				called = f.Sel.Name
			case *ast.Ident:
				called = f.Name
			}
			switch called {
			case "ReadDir", "WalkDir", "Walk", "Glob", "Open", "OpenFile", "ReadFile", "Readdir", "Readdirnames":
				t.Errorf("the reader calls %s: it may only read its two files, bounded", called)
			}
			if called == "Join" {
				// Every path it builds is the clone's root and one of the two names.
				if len(x.Args) != 2 {
					t.Errorf("a path of %d parts", len(x.Args))
					return true
				}
				lit, ok := x.Args[1].(*ast.BasicLit)
				if !ok {
					t.Error("a path whose file name is not fixed in the code")
					return true
				}
				if v, _ := strconv.Unquote(lit.Value); v != "go.mod" && v != ".env" {
					t.Errorf("the reader builds a path to %q", v)
				}
			}
		}
		return true
	})
	if !named["go.mod"] || !named[".env"] {
		t.Errorf("the reader names %v — the test would be vacuous", named)
	}
}
