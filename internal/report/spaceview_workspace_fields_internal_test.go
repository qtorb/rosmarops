package report

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/index"
	"github.com/qtorb/rosmarops/internal/rules"
	"github.com/qtorb/rosmarops/internal/schemas"
	"github.com/qtorb/rosmarops/internal/schemaval"
)

// target_agent_id is the agent a foreign_* finding can change, with the id
// agents[] gives it; no other rule carries it, nor a target the package does
// not list.
func TestSvTargetAgent(t *testing.T) {
	v := V2{AgentsOverview: []rules.OverviewAgent{
		{Agent: "Claude Code", AgentID: "agent_ai_client_aaaa", Product: "claude-code"},
		{Agent: "Codex", AgentID: "agent_ai_client_bbbb", Product: "codex"},
	}}
	products := svProductOf(v)
	cases := []struct {
		f    rules.Finding
		want string
	}{
		{rules.Finding{Rule: rules.RuleForeignAgentConfigWritable, Evidence: rules.Evidence{Nodes: []string{"agent_ai_client_aaaa", "agent_ai_client_bbbb", "cap_1", "res_1"}}}, "codex"},
		{rules.Finding{Rule: rules.RuleForeignAgentInstructionsWritable, Evidence: rules.Evidence{Nodes: []string{"agent_ai_client_bbbb", "agent_ai_client_aaaa", "res_2"}}}, "claude-code"},
		{rules.Finding{Rule: rules.RuleForeignAgentConfigWritable, Evidence: rules.Evidence{Nodes: []string{"agent_ai_client_aaaa", "agent_ai_client_zzzz", "res_1"}}}, ""},
		{rules.Finding{Rule: rules.RuleOwnConfigWritable, Evidence: rules.Evidence{Nodes: []string{"agent_ai_client_aaaa", "agent_ai_client_bbbb"}}}, ""},
		{rules.Finding{Rule: rules.RuleForeignAgentConfigWritable, Evidence: rules.Evidence{Nodes: []string{"agent_ai_client_aaaa"}}}, ""},
	}
	for i, c := range cases {
		if got := svTargetAgent(c.f, products); got != c.want {
			t.Errorf("case %d: target_agent_id = %q, want %q", i, got, c.want)
		}
	}
}

// issues[].id is "p_" and the first 16 hexadecimal characters of the SHA-256
// of the key, the only form the accept and dismiss links take.
func TestIssueID(t *testing.T) {
	key := "cfg:agent_ai_client_aaaa"
	sum := sha256.Sum256([]byte(key))
	if got, want := IssueID(key), "p_"+hex.EncodeToString(sum[:])[:16]; got != want {
		t.Fatalf("IssueID = %q, want %q", got, want)
	}
	if !regexp.MustCompile(`^p_[0-9a-f]{16}$`).MatchString(IssueID("one:f_x")) {
		t.Error("IssueID does not match ^p_[0-9a-f]{16}$")
	}
	if again := IssueID(key); again != IssueID(key) || again == IssueID("cfg:agent_ai_client_bbbb") {
		t.Error("IssueID must be stable for a key and differ between keys")
	}
}

// A finding the person accepted keeps its problem's key, so it is not counted
// as a problem of its own; issues[] keeps only the problems with a pending
// finding, and a problem's count is its pending findings.
func TestAcceptedFindingKeepsItsIssue(t *testing.T) {
	val := func(n int) *int { return &n }
	cc := index.AgentIndex{Agent: "Claude Code", AgentID: "agent_ai_client_aaaa"}
	cc.Value = val(30)
	foreign := func(id, target string) rules.Finding {
		return rules.Finding{
			ID: id, Rule: rules.RuleForeignAgentConfigWritable, Severity: rules.SeverityRed,
			Params:   rules.Params{Agent: "Claude Code", TargetAgent: target},
			Evidence: rules.Evidence{Nodes: []string{"agent_ai_client_aaaa", "agent_" + target}},
		}
	}
	accepted := foreign("f_2", "b")
	accepted.Accepted = &rules.Accepted{Date: "2026-12-31"}
	alone := rules.Finding{ID: "f_3", Rule: rules.RuleOwnConfigWritable, Severity: rules.SeverityRed, Evidence: rules.Evidence{Nodes: []string{"agent_ai_client_aaaa"}}}
	alone.Accepted = &rules.Accepted{Date: "2026-12-31"}
	v := V2{
		AgentsOverview: []rules.OverviewAgent{{Agent: "Claude Code", AgentID: "agent_ai_client_aaaa", Product: "claude-code", Evaluated: true}},
		Index:          index.Index{Agents: []index.AgentIndex{cc}},
		Findings:       []rules.Finding{foreign("f_1", "a"), accepted, alone},
	}
	cat, err := catalog.Load("en")
	if err != nil {
		t.Fatal(err)
	}
	var sb strings.Builder
	ctxs := map[string]htmlCtx{"en": {v: v, cat: cat, sb: &sb}}
	issues, of := svIssues(v, ctxs)
	if len(issues) != 1 || issues[0].Key != "cfg:agent_ai_client_aaaa" || issues[0].Count != 1 {
		t.Fatalf("issues = %+v, want the one problem with its one pending finding", issues)
	}
	if issues[0].ID != IssueID(issues[0].Key) {
		t.Errorf("issues[0].id = %q, want %q", issues[0].ID, IssueID(issues[0].Key))
	}
	if of["f_2"] != issues[0].Key {
		t.Errorf("the accepted finding's issue = %q, want its problem %q", of["f_2"], issues[0].Key)
	}
	if of["f_3"] != "one:f_3" {
		t.Errorf("an accepted finding alone keeps its own key, got %q", of["f_3"])
	}
}

