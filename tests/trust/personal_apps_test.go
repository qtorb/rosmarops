package trust_test

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/qtorb/rosmarops/internal/agentdirs"
	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/knowledge"
	"github.com/qtorb/rosmarops/internal/knownfolders"
	"github.com/qtorb/rosmarops/internal/memory"
	"github.com/qtorb/rosmarops/internal/pipeline"
	"github.com/qtorb/rosmarops/internal/platform"
	"github.com/qtorb/rosmarops/internal/report"
	"github.com/qtorb/rosmarops/internal/rules"
	"github.com/qtorb/rosmarops/internal/scan/personalapps"
)

// The personal-data apps' folders are found by their existence alone.
// Every file and folder inside is locked (chmod 000, which only binds when
// not run as root and not on Windows) and the scan still finds all ten
// apps; the reader's code calls nothing of os but Stat and of io/fs only the
// two error values it compares with; nothing walks or globs; and no string
// in the reader or the list names a file of an app.
func TestPersonalAppFoldersNeverOpened(t *testing.T) {
	root := t.TempDir()
	dirs := agentdirs.WindowsLayout.PersonalAppDirs(knownfolders.AppFolders{
		Roaming: filepath.Join(root, "Roaming"), Local: filepath.Join(root, "Local"), Documents: filepath.Join(root, "Documents"),
	})
	for _, d := range dirs {
		if err := os.MkdirAll(filepath.Join(d.Path, "inner"), 0o700); err != nil {
			t.Fatal(err)
		}
		inside := filepath.Join(d.Path, "config.json")
		if err := os.WriteFile(inside, []byte(`{}`), 0o600); err != nil {
			t.Fatal(err)
		}
		for _, p := range []string{inside, filepath.Join(d.Path, "inner")} {
			if err := os.Chmod(p, 0); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Chmod(p, 0o700) })
		}
	}
	found, errs := personalapps.Scan(dirs)
	if len(errs) != 0 {
		t.Fatalf("errors: %v", errs)
	}
	if len(found) != len(dirs) {
		t.Errorf("found %d of %d folders", len(found), len(dirs))
	}
	got := map[string]bool{}
	for _, f := range found {
		got[f.App] = true
	}
	for _, a := range []string{
		agentdirs.AppSignal, agentdirs.AppTelegram, agentdirs.AppSlack, agentdirs.AppDiscord, agentdirs.AppChrome,
		agentdirs.AppEdge, agentdirs.AppBrave, agentdirs.AppFirefox, agentdirs.AppThunderbird, agentdirs.AppOutlook,
	} {
		if !got[a] {
			t.Errorf("%s not found", a)
		}
	}

	allowed := map[string]bool{"os.Stat": true, "fs.ErrNotExist": true, "fs.ErrPermission": true}
	files, err := filepath.Glob(filepath.Join("..", "..", "internal", "scan", "personalapps", "*.go"))
	if err != nil || len(files) == 0 {
		t.Fatalf("reader sources: %v %v", files, err)
	}
	files = append(files, filepath.Join("..", "..", "internal", "agentdirs", "personalapps.go"))
	names := []string{
		"config.json", "db.sqlite", "key_datas", "Local State", "Login Data", "Cookies", "History", "key4.db",
		"logins.json", ".pst", ".ost", "global-messages-db", "EBWebView", "IndexedDB", "ImapMail",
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
			switch x := n.(type) {
			case *ast.SelectorExpr:
				id, ok := x.X.(*ast.Ident)
				if !ok {
					return true
				}
				sel := id.Name + "." + x.Sel.Name
				if (id.Name == "os" || id.Name == "fs" || id.Name == "ioutil" || id.Name == "io" || id.Name == "syscall") && !allowed[sel] {
					t.Errorf("%s:%d uses %s", src, fset.Position(x.Pos()).Line, sel)
				}
				if id.Name == "filepath" && (x.Sel.Name == "Walk" || x.Sel.Name == "WalkDir" || x.Sel.Name == "Glob" || x.Sel.Name == "EvalSymlinks") {
					t.Errorf("%s:%d uses %s", src, fset.Position(x.Pos()).Line, sel)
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

// On macOS and Linux no personal-data app's folder is ever asked about: the
// list a review asks about is empty there, whatever folders it is given, and
// the review builds it only from this system's layout and the folders
// Windows gives.
func TestPersonalAppsOnlyOnWindows(t *testing.T) {
	some := knownfolders.AppFolders{Roaming: "/r", Local: "/l", Documents: "/d"}
	for _, l := range []agentdirs.Layout{agentdirs.MacOSLayout, agentdirs.LinuxLayout} {
		if d := l.PersonalAppDirs(some); len(d) != 0 {
			t.Errorf("layout %d asks about %v", l, d)
		}
	}
	if runtime.GOOS != "windows" {
		if a := knownfolders.ResolveApps(); a != (knownfolders.AppFolders{}) {
			t.Errorf("%s resolves %+v", runtime.GOOS, a)
		}
		if d := agentdirs.Current().PersonalAppDirs(knownfolders.ResolveApps()); len(d) != 0 {
			t.Errorf("%s asks about %v", runtime.GOOS, d)
		}
	}
	// The review's list, and the only call of the reader outside tests.
	src, err := os.ReadFile(filepath.Join("..", "..", "cmd", "rosmarops", "cmd_run.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"return agentdirs.Current().PersonalAppDirs(knownfolders.ResolveApps())",
		"personalappscan.Scan(personalAppDirs())",
	} {
		if !strings.Contains(string(src), want) {
			t.Errorf("cmd_run.go lacks %q", want)
		}
	}
	calls := 0
	for _, dir := range []string{"cmd", "internal", "adapters"} {
		_ = filepath.WalkDir(filepath.Join("..", "..", dir), func(p string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
				return err
			}
			b, _ := os.ReadFile(p)
			calls += strings.Count(string(b), "personalappscan.Scan(") + strings.Count(string(b), "personalapps.Scan(")
			return nil
		})
	}
	if calls != 1 {
		t.Errorf("the reader is called %d times outside tests, want 1", calls)
	}
}

// The signed sentence naming the apps is in the HTML report and the space
// view when the home folder's finding has apps, and in no other output:
// not in the Markdown, the AI export, the findings window, report.v2's JSON
// or the graph. Without apps it is nowhere.
func TestPersonalAppsSentence(t *testing.T) {
	home := filepath.Join(t.TempDir(), "Users", "pauser")
	salt := []byte("0123456789abcdef0123456789abcdef")
	now := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	base, err := knowledge.ClaudeCode()
	if err != nil {
		t.Fatal(err)
	}
	settings := platform.ClaudeSettingsScan{
		Files: []platform.ClaudeSettingsFile{{
			Scope: platform.MCPScopeUser, ConfigPath: filepath.Join(home, ".claude", "settings.json"),
			ConfigDir: filepath.Join(home, ".claude"), Status: platform.MCPSourceRead,
		}},
		Trust: []platform.ProjectTrust{{Path: home, Accepted: true}},
	}
	cf, _ := graph.FromClaudeSettings(settings, now)
	g, err := pipeline.BuildGraph(cf, pipeline.GraphOpts{Provenance: graph.Provenance{EngineVersion: "t", RulesVersion: graph.RulesVersion, KnowledgeVersion: graph.KnowledgeVersion, HostID: graph.HostID(salt)}, Now: now, SkipInfer: true})
	if err != nil {
		t.Fatal(err)
	}
	apps := []platform.PersonalApp{
		{App: agentdirs.AppSignal, Path: filepath.Join(home, "AppData", "Roaming", "PASIGNALDIR")},
		{App: agentdirs.AppThunderbird, Path: filepath.Join(home, "AppData", "Roaming", "PATBIRDDIR")},
	}
	build := func(apps []platform.PersonalApp) map[string]string {
		v, _ := report.BuildV2(report.V2Input{
			Graph: &g, GraphSHA256: strings.Repeat("0", 64), Base: base,
			V1: report.Build("0.1.0-dev", nil, nil, 0, 0, 0, 0, nil), GeneratedAt: now, Memory: memory.File{}, Salt: salt, Home: home,
			ClaudeSettings: &settings, PersonalApps: apps,
			KnownFolders: knownfolders.New(runtime.GOOS, home, filepath.Join(home, "Downloads"), filepath.Join(home, "Desktop"), filepath.EvalSymlinks),
		})
		n := 0
		for _, f := range v.Findings {
			if f.Rule == rules.RuleHomeFolderTrusted {
				n++
			}
		}
		if n != 1 {
			t.Fatalf("%d home_folder_trusted findings, want 1", n)
		}
		graphJSON, _ := json.Marshal(g)
		reportJSON, _ := json.Marshal(v)
		out := map[string]string{"graph": string(graphJSON), "report JSON": string(reportJSON)}
		for _, lang := range []string{"en", "es"} {
			cat, err := catalog.Load(lang)
			if err != nil {
				t.Fatal(err)
			}
			out[lang+"/HTML"] = report.RenderHTML(v, cat, home, time.UTC)
			out[lang+"/Markdown"] = report.RenderV2Markdown(v, cat, time.UTC)
			out[lang+"/AI"] = report.RenderAIExport(v, cat, home)
			cards, _ := json.Marshal(report.FindingCards(v, cat, home))
			out[lang+"/findings window"] = string(cards)
		}
		sv, err := report.BuildSpaceView(v, &g, home, "0.30.0")
		if err != nil {
			t.Fatal(err)
		}
		raw, err := report.RenderSpaceViewJSON(sv)
		if err != nil {
			t.Fatal(err)
		}
		out["space view"] = string(raw)
		return out
	}
	en := "Apps with personal data it can reach on this computer: Signal, Thunderbird."
	es := "Aplicaciones con datos personales a su alcance en este ordenador: Signal, Thunderbird."
	with := build(apps)
	for which, want := range map[string][]string{"en/HTML": {en}, "es/HTML": {es}, "space view": {en, es}} {
		for _, w := range want {
			if !strings.Contains(with[which], w) {
				t.Errorf("%s lacks %q", which, w)
			}
		}
	}
	for which, out := range with {
		for _, s := range []string{"PASIGNALDIR", "PATBIRDDIR", "{apps}"} {
			if strings.Contains(out, s) {
				t.Errorf("%s carries %q", which, s)
			}
		}
		if which == "en/HTML" || which == "es/HTML" || which == "space view" {
			continue
		}
		for _, s := range []string{"Signal", "Thunderbird", `"signal"`, `"thunderbird"`} {
			if i := strings.Index(out, s); i >= 0 {
				t.Errorf("%s names %q: %q", which, s, out[max(0, i-80):min(len(out), i+40)])
			}
		}
	}
	for which, out := range build(nil) {
		for _, s := range []string{"Apps with personal data", "Aplicaciones con datos personales", "Signal", "Thunderbird"} {
			if strings.Contains(out, s) {
				t.Errorf("without apps, %s carries %q", which, s)
			}
		}
	}
}
