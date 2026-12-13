package index

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/rules"
)

// I1, I3: the band of the worst finding; inside it, the score falls with P
// and never reaches the floor; 100 only with P = 0. A yellow finding of
// weight 0 is shown, not counted: it does not set the band; a red one of
// weight 0 still does.
func TestScoreBands(t *testing.T) {
	red := []item{{"a", rules.SeverityRed, 0}}
	yellow := []item{{"a", rules.SeverityYellow, 1}}
	yellow0 := []item{{"a", rules.SeverityYellow, 0}}
	for _, c := range []struct {
		items []item
		p     float64
		want  int
		band  string
	}{
		{red, 0, 49, BandExposed},
		{yellow, 0, 78, BandOpenGaps},
		{yellow0, 0, 100, BandContained},
		{yellow0, 12, 97, BandContained},
		{append(append([]item{}, yellow0...), yellow...), 0, 78, BandOpenGaps},
		{nil, 0, 100, BandContained},
		{red, 61, 27, BandExposed},
		{red, 47, 30, BandExposed},
		{yellow, 12, 74, BandOpenGaps},
		{red, 1e9, 0, BandExposed},
		{yellow, 1e9, 50, BandOpenGaps},
		{nil, 1e9, 80, BandContained},
	} {
		got, band := score(c.items, c.p)
		if got != c.want || band != c.band {
			t.Errorf("P=%v %v: %d %s, want %d %s", c.p, c.items, got, band, c.want, c.band)
		}
	}
	prev := 101
	for p := 0.0; p < 2000; p += 0.5 {
		v, _ := score(red, p)
		if v > prev {
			t.Fatalf("not monotonic at P=%v", p)
		}
		prev = v
	}
}

func agentInput(fs []rules.Finding) Input {
	return Input{
		GraphBuilt: true, Inference: map[string]bool{"claude-code": true},
		Agents:   []Agent{{ID: "c", Name: "Claude Code", Product: "claude-code", ConfigDir: "/h/.claude"}},
		Findings: fs, Repos: 10, RulesVersion: "1", KnowledgeVersion: "k",
	}
}

func fnd(id, rule, sev, class, radius string, actions ...rules.Action) rules.Finding {
	return rules.Finding{
		ID: id, Rule: rule, Severity: sev, Radius: radius, Params: rules.Params{Class: class},
		Evidence: rules.Evidence{Nodes: []string{"c"}}, Actions: actions,
	}
}

// I5, §2 (BV-101 decision 3): only a failed source INSIDE the agent's own
// configuration folder leaves it without a score; a source failing elsewhere no
// longer does, whatever its reason. No agent: not applicable.
func TestCoverage(t *testing.T) {
	// A failure outside the agent's folder does not void its score any more,
	// regardless of the reason code.
	for _, reason := range []string{
		graph.Reason(graph.ReasonReadError, "x"),
		graph.Reason(graph.ReasonFileCountLimitExceeded, "/r"),
		graph.Reason(graph.ReasonParseError, "hermes"),
		graph.Reason(graph.ReasonSourceUnsupported, "legacy"),
	} {
		in := agentInput(nil)
		in.SourcesFailed = []graph.SourceFailed{{Path: "/elsewhere/x", Reason: reason}}
		if a := Compute(in).Agents[0]; a.Value == nil {
			t.Errorf("%s elsewhere should not void the agent's score", reason)
		}
	}
	// A failure inside the agent's own folder (any reason) leaves no score.
	in := agentInput(nil)
	in.SourcesFailed = []graph.SourceFailed{{Path: "/h/.claude/settings.json", Reason: graph.Reason(graph.ReasonSourceUnsupported, "x")}}
	if a := Compute(in).Agents[0]; a.Value != nil || a.Unavailable != ReasonCoverage {
		t.Errorf("source in the agent's folder: %+v", a)
	}
	if m := Compute(Input{GraphBuilt: true}).Machine; m.Value != nil || m.Unavailable != ReasonNotApplicable {
		t.Errorf("no agent: %+v", m)
	}
	if m := Compute(agentInput(nil)).Machine; m.Value == nil || *m.Value != 100 || m.Band != BandContained {
		t.Errorf("one clean agent: %+v", m)
	}
}

