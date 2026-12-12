package graph_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/knowledge"
	"github.com/qtorb/rosmarops/internal/platform"
)

// CrossMCPCatalog (BV-117/BV-121): recognition of catalog MCP servers on the
// graph's mcp_server nodes by remote URL, package, image or URL suffix, with
// sandbox and read-only handling, and nothing on servers outside the catalog.

func catalogForTest(t *testing.T) knowledge.MCPCatalog {
	t.Helper()
	c, err := knowledge.LoadMCPCatalog()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// crossed builds a one-client graph from the servers, runs the catalog pass,
// and returns the ExternalAction of each mcp_server by its name.
func crossed(t *testing.T, servers []platform.MCPServer) map[string]*graph.ExternalActionMatch {
	t.Helper()
	f := graph.FromMCP(nil, servers, scanTime)
	g := graph.Build(f, graph.Provenance{EngineVersion: "t", RulesVersion: "0", KnowledgeVersion: "k", HostID: "host_x"}, scanTime)
	graph.CrossMCPCatalog(&g, servers, catalogForTest(t), scanTime)
	out := map[string]*graph.ExternalActionMatch{}
	for _, n := range g.Nodes {
		if n.Kind == graph.KindAgent && n.Type == graph.AgentMCPServer {
			out[n.Name] = n.ExternalAction
		}
	}
	return out
}

func cc(name, command, url string, args []string) platform.MCPServer {
	return platform.MCPServer{
		Client: "claude-code", Name: name, Command: command, Args: args, URL: url,
		ConfigPath: `C:\Users\a\.claude.json`, ConfigDir: `C:\Users\a\.claude`, Scope: platform.MCPScopeUser,
	}
}

func TestCrossMCPCatalog_Recognition(t *testing.T) {
	servers := []platform.MCPServer{
		cc("stripe", "", "https://mcp.stripe.com", nil),                                 // remote URL
		cc("pay", "npx", "", []string{"@paypal/mcp"}),                                   // package
		cc("gh", "", "", []string{"docker", "run", "ghcr.io/github/github-mcp-server"}), // image in args
		cc("shop", "", "https://shop.example.com/api/ucp/mcp", nil),                     // URL suffix
		cc("lin", "npx", "", []string{"mcp-remote", "https://mcp.linear.app/mcp"}),      // wrapped URL arg
		cc("sbx", "npx", "", []string{"@paypal/mcp-x"}),                                 // not the package
		cc("other", "", "https://example.com/mcp", nil),                                 // outside the catalog
		cc("paysbx", "", "https://mcp.sandbox.paypal.com", nil),                         // sandbox: no match
	}
	got := crossed(t, servers)
	want := map[string]struct {
		id, service, category string
	}{
		"stripe": {"stripe", "Stripe", "money"},
		"pay":    {"paypal", "PayPal", "money"},
		"gh":     {"github", "GitHub", "code_repo"},
		"shop":   {"shopify_checkout", "Shopify Checkout", "money"},
		"lin":    {"linear", "Linear", "issue_tracker"},
	}
	for name, w := range want {
		ea := got[name]
		if ea == nil {
			t.Errorf("%s: no match, want %s", name, w.id)
			continue
		}
		if ea.ID != w.id || ea.Service != w.service || ea.Category != w.category || !ea.Writes || ea.ReadOnly {
			t.Errorf("%s: %+v, want id=%s service=%s cat=%s writes=true readonly=false", name, ea, w.id, w.service, w.category)
		}
	}
	for _, name := range []string{"sbx", "other", "paysbx"} {
		if got[name] != nil {
			t.Errorf("%s: matched %+v, want none", name, got[name])
		}
	}
}

func TestCrossMCPCatalog_ReadOnly(t *testing.T) {
	servers := []platform.MCPServer{
		cc("ghro", "", "", []string{"docker", "run", "ghcr.io/github/github-mcp-server", "--read-only"}), // --read-only
		cc("sqro", "npx", "", []string{"square-mcp-server"}),                                             // DISALLOW_WRITES below
		cc("sbro", "", "https://mcp.supabase.com/mcp?read_only=true", nil),                               // query flag
		cc("linro", "", "https://mcp.linear.app/mcp/readonly", nil),                                      // /readonly path
	}
	servers[1].EnvKeys = []string{"DISALLOW_WRITES"}
	got := crossed(t, servers)
	for _, name := range []string{"ghro", "sqro", "sbro", "linro"} {
		ea := got[name]
		if ea == nil {
			t.Fatalf("%s: no match", name)
		}
		if !ea.ReadOnly {
			t.Errorf("%s: read_only=false, want true (%+v)", name, ea)
		}
	}
}

// Home Assistant's own MCP server is self-hosted: it is recognised by its
// path, with a Home Assistant host for the bare /api/mcp, and never by
// /api/mcp alone on another host (Microsoft Learn, a Vercel template, a
// person's own proxy).
func TestCrossMCPCatalog_HomeAssistant(t *testing.T) {
	servers := []platform.MCPServer{
		cc("local", "", "http://homeassistant.local:8123/api/mcp", nil),
		cc("nabu", "", "https://xxxx.ui.nabu.casa/api/mcp", nil),
		cc("assist", "", "https://casa.example.org/api/mcp/assist", nil),
		cc("sse", "", "http://192.168.1.10:8123/mcp_server/sse", nil),
		cc("msg", "", "http://192.168.1.10/mcp_server/messages/01ABC", nil),
		cc("all", "", "https://casa.example.org/api/mcp/homeassistant", nil),
		cc("knx", "", "http://10.0.0.2:8123/api/mcp/knx", nil),
		cc("wrapped", "npx", "", []string{"-y", "mcp-remote", "https://xxxx.ui.nabu.casa/api/mcp/"}),
		cc("learn", "", "https://learn.microsoft.com/api/mcp", nil),
		cc("vercel", "", "https://mi-app.vercel.app/api/mcp", nil),
		cc("proxy", "", "https://casa.example.org/api/mcp", nil),
		cc("lookalike", "", "https://evil-ui.nabu.casa.example.com/api/mcp", nil),
		cc("nabu-root", "", "https://ui.nabu.casa/api/mcp", nil),
		cc("mcpx", "", "http://homeassistant.local:8123/api/mcpx", nil),
		cc("assistx", "", "https://casa.example.org/api/mcp/assistant", nil),
	}
	got := crossed(t, servers)
	for _, name := range []string{"local", "nabu", "assist", "sse", "msg", "all", "knx", "wrapped"} {
		ea := got[name]
		if ea == nil {
			t.Errorf("%s: not recognised as Home Assistant", name)
			continue
		}
		if ea.ID != "home_assistant" || ea.Service != "Home Assistant" || ea.Category != "home" || !ea.Writes || ea.ReadOnly {
			t.Errorf("%s: %+v", name, ea)
		}
		// Only the Assist address reaches just the exposed entities.
		if want := map[bool]string{true: "exposed_only"}[name == "assist"]; ea.Limited != want {
			t.Errorf("%s: limited %q, want %q", name, ea.Limited, want)
		}
	}
	for _, name := range []string{"learn", "vercel", "proxy", "lookalike", "nabu-root", "mcpx", "assistx"} {
		if got[name] != nil {
			t.Errorf("%s: recognised as %+v, want nothing", name, got[name])
		}
	}
}

// The Assist address on a Home Assistant host meets two signals: the broad
// one (/api/mcp/ on port 8123) and the narrow one (/api/mcp/assist); the
// narrow one's limit wins.
func TestCrossMCPCatalog_HomeAssistantAssistOnLocalHost(t *testing.T) {
	got := crossed(t, []platform.MCPServer{cc("a", "", "http://homeassistant.local:8123/api/mcp/assist", nil)})
	if ea := got["a"]; ea == nil || ea.Limited != "exposed_only" {
		t.Fatalf("got %+v, want home_assistant limited to exposed_only", ea)
	}
}

// The full Home Assistant address never reaches the graph: the catalog match
// is in memory only, and an address is kept, as for every remote MCP server,
// only as its origin (by the destinations pass, not exercised here).
func TestCrossMCPCatalog_HomeAssistantOnlyOrigin(t *testing.T) {
	servers := []platform.MCPServer{
		cc("ha", "", "https://xxxx.ui.nabu.casa/api/mcp/assist?token=abc", nil),
		cc("ha2", "npx", "", []string{"mcp-remote", "http://homeassistant.local:8123/mcp_server/sse"}),
	}
	f := graph.FromMCP(nil, servers, scanTime)
	g := graph.Build(f, graph.Provenance{EngineVersion: "t", RulesVersion: "0", KnowledgeVersion: "k", HostID: "host_x"}, scanTime)
	graph.CrossMCPCatalog(&g, servers, catalogForTest(t), scanTime)
	raw, err := json.Marshal(g)
	if err != nil {
		t.Fatal(err)
	}
	out := string(raw)
	for _, leak := range []string{"/api/mcp", "/mcp_server", "assist", "token=abc", "home_assistant"} {
		if strings.Contains(out, leak) {
			t.Errorf("graph holds %q", leak)
		}
	}
	// Not vacuous: both servers were recognised.
	n := 0
	for _, node := range g.Nodes {
		if node.ExternalAction != nil && node.ExternalAction.ID == "home_assistant" {
			n++
		}
	}
	if n != 2 {
		t.Errorf("%d servers recognised, want 2", n)
	}
}
