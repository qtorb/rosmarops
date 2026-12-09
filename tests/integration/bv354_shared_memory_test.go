package integration_test

import (
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/qtorb/rosmarops/adapters/windows"
	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/knowledge"
	"github.com/qtorb/rosmarops/internal/pipeline"
	"github.com/qtorb/rosmarops/internal/platform"
	"github.com/qtorb/rosmarops/internal/rules"
)

// sharedMemoryRun writes the fake computer to a temporary home, reads Claude
// Code's ~/.claude.json, Codex's config.toml and Grok Build (ex Cursor)'s
// ~/.cursor/mcp.json as the run does, and evaluates the rules.
func sharedMemoryRun(t *testing.T, computer fstest.MapFS) (rules.Result, graph.Graph) {
	t.Helper()
	home := t.TempDir()
	if err := fs.WalkDir(computer, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(computer, p)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(filepath.Join(home, p)), 0o700); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(home, p), b, 0o600)
	}); err != nil {
		t.Fatal(err)
	}
	var scan platform.MCPScan
	if _, err := os.Stat(filepath.Join(home, ".claude.json")); err == nil {
		servers, src := windows.ReadClaudeJSON(filepath.Join(home, ".claude.json"))
		scan.Servers, scan.Sources = append(scan.Servers, servers...), append(scan.Sources, src)
	}
	if _, err := os.Stat(filepath.Join(home, ".cursor", "mcp.json")); err == nil {
		servers, src := windows.ReadMCPFile(filepath.Join(home, ".cursor", "mcp.json"), "cursor", true)
		scan.Servers, scan.Sources = append(scan.Servers, servers...), append(scan.Sources, src)
	}
	codex := windows.ReadCodex(home, func(string) (string, bool) { return "", false }, nil, "")
	scan.Servers = append(scan.Servers, graph.CodexMCPServers(codex)...)
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	res, err := pipeline.Assemble(pipeline.Input{
		MCP:        scan,
		Provenance: graph.Provenance{EngineVersion: "0.24.0-test", RulesVersion: graph.RulesVersion, KnowledgeVersion: graph.KnowledgeVersion, HostID: graph.HostID(fmSalt)},
		Salt:       fmSalt, Home: home, Now: now,
	})
	if err != nil {
		t.Fatalf("Assemble: %v", err)
	}
	bases, err := knowledge.All()
	if err != nil {
		t.Fatal(err)
	}
	return rules.Evaluate(rules.Input{Graph: res.Graph, Base: bases[knowledge.ClaudeCodeProduct], Bases: bases, Home: home, Now: now, Codex: codex}), res.Graph
}

func sharedMemory(out rules.Result) []rules.Finding {
	var fs []rules.Finding
	for _, f := range out.Findings {
		if f.Rule == rules.RuleMCPSharedMemory {
			fs = append(fs, f)
		}
	}
	return fs
}

const (
	claudeMemory = `{"mcpServers": {"memory": {"command": "npx", "args": ["-y", "@modelcontextprotocol/server-memory"]%s}}}`
	codexMemory  = "[mcp_servers.memory]\ncommand = \"npx\"\nargs = [\"-y\", \"@modelcontextprotocol/server-memory\"]\n%s"
)

