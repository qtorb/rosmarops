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

	"github.com/qtorb/rosmarops/adapters/windows"
	"github.com/qtorb/rosmarops/internal/agentdirs"
)

// BV-356, «Solo os.Lstat de la carpeta de datos y de la del perfil»: the
// OpenCode desktop app's browser profile, which can hold the sign-ins it
// imported, is found by its existence alone and drafts.sqlite is never
// touched. The profile folder, everything in it and the app's database are
// locked (chmod 000, which only binds when not run as root) and the reader
// still finds the profile; its code calls nothing of os but Lstat, and no
// string in it names a file of the app or of the profile.
func TestOpenCodeBrowserProfileNeverOpened(t *testing.T) {
	dir := t.TempDir()
	xdg := filepath.Join(dir, "xdg")
	env := func(k string) (string, bool) {
		if k == "XDG_CONFIG_HOME" {
			return xdg, true
		}
		return "", false
	}
	home := filepath.Join(dir, "home")
	app := agentdirs.LinuxLayout.OpenCodeDesktopDir(home, env)
	profile := agentdirs.LinuxLayout.OpenCodeBrowserProfileDir(home, env)
	if err := os.MkdirAll(filepath.Join(profile, "Network"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{filepath.Join(profile, "Network", "Cookies"), filepath.Join(app, "drafts.sqlite")} {
		if err := os.WriteFile(f, []byte("secret"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []string{filepath.Join(profile, "Network", "Cookies"), filepath.Join(profile, "Network"), filepath.Join(app, "drafts.sqlite"), profile} {
		if err := os.Chmod(p, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(p, 0o700) })
	}
	scan := windows.ReadOpenCode(agentdirs.LinuxLayout, home, env, nil, agentdirs.OpenCode)
	if scan.BrowserProfile != profile {
		t.Fatalf("profile %q, want %q", scan.BrowserProfile, profile)
	}

	// The reader's code: of os, only Lstat; nothing that walks or reads; no
	// file of the app or of the profile named.
	allowed := map[string]bool{"os.Lstat": true}
	files := []string{
		filepath.Join("..", "..", "adapters", "windows", "opencode_browser.go"),
		filepath.Join("..", "..", "internal", "agentdirs", "opencode_desktop.go"),
	}
	names := []string{"drafts.sqlite", "Cookies", "History", "Login Data", "Local Storage", "IndexedDB", "browser-import", "browser-extensions"}
	for _, src := range files {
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
