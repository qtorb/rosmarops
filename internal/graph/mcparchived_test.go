package graph

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/platform"
)

// The 13 archived reference servers are recognised when a package launcher
// names them, with or without a version; Git, the Docker images, local paths
// and shell wrappers are not.
func TestArchivedReferenceOf(t *testing.T) {
	for _, c := range []struct {
		cmd, args string
		eco, pkg  string // "" when not archived
	}{
		{"npx", "-y @modelcontextprotocol/server-puppeteer", "npm", "@modelcontextprotocol/server-puppeteer"},
		{"npx", "-y @modelcontextprotocol/server-github@2025.4.8", "npm", "@modelcontextprotocol/server-github"},
		{"npx", "-y @modelcontextprotocol/server-postgres postgresql://localhost/db", "npm", "@modelcontextprotocol/server-postgres"},
		{"npx.cmd", "-y @ModelContextProtocol/Server-Slack", "npm", "@modelcontextprotocol/server-slack"},
		{"cmd", "/c npx -y @modelcontextprotocol/server-brave-search", "npm", "@modelcontextprotocol/server-brave-search"},
		{"npx", "--package=@modelcontextprotocol/server-gdrive mcp-server-gdrive", "npm", "@modelcontextprotocol/server-gdrive"},
		{"bunx", "@modelcontextprotocol/server-redis@latest", "npm", "@modelcontextprotocol/server-redis"},
		{"pnpm", "dlx @modelcontextprotocol/server-gitlab", "npm", "@modelcontextprotocol/server-gitlab"},
		{"npx", "-y @modelcontextprotocol/server-everart", "npm", "@modelcontextprotocol/server-everart"},
		{"npx", "-y @modelcontextprotocol/server-google-maps", "npm", "@modelcontextprotocol/server-google-maps"},
		{"npx", "-y @modelcontextprotocol/server-aws-kb-retrieval", "npm", "@modelcontextprotocol/server-aws-kb-retrieval"},
		{"uvx", "mcp-server-sqlite --db-path /tmp/x.db", "pypi", "mcp-server-sqlite"},
		{"uvx", "mcp-server-sentry==2025.1.14 --auth-token T", "pypi", "mcp-server-sentry"},
		{"uvx", "MCP_Server_SQLite", "pypi", "mcp-server-sqlite"},
		{"pipx", "run mcp-server-sentry", "pypi", "mcp-server-sentry"},
		// Not archived, or not launched by package name.
		{"npx", "-y @modelcontextprotocol/server-git", "", ""},
		{"uvx", "mcp-server-git", "", ""},
		{"npx", "-y @modelcontextprotocol/server-filesystem /tmp", "", ""},
		{"npx", "-y @zencoderai/slack-mcp-server", "", ""},
		{"docker", "run -i --rm mcp/github", "", ""},
		{"node", "/home/u/servers/src/github/dist/index.js", "", ""},
		{"bash", "-c npx -y @modelcontextprotocol/server-github", "", ""},
		{"mcp-server-github", "", "", ""},
		{"npx", "./src/puppeteer/dist/index.js", "", ""},
		{"pipx", "install mcp-server-sqlite", "", ""},
	} {
		srv := platform.MCPServer{Command: c.cmd, Args: strings.Fields(c.args)}
		a, ok := ArchivedReferenceOf(srv)
		if ok != (c.pkg != "") || a.Ecosystem != c.eco || a.Package != c.pkg {
			t.Errorf("%s %s: got %+v %v, want %s %s", c.cmd, c.args, a, ok, c.eco, c.pkg)
		}
	}
	if len(archivedNPM)+len(archivedPyPI) != 13 {
		t.Errorf("%d archived packages, want 13", len(archivedNPM)+len(archivedPyPI))
	}
}

// MarkArchivedReference marks the loaded server's node, in memory only; a
// server not loaded is not marked.
func TestMarkArchivedReference(t *testing.T) {
	on := platform.MCPServer{Client: "claude-code", Name: "pup", Command: "npx", Args: []string{"-y", "@modelcontextprotocol/server-puppeteer"}, ConfigPath: "/h/.claude.json", ConfigDir: "/h/.claude", LoadsMCP: true}
	off := on
	off.Name, off.LoadsMCP = "pup2", false
	g := Graph{Nodes: []Node{{ID: serverID(on), Kind: KindAgent, Type: AgentMCPServer}, {ID: serverID(off), Kind: KindAgent, Type: AgentMCPServer}}}
	MarkArchivedReference(&g, []platform.MCPServer{on, off})
	if a := g.Nodes[0].ArchivedReference; a == nil || a.Package != "@modelcontextprotocol/server-puppeteer" || a.Ecosystem != "npm" {
		t.Errorf("archived %+v", a)
	}
	if g.Nodes[1].ArchivedReference != nil {
		t.Errorf("a server not loaded marked: %+v", g.Nodes[1].ArchivedReference)
	}
	raw, err := json.Marshal(g.Nodes[0])
	if err != nil || strings.Contains(string(raw), "puppeteer") {
		t.Errorf("the mark reached the encoding: %s %v", raw, err)
	}
}
