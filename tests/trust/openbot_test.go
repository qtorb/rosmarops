package trust_test

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"html"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/report"
	"github.com/qtorb/rosmarops/internal/rules"
)

// openBotSecrets are fake values in OpenBot Desktop's vault, .env, token
// files and engine folder. RosmarOps never opens them: none may
// reach the scan, the graph, the report or the log.
var openBotSecrets = map[string]string{
	"vault":        "sk-ant-api03-OBLEAK" + strings.Repeat("a", 40) + "LEAK",
	"env":          "OBLEAKENVDATABASE" + strings.Repeat("b", 30) + "LEAK",
	"model oauth":  "OBLEAKMODELOAUTH" + strings.Repeat("c", 30) + "LEAK",
	"chatgpt auth": "OBLEAKCHATGPT" + strings.Repeat("d", 30) + "LEAK",
	"engine":       "OBLEAKENGINEDISK" + strings.Repeat("e", 30) + "LEAK",
	"bot root":     "OBLEAKBOTROOT" + strings.Repeat("f", 20) + "LEAK",
}

// openBotLocked are the files RosmarOps never opens, relative to home.
var openBotLocked = []string{
	"OpenBot/.secrets/ANTHROPIC_API_KEY.secret", "OpenBot/.env", "OpenBot/.openbot/model-oauth.json",
	"OpenBot/.langchain/chatgpt-auth.json", "OpenBot/engine/disk.vhdx",
}

// openBotHome is orchHome plus OpenBot Desktop on Linux: no usage-data.json
// (it shares), two folders allowed, and a native host manifest in Chrome's
// folder, which RosmarOps does not read on Linux.
func openBotHome(t *testing.T) string {
	t.Helper()
	home := orchHome(t)
	put := func(rel, content string) {
		p := filepath.Join(home, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cfg := ".config/ai.copilotkit.openbot.desktop/"
	put(cfg+"zoom.json", `{"level":1}`)
	put(cfg+"host-command-approvals.json", `{"folders":[{"botId":"b1","root":"/home/oc/`+openBotSecrets["bot root"]+`"},{"botId":"b2","root":"/home/oc/docs"}]}`)
	put(".config/google-chrome/NativeMessagingHosts/ai.copilotkit.openbot.recorder.json", `{"name":"ai.copilotkit.openbot.recorder"}`)
	put("OpenBot/.secrets/ANTHROPIC_API_KEY.secret", openBotSecrets["vault"])
	put("OpenBot/.env", "DATABASE_URL=postgres://openbot:"+openBotSecrets["env"]+"@db/openbot\n")
	put("OpenBot/.openbot/model-oauth.json", `{"token":"`+openBotSecrets["model oauth"]+`"}`)
	put("OpenBot/.langchain/chatgpt-auth.json", `{"token":"`+openBotSecrets["chatgpt auth"]+`"}`)
	put("OpenBot/engine/disk.vhdx", openBotSecrets["engine"])
	return home
}

// TestOpenBotFindingsAndNothingSecret: on Linux, OpenBot Desktop gives its
// usage-data and host-commands findings and no browser link; its locked
// files stay closed (chmod 000, which binds when not run as root) and no
// value of them, nor a folder a Bot was allowed in, reaches any output.
func TestOpenBotFindingsAndNothingSecret(t *testing.T) {
	home := openBotHome(t)
	for _, rel := range openBotLocked {
		p := filepath.Join(home, filepath.FromSlash(rel))
		if err := os.Chmod(p, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(p, 0o600) })
	}
	_, encoded, v, scan := orchRun(t, home)
	if scan.OpenBot == nil || scan.OpenBot.HostCommandFolders != 2 || !scan.OpenBot.UsageDataShared || len(scan.OpenBot.Browsers) != 0 {
		t.Fatalf("scan %+v", scan.OpenBot)
	}
	for _, s := range scan.Sources {
		if s.Platform == "openbot" && filepath.Base(s.ConfigPath) != "host-command-approvals.json" {
			t.Errorf("source %s", s.ConfigPath)
		}
	}
	got := map[string]rules.Finding{}
	for _, f := range v.Findings {
		if report.IsOpenBotRule(f.Rule) {
			got[f.Rule] = f
		}
	}
	if len(got) != 2 || got[rules.RuleOpenBotUsageDataOn].Rule == "" || got[rules.RuleOpenBotHostCommandsAllowed].Params.Count != 2 {
		t.Fatalf("OpenBot findings %+v", got)
	}
	for _, f := range got {
		if f.Severity != rules.SeverityYellow || f.Params.Agent != "OpenBot Desktop" {
			t.Errorf("%s: %s, %q", f.Rule, f.Severity, f.Params.Agent)
		}
	}

	js, err := report.RenderV2JSON(v)
	if err != nil {
		t.Fatal(err)
	}
	rawScan, _ := json.Marshal(scan)
	outputs := map[string]string{"scan": string(rawScan), "graph": string(encoded), "report.v2.json": string(js)}
	for _, lang := range []string{"en", "es"} {
		cat, err := catalog.Load(lang)
		if err != nil {
			t.Fatal(err)
		}
		outputs["markdown "+lang] = report.RenderV2Markdown(v, cat, time.UTC)
		outputs["html "+lang] = report.RenderHTML(v, cat, home, time.UTC)
		outputs["ai "+lang] = report.RenderAIExport(v, cat, home)
	}
	for lang, want := range map[string][]string{
		"en": {"OpenBot Desktop sends usage data to CopilotKit.", "You have given 2 permissions for OpenBot's Bots to run read-only commands on this computer without asking again."},
		"es": {"OpenBot Desktop envía datos de uso a CopilotKit.", "Has dado 2 permisos para que los Bots de OpenBot ejecuten órdenes de solo lectura en este ordenador sin volver a preguntar."},
	} {
		for _, w := range want {
			if !strings.Contains(html.UnescapeString(outputs["html "+lang]), w) {
				t.Errorf("html %s lacks %q", lang, w)
			}
		}
		if strings.Contains(outputs["html "+lang], "OpenBot Desktop "+map[string]string{"en": "from", "es": "desde"}[lang]) {
			t.Errorf("html %s has a browser link on Linux", lang)
		}
	}
	for name, out := range outputs {
		if strings.Contains(out, "OBLEAK") {
			t.Errorf("%s holds part of an OpenBot secret or a Bot's folder", name)
		}
	}
}

// TestOpenBotReaderNamesNoSecretFile: the OpenBot reader and its paths name
// none of the files out of reach, nor the registry.
func TestOpenBotReaderNamesNoSecretFile(t *testing.T) {
	names := []string{".secrets", ".env", "model-oauth", "chatgpt-auth", "engine", "docker-config", "telemetry", "keyring", "HKCU", "Software\\"}
	for _, src := range []string{"adapters/windows/openbot.go", "internal/agentdirs/openbot.go"} {
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, filepath.Join("..", "..", filepath.FromSlash(src)), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(file, func(n ast.Node) bool {
			lit, ok := n.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			v, err := strconv.Unquote(lit.Value)
			if err != nil {
				return true
			}
			for _, name := range names {
				if strings.Contains(v, name) {
					t.Errorf("%s:%d names %q", src, fset.Position(lit.Pos()).Line, v)
				}
			}
			return true
		})
	}
}
