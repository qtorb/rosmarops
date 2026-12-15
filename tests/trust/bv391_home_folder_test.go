package trust_test

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/knowledge"
	"github.com/qtorb/rosmarops/internal/knownfolders"
	"github.com/qtorb/rosmarops/internal/memory"
	"github.com/qtorb/rosmarops/internal/pipeline"
	"github.com/qtorb/rosmarops/internal/platform"
	"github.com/qtorb/rosmarops/internal/report"
	"github.com/qtorb/rosmarops/internal/rules"
)

// An agent that trusts the person's home, Downloads or Desktop folder is on
// the report, but no output carries the name of anything inside those
// folders: RosmarOps reads the agents' lists, never the folders.
func TestHomeFolderTrustedNoFileNames(t *testing.T) {
	home := filepath.Join(t.TempDir(), "Users", "hfuser")
	files := map[string]string{
		filepath.Join(home, "Downloads", "HFDLSECRET-invoice.pdf"):     "x",
		filepath.Join(home, "Desktop", "HFDESKSECRET-notes.txt"):       "x",
		filepath.Join(home, "HFHOMESECRET", "CLAUDE.md"):               "x",
		filepath.Join(home, "Downloads", "HFDLDIRSECRET", "AGENTS.md"): "x",
	}
	for p, c := range files {
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(c), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	salt := []byte("0123456789abcdef0123456789abcdef")
	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	base, err := knowledge.ClaudeCode()
	if err != nil {
		t.Fatal(err)
	}
	downloads := filepath.Join(home, "Downloads")
	settings := platform.ClaudeSettingsScan{
		Files: []platform.ClaudeSettingsFile{{
			Scope: platform.MCPScopeUser, ConfigPath: filepath.Join(home, ".claude", "settings.json"),
			ConfigDir: filepath.Join(home, ".claude"), Status: platform.MCPSourceRead,
		}},
		Trust: []platform.ProjectTrust{{Path: home, Accepted: true}, {Path: downloads, Accepted: true}},
	}
	grok := platform.GrokScan{ConfigDir: filepath.Join(home, ".grok"), Exists: true, Trusted: []string{graph.CanonicalPath(downloads)}}
	cf, _ := graph.FromClaudeSettings(settings, now)
	frag := graph.Merge(cf, graph.FromGrok(grok, platform.ClaudeSettingsScan{}, platform.CursorScan{}, now))
	g, err := pipeline.BuildGraph(frag, pipeline.GraphOpts{Provenance: graph.Provenance{EngineVersion: "t", RulesVersion: graph.RulesVersion, KnowledgeVersion: graph.KnowledgeVersion, HostID: graph.HostID(salt)}, Now: now, SkipInfer: true})
	if err != nil {
		t.Fatal(err)
	}
	v, _ := report.BuildV2(report.V2Input{
		Graph: &g, GraphSHA256: strings.Repeat("0", 64), Base: base,
		V1: report.Build("0.1.0-dev", nil, nil, 0, 0, 0, 0, nil), GeneratedAt: now, Memory: memory.File{}, Salt: salt, Home: home,
		ClaudeSettings: &settings, Grok: grok,
		// The folders of this test's home, given: on Windows, Resolve asks
		// Windows for the Downloads and Desktop of the account running it.
		KnownFolders: knownfolders.New(runtime.GOOS, home, downloads, filepath.Join(home, "Desktop"), filepath.EvalSymlinks),
	})
	found := map[string]int{}
	for _, f := range v.Findings {
		if f.Rule == rules.RuleHomeFolderTrusted {
			found[f.Params.Scope]++
		}
	}
	// Claude Code trusts home and Downloads; Grok Build trusts Downloads.
	if found[knownfolders.Home] != 1 || found[knownfolders.Downloads] != 2 || len(found) != 2 {
		t.Fatalf("home_folder_trusted findings %v, want home 1 and downloads 2 — the test would be vacuous", found)
	}
	graphJSON, _ := json.Marshal(g)
	reportJSON, _ := json.Marshal(v)
	outputs := map[string]string{"graph": string(graphJSON), "report JSON": string(reportJSON)}
	for _, lang := range []string{"en", "es"} {
		cat, err := catalog.Load(lang)
		if err != nil {
			t.Fatal(err)
		}
		outputs[lang+"/HTML"] = report.RenderHTML(v, cat, home, time.UTC)
		outputs[lang+"/Markdown"] = report.RenderV2Markdown(v, cat, time.UTC)
		outputs[lang+"/AI"] = report.RenderAIExport(v, cat, home)
		cards, _ := json.Marshal(report.FindingCards(v, cat, home))
		outputs[lang+"/findings window"] = string(cards)
	}
	if sv, err := report.BuildSpaceView(v, nil, home, "0.25.0"); err == nil {
		raw, _ := report.RenderSpaceViewJSON(sv)
		outputs["space view"] = string(raw)
	}
	for which, out := range outputs {
		for _, s := range []string{"HFDLSECRET", "HFDESKSECRET", "HFHOMESECRET", "HFDLDIRSECRET", "invoice.pdf", "notes.txt"} {
			if strings.Contains(out, s) {
				t.Errorf("%s carries %q, a name inside a trusted folder", which, s)
			}
		}
		if strings.Contains(out, "{folder}") {
			i := strings.Index(out, "{folder}")
			t.Errorf("%s has an unfilled {folder}: %q", which, out[max(0, i-200):i+20])
		}
	}
	for which, want := range map[string][]string{
		"en/HTML":     {"Claude Code trusts your home folder: a session there reaches everything inside it.", "Claude Code and Grok Build CLI trust your Downloads folder: a session there reaches everything inside it."},
		"es/HTML":     {"Claude Code confía en tu carpeta personal: una sesión ahí alcanza todo lo que hay dentro.", "Claude Code y Grok Build CLI confían en tu carpeta de Descargas: una sesión ahí alcanza todo lo que hay dentro."},
		"en/Markdown": {"Claude Code trusts your home folder", "Claude Code and Grok Build CLI trust your Downloads folder"},
		"es/Markdown": {"Claude Code confía en tu carpeta personal", "Claude Code y Grok Build CLI confían en tu carpeta de Descargas"},
	} {
		for _, w := range want {
			if !strings.Contains(outputs[which], w) {
				t.Errorf("%s lacks %q", which, w)
			}
		}
	}
}

// The code that finds the person's folders never lists or opens anything in
// them: of os it calls Lstat, and Open once, in readUserDirs, for
// ~/.config/user-dirs.dirs; nothing walks, globs or reads a folder.
func TestKnownFoldersNeverListed(t *testing.T) {
	dir := filepath.Join("..", "..", "internal", "knownfolders")
	srcs, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	opens := 0
	for _, src := range srcs {
		if strings.HasSuffix(src, "_test.go") {
			continue
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, src, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range file.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok {
				continue
			}
			ast.Inspect(fn, func(n ast.Node) bool {
				x, ok := n.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				id, ok := x.X.(*ast.Ident)
				if !ok {
					return true
				}
				sel := id.Name + "." + x.Sel.Name
				switch {
				case sel == "os.Lstat":
				case sel == "os.Open" && fn.Name.Name == "readUserDirs":
					opens++
				case id.Name == "os" || id.Name == "ioutil" || id.Name == "fs":
					t.Errorf("%s:%d uses %s", src, fset.Position(x.Pos()).Line, sel)
				case id.Name == "filepath" && (x.Sel.Name == "Walk" || x.Sel.Name == "WalkDir" || x.Sel.Name == "Glob"):
					t.Errorf("%s:%d uses %s", src, fset.Position(x.Pos()).Line, sel)
				}
				return true
			})
		}
	}
	if opens != 1 {
		t.Errorf("os.Open %d times in readUserDirs, want 1", opens)
	}
}
