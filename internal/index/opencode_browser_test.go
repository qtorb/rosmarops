package index

import (
	"testing"

	"github.com/qtorb/rosmarops/internal/rules"
)

// BV-356: opencode_browser_available weighs 0 in every index version, so the
// index keeps its version.
func TestOpenCodeBrowserWeighsNothing(t *testing.T) {
	f := rules.Finding{Rule: rules.RuleOpenCodeBrowserAvailable, Severity: rules.SeverityYellow}
	for v := 1; v <= Version; v++ {
		if w := weightIn(v, f); w != 0 {
			t.Errorf("version %d: weight %v", v, w)
		}
	}
	if GroupOf(rules.RuleOpenCodeBrowserAvailable) != GroupAgentConfig {
		t.Errorf("group %q", GroupOf(rules.RuleOpenCodeBrowserAvailable))
	}
}
