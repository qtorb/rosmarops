package trust_test

// `rosmarops repo <path> --out <folder>`, the real binary, on a computer
// whose user folder is full of agent settings and credentials: it reads only
// the repository folder, opens no socket, starts no other program, writes
// only its two results in --out, and never writes a full secret.

import (
	"bufio"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"testing"
)

// repoFixture lays out a repository folder inside the sandbox, outside the
// user folder, with settings files of several agents and a fake key.
func repoFixture(t *testing.T, s *sandbox) string {
	t.Helper()
	dir := filepath.Join(s.root, "checkout", "project")
	for rel, body := range map[string]string{
		".claude/settings.json":        `{"permissions":{"allow":["Bash(*)"]},"enableAllProjectMcpServers":true}`,
		".mcp.json":                    `{"mcpServers":{"demo":{"command":"npx","args":["-y","demo-server"],"env":{"GITHUB_TOKEN":"` + fakeGitHubOAuth + `","ANTHROPIC_API_KEY":"` + fakeAnthropicKey + `"}}}}`,
		".codex/config.toml":           "approval_policy = \"never\"\n[mcp_servers.one]\ncommand = \"node\"\nargs = [\"one.js\"]\n",
		".cursor/cli.json":             `{"permissions":{"allow":["Shell(ls)"]}}`,
		".gemini/settings.json":        `{"mcpServers":{"three":{"command":"node","args":["three.js"]}}}`,
		".grok/config.toml":            "[mcp_servers.two]\ncommand = \"node\"\nargs = [\"two.js\"]\n",
		".vscode/mcp.json":             `{"servers":{"four":{"command":"node","args":["four.js"]}}}`,
		"AGENTS.md":                    "# Instructions\n",
		".claude/skills/demo/SKILL.md": "---\nname: demo\n---\n",
	} {
		p := filepath.Join(dir, filepath.FromSlash(rel))
		mustMkdir(t, filepath.Dir(p))
		mustWrite(t, p, body)
	}
	return dir
}

func (s *sandbox) repoCommand(t *testing.T, wrap []string, dir, out string) string {
	t.Helper()
	argv := append(append([]string{}, wrap...), s.binary, "repo", dir, "--out", out)
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir, cmd.Env = s.work, s.env
	b, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("rosmarops repo: %v\n%s", err, b)
	}
	return string(b)
}

