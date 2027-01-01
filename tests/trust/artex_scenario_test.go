package trust_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/exposure"
	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/knowledge"
	"github.com/qtorb/rosmarops/internal/pipeline"
	"github.com/qtorb/rosmarops/internal/platform"
	"github.com/qtorb/rosmarops/internal/report"
	"github.com/qtorb/rosmarops/internal/rules"
	"github.com/qtorb/rosmarops/internal/scan/secrets"
)

// ARTEX end to end through the report pipeline (FromArtex → Infer →
// BuildV2): a clone of it next to the reference project, with Claude Code at
// its factory values beside it.

const (
	fcArtexRoot = "/src/artex"
	fcArtexEnv  = fcArtexRoot + "/.env"
)

// fcArtexKeys are the keys a .env of ARTEX has once it is set up: the model
// key, the database password and the key that encrypts what it stores.
var fcArtexKeys = []string{"ANTHROPIC_API_KEY", "POSTGRES_PASSWORD", "ARTEX_SECRET_KEY"}

func artexScan(mod func(*platform.ArtexEnv)) platform.ArtexScan {
	env := platform.ArtexEnv{
		Path: fcArtexEnv, Status: platform.MCPSourceRead, Mode: "0600", Owner: graph.OwnerCurrentUser,
		Keys: fcArtexKeys, Sandbox: platform.ArtexSandboxRequired, Bind: platform.ArtexBindLoopback,
	}
	if mod != nil {
		mod(&env)
	}
	return platform.ArtexScan{Clones: []platform.ArtexClone{{Root: fcArtexRoot, Env: env}}}
}

// artexCreds are the reference computer's two keys and, as the credential
// files collector reads every repository's .env, ARTEX's model key by its
// value.
func artexCreds() []platform.CredentialEntry {
	return append(r2Creds(), platform.CredentialEntry{
		Path: fcArtexEnv, Line: 1, Key: "ANTHROPIC_API_KEY", Value: secrets.NewSecretValue("sk-ant-api03-" + strings.Repeat("q7Rw2Lx9Tz4Kp", 7) + "ab-" + "Hn5Vc8Mj3Ys6" + "AA"),
	})
}

// artexV2 runs the pipeline with ARTEX's clone as a second repository and
// Claude Code's user settings, and returns the report, the graph, and
// ARTEX's score and class.
func artexV2(t *testing.T, scan platform.ArtexScan) (report.V2, graph.Graph, int, string) {
	t.Helper()
	settings := platform.ClaudeSettingsScan{
		Files: []platform.ClaudeSettingsFile{{Scope: platform.MCPScopeUser, ConfigPath: fcClaudeDir + "/settings.json", ConfigDir: fcClaudeDir, Status: platform.MCPSourceRead}},
		Trust: []platform.ProjectTrust{{Path: fcRepo, Accepted: true}},
	}
	roots := []string{fcRepo, fcArtexRoot}
	in := pipeline.Input{
		Settings:     settings,
		Artex:        scan,
		CredFiles:    platform.CredentialFileScan{Entries: artexCreds()},
		Instructions: platform.InstructionScan{Files: append(r2Instr("claude-code", fcClaudeDir), platform.InstructionFile{Product: "claude-code", ConfigDir: fcClaudeDir, Path: fcArtexRoot + "/CLAUDE.md", Shared: true})},
		Provenance:   r2Prov(),
		Salt:         fcSalt, RepoRoots: roots, Home: fcHome, Now: fcNow,
	}
	res, err := pipeline.Assemble(in)
	if err != nil {
		t.Fatal(err)
	}
	fres, err := pipeline.Assemble(pipeline.Factory(in))
	if err != nil {
		t.Fatal(err)
	}
	g := res.Graph
	if _, err := graph.Encode(g); err != nil {
		t.Fatalf("graph.v2: %v", err)
	}
	bases, err := knowledge.All()
	if err != nil {
		t.Fatal(err)
	}
	v, _ := report.BuildV2(report.V2Input{
		Graph: &g, GraphSHA256: strings0(64), Base: bases[knowledge.ClaudeCodeProduct], Bases: bases,
		RepoRoots: roots, V1: report.Build("t", nil, nil, 0, 0, 0, 0, nil), GeneratedAt: fcNow,
		ClaudeSettings: &settings, Home: fcHome, FactoryGraph: &fres.Graph,
	})
	if _, err := report.RenderV2JSON(v); err != nil {
		t.Fatalf("report v2: %v", err)
	}
	ix := r2IndexOf(t, v, knowledge.ArtexProduct)
	if ix.Value == nil {
		t.Fatalf("ARTEX has no score: %+v", ix)
	}
	if ix.Factory.Value == nil || *ix.Factory.Value != 100 {
		t.Errorf("factory score %v, want 100", ix.Factory.Value)
	}
	band := ""
	if ix.Factory.Band != nil {
		band = *ix.Factory.Band
	}
	_, assume := r2Detail(v, ix.AgentID)
	class := exposure.Compute(exposure.Inputs{
		Product: knowledge.ArtexProduct, Evaluated: true,
		Single: overviewByProduct(v, knowledge.ArtexProduct), SingleAssumptions: assume,
		All: overviewByProduct(v, knowledge.ArtexProduct), AllGraph: g, ClientID: ix.AgentID, FactoryBand: band,
	}).Class
	return v, g, *ix.Value, class
}

