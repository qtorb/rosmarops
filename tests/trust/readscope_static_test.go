package trust_test

// The agent readers reach the file system, the user's folder and the
// environment only through internal/readscope, so that a repository review
// (`rosmarops repo`) can limit them to one folder. A reader that called the
// standard library directly would read outside that folder without any test
// with the right fixture noticing.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// readerPackages are the packages the readers of a repository review run in.
var readerPackages = []string{"adapters/windows", "internal/skills", "internal/agentdirs"}

// directReads are the calls a reader must make through readscope.
var directReads = map[string]map[string]bool{
	"os": {
		"ReadFile": true, "Open": true, "OpenFile": true, "Stat": true, "Lstat": true, "ReadDir": true, "DirFS": true,
		"Readlink":    false, // reads a link's own text, never its target
		"UserHomeDir": true, "UserConfigDir": true, "UserCacheDir": true,
		"Getenv": true, "LookupEnv": true, "ExpandEnv": true,
	},
	"filepath": {"WalkDir": true, "Walk": true, "EvalSymlinks": true},
}

// directReadAllowed are the calls left as they are, each with its reason.
var directReadAllowed = map[string]string{
	// Python's site-packages folders, for the package cross of a review of a
	// computer; a repository review does not run it.
	"adapters/windows/pyenv.go: filepath.Glob": "not run by a repository review",
}

func TestReadersReadThroughReadscope(t *testing.T) {
	root := repoRoot(t)
	fset := token.NewFileSet()
	checked := 0
	for _, pkg := range readerPackages {
		entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(pkg)))
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			name := e.Name()
			if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			rel := pkg + "/" + name
			file, err := parser.ParseFile(fset, filepath.Join(root, filepath.FromSlash(rel)), nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			checked++
			ast.Inspect(file, func(n ast.Node) bool {
				sel, ok := n.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				x, ok := sel.X.(*ast.Ident)
				if !ok {
					return true
				}
				call := x.Name + "." + sel.Sel.Name
				if x.Name == "filepath" && sel.Sel.Name == "Glob" && directReadAllowed[rel+": "+call] == "" {
					t.Errorf("%s: %s reads outside internal/readscope", fset.Position(sel.Pos()), call)
				}
				if directReads[x.Name][sel.Sel.Name] {
					t.Errorf("%s: %s; use readscope.%s, so a repository review stays inside its folder", fset.Position(sel.Pos()), call, sel.Sel.Name)
				}
				return true
			})
		}
	}
	if checked < 20 {
		t.Fatalf("only %d reader files checked", checked)
	}
}
