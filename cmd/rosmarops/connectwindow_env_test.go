package main

import (
	"strings"
	"testing"
)

// windowEnvCases runs one window's environment helper over each kind of
// version: only the development build keeps the self-test variables, and
// every build keeps PATH and the capture variables.
func windowEnvCases(t *testing.T, of func([]string) []string, env []string) {
	t.Helper()
	prev := version
	t.Cleanup(func() { version = prev })
	for v, kept := range map[string]bool{"0.27.0": false, "0.27.0-rc1": false, "0.26.2-journeys.3": false, devVersion: true} {
		version = v
		got := strings.Join(of(env), " ")
		if has := strings.Contains(strings.ToUpper(got), "SELFTEST"); has != kept || !strings.Contains(got, "PATH=/bin") || !strings.Contains(got, "SHOT=x") {
			t.Errorf("%s: window environment %q", v, got)
		}
	}
}

// TestConnectWindowNoSelfTestWhenPublished: with a version number, a
// prerelease included, the connect window cannot answer by itself.
func TestConnectWindowNoSelfTestWhenPublished(t *testing.T) {
	windowEnvCases(t, connectWindowEnv, []string{"PATH=/bin", connectSelfTestEnv + "=1", "rosmarops_connect_window_selftest=1", "ROSMAROPS_CONNECT_WINDOW_SHOT=x"})
}

// TestFindingsWindowNoSelfTestWhenPublished: with a version number, a
// prerelease included, the findings window cannot press «Fix it» by itself.
func TestFindingsWindowNoSelfTestWhenPublished(t *testing.T) {
	windowEnvCases(t, findingsWindowEnv, []string{"PATH=/bin", findingsSelfTestEnv + "=1", findingsSelfTestTextEnv + "=eA==", "rosmarops_findings_window_selftest=1", "ROSMAROPS_FINDINGS_WINDOW_SHOT=x"})
}
