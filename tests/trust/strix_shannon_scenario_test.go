package trust_test

import (
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/knowledge"
	"github.com/qtorb/rosmarops/internal/pipeline"
	"github.com/qtorb/rosmarops/internal/platform"
	"github.com/qtorb/rosmarops/internal/report"
	"github.com/qtorb/rosmarops/internal/rules"
)

// Strix and Shannon end to end through the report pipeline (FromStrix and
// FromShannon → AddInstructions → Infer → BuildV2), with Claude Code at its
// factory values beside them: their credentials are identified by path only
// and feed the credential findings of the agents that reach them, never their
// own.

const (
	fcStrixDir     = fcHome + "/.strix"
	fcStrixConfig  = fcStrixDir + "/cli-config.json"
	fcShannonDir   = fcHome + "/.shannon"
	fcShannonToml  = fcShannonDir + "/config.toml"
	fcStrixAPIKeys = "LLM_API_KEY"
)

func strixScan(approvals platform.OptBool, keys ...string) platform.StrixScan {
	return platform.StrixScan{ConfigDir: fcStrixDir, Present: true, Config: platform.StrixConfig{
		Path: fcStrixConfig, Status: platform.MCPSourceRead, Mode: "0600", Owner: graph.OwnerCurrentUser,
		Keys: keys, Approvals: approvals,
	}}
}

func shannonScan(keys ...string) platform.ShannonScan {
	return platform.ShannonScan{ConfigDir: fcShannonDir, Present: true, Config: platform.ShannonConfig{
		Path: fcShannonToml, Status: platform.MCPSourceRead, Mode: "0600", Owner: graph.OwnerCurrentUser, Keys: keys,
	}}
}

// pentestV2 runs the pipeline with Claude Code's user settings, Strix and
// Shannon, and an AGENTS.md of Claude Code in the repository.
func pentestV2(t *testing.T, strix platform.StrixScan, shannon platform.ShannonScan) (report.V2, graph.Graph) {
	t.Helper()
	settings := platform.ClaudeSettingsScan{
		Files: []platform.ClaudeSettingsFile{{Scope: platform.MCPScopeUser, ConfigPath: fcClaudeDir + "/settings.json", ConfigDir: fcClaudeDir, Status: platform.MCPSourceRead}},
		Trust: []platform.ProjectTrust{{Path: fcRepo, Accepted: true}},
	}
	res, err := pipeline.Assemble(pipeline.Input{
		Settings:     settings,
		Strix:        strix,
		Shannon:      shannon,
		Instructions: platform.InstructionScan{Files: r2Instr("claude-code", fcClaudeDir)},
		Provenance:   graph.Provenance{EngineVersion: "t", RulesVersion: graph.RulesVersion, KnowledgeVersion: knowledge.Composite, HostID: graph.HostID(fcSalt)},
		Salt:         fcSalt, RepoRoots: []string{fcRepo}, Home: fcHome, Now: fcNow,
	})
	if err != nil {
		t.Fatal(err)
	}
	g := res.Graph
	bases, err := knowledge.All()
	if err != nil {
		t.Fatal(err)
	}
	v, _ := report.BuildV2(report.V2Input{
		Graph: &g, GraphSHA256: strings0(64), Base: bases[knowledge.ClaudeCodeProduct], Bases: bases,
		RepoRoots: []string{fcRepo}, V1: report.Build("t", nil, nil, 0, 0, 0, 0, nil), GeneratedAt: fcNow,
		ClaudeSettings: &settings, Home: fcHome, Strix: strix, Shannon: shannon,
	})
	if _, err := report.RenderV2JSON(v); err != nil {
		t.Fatalf("report v2: %v", err)
	}
	return v, g
}

func credsAt(g graph.Graph, prefix string) map[string]graph.Node {
	out := map[string]graph.Node{}
	for _, n := range g.Nodes {
		if n.Kind == graph.KindCredential && len(n.Locations) == 1 && strings.HasPrefix(n.Locations[0], prefix) {
			out[n.Locations[0]] = n
		}
	}
	return out
}

