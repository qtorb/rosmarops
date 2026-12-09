package windows

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/qtorb/rosmarops/internal/platform"
)

// The web tools' switches are read from each agent's own file, with the shape
// its documentation or code gives them.

func bv359Write(t *testing.T, name, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// Grok Build CLI: the top-level disable_web_search and [features] web_fetch,
// from the user layer; a project layer keeps neither.
func TestBV359ReadGrokWebSwitches(t *testing.T) {
	p := bv359Write(t, "config.toml", `disable_web_search = true

[features]
web_fetch = true
`)
	l := readGrokLayer(p, platform.GrokLayerUser, "", false)
	if l.Status != platform.MCPSourceRead || !l.DisableWebSearch || l.WebFetch == nil || !*l.WebFetch {
		t.Errorf("user layer: %+v", l)
	}
	if l := readGrokLayer(p, platform.GrokLayerProject, "/repo", true); l.DisableWebSearch || l.WebFetch != nil {
		t.Errorf("project layer kept the switches: %v %v", l.DisableWebSearch, l.WebFetch)
	}
	l = readGrokLayer(bv359Write(t, "config.toml", "[ui]\npermission_mode = \"ask\"\n"), platform.GrokLayerUser, "", false)
	if l.DisableWebSearch || l.WebFetch != nil {
		t.Errorf("absent switches read as set: %v %v", l.DisableWebSearch, l.WebFetch)
	}
}

// Gemini CLI: tools.exclude and tools.core; an empty tools.core is set.
func TestBV359ReadGeminiTools(t *testing.T) {
	l := readGeminiLayer(bv359Write(t, "settings.json", `{
  // JSONC, as Gemini CLI writes it
  "tools": { "exclude": ["google_web_search"], "core": ["read_file"] }
}`), platform.GeminiLayerUser, "")
	if !slices.Equal(l.ToolsExclude, []string{"google_web_search"}) || !l.HasToolsCore || !slices.Equal(l.ToolsCore, []string{"read_file"}) {
		t.Errorf("tools: exclude %v core %v (%v)", l.ToolsExclude, l.ToolsCore, l.HasToolsCore)
	}
	l = readGeminiLayer(bv359Write(t, "settings.json", `{"tools": {"core": []}}`), platform.GeminiLayerUser, "")
	if !l.HasToolsCore || len(l.ToolsCore) != 0 {
		t.Errorf("empty core: %v (%v)", l.ToolsCore, l.HasToolsCore)
	}
	l = readGeminiLayer(bv359Write(t, "settings.json", `{"tools": {"allowed": ["run_shell_command"]}}`), platform.GeminiLayerUser, "")
	if l.HasToolsCore || l.ToolsExclude != nil {
		t.Errorf("absent: core %v exclude %v", l.HasToolsCore, l.ToolsExclude)
	}
}

// Copilot: chat.tools.urls.autoApprove keeps the patterns whose request is
// approved (true, or approveRequest true), in file order.
func TestBV359ReadCopilotURLAutoApprove(t *testing.T) {
	l := readCopilotSettings(bv359Write(t, "settings.json", `{
  "chat.tools.urls.autoApprove": {
    "https://*": true,
    "https://docs.github.com": { "approveRequest": true, "approveResponse": false },
    "https://example.com": false,
    "https://response.only": { "approveResponse": true },
    "https://malformed": "yes"
  }
}`), platform.CopilotLayerUser, "")
	if want := []string{"https://*", "https://docs.github.com"}; !slices.Equal(l.URLAutoApprove, want) {
		t.Errorf("patterns %v, want %v", l.URLAutoApprove, want)
	}
	if l := readCopilotSettings(bv359Write(t, "settings.json", `{"chat.tools.urls.autoApprove": []}`), platform.CopilotLayerUser, ""); l.URLAutoApprove != nil {
		t.Errorf("a list read as patterns: %v", l.URLAutoApprove)
	}
}

// Hermes: agent.disabled_toolsets, lowercased.
func TestBV359ReadHermesDisabledToolsets(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(p, []byte("agent:\n  disabled_toolsets:\n    - web\n    - Browser\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, _ := readHermesConfig(p, dir)
	if !slices.Equal(cfg.DisabledToolsets, []string{"web", "browser"}) {
		t.Errorf("disabled toolsets %v", cfg.DisabledToolsets)
	}
}

// Codex: web_search, lowercased; absent is "".
func TestBV359ReadCodexWebSearch(t *testing.T) {
	if l := readCodexLayer(bv359Write(t, "config.toml", "web_search = \"live\"\n"), platform.CodexLayerUser, "", t.TempDir()); l.WebSearch != "live" {
		t.Errorf("web_search %q, want live", l.WebSearch)
	}
	if l := readCodexLayer(bv359Write(t, "config.toml", "sandbox_mode = \"read-only\"\n"), platform.CodexLayerUser, "", t.TempDir()); l.WebSearch != "" {
		t.Errorf("absent web_search read as %q", l.WebSearch)
	}
}

// A construct outside the YAML subset elsewhere in Hermes's agent section
// leaves the switch unread (web counted as on) without failing the file.
func TestBV359HermesAgentSectionOutsideSubset(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "config.yaml")
	body := "approvals:\n  mode: manual\nagent:\n  disabled_toolsets: [web]\n  personality: &p |\n    multi\n    line\n"
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, _ := readHermesConfig(p, dir)
	if cfg.Status != platform.MCPSourceRead || cfg.ApprovalMode != "manual" || cfg.DisabledToolsets != nil {
		t.Errorf("status %v mode %q toolsets %v", cfg.Status, cfg.ApprovalMode, cfg.DisabledToolsets)
	}
}
