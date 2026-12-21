package graph

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func teamGraph(t *testing.T, team []TeamRepository, extra ...Node) Graph {
	t.Helper()
	now := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	f := withTeamRepositories(Fragment{Nodes: extra}, team, map[string]string{}, now)
	return Build(f, Provenance{EngineVersion: "t", RulesVersion: RulesVersion, KnowledgeVersion: "k", HostID: "host_0"}, now)
}

// TestTeamRepositoryNode: a team repository's git_repository resource carries
// the clean remote, the commit and the comparison, and validates; a clone
// with no commit has neither commit nor comparison; one not checked has no
// comparison.
func TestTeamRepositoryNode(t *testing.T) {
	commit := strings.Repeat("a", 40)
	g := teamGraph(t, []TeamRepository{
		{Root: "/p/a", Remote: "github.com/team/config", HeadCommit: commit, Checked: true, Uncommitted: true},
		{Root: "/p/b", Remote: "github.com/team/config", HeadCommit: strings.Repeat("b", 64), Checked: true},
		{Root: "/p/c", Remote: "github.com/team/config"},
	})
	raw, err := Encode(g)
	if err != nil {
		t.Fatalf("encode: %v", err)
	}
	var doc struct {
		Nodes []map[string]any `json:"nodes"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	byPath := map[string]map[string]any{}
	for _, n := range doc.Nodes {
		byPath[n["path"].(string)] = n
	}
	if n := byPath["/p/a"]; n["team_remote"] != "github.com/team/config" || n["head_commit"] != commit || n["agent_files_uncommitted"] != true {
		t.Errorf("a: %v", n)
	}
	if n := byPath["/p/b"]; n["agent_files_uncommitted"] != false {
		t.Errorf("b: %v", n)
	}
	if n := byPath["/p/c"]; n["head_commit"] != nil || n["agent_files_uncommitted"] != nil || n["team_remote"] == nil {
		t.Errorf("c: %v", n)
	}
	if strings.Contains(string(raw), "https://") {
		t.Error("an address as written reached the graph")
	}
}

// TestTeamFieldsOnlyOnGitRepository: the three fields on another kind of
// resource fail the graph's validation.
func TestTeamFieldsOnlyOnGitRepository(t *testing.T) {
	yes := true
	for _, n := range []Node{
		{TeamRemote: "github.com/a/b"},
		{HeadCommit: strings.Repeat("c", 40)},
		{AgentFilesUncommitted: &yes},
	} {
		n.ID, n.Kind, n.Type, n.Path, n.DiscoveredAt = "res_file_x", KindResource, ResourceFile, "/x", "2026-12-20T10:00:00Z"
		if err := ValidateIntegrity(teamGraph(t, nil, n)); err == nil {
			t.Errorf("%+v: validated", n)
		}
	}
	// On git_repository, head_commit without team_remote is refused too.
	n := Node{ID: GitRepositoryID("/p"), Kind: KindResource, Type: ResourceGitRepository, Path: "/p", DiscoveredAt: "2026-12-20T10:00:00Z", HeadCommit: strings.Repeat("c", 40)}
	if err := ValidateIntegrity(teamGraph(t, nil, n)); err == nil {
		t.Error("head_commit without team_remote validated")
	}
}
