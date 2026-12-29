package windows

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/qtorb/rosmarops/internal/agentdirs"
	"github.com/qtorb/rosmarops/internal/platform"
	"github.com/qtorb/rosmarops/internal/skills"
)

func museWrite(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func museEnv(m map[string]string) agentdirs.Env {
	return func(k string) (string, bool) { v, ok := m[k]; return v, ok }
}

// The three profiles the brief names, and the factory one, read from
// settings.json on Linux.
func TestReadMuseProfiles(t *testing.T) {
	for _, c := range []struct{ value, want string }{
		{``, ""},
		{`":auto-review"`, platform.MuseProfileAutoReview},
		{`":ask-me"`, platform.MuseProfileAskMe},
		{`"read-only"`, platform.MuseProfileReadOnly},
		{`":read-only"`, platform.MuseProfileReadOnly},
		{`":unrestricted"`, platform.MuseProfileUnrestricted},
	} {
		home := t.TempDir()
		perm := ``
		if c.value != "" {
			perm = `, "permissions": {"default_profile": ` + c.value + `}`
		}
		museWrite(t, filepath.Join(home, ".config", "muse", "settings.json"), `{"schema_version": 1`+perm+`}`)
		s := ReadMuse(agentdirs.LinuxLayout, home, museEnv(nil), nil)
		if !s.Present || s.DetectedOnly || s.Settings.Status != platform.MCPSourceRead {
			t.Fatalf("%s: %+v", c.value, s)
		}
		if s.Settings.Profile != c.want || s.Settings.UnknownProfile {
			t.Errorf("%s: profile %q (unknown %v), want %q", c.value, s.Settings.Profile, s.Settings.UnknownProfile, c.want)
		}
	}
}

// Without "schema_version": 1 the file is failed, never read as factory
// values; XDG_CONFIG_HOME moves it.
func TestReadMuseSchemaVersion(t *testing.T) {
	for _, body := range []string{`{"permissions": {"default_profile": ":ask-me"}}`, `{"schema_version": 2}`, `{"schema_version": "1"}`} {
		cfg := t.TempDir()
		museWrite(t, filepath.Join(cfg, "muse", "settings.json"), body)
		s := ReadMuse(agentdirs.LinuxLayout, t.TempDir(), museEnv(map[string]string{"XDG_CONFIG_HOME": cfg}), nil)
		if !s.Present || s.Settings.Status != platform.MCPSourceFailed || !strings.Contains(s.Settings.Reason, "schema_version") {
			t.Errorf("%s: want failed for schema_version, got %+v", body, s.Settings)
		}
		if s.Settings.Profile != "" || len(s.Servers) != 0 {
			t.Errorf("%s: values read from an invalid file: %+v", body, s)
		}
	}
}

// Web switches, the hooks block (only its existence), MCP servers as a map
// and as a list, with the secret wrapped and a ${VAR} reference left out.
func TestReadMuseSettingsKeys(t *testing.T) {
	home := t.TempDir()
	museWrite(t, filepath.Join(home, ".config", "muse", "settings.json"), `{
  "schema_version": 1,
  "tools": {"web_search": {"mode": "off"}, "web_fetch": {"enabled": false}},
  "hooks": {"SessionStart": [{"command": "echo hi"}]},
  "mcp_servers": {
    "gh": {"command": "npx", "args": ["-y", "gh-mcp"], "env": {"GITHUB_TOKEN": "ghp_abcdefghijklmnopqrstuvwxyz0123456789", "HOME_REF": "${HOME}"}},
    "remote": {"url": "https://mcp.example.com/mcp", "headers": {"Authorization": "Bearer sk-live-1234567890abcdef"}},
    "off": {"command": "x", "enabled": false}
  }
}`)
	s := ReadMuse(agentdirs.LinuxLayout, home, museEnv(nil), nil)
	if !s.Settings.WebSearchOff || !s.Settings.WebFetchOff || !s.Settings.HasHooks {
		t.Errorf("switches: %+v", s.Settings)
	}
	if len(s.Servers) != 2 || s.Servers[0].Name != "gh" || s.Servers[1].Name != "remote" {
		t.Fatalf("servers: %+v", s.Servers)
	}
	gh := s.Servers[0]
	if gh.Command != "npx" || len(gh.EnvKeys) != 2 || len(gh.Env) != 1 || gh.Env[0].Key != "GITHUB_TOKEN" || gh.Client != agentdirs.MuseCode {
		t.Errorf("gh: %+v", gh)
	}
	if got := gh.Env[0].Value.String(); strings.Contains(got, "abcdefghijklmnop") {
		t.Errorf("secret printed in clear: %q", got)
	}
	if s.Servers[1].URL != "https://mcp.example.com/mcp" || len(s.Servers[1].Headers) != 1 {
		t.Errorf("remote: %+v", s.Servers[1])
	}

	list := t.TempDir()
	museWrite(t, filepath.Join(list, ".config", "muse", "settings.json"), `{"schema_version": 1, "mcp_servers": [{"name": "fs", "command": "mcp-fs"}]}`)
	if got := ReadMuse(agentdirs.LinuxLayout, list, museEnv(nil), nil).Servers; len(got) != 1 || got[0].Name != "fs" {
		t.Errorf("list form: %+v", got)
	}
}

// Detection by the data folder or a project's .muse/; .agents/ and AGENTS.md
// alone do not identify Muse Code. The data folder is only checked to exist.
func TestReadMuseDetection(t *testing.T) {
	home, repo := t.TempDir(), t.TempDir()
	museWrite(t, filepath.Join(repo, "AGENTS.md"), "x")
	museWrite(t, filepath.Join(repo, ".agents", "skills", "a", "SKILL.md"), "x")
	if s := ReadMuse(agentdirs.LinuxLayout, home, museEnv(nil), []string{repo}); s.Present {
		t.Errorf(".agents and AGENTS.md alone: present %+v", s)
	}
	museWrite(t, filepath.Join(repo, ".muse", "hooks.json"), "{}")
	museWrite(t, filepath.Join(repo, ".mcp.json"), "{}")
	s := ReadMuse(agentdirs.LinuxLayout, home, museEnv(nil), []string{repo})
	if !s.Present || s.Settings.Status != platform.MCPSourceMissing || len(s.Hooks) != 1 || len(s.ProjectMCP) != 1 {
		t.Errorf("project .muse: %+v", s)
	}
	data := t.TempDir()
	if err := os.MkdirAll(filepath.Join(data, "muse", "sessions"), 0o700); err != nil {
		t.Fatal(err)
	}
	if s := ReadMuse(agentdirs.MacOSLayout, t.TempDir(), museEnv(map[string]string{"XDG_DATA_HOME": data}), nil); !s.Present {
		t.Errorf("data folder: not present")
	}
}

// The sessions and the memory are never opened: each is a named pipe here,
// so opening one would block and the read would never return.
func TestReadMuseNeverOpensSessions(t *testing.T) {
	home, repo := t.TempDir(), t.TempDir()
	museWrite(t, filepath.Join(home, ".config", "muse", "settings.json"), `{"schema_version": 1}`)
	pipes := []string{
		filepath.Join(home, ".local", "share", "muse", "sessions", "s1.jsonl"),
		filepath.Join(repo, ".agents", "memory", "MEMORY.md"),
	}
	for _, p := range pipes {
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := museMkfifo(p); err != nil {
			t.Skipf("no named pipes here: %v", err)
		}
	}
	museWrite(t, filepath.Join(repo, ".muse", "hooks.json"), "{}")
	done := make(chan platform.MuseScan, 1)
	go func() { done <- ReadMuse(agentdirs.LinuxLayout, home, museEnv(nil), []string{repo}) }()
	select {
	case s := <-done:
		if !s.Present {
			t.Errorf("not detected")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("ReadMuse opened a session or memory file")
	}
}

// On Windows only <home>\.config\muse\settings.json detects it, XDG is
// ignored, and nothing is read: not even an invalid file fails.
func TestReadMuseWindowsDetectedOnly(t *testing.T) {
	home := t.TempDir()
	if s := ReadMuse(agentdirs.WindowsLayout, home, museEnv(nil), nil); s.Present {
		t.Errorf("present with nothing: %+v", s)
	}
	museWrite(t, filepath.Join(home, ".config", "muse", "settings.json"), `not json`)
	s := ReadMuse(agentdirs.WindowsLayout, home, museEnv(map[string]string{"XDG_CONFIG_HOME": t.TempDir()}), nil)
	if !s.Present || !s.DetectedOnly || s.Settings.Status != "" || s.Servers != nil {
		t.Errorf("windows: %+v", s)
	}
	if got := agentdirs.Products(agentdirs.WindowsLayout.Detect(home, museEnv(nil))); !got[agentdirs.MuseCode] {
		t.Errorf("Detect does not list Muse Code on Windows")
	}
}

// Instruction files and skills: Muse Code gets the first of AGENTS.md,
// CLAUDE.md, .agents/AGENTS.md and .claude/CLAUDE.md, and .claude/skills,
// on Linux; nothing on Windows.
func TestMuseInstructionsAndSkills(t *testing.T) {
	home, repo := t.TempDir(), t.TempDir()
	museWrite(t, filepath.Join(repo, "CLAUDE.md"), "x")
	museWrite(t, filepath.Join(repo, ".claude", "CLAUDE.md"), "x")
	museWrite(t, filepath.Join(repo, ".claude", "skills", "deploy", "SKILL.md"), "x")
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	for _, l := range []agentdirs.Layout{agentdirs.LinuxLayout, agentdirs.WindowsLayout} {
		w := &WindowsPlatform{layout: l}
		ins, err := w.ListAgentInstructions(context.Background(), []string{repo})
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, f := range ins.Files {
			if f.Product == agentdirs.MuseCode {
				got = append(got, f.Path)
			}
		}
		sk := skills.DiscoverOn(context.Background(), l, home, museEnv(nil), []string{repo})
		var skilled bool
		for _, f := range sk.Instructions {
			skilled = skilled || (f.Product == agentdirs.MuseCode && strings.HasSuffix(f.Path, "SKILL.md"))
		}
		if l == agentdirs.WindowsLayout {
			if len(got) != 0 || skilled {
				t.Errorf("windows: instructions %v, skill %v", got, skilled)
			}
			continue
		}
		if len(got) != 1 || got[0] != filepath.Join(repo, "CLAUDE.md") {
			t.Errorf("linux instructions: %v", got)
		}
		if !skilled {
			t.Errorf("linux: .claude/skills not attributed to Muse Code: %+v", sk.Instructions)
		}
	}
}

// What Muse Code sends to Meta: telemetry.enabled and
// contributor_mode_enabled, each missing, false, true or a value that is not
// a boolean; a telemetry that is not an object is a value it does not know.
func TestReadMuseMakerSettings(t *testing.T) {
	for _, c := range []struct {
		body                   string
		telemetry, contributor platform.OptBool
	}{
		{``, platform.OptAbsent, platform.OptAbsent},
		{`, "telemetry": {}`, platform.OptAbsent, platform.OptAbsent},
		{`, "telemetry": {"enabled": false}, "contributor_mode_enabled": false`, platform.OptFalse, platform.OptFalse},
		{`, "telemetry": {"enabled": true}, "contributor_mode_enabled": true`, platform.OptTrue, platform.OptTrue},
		{`, "telemetry": {"enabled": "no"}, "contributor_mode_enabled": 0`, platform.OptOther, platform.OptOther},
		{`, "telemetry": false`, platform.OptOther, platform.OptAbsent},
	} {
		home := t.TempDir()
		museWrite(t, filepath.Join(home, ".config", "muse", "settings.json"), `{"schema_version": 1`+c.body+`}`)
		s := ReadMuse(agentdirs.LinuxLayout, home, museEnv(nil), nil).Settings
		if s.Status != platform.MCPSourceRead || s.Telemetry != c.telemetry || s.Contributor != c.contributor {
			t.Errorf("%s: telemetry %q contributor %q, want %q %q", c.body, s.Telemetry, s.Contributor, c.telemetry, c.contributor)
		}
	}
}
