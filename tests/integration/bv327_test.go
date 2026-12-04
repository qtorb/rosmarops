package integration_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/qtorb/rosmarops/adapters/windows"
	"github.com/qtorb/rosmarops/internal/agentdirs"
	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/knowledge"
	"github.com/qtorb/rosmarops/internal/pipeline"
	"github.com/qtorb/rosmarops/internal/report"
	"github.com/qtorb/rosmarops/internal/rules"
)

// OpenBot Desktop on Windows and macOS, from its files on disk to the three
// findings and their sentences in the HTML report. The fake computer is an
// fstest.MapFS written to a temporary folder, because the readers read the
// real disk. Without OpenBot there is no OpenBot node and no finding.
func TestOpenBotFindings(t *testing.T) {
	const manifest = `{"name":"ai.copilotkit.openbot.recorder","type":"stdio"}`
	const folders = `{"folders":[{"botId":"b1","root":"C:\\work"},{"botId":"b2","root":"C:\\docs"},{"botId":"b1","root":"C:\\notes"}]}`
	dir := &fstest.MapFile{Mode: fs.ModeDir | 0o700}
	for _, c := range []struct {
		name     string
		layout   agentdirs.Layout
		computer fstest.MapFS
		want     map[string]int // rule -> findings
		es       []string
	}{
		{"windows", agentdirs.WindowsLayout, fstest.MapFS{
			"AppData/Roaming/ai.copilotkit.openbot.desktop/host-command-approvals.json": {Data: []byte(folders)},
			"AppData/Local/OpenBot/recorder/ai.copilotkit.openbot.recorder.json":        {Data: []byte(manifest)},
			"AppData/Local/Microsoft/Edge/User Data":                                    dir,
		}, map[string]int{rules.RuleOpenBotUsageDataOn: 1, rules.RuleOpenBotBrowserLink: 1, rules.RuleOpenBotHostCommandsAllowed: 1}, []string{
			"OpenBot Desktop envía datos de uso a CopilotKit.",
			"La extensión de OpenBot puede hablar con OpenBot Desktop desde Microsoft Edge.",
			"Has dado 3 permisos para que los Bots de OpenBot ejecuten órdenes de solo lectura en este ordenador sin volver a preguntar.",
			"Si no la usas, quita la extensión de OpenBot de Microsoft Edge.",
		}},
		{"macos", agentdirs.MacOSLayout, fstest.MapFS{
			"Library/Application Support/ai.copilotkit.openbot.desktop/usage-data.json":                          {Data: []byte(`{"share": false}`)},
			"Library/Application Support/Google/Chrome/NativeMessagingHosts/ai.copilotkit.openbot.recorder.json": {Data: []byte(manifest)},
			"Library/Application Support/Chromium/NativeMessagingHosts/ai.copilotkit.openbot.recorder.json":      {Data: []byte(manifest)},
		}, map[string]int{rules.RuleOpenBotBrowserLink: 2}, []string{
			"La extensión de OpenBot puede hablar con OpenBot Desktop desde Google Chrome.",
			"La extensión de OpenBot puede hablar con OpenBot Desktop desde Chromium.",
		}},
		{"no OpenBot", agentdirs.WindowsLayout, fstest.MapFS{"AppData/Local/Microsoft/Edge/User Data": dir}, map[string]int{}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			home := t.TempDir()
			if err := fs.WalkDir(c.computer, ".", func(p string, d fs.DirEntry, err error) error {
				if err != nil || p == "." {
					return err
				}
				dst := filepath.Join(home, filepath.FromSlash(p))
				if d.IsDir() {
					return os.MkdirAll(dst, 0o700)
				}
				if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
					return err
				}
				return os.WriteFile(dst, c.computer[p].Data, 0o600)
			}); err != nil {
				t.Fatal(err)
			}
			env := func(k string) (string, bool) {
				switch k {
				case "APPDATA":
					return filepath.Join(home, "AppData", "Roaming"), true
				case "LOCALAPPDATA":
					return filepath.Join(home, "AppData", "Local"), true
				}
				return "", false
			}
			orch := windows.ReadOrchestrators(c.layout, home, filepath.Join(home, ".claude"), env, nil)
			salt := []byte("0123456789abcdef0123456789abcdef")
			now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
			res, err := pipeline.Assemble(pipeline.Input{
				Orchestrators: orch,
				Provenance:    graph.Provenance{EngineVersion: "0.22.1-test", RulesVersion: graph.RulesVersion, KnowledgeVersion: graph.KnowledgeVersion, HostID: graph.HostID(salt)},
				Salt:          salt, Home: home, Now: now,
			})
			if err != nil {
				t.Fatalf("Assemble: %v", err)
			}
			nodes := 0
			for _, n := range res.Graph.Nodes {
				if n.Type == graph.AgentOrchestrator && n.Platform == agentdirs.OpenBot {
					nodes++
					if n.Name != "OpenBot Desktop" {
						t.Errorf("node name %q", n.Name)
					}
				}
			}
			for _, e := range res.Graph.Edges {
				if e.Type == graph.EdgeLaunches {
					t.Errorf("launches edge %s", e.ID)
				}
			}
			if want := min(len(c.want)+len(c.es), 1); nodes != want {
				t.Fatalf("%d OpenBot nodes, want %d", nodes, want)
			}
			bases, err := knowledge.All()
			if err != nil {
				t.Fatal(err)
			}
			v, _ := report.BuildV2(report.V2Input{
				Graph: &res.Graph, GraphSHA256: strings.Repeat("0", 64), Base: bases[knowledge.ClaudeCodeProduct], Bases: bases,
				V1: report.Build("t", nil, nil, 0, 0, 0, 0, nil), GeneratedAt: now, Home: home, Salt: salt, Orchestrators: orch,
			})
			got := map[string]int{}
			for _, f := range v.Findings {
				if report.IsOpenBotRule(f.Rule) {
					got[f.Rule]++
				}
			}
			if len(got) != len(c.want) {
				t.Errorf("findings %v, want %v", got, c.want)
			}
			for r, n := range c.want {
				if got[r] != n {
					t.Errorf("%s: %d findings, want %d", r, got[r], n)
				}
			}
			cat, err := catalog.Load("es")
			if err != nil {
				t.Fatal(err)
			}
			page := report.RenderHTML(v, cat, home, time.UTC)
			for _, w := range c.es {
				if !strings.Contains(page, w) {
					t.Errorf("the Spanish report lacks %q", w)
				}
			}
		})
	}
}
