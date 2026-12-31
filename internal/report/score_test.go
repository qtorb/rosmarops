package report

import (
	"reflect"
	"testing"

	"github.com/qtorb/rosmarops/internal/index"
)

// legacySheetScore is the report's first-screen score as it was computed
// before ShownScore became the one function every surface uses; the oracle
// that ShownScore gives the same value in the cases that existed.
func legacySheetScore(v V2) index.MachineScore {
	m := v.Index.Machine
	if m.Value != nil {
		return m
	}
	s := scoredAgentsOf(v)
	if len(s) == 0 {
		return m
	}
	a := s[0]
	out := index.MachineScore{Score: index.Score{Value: a.Value, Band: a.Band}, AgentID: a.AgentID}
	l := a.Letter
	out.Letter = &l
	out.FactoryValue = a.Factory.Value
	return out
}

func scoreAgent(name, id string, v *int, band string) index.AgentIndex {
	a := index.AgentIndex{Agent: name, AgentID: id, Score: index.Score{Value: v, Band: band}}
	cls := "D"
	a.Letter = index.Class{Class: &cls, MissingAxes: []string{}, Rule: index.ClassRule}
	a.Factory.Value = v
	return a
}

func TestShownScore(t *testing.T) {
	p := func(n int) *int { return &n }
	cases := []struct {
		name  string
		index index.Index
		want  *int
		agent string
		why   string
	}{
		{
			name: "machine score",
			index: index.Index{
				Machine: index.MachineScore{Score: index.Score{Value: p(29), Band: index.BandExposed}, AgentID: "a"},
				Agents:  []index.AgentIndex{scoreAgent("Cline", "a", p(29), index.BandExposed), scoreAgent("Codex", "b", p(60), index.BandOpenGaps)},
			},
			want: p(29), agent: "a",
		},
		{
			name: "an agent not evaluated, others evaluated: the lowest evaluated",
			index: index.Index{
				Machine: index.MachineScore{Score: index.Score{Unavailable: index.ReasonAgentsNotEvaluated}},
				Agents:  []index.AgentIndex{scoreAgent("Codex", "b", p(29), index.BandExposed), scoreAgent("Cline", "a", p(7), index.BandExposed), scoreAgent("Cursor", "c", nil, "")},
				Scope:   index.Scope{Evaluated: []string{"Cline", "Codex", "Cursor"}, NotEvaluated: []string{"Antigravity", "Cline CLI"}},
			},
			want: p(7), agent: "a",
		},
		{
			name: "a tie is broken by name",
			index: index.Index{
				Machine: index.MachineScore{Score: index.Score{Unavailable: index.ReasonAgentsNotEvaluated}},
				Agents:  []index.AgentIndex{scoreAgent("Cursor", "c", p(40), index.BandExposed), scoreAgent("Codex", "b", p(40), index.BandExposed)},
			},
			want: p(40), agent: "b",
		},
		{
			name: "no agent evaluated",
			index: index.Index{
				Machine: index.MachineScore{Score: index.Score{Unavailable: index.ReasonAgentsNotEvaluated}},
				Scope:   index.Scope{NotEvaluated: []string{"Antigravity"}},
			},
			why: index.ReasonAgentsNotEvaluated,
		},
		{
			name: "coverage: evaluated agents without a value",
			index: index.Index{
				Machine: index.MachineScore{Score: index.Score{Unavailable: index.ReasonCoverage}},
				Agents:  []index.AgentIndex{scoreAgent("Cline", "a", nil, "")},
			},
			why: index.ReasonCoverage,
		},
		{
			name:  "no agent",
			index: index.Index{Machine: index.MachineScore{Score: index.Score{Unavailable: index.ReasonNotApplicable}}},
			why:   index.ReasonNotApplicable,
		},
		{
			name:  "repository review",
			index: index.Index{Machine: index.MachineScore{Score: index.Score{Unavailable: index.ReasonRepositoryReview}}, Agents: []index.AgentIndex{scoreAgent("Cline", "a", nil, "")}},
			why:   index.ReasonRepositoryReview,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			v := V2{Index: c.index}
			got := ShownScore(v)
			if !reflect.DeepEqual(got, legacySheetScore(v)) {
				t.Fatalf("ShownScore = %+v, the first screen's score was %+v", got, legacySheetScore(v))
			}
			if !reflect.DeepEqual(got, htmlCtx{v: v}.sheetScore()) {
				t.Fatalf("sheetScore does not use ShownScore")
			}
			switch {
			case c.want == nil && got.Value != nil:
				t.Fatalf("score %d, want none", *got.Value)
			case c.want != nil && (got.Value == nil || *got.Value != *c.want || got.AgentID != c.agent):
				t.Fatalf("score %+v, want %d from %q", got, *c.want, c.agent)
			case c.want == nil && got.Unavailable != c.why:
				t.Fatalf("reason %q, want %q", got.Unavailable, c.why)
			}
		})
	}
}