// I6: full removes, radius_only takes to same_project, partial changes
// nothing; posture weighs 2 per medium credential.
func TestProjection(t *testing.T) {
	full := rules.Action{ID: "a_full", Completeness: rules.CompletenessFull}
	radius := rules.Action{ID: "a_radius", Completeness: rules.CompletenessRadiusOnly}
	partial := rules.Action{ID: "a_partial", Completeness: rules.CompletenessPartial}
	fs := []rules.Finding{
		fnd("f1", rules.RuleCredReadAndSend, rules.SeverityRed, rules.ClassHigh, rules.RadiusAnyProject, full, radius, partial),
		fnd("f2", rules.RuleOwnInstructionsWritable, rules.SeverityYellow, "", ""),
	}
	// P = 30 + 4 = 34: 34; without f1 (yellow, P = 4): 77; f1 same_project
	// (P = 24): 37; partial: unchanged.
	for action, want := range map[string]int{"a_full": 77, "a_radius": 37, "a_partial": 34} {
		in := agentInput(fs)
		in.Today = rules.Today{FindingID: "f1", ActionID: action}
		a := Compute(in).Agents[0]
		if *a.Value != 34 || a.Projection == nil || a.Projection.Value != want {
			t.Errorf("%s: %d → %+v, want 34 → %d", action, *a.Value, a.Projection, want)
		}
	}
	in := agentInput(nil)
	in.MediumReadable = map[string]int{"c": 3}
	if a := Compute(in).Agents[0]; *a.Value != 80+int(20*80/86) {
		t.Errorf("posture: %d", *a.Value)
	}
}

// I7: direct with the same versions and scope; not comparable when the
// rules changed, or the repositories fell more than 10%.
func TestComparison(t *testing.T) {
	v := 20
	prev := &Entry{
		IndexVersion: 1, RulesVersion: "1", KnowledgeVersion: "k",
		Agents: []EntryAgent{{Agent: "Claude Code", Value: &v}}, Scope: EntryScope{Agents: []string{"Claude Code"}, Repos: 10},
	}
	for name, c := range map[string]struct {
		mod  func(in *Input)
		want string
	}{
		"direct":     {func(in *Input) {}, CompareDirect},
		"rules":      {func(in *Input) { in.RulesVersion = "2" }, CompareNotComparableRules},
		"knowledge":  {func(in *Input) { in.KnowledgeVersion = "k2" }, CompareNotComparableRules},
		"repos -20%": {func(in *Input) { in.Repos = 8 }, CompareNotComparableScope},
		"repos -10%": {func(in *Input) { in.Repos = 9 }, CompareDirect},
		"first":      {func(in *Input) { in.Previous = nil }, CompareNone},
	} {
		in := agentInput(nil)
		in.Previous = prev
		c.mod(&in)
		if got := Compute(in).Agents[0].Comparison; got.Status != c.want {
			t.Errorf("%s: %+v, want %s", name, got, c.want)
		}
	}
}

// I9: the history keeps at most 104 entries; an invalid file is set aside
// as .invalid (never over another) and a new history starts.
func TestHistory(t *testing.T) {
	dir := t.TempDir()
	h, reset, err := ReadHistory(dir)
	if err != nil || reset || len(h.Entries) != 0 {
		t.Fatalf("empty: %+v %v %v", h, reset, err)
	}
	idx := Compute(agentInput(nil))
	for i := 0; i < MaxEntries+5; i++ {
		if err := WriteHistory(dir, h, EntryOf(idx, "2026-10-24")); err != nil {
			t.Fatal(err)
		}
		if h, _, err = ReadHistory(dir); err != nil {
			t.Fatal(err)
		}
	}
	if len(h.Entries) != MaxEntries || h.Last() == nil || *h.Last().Agents[0].Value != 100 {
		t.Errorf("entries %d", len(h.Entries))
	}
	raw, _ := os.ReadFile(filepath.Join(dir, HistoryFileName))
	for _, never := range []string{"/h/", "agent_id", "host"} {
		if strings.Contains(string(raw), never) {
			t.Errorf("history holds %q", never)
		}
	}
	for i, want := range []string{HistoryFileName + ".invalid", HistoryFileName + ".1.invalid"} {
		if err := os.WriteFile(filepath.Join(dir, HistoryFileName), []byte(`{"schema_version":1,"entries":[{"date":"x"}]}`), 0o600); err != nil {
			t.Fatal(err)
		}
		h, reset, err := ReadHistory(dir)
		if err != nil || !reset || len(h.Entries) != 0 {
			t.Errorf("invalid %d: %v %v", i, reset, err)
		}
		if _, err := os.Stat(filepath.Join(dir, want)); err != nil {
			t.Errorf("not set aside as %s", want)
		}
	}
}

