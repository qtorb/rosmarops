package main

import (
	"strings"
	"testing"
)

// TestUsageWindowNoSelfTestWhenPublished: only a development build passes
// the usage window its self-test variables; with a version number, a
// prerelease included, the window cannot press «Allow statistics» by itself.
func TestUsageWindowNoSelfTestWhenPublished(t *testing.T) {
	env := []string{"PATH=/bin", usageSelfTestEnv + "=1", usageSelfTestAnswerEnv + "=yes", "rosmarops_usage_window_selftest=1", "ROSMAROPS_USAGE_WINDOW_SHOT=x"}
	prev := version
	t.Cleanup(func() { version = prev })
	for v, kept := range map[string]bool{"0.27.0": false, "0.27.0-rc1": false, "0.26.2-journeys.3": false, devVersion: true} {
		version = v
		got := strings.Join(usageWindowEnv(env), " ")
		if has := strings.Contains(strings.ToUpper(got), "SELFTEST"); has != kept || !strings.Contains(got, "PATH=/bin") || !strings.Contains(got, "SHOT=x") {
			t.Errorf("%s: window environment %q", v, got)
		}
	}
}
