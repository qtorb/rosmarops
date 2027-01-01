package main

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/qtorb/rosmarops/internal/index"
	"github.com/qtorb/rosmarops/internal/report"
)

// The start window shows the score the report shows: with an agent present
// that cannot be evaluated yet and others evaluated, the lowest evaluated
// agent's; «No score: {reason}» only when no agent is evaluated.
func TestStartWindowScoreIsTheReportScore(t *testing.T) {
	cat := startCat(t, "es")
	now := time.Date(2026, 12, 31, 13, 0, 0, 0, time.Local)
	p := func(n int) *int { return &n }
	notEvaluated := index.MachineScore{Score: index.Score{Unavailable: index.ReasonAgentsNotEvaluated}}

	t.Run("an agent not evaluated, others evaluated", func(t *testing.T) {
		var v report.V2
		v.Index = index.Index{
			Machine: notEvaluated,
			Agents: []index.AgentIndex{
				{Agent: "Codex", AgentID: "codex", Score: index.Score{Value: p(29), Band: index.BandExposed}},
				{Agent: "Cline", AgentID: "cline", Score: index.Score{Value: p(7), Band: index.BandExposed}},
				{Agent: "Cursor", AgentID: "cursor", Score: index.Score{Value: p(41), Band: index.BandExposed}},
			},
			Scope: index.Scope{Evaluated: []string{"Cline", "Codex", "Cursor"}, NotEvaluated: []string{"Antigravity", "Cline CLI"}},
		}
		_, score, reason, band := startCounts(v)
		if score == nil || *score != 7 || reason != "" {
			t.Fatalf("startCounts: score %v reason %q, want 7 and no reason", score, reason)
		}
		if m := report.ShownScore(v); m.Value == nil || *m.Value != *score {
			t.Fatalf("the window's score is not the report's: %+v", m)
		}
		d := startData{hasRun: true, lastRun: now, score: score, reason: reason, band: band}
		rv := resultView(cat, d, startResult{}, time.Time{}, now)
		if rv.Title != "7 · Expuesto" || !reflect.DeepEqual(rv.Lines, []string{"0 problemas en rojo · 0 en ámbar"}) {
			t.Fatalf("result: %q %q", rv.Title, rv.Lines)
		}
		if iv := idleView(cat, d, now, noteNone); !strings.Contains(strings.Join(iv.Lines, "\n"), "7 · Expuesto") {
			t.Fatalf("idle: %q", iv.Lines)
		}
	})

	t.Run("no agent evaluated", func(t *testing.T) {
		var v report.V2
		v.Index = index.Index{Machine: notEvaluated, Scope: index.Scope{NotEvaluated: []string{"Antigravity"}}}
		_, score, reason, _ := startCounts(v)
		if score != nil || reason != index.ReasonAgentsNotEvaluated {
			t.Fatalf("startCounts: score %v reason %q", score, reason)
		}
		rv := resultView(cat, startData{hasRun: true, lastRun: now, reason: reason}, startResult{}, time.Time{}, now)
		want := []string{"Sin nota: ninguno de los agentes encontrados se puede evaluar todavía", "0 problemas en rojo · 0 en ámbar"}
		if rv.Title != "Este ordenador" || !reflect.DeepEqual(rv.Lines, want) {
			t.Fatalf("result: %q %q", rv.Title, rv.Lines)
		}
	})
}