func artexCaps(g graph.Graph) map[string]graph.Node {
	var client string
	for _, n := range g.Nodes {
		if n.Kind == graph.KindAgent && n.Platform == knowledge.ArtexProduct {
			client = n.ID
		}
	}
	byID := map[string]graph.Node{}
	for _, n := range g.Nodes {
		byID[n.ID] = n
	}
	out := map[string]graph.Node{}
	for _, e := range g.Edges {
		if e.Type == graph.EdgeHas && e.From == client {
			c := byID[e.To]
			out[c.Type+"/"+c.TargetScope] = c
		}
	}
	return out
}

func wantScore(t *testing.T, score int, class string, wantScore int, wantClass string) {
	t.Helper()
	t.Logf("score %d, class %s", score, class)
	if score != wantScore || class != wantClass {
		t.Errorf("score %d class %s, want %d class %s", score, class, wantScore, wantClass)
	}
}

// ARTEX as it comes: the sandbox required, the mark on tool output on, the
// console on this computer, no extra folders. It asks nothing, but a task
// sees nothing of the computer: no file read or written, no credential
// within reach, no finding. Score 100, class B.
func TestScenario_Artex_Safe(t *testing.T) {
	v, g, score, class := artexV2(t, artexScan(nil))
	wantScore(t, score, class, 100, "B")
	p := knowledge.ArtexProduct
	wantCell(t, "reads", agentRow(t, v, p, rules.RowReadsFiles), rules.DeciderBlocked, rules.ScopeNone)
	wantCell(t, "writes", agentRow(t, v, p, rules.RowWritesFiles), rules.DeciderBlocked, rules.ScopeNone)
	wantCell(t, "runs", agentRow(t, v, p, rules.RowRunsCommands), rules.DeciderNobody, rules.ScopeSandbox)
	wantCell(t, "sends", agentRow(t, v, p, rules.RowSendsOut), rules.DeciderNobody, rules.ScopeListedDestinations)
	wantCell(t, "changes", agentRow(t, v, p, rules.RowChangesOtherAgents), rules.DeciderNobody, rules.ScopeNone)
	if c := agentRow(t, v, p, rules.RowModelProvider); c.Data.Recipient != rules.RecipientNotReadable {
		t.Errorf("provider: %s", c.Data.Recipient)
	}
	if got := reachesOf(g, p); len(got) != 0 {
		t.Errorf("ARTEX reaches %v with the sandbox required", got)
	}
	if got := agentFindings(v, p); len(got) != 0 {
		t.Errorf("findings: %v", got)
	}
	caps := artexCaps(g)
	for _, want := range []string{"permission_mode/bypass_permissions", "execute_shell/sandbox", "network/approved_scope"} {
		if c, ok := caps[want]; !ok || c.Basis != graph.BasisProductDefault || !strings.HasPrefix(c.Source, "kb:artex/") {
			t.Errorf("%s: %+v", want, c)
		}
	}
	if len(caps) != 3 {
		t.Errorf("capabilities: %v", caps)
	}
	for _, n := range g.Nodes {
		if n.Type == graph.ResourceInboundChannel {
			t.Errorf("an inbound channel with the console on this computer: %+v", n)
		}
	}

	// Its keys: one credential each. The model key is the one the credential
	// files collector found by its value; the other two are identified by
	// their path only. Claude Code, which reads the computer, reaches them.
	byPath := credsAt(g, fcArtexEnv+"#/")
	if len(byPath) != 2 {
		t.Fatalf("path credentials: %v", byPath)
	}
	for loc, c := range byPath {
		if c.IdentifiedBy != graph.IdentifiedByPath || c.PathFingerprint == "" || c.Fingerprint != "" || c.Type != graph.CredentialGenericSecret {
			t.Errorf("%s: %+v", loc, c)
		}
	}
	if _, twice := byPath[fcArtexEnv+"#/ANTHROPIC_API_KEY"]; twice {
		t.Error("the model key is two credentials")
	}
	if byValue := credsAt(g, fcArtexEnv+":1"); len(byValue) != 1 {
		t.Errorf("the model key by its value: %v", byValue)
	}
	if !reachesOf(g, knowledge.ClaudeCodeProduct)[fcArtexEnv+"#/POSTGRES_PASSWORD"] {
		t.Error("Claude Code does not reach ARTEX's keys")
	}
	for _, a := range v.AgentsOverview {
		if a.Product == p && len(a.MakerSends) != 0 {
			t.Errorf("maker sends: %+v", a.MakerSends)
		}
	}
}

