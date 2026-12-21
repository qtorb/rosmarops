package trust_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/knowledge"
	"github.com/qtorb/rosmarops/internal/platform"
	"github.com/qtorb/rosmarops/internal/report"
	"github.com/qtorb/rosmarops/internal/schemaval"
)

// The team repository's remote as .git/config writes it, with a user and a
// made-up token: only its clean form may leave memory.
const (
	teamFakeToken  = "ghp_TEAMTRUSTFAKE0123456789abcdefABCDEF"
	teamFakeUser   = "teamtrustuserx"
	teamRawRemote  = "https://" + teamFakeUser + ":" + teamFakeToken + "@github.com/Equipo/Config.git"
	teamCleanValue = "github.com/equipo/config"
)

// A run with team_repositories set and a team repository whose remote
// carries a user and a token, and whose .git/config names a clean filter:
//   - the token, the user and the address as written appear in no file the
//     run writes, nor in its console output;
//   - config.json is not changed by the run;
//   - nothing is written outside ~/.rosmarops and the reports folder;
//   - the repository's clean filter never runs;
//   - and the finding is there, with the clean remote.
func TestTeamRepositoryRun(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the clean filter is a POSIX shell script")
	}
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	s := newSandbox(t)
	team := filepath.Join(s.root, "src", "team-config")
	marker := filepath.Join(s.root, "filter-ran")
	clean := filepath.Join(s.root, "clean.sh")
	mustWrite(t, clean, "#!/bin/sh\ntouch '"+marker+"'\ncat\n")
	if err := os.Chmod(clean, 0o700); err != nil {
		t.Fatal(err)
	}
	mustMkdir(t, team)
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=trust", "-c", "user.email=trust@example.invalid", "-c", "maintenance.auto=false", "-c", "gc.auto=0"}, args...)...)
		cmd.Dir = team
		cmd.Env = s.env
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	git("init", "-q")
	git("remote", "add", "origin", teamRawRemote)
	mustWrite(t, filepath.Join(team, "CLAUDE.md"), "# team rules\n")
	git("add", "CLAUDE.md")
	git("commit", "-q", "-m", "init")
	// The filter is set after the commit, so only RosmarOps could run it.
	git("config", "filter.x.clean", clean)
	mustWrite(t, filepath.Join(team, ".gitattributes"), "* filter=x\n")
	mustWrite(t, filepath.Join(team, "CLAUDE.md"), "# team rules\nchanged here\n")

	run := func(args ...string) string {
		t.Helper()
		cmd := exec.Command(s.binary, args...)
		cmd.Dir = s.work
		cmd.Env = s.env
		out, err := cmd.CombinedOutput()
		var exit *exec.ExitError
		if err != nil && !(errors.As(err, &exit) && args[0] == "run") {
			t.Fatalf("rosmarops %v: %v\n%s", args, err, out)
		}
		return string(out)
	}
	run("init")
	raw, err := os.ReadFile(s.configPath())
	if err != nil {
		t.Fatal(err)
	}
	var cfg map[string]any
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatal(err)
	}
	cfg["repo_roots"] = []string{team}
	cfg["team_repositories"] = []map[string]string{{"remote": teamCleanValue}}
	edited, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	mustWrite(t, s.configPath(), string(edited))
	run("baseline")

	before := snapshot(t, s.root)
	out := run("run")
	after := snapshot(t, s.root)

	if _, err := os.Stat(marker); err == nil {
		t.Fatal("the repository's clean filter ran")
	}
	if now, err := os.ReadFile(s.configPath()); err != nil || !bytes.Equal(now, edited) {
		t.Fatalf("config.json changed by the run (%v)", err)
	}
	allowed := filepath.Join(s.home, ".rosmarops")
	reports := report.DefaultReportDirIn(s.home)
	for _, change := range changedPaths(before, after) {
		_, path, _ := strings.Cut(change, ": ")
		if !pathUnder(path, allowed) && !pathUnder(path, reports) {
			t.Errorf("written outside scope: %s", change)
		}
	}

	needles := []string{teamFakeToken, teamFakeUser, teamRawRemote, "Equipo/Config"}
	for _, n := range needles {
		if strings.Contains(out, n) {
			t.Errorf("console output holds %q", n)
		}
	}
	for _, dir := range []string{allowed, reports} {
		_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			b, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			for _, n := range needles {
				if bytes.Contains(b, []byte(n)) {
					t.Errorf("%s holds %q", p, n)
				}
			}
			return nil
		})
	}

	v2, err := os.ReadFile(filepath.Join(reports, report.DataSubdir, "report.v2.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(v2, []byte(`"team_repo_agent_file_uncommitted"`)) {
		t.Error("report.v2.json has no team_repo_agent_file_uncommitted finding")
	}
	g, err := os.ReadFile(filepath.Join(reports, report.DataSubdir, "graph.v2.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(g, []byte(`"team_remote":"`+teamCleanValue+`"`)) && !bytes.Contains(g, []byte(`"team_remote": "`+teamCleanValue+`"`)) {
		t.Error("graph.v2.json has no team_remote with the clean remote")
	}
}

// A package with team repositories (two clones of one remote, one with more
// files than the 20 it lists) is admitted by the app's copy of space-view.v1,
// and carries the clean remote, the commit and paths inside the repository.
func TestTeamRepositoryAppContract(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "app", "space-view.v1.schema.json"))
	if err != nil {
		t.Fatal(err)
	}
	app, err := schemaval.Compile(raw)
	if err != nil {
		t.Fatalf("the app's space-view.v1 does not compile: %v", err)
	}
	var files []string
	for i := 0; i < 23; i++ {
		files = append(files, fmt.Sprintf(".claude/skills/s%02d/SKILL.md", i))
	}
	team := []graph.TeamRepository{
		{Root: fcRepo, Remote: teamCleanValue, HeadCommit: strings.Repeat("a", 40), Checked: true, Uncommitted: true, Files: append([]string{"CLAUDE.md"}, files...), Staged: true},
		{Root: fcRepo + "-clone", Remote: teamCleanValue, HeadCommit: strings.Repeat("b", 40), Checked: true},
	}
	in := r2AllInput()
	in.Repos.Team = team
	g := r2Assemble(t, in)
	bases, err := knowledge.All()
	if err != nil {
		t.Fatal(err)
	}
	settings := r2Settings(platform.ClaudeSettingsFile{Scope: platform.MCPScopeUser, ConfigPath: fcClaudeDir + "/settings.json", ConfigDir: fcClaudeDir, Status: platform.MCPSourceRead})
	v, _ := report.BuildV2(report.V2Input{
		Graph: &g, GraphSHA256: strings0(64), Base: bases[knowledge.ClaudeCodeProduct], Bases: bases,
		RepoRoots: []string{fcRepo, fcRepo + "-clone"}, V1: report.Build("t", nil, nil, 0, 0, 0, 0, nil), GeneratedAt: fcNow,
		ClaudeSettings: &settings, Home: fcHome,
		Codex: in.Codex, Grok: in.Grok, Cline: in.Cline, Hermes: in.Hermes, FactoryGraph: r2FactoryOf(t),
		Declared: in.Declared, GrokBot: in.GrokBot, Cursor: in.Cursor, TeamRepos: team,
	})
	sv, err := report.BuildSpaceView(v, &g, fcHome, "0.26.0-contract")
	if err != nil {
		t.Fatal(err)
	}
	data, err := report.RenderSpaceViewJSON(sv)
	if err != nil {
		t.Fatalf("the program's own space-view.v1 rejects the package: %v", err)
	}
	res, err := app.Validate(data)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Valid() {
		t.Fatalf("the app does not admit the package: %v", res.Errors())
	}
	var doc struct {
		Team []struct {
			Remote    string   `json:"remote"`
			Commit    string   `json:"commit"`
			Unc       *bool    `json:"uncommitted_agent_files"`
			Files     []string `json:"files"`
			FilesMore int      `json:"files_more"`
		} `json:"team_repositories"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	if len(doc.Team) != 2 {
		t.Fatalf("team_repositories = %d entries, want 2", len(doc.Team))
	}
	got := doc.Team[0]
	if got.Remote != teamCleanValue || got.Commit != strings.Repeat("a", 40) || got.Unc == nil || !*got.Unc ||
		len(got.Files) != 20 || got.FilesMore != 4 || got.Files[0] != ".claude/skills/s00/SKILL.md" {
		t.Errorf("first entry = %+v", got)
	}
	if doc.Team[1].Unc == nil || *doc.Team[1].Unc || len(doc.Team[1].Files) != 0 {
		t.Errorf("second entry = %+v", doc.Team[1])
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(data, &top); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(top["team_repositories"], []byte(fcRepo)) {
		t.Errorf("a path of the computer is in team_repositories: %s", top["team_repositories"])
	}
}
