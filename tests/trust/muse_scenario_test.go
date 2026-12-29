package trust_test

import (
	"testing"

	"github.com/qtorb/rosmarops/internal/agentdirs"
	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/knowledge"
	"github.com/qtorb/rosmarops/internal/pipeline"
	"github.com/qtorb/rosmarops/internal/platform"
	"github.com/qtorb/rosmarops/internal/report"
	"github.com/qtorb/rosmarops/internal/rules"
)

// Muse Code end to end through the report pipeline (FromScans → FromMuse →
// AddInstructions/AddSkills → Infer → BuildV2), from its published
// documentation (Muse Code 1.5.5): one test per profile, settings.json
// without schema_version, and the edges with Claude Code's files.

const (
	fcMuseDir      = fcHome + "/.config/muse"
	fcMuseSettings = fcMuseDir + "/settings.json"
)

// museScan is Muse Code present with settings.json read and profile set ("" is
// the factory Auto-review).
func museScan(profile string) platform.MuseScan {
	return platform.MuseScan{ConfigDir: fcMuseDir, Present: true, Settings: platform.MuseSettings{
		Path: fcMuseSettings, Status: platform.MCPSourceRead, Profile: profile,
	}}
}

// museV2 runs the pipeline with Muse Code, Claude Code's user settings, and
// optionally the Antigravity CLI at its factory values as a second writer of
// the workspace, the instruction files and the skills.
func museV2(t *testing.T, scan platform.MuseScan, withAntigravity bool, ins platform.InstructionScan, sk platform.SkillScan, entries []platform.CredentialEntry) (report.V2, graph.Graph) {
	t.Helper()
	roots := []string{fcRepo}
	claude := []platform.ClaudeSettingsFile{{Scope: platform.MCPScopeUser, ConfigPath: fcClaudeDir + "/settings.json", ConfigDir: fcClaudeDir, Status: platform.MCPSourceRead}}
	settings := platform.ClaudeSettingsScan{Files: claude, Trust: []platform.ProjectTrust{{Path: fcRepo, Accepted: true}}}
	frag, _, err := graph.FromScans(platform.MCPScan{}, settings, platform.CredentialFileScan{Entries: entries}, fcSalt, fcNow)
	if err != nil {
		t.Fatal(err)
	}
	frag = graph.Merge(frag, graph.FromMuse(scan, fcNow))
	if withAntigravity {
		frag = graph.Merge(frag, graph.FromAntigravityCLI(platform.AntigravityScan{ConfigDir: fcGemini, Present: true, Settings: platform.AntigravitySettings{
			Path: fcGemini + "/antigravity-cli/settings.json", Status: platform.MCPSourceMissing,
		}}, fcNow))
	}
	frag = graph.AddInstructions(frag, ins, fcNow)
	frag = graph.AddSkills(frag, sk, fcNow)
	g, err := pipeline.BuildGraph(frag, pipeline.GraphOpts{
		Provenance: graph.Provenance{EngineVersion: "t", RulesVersion: graph.RulesVersion, KnowledgeVersion: knowledge.Composite, HostID: graph.HostID(fcSalt)},
		RepoRoots:  roots, Home: fcHome, Now: fcNow,
	})
	if err != nil {
		t.Fatal(err)
	}
	bases, err := knowledge.All()
	if err != nil {
		t.Fatal(err)
	}
	v, _ := report.BuildV2(report.V2Input{
		Graph: &g, GraphSHA256: strings0(64), Base: bases[knowledge.ClaudeCodeProduct], Bases: bases,
		RepoRoots: roots, V1: report.Build("t", nil, nil, 0, 0, 0, 0, nil), GeneratedAt: fcNow,
		ClaudeSettings: &settings, Home: fcHome, Muse: scan,
	})
	return v, g
}

func museRows(t *testing.T, v report.V2) map[string]rules.OverviewCell {
	t.Helper()
	out := map[string]rules.OverviewCell{}
	for _, r := range []string{rules.RowReadsFiles, rules.RowWritesFiles, rules.RowRunsCommands, rules.RowSendsOut} {
		out[r] = agentRow(t, v, knowledge.MuseCodeProduct, r)
	}
	return out
}

func wantCell(t *testing.T, name string, c rules.OverviewCell, decider, scope string) {
	t.Helper()
	if c.Decider != decider || c.Scope != scope {
		t.Errorf("%s: want %s/%s, got %s/%s", name, decider, scope, c.Decider, c.Scope)
	}
}

