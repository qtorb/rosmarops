package report

import (
	"testing"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/rules"
)

// A wallet row of two agents takes the plural sentence: in Spanish the verb
// agrees with both («pueden»), where one agent keeps «puede».
func TestWalletRowTitlePlural(t *testing.T) {
	wallet := func(id, agent string) rules.Finding {
		return rules.Finding{
			ID: id, Rule: rules.RuleWalletReachable, RuleVersion: rules.RuleVersion, Severity: rules.SeverityYellow,
			Confidence: rules.ConfidenceHigh, Params: rules.Params{Agent: agent, Service: "solana_cli"},
			Evidence: rules.Evidence{Nodes: []string{"agent_" + id, "cred_wallet"}, Edges: []string{}, Locations: []string{}, Assumptions: []string{}},
			Actions:  []rules.Action{},
		}
	}
	two := V2{Findings: []rules.Finding{wallet("w1", "Claude Code"), wallet("w2", "Codex")}}
	one := V2{Findings: []rules.Finding{wallet("w1", "Claude Code")}}
	for _, tc := range []struct {
		lang, two, one string
	}{
		{"es", "Claude Code y Codex pueden leer la carpeta de tu cartera de Solana CLI sin preguntarte.", "Claude Code puede leer la carpeta de tu cartera de Solana CLI sin preguntarte."},
		{"en", "Claude Code and Codex can read your Solana CLI wallet folder without asking you.", "Claude Code can read your Solana CLI wallet folder without asking you."},
	} {
		cat, _ := catalog.Load(tc.lang)
		c := htmlCtx{v: two, cat: cat, rows: credRows(two)}
		if got := c.rowTitle(two.Findings[0]); got != escapeHTML(tc.two) {
			t.Errorf("%s, two agents: %q, want %q", tc.lang, got, escapeHTML(tc.two))
		}
		c = htmlCtx{v: one, cat: cat, rows: credRows(one)}
		if got := c.rowTitle(one.Findings[0]); got != escapeHTML(tc.one) {
			t.Errorf("%s, one agent: %q, want %q", tc.lang, got, escapeHTML(tc.one))
		}
	}
}
