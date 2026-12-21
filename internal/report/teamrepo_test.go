package report_test

import (
	"encoding/json"
	"fmt"
	"html"
	"strings"
	"testing"
	"time"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/knowledge"
	"github.com/qtorb/rosmarops/internal/report"
	"github.com/qtorb/rosmarops/internal/rules"
)

const teamCommit = "0123456789abcdef0123456789abcdef01234567"

// teamV2 is the golden report with the team repositories given.
func teamV2(t *testing.T, team []graph.TeamRepository) report.V2 {
	t.Helper()
	base, err := knowledge.ClaudeCode()
	if err != nil {
		t.Fatal(err)
	}
	g := v2Graph(t)
	v, _ := report.BuildV2(report.V2Input{
		Graph: &g, GraphSHA256: strings.Repeat("ab", 32), Base: base, RepoRoots: []string{"/src/a", "/src/b"},
		Families: [][]string{{"/src/a"}, {"/src/b"}}, V1: report.Build("t", nil, nil, 0, 0, 0, 0, nil), GeneratedAt: v2Now,
		TeamRepos: team,
	})
	v.OS = "windows"
	return v
}

func teamFinding(t *testing.T, v report.V2) (rules.Finding, bool) {
	t.Helper()
	for _, f := range v.Findings {
		if f.Rule == rules.RuleTeamRepoAgentFileUncommitted {
			return f, true
		}
	}
	return rules.Finding{}, false
}

// One clone with an edited CLAUDE.md and one clean clone of the same
// remote: one finding (yellow, weight 0, no agent), its texts in the HTML
// and the Markdown with the remote and the file, and two entries in the
// space package's team_repositories, with files only on the edited one.
func TestTeamRepo_ReportAndSpaceView(t *testing.T) {
	team := []graph.TeamRepository{
		{Root: "/src/a", Remote: "github.com/team/config", HeadCommit: teamCommit, Checked: true, Uncommitted: true, Files: []string{"CLAUDE.md"}},
		{Root: "/src/b", Remote: "github.com/team/config", HeadCommit: teamCommit, Checked: true},
	}
	v := teamV2(t, team)
	f, ok := teamFinding(t, v)
	if !ok {
		t.Fatal("no team_repo_agent_file_uncommitted finding")
	}
	n := 0
	for _, x := range v.Findings {
		if x.Rule == rules.RuleTeamRepoAgentFileUncommitted {
			n++
		}
	}
	if n != 1 || f.Severity != rules.SeverityYellow || !rules.IsMachineFinding(f) {
		t.Errorf("%d findings, %+v", n, f)
	}
	if len(f.Evidence.Locations) != 1 || !strings.HasSuffix(f.Evidence.Locations[0], "CLAUDE.md") {
		t.Errorf("locations %v", f.Evidence.Locations)
	}

	for _, lang := range []string{"en", "es"} {
		cat, _ := catalog.Load(lang)
		page := html.UnescapeString(report.RenderHTML(v, cat, "/h", time.UTC))
		headline := cat.Text("html.headline.team_repo_agent_file_uncommitted", map[string]string{"remote": "github.com/team/config", "count": "1"})
		for _, want := range []string{headline, cat.Text("html.meaning.team_repo_agent_file_uncommitted", nil), cat.Text("html.fix.team_repo_agent_file_uncommitted", nil)} {
			if !strings.Contains(page, want) {
				t.Errorf("%s HTML: missing %q", lang, want)
			}
		}
		md := report.RenderV2Markdown(v, cat, time.UTC)
		what := cat.Text("finding.team_repo_agent_file_uncommitted.what", map[string]string{"remote": "github.com/team/config", "files": "CLAUDE.md"})
		if !strings.Contains(md, what) {
			t.Errorf("%s Markdown: missing %q", lang, what)
		}
	}

	sv, js := spaceViewJSON(t, v, "/h")
	if len(sv.TeamRepositories) != 2 {
		t.Fatalf("team_repositories %+v", sv.TeamRepositories)
	}
	a, b := sv.TeamRepositories[0], sv.TeamRepositories[1]
	if a.UncommittedAgentFiles == nil || b.UncommittedAgentFiles == nil || *a.UncommittedAgentFiles == *b.UncommittedAgentFiles {
		t.Errorf("entries %+v %+v", a, b)
	}
	if tr, _ := json.Marshal(sv.TeamRepositories); strings.Contains(string(tr), "/src/") {
		t.Errorf("a path of the computer reached team_repositories: %s", tr)
	}
	if !strings.Contains(js, `"team_repositories":[`) {
		t.Error("no team_repositories in the package")
	}
	// The finding's first step is the signed html.fix text.
	for _, sf := range sv.Findings {
		if sf.Rule != rules.RuleTeamRepoAgentFileUncommitted {
			continue
		}
		if sf.AgentID != nil || sf.Weight != 0 {
			t.Errorf("agent %v weight %v", sf.AgentID, sf.Weight)
		}
		for lang, txt := range sf.Text {
			cat, _ := catalog.Load(lang)
			if len(txt.Steps) == 0 || txt.Steps[0] != cat.Text("html.fix.team_repo_agent_file_uncommitted", nil) {
				t.Errorf("%s steps %q", lang, txt.Steps)
			}
		}
	}
}

// More than 20 files: the finding and the package name 20, sorted, and
// count the rest; {count} is all of them.
func TestTeamRepo_FilesCut(t *testing.T) {
	var files []string
	for i := 24; i >= 0; i-- {
		files = append(files, fmt.Sprintf(".claude/rules/r%02d.md", i))
	}
	v := teamV2(t, []graph.TeamRepository{{Root: "/src/a", Remote: "github.com/team/config", HeadCommit: teamCommit, Checked: true, Uncommitted: true, Files: files}})
	f, ok := teamFinding(t, v)
	if !ok {
		t.Fatal("no finding")
	}
	if len(f.Params.Files) != 20 || f.Params.FilesMore != 5 || f.Params.Count != 25 || f.Params.Files[0] != ".claude/rules/r00.md" {
		t.Errorf("params %+v", f.Params)
	}
	sv, _ := spaceViewJSON(t, v, "/h")
	e := sv.TeamRepositories[0]
	if len(e.Files) != 20 || e.FilesMore != 5 || e.Files[0] != ".claude/rules/r00.md" {
		t.Errorf("entry %+v", e)
	}
}

// No team repository configured: no finding and no team_repositories; a
// clone not checked or with no change: no finding.
func TestTeamRepo_NoFinding(t *testing.T) {
	v := teamV2(t, nil)
	if _, ok := teamFinding(t, v); ok {
		t.Error("finding without team repositories")
	}
	_, js := spaceViewJSON(t, v, "/h")
	if strings.Contains(js, "team_repositories") {
		t.Error("team_repositories without team repositories")
	}
	v = teamV2(t, []graph.TeamRepository{
		{Root: "/src/a", Remote: "github.com/team/config"},
		{Root: "/src/b", Remote: "github.com/team/config", HeadCommit: teamCommit, Checked: true},
	})
	if _, ok := teamFinding(t, v); ok {
		t.Error("finding with nothing uncommitted")
	}
	sv, _ := spaceViewJSON(t, v, "/h")
	if len(sv.TeamRepositories) != 2 || sv.TeamRepositories[0].Commit != "" || sv.TeamRepositories[0].UncommittedAgentFiles != nil {
		t.Errorf("%+v", sv.TeamRepositories)
	}
}