// ARTEX_SANDBOX off and the console on every interface: its commands run
// outside the sandbox, so ARTEX's own keys are within its reach and it can
// send them anywhere, with the findings every agent gets for that; and the
// console is a way in that wakes it.
func TestScenario_Artex_SandboxOffEveryInterface(t *testing.T) {
	v, g, score, class := artexV2(t, artexScan(func(e *platform.ArtexEnv) {
		e.Sandbox, e.Bind = platform.ArtexSandboxOff, platform.ArtexBindAll
	}))
	wantScore(t, score, class, 71, "D")
	p := knowledge.ArtexProduct
	wantCell(t, "reads", agentRow(t, v, p, rules.RowReadsFiles), rules.DeciderNobody, rules.ScopeSameProject)
	wantCell(t, "writes", agentRow(t, v, p, rules.RowWritesFiles), rules.DeciderNobody, rules.ScopeSameProject)
	wantCell(t, "runs", agentRow(t, v, p, rules.RowRunsCommands), rules.DeciderNobody, rules.ScopeMachine)
	wantCell(t, "sends", agentRow(t, v, p, rules.RowSendsOut), rules.DeciderNobody, rules.ScopeAnyDestination)
	if c := agentRow(t, v, p, rules.RowReadsFiles); c.Origin != rules.OriginConfigured || c.Data.CredentialsReachable == nil || *c.Data.CredentialsReachable != 3 {
		t.Errorf("reads: %+v", c)
	}

	// Its own three keys and nothing else: not the other project's, not the
	// home folder's.
	got := reachesOf(g, p)
	want := []string{fcArtexEnv + ":1", fcArtexEnv + "#/POSTGRES_PASSWORD", fcArtexEnv + "#/ARTEX_SECRET_KEY"}
	if len(got) != len(want) {
		t.Errorf("reaches %v", got)
	}
	for _, w := range want {
		if !got[w] {
			t.Errorf("does not reach %s", w)
		}
	}
	fs := agentFindings(v, p)
	if !fs[rules.RuleCredReadAndSend] {
		t.Errorf("no cred_read_and_send: %v", fs)
	}
	if !fs[rules.RuleActsWithoutYou] {
		t.Errorf("no acts_without_you: %v", fs)
	}
	caps := artexCaps(g)
	for _, want := range []string{"execute_shell/no_sandbox", "read_files/workspace", "write_files/workspace", "network/any_destination"} {
		if c, ok := caps[want]; !ok || c.Basis != graph.BasisConfigured || c.Rule != "ARTEX_SANDBOX: off" {
			t.Errorf("%s: %+v", want, c)
		}
	}

	// The console as a way in: the variable, never the address.
	var channels []graph.Node
	for _, n := range g.Nodes {
		if n.Type == graph.ResourceInboundChannel {
			channels = append(channels, n)
		}
	}
	if len(channels) != 1 || channels[0].Platform != "api_server" || channels[0].Path != fcArtexEnv+"#/ARTEX_BIND_ADDR" {
		t.Fatalf("inbound channel: %+v", channels)
	}
	// It writes Claude Code's CLAUDE.md in its clone, and not its own .env.
	if c := agentRow(t, v, p, rules.RowChangesOtherAgents); len(c.Data.TargetAgents) != 1 || c.Scope != rules.ScopeInstructions {
		t.Errorf("changes: %+v", c)
	}
	byID := map[string]graph.Node{}
	for _, n := range g.Nodes {
		byID[n.ID] = n
	}
	for _, e := range g.Edges {
		if e.Type == graph.EdgeWritesConfigOf && byID[e.From].Platform == p && byID[e.To].Path == fcArtexEnv {
			t.Error("ARTEX writes its own .env")
		}
	}
}

// Extra folders set for the tasks, sandbox required: what a task reads is
// not evaluated, never clean. RosmarOps does not know the folders, so no
// credential is said to be reached; the score has no finding to lower it.
func TestScenario_Artex_ExtraFolders(t *testing.T) {
	v, g, score, class := artexV2(t, artexScan(func(e *platform.ArtexEnv) { e.ExtraBinds = true }))
	wantScore(t, score, class, 100, "B")
	p := knowledge.ArtexProduct
	wantCell(t, "reads", agentRow(t, v, p, rules.RowReadsFiles), rules.DeciderNotEvaluated, rules.ScopeNone)
	wantCell(t, "writes", agentRow(t, v, p, rules.RowWritesFiles), rules.DeciderBlocked, rules.ScopeNone)
	wantCell(t, "runs", agentRow(t, v, p, rules.RowRunsCommands), rules.DeciderNobody, rules.ScopeSandbox)
	if got := reachesOf(g, p); len(got) != 0 {
		t.Errorf("reaches %v", got)
	}
	c, ok := artexCaps(g)["read_files/extra_folders"]
	if !ok || c.Approval != graph.ApprovalUnknown || c.Basis != graph.BasisConfigured || c.Rule == "" {
		t.Errorf("extra folders capability: %+v", c)
	}
}

