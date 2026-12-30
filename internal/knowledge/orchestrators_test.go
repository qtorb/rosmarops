package knowledge

import (
	"strings"
	"testing"
)

func TestOrchestratorsLoadStrictly(t *testing.T) {
	b, err := LoadOrchestrators()
	if err != nil {
		t.Fatal(err)
	}
	p, ok := b.Product(PaseoProduct)
	if l, found := p.LaunchByID("claude"); !ok || !found || !l.Skips("bypassPermissions") || l.Skips("auto") || l.Agent != "claude-code" {
		t.Errorf("Paseo's claude: %+v", l)
	}
	s, _ := b.Product(ClaudeSquadProduct)
	if l, _ := s.LaunchByID("codex"); l.Skips("auto_yes") {
		t.Error("Claude Squad's auto_yes answers no Codex prompt (tmux.go:253-260 at v1.0.20)")
	}
	o, _ := b.Product(OrcaProduct)
	if l, _ := o.Launch("claude-code"); l.DefaultOverride != "skips_all" {
		t.Errorf("Orca's default for Claude Code: %+v", l)
	}
	if got := o.Ref("claude"); got != "kb:orca/claude@"+OrchestratorsVersion {
		t.Errorf("ref %q", got)
	}
}

func TestOrchestratorsRejectBadFacts(t *testing.T) {
	good := string(orchestratorsJSON)
	for name, raw := range map[string]string{
		"unknown field":       strings.Replace(good, `"release": "v0.16.2"`, `"release": "v0.16.2", "x": 1`, 1),
		"not at release":      strings.Replace(good, "paseo/blob/v0.16.2/packages/protocol", "paseo/blob/main/packages/protocol", 1),
		"unknown product":     strings.Replace(good, `"product": "orca"`, `"product": "paradev"`, 1),
		"bad override":        strings.Replace(good, `"default_override": "skips_all"`, `"default_override": "maybe"`, 1),
		"trailing":            good + "{}",
		"duplicate":           strings.Replace(good, `"id": "codex"`, `"id": "claude"`, 1),
		"flag not in command": replaceLast(good, `"--yes-always"`, `"--yes-never"`),
	} {
		if raw == good {
			t.Fatalf("%s: the mutation did not apply", name)
		}
		if _, err := decodeOrchestrators([]byte(raw)); err == nil {
			t.Errorf("%s: decoded", name)
		}
	}
}

// sleepytoken's 14 factory commands (src/agents.rs:65-273 at db9c4fe) all
// count as skipping approvals, Claude, Copilot, Antigravity and Codex too:
// their blocklists can be bypassed (README.md:350).
func TestSleepytokenLaunches(t *testing.T) {
	b, err := LoadOrchestrators()
	if err != nil {
		t.Fatal(err)
	}
	p, ok := b.Product(SleepytokenProduct)
	if !ok || len(p.Launches) != 14 {
		t.Fatalf("sleepytoken: %d launches, want 14", len(p.Launches))
	}
	for _, l := range p.Launches {
		if l.DefaultOverride != "skips_all" || !l.EnvPassthrough || len(l.Command) == 0 || l.Verified != "2026-12-30" ||
			!strings.HasPrefix(l.SourceURL, "https://github.com/erkamyaman/sleepytoken/blob/db9c4fe") {
			t.Errorf("%s: %+v", l.ID, l)
		}
		if got := l.CommandOverride(nil); got != "skips_all" {
			t.Errorf("%s with no command of its own: %s", l.ID, got)
		}
		if got := l.CommandOverride(l.Command); got != "skips_all" {
			t.Errorf("%s with its factory command written out: %s", l.ID, got)
		}
	}
	for agent, id := range map[string]string{"claude-code": "claude", "codex": "codex", "github-copilot": "copilot", "antigravity-cli": "agy", "gemini-cli": "gemini", "cursor": "cursor", "grok-build": "grok", "opencode": "opencode"} {
		if l, ok := p.Launch(agent); !ok || l.ID != id {
			t.Errorf("%s: %+v", agent, l)
		}
	}
}

func TestSleepytokenCommandOverride(t *testing.T) {
	b, _ := LoadOrchestrators()
	p, _ := b.Product(SleepytokenProduct)
	claude, _ := p.LaunchByID("claude")
	codex, _ := p.LaunchByID("codex")
	gemini, _ := p.LaunchByID("gemini")
	for name, c := range map[string]struct {
		l    OrchestratorLaunch
		cmd  []string
		want string
	}{
		"drops the permission flags": {claude, []string{"claude", "-p", "{prompt}"}, "keeps_agent_settings"},
		"keeps --allowedTools Bash":  {claude, []string{"claude", "-p", "{prompt}", "--allowedTools", "Bash"}, "skips_all"},
		"adds a flag":                {claude, []string{"claude", "-p", "{prompt}", "--dangerously-skip-permissions"}, "unknown"},
		"another program":            {claude, []string{"/opt/bin/claude", "-p", "{prompt}"}, "unknown"},
		"flag with a value":          {claude, []string{"claude", "-p", "{prompt}", "--permission-mode=default"}, "unknown"},
		"gemini without yolo":        {gemini, []string{"gemini", "{prompt}"}, "keeps_agent_settings"},
		"codex, no flag to drop":     {codex, []string{"codex", "exec", "{prompt}"}, "unknown"},
	} {
		if got := c.l.CommandOverride(c.cmd); got != c.want {
			t.Errorf("%s: %s, want %s", name, got, c.want)
		}
	}
}

// replaceLast replaces the last old in s: the mutation does not depend on
// the file's line endings (a Windows checkout has CRLF).
func replaceLast(s, old, new string) string {
	i := strings.LastIndex(s, old)
	if i < 0 {
		return s
	}
	return s[:i] + new + s[i+len(old):]
}