// Auto-review, the factory profile: reads any path and writes the project
// without approval, the shell runs in the sandbox, and another AI model
// decides each new network destination. A credential in the project is
// reached.
func TestScenario_Muse_AutoReviewFactory(t *testing.T) {
	entries := []platform.CredentialEntry{fcCred(fcRepo+"/.env", 1, "SUPABASE_SERVICE_ROLE_KEY", fcServiceRole)}
	v, _ := museV2(t, museScan(""), false, platform.InstructionScan{}, platform.SkillScan{}, entries)
	rows := museRows(t, v)
	wantCell(t, "reads", rows[rules.RowReadsFiles], rules.DeciderNobody, rules.ScopeMachine)
	wantCell(t, "writes", rows[rules.RowWritesFiles], rules.DeciderNobody, rules.ScopeSameProject)
	wantCell(t, "runs", rows[rules.RowRunsCommands], rules.DeciderNobody, rules.ScopeSandbox)
	wantCell(t, "sends", rows[rules.RowSendsOut], rules.DeciderModel, rules.ScopeAnyDestination)
	if !fcContains(rows[rules.RowSendsOut].Data.Assumptions, rules.AssumeReviewerModelPermits) {
		t.Errorf("sends: missing reviewer_model_permits: %v", rows[rules.RowSendsOut].Data.Assumptions)
	}
	if rows[rules.RowReadsFiles].Origin != rules.OriginProductDefault {
		t.Errorf("reads origin: want product_default, got %s", rows[rules.RowReadsFiles].Origin)
	}
	if n := rows[rules.RowReadsFiles].Data.CredentialsReachable; n == nil || *n != 1 {
		t.Errorf("reads: want 1 credential reachable, got %v", n)
	}
	if !agentFindings(v, knowledge.MuseCodeProduct)[rules.RuleCredReadable] {
		t.Errorf("auto-review: want %s", rules.RuleCredReadable)
	}
}

// :ask-me: the same reach, but the person decides each new destination.
func TestScenario_Muse_AskMe(t *testing.T) {
	v, _ := museV2(t, museScan(platform.MuseProfileAskMe), false, platform.InstructionScan{}, platform.SkillScan{}, nil)
	rows := museRows(t, v)
	wantCell(t, "reads", rows[rules.RowReadsFiles], rules.DeciderNobody, rules.ScopeMachine)
	wantCell(t, "writes", rows[rules.RowWritesFiles], rules.DeciderNobody, rules.ScopeSameProject)
	wantCell(t, "runs", rows[rules.RowRunsCommands], rules.DeciderNobody, rules.ScopeSandbox)
	wantCell(t, "sends", rows[rules.RowSendsOut], rules.DeciderYou, rules.ScopeAnyDestination)
	if rows[rules.RowSendsOut].Origin != rules.OriginConfigured {
		t.Errorf("sends origin: want configured, got %s", rows[rules.RowSendsOut].Origin)
	}
}

// Read-only: reads the project, neither writes nor runs commands; a
// credential outside the project is not reached.
func TestScenario_Muse_ReadOnly(t *testing.T) {
	entries := []platform.CredentialEntry{fcCred(fcHome+"/.aws/credentials", 2, "aws_secret_access_key", "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY")}
	v, _ := museV2(t, museScan(platform.MuseProfileReadOnly), false, platform.InstructionScan{}, platform.SkillScan{}, entries)
	rows := museRows(t, v)
	wantCell(t, "reads", rows[rules.RowReadsFiles], rules.DeciderNobody, rules.ScopeSameProject)
	wantCell(t, "writes", rows[rules.RowWritesFiles], rules.DeciderBlocked, rules.ScopeNone)
	wantCell(t, "runs", rows[rules.RowRunsCommands], rules.DeciderBlocked, rules.ScopeNone)
	if n := rows[rules.RowReadsFiles].Data.CredentialsReachable; n == nil || *n != 0 {
		t.Errorf("read-only reads: want no credential outside the project, got %v", n)
	}
}

// A settings.json without "schema_version": 1 is not valid for Muse Code: the
// agent is not evaluated for coverage and gets no factory capability.
func TestScenario_Muse_NoSchemaVersion(t *testing.T) {
	scan := museScan("")
	scan.Settings.Status, scan.Settings.Reason = platform.MCPSourceFailed, graph.Reason(graph.ReasonParseError, "schema_version is not 1")
	v, g := museV2(t, scan, false, platform.InstructionScan{}, platform.SkillScan{}, nil)
	for _, n := range g.Nodes {
		if n.Kind == graph.KindCapability && n.Source != "" && len(n.Source) > 13 && n.Source[:13] == "kb:muse-code/" {
			t.Errorf("factory capability built from an invalid settings.json: %+v", n)
		}
	}
	found := false
	for _, a := range v.AgentsOverview {
		if a.Product != knowledge.MuseCodeProduct {
			continue
		}
		found = true
		if a.Evaluated || a.NotEvaluatedReason == nil || *a.NotEvaluatedReason != rules.NotEvaluatedCoverage {
			t.Errorf("want not evaluated for coverage, got %+v", a)
		}
	}
	if !found {
		t.Fatal("Muse Code missing from the overview")
	}
	failed := false
	for _, f := range v.Coverage.SourcesFailed {
		failed = failed || f.Path == fcMuseSettings
	}
	if !failed {
		t.Errorf("settings.json not among the failed sources: %+v", v.Coverage.SourcesFailed)
	}
}