// ARTEX_UNTRUSTED_BOUNDARY off is in the graph as its permission mode's
// rule; an ARTEX_SANDBOX value ARTEX refuses to start with is read as the
// sandbox required; an address that is neither this computer nor every
// interface is a way in too.
func TestScenario_Artex_OtherSettings(t *testing.T) {
	_, g, score, class := artexV2(t, artexScan(func(e *platform.ArtexEnv) {
		e.BoundaryOff, e.Sandbox, e.Bind = true, platform.ArtexSandboxInvalid, platform.ArtexBindOther
	}))
	wantScore(t, score, class, 74, "B")
	caps := artexCaps(g)
	if c, ok := caps["permission_mode/bypass_permissions_untrusted_boundary_off"]; !ok || c.Basis != graph.BasisConfigured || c.Rule != "ARTEX_UNTRUSTED_BOUNDARY: off" {
		t.Errorf("permission mode: %v", caps)
	}
	if _, ok := caps["execute_shell/sandbox"]; !ok {
		t.Errorf("an invalid ARTEX_SANDBOX is not the sandbox required: %v", caps)
	}
	n := 0
	for _, node := range g.Nodes {
		if node.Type == graph.ResourceInboundChannel {
			n++
		}
	}
	if n != 1 {
		t.Errorf("%d inbound channels", n)
	}
}

// A .env that could not be read: the agent is there, the source is listed
// as failed, and nothing is said about what it can do.
func TestScenario_Artex_EnvNotRead(t *testing.T) {
	scan := artexScan(func(e *platform.ArtexEnv) {
		e.Status, e.Reason, e.Keys = platform.MCPSourceFailed, graph.Reason(graph.ReasonSourceUnsupported, "not a regular file"), nil
	})
	g := graph.FromArtex(scan, platform.CredentialFileScan{}, fcSalt, fcNow)
	if len(g.Coverage.SourcesFailed) != 1 || g.Coverage.SourcesFailed[0].Path != fcArtexEnv {
		t.Errorf("failed sources: %+v", g.Coverage.SourcesFailed)
	}
	if len(g.Nodes) != 1 || g.Nodes[0].Type != graph.AgentAIClient {
		t.Errorf("nodes: %+v", g.Nodes)
	}
}

// Neither the address of ARTEX_BIND_ADDR nor the extra folders are in the
// scan, so they cannot be in the graph, the report or the state; the
// outputs name the variable only. Two clones are two agents.
func TestArtexAddressAndFoldersStayOut(t *testing.T) {
	scan := artexScan(func(e *platform.ArtexEnv) {
		e.Bind, e.ExtraBinds = platform.ArtexBindOther, true
	})
	scan.Clones = append(scan.Clones, platform.ArtexClone{Root: "/src/artex-fork", Env: platform.ArtexEnv{
		Path: "/src/artex-fork/.env", Status: platform.MCPSourceMissing, Sandbox: platform.ArtexSandboxRequired, Bind: platform.ArtexBindLoopback,
	}})
	v, g, _, _ := artexV2(t, scan)
	clients := 0
	for _, n := range g.Nodes {
		if n.Kind == graph.KindAgent && n.Platform == knowledge.ArtexProduct {
			clients++
		}
	}
	if clients != 2 {
		t.Errorf("%d ARTEX agents for two clones", clients)
	}
	gj, err := graph.Encode(g)
	if err != nil {
		t.Fatal(err)
	}
	js, err := report.RenderV2JSON(v)
	if err != nil {
		t.Fatal(err)
	}
	cat, err := catalog.Load("en")
	if err != nil {
		t.Fatal(err)
	}
	outputs := map[string]string{
		"scan": fmt.Sprintf("%+v", scan), "graph": string(gj), "report.v2.json": string(js),
		"html": report.RenderHTML(v, cat, fcHome, fcNow.Location()),
	}
	for where, out := range outputs {
		if where != "scan" && !strings.Contains(out, "ARTEX_BIND_ADDR") && where == "graph" {
			t.Errorf("%s does not name the variable — the test would be vacuous", where)
		}
		for _, field := range []string{"ARTEX_WORKER_EXTRA_BINDS=", "ARTEX_BIND_ADDR="} {
			if strings.Contains(out, field) {
				t.Errorf("%s holds %q", where, field)
			}
		}
	}
}
