package windows

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/agentdirs"
	"github.com/qtorb/rosmarops/internal/platform"
)

// fakeStrixKey is an invented key value: it must never come back from a
// reader.
const fakeStrixKey = "sk-fake-strix-0123456789abcdefABCDEF"

// Without ~/.strix/bin/strix Strix is not there, whatever else ~/.strix holds.
func TestReadStrixNeedsItsProgram(t *testing.T) {
	home := t.TempDir()
	museWrite(t, filepath.Join(home, ".strix", "cli-config.json"), `{"env": {"LLM_API_KEY": "`+fakeStrixKey+`"}}`)
	if s := ReadStrix(agentdirs.LinuxLayout, home); s.Present || len(s.Config.Keys) != 0 {
		t.Fatalf("present without its program: %+v", s)
	}
	// strix.exe marks it present on Windows only.
	museWrite(t, filepath.Join(home, ".strix", "bin", "strix.exe"), "")
	if s := ReadStrix(agentdirs.LinuxLayout, home); s.Present {
		t.Fatalf("strix.exe counts outside Windows: %+v", s)
	}
	if s := ReadStrix(agentdirs.WindowsLayout, home); !s.Present || len(s.Config.Keys) != 1 {
		t.Fatalf("strix.exe on Windows: %+v", s)
	}
}

// The env block's credential keys by name, the two settings, and the account
// files; no value is kept.
func TestReadStrix(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, ".strix")
	museWrite(t, filepath.Join(dir, "bin", "strix"), "")
	museWrite(t, filepath.Join(dir, "cli-config.json"), `{"env": {
		"STRIX_LLM": "openai/gpt-5",
		"LLM_API_KEY": "`+fakeStrixKey+`",
		"STRIX_MODEL_CONNECTIONS": {"m": {"api_key": "`+fakeStrixKey+`"}},
		"EXA_API_KEY": "",
		"POSTMAN_API_KEY": null,
		"TRACELOOP_API_KEY": "`+fakeStrixKey+`",
		"STRIX_ACTION_APPROVALS": "Yes",
		"STRIX_TELEMETRY": "OFF"
	}}`)
	museWrite(t, filepath.Join(dir, "platform-auth.json"), `{"api_token": "`+fakeStrixKey+`"}`)
	museWrite(t, filepath.Join(dir, "subscription-auth.json"), `{"tokens": "`+fakeStrixKey+`"}`)
	museWrite(t, filepath.Join(dir, "mcp-servers.json"), `not read`)

	s := ReadStrix(agentdirs.LinuxLayout, home)
	if !s.Present || s.ConfigDir != dir || s.Config.Status != platform.MCPSourceRead {
		t.Fatalf("scan: %+v", s)
	}
	if got := strings.Join(s.Config.Keys, " "); got != "LLM_API_KEY STRIX_MODEL_CONNECTIONS TRACELOOP_API_KEY" {
		t.Errorf("keys %q", got)
	}
	if s.Config.Approvals != platform.OptTrue || !s.Config.TelemetrySet || s.Config.Telemetry != "OFF" {
		t.Errorf("settings: %+v", s.Config)
	}
	if !s.PlatformAuth.Set || !s.SubscriptionAuth.Set {
		t.Errorf("account files: %+v %+v", s.PlatformAuth, s.SubscriptionAuth)
	}
	if strings.Contains(strings.Join([]string{s.Config.Telemetry, s.Config.Path, s.Config.Reason, s.PlatformAuth.Reason}, " "), "sk-fake") {
		t.Error("a key value was kept")
	}
	if got := s.Config.Mode; got != "" && got != "0600" {
		t.Errorf("mode %q", got)
	}
}

// STRIX_ACTION_APPROVALS read the way Strix reads it.
func TestReadStrixApprovals(t *testing.T) {
	for value, want := range map[string]platform.OptBool{
		``:        platform.OptAbsent,
		`"true"`:  platform.OptTrue,
		`true`:    platform.OptTrue,
		`"1"`:     platform.OptTrue,
		`"Y"`:     platform.OptTrue,
		`"false"`: platform.OptFalse,
		`"off"`:   platform.OptFalse,
		`"maybe"`: platform.OptOther,
	} {
		home := t.TempDir()
		museWrite(t, filepath.Join(home, ".strix", "bin", "strix"), "")
		env := `{}`
		if value != "" {
			env = `{"STRIX_ACTION_APPROVALS": ` + value + `}`
		}
		museWrite(t, filepath.Join(home, ".strix", "cli-config.json"), `{"env": `+env+`}`)
		if got := ReadStrix(agentdirs.LinuxLayout, home).Config.Approvals; got != want {
			t.Errorf("%s: %q, want %q", value, got, want)
		}
	}
}

// A cli-config.json that is not JSON is failed, not read as factory values;
// a missing one leaves Strix with its factory values.
func TestReadStrixConfigStatus(t *testing.T) {
	home := t.TempDir()
	museWrite(t, filepath.Join(home, ".strix", "bin", "strix"), "")
	if s := ReadStrix(agentdirs.LinuxLayout, home); !s.Present || s.Config.Status != platform.MCPSourceMissing {
		t.Fatalf("missing: %+v", s.Config)
	}
	museWrite(t, filepath.Join(home, ".strix", "cli-config.json"), `{"env": `)
	if s := ReadStrix(agentdirs.LinuxLayout, home); s.Config.Status != platform.MCPSourceFailed {
		t.Fatalf("not JSON: %+v", s.Config)
	}
}

// Shannon: the key names of config.toml on Linux and macOS, nothing on
// Windows, and no value.
func TestReadShannon(t *testing.T) {
	home := t.TempDir()
	museWrite(t, filepath.Join(home, ".shannon", "config.toml"), `[anthropic]
api_key = "`+fakeStrixKey+`"
[bedrock]
region = "eu-west-1"
token = "`+fakeStrixKey+`"
[provider]
base_url = "https://gateway.example"
`)
	for _, l := range []agentdirs.Layout{agentdirs.LinuxLayout, agentdirs.MacOSLayout} {
		s := ReadShannon(l, home)
		if !s.Present || s.Config.Status != platform.MCPSourceRead {
			t.Fatalf("%v: %+v", l, s)
		}
		if got := strings.Join(s.Config.Keys, " "); got != "anthropic.api_key bedrock.token" {
			t.Errorf("%v: keys %q", l, got)
		}
	}
	if s := ReadShannon(agentdirs.WindowsLayout, home); s.Present || len(s.Config.Keys) != 0 {
		t.Errorf("windows: %+v", s)
	}
	if s := ReadShannon(agentdirs.LinuxLayout, t.TempDir()); s.Present {
		t.Errorf("no config.toml: %+v", s)
	}
}