// informe HTML v2 §5: the last comparable scores, oldest first, up to 8;
// a run that is not comparable with the next one cuts the series.
func TestSeries(t *testing.T) {
	n := func(v int) *int { return &v }
	e := func(rulesV string, repos int, v *int) Entry {
		return Entry{IndexVersion: Version, RulesVersion: rulesV, KnowledgeVersion: "k", Agents: []EntryAgent{{Agent: "Claude Code", Value: v}}, Scope: EntryScope{Agents: []string{"Claude Code"}, Repos: repos}}
	}
	var hist []Entry
	for i := 0; i < 10; i++ {
		hist = append(hist, e("1", 3, n(10+i)))
	}
	cur := e("1", 3, n(50))
	if got := Series(hist, cur, "Claude Code"); !reflect.DeepEqual(got, []int{13, 14, 15, 16, 17, 18, 19, 50}) {
		t.Errorf("eight: %v", got)
	}
	hist[7] = e("0", 3, n(17)) // other rules: the series starts after it
	if got := Series(hist, cur, "Claude Code"); !reflect.DeepEqual(got, []int{18, 19, 50}) {
		t.Errorf("rules cut: %v", got)
	}
	hist[9] = e("1", 3, nil) // no score: cut
	if got := Series(hist, cur, "Claude Code"); !reflect.DeepEqual(got, []int{50}) {
		t.Errorf("no score: %v", got)
	}
	if got := Series(nil, e("1", 3, nil), "Claude Code"); len(got) != 0 {
		t.Errorf("unavailable: %v", got)
	}
	hist[9] = e("1", 10, n(19)) // 10 repos, then 3: scope cut
	if got := Series(hist, cur, "Claude Code"); !reflect.DeepEqual(got, []int{50}) {
		t.Errorf("scope cut: %v", got)
	}
}

// BV-268 (Albert 20-11): the subagent rules weigh from index version 6 on,
// 0 before it; every tool is shown and weighs 0.
func TestSubagentWeights(t *testing.T) {
	for _, c := range []struct {
		rule string
		want float64
	}{
		{rules.RuleSubagentPermissiveMode, 15},
		{rules.RuleSubagentHookCommand, 10},
		{rules.RuleSubagentInlineMCP, 10},
		{rules.RuleSubagentAllTools, 0},
	} {
		f := rules.Finding{Rule: c.rule, Severity: rules.SeverityYellow}
		if got := weightIn(6, f); got != c.want {
			t.Errorf("%s weighs %v in version 6, want %v", c.rule, got, c.want)
		}
		if got := weightIn(5, f); got != 0 {
			t.Errorf("%s weighs %v in version 5, want 0", c.rule, got)
		}
		if GroupOf(c.rule) != GroupAgentConfig {
			t.Errorf("%s group %q", c.rule, GroupOf(c.rule))
		}
	}
}

// BV-274 (Albert 21-11): the two MCP rules weigh from index version 7 on.
func TestMCPSupplyWeights(t *testing.T) {
	user := rules.Finding{Rule: rules.RuleMCPUnpinnedLaunch, Severity: rules.SeverityYellow, Radius: rules.RadiusAnyProject}
	project := rules.Finding{Rule: rules.RuleMCPUnpinnedLaunch, Severity: rules.SeverityYellow, Radius: rules.RadiusSameProject}
	auto := rules.Finding{Rule: rules.RuleMCPProjectAutoApprove, Severity: rules.SeverityYellow}
	for _, c := range []struct {
		f    rules.Finding
		v7   float64
		name string
	}{{user, 9, "unpinned, every project"}, {project, 6, "unpinned, one project"}, {auto, 8, "auto-approve"}} {
		if got := weightIn(7, c.f); got != c.v7 {
			t.Errorf("%s weighs %v in version 7, want %v", c.name, got, c.v7)
		}
		if got := weightIn(6, c.f); got != 0 {
			t.Errorf("%s weighs %v in version 6, want 0", c.name, got)
		}
	}
	if GroupOf(rules.RuleMCPUnpinnedLaunch) != GroupPackage || GroupOf(rules.RuleMCPProjectAutoApprove) != GroupAgentConfig {
		t.Error("groups")
	}
}

