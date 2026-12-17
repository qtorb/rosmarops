package report

import (
	"reflect"
	"testing"
	"time"

	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/knowledge"
)

// A graph read back from its file does not keep an MCP server's catalog
// match: the map still draws the server as its catalog service, named by
// the review's mcp_external_action finding, the same as the page drew it.
func TestWindowMapCatalogServiceFromTheFinding(t *testing.T) {
	product := knowledge.ClaudeCodeProduct
	client := "agent_client_" + product
	at := time.Date(2026, 10, 24, 12, 0, 0, 0, time.UTC)
	nodes := []graph.Node{
		{ID: client, Kind: graph.KindAgent, Type: graph.AgentAIClient, Name: product, Platform: product, ConfigPath: "/home/a/." + product, DiscoveredAt: at.Format(time.RFC3339)},
		{
			ID: "mcp_stripe", Kind: graph.KindAgent, Type: graph.AgentMCPServer, Name: "stripe", Platform: product, ConfigPath: "/home/a/mcp.json",
			ExternalAction: &graph.ExternalActionMatch{ID: "stripe", Service: "Stripe", Category: "money", Writes: true},
		},
		{ID: "cap_mode", Kind: graph.KindCapability, Type: graph.CapPermissionMode, Approval: graph.ApprovalAllow, TargetScope: "auto", InForce: true, Basis: graph.BasisProductDefault},
	}
	edges := []graph.Edge{
		{ID: "loads_stripe", Type: graph.EdgeLoads, From: client, To: "mcp_stripe", Source: "/home/a/mcp.json", Certainty: graph.CertaintyObserved, AppliesIn: "user"},
		{ID: "has_mode", Type: graph.EdgeHas, From: client, To: "cap_mode"},
	}
	g := graph.Graph{Nodes: nodes, Edges: edges}
	base, err := knowledge.ClaudeCode()
	if err != nil {
		t.Fatal(err)
	}
	v, _ := BuildV2(V2Input{Graph: &g, GraphSHA256: "ab", Base: base, V1: Build("t", nil, nil, 0, 0, 0, 0, nil), GeneratedAt: at})
	c := mapCtx(t, nil)
	c.v = v
	page, ok := c.buildMap()
	if !ok {
		t.Fatal("no map")
	}

	// The same review as the window reads it back: no catalog match on the
	// server node.
	back := v
	back.mapNodes = map[string]graph.Node{}
	for id, n := range v.mapNodes {
		n.ExternalAction = nil
		back.mapNodes[id] = n
	}
	back.mapServices = mcpServicesOf(back, back.mapNodes)
	if s := back.mapServices["mcp_stripe"]; s.Service != "Stripe" || s.Category != "money" {
		t.Fatalf("service of the server: %+v", s)
	}
	c.v = back
	win, ok := c.buildMap()
	if !ok {
		t.Fatal("no map read back")
	}
	if !reflect.DeepEqual(page.Outside, win.Outside) || !reflect.DeepEqual(page.Drawn, win.Drawn) {
		t.Errorf("read back, the map differs:\npage   %+v %+v\nwindow %+v %+v", page.Outside, page.Drawn, win.Outside, win.Drawn)
	}
	found := false
	for _, n := range win.Outside {
		found = found || n.Label == "Stripe"
	}
	if !found {
		t.Errorf("Stripe is not drawn as a service: %+v", win.Outside)
	}
}

func TestPlainText(t *testing.T) {
	for in, want := range map[string]string{
		"<p>One &amp; two</p><ol><li>three</li></ol>": "One & two\nthree",
		"a<>b<br/>c": "ab\nc",
		"":           "",
	} {
		if got := plainText(in); got != want {
			t.Errorf("plainText(%q) = %q, want %q", in, got, want)
		}
	}
}
