package trust_test

// Drawing «My home» in the last report after a network scan (the report's
// «Scan my network» link): it opens no connection. The report package, which
// rewrites the pages, and the program's code that calls it link no network
// package; only the network scan itself, in internal/localscan, may.

import (
	"go/parser"
	"go/token"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestHomeRerenderNoNetwork(t *testing.T) {
	root := repoRoot(t)
	cmd := exec.Command("go", "list", "-deps", "./internal/report")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	deps := strings.Fields(string(out))
	if len(deps) < 10 {
		t.Fatalf("go list gave %d packages: the test would be vacuous", len(deps))
	}
	for _, p := range deps {
		if p == "net" || strings.HasPrefix(p, "net/") || p == "crypto/tls" ||
			strings.HasSuffix(p, "/internal/spacenet") || strings.HasSuffix(p, "/internal/localscan") {
			t.Errorf("internal/report, which rewrites the pages, depends on %s", p)
		}
	}

	// The program's code for the link and the rewrite imports nothing that
	// connects.
	file := filepath.Join(root, "cmd", "rosmarops", "scanlink.go")
	f, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.ImportsOnly)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Imports) == 0 {
		t.Fatal("no imports read: the test would be vacuous")
	}
	for _, im := range f.Imports {
		p, _ := strconv.Unquote(im.Path.Value)
		if p == "net" || strings.HasPrefix(p, "net/") || p == "crypto/tls" || p == "os/exec" ||
			strings.HasSuffix(p, "/internal/spacenet") || strings.HasSuffix(p, "/internal/localscan") {
			t.Errorf("scanlink.go imports %s", p)
		}
	}
}
