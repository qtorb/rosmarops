package rules_test

import (
	"slices"
	"testing"

	"github.com/qtorb/rosmarops/internal/platform"
	"github.com/qtorb/rosmarops/internal/rules"
)

// Antigravity CLI changed its default agentMode to auto in 1.5.7 and
// RosmarOps cannot read the installed version. With agentMode not written,
// the mode is the factory Auto, and the rows whose decider depends on that
// default (writing files, running commands, sending out) carry
// default_mode_depends_on_version, with the asterisk. With agentMode written
// (default or auto), or a level set by toolPermission, they do not.
func TestBV244_AntigravityDefaultModeDependsOnVersion(t *testing.T) {
	marked := []string{rules.RowWritesFiles, rules.RowRunsCommands, rules.RowSendsOut}
	others := []string{rules.RowReadsFiles, rules.RowChangesOtherAgents, rules.RowModelProvider}
	settings := func(agentMode, toolPermission string) platform.AntigravityScan {
		return platform.AntigravityScan{ConfigDir: agGemini, Present: true, Settings: platform.AntigravitySettings{
			Path: agSettings, Status: platform.MCPSourceRead, AgentMode: agentMode, ToolPermission: toolPermission,
		}}
	}
	has := func(c rules.OverviewCell) bool {
		return slices.Contains(c.Data.Assumptions, rules.AssumeDefaultModeDependsOnVersion)
	}

	// agentMode not written: the assumption and the asterisk on the three rows;
	// the deciders are those of auto: the reviewer model.
	_, res, client := antigravityEvaluate(t, settings("", ""), nil, nil, nil, nil)
	for _, row := range marked {
		c := agCell(t, res, client, row)
		if !has(c) || !c.Assumed {
			t.Errorf("agentMode not written, %s: want %s and the asterisk, got %+v", row, rules.AssumeDefaultModeDependsOnVersion, c)
		}
	}
	for _, row := range others {
		if c := agCell(t, res, client, row); has(c) {
			t.Errorf("agentMode not written, %s: must not carry %s, got %+v", row, rules.AssumeDefaultModeDependsOnVersion, c)
		}
	}
	want := map[string]string{rules.RowWritesFiles: rules.DeciderModel, rules.RowRunsCommands: rules.DeciderModel, rules.RowSendsOut: rules.DeciderModel}
	for row, dec := range want {
		if c := agCell(t, res, client, row); c.Decider != dec {
			t.Errorf("agentMode not written, %s: decider %q, want %q (factory Auto)", row, c.Decider, dec)
		}
	}

	// agentMode written (default or auto), or always-proceed: no assumption.
	for _, s := range []struct{ name, agentMode, toolPermission string }{
		{"agentMode default", "default", ""},
		{"agentMode auto", "auto", ""},
		{"toolPermission always-proceed", "", "always-proceed"},
	} {
		_, res, client := antigravityEvaluate(t, settings(s.agentMode, s.toolPermission), nil, nil, nil, nil)
		for _, row := range append(append([]string{}, marked...), others...) {
			if c := agCell(t, res, client, row); has(c) {
				t.Errorf("%s, %s: must not carry %s, got %+v", s.name, row, rules.AssumeDefaultModeDependsOnVersion, c)
			}
		}
	}
	// agentMode default: no asterisk on the three rows either.
	_, res, client = antigravityEvaluate(t, settings("default", ""), nil, nil, nil, nil)
	for _, row := range marked {
		if c := agCell(t, res, client, row); c.Assumed {
			t.Errorf("agentMode default, %s: no asterisk wanted, got %+v", row, c)
		}
	}
}

// The rows whose decider comes from the CLI's level say where that level
// comes from: product_default with no agentMode written (the factory Auto),
// configured when the person wrote it, and mixed for writing files when the
// factory level meets allowNonWorkspaceAccess, which the person writes.
func TestAntigravityModeOrigin(t *testing.T) {
	scan := func(s platform.AntigravitySettings) platform.AntigravityScan {
		s.Path, s.Status = agSettings, platform.MCPSourceRead
		return platform.AntigravityScan{ConfigDir: agGemini, Present: true, Settings: s}
	}
	rows := []string{rules.RowWritesFiles, rules.RowRunsCommands, rules.RowSendsOut}
	for _, c := range []struct {
		name string
		s    platform.AntigravitySettings
		want map[string]string
	}{
		{"agentMode not written", platform.AntigravitySettings{}, map[string]string{
			rules.RowWritesFiles: rules.OriginProductDefault, rules.RowRunsCommands: rules.OriginProductDefault, rules.RowSendsOut: rules.OriginProductDefault,
		}},
		{"agentMode auto", platform.AntigravitySettings{AgentMode: "auto"}, map[string]string{
			rules.RowWritesFiles: rules.OriginConfigured, rules.RowRunsCommands: rules.OriginConfigured, rules.RowSendsOut: rules.OriginConfigured,
		}},
		{"agentMode default", platform.AntigravitySettings{AgentMode: "default"}, map[string]string{
			rules.RowWritesFiles: rules.OriginConfigured, rules.RowRunsCommands: rules.OriginConfigured, rules.RowSendsOut: rules.OriginConfigured,
		}},
		{"toolPermission always-proceed", platform.AntigravitySettings{ToolPermission: "always-proceed"}, map[string]string{
			rules.RowWritesFiles: rules.OriginConfigured, rules.RowRunsCommands: rules.OriginConfigured, rules.RowSendsOut: rules.OriginConfigured,
		}},
		{"factory Auto and allowNonWorkspaceAccess", platform.AntigravitySettings{AllowNonWorkspaceAccess: true}, map[string]string{
			rules.RowWritesFiles: rules.OriginMixed, rules.RowRunsCommands: rules.OriginProductDefault, rules.RowSendsOut: rules.OriginProductDefault,
		}},
	} {
		_, res, client := antigravityEvaluate(t, scan(c.s), nil, nil, nil, nil)
		for _, row := range rows {
			if got := agCell(t, res, client, row).Origin; got != c.want[row] {
				t.Errorf("%s, %s: origin %q, want %q", c.name, row, got, c.want[row])
			}
		}
	}
}