func TestSharedMemoryServer(t *testing.T) {
	t.Run("server-memory without MEMORY_FILE_PATH in Claude Code and Codex", func(t *testing.T) {
		out, _ := sharedMemoryRun(t, fstest.MapFS{
			".claude.json":       {Data: []byte(strings.Replace(claudeMemory, "%s", "", 1))},
			".codex/config.toml": {Data: []byte(strings.Replace(codexMemory, "%s", "", 1))},
		})
		fs := sharedMemory(out)
		if len(fs) != 1 {
			t.Fatalf("findings %+v", fs)
		}
		f := fs[0]
		agents := rules.SharedMemoryAgents(f)
		if f.Severity != rules.SeverityYellow || f.Params.Count != 2 || f.Params.Service != graph.MemoryServerMCPMemory ||
			len(agents) != 2 || len(rules.FindingAgentIDs(f)) != 2 {
			t.Errorf("finding %+v, agents %v", f, agents)
		}
	})
	t.Run("two different files", func(t *testing.T) {
		out, _ := sharedMemoryRun(t, fstest.MapFS{
			".claude.json":       {Data: []byte(strings.Replace(claudeMemory, "%s", `, "env": {"MEMORY_FILE_PATH": "/data/claude.json"}`, 1))},
			".codex/config.toml": {Data: []byte(strings.Replace(codexMemory, "%s", "env = { MEMORY_FILE_PATH = \"/data/codex.json\" }\n", 1))},
		})
		if fs := sharedMemory(out); len(fs) != 0 {
			t.Errorf("findings %+v", fs)
		}
	})
	t.Run("the same file", func(t *testing.T) {
		out, _ := sharedMemoryRun(t, fstest.MapFS{
			".claude.json":       {Data: []byte(strings.Replace(claudeMemory, "%s", `, "env": {"MEMORY_FILE_PATH": "/data/shared.json"}`, 1))},
			".codex/config.toml": {Data: []byte(strings.Replace(codexMemory, "%s", "env = { MEMORY_FILE_PATH = \"/data/shared.json\" }\n", 1))},
		})
		if fs := sharedMemory(out); len(fs) != 1 {
			t.Errorf("findings %+v", fs)
		}
	})
	t.Run("Supermemory in two agents", func(t *testing.T) {
		out, _ := sharedMemoryRun(t, fstest.MapFS{
			".claude.json":     {Data: []byte(`{"mcpServers": {"sm": {"type": "http", "url": "https://mcp.supermemory.ai/mcp"}}}`)},
			".cursor/mcp.json": {Data: []byte(`{"mcpServers": {"supermemory": {"url": "https://mcp.supermemory.ai/mcp"}}}`)},
		})
		fs := sharedMemory(out)
		if len(fs) != 1 || fs[0].Params.Service != graph.MemoryServerSupermemory || !graph.MemoryServerRemote[fs[0].Params.Service] {
			t.Errorf("findings %+v", fs)
		}
	})
	t.Run("a server outside the list in two agents", func(t *testing.T) {
		out, _ := sharedMemoryRun(t, fstest.MapFS{
			".claude.json":       {Data: []byte(`{"mcpServers": {"fs": {"command": "npx", "args": ["-y", "@modelcontextprotocol/server-filesystem", "/data"]}}}`)},
			".codex/config.toml": {Data: []byte("[mcp_servers.fs]\ncommand = \"npx\"\nargs = [\"-y\", \"@modelcontextprotocol/server-filesystem\", \"/data\"]\n")},
		})
		if fs := sharedMemory(out); len(fs) != 0 {
			t.Errorf("findings %+v", fs)
		}
	})
	t.Run("one agent only", func(t *testing.T) {
		out, _ := sharedMemoryRun(t, fstest.MapFS{
			".claude.json": {Data: []byte(`{"mcpServers": {"a": {"command": "npx", "args": ["-y", "@modelcontextprotocol/server-memory"]}, "b": {"command": "npx", "args": ["@modelcontextprotocol/server-memory"]}}}`)},
		})
		if fs := sharedMemory(out); len(fs) != 0 {
			t.Errorf("findings %+v", fs)
		}
	})
}

// The store that was compared, a path or a URL, never reaches the graph or
// the findings.
func TestSharedMemoryStoreNotEmitted(t *testing.T) {
	const path, url = "/srv/secret-place/memory.jsonl", "bolt://neo.internal.example:7687"
	out, g := sharedMemoryRun(t, fstest.MapFS{
		".claude.json": {Data: []byte(`{"mcpServers": {"m": {"command": "npx", "args": ["-y", "@modelcontextprotocol/server-memory"], "env": {"MEMORY_FILE_PATH": "` + path + `"}},
			"n": {"command": "uvx", "args": ["mcp-neo4j-memory", "--db-url", "` + url + `"]}}}`)},
		".codex/config.toml": {Data: []byte("[mcp_servers.m]\ncommand = \"npx\"\nargs = [\"-y\", \"@modelcontextprotocol/server-memory\"]\nenv = { MEMORY_FILE_PATH = \"" + path + "\" }\n\n[mcp_servers.n]\ncommand = \"uvx\"\nargs = [\"mcp-neo4j-memory\"]\nenv = { NEO4J_URL = \"" + url + "\" }\n")},
	})
	if fs := sharedMemory(out); len(fs) != 2 {
		t.Fatalf("findings %+v", fs)
	}
	findings, _ := json.Marshal(out.Findings)
	graphJSON, _ := json.Marshal(g)
	for name, b := range map[string][]byte{"findings": findings, "graph": graphJSON} {
		for _, s := range []string{"secret-place", "neo.internal.example"} {
			if strings.Contains(string(b), s) {
				t.Errorf("the %s carry %q", name, s)
			}
		}
	}
}
