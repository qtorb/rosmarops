package rules

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/knowledge"
)

// runsOutsideSandbox (block 239 §1): a local MCP server the agent loads, or a
// hook of type command it runs, for the four agents whose sandbox covers
// terminal commands only; never for another product, a remote server or a
// program that is not a hook.
func TestBV317RunsOutsideSandbox(t *testing.T) {
	agent := func(id, product string) graph.Node {
		return graph.Node{ID: id, Kind: graph.KindAgent, Type: graph.AgentAIClient, Platform: product}
	}
	server := func(id, transport string) graph.Node {
		return graph.Node{ID: id, Kind: graph.KindAgent, Type: graph.AgentMCPServer, Transport: transport}
	}
	loads := func(from, to string) graph.Edge {
		return graph.Edge{ID: "e_" + from + "_" + to, Type: graph.EdgeLoads, From: from, To: to}
	}
	exe := func(id, path, client string) graph.Node {
		return graph.Node{ID: id, Kind: graph.KindResource, Type: graph.ResourceAgentExecutable, Path: path, Configures: client}
	}
	cases := []struct {
		name    string
		product string
		nodes   []graph.Node
		edges   []graph.Edge
		want    bool
	}{
		{"Claude Code, local MCP server", knowledge.ClaudeCodeProduct, []graph.Node{agent("a", knowledge.ClaudeCodeProduct), server("s", "stdio")}, []graph.Edge{loads("a", "s")}, true},
		{"Claude Code, remote MCP server only", knowledge.ClaudeCodeProduct, []graph.Node{agent("a", knowledge.ClaudeCodeProduct), server("s", "http")}, []graph.Edge{loads("a", "s")}, false},
		{"Claude Code, command hook", knowledge.ClaudeCodeProduct, []graph.Node{agent("a", knowledge.ClaudeCodeProduct), exe("x", "/h/.claude/settings.json#/hooks/PreToolUse/0/hooks/0/command", "a")}, nil, true},
		{"Claude Code, status line only", knowledge.ClaudeCodeProduct, []graph.Node{agent("a", knowledge.ClaudeCodeProduct), exe("x", "/h/.claude/settings.json#/statusLine/command", "a")}, nil, false},
		{"Claude Code, a skill's script", knowledge.ClaudeCodeProduct, []graph.Node{agent("a", knowledge.ClaudeCodeProduct), exe("x", "/h/.claude/skills/s/run.py", "a")}, nil, false},
		{"Claude Code, nothing", knowledge.ClaudeCodeProduct, []graph.Node{agent("a", knowledge.ClaudeCodeProduct)}, nil, false},
		{"Grok Build (ex Cursor), hooks.json", knowledge.CursorProduct, []graph.Node{agent("a", knowledge.CursorProduct), exe("x", `C:\Users\u\.cursor\hooks.json`, "a")}, nil, true},
		{"Grok Build (ex Cursor), team hook", knowledge.CursorProduct, []graph.Node{agent("a", knowledge.CursorProduct), exe("x", "/h/.cursor/managed/team_1/hooks/pre.sh", "a")}, nil, true},
		{"Codex, local MCP server", knowledge.CodexProduct, []graph.Node{agent("a", knowledge.CodexProduct), server("s", "stdio")}, []graph.Edge{loads("a", "s")}, true},
		{"Hermes Agent, local MCP server", knowledge.HermesProduct, []graph.Node{agent("a", knowledge.HermesProduct), server("s", "stdio")}, []graph.Edge{loads("a", "s")}, true},
		{"another agent's server", knowledge.CodexProduct, []graph.Node{agent("a", knowledge.CodexProduct), agent("b", knowledge.ClaudeCodeProduct), server("s", "stdio")}, []graph.Edge{loads("b", "s")}, false},
		{"Grok Build CLI, local MCP server", knowledge.GrokBuildProduct, []graph.Node{agent("a", knowledge.GrokBuildProduct), server("s", "stdio")}, []graph.Edge{loads("a", "s")}, false},
	}
	for _, c := range cases {
		g := graph.Graph{Nodes: c.nodes, Edges: c.edges}
		if got := runsOutsideSandbox(g, c.product); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	// In memory only: report.v2.json does not change.
	b, _ := json.Marshal(OverviewAgent{RunsOutsideSandbox: true})
	if strings.Contains(strings.ToLower(string(b)), "sandbox") {
		t.Errorf("RunsOutsideSandbox reaches the JSON: %s", b)
	}
}
