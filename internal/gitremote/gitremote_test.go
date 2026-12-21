package gitremote

import (
	"strings"
	"testing"
)

func TestClean(t *testing.T) {
	const want = "github.com/foxize/config-claude"
	for _, raw := range []string{
		"https://github.com/Foxize/config-claude.git",
		"https://albert:ghp_FAKE@github.com/foxize/config-claude",
		"git@github.com:foxize/config-claude.git",
		"ssh://git@github.com:22/foxize/config-claude/",
		"  https://github.com//foxize//config-claude/  ",
		"https://x-access-token:ghs_FAKE@github.com:443/foxize/config-claude.git",
	} {
		got, ok := Clean(raw)
		if !ok || got != want {
			t.Errorf("Clean(%q) = %q, %v; want %q", raw, got, ok, want)
		}
	}
	if got, ok := Clean("ssh://git@gitlab.example.com:2222/a/b.git"); !ok || got != "gitlab.example.com:2222/a/b" {
		t.Errorf("custom port: %q, %v", got, ok)
	}
	if got, ok := Clean("http://example.com:80/a/b"); !ok || got != "example.com/a/b" {
		t.Errorf("http default port: %q, %v", got, ok)
	}
}

func TestCleanNotEligible(t *testing.T) {
	for _, raw := range []string{
		"",
		"file:///srv/git/team.git",
		"ftp://example.com/a/b",
		`C:\repos\team`,
		"C:/repos/team",
		"/srv/git/team.git",
		"./team",
		"../team",
		"https://github.com/team/a%20b",
		"https://github.com/team/a?x=1",
		"https://github.com/team/a#frag",
		"https://github.com/team/a b",
		"github.com",
		"https://github.com/",
		"https://github.com/" + strings.Repeat("a", 300),
	} {
		if got, ok := Clean(raw); ok {
			t.Errorf("Clean(%q) = %q, want not eligible", raw, got)
		}
	}
}

// The address with a token never reaches any output of Clean: not the
// result, and not when it is refused.
func TestCleanDropsToken(t *testing.T) {
	const token = "ghp_FAKETOKEN0123456789"
	for _, raw := range []string{
		"https://albert:" + token + "@github.com/team/config.git",
		"https://" + token + "@github.com/team/config",
		"ssh://albert:" + token + "@github.com/team/config",
		"https://albert:" + token + "@github.com/team/a%20b", // refused
	} {
		got, _ := Clean(raw)
		if strings.Contains(got, token) || strings.Contains(got, "albert") {
			t.Errorf("Clean(%q) kept the user or token: %q", raw, got)
		}
	}
}
