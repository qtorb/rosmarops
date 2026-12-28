package windows

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/qtorb/rosmarops/internal/platform"
)

// Gemini CLI's usage statistics keys are read from the settings.json layers
// already read: privacy.usageStatisticsEnabled and the old root name, each as
// absent, true, false or another value; a value of any shape never fails the
// rest of the file.
func TestReadGeminiUsageStats(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "settings.json")
	for _, tc := range []struct {
		body            string
		privacy, legacy platform.OptBool
	}{
		{`{}`, platform.OptAbsent, platform.OptAbsent},
		{`{"privacy": {"usageStatisticsEnabled": false}}`, platform.OptFalse, platform.OptAbsent},
		{`{"privacy": {"usageStatisticsEnabled": true}, "usageStatisticsEnabled": false}`, platform.OptTrue, platform.OptFalse},
		{`{"usageStatisticsEnabled": false} // the old name`, platform.OptAbsent, platform.OptFalse},
		{`{"privacy": {"usageStatisticsEnabled": "no"}}`, platform.OptOther, platform.OptAbsent},
		{`{"privacy": {"usageStatisticsEnabled": null}}`, platform.OptOther, platform.OptAbsent},
		{`{"privacy": false, "general": {"defaultApprovalMode": "auto_edit"}}`, platform.OptOther, platform.OptAbsent},
		{`{"privacy": {}}`, platform.OptAbsent, platform.OptAbsent},
	} {
		if err := os.WriteFile(p, []byte(tc.body), 0o600); err != nil {
			t.Fatal(err)
		}
		l := readGeminiLayer(p, platform.GeminiLayerUser, "")
		if l.Status != platform.MCPSourceRead || l.UsageStats != tc.privacy || l.UsageStatsLegacy != tc.legacy {
			t.Errorf("%s: status %q privacy %q legacy %q", tc.body, l.Status, l.UsageStats, l.UsageStatsLegacy)
		}
	}
	// The other keys are still read next to a privacy value of another shape.
	if err := os.WriteFile(p, []byte(`{"privacy": false, "general": {"defaultApprovalMode": "auto_edit"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if l := readGeminiLayer(p, platform.GeminiLayerUser, ""); l.DefaultApprovalMode != "auto_edit" {
		t.Errorf("approval mode %q", l.DefaultApprovalMode)
	}
}

// Codex's [analytics].enabled is read from the config.toml already read.
func TestReadCodexAnalytics(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "config.toml")
	for _, tc := range []struct {
		body string
		want platform.OptBool
	}{
		{"model = \"x\"\n", platform.OptAbsent},
		{"[analytics]\nenabled = false\n", platform.OptFalse},
		{"[analytics]\nenabled = true\n", platform.OptTrue},
		{"[analytics]\nenabled = \"no\"\n", platform.OptOther},
		{"[analytics]\n", platform.OptAbsent},
		{"analytics = false\n", platform.OptOther},
	} {
		if err := os.WriteFile(p, []byte(tc.body), 0o600); err != nil {
			t.Fatal(err)
		}
		l := readCodexLayer(p, platform.CodexLayerUser, "", dir)
		if l.Status != platform.MCPSourceRead || l.Analytics != tc.want {
			t.Errorf("%q: status %q analytics %q (%s)", tc.body, l.Status, l.Analytics, l.Reason)
		}
	}
}
