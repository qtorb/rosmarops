package trust_test

// Trust test: the score image («Share your score») is meant to be posted in
// public. After a real review of the invented computer of testdata/sample-home,
// the image carries no name from that computer: no folder or file, no agent,
// no MCP server, no project, no user or machine name.

import (
	"encoding/json"
	"io/fs"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/report"
)

func TestNoIdentityInShareImage(t *testing.T) {
	if testing.Short() {
		t.Skip("builds and runs the binary")
	}
	if runtime.GOOS == "windows" {
		// buildBinary and sandboxEnv serve Unix-like hosts, as for the other
		// black-box runs; Linux and macOS run this test.
		t.Skip("black-box run is implemented for Unix-like hosts")
	}
	root := t.TempDir()
	home := filepath.Join(root, "home")
	work := filepath.Join(root, "work")
	makehome := exec.Command("go", "run", "./tests/journeys/makehome", "-home", home,
		"-manifest", filepath.Join(root, "manifest.json"), "-medium", "0", "-large", "0")
	makehome.Dir = repoRoot(t)
	if out, err := makehome.CombinedOutput(); err != nil {
		t.Skipf("cannot build the sample computer here: %v\n%s", err, out)
	}
	bin := buildBinary(t, "")
	redirect := map[string]string{
		"HOME": home, "USERPROFILE": home,
		"APPDATA":         filepath.Join(home, "AppData", "Roaming"),
		"LOCALAPPDATA":    filepath.Join(home, "AppData", "Local"),
		"XDG_CONFIG_HOME": filepath.Join(root, "xdg-config"),
		"XDG_CACHE_HOME":  filepath.Join(root, "xdg-cache"),
		"TMPDIR":          filepath.Join(root, "tmp"), "TMP": filepath.Join(root, "tmp"), "TEMP": filepath.Join(root, "tmp"),
	}
	for _, d := range append([]string{work}, redirect["XDG_CONFIG_HOME"], redirect["XDG_CACHE_HOME"], redirect["TMPDIR"]) {
		mustMkdir(t, d)
	}
	env := sandboxEnv(redirect)
	for _, args := range [][]string{{"init"}, {"run"}} {
		cmd := exec.Command(bin, args...)
		cmd.Dir, cmd.Env = work, env
		out, err := cmd.CombinedOutput()
		if _, exit := err.(*exec.ExitError); err != nil && !(exit && args[0] == "run") {
			t.Fatalf("rosmarops %s: %v\n%s", args[0], err, out)
		}
	}

	forbidden := sampleNames(t, filepath.Join(repoRoot(t), "testdata", "sample-home"))
	forbidden = append(forbidden, home, root, work)
	if u, err := user.Current(); err == nil && len(u.Username) > 2 {
		forbidden = append(forbidden, u.Username)
	}
	if h, err := os.Hostname(); err == nil && len(h) > 2 {
		forbidden = append(forbidden, h)
	}
	reports := report.DefaultReportDirIn(home)
	for _, lang := range catalog.Langs() {
		raw, err := os.ReadFile(filepath.Join(reports, report.ShareFileName(lang)))
		if err != nil {
			t.Fatalf("%s: no score image after a review with a score: %v", lang, err)
		}
		svg := strings.ToLower(string(raw))
		for _, f := range forbidden {
			if strings.Contains(svg, strings.ToLower(f)) {
				t.Errorf("%s: the score image contains %q", lang, f)
			}
		}
		page, err := os.ReadFile(filepath.Join(reports, report.LangFileName(lang)))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(page), `href="`+report.ShareFileName(lang)+`"`) {
			t.Errorf("%s: the report does not link its score image", lang)
		}
	}
}

// sampleNames are the names the sample computer holds: every folder and file
// name, and the MCP server names in its JSON settings.
func sampleNames(t *testing.T, dir string) []string {
	t.Helper()
	var names []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == dir {
			return nil
		}
		if n := d.Name(); len(n) > 3 {
			names = append(names, n)
		}
		if !d.IsDir() && strings.HasSuffix(p, ".json") {
			raw, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			var v any
			if json.Unmarshal(raw, &v) == nil {
				names = append(names, serverNames(v)...)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(names) < 20 {
		t.Fatalf("only %d names from the sample computer: test would be vacuous", len(names))
	}
	return names
}

// serverNames collects the keys of every "mcpServers" object, at any depth.
func serverNames(v any) []string {
	var out []string
	switch x := v.(type) {
	case map[string]any:
		for k, e := range x {
			if k == "mcpServers" {
				if m, ok := e.(map[string]any); ok {
					for name := range m {
						out = append(out, name)
					}
				}
			}
			out = append(out, serverNames(e)...)
		}
	case []any:
		for _, e := range x {
			out = append(out, serverNames(e)...)
		}
	}
	return out
}
