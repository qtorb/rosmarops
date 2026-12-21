package config_test

import (
	"fmt"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/qtorb/rosmarops/internal/config"
)

func teamConfig(t *testing.T, remotes ...string) (config.Config, error) {
	t.Helper()
	entries := make([]map[string]string, 0, len(remotes))
	for _, r := range remotes {
		entries = append(entries, map[string]string{"remote": r})
	}
	doc := map[string]any{"schema_version": 1, "repo_roots": []string{}}
	if remotes != nil {
		doc["team_repositories"] = entries
	}
	return config.LoadConfig(writeJSON(t, t.TempDir(), doc))
}

func TestTeamRepositories_Schema(t *testing.T) {
	sixteen := make([]string, 16)
	for i := range sixteen {
		sixteen[i] = fmt.Sprintf("github.com/team/repo-%02d", i)
	}
	cases := []struct {
		name    string
		remotes []string
		ok      bool
	}{
		{"absent", nil, true},
		{"one", []string{"github.com/foxize/config-claude"}, true},
		{"sixteen", sixteen, true},
		{"seventeen", append(append([]string{}, sixteen...), "github.com/team/repo-16"), false},
		{"duplicate", []string{"github.com/a/b", "github.com/a/b"}, false},
		{"upper case", []string{"github.com/Foxize/config"}, false},
		{"with scheme", []string{"https://github.com/a/b"}, false},
		{"with a user", []string{"albert@github.com/a/b"}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := teamConfig(t, c.remotes...)
			if (err == nil) != c.ok {
				t.Errorf("err = %v, want ok=%v", err, c.ok)
			}
		})
	}
}

// TestTeamRemotes: an entry that the schema accepts but is not in its clean
// form (a trailing .git) is not used, and is returned as ignored.
func TestTeamRemotes(t *testing.T) {
	cfg, err := teamConfig(t, "github.com/a/b", "github.com/a/c.git", "gitlab.example.com:2222/x/y")
	if err != nil {
		t.Fatal(err)
	}
	use, ignored := cfg.TeamRemotes()
	if !reflect.DeepEqual(use, []string{"github.com/a/b", "gitlab.example.com:2222/x/y"}) {
		t.Errorf("use %v", use)
	}
	if !reflect.DeepEqual(ignored, []string{"github.com/a/c.git"}) {
		t.Errorf("ignored %v", ignored)
	}
}

// TestTeamRepositories_RoundTrip: the program rewrites config.json for
// dismissals; the person's team_repositories must survive it unchanged.
func TestTeamRepositories_RoundTrip(t *testing.T) {
	cfg, err := teamConfig(t, "github.com/a/b")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "config.json")
	if err := config.WriteConfig(path, cfg); err != nil {
		t.Fatal(err)
	}
	back, err := config.LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(back.TeamRepositories, []config.TeamRepository{{Remote: "github.com/a/b"}}) {
		t.Errorf("got %+v", back.TeamRepositories)
	}
}
