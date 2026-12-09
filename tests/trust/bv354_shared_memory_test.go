package trust_test

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/knowledge"
	"github.com/qtorb/rosmarops/internal/memory"
	"github.com/qtorb/rosmarops/internal/pipeline"
	"github.com/qtorb/rosmarops/internal/platform"
	"github.com/qtorb/rosmarops/internal/report"
	"github.com/qtorb/rosmarops/internal/rules"
	"github.com/qtorb/rosmarops/internal/scan/secrets"
)

// A shared memory server is found by comparing where each agent's server keeps
// its store, but no output carries what was compared: not the file's path, not
// the database's address, not the OpenMemory user. The finding itself is on
// the report.
func TestSharedMemoryStoreInNoOutput(t *testing.T) {
	home := filepath.Join(t.TempDir(), "Users", "memuser")
	const (
		filePath = "/srv/memPATHSECRET/memory.jsonl"
		dbHost   = "neoHOSTSECRET.example"
		omUser   = "omUSERSECRET"
	)
	salt := []byte("0123456789abcdef0123456789abcdef")
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	base, err := knowledge.ClaudeCode()
	if err != nil {
		t.Fatal(err)
	}
	type client struct{ product, dir, file string }
	clients := []client{
		{"claude-code", filepath.Join(home, ".claude"), filepath.Join(home, ".claude.json")},
		{"cursor", filepath.Join(home, ".cursor"), filepath.Join(home, ".cursor", "mcp.json")},
	}
	var scan platform.MCPScan
	for _, c := range clients {
		scan.Sources = append(scan.Sources, platform.MCPSource{Platform: c.product, ConfigPath: c.file, ConfigDir: c.dir, Status: platform.MCPSourceRead, LoadsMCP: true})
		mk := func(name string, s platform.MCPServer) platform.MCPServer {
			s.Client, s.Name, s.ConfigPath, s.ConfigDir, s.LoadsMCP, s.Scope = c.product, name, c.file, c.dir, true, platform.MCPScopeUser
			return s
		}
		scan.Servers = append(scan.Servers,
			mk("memory", platform.MCPServer{
				Command: "npx", Args: []string{"-y", "@modelcontextprotocol/server-memory"},
				EnvKeys: []string{"MEMORY_FILE_PATH"}, Env: []platform.EnvVar{{Key: "MEMORY_FILE_PATH", Value: secrets.NewSecretValue(filePath)}},
			}),
			mk("graph", platform.MCPServer{Command: "uvx", Args: []string{"mcp-neo4j-memory", "--db-url", "bolt://" + dbHost + ":7687"}}),
			mk("openmemory", platform.MCPServer{Transport: "http", URL: "http://localhost:8765/mcp/" + c.product + "/sse/" + omUser}),
		)
	}
	frag, err := graph.FromMCPScan(scan, salt, now)
	if err != nil {
		t.Fatal(err)
	}
	g, err := pipeline.BuildGraph(frag, pipeline.GraphOpts{Provenance: graph.Provenance{EngineVersion: "t", RulesVersion: graph.RulesVersion, KnowledgeVersion: graph.KnowledgeVersion, HostID: graph.HostID(salt)}, Now: now, SkipInfer: true})
	if err != nil {
		t.Fatal(err)
	}
	v, _ := report.BuildV2(report.V2Input{
		Graph: &g, GraphSHA256: strings.Repeat("0", 64), Base: base,
		V1: report.Build("0.1.0-dev", nil, nil, 0, 0, 0, 0, nil), GeneratedAt: now, Memory: memory.File{}, Salt: salt, Home: home,
	})
	shared := 0
	for _, f := range v.Findings {
		if f.Rule == rules.RuleMCPSharedMemory {
			shared++
		}
	}
	if shared != 3 {
		t.Fatalf("%d shared memory findings, want 3 — the test would be vacuous", shared)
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
	if sv, err := report.BuildSpaceView(v, nil, home, "0.24.0"); err == nil {
		raw, _ := report.RenderSpaceViewJSON(sv)
		outputs["space view"] = string(raw)
	}
	for which, out := range outputs {
		for _, s := range []string{"memPATHSECRET", dbHost, omUser} {
			if strings.Contains(out, s) {
				t.Errorf("%s carries %q", which, s)
			}
		}
	}
	if !strings.Contains(outputs["en/HTML"], "share the same memory server, Memory.") {
		t.Error("the English HTML report lacks the finding's sentence")
	}
}
