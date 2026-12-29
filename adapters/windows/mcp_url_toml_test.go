package windows

import (
	"path/filepath"
	"testing"

	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/platform"
)

const haURL = "https://homeassistant.local:8123/api/mcp"

// Codex reads url in [mcp_servers.<id>]: a remote server reaches the graph's
// servers with its url and the http transport; a stdio server keeps stdio.
func TestReadCodex_MCPServerURL(t *testing.T) {
	home := t.TempDir()
	codex := filepath.Join(home, ".codex")
	writeFileCodex(t, filepath.Join(codex, "config.toml"), "[mcp_servers.ha]\nurl = \""+haURL+"\"\n[mcp_servers.local]\ncommand = \"npx\"\nargs = [\"-y\", \"server@1.0.0\"]\n")
	scan := ReadCodex(home, envOf(map[string]string{"CODEX_HOME": codex}), nil, "")
	got := map[string]platform.MCPServer{}
	for _, s := range graph.CodexMCPServers(scan) {
		got[s.Name] = s
	}
	if s := got["ha"]; s.URL != haURL || s.Transport != "http" || s.Command != "" {
		t.Errorf("ha: %+v", s)
	}
	if s := got["local"]; s.URL != "" || s.Transport != "stdio" {
		t.Errorf("local: %+v", s)
	}
}

// Grok Build reads url in [mcp_servers.<id>] the same way.
func TestReadGrok_MCPServerURL(t *testing.T) {
	home := t.TempDir()
	grok := filepath.Join(home, ".grok")
	writeFileCodex(t, filepath.Join(grok, "config.toml"), "[mcp_servers.ha]\nurl = \""+haURL+"/assist\"\n[mcp_servers.local]\ncommand = \"uvx\"\n")
	scan := ReadGrok(home, envOf(map[string]string{"GROK_HOME": grok}), nil)
	got := map[string]platform.MCPServer{}
	for _, s := range graph.GrokMCPServers(scan) {
		got[s.Name] = s
	}
	if s := got["ha"]; s.URL != haURL+"/assist" || s.Transport != "http" {
		t.Errorf("ha: %+v", s)
	}
	if s := got["local"]; s.URL != "" || s.Transport != "stdio" {
		t.Errorf("local: %+v", s)
	}
}
