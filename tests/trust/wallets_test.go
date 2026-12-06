package trust_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/agentdirs"
	"github.com/qtorb/rosmarops/internal/scan/wallets"
)

// BV-343, «Nunca se abre ningún fichero de esas carpetas»: the six wallet
// folders are found by their existence alone. Every file and folder inside is
// locked (chmod 000, which only binds when not run as root) and the scan
// still finds the six; the reader's code calls nothing of os but Stat, and no
// string in it names a wallet's file.
func TestWalletFoldersNeverOpened(t *testing.T) {
	home := t.TempDir()
	env := func(string) (string, bool) { return "", false }
	dirs := agentdirs.LinuxLayout.WalletDirs(home, env)
	for _, d := range dirs {
		if err := os.MkdirAll(filepath.Join(d.Path, "inner"), 0o700); err != nil {
			t.Fatal(err)
		}
		key := filepath.Join(d.Path, "id.json")
		if err := os.WriteFile(key, []byte(`[1,2,3]`), 0o600); err != nil {
			t.Fatal(err)
		}
		for _, p := range []string{key, filepath.Join(d.Path, "inner")} {
			if err := os.Chmod(p, 0); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(p, 0o700) })
		}
	}
	found, errs := wallets.Scan(dirs)
	if len(errs) != 0 {
		t.Fatalf("errors: %v", errs)
	}
	got := map[string]bool{}
	for _, f := range found {
		got[f.Wallet] = true
	}
	for _, w := range []string{agentdirs.WalletBitcoinCore, agentdirs.WalletGeth, agentdirs.WalletElectrum, agentdirs.WalletSolanaCLI, agentdirs.WalletFoundry, agentdirs.WalletHardhat} {
		if !got[w] {
			t.Errorf("%s not found", w)
		}
	}

	// The reader's code: of os, only Stat; nothing of io/fs or filepath
	// that walks or reads; no wallet file named.
	allowed := map[string]bool{"os.Stat": true, "os.Getuid": true, "fs.ErrNotExist": true, "fs.FileInfo": true}
	files, err := filepath.Glob(filepath.Join("..", "..", "internal", "scan", "wallets", "*.go"))
	if err != nil || len(files) == 0 {
		t.Fatalf("reader sources: %v %v", files, err)
	}
	files = append(files, filepath.Join("..", "..", "internal", "agentdirs", "wallets.go"))
	names := []string{"wallet.dat", "id.json", "keystore.json", "UTC--", "default_wallet", "hardhat.checksum"}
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
			switch x := n.(type) {
			case *ast.SelectorExpr:
				if id, ok := x.X.(*ast.Ident); ok && (id.Name == "os" || id.Name == "fs" || id.Name == "ioutil" || id.Name == "io") {
					if sel := id.Name + "." + x.Sel.Name; !allowed[sel] {
						t.Errorf("%s:%d uses %s", src, fset.Position(x.Pos()).Line, sel)
					}
				}
				if id, ok := x.X.(*ast.Ident); ok && id.Name == "filepath" && (x.Sel.Name == "Walk" || x.Sel.Name == "WalkDir" || x.Sel.Name == "Glob") {
					t.Errorf("%s:%d uses filepath.%s", src, fset.Position(x.Pos()).Line, x.Sel.Name)
				}
			case *ast.BasicLit:
				if x.Kind != token.STRING {
					return true
				}
				v, err := strconv.Unquote(x.Value)
				if err != nil {
					return true
				}
				for _, name := range names {
					if strings.Contains(v, name) {
						t.Errorf("%s:%d names %q", src, fset.Position(x.Pos()).Line, v)
					}
				}
			}
			return true
		})
	}
}