// Strix as it comes: no approvals, it writes the folder it mounts and
// reaches any destination; what it reads and runs is not evaluated; its
// keys are identified by path, and Claude Code, which reads the home folder,
// reaches them.
func TestScenario_Strix_Factory(t *testing.T) {
	v, g := pentestV2(t, strixScan(platform.OptAbsent, fcStrixAPIKeys, "STRIX_MODEL_CONNECTIONS"), platform.ShannonScan{})
	wantCell(t, "reads", agentRow(t, v, knowledge.StrixProduct, rules.RowReadsFiles), rules.DeciderNotEvaluated, rules.ScopeNone)
	wantCell(t, "writes", agentRow(t, v, knowledge.StrixProduct, rules.RowWritesFiles), rules.DeciderNobody, rules.ScopeSameProject)
	wantCell(t, "runs", agentRow(t, v, knowledge.StrixProduct, rules.RowRunsCommands), rules.DeciderNotEvaluated, rules.ScopeNone)
	wantCell(t, "sends", agentRow(t, v, knowledge.StrixProduct, rules.RowSendsOut), rules.DeciderNobody, rules.ScopeAnyDestination)
	if c := agentRow(t, v, knowledge.StrixProduct, rules.RowModelProvider); c.Data.Recipient != rules.RecipientNotReadable {
		t.Errorf("provider: %s", c.Data.Recipient)
	}
	if c := agentRow(t, v, knowledge.StrixProduct, rules.RowWritesFiles); c.Origin != rules.OriginProductDefault {
		t.Errorf("writes origin %s", c.Origin)
	}
	// It writes Claude Code's AGENTS.md in the repository it mounts.
	if c := agentRow(t, v, knowledge.StrixProduct, rules.RowChangesOtherAgents); len(c.Data.TargetAgents) != 1 || !strings.HasPrefix(c.Data.TargetAgents[0], "agent_client_") || c.Scope != rules.ScopeInstructions {
		t.Errorf("changes: %+v", c)
	}

	creds := credsAt(g, fcStrixConfig)
	if len(creds) != 2 {
		t.Fatalf("credentials: %v", creds)
	}
	for loc, c := range creds {
		if c.IdentifiedBy != graph.IdentifiedByPath || c.PathFingerprint == "" || c.Fingerprint != "" {
			t.Errorf("%s: not identified by path only: %+v", loc, c)
		}
	}
	if _, ok := creds[fcStrixConfig+"#/env/LLM_API_KEY"]; !ok {
		t.Errorf("LLM_API_KEY: %v", creds)
	}
	if agentFindings(v, knowledge.StrixProduct)[rules.RuleCredReadAndSend] || agentFindings(v, knowledge.StrixProduct)[rules.RuleCredReadable] {
		t.Error("Strix's own keys are a finding against Strix")
	}
	for _, a := range v.AgentsOverview {
		if a.Product != knowledge.StrixProduct {
			continue
		}
		if len(a.MakerSends) != 1 || a.MakerSends[0].State != rules.MakerOnDefault || a.MakerSends[0].Maker != "Strix" {
			t.Errorf("maker sends: %+v", a.MakerSends)
		}
	}
}

// STRIX_ACTION_APPROVALS true: a configured permission_mode that asks, with
// its rule; the person decides what it writes and sends.
func TestScenario_Strix_Approvals(t *testing.T) {
	v, g := pentestV2(t, strixScan(platform.OptTrue), platform.ShannonScan{})
	var mode *graph.Node
	for i, n := range g.Nodes {
		if n.Kind == graph.KindCapability && n.Type == graph.CapPermissionMode && strings.HasPrefix(n.Source, "strix:") {
			mode = &g.Nodes[i]
		}
	}
	if mode == nil || mode.Approval != graph.ApprovalAsk || mode.Basis != graph.BasisConfigured || mode.Rule != "env.STRIX_ACTION_APPROVALS: true" {
		t.Fatalf("permission_mode: %+v", mode)
	}
	wantCell(t, "writes", agentRow(t, v, knowledge.StrixProduct, rules.RowWritesFiles), rules.DeciderYou, rules.ScopeSameProject)
	wantCell(t, "sends", agentRow(t, v, knowledge.StrixProduct, rules.RowSendsOut), rules.DeciderYou, rules.ScopeAnyDestination)
}

// Shannon: one credential per provider key of config.toml, identified by
// path; who receives what it reads is the single provider section, a
// gateway for xAI or a provider of its own, and not readable with several.
func TestScenario_Shannon(t *testing.T) {
	for _, tc := range []struct {
		keys      []string
		recipient string
		services  string
	}{
		{[]string{"anthropic.api_key"}, rules.RecipientAnthropicAPI, "anthropic"},
		{[]string{"anthropic.oauth_token"}, rules.RecipientAnthropicAPI, "anthropic"},
		{[]string{"openai.api_key"}, rules.RecipientOpenAIAPI, "openai"},
		{[]string{"bedrock.token"}, rules.RecipientAWSBedrock, "aws_bedrock"},
		{[]string{"xai.api_key"}, rules.RecipientCustomGateway, "unknown"},
		{[]string{"provider.api_key"}, rules.RecipientCustomGateway, "unknown"},
		{[]string{"anthropic.api_key", "openai.api_key"}, rules.RecipientNotReadable, "anthropic openai"},
		{nil, rules.RecipientNotReadable, ""},
	} {
		v, g := pentestV2(t, platform.StrixScan{}, shannonScan(tc.keys...))
		if c := agentRow(t, v, knowledge.ShannonProduct, rules.RowModelProvider); c.Data.Recipient != tc.recipient {
			t.Errorf("%v: recipient %s, want %s", tc.keys, c.Data.Recipient, tc.recipient)
		}
		var services []string
		for _, k := range tc.keys {
			c, ok := credsAt(g, fcShannonToml)[fcShannonToml+"#/"+strings.Replace(k, ".", "/", 1)]
			if !ok || c.IdentifiedBy != graph.IdentifiedByPath || c.Fingerprint != "" {
				t.Errorf("%v: %s: %+v", tc.keys, k, c)
			}
			services = append(services, c.Service)
		}
		if got := strings.Join(services, " "); got != tc.services {
			t.Errorf("%v: services %q", tc.keys, got)
		}
		for _, r := range []string{rules.RowReadsFiles, rules.RowWritesFiles, rules.RowRunsCommands, rules.RowSendsOut, rules.RowChangesOtherAgents} {
			wantCell(t, r, agentRow(t, v, knowledge.ShannonProduct, r), rules.DeciderNotEvaluated, rules.ScopeNone)
		}
		if agentFindings(v, knowledge.ShannonProduct)[rules.RuleCredReadAndSend] {
			t.Errorf("%v: Shannon's own keys are a finding against Shannon", tc.keys)
		}
	}
}
