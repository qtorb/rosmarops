package trust_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/platform"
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
