package report

import (
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/index"
	"github.com/qtorb/rosmarops/internal/rules"
)

// The UXR-7 case: the computer is at 7 because of an agent today's action does
// not touch; the action raises Cline from 9 to 10. The space shows one rise,
// the computer's, and here the computer does not move: 7 to 7, and the action
// card says nothing about a score (before, it said «Cline's score rises from 9
// to 10» and the space drew «7 → 10»).
func TestTodayFiguresAreTheComputers(t *testing.T) {
	val := func(n int) *int { return &n }
	low := index.AgentIndex{Agent: "Codex", AgentID: "a_codex"}
	low.Value = val(7)
	cline := index.AgentIndex{Agent: "Cline", AgentID: "a_cline"}
	cline.Value = val(9)
	cline.Projection = &index.Projection{ActionID: "a_fix", Value: 10}
	v := V2{
		Today: rules.Today{FindingID: "f_today", ActionID: "a_fix"},
		Findings: []rules.Finding{{
			ID: "f_today", Rule: rules.RuleCredReadable, Severity: rules.SeverityRed,
			Evidence: rules.Evidence{Nodes: []string{"a_cline"}},
			Actions:  []rules.Action{{ID: "a_fix", Code: rules.ActionAskReadRule, Completeness: rules.CompletenessFull}},
		}},
		Index: index.Index{
			Agents:  []index.AgentIndex{low, cline},
			Machine: index.MachineScore{Score: index.Score{Value: val(7)}, AgentID: "a_codex"},
			Scope:   index.Scope{Evaluated: []string{"Codex", "Cline"}},
		},
	}
	top := svTopAction(v)
	if top == nil || top.ScoreFrom != 7 || top.ScoreTo != 7 {
		t.Fatalf("top action = %+v, want the computer's 7 -> 7", top)
	}
	ctxs, err := svCtxs(v, "")
	if err != nil {
		t.Fatal(err)
	}
	for lang, c := range ctxs {
		for _, l := range svStep2Lines(c) {
			if strings.Contains(l, "9") || strings.Contains(l, "10") {
				t.Errorf("%s: step 2 shows an agent's rise: %q", lang, l)
			}
		}
	}

	// When the action touches the lowest agent too, the computer rises to the
	// lowest score after it, and step 2 says so with the computer's figures.
	v.Index.Agents[0].Projection = &index.Projection{ActionID: "a_fix", Value: 12}
	top = svTopAction(v)
	if top == nil || top.ScoreFrom != 7 || top.ScoreTo != 10 {
		t.Fatalf("top action = %+v, want the computer's 7 -> 10", top)
	}
	want := ctxs["en"].cat.Text("html.today.projection", map[string]string{"now": "7", "then": "10"})
	ctxs, _ = svCtxs(v, "")
	if got := svStep2Lines(ctxs["en"]); len(got) == 0 || got[0] != want {
		t.Errorf("step 2 = %q, want first %q", got, want)
	}
}

// With no time limit known for the run, the projects line says how many
// projects and nothing about a limit; with one, the signed line as before.
func TestMetaWithoutALimit(t *testing.T) {
	v := V2{repos: 48}
	ctxs, err := svCtxs(v, "")
	if err != nil {
		t.Fatal(err)
	}
	for lang, c := range ctxs {
		if got, want := svMeta(c), c.cat.Text("html.meta.projects.nolimit.other", map[string]string{"projects": "48"}); got != want {
			t.Errorf("%s: no limit: %q, want %q", lang, got, want)
		}
		if strings.Contains(svMeta(c), "0") && !strings.Contains(svMeta(c), "48") {
			t.Errorf("%s: %q", lang, svMeta(c))
		}
	}
	v.limitMinutes = 15
	ctxs, _ = svCtxs(v, "")
	for lang, c := range ctxs {
		if got, want := svMeta(c), c.cat.Text("html.meta.projects.other", map[string]string{"projects": "48", "minutes": "15"}); got != want {
			t.Errorf("%s: limit: %q, want %q", lang, got, want)
		}
	}
	v.repos = 1
	v.limitMinutes = 0
	ctxs, _ = svCtxs(v, "")
	if got, want := svMeta(ctxs["es"]), "1 proyecto revisado"; got != want {
		t.Errorf("one project, no limit: %q, want %q", got, want)
	}
}