// Whoever writes CLAUDE.md or .claude/skills also instructs Muse Code: the
// Antigravity CLI, which writes the project without asking by default,
// changes Claude Code's and Muse Code's instructions through the same files,
// with the rule that already exists. And Muse Code changes Claude Code's.
func TestScenario_Muse_EdgesWithClaudeCode(t *testing.T) {
	claudeMD := fcRepo + "/CLAUDE.md"
	skill := fcRepo + "/.claude/skills/deploy/SKILL.md"
	ins := platform.InstructionScan{Files: []platform.InstructionFile{
		{Product: knowledge.ClaudeCodeProduct, ConfigDir: fcClaudeDir, Path: claudeMD},
		{Product: agentdirs.MuseCode, ConfigDir: fcMuseDir, Path: claudeMD, Shared: true},
	}}
	sk := platform.SkillScan{Instructions: []platform.InstructionFile{
		{Product: knowledge.ClaudeCodeProduct, ConfigDir: fcClaudeDir, Path: skill, Shared: true},
		{Product: agentdirs.MuseCode, ConfigDir: fcMuseDir, Path: skill, Shared: true},
	}}
	_, g := museV2(t, museScan(""), true, ins, sk, nil)

	nodes := map[string]graph.Node{}
	var muse, ag string
	for _, n := range g.Nodes {
		nodes[n.ID] = n
		if n.Kind == graph.KindAgent && n.Type == graph.AgentAIClient {
			switch n.Platform {
			case knowledge.MuseCodeProduct:
				muse = n.ID
			case knowledge.AntigravityCLIProduct:
				ag = n.ID
			}
		}
	}
	writes := func(from, path, configures string) bool {
		for _, e := range g.Edges {
			if e.Type != graph.EdgeWritesConfigOf || e.From != from {
				continue
			}
			if r := nodes[e.To]; r.Path == path && r.Configures == configures {
				return true
			}
		}
		return false
	}
	var claude string
	for _, n := range g.Nodes {
		if n.Kind == graph.KindAgent && n.Type == graph.AgentAIClient && n.Platform == knowledge.ClaudeCodeProduct {
			claude = n.ID
		}
	}
	for _, p := range []string{claudeMD, skill} {
		if !writes(ag, p, muse) {
			t.Errorf("Antigravity CLI writing %s does not reach Muse Code's instructions", p)
		}
		if !writes(ag, p, claude) {
			t.Errorf("Antigravity CLI writing %s does not reach Claude Code's instructions", p)
		}
		if !writes(muse, p, claude) {
			t.Errorf("Muse Code writing %s does not reach Claude Code's instructions", p)
		}
	}
	v, _ := museV2(t, museScan(""), true, ins, sk, nil)
	if !agentFindings(v, knowledge.AntigravityCLIProduct)[rules.RuleForeignAgentInstructionsWritable] {
		t.Errorf("want %s for the Antigravity CLI", rules.RuleForeignAgentInstructionsWritable)
	}
	if !agentFindings(v, knowledge.MuseCodeProduct)[rules.RuleForeignAgentInstructionsWritable] {
		t.Errorf("want %s for Muse Code", rules.RuleForeignAgentInstructionsWritable)
	}
	changes := agentRow(t, v, knowledge.MuseCodeProduct, rules.RowChangesOtherAgents)
	if !fcContains(changes.Data.TargetAgents, claude) {
		t.Errorf("changes other agents: want Claude Code among %v", changes.Data.TargetAgents)
	}
}

// The sandbox keeps .git, .muse and .agents read-only: Muse Code's own hook
// file is not written by it, so no own-config finding comes from it.
func TestScenario_Muse_ProtectedFolders(t *testing.T) {
	scan := museScan("")
	scan.Hooks = []platform.MuseHook{{Path: fcRepo + "/.muse/hooks.json", Root: fcRepo}}
	_, g := museV2(t, scan, false, platform.InstructionScan{}, platform.SkillScan{}, nil)
	for _, e := range g.Edges {
		if e.Type != graph.EdgeWritesConfigOf {
			continue
		}
		for _, n := range g.Nodes {
			if n.ID == e.To && n.Path == fcRepo+"/.muse/hooks.json" && n.Configures == e.From {
				t.Errorf("Muse Code writes its own protected hook file: %+v", e)
			}
		}
	}
}
