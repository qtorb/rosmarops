package integration_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/qtorb/rosmarops/internal/guard"
	"github.com/qtorb/rosmarops/internal/knowledge"
	"github.com/qtorb/rosmarops/internal/pipeline"
	"github.com/qtorb/rosmarops/internal/report"
	"github.com/qtorb/rosmarops/internal/rules"
)

// «Fix it» applies the change the report explains. The report picks a
// finding's main action while it is built; the window and `rosmarops fix`
// read the finding back from the report file, which does not carry what
// orders the actions. For every finding of the full machine that has a
// one-click fix, the recipe planned from the file is the report's main
// action, on both machines.
func TestFixAppliesTheChangeTheReportExplains(t *testing.T) {
	for name, configured := range map[string]bool{"configured": true, "detected only": false} {
		in, scans := fullMachineInput(configured)
		res, err := pipeline.Assemble(in)
		if err != nil {
			t.Fatalf("%s: Assemble: %v", name, err)
		}
		g := res.Graph
		bases, err := knowledge.All()
		if err != nil {
			t.Fatal(err)
		}
		fres, err := pipeline.Assemble(pipeline.Factory(in))
		if err != nil {
			t.Fatalf("%s: Assemble(Factory): %v", name, err)
		}
		v1 := report.Build("0.10.3-test", nil, nil, len(in.RepoRoots), 0, 0, 0, nil)
		built, _ := report.BuildV2(report.V2Input{
			Graph: &g, GraphSHA256: graphSHA(res.Encoded), Base: bases[knowledge.ClaudeCodeProduct], Bases: bases,
			RepoRoots: in.RepoRoots, V1: v1, GeneratedAt: fmNow, Salt: fmSalt,
			ClaudeSettings: &scans.Settings, Home: fmHome,
			Hermes: scans.Hermes, Codex: scans.Codex, Grok: scans.Grok, Cline: scans.Cline,
			FactoryGraph: &fres.Graph,
		})
		raw, err := report.RenderV2JSON(built)
		if err != nil {
			t.Fatalf("%s: RenderV2JSON: %v", name, err)
		}
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, report.V2FileName), raw, 0o600); err != nil {
			t.Fatal(err)
		}
		read, err := report.ReadV2(dir, nil, 0)
		if err != nil {
			t.Fatalf("%s: ReadV2: %v", name, err)
		}
		explained := map[string]string{}
		for _, f := range built.Findings {
			if a, ok := rules.BestAction(f, built.Findings); ok {
				explained[f.ID] = a.Code
			}
		}
		noEnv := func(string) string { return "" }
		fixable := 0
		for _, f := range read.Findings {
			p, err := guard.PlanFor(f, fmHome, noEnv)
			if err != nil {
				continue
			}
			fixable++
			if p.Recipe != explained[f.ID] {
				t.Errorf("%s: %s (%s): the report explains %s and «Fix it» applies %s", name, f.ID, f.Rule, explained[f.ID], p.Recipe)
			}
			// The file's finding and the built one pick the same main action.
			if a, ok := rules.BestAction(f, read.Findings); !ok || a.Code != explained[f.ID] {
				t.Errorf("%s: %s: main action %s from the file, %s when built", name, f.ID, a.Code, explained[f.ID])
			}
		}
		if fixable < 10 {
			t.Errorf("%s: only %d findings with a one-click fix: the check proves little", name, fixable)
		}
		t.Logf("%s: %d findings with a one-click fix", name, fixable)
	}
}
