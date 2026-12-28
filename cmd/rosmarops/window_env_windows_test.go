package main

import (
	"strings"
	"testing"
)

// TestNetworkWindowCommandEnv: the window RosmarOps really starts gets the
// self-test variables only in a development build.
func TestNetworkWindowCommandEnv(t *testing.T) {
	t.Setenv(networkSelfTestEnv, "1")
	t.Setenv(networkSelfTestAnswersEnv, "scan,yes")
	prev := version
	t.Cleanup(func() { version = prev })
	for v, kept := range map[string]bool{devVersion: true, "0.27.0-rc1": false, "0.27.0": false} {
		version = v
		got := strings.ToUpper(strings.Join(networkWindowCommand().Env, "\n"))
		if strings.Contains(got, "SELFTEST") != kept {
			t.Errorf("%s: self-test variables passed %v, want %v", v, !kept, kept)
		}
	}
}

// TestUsageWindowCommandEnv: the usage window RosmarOps really starts gets
// its self-test variables only in a development build.
func TestUsageWindowCommandEnv(t *testing.T) {
	t.Setenv(usageSelfTestEnv, "1")
	t.Setenv(usageSelfTestAnswerEnv, "yes")
	prev := version
	t.Cleanup(func() { version = prev })
	for v, kept := range map[string]bool{devVersion: true, "0.27.0-rc1": false, "0.27.0": false} {
		version = v
		got := strings.ToUpper(strings.Join(usageWindowCommand().Env, "\n"))
		if strings.Contains(got, "SELFTEST") != kept {
			t.Errorf("%s: self-test variables passed %v, want %v", v, !kept, kept)
		}
	}
}