func TestRepoCommand_WritesOnlyItsTwoResults(t *testing.T) {
	s := newSandbox(t)
	dir := repoFixture(t, s)
	out := filepath.Join(s.root, "results")

	before := snapshot(t, s.root)
	printed := s.repoCommand(t, nil, dir, out)
	after := snapshot(t, s.root)

	var changed []string
	for _, change := range changedPaths(before, after) {
		_, path, _ := strings.Cut(change, ": ")
		changed = append(changed, path)
	}
	sort.Strings(changed)
	want := []string{out, filepath.Join(out, "graph.v2.json"), filepath.Join(out, "report.v2.json")}
	if strings.Join(changed, "\n") != strings.Join(want, "\n") {
		t.Fatalf("paths changed:\n%s\nwant only:\n%s", strings.Join(changed, "\n"), strings.Join(want, "\n"))
	}

	// The results say what they are, and nothing in them or on the console
	// comes from the user folder or holds the full key.
	var rep struct {
		Mode      string   `json:"mode"`
		Integrity string   `json:"integrity"`
		Assumed   []string `json:"assumed"`
		Findings  []struct {
			Rule     string `json:"rule"`
			Evidence struct {
				Locations []string `json:"locations"`
			} `json:"evidence"`
		} `json:"findings"`
	}
	raw, err := os.ReadFile(filepath.Join(out, "report.v2.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &rep); err != nil {
		t.Fatal(err)
	}
	if rep.Mode != "repository" || rep.Integrity != "checked_by_caller" || strings.Join(rep.Assumed, ",") != "folder_trusted" {
		t.Errorf("mode %q, integrity %q, assumed %v", rep.Mode, rep.Integrity, rep.Assumed)
	}
	if len(rep.Findings) == 0 {
		t.Error("no finding in a repository that has them")
	}
	// The command reviews the folder its path leads to (on macOS the
	// temporary folder is itself behind a link).
	realDir, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range rep.Findings {
		for _, loc := range f.Evidence.Locations {
			if !strings.HasPrefix(loc, realDir+string(filepath.Separator)) {
				t.Errorf("%s: location outside the folder: %s", f.Rule, loc)
			}
		}
	}
	graphRaw, err := os.ReadFile(filepath.Join(out, "graph.v2.json"))
	if err != nil {
		t.Fatal(err)
	}
	all := string(raw) + string(graphRaw) + printed
	for _, forbidden := range []string{s.home, "localappdata", "appdata"} {
		if strings.Contains(all, forbidden) {
			t.Errorf("%q in the results or the console", forbidden)
		}
	}
	for _, secret := range []string{fakeGitHubOAuth, fakeAnthropicKey, fakeClaudeOAuthToken} {
		if leaks(all, secret) {
			t.Errorf("a full key, or its middle, in the results or the console")
		}
	}
	if !strings.Contains(string(graphRaw), `"kind": "credential"`) {
		t.Error("the key in .mcp.json was not found: the check above would prove nothing")
	}
}

// repoTraced are the system calls that open or look at a file by path, start a
// program, or use a socket.
const repoTraced = "trace=open,openat,openat2,stat,lstat,newfstatat,statx,access,faccessat,faccessat2,readlink,readlinkat,execve,execveat,socket,connect,sendto,sendmsg,chdir,getdents64"

var tracedPath = regexp.MustCompile(`^[0-9]+\s+(?:<[^>]*>\s+)?([a-z0-9_]+)\((?:AT_FDCWD(?:<[^>]*>)?, |[0-9]+(?:<[^>]*>)?, )?"([^"]*)"`)

func TestRepoCommand_ReadsOnlyTheFolder(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the system call trace is implemented for Linux")
	}
	strace, err := exec.LookPath("strace")
	if err != nil {
		t.Skip("strace not available: runtime read check not executed")
	}
	s := newSandbox(t)
	dir := repoFixture(t, s)
	// A link in the repository to the person's own Claude Code settings: it
	// must not be followed, nor even looked at on the other side.
	if err := os.Symlink(filepath.Join(s.home, ".claude.json"), filepath.Join(dir, ".claude", "settings.local.json")); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(s.root, "results")
	trace := filepath.Join(t.TempDir(), "repo.strace")
	s.repoCommand(t, []string{strace, "-f", "-qq", "-s", "4096", "-o", trace, "-e", repoTraced}, dir, out)

	f, err := os.Open(trace)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	execs, inFolder := 0, 0
	for sc.Scan() {
		line := sc.Text()
		if strings.Contains(line, "socket(") || strings.Contains(line, "connect(") || strings.Contains(line, "sendto(") || strings.Contains(line, "sendmsg(") {
			t.Errorf("socket call: %s", line)
			continue
		}
		m := tracedPath.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		call, path := m[1], m[2]
		if call == "execve" || call == "execveat" {
			if execs++; path != s.binary {
				t.Errorf("another program started: %s", line)
			}
			continue
		}
		if !filepath.IsAbs(path) {
			path = filepath.Join(s.work, path)
		}
		if pathUnder(path, dir) {
			inFolder++
		}
		// Everything the sandbox holds besides the repository and --out is
		// what a person's computer holds: user folder, application data,
		// temporary folder. None of it may be touched. The folders above the
		// repository are only walked through to reach it.
		if pathUnder(path, s.root) && !pathUnder(path, dir) && !pathUnder(path, out) && !pathUnder(dir, path) && path != s.work {
			t.Errorf("path outside the repository folder: %s", line)
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	if execs != 1 || inFolder == 0 {
		t.Fatalf("trace not understood: %d program(s) started, %d path(s) of the folder seen", execs, inFolder)
	}
	raw, err := os.ReadFile(filepath.Join(out, "report.v2.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"link_outside_folder"`) {
		t.Error("the link that leads outside the folder is not noted")
	}
}

// The command reads no state: a changed binary reference, which stops every
// other command, does not stop it, and it leaves the state as it was.
func TestRepoCommand_NeedsNoState(t *testing.T) {
	s := newSandbox(t)
	s.runAll(t, nil)
	stPath := changeBinaryReference(t, s)
	before, err := os.ReadFile(stPath)
	if err != nil {
		t.Fatal(err)
	}
	dir := repoFixture(t, s)
	s.repoCommand(t, nil, dir, filepath.Join(s.root, "results"))
	after, err := os.ReadFile(stPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Error("the state changed")
	}
}
