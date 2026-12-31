package report

import "github.com/qtorb/rosmarops/internal/index"

// ShownScore is the computer's score as every surface shows it: the report's
// first screen, statusline, the space view and the start window.
//
// It is index.machine when the computer has one. index.machine exists only
// when every agent present is evaluated; when it has none because an agent
// present has no knowledge base yet but another one is evaluated, the score
// shown is the lowest evaluated agent's, with its class and factory score
// (ADR 0010 and its exception in ADR 0078). With no evaluated agent it is
// index.machine as it is, with no value and its reason in Unavailable.
//
// One function so that no surface shows a score another one does not.
func ShownScore(v V2) index.MachineScore {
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