// A package without the four new fields is still valid space-view.v1, and the
// fields themselves take only their signed values.
func TestSpaceViewWorkspaceFieldsAreOptional(t *testing.T) {
	sch, err := schemaval.Compile(schemas.SpaceViewSchema)
	if err != nil {
		t.Fatal(err)
	}
	doc := func(finding, issue map[string]any) []byte {
		f := map[string]any{
			"id": "f_1", "rule": "cred_readable", "severity": "red", "agent_id": "claude-code",
			"weight": 1, "score_after_fix": nil, "file": nil,
			"text": map[string]any{"en": map[string]any{"title": "t", "what_it_means": "w", "steps": []any{}, "paste_block": nil}},
		}
		for k, val := range finding {
			f[k] = val
		}
		is := map[string]any{"key": "one:f_1", "kind": "one", "severity": "red", "count": 1, "text": map[string]any{"en": map[string]any{"title": "t"}}}
		for k, val := range issue {
			is[k] = val
		}
		raw, _ := json.Marshal(map[string]any{
			"schema_version": "space-view.v1", "rosmarops_version": "0.30.0",
			"generated_at": "2026-12-31T10:00:00Z", "host_id": "0123456789abcdef", "os": "windows",
			"agents": []any{}, "keys": []any{}, "changes": []any{}, "top_action": nil,
			"findings": []any{f}, "issues": []any{is},
		})
		return raw
	}
	valid := func(raw []byte) bool {
		res, err := sch.Validate(raw)
		if err != nil {
			t.Fatal(err)
		}
		return res.Valid()
	}
	if !valid(doc(nil, nil)) {
		t.Fatal("a package without fix_kind, target_agent_id, service and issues[].id must stay valid")
	}
	good := doc(map[string]any{"fix_kind": "reduces", "target_agent_id": "codex", "service": "Supabase"}, map[string]any{"id": IssueID("one:f_1")})
	if !valid(good) {
		t.Error("a package with the four fields must be valid")
	}
	for name, raw := range map[string][]byte{
		"fix_kind":        doc(map[string]any{"fix_kind": "fix"}, nil),
		"target_agent_id": doc(map[string]any{"target_agent_id": "Codex CLI"}, nil),
		"service":         doc(map[string]any{"service": 7}, nil),
		"issues[].id":     doc(nil, map[string]any{"id": "p_123"}),
	} {
		if valid(raw) {
			t.Errorf("a bad %s must be refused", name)
		}
	}
	for _, k := range []string{"removes", "reduces", "applied", "none"} {
		if !valid(doc(map[string]any{"fix_kind": k}, nil)) {
			t.Errorf("fix_kind %q must be valid", k)
		}
	}
}

// service is the service's name as a credential finding's title writes it;
// it is left out when the service is not known, and on any other rule.
// fix_kind is always there: with no recipe, "none", and fixable stays the
// "removes" case only.
func TestSvFindingsServiceAndFixKind(t *testing.T) {
	cat, err := catalog.Load("en")
	if err != nil {
		t.Fatal(err)
	}
	v := V2{Findings: []rules.Finding{
		{ID: "f_s", Rule: rules.RuleCredReadAndSend, Severity: rules.SeverityRed, Params: rules.Params{Agent: "Codex", Service: "supabase"}},
		{ID: "f_g", Rule: rules.RuleCredInGit, Severity: rules.SeverityRed, Params: rules.Params{Service: "openai"}},
		{ID: "f_u", Rule: rules.RuleCredReadable, Severity: rules.SeverityYellow, Params: rules.Params{Agent: "Codex", Service: "unknown"}},
		{ID: "f_o", Rule: rules.RuleOwnConfigWritable, Severity: rules.SeverityRed, Params: rules.Params{Agent: "Codex", Service: "supabase"}},
	}}
	var sb strings.Builder
	got := map[string]SVFinding{}
	for _, f := range svFindings(v, map[string]htmlCtx{"en": {v: v, cat: cat, sb: &sb}}, "") {
		got[f.ID] = f
	}
	for id, want := range map[string]string{"f_s": "Supabase", "f_g": "OpenAI", "f_u": "", "f_o": ""} {
		if got[id].Service != want {
			t.Errorf("%s: service = %q, want %q", id, got[id].Service, want)
		}
		if got[id].FixKind != FixKindNone || got[id].Fixable {
			t.Errorf("%s: fix_kind = %q fixable = %v, want none and false", id, got[id].FixKind, got[id].Fixable)
		}
	}
}