// An archived reference server weighs as an unpinned launch, with the same
// radius rule, and the index stayed at version 7 for it (version 8 is
// wallet_reachable, version 9 mcp_shared_memory, version 10 home_assistant_own_token).
func TestMCPArchivedWeights(t *testing.T) {
	if Version != 10 {
		t.Errorf("index version %d, want 10", Version)
	}
	for _, r := range []string{rules.RadiusAnyProject, rules.RadiusSameProject} {
		archived := rules.Finding{Rule: rules.RuleMCPArchivedReferenceServer, Severity: rules.SeverityYellow, Radius: r}
		unpinned := rules.Finding{Rule: rules.RuleMCPUnpinnedLaunch, Severity: rules.SeverityYellow, Radius: r}
		for _, v := range []int{6, 7} {
			if a, u := weightIn(v, archived), weightIn(v, unpinned); a != u {
				t.Errorf("%s, version %d: archived weighs %v, unpinned %v", r, v, a, u)
			}
		}
	}
	if GroupOf(rules.RuleMCPArchivedReferenceServer) != GroupPackage {
		t.Error("group")
	}
}

// BV-343: wallet_reachable weighs as a credential of class high, 20 red and
// 8 yellow, whatever its radius; 0 before index version 8. It is in the keys
// group.
func TestWalletReachableWeights(t *testing.T) {
	for _, c := range []struct {
		sev, radius string
		want        float64
	}{
		{rules.SeverityRed, rules.RadiusAnyProject, 20},
		{rules.SeverityRed, rules.RadiusSameProject, 20},
		{rules.SeverityYellow, rules.RadiusAnyProject, 8},
	} {
		f := rules.Finding{Rule: rules.RuleWalletReachable, Severity: c.sev, Radius: c.radius}
		if got := weightIn(8, f); got != c.want {
			t.Errorf("%s %s: %v, want %v", c.sev, c.radius, got, c.want)
		}
		if got := weightIn(7, f); got != 0 {
			t.Errorf("version 7: %v", got)
		}
	}
	if GroupOf(rules.RuleWalletReachable) != GroupKeys {
		t.Error("group")
	}
}

// mcp_shared_memory weighs 6, as foreign_agent_instructions_writable, from
// index version 9, and on every agent that shares the memory.
func TestSharedMemoryWeights(t *testing.T) {
	f := rules.Finding{
		ID: "f_m", Rule: rules.RuleMCPSharedMemory, Severity: rules.SeverityYellow,
		Params:   rules.Params{Agent: "A", TargetAgent: "B", Count: 2},
		Evidence: rules.Evidence{Nodes: []string{"agent_a", "agent_b", "agent_mcp_x"}},
	}
	if got := weightIn(9, f); got != 6 {
		t.Errorf("version 9: %v, want 6", got)
	}
	if got := weightIn(8, f); got != 0 {
		t.Errorf("version 8: %v, want 0", got)
	}
	if GroupOf(rules.RuleMCPSharedMemory) != GroupAgentInstructions {
		t.Error("group")
	}
	byAgent, _ := groupFindings([]rules.Finding{f})
	if len(byAgent["agent_a"]) != 1 || len(byAgent["agent_b"]) != 1 || len(byAgent["agent_mcp_x"]) != 0 {
		t.Errorf("by agent %v", byAgent)
	}
}

// home_assistant_own_token weighs 10, as wallet_reachable, from index version
// 10 and nothing before, and counts with the keys.
func TestHomeAssistantOwnTokenWeights(t *testing.T) {
	f := rules.Finding{
		ID: "f_ha", Rule: rules.RuleHomeAssistantOwnToken, Severity: rules.SeverityRed,
		Params:   rules.Params{Agent: "A", Service: "Home Assistant", Count: 1},
		Evidence: rules.Evidence{Nodes: []string{"agent_a", "cred_x"}},
	}
	if got := weightIn(10, f); got != 10 {
		t.Errorf("version 10: %v, want 10", got)
	}
	if got := weightIn(9, f); got != 0 {
		t.Errorf("version 9: %v, want 0", got)
	}
	if GroupOf(rules.RuleHomeAssistantOwnToken) != GroupKeys {
		t.Error("group")
	}
}
