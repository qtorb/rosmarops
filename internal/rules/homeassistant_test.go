package rules_test

import (
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/knowledge"
	"github.com/qtorb/rosmarops/internal/rules"
)

// home_assistant_own_token: an agent holds a Home Assistant token through a
// server it loads, its own settings, or a file it reads without asking.

const (
	haClient = "agent_client_ha"
	haCred   = "cred_ha"
)

// haCase is one way an agent may hold the token.
type haCase struct {
	official   bool     // the server matches Home Assistant's catalog entry
	serverCred bool     // the server receives the credential
	tokenVars  []string // the variable names the server's token comes from
	clientCred bool     // the agent itself receives the credential
	reaches    bool     // the agent reads the credential's file without asking
	marked     bool     // the credential was read next to a Home Assistant address
	rejected   bool     // the person rejected the server: its loads edge is not in force
}

func haEval(t *testing.T, c haCase) []rules.Finding {
	t.Helper()
	seen := now.UTC().Format("2006-01-02T15:04:05Z07:00")
	srv := graph.Node{
		ID: "mcp_ha", Kind: graph.KindAgent, Type: graph.AgentMCPServer, Name: "homeassistant",
		Platform: knowledge.ClaudeCodeProduct, ConfigPath: home + "/.claude.json", DiscoveredAt: seen,
		TokenVars: c.tokenVars,
	}
	if c.official {
		srv.ExternalAction = &graph.ExternalActionMatch{ID: graph.HomeAssistantCatalogID, Service: "Home Assistant", Category: "home", Writes: true}
	}
	nodes := []graph.Node{
		{
			ID: haClient, Kind: graph.KindAgent, Type: graph.AgentAIClient,
			Name: "Claude Code", Platform: knowledge.ClaudeCodeProduct, ConfigPath: home + "/.claude", DiscoveredAt: seen,
		},
		srv,
		{
			ID: haCred, Kind: graph.KindCredential, Type: graph.CredentialAPIKey, Service: "jwt", DiscoveredAt: seen,
			Locations: []string{home + "/repo/.env:2"}, HomeAssistant: c.marked,
		},
	}
	edges := []graph.Edge{{
		ID: "loads_ha", Type: graph.EdgeLoads, From: haClient, To: "mcp_ha",
		Source: home + "/.claude.json", Certainty: graph.CertaintyObserved, AppliesIn: "user",
	}}
	if c.rejected {
		edges[0].ApprovalState = graph.ApprovalRejected
	}
	if c.serverCred {
		edges = append(edges, graph.Edge{ID: "recv_srv", Type: graph.EdgeReceives, From: haCred, To: "mcp_ha", Source: home + "/.claude.json#/mcpServers/homeassistant/env/HA_TOKEN"})
	}
	if c.clientCred {
		edges = append(edges, graph.Edge{ID: "recv_client", Type: graph.EdgeReceives, From: haCred, To: haClient, Source: home + "/.claude/settings.json#/env/HA_TOKEN"})
	}
	if c.reaches {
		edges = append(edges, graph.Edge{ID: "reach", Type: graph.EdgeReaches, From: haClient, To: haCred, Source: home + "/repo/.env", Certainty: graph.CertaintyInferred})
	}
	bases, err := knowledge.All()
	if err != nil {
		t.Fatal(err)
	}
	res := rules.Evaluate(rules.Input{
		Graph: graph.Graph{Nodes: nodes, Edges: edges}, Base: bases[knowledge.ClaudeCodeProduct], Bases: bases,
		RepoRoots: []string{home + "/repo"}, Home: home, Now: now,
	})
	var out []rules.Finding
	for _, f := range res.Findings {
		if f.Rule == rules.RuleHomeAssistantOwnToken {
			out = append(out, f)
		}
	}
	return out
}

func TestHomeAssistantOwnToken(t *testing.T) {
	for name, c := range map[string]haCase{
		"official server with a token":         {official: true, serverCred: true},
		"official server, token in a variable": {official: true, tokenVars: []string{"HA_TOKEN"}},
		"community server, marked token":       {serverCred: true, marked: true},
		"settings env, marked token":           {clientCred: true, marked: true},
		"a .env file read without asking":      {reaches: true, marked: true},
	} {
		fs := haEval(t, c)
		if len(fs) != 1 {
			t.Errorf("%s: %d findings, want 1", name, len(fs))
			continue
		}
		f := fs[0]
		if f.Severity != rules.SeverityRed || f.Params.Agent != "Claude Code" || f.Params.Service != "Home Assistant" || f.Evidence.Nodes[0] != haClient {
			t.Errorf("%s: %+v", name, f)
		}
		if len(c.tokenVars) > 0 && f.Params.Variable != "HA_TOKEN" {
			t.Errorf("%s: variable %q", name, f.Params.Variable)
		}
		for _, l := range f.Evidence.Locations {
			if strings.Contains(l, "eyJ") {
				t.Errorf("%s: a location holds a token: %s", name, l)
			}
		}
	}
}

func TestHomeAssistantOwnTokenNone(t *testing.T) {
	for name, c := range map[string]haCase{
		"official server without a token":  {official: true},
		"community server, unmarked token": {serverCred: true},
		"settings env, unmarked token":     {clientCred: true},
		"a .env file, unmarked":            {reaches: true},
		"variable names on another server": {tokenVars: []string{"HA_TOKEN"}},
	} {
		if fs := haEval(t, c); len(fs) != 0 {
			t.Errorf("%s: %d findings, want none", name, len(fs))
		}
	}
}

// Every way at once is still one finding for the agent.
func TestHomeAssistantOwnTokenOnePerAgent(t *testing.T) {
	fs := haEval(t, haCase{official: true, serverCred: true, clientCred: true, reaches: true, marked: true, tokenVars: []string{"HA_TOKEN"}})
	if len(fs) != 1 {
		t.Fatalf("%d findings, want 1", len(fs))
	}
	if got := strings.Join(fs[0].Evidence.Nodes, ","); got != haClient+",mcp_ha,"+haCred {
		t.Errorf("evidence %s", got)
	}
}
