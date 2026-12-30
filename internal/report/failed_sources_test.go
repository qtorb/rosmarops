package report_test

import (
	"strings"
	"testing"
	"time"

	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/knowledge"
	"github.com/qtorb/rosmarops/internal/memory"
	"github.com/qtorb/rosmarops/internal/platform"
	"github.com/qtorb/rosmarops/internal/report"
	"github.com/qtorb/rosmarops/internal/scan/secrets"
)

// failedRun is fixedRun's two runs, both repositories finished, with the
// second graph changed by mod (its failed sources).
func failedRun(t *testing.T, mod func(*graph.Graph)) (report.V2, report.V2) {
	t.Helper()
	sbSecret := "sb_secret_" + strings.Repeat("S", 22) + "_" + strings.Repeat("T", 8)
	first := v2GraphWith(t, []platform.CredentialEntry{
		{Path: "/src/a/dashboard/.env.local", Line: 4, Key: "SUPABASE_SERVICE_ROLE_KEY", Value: secrets.NewSecretValue(serviceRoleJWT)},
		{Path: "/src/b/.env", Line: 1, Key: "SUPABASE_SECRET_KEY", Value: secrets.NewSecretValue(sbSecret)},
	}, nil)
	second := v2GraphWith(t, []platform.CredentialEntry{
		{Path: "/src/a/dashboard/.env.local", Line: 4, Key: "SUPABASE_SERVICE_ROLE_KEY", Value: secrets.NewSecretValue(serviceRoleJWT)},
	}, nil)
	mod(&second)
	base, err := knowledge.ClaudeCode()
	if err != nil {
		t.Fatal(err)
	}
	in := func(prev memory.File, at time.Time) report.V2Input {
		return report.V2Input{
			GraphSHA256: strings.Repeat("ab", 32), Base: base, RepoRoots: []string{"/src/a", "/src/b"},
			ReposCompleted: []string{"/src/a", "/src/b"}, Families: [][]string{{"/src/a"}, {"/src/b"}},
			V1: report.Build("t", nil, nil, 0, 0, 0, 0, nil), GeneratedAt: at, Salt: []byte("memory-salt"), Memory: prev,
		}
	}
	a := in(memory.File{}, v2Now)
	a.Graph = &first
	run1, _ := report.BuildV2(a)
	b := in(run1.NextMemory(), v2Now.Add(24*time.Hour))
	b.Graph = &second
	b.PreviousFindings = run1.Findings
	run2, _ := report.BuildV2(b)
	return run1, run2
}

func failing(paths ...string) func(*graph.Graph) {
	return func(g *graph.Graph) {
		for _, p := range paths {
			g.Coverage.SourcesFailed = append(g.Coverage.SourcesFailed, graph.SourceFailed{Path: p, Reason: graph.ReasonParseError})
		}
	}
}

// A failed source does not stop the base from advancing, and a finding that
// depends on it is not fixed.
func TestBuildV2_FailedSourceAdvancesTheBase(t *testing.T) {
	run1, _ := failedRun(t, failing())
	day1 := run1.NextMemory().LastChecked.Date

	// In /src/b: that repository was not checked in full, so its gone
	// finding is not checked; the base moves to this run.
	_, run2 := failedRun(t, failing("/src/b/.agents/skills"))
	if len(run2.Memory.Resolved) != 0 || run2.Memory.Counts[memory.VerdictNotChecked] != 1 || len(run2.Memory.NoLongerObserved) != 0 {
		t.Errorf("failed source in the repository: memory %+v", run2.Memory)
	}
	if lc := run2.NextMemory().LastChecked; lc == nil || lc.Date == day1 {
		t.Errorf("failed source in the repository: the base did not advance: %+v", lc)
	}

	// In /src/a: /src/b's finding is fixed as usual.
	_, run2 = failedRun(t, failing("/src/a/.claude/settings.json"))
	if len(run2.Memory.Resolved) != 1 || run2.Memory.Counts[memory.VerdictNotChecked] != 0 {
		t.Errorf("failed source in another repository: memory %+v", run2.Memory)
	}

	// In Claude Code's own folder: the gone finding is Claude Code's (what it
	// can reach depends on its settings), so it is not checked.
	_, run2 = failedRun(t, failing("/h/.claude/settings.local.json"))
	if len(run2.Memory.Resolved) != 0 || run2.Memory.Counts[memory.VerdictNotChecked] != 1 {
		t.Errorf("failed source of an agent: memory %+v", run2.Memory)
	}

	// Somewhere RosmarOps cannot place: nothing gone is fixed.
	_, run2 = failedRun(t, failing("/etc/unknown/config.json"))
	if len(run2.Memory.Resolved) != 0 || run2.Memory.Counts[memory.VerdictNotChecked] != 1 {
		t.Errorf("unplaced failed source: memory %+v", run2.Memory)
	}
	if lc := run2.NextMemory().LastChecked; lc == nil || lc.Date == day1 {
		t.Errorf("unplaced failed source: the base did not advance: %+v", lc)
	}
}

// Every source failed (nothing read): the base stays where it was.
func TestBuildV2_EveryFailedSourceKeepsTheBase(t *testing.T) {
	run1, run2 := failedRun(t, func(g *graph.Graph) {
		failing("/src/b/.agents/skills")(g)
		g.Coverage.SourcesRead = nil
	})
	if lc := run2.NextMemory().LastChecked; lc == nil || lc.Date != run1.NextMemory().LastChecked.Date {
		t.Errorf("the base advanced with every source failed: %+v", lc)
	}
	if len(run2.Memory.Resolved) != 0 || run2.Memory.Counts[memory.VerdictNotChecked] != 1 {
		t.Errorf("memory %+v", run2.Memory)
	}
}
