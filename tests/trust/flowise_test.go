package trust_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// flowiseFakeKey and flowiseFakeCredential are made up. The first stands for
// the key in ~/.flowise/encryption.key, the second for a credential in the
// database beside it; neither may reach any file the program writes.
const (
	flowiseFakeKey        = "FLOWISE-FAKE-KEY-" + "q8Zr3mW1vT6yLp0sNc4hJ7xK"
	flowiseFakeCredential = "FLOWISE-FAKE-CRED-" + "sk-live-9Hd2Lw0QvX8mRt5Z"
)

// TestFlowiseKeyNeverLeaves runs the real program on a home with a Flowise
// folder whose key sits beside its database: the report has the
// flowise_key_with_data finding (so the test is not vacuous), and neither
// the key, nor the made-up credential in the database, nor the middle of
// either, appears in anything the program wrote.
func TestFlowiseKeyNeverLeaves(t *testing.T) {
	s := newSandbox(t)
	folder := filepath.Join(s.home, ".flowise")
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "encryption.key"), []byte(flowiseFakeKey), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "database.sqlite"), []byte("SQLite format 3\x00"+flowiseFakeCredential), 0o600); err != nil {
		t.Fatal(err)
	}
	s.runAll(t, nil)

	needles := []string{flowiseFakeKey, flowiseFakeCredential, "q8Zr3mW1vT6yLp0s", "sk-live-9Hd2Lw0Q"}
	found := false
	err := filepath.WalkDir(s.root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasPrefix(path, folder+string(filepath.Separator)) || path == s.binary {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, n := range needles {
			if strings.Contains(string(b), n) {
				t.Errorf("%s holds %q", path, n)
			}
		}
		if strings.HasSuffix(path, "report.v2.json") && strings.Contains(string(b), `"flowise_key_with_data"`) {
			found = true
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !found {
		t.Fatal("no flowise_key_with_data in report.v2.json: the test would prove nothing")
	}
}

// TestFlowiseReaderOpensNothing: the reader's code calls nothing of os but
// Stat (and Getuid for the owner), so it cannot open the key or the
// database, whatever their content.
func TestFlowiseReaderOpensNothing(t *testing.T) {
	allowed := map[string]bool{"os.Stat": true, "os.Getuid": true, "fs.ErrNotExist": true, "fs.FileInfo": true}
	files, err := filepath.Glob(filepath.Join("..", "..", "internal", "scan", "flowise", "*.go"))
	if err != nil || len(files) == 0 {
		t.Fatalf("reader sources: %v %v", files, err)
	}
	for _, src := range files {
		if strings.HasSuffix(src, "_test.go") {
			continue
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, src, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			if x, ok := n.(*ast.SelectorExpr); ok {
				if id, ok := x.X.(*ast.Ident); ok && (id.Name == "os" || id.Name == "fs" || id.Name == "ioutil" || id.Name == "io" || id.Name == "bufio") {
					if sel := id.Name + "." + x.Sel.Name; !allowed[sel] {
						t.Errorf("%s:%d uses %s", src, fset.Position(x.Pos()).Line, sel)
					}
				}
			}
			return true
		})
	}
}
