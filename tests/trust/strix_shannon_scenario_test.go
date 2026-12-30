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
// Shannon, an AGENTS.md of Claude Code in the repository, and R2's two keys:
// one in the repository's .env, one in ~/.aws.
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
		CredFiles:    platform.CredentialFileScan{Entries: r2Creds()},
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

// reachesOf are the credential locations an agent reaches.
func reachesOf(g graph.Graph, product string) map[string]bool {
	byID, clients := map[string]graph.Node{}, map[string]bool{}
	for _, n := range g.Nodes {
		byID[n.ID] = n
		if n.Kind == graph.KindAgent && n.Platform == product {
			clients[n.ID] = true
		}
	}
	out := map[string]bool{}
	for _, e := range g.Edges {
		if e.Type == graph.EdgeReaches && clients[e.From] {
			for _, l := range byID[e.To].Locations {
				out[l] = true
			}
		}
	}
	return out
}

// wantMountReads: the agent reaches the repository's .env and nothing
// outside the repository, its own keys included.
func wantMountReads(t *testing.T, g graph.Graph, product string) {
	t.Helper()
	got := reachesOf(g, product)
	if len(got) != 1 || !got[r2Env+":1"] {
		t.Errorf("%s reaches %v, want only %s:1", product, got, r2Env)
	}
}

// Strix as it comes: no approvals, it reads and writes the folder it mounts
// and reaches any destination, so the repository's key is read and sent;
// what it runs is not evaluated; its keys are identified by path, and Claude
// Code, which reads the home folder, reaches them.
func TestScenario_Strix_Factory(t *testing.T) {
	v, g := pentestV2(t, strixScan(platform.OptAbsent, fcStrixAPIKeys, "STRIX_MODEL_CONNECTIONS"), platform.ShannonScan{})
	wantCell(t, "reads", agentRow(t, v, knowledge.StrixProduct, rules.RowReadsFiles), rules.DeciderNobody, rules.ScopeSameProject)
	wantMountReads(t, g, knowledge.StrixProduct)
	if !agentFindings(v, knowledge.StrixProduct)[rules.RuleCredReadAndSend] {
		t.Error("no cred_read_and_send for the repository's key")
	}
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
	if got := reachesOf(g, knowledge.StrixProduct); got[fcStrixConfig+"#/env/LLM_API_KEY"] {
		t.Error("Strix reaches its own keys")
	}
	if !reachesOf(g, knowledge.ClaudeCodeProduct)[fcStrixConfig+"#/env/LLM_API_KEY"] {
		t.Error("Claude Code does not reach Strix's key")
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
// its rule, and a read_files that asks too; the person decides what it reads,
// writes and sends, so no credential is reached without asking.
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
	var read *graph.Node
	for i, n := range g.Nodes {
		if n.Kind == graph.KindCapability && n.Type == graph.CapReadFiles && strings.HasPrefix(n.Source, "strix:") {
			read = &g.Nodes[i]
		}
	}
	if read == nil || read.Approval != graph.ApprovalAsk || read.Rule != mode.Rule || read.TargetScope != "workspace" {
		t.Fatalf("read_files: %+v", read)
	}
	wantCell(t, "reads", agentRow(t, v, knowledge.StrixProduct, rules.RowReadsFiles), rules.DeciderYou, rules.ScopeSameProject)
	wantCell(t, "writes", agentRow(t, v, knowledge.StrixProduct, rules.RowWritesFiles), rules.DeciderYou, rules.ScopeSameProject)
	wantCell(t, "sends", agentRow(t, v, knowledge.StrixProduct, rules.RowSendsOut), rules.DeciderYou, rules.ScopeAnyDestination)
	if got := reachesOf(g, knowledge.StrixProduct); len(got) != 0 {
		t.Errorf("reaches %v while asking", got)
	}
	if f := agentFindings(v, knowledge.StrixProduct); f[rules.RuleCredReadAndSend] || f[rules.RuleCredReadable] {
		t.Errorf("findings while asking: %v", f)
	}
}

// Shannon: one credential per provider key of config.toml, identified by
// path; who receives what it reads is the single provider section, a
// gateway for xAI or a provider of its own, and not readable with several.
// It reads the repository it mounts read-only and sends anywhere, so the
// repository's key is read and sent; it writes nothing there, changes no
// other agent, and what it runs is not evaluated.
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
		wantCell(t, "reads", agentRow(t, v, knowledge.ShannonProduct, rules.RowReadsFiles), rules.DeciderNobody, rules.ScopeSameProject)
		wantCell(t, "writes", agentRow(t, v, knowledge.ShannonProduct, rules.RowWritesFiles), rules.DeciderBlocked, rules.ScopeNone)
		wantCell(t, "runs", agentRow(t, v, knowledge.ShannonProduct, rules.RowRunsCommands), rules.DeciderNotEvaluated, rules.ScopeNone)
		wantCell(t, "sends", agentRow(t, v, knowledge.ShannonProduct, rules.RowSendsOut), rules.DeciderNobody, rules.ScopeAnyDestination)
		wantCell(t, "changes", agentRow(t, v, knowledge.ShannonProduct, rules.RowChangesOtherAgents), rules.DeciderNobody, rules.ScopeNone)
		wantMountReads(t, g, knowledge.ShannonProduct)
		if !agentFindings(v, knowledge.ShannonProduct)[rules.RuleCredReadAndSend] {
			t.Errorf("%v: no cred_read_and_send for the repository's key", tc.keys)
		}
	}
}
