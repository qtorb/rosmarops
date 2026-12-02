package integration_test

import (
	"io/fs"
	"os"
	"path/filepath"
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

// An archived MCP reference server, from the configuration file on disk to the
// finding. The fake computer is an fstest.MapFS; it is written to a temporary
// folder because the MCP readers read the real disk.
func TestArchivedReferenceServerFinding(t *testing.T) {
	for _, c := range []struct {
		name, server string
		archived     bool   // mcp_archived_reference_server
		unpinned     bool   // mcp_unpinned_launch
		eco, pkg     string // the archived finding's params
	}{
		{"puppeteer", `{"command": "npx", "args": ["-y", "@modelcontextprotocol/server-puppeteer"]}`, true, false, "npm", "@modelcontextprotocol/server-puppeteer"},
		{"sqlite", `{"command": "uvx", "args": ["mcp-server-sqlite", "--db-path", "/tmp/a.db"]}`, true, false, "pypi", "mcp-server-sqlite"},
		{"pinned", `{"command": "npx", "args": ["-y", "@modelcontextprotocol/server-github@2025.4.8"]}`, true, false, "npm", "@modelcontextprotocol/server-github"},
		{"git", `{"command": "npx", "args": ["@modelcontextprotocol/server-git"]}`, false, true, "", ""},
		{"other", `{"command": "npx", "args": ["-y", "@upstash/context7-mcp"]}`, false, true, "", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			computer := fstest.MapFS{
				".claude.json": {Data: []byte(`{"mcpServers": {"` + c.name + `": ` + c.server + `}}`)},
			}
			home := t.TempDir()
			if err := fs.WalkDir(computer, ".", func(p string, d fs.DirEntry, err error) error {
				if err != nil || d.IsDir() {
					return err
				}
				b, err := fs.ReadFile(computer, p)
				if err != nil {
					return err
				}
				return os.WriteFile(filepath.Join(home, p), b, 0o600)
			}); err != nil {
				t.Fatal(err)
			}
			servers, src := windows.ReadClaudeJSON(filepath.Join(home, ".claude.json"))
			if len(servers) != 1 {
				t.Fatalf("servers %+v (%+v)", servers, src)
			}
			now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
			res, err := pipeline.Assemble(pipeline.Input{
				MCP:        platform.MCPScan{Servers: servers, Sources: []platform.MCPSource{src}},
				Provenance: graph.Provenance{EngineVersion: "0.22.1-test", RulesVersion: graph.RulesVersion, KnowledgeVersion: graph.KnowledgeVersion, HostID: graph.HostID(fmSalt)},
				Salt:       fmSalt, Home: home, Now: now,
			})
			if err != nil {
				t.Fatalf("Assemble: %v", err)
			}
			bases, err := knowledge.All()
			if err != nil {
				t.Fatal(err)
			}
			out := rules.Evaluate(rules.Input{Graph: res.Graph, Base: bases[knowledge.ClaudeCodeProduct], Bases: bases, Home: home, Now: now})
			var archived, unpinned []rules.Finding
			for _, f := range out.Findings {
				switch f.Rule {
				case rules.RuleMCPArchivedReferenceServer:
					archived = append(archived, f)
				case rules.RuleMCPUnpinnedLaunch:
					unpinned = append(unpinned, f)
				}
			}
			if (len(archived) == 1) != c.archived || len(archived) > 1 {
				t.Fatalf("archived findings %+v", archived)
			}
			if (len(unpinned) == 1) != c.unpinned || len(unpinned) > 1 {
				t.Errorf("unpinned findings %+v", unpinned)
			}
			if !c.archived {
				return
			}
			f := archived[0]
			if f.Severity != rules.SeverityYellow || f.Confidence != rules.ConfidenceHigh || f.Radius != rules.RadiusAnyProject ||
				f.Params.Agent != "Claude Code" || f.Params.Server != c.name || f.Params.Package != c.pkg || f.Params.Ecosystem != c.eco {
				t.Errorf("finding %+v", f)
			}
		})
	}
}
