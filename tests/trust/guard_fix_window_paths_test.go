package trust_test

// Trust test (CLAUDE.md invariant 2, «Fix with one click»): the findings
// window offers «Fix it» only on the paths a person starts. It reads the
// program's source and fails if:
//   - «Fix it» is handed to a window anywhere but the findings UI's own
//     entry (offerFixInWindow called outside offerDismissAfterReport);
//   - that entry is reached from anywhere but `rosmarops findings`
//     (runFindings) and the double click (runNoArgs), which the person
//     starts;
//   - the double click is reached from anywhere but main with no arguments.
// So `run`, `run --unattended` (the weekly task), session-check, statusline
// and the plugin never open a window that can fix. Opening the window
// changes nothing; TestFixFromWindowAfterReview (cmd/rosmarops, on a
// Windows desktop) proves that, and that «Fix it» writes only its recipe's
// file and the log. TestGuardNeverFromReview proves the review writes no
// agent file.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

func TestFixWindowOnlyFromPersonStartedPaths(t *testing.T) {
	dir := filepath.Join(repoRoot(t), "cmd", "rosmarops")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	// callers[f] lists the functions that call f, and whether main calls
	// runNoArgs only under len(os.Args) == 1.
	callers := map[string][]string{}
	mainGuarded := false
	fset := token.NewFileSet()
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, filepath.Join(dir, name), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range file.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.CallExpr:
					if id, ok := n.Fun.(*ast.Ident); ok {
						callers[id.Name] = append(callers[id.Name], fd.Name.Name)
					}
				case *ast.IfStmt:
					if fd.Name.Name == "main" && isNoArgsCheck(n.Cond) && callsIn(n.Body, "runNoArgs") {
						mainGuarded = true
					}
				}
				return true
			})
			// A function value taken (not called) would hide a caller.
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				if id, ok := n.(*ast.Ident); ok {
					switch id.Name {
					case "offerFixInWindow", "offerDismissAfterReport", "runNoArgs":
						callers["ref:"+id.Name] = append(callers["ref:"+id.Name], fd.Name.Name)
					}
				}
				return true
			})
		}
	}
	check := func(fn string, allowed ...string) {
		t.Helper()
		ok := map[string]bool{}
		for _, a := range allowed {
			ok[a] = true
		}
		got := append([]string{}, callers[fn]...)
		sort.Strings(got)
		if len(got) == 0 {
			t.Errorf("%s is never called: the test no longer matches the code", fn)
		}
		for _, c := range got {
			if !ok[c] {
				t.Errorf("%s is called from %s; only from %v", fn, c, allowed)
			}
		}
		if len(callers["ref:"+fn]) != len(callers[fn]) {
			t.Errorf("%s is used as a value somewhere (%v): every use must be a direct call", fn, callers["ref:"+fn])
		}
	}
	check("offerFixInWindow", "offerDismissAfterReport")
	check("offerDismissAfterReport", "runFindings", "runNoArgs")
	check("runNoArgs", "main")
	if !mainGuarded {
		t.Error("main does not call runNoArgs only when there are no arguments (len(os.Args) == 1)")
	}
}

// isNoArgsCheck is len(os.Args) == 1.
func isNoArgsCheck(e ast.Expr) bool {
	b, ok := e.(*ast.BinaryExpr)
	if !ok || b.Op != token.EQL {
		return false
	}
	call, ok := b.X.(*ast.CallExpr)
	if !ok || len(call.Args) != 1 {
		return false
	}
	if fn, ok := call.Fun.(*ast.Ident); !ok || fn.Name != "len" {
		return false
	}
	sel, ok := call.Args[0].(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Args" {
		return false
	}
	if x, ok := sel.X.(*ast.Ident); !ok || x.Name != "os" {
		return false
	}
	lit, ok := b.Y.(*ast.BasicLit)
	return ok && lit.Value == "1"
}

// callsIn is whether body calls fn.
func callsIn(body ast.Node, fn string) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if c, ok := n.(*ast.CallExpr); ok {
			if id, ok := c.Fun.(*ast.Ident); ok && id.Name == fn {
				found = true
			}
		}
		return true
	})
	return found
}
