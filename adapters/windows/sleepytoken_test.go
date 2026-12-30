package windows

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/qtorb/rosmarops/internal/platform"
)

// sleepyConfig is a config.toml in sleepytoken's own style: its other
// tables hold an address and a stop command with a fake secret, and a
// multi-line value whose text looks like an agents table. None of it may
// reach the scan.
const sleepyConfig = `# sleepytoken
notify_url = "https://ntfy.example/` + orchSecret + `"
days = 14

[sources]
skip = [
  "[agents.claude]",
  "notes",
]

[stops.battery]
command = ["sh", "-c", "curl -H 'Authorization: Bearer ` + orchSecret + `' x"]

[agents.claude]
command = [
  "claude", "-p", "{prompt}",   # without its permission flags
]

[agents.gemini]
enabled = false

[agents.copilot]
reserve_percent = 20

[agents.codex]
command = ["codex", "exec", "{prompt}", "--full-auto"]

[agents.mine]
command = ["my-agent", "{prompt}"]
`

func TestReadSleepytoken(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, ".sleepytoken")
	put(t, filepath.Join(dir, "config.toml"), "\uFEFF"+sleepyConfig)
	put(t, filepath.Join(dir, "queue.md"), orchSecret)
	s := ReadSleepytoken(home, func(string) (string, bool) { return "", false })
	if s == nil || s.ConfigStatus != platform.MCPSourceRead || s.Dir != dir {
		t.Fatalf("sleepytoken %+v", s)
	}
	noSecret(t, s)
	want := []platform.SleepytokenAgent{
		{Name: "claude", Override: "keeps_agent_settings"},
		{Name: "codex", Override: "unknown"},
		{Name: "gemini", Disabled: true},
		{Name: "copilot"},
	}
	got := map[string]platform.SleepytokenAgent{}
	for _, a := range s.Agents {
		got[a.Name] = a
	}
	if len(s.Agents) != len(want) {
		t.Errorf("agents %+v, want the four built-in ones", s.Agents)
	}
	for _, w := range want {
		if !reflect.DeepEqual(got[w.Name], w) {
			t.Errorf("%s: %+v, want %+v", w.Name, got[w.Name], w)
		}
	}
}

func TestReadSleepytokenWithoutConfig(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".sleepytoken"), 0o700); err != nil {
		t.Fatal(err)
	}
	none := func(string) (string, bool) { return "", false }
	s := ReadSleepytoken(home, none)
	if s == nil || s.ConfigStatus != platform.MCPSourceMissing || len(s.Agents) != 0 {
		t.Fatalf("no config.toml: %+v", s)
	}
	if ReadSleepytoken(t.TempDir(), none) != nil {
		t.Error("no ~/.sleepytoken is no sleepytoken")
	}
	// SLEEPYTOKEN_HOME moves the folder.
	moved := filepath.Join(t.TempDir(), "st")
	put(t, filepath.Join(moved, "config.toml"), "[agents.amp]\nenabled = false\n")
	s = ReadSleepytoken(t.TempDir(), func(k string) (string, bool) { return moved, k == "SLEEPYTOKEN_HOME" })
	if s == nil || s.Dir != moved || len(s.Agents) != 1 || !s.Agents[0].Disabled {
		t.Errorf("SLEEPYTOKEN_HOME: %+v", s)
	}
}

// Agents written in a form the reader does not follow make the file
// unread, never half read.
func TestReadSleepytokenRefusesOtherForms(t *testing.T) {
	for name, cfg := range map[string]string{
		"dotted key":     "agents.claude.enabled = false\n",
		"inline table":   "agents = { claude = { enabled = false } }\n",
		"agents table":   "[agents]\nclaude = { enabled = false }\n",
		"deeper table":   "[agents.claude.env]\nX = \"1\"\n",
		"array table":    "[[agents]]\nname = \"claude\"\n",
		"enabled string": "[agents.claude]\nenabled = \"no\"\n",
		"command string": "[agents.claude]\ncommand = \"claude -p\"\n",
	} {
		home := t.TempDir()
		put(t, filepath.Join(home, ".sleepytoken", "config.toml"), cfg)
		s := ReadSleepytoken(home, func(string) (string, bool) { return "", false })
		if s == nil || s.ConfigStatus != platform.MCPSourceFailed || len(s.Agents) != 0 {
			t.Errorf("%s: %+v", name, s)
		}
	}
}
