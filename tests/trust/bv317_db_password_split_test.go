package trust_test

import (
	"encoding/json"
	"html"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/report"
)

// Read-only (block 239 §2.3): the real report showed two problems with the
// same title «La contraseña de una base de datos: al alcance de…», with
// different agents. This pins what decides it, and changes nothing: one
// password in one project's .env, read by Claude Code and Cursor, which can
// send it out without anyone approving (cred_read_and_send, red), and by
// Codex, which needs a person to approve sending (cred_readable, yellow). It
// is the same credential, split by rule: the report groups a credential's
// findings by rule and by the exact set of credentials (report.credRows),
// and a password has no service, so each group stands as its own problem.
func TestBV317SameDBPasswordSplitByRule(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("black-box run is implemented for Unix-like hosts")
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	bin := buildBin(t, "./cmd/rosmarops", nil)
	home := t.TempDir()
	write := func(p, body string) {
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(home, ".claude", "settings.json"), `{"permissions":{"defaultMode":"bypassPermissions"}}`)
	write(filepath.Join(home, ".cursor", "mcp.json"), `{}`)
	write(filepath.Join(home, ".codex", "config.toml"), "model = \"gpt-5\"\n")
	app := filepath.Join(home, "code", "app1")
	write(filepath.Join(app, ".env"), "DATABASE_URL=postgresql://app:Zq9PlantedDBPassword77@localhost:5432/app\n")
	if out, err := exec.Command("git", "-C", app, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	env := append(os.Environ(), "HOME="+home, "USERPROFILE="+home, "HTTPS_PROXY=http://127.0.0.1:1")
	for _, args := range [][]string{{"init", "--repos-under", filepath.Join(home, "code")}, {"run", "--unattended", "--lang", "es"}} {
		cmd := exec.Command(bin, args...)
		cmd.Dir, cmd.Env = home, env
		_, _ = cmd.CombinedOutput()
	}
	dir := report.DefaultReportDirIn(home)
	raw, err := os.ReadFile(filepath.Join(dir, "data", "report.v2.json"))
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Findings []struct {
			Rule     string `json:"rule"`
			Severity string `json:"severity"`
			Params   struct {
				Agent string `json:"agent"`
			} `json:"params"`
			Evidence struct {
				Nodes []string `json:"nodes"`
			} `json:"evidence"`
		} `json:"findings"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	creds := map[string]bool{}
	byRule := map[string][]string{}
	for _, f := range v.Findings {
		if f.Rule != "cred_read_and_send" && f.Rule != "cred_readable" {
			continue
		}
		for _, n := range f.Evidence.Nodes {
			if strings.HasPrefix(n, "cred_") {
				creds[n] = true
			}
		}
		byRule[f.Rule+"/"+f.Severity] = append(byRule[f.Rule+"/"+f.Severity], f.Params.Agent)
	}
	t.Logf("credentials %v; agents by rule %v", creds, byRule)
	if len(creds) != 1 {
		t.Errorf("%d credentials, want the one password", len(creds))
	}
	if got := strings.Join(byRule["cred_read_and_send/red"], ","); got != "Claude Code,Grok Build (ex Cursor)" && got != "Grok Build (ex Cursor),Claude Code" {
		t.Errorf("cred_read_and_send agents %q, want Claude Code and Grok Build (ex Cursor)", got)
	}
	if got := strings.Join(byRule["cred_readable/yellow"], ","); got != "Codex" {
		t.Errorf("cred_readable agents %q, want Codex", got)
	}
	page, err := os.ReadFile(filepath.Join(dir, "report.es.html"))
	if err != nil {
		t.Fatal(err)
	}
	text := html.UnescapeString(string(page))
	for _, title := range []string{
		"La contraseña de una base de datos: al alcance de Claude Code y Grok Build (ex Cursor) sin preguntarte",
		"La contraseña de una base de datos: al alcance de Codex sin preguntarte",
	} {
		if !strings.Contains(text, title) {
			t.Errorf("the Spanish report has no problem %q", title)
		}
	}
}
