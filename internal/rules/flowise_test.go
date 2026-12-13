package rules_test

import (
	"testing"

	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/index"
	"github.com/qtorb/rosmarops/internal/knowledge"
	"github.com/qtorb/rosmarops/internal/rules"
)

// Flowise's folder with its key beside its database gives one yellow,
// high-confidence finding on the folder, with the factory-setting
// assumption, that never changes an agent's score.
func TestFlowiseKeyWithData(t *testing.T) {
	seen := now.UTC().Format("2006-01-02T15:04:05Z07:00")
	g := graph.Graph{Nodes: []graph.Node{
		{
			ID: mcpClient, Kind: graph.KindAgent, Type: graph.AgentAIClient,
			Name: "Claude Code", Platform: knowledge.ClaudeCodeProduct, ConfigPath: home + "/.claude", DiscoveredAt: seen,
		},
		{
			ID: "res_flowise_folder", Kind: graph.KindResource, Type: graph.ResourceFile,
			Path: home + "/.flowise", DiscoveredAt: seen, FlowiseKey: true,
		},
	}}
	bases, err := knowledge.All()
	if err != nil {
		t.Fatal(err)
	}
	res := rules.Evaluate(rules.Input{
		Graph: g, Base: bases[knowledge.ClaudeCodeProduct], Bases: bases,
		RepoRoots: []string{home + "/repo"}, Home: home, Now: now,
	})
	f, ok := findOf(res, rules.RuleFlowiseKeyWithData)
	if !ok {
		t.Fatal("no flowise_key_with_data finding")
	}
	if f.Severity != rules.SeverityYellow || f.Confidence != rules.ConfidenceHigh {
		t.Errorf("severity and confidence: %s %s", f.Severity, f.Confidence)
	}
	if f.Evidence.Nodes[0] != "res_flowise_folder" || len(f.Evidence.Locations) != 1 || f.Evidence.Locations[0] != home+"/.flowise" {
		t.Errorf("evidence: %+v", f.Evidence)
	}
	if len(f.Evidence.Assumptions) != 1 || f.Evidence.Assumptions[0] != rules.AssumeFlowiseFactorySetting {
		t.Errorf("assumptions: %v", f.Evidence.Assumptions)
	}
	if _, ok := findOf(res, rules.RuleN8NKeyWithData); ok {
		t.Error("a Flowise folder gave an n8n finding")
	}
	if index.GroupOf(rules.RuleFlowiseKeyWithData) != index.GroupKeys {
		t.Errorf("group: %q", index.GroupOf(rules.RuleFlowiseKeyWithData))
	}

	idx := index.Compute(index.Input{
		GraphBuilt: true,
		Agents:     []index.Agent{{ID: mcpClient, Name: "Claude Code", Product: knowledge.ClaudeCodeProduct, ConfigDir: home + "/.claude"}},
		Inference:  map[string]bool{knowledge.ClaudeCodeProduct: true},
		Findings:   res.Findings, Today: res.Today,
		RulesVersion: "t", KnowledgeVersion: "t",
	})
	if a := idx.Agents[0]; a.Value == nil || *a.Value != 100 || a.Band != index.BandContained {
		t.Errorf("the Flowise finding changed the score: value=%v band=%s", a.Value, a.Band)
	}
}

// The key to Flowise's credentials is of class high.
func TestFlowiseKeyClass(t *testing.T) {
	n := graph.Node{Kind: graph.KindCredential, Type: graph.CredentialGenericSecret, Service: graph.ServiceFlowise, IdentifiedBy: graph.IdentifiedByPath}
	if c := rules.ClassOf(n, ""); c != rules.ClassHigh {
		t.Fatalf("class: %s", c)
	}
}
