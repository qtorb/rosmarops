package rules

import (
	"path/filepath"
	"sort"

	"github.com/qtorb/rosmarops/internal/graph"
)

// RuleTeamRepoAgentFileUncommitted: in a clone of a team repository (its
// remote is in team_repositories), a tracked agent file differs from the
// last commit, in the index or on disk. The agents on this computer follow
// that file, not the version the team reviewed. RosmarOps cannot tell
// whether the change is right, only that nobody has reviewed it: the finding
// is yellow and weighs 0 (shown, not counted; no index version changes).
//
// Its subject is this computer and this clone, not an agent: a file can
// affect several agents. One finding per clone with uncommitted agent files.
const RuleTeamRepoAgentFileUncommitted = "team_repo_agent_file_uncommitted"

// teamRepoMaxFiles is how many file paths the finding names; the rest are
// counted in files_more.
const teamRepoMaxFiles = 20

// teamRepoFindings are the team_repo_agent_file_uncommitted findings, one per
// clone with uncommitted agent files, sorted by id.
func teamRepoFindings(in Input) []Finding {
	var out []Finding
	for _, t := range in.TeamRepos {
		if !t.Checked || len(t.Files) == 0 {
			continue
		}
		files := append([]string{}, t.Files...)
		sort.Strings(files)
		more := 0
		if len(files) > teamRepoMaxFiles {
			more = len(files) - teamRepoMaxFiles
			files = files[:teamRepoMaxFiles]
		}
		locs := make([]string, 0, len(files))
		for _, f := range files {
			locs = append(locs, filepath.Join(t.Root, filepath.FromSlash(f)))
		}
		repo := graph.GitRepositoryID(t.Root)
		fd := Finding{
			ID: findingID(RuleTeamRepoAgentFileUncommitted, repo, t.Remote), Rule: RuleTeamRepoAgentFileUncommitted, RuleVersion: RuleVersion,
			Severity: SeverityYellow,
			Params: Params{
				Count: len(t.Files), Remote: t.Remote, Files: files, FilesMore: more, Staged: t.Staged,
			},
			Evidence: Evidence{
				Nodes: []string{repo}, Edges: []string{}, Locations: sortedUnique(locs), Assumptions: []string{},
			},
			Group: group(in, locs), Actions: []Action{},
		}
		fd.Confidence = confidence(fd.Evidence.Assumptions)
		out = append(out, fd)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
