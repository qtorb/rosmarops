package report

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/index"
	"github.com/qtorb/rosmarops/internal/kit"
	"github.com/qtorb/rosmarops/internal/results"
	"github.com/qtorb/rosmarops/internal/rules"
)

// findings[].agent_id is the id agents[] gives the agent (its product), the
// agent the report shows the finding under (agentOfFinding); a finding of the
// whole computer, or one whose agent the report does not resolve, has none.
func TestSvFindingAgentIsTheReportsAgentByProduct(t *testing.T) {
	val := func(n int) *int { return &n }
	cc := index.AgentIndex{Agent: "Claude Code", AgentID: "agent_ai_client_aaaa"}
	cc.Value = val(30)
	cx := index.AgentIndex{Agent: "Codex", AgentID: "agent_ai_client_bbbb"}
	cx.Value = val(12)
	v := V2{
		AgentsOverview: []rules.OverviewAgent{
			{Agent: "Claude Code", AgentID: "agent_ai_client_aaaa", Product: "claude-code", Evaluated: true},
			{Agent: "Codex", AgentID: "agent_ai_client_bbbb", Product: "codex", Evaluated: true},
			{Agent: "Continue", AgentID: "agent_ai_client_cccc", Product: "continue"},
			{Agent: "Some tool", AgentID: "agent_ai_client_dddd"},
		},
		Index: index.Index{Agents: []index.AgentIndex{cc, cx}},
		Findings: []rules.Finding{
			{ID: "f_cc", Rule: rules.RuleOwnConfigWritable, Evidence: rules.Evidence{Nodes: []string{"agent_ai_client_aaaa", "file_x"}}},
			{ID: "f_cx", Rule: rules.RuleCredReadable, Evidence: rules.Evidence{Nodes: []string{"agent_ai_client_bbbb"}}},
			{ID: "f_git", Rule: rules.RuleCredInGit, Evidence: rules.Evidence{Nodes: []string{"cred_1"}}},
			{ID: "f_unscored", Rule: rules.RuleOwnConfigWritable, Evidence: rules.Evidence{Nodes: []string{"agent_ai_client_cccc"}}},
			{ID: "f_none", Rule: rules.RuleOwnConfigWritable},
		},
	}
	want := map[string]string{"f_cc": "claude-code", "f_cx": "codex"}
	products := svProductOf(v)
	for _, f := range v.Findings {
		got := svFindingAgent(v, f, products)
		w, has := want[f.ID]
		switch {
		case has && (got == nil || *got != w):
			t.Errorf("%s: agent_id = %v, want %q", f.ID, got, w)
		case !has && got != nil:
			t.Errorf("%s: agent_id = %q, want null", f.ID, *got)
		}
		if has && !rules.IsMachineFinding(f) {
			// The report's own resolution names the same agent.
			ai, ok := agentOfFinding(v, f)
			if !ok || products[ai.AgentID] != w {
				t.Errorf("%s: the report resolves %v, the package %q", f.ID, ai, w)
			}
		}
	}
	// The report still puts the computer's finding under its lowest-scored
	// agent (Codex) for the score; the package gives it no agent.
	if ai, ok := agentOfFinding(v, v.Findings[2]); !ok || ai.Agent != "Codex" {
		t.Errorf("report agent of cred_in_git = %v, want Codex", ai)
	}
}

func TestSvComputerName(t *testing.T) {
	long := ""
	for i := 0; i < 70; i++ {
		long += "é"
	}
	cases := []struct{ in, want string }{
		{"ALBERT-PC", "ALBERT-PC"},
		{"  mac.local \n", "mac.local"},
		{"", ""},
		{"   ", ""},
		{"a\nb", "a⟨U+000A⟩b"},
		{"x\u202ey", "x⟨U+202E⟩y"},
		{long, string([]rune(long)[:59]) + "…"},
	}
	for _, c := range cases {
		got := svComputerName(c.in)
		if got != c.want {
			t.Errorf("svComputerName(%q) = %q, want %q", c.in, got, c.want)
		}
		if n := len([]rune(got)); n > svComputerMax {
			t.Errorf("svComputerName(%q) has %d characters, more than %d", c.in, n, svComputerMax)
		}
		for _, r := range got {
			if r < 0x20 || r == 0x7f {
				t.Errorf("svComputerName(%q) keeps control character %U", c.in, r)
			}
		}
	}
}

// The package carries the system's name for the computer, and none when the
// system gives none; each finding carries its rule's group, and a rule in no
// group carries none. The package still validates against space-view.v1.
func TestSpaceViewComputerNameAndGroup(t *testing.T) {
	old := hostname
	t.Cleanup(func() { hostname = old })
	v := V2{
		GeneratedAt: "2026-12-17T10:00:00Z", OS: "windows",
		Findings: []rules.Finding{
			{ID: "f_a", Rule: rules.RuleCredReadable, Severity: "red"},
			{ID: "f_b", Rule: "rule_in_no_group", Severity: "yellow"},
		},
	}
	for _, name := range []string{"ALBERT-PC", ""} {
		hostname = func() string { return name }
		g := &graph.Graph{}
		g.Provenance.HostID = "host_0123456789abcdef"
		sv, err := BuildSpaceView(v, g, "/h", "0.25.0")
		if err != nil {
			t.Fatal(err)
		}
		if sv.ComputerName != name {
			t.Errorf("computer_name = %q, want %q", sv.ComputerName, name)
		}
		if _, err := RenderSpaceViewJSON(sv); err != nil {
			t.Errorf("hostname %q: the package does not validate: %v", name, err)
		}
		if sv.Findings[0].Group != index.GroupKeys || sv.Findings[1].Group != "" {
			t.Errorf("groups = %q, %q; want %q and none", sv.Findings[0].Group, sv.Findings[1].Group, index.GroupKeys)
		}
	}
}

// The computer's name goes inside the sealed package and nowhere in its
// bytes on disk: neither the clear header nor the file name carries it.
func TestComputerNameOnlyInsideTheSealedPackage(t *testing.T) {
	old := hostname
	t.Cleanup(func() { hostname = old })
	const name = "ZZ-COMPUTER-NAME-7Q"
	hostname = func() string { return name }
	g := &graph.Graph{}
	g.Provenance.HostID = "host_0123456789abcdef"
	v := V2{GeneratedAt: "2026-12-17T10:00:00Z", OS: "windows"}
	sec, err := kit.NewSecret(make([]byte, kit.SaltSize))
	if err != nil {
		t.Fatal(err)
	}
	kitID, err := kit.NewKitID()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	p, err := WriteResultsPackage(v, g, "/h", "0.25.0", sec.Key, kitID, kit.KeyID(sec.Key), time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC), dir)
	if err != nil || p == "" {
		t.Fatalf("WriteResultsPackage = %q, %v", p, err)
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), name) || strings.Contains(p, name) {
		t.Error("the computer's name is in the clear bytes or the name of the sealed package")
	}
	pkg, err := results.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	content, err := results.Open(sec.Key, pkg)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(content), `"computer_name":"`+name+`"`) {
		t.Error("the opened package does not carry computer_name")
	}
}
