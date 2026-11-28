package trust_test

import (
	"html"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/pipeline"
	"github.com/qtorb/rosmarops/internal/platform"
	"github.com/qtorb/rosmarops/internal/report"
	"github.com/qtorb/rosmarops/internal/scan/credfiles"
	"github.com/qtorb/rosmarops/internal/scan/secrets"
)

// BV-316: a Google API key (AIza…, used for the Gemini API) is recognised by
// its value wherever RosmarOps already reads: a project's .env, ~/.gemini/.env
// and an MCP server's env. In the three it is an api_key of the service
// google, never a generic secret, and only its four first and four last
// characters are ever shown.
func TestBV316GoogleKeyWhereAlreadyRead(t *testing.T) {
	home, repo := t.TempDir(), t.TempDir()
	projectKey := fakeGoogleKey
	geminiKey := "AIza" + "SyGEMI" + strings.Repeat("H", 25) + "NIEV"
	mcpKey := "AIza" + "SyMCPS" + strings.Repeat("J", 25) + "ERVR"
	for p, c := range map[string]string{
		filepath.Join(repo, ".env"):            "GEMINI_API_KEY=" + projectKey + "\n",
		filepath.Join(home, ".gemini", ".env"): "GOOGLE_API_KEY=" + geminiKey + "\n",
	} {
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(c), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	credScan := credfiles.Collect(home, []string{repo}, func(string) (string, bool) { return "", false })
	cfg := filepath.Join(home, ".claude.json")
	server := platform.MCPServer{
		Client: "claude-code", Name: "gemini", Command: "npx", Args: []string{}, ConfigPath: cfg, ConfigDir: filepath.Join(home, ".claude"), LoadsMCP: true,
		EnvKeys: []string{"GEMINI_API_KEY"}, Env: []platform.EnvVar{{Key: "GEMINI_API_KEY", Value: secrets.NewSecretValue(mcpKey)}},
	}
	f, _, err := graph.FromScans(platform.MCPScan{Servers: []platform.MCPServer{server}}, platform.ClaudeSettingsScan{}, credScan, []byte("0123456789abcdef0123456789abcdef"), fcNow)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		filepath.Join(repo, ".env"):            projectKey,
		filepath.Join(home, ".gemini", ".env"): geminiKey,
		cfg:                                    mcpKey,
	}
	found := map[string]bool{}
	for _, n := range f.Nodes {
		if n.Kind != graph.KindCredential {
			continue
		}
		for _, loc := range n.Locations {
			file := graph.ParseLocation(loc)
			if _, ok := want[file]; !ok {
				continue
			}
			found[file] = true
			if n.Service != "google" || n.Type != graph.CredentialAPIKey || n.SecretByName {
				t.Errorf("%s: service %q type %q by name %v, want google api_key by value", file, n.Service, n.Type, n.SecretByName)
			}
		}
		for _, v := range want {
			if strings.Contains(n.Fingerprint+strings.Join(n.Locations, " "), v) {
				t.Errorf("a key reached the node: %+v", n)
			}
		}
	}
	for file := range want {
		if !found[file] {
			t.Errorf("%s: no credential", file)
		}
	}
}

// The value pattern takes the key alone, with Google's own example shape, and
// leaves what only looks like one.
func TestBV316GooglePatternShape(t *testing.T) {
	patterns := secrets.BuiltinPatterns()
	match := func(s string) []secrets.SecretMatch {
		var out []secrets.SecretMatch
		for _, m := range secrets.Match([]byte(s), patterns) {
			if m.PatternID == "google_api_key" {
				out = append(out, m)
			}
		}
		return out
	}
	for _, s := range []string{
		"GEMINI_API_KEY=" + fakeGoogleKey,
		`"key": "` + fakeGoogleKey + `"`,
		"key=" + fakeGoogleKey[:38] + "-",
	} {
		m := match(s)
		if len(m) != 1 || !strings.HasPrefix(m[0].RedactedPreview, "AIza ... ") {
			t.Errorf("%q: %+v", s, m)
		}
	}
	if m := match("GEMINI_API_KEY=" + fakeGoogleKey); m[0].RedactedPreview != "AIza ... LEAK" {
		t.Errorf("preview %q, want the first four, « ... » and the last four", m[0].RedactedPreview)
	}
	for _, s := range []string{
		"AIza" + strings.Repeat("x", 34),           // one short
		"xAIza" + strings.Repeat("x", 35),          // inside a longer word
		"AIza.Syabcdefghijklmnopqrstuvwxyz0123456", // a character a key does not have
	} {
		if m := match(s); len(m) != 0 {
			t.Errorf("%q is not a Google key: %+v", s, m)
		}
	}
}

// In the HTML report a Google key is «Your Google key» and has the model
// keys' impact, in ES and EN (BV-316, texts signed with block 238).
func TestBV316GoogleKeyInHTML(t *testing.T) {
	user := platform.ClaudeSettingsFile{Scope: platform.MCPScopeUser, ConfigPath: fcClaudeDir + "/settings.json", ConfigDir: fcClaudeDir, Status: platform.MCPSourceRead}
	settings := r2Settings(user)
	g := r2Assemble(t, pipeline.Input{
		Settings:     settings,
		CredFiles:    platform.CredentialFileScan{Entries: []platform.CredentialEntry{{Path: fcRepo + "/.env", Line: 1, Key: "GEMINI_API_KEY", Value: secrets.NewSecretValue(fakeGoogleKey)}}},
		Instructions: platform.InstructionScan{Files: r2Instr("claude-code", fcClaudeDir)},
	})
	v := r2BuildV2(t, &g, &settings, nil)
	found := false
	for _, f := range v.Findings {
		if f.Params.Service == "google" {
			found = true
		}
	}
	if !found {
		t.Fatal("no finding of the Google key")
	}
	for lang, want := range map[string][2]string{
		"es": {"Tu clave de Google", "Con ella alguien puede gastar a tu cuenta."},
		"en": {"Your Google key", "With it anyone can spend on your account."},
	} {
		cat, err := catalog.Load(lang)
		if err != nil {
			t.Fatal(err)
		}
		if cat.Text("html.cred.google.name", nil) != want[0] || cat.Text("html.cred.model_api.impact", nil) != want[1] {
			t.Fatalf("%s: catalog texts %q %q", lang, cat.Text("html.cred.google.name", nil), cat.Text("html.cred.model_api.impact", nil))
		}
		page := report.RenderHTML(v, cat, fcHome, time.UTC)
		for _, s := range want {
			if !strings.Contains(page, html.EscapeString(s)) {
				t.Errorf("%s: the page lacks %q", lang, s)
			}
		}
		if strings.Contains(page, html.EscapeString(cat.Text("html.cred.generic.impact", nil))) {
			t.Errorf("%s: the Google key still shows the generic impact", lang)
		}
	}
}
