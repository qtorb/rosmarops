package trust_test

// Shared sandbox for the black-box trust tests (no_writes_out_of_scope_test.go
// and no_network_test.go): the real binary, run against an isolated root that
// holds every per-user location a child process might write to.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/report"
)

// sandbox is an isolated root plus the binary under test.
type sandbox struct {
	root   string // isolated root; every redirected location lives here
	home   string // HOME and USERPROFILE
	work   string // working directory of every rosmarops invocation
	repo   string // test git repository listed in repo_roots
	binary string
	env    []string
}

// externalTools are the programs rosmarops may run as child processes. They
// are taken from the real PATH; a missing one is logged, never a failure.
var externalTools = []string{"npm", "pnpm", "git", "code"}

// newSandbox builds the binary (with the caller's real environment, so the Go
// build cache stays where it is) and lays out the isolated root: a git repo
// and a ~/.claude.json declaring one MCP server.
func newSandbox(t *testing.T) *sandbox {
	t.Helper()
	return newSandboxWith(t, sandboxOpts{})
}

// sandboxOpts vary the sandbox: ldflags (from the sandbox root) for the
// build, and the name of the user folder under the root ("home" when empty).
type sandboxOpts struct {
	ldflags  func(root string) string
	homeName string
}

// buildBinary builds rosmarops into a new temporary folder with ldflags.
func buildBinary(t *testing.T, ldflags string) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "rosmarops")
	args := []string{"build", "-o", bin}
	if ldflags != "" {
		args = append(args, "-ldflags", ldflags)
	}
	build := exec.Command("go", append(args, "./cmd/rosmarops")...)
	build.Dir = repoRoot(t)
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build rosmarops: %v\n%s", err, out)
	}
	return bin
}

func newSandboxWith(t *testing.T, o sandboxOpts) *sandbox {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("sandboxed black-box run is implemented for Unix-like hosts")
	}
	root := t.TempDir()
	ldflags := ""
	if o.ldflags != nil {
		ldflags = o.ldflags(root)
	}
	bin := buildBinary(t, ldflags)
	homeName := o.homeName
	if homeName == "" {
		homeName = "home"
	}
	s := &sandbox{
		root:   root,
		home:   filepath.Join(root, homeName),
		work:   filepath.Join(root, "work"),
		repo:   filepath.Join(root, "src", "demo-repo"),
		binary: bin,
	}
	redirect := map[string]string{
		"HOME":            s.home,
		"USERPROFILE":     s.home,
		"APPDATA":         filepath.Join(root, "appdata"),
		"LOCALAPPDATA":    filepath.Join(root, "localappdata"),
		"XDG_CONFIG_HOME": filepath.Join(root, "xdg-config"),
		"XDG_CACHE_HOME":  filepath.Join(root, "xdg-cache"),
		"TMPDIR":          filepath.Join(root, "tmp"),
		"TMP":             filepath.Join(root, "tmp"),
		"TEMP":            filepath.Join(root, "tmp"),
	}
	for _, dir := range redirect {
		mustMkdir(t, dir)
	}
	mustMkdir(t, s.work)
	// BV-343: a wallet folder with a key file in it. The run only checks
	// that the folder exists; no-writes and no-leak cover what it does.
	mustMkdir(t, filepath.Join(s.home, ".config", "solana"))
	mustWrite(t, filepath.Join(s.home, ".config", "solana", "id.json"), "[1,2,3]\n")
	s.env = sandboxEnv(redirect)

	for _, tool := range externalTools {
		if p, err := exec.LookPath(tool); err == nil {
			t.Logf("tool present: %s (%s)", tool, p)
		} else {
			t.Logf("tool absent: %s", tool)
		}
	}

	// The repository is also a Claude Code project: a double click's first
	// use finds it (decision 2026-10-27, primer uso con un solo .exe, U3).
	claudeJSON := `{"mcpServers":{"demo":{"command":"node","args":["server.js"]}},"projects":{` + strconv.Quote(s.repo) + `:{}}}`
	mustWrite(t, filepath.Join(s.home, ".claude.json"), claudeJSON)
	// Cursor (BV-48): its folder and the files its collector reads, so the
	// run reads them and the write test covers them.
	mustMkdir(t, filepath.Join(s.home, ".cursor"))
	mustWrite(t, filepath.Join(s.home, ".cursor", "permissions.json"), "// jsonc\n{\"terminalAllowlist\": [\"cat\"]}")
	mustWrite(t, filepath.Join(s.home, ".cursor", "sandbox.json"), `{"readBoundary": "system"}`)
	mustWrite(t, filepath.Join(s.home, ".cursor", "hooks.json"), `{"version": 1, "hooks": {}}`)
	// The agents detected and not evaluated (BV-88): Codex, Antigravity,
	// Hermes Agent and Claude Desktop, so the run detects them and reads
	// their files, and the write test covers them.
	mustMkdir(t, filepath.Join(s.home, ".codex"))
	mustWrite(t, filepath.Join(s.home, ".codex", "config.toml"), "model = \"x\"\n")
	mustWrite(t, filepath.Join(s.home, ".codex", "auth.json"), `{"OPENAI_API_KEY": null}`)
	mustWrite(t, filepath.Join(s.home, ".codex", "AGENTS.md"), "# codex\n")
	mustMkdir(t, filepath.Join(s.home, ".gemini", "config"))
	mustWrite(t, filepath.Join(s.home, ".gemini", "config", "mcp_config.json"), `{"mcpServers": {"demo": {"command": "node", "args": ["server.js"]}}}`)
	mustWrite(t, filepath.Join(s.home, ".gemini", "GEMINI.md"), "# antigravity\n")
	mustMkdir(t, filepath.Join(root, "localappdata", "hermes"))
	mustWrite(t, filepath.Join(root, "localappdata", "hermes", "config.yaml"), "model: x\n")
	mustWrite(t, filepath.Join(root, "localappdata", "hermes", ".env"), "LOG_LEVEL=debug\n")
	// Claude Code's account credentials (BV-111, point 6): a fake OAuth token
	// the run reads; no file it writes may hold it, and the local Hermes
	// Agent reaches it, so the finding's path is rendered. ~/.claude holds the
	// .credentials.json next to the .claude.json above.
	mustMkdir(t, filepath.Join(s.home, ".claude"))
	mustWrite(t, filepath.Join(s.home, ".claude", ".credentials.json"),
		`{"claudeAiOauth": {"accessToken": "`+fakeClaudeOAuthToken+`", "refreshToken": "`+fakeClaudeRefreshToken+`"}}`)
	mustMkdir(t, filepath.Join(root, "appdata", "Claude"))
	mustWrite(t, filepath.Join(root, "appdata", "Claude", "claude_desktop_config.json"), `{"mcpServers": {}}`)
	s.initRepo(t)
	return s
}

// sandboxEnv is the real environment with every redirected variable replaced.
// sandboxProxy sends every HTTPS request of the sandbox's runs to a local
// address where nothing listens: the program reaches the network only
// through this proxy, so a send that a test triggers by mistake fails on this
// computer and never reaches app.rosmarops.com. No NO_PROXY exception: the
// fixed host is never exempt.
var sandboxProxy = map[string]string{
	"HTTPS_PROXY": sandboxDeadProxy, "https_proxy": sandboxDeadProxy,
	"HTTP_PROXY": sandboxDeadProxy, "http_proxy": sandboxDeadProxy,
	"NO_PROXY": "", "no_proxy": "",
}

// sandboxDeadProxy is a local address with no service: port 1 on loopback.
const sandboxDeadProxy = "http://127.0.0.1:1"

func sandboxEnv(redirect map[string]string) []string {
	var env []string
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		if _, ok := redirect[name]; ok {
			continue
		}
		if _, ok := sandboxProxy[name]; ok {
			continue
		}
		env = append(env, kv)
	}
	for name, val := range redirect {
		env = append(env, name+"="+val)
	}
	for name, val := range sandboxProxy {
		env = append(env, name+"="+val)
	}
	sort.Strings(env)
	return env
}

// initRepo creates a one-commit git repository inside the sandbox. Skips the
// repository (logged) when git is absent: the scan then has no repo to read.
func (s *sandbox) initRepo(t *testing.T) {
	t.Helper()
	mustMkdir(t, s.repo)
	if _, err := exec.LookPath("git"); err != nil {
		t.Log("git absent: test repository not created")
		return
	}
	mustWrite(t, filepath.Join(s.repo, "README.md"), "demo\n")
	// A committed fake key (CTO-7 §2.2): the run scans the repository's
	// values, and its outputs never hold them.
	mustWrite(t, filepath.Join(s.repo, "deploy.sh"), "export TOKEN="+fakeCommittedToken+"\n")
	// BV-343: a made-up recovery phrase committed under MNEMONIC; no word of
	// it may reach any output.
	mustWrite(t, filepath.Join(s.repo, "wallet.env"), "MNEMONIC=\""+fakeSeed+"\"\n")
	for _, args := range [][]string{
		{"init", "-q"},
		{"add", "README.md", "deploy.sh", "wallet.env"},
		// No automatic maintenance: a newer git detaches `git maintenance
		// run --auto` after a commit, and its maintenance.lock would vanish
		// while the run is photographed (BV-79).
		{"-c", "user.name=trust", "-c", "user.email=trust@example.invalid", "-c", "maintenance.auto=false", "-c", "gc.auto=0", "commit", "-q", "-m", "init"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = s.repo
		cmd.Env = s.env
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
}

// setFirstUseAside checks that the first use found the sandbox repository,
// then moves its configuration and state to ~/.rosmarops/firstuse/, so
// that init starts afresh; the files stay inside ~/.rosmarops.
func (s *sandbox) setFirstUseAside(t *testing.T) {
	t.Helper()
	raw, err := os.ReadFile(s.configPath())
	if err != nil {
		t.Fatalf("first use wrote no config: %v", err)
	}
	// CTO-38: the first use leaves repo_roots empty; its review's project
	// search (here through ~/.claude.json's projects) checked the repository.
	if _, err := exec.LookPath("git"); err == nil {
		var v2 struct {
			Coverage struct {
				Projects struct {
					Items []struct {
						Path string `json:"path"`
					} `json:"items"`
				} `json:"projects"`
			} `json:"coverage"`
		}
		b, err := os.ReadFile(filepath.Join(report.DefaultReportDirIn(s.home), "data", "report.v2.json"))
		if err == nil {
			err = json.Unmarshal(b, &v2)
		}
		found := false
		for _, it := range v2.Coverage.Projects.Items {
			found = found || it.Path == s.repo
		}
		if err != nil || !found {
			t.Fatalf("first use did not find the repository (%v):\n%s", err, raw)
		}
	}
	aside := filepath.Join(s.home, ".rosmarops", "firstuse")
	mustMkdir(t, aside)
	for _, name := range []string{"config.json", "state.json"} {
		if err := os.Rename(filepath.Join(s.home, ".rosmarops", name), filepath.Join(aside, name)); err != nil {
			t.Fatal(err)
		}
	}
}

// configPath is where `rosmarops init` writes the config inside the sandbox.
func (s *sandbox) configPath() string {
	return filepath.Join(s.home, ".rosmarops", "config.json")
}

// setRepoRoots lists the sandbox repository in the generated config.
func (s *sandbox) setRepoRoots(t *testing.T) {
	t.Helper()
	raw, err := os.ReadFile(s.configPath())
	if err != nil {
		t.Fatalf("read config: %v", err)
	}
	var cfg map[string]any
	if err := json.Unmarshal(raw, &cfg); err != nil {
		t.Fatalf("parse config: %v", err)
	}
	cfg["repo_roots"] = []string{s.repo}
	out, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		t.Fatalf("encode config: %v", err)
	}
	mustWrite(t, s.configPath(), string(out))
}

// runAll runs, in order: a double click on first use (no arguments,
// decision 2026-10-27, primer uso con un solo .exe: it detects the projects,
// initializes and runs), whose configuration and state are then set aside
// under ~/.rosmarops/firstuse/; init, baseline, run, a scheduled review (run
// --unattended, decision 2026-10-26, J3) and a second double click. wrap,
// when non-nil, turns the rosmarops argv into the argv actually executed
// (e.g. under strace) for the given step.
func (s *sandbox) runAll(t *testing.T, wrap func(step string, argv []string) []string) {
	t.Helper()
	// BV-226: the session check Claude Code runs on opening the repository
	// (twice: the first opening and an unchanged one) and the status line, so
	// the write test covers data/session/ and data/statusline.txt.
	hookIn := `{"hook_event_name":"SessionStart","source":"startup","cwd":` + strconv.Quote(s.repo) + `,"session_id":"s1","transcript_path":"/t.jsonl"}`
	steps := []struct{ step, args, stdin string }{
		{"firstuse", "", ""},
		{"init", "init", ""},
		{"baseline", "baseline", ""},
		{"run", "run", ""},
		{"unattended", "run --unattended", ""},
		{"doubleclick", "", ""},
		{"session", "session-check", hookIn},
		{"session-again", "session-check", hookIn},
		{"statusline", "statusline", ""},
	}
	for _, st := range steps {
		step := st.step
		argv := append([]string{s.binary}, strings.Fields(st.args)...)
		if wrap != nil {
			argv = wrap(step, argv)
		}
		cmd := exec.Command(argv[0], argv[1:]...)
		cmd.Dir = s.work
		cmd.Env = s.env
		if st.stdin != "" {
			cmd.Stdin = strings.NewReader(st.stdin)
		}
		out, err := cmd.CombinedOutput()
		var exitErr *exec.ExitError
		switch {
		case err == nil:
		case errors.As(err, &exitErr) && step != "init" && step != "baseline":
			// A yellow or red run exits non-zero; the run still completed.
			t.Logf("rosmarops run exit code %d", exitErr.ExitCode())
		default:
			t.Fatalf("rosmarops %s: %v\n%s", step, err, out)
		}
		if step == "init" {
			s.setRepoRoots(t)
		}
		if step == "firstuse" {
			s.setFirstUseAside(t)
		}
	}
	reports := report.DefaultReportDirIn(s.home)
	data := filepath.Join(reports, report.DataSubdir)
	// BV-183: the three HTML pages stay in the reports root; everything else is
	// in data/. The write test covers them all.
	for _, f := range []string{"report.html", "report.en.html", "report.es.html"} {
		if _, err := os.Stat(filepath.Join(reports, f)); err != nil {
			t.Fatalf("run did not complete: no %s in %s: %v", f, reports, err)
		}
	}
	if _, err := os.Stat(filepath.Join(s.home, ".rosmarops", "firstuse", "config.json")); err != nil {
		t.Fatalf("run did not complete: no firstuse/config.json: %v", err)
	}
	for _, f := range []string{
		"graph.v2.json", "report.v2.json", "index-history.json", "findings-memory.json",
		"last-scheduled-run-log.txt", "last-run-log.txt",
		"statusline.txt", "session", // BV-226: written by run and by session-check
	} {
		if _, err := os.Stat(filepath.Join(data, f)); err != nil {
			t.Fatalf("run did not complete: no %s in %s: %v", f, data, err)
		}
	}
}

// entry is one path of a tree snapshot. Directories carry no mtime: creating
// a child changes the parent's mtime, which is not a write to the parent.
type entry struct {
	mode   fs.FileMode
	size   int64
	mtime  int64
	sha256 string
	link   string
}

// snapshot records every path under root: type, and for regular files size,
// mtime and SHA-256; for symlinks their target.
func snapshot(t *testing.T, root string) map[string]entry {
	t.Helper()
	snap := map[string]entry{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		e := entry{mode: info.Mode().Type()}
		switch {
		case info.Mode().IsRegular():
			e.size = info.Size()
			e.mtime = info.ModTime().UnixNano()
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			sum := sha256.Sum256(data)
			e.sha256 = hex.EncodeToString(sum[:])
		case info.Mode()&fs.ModeSymlink != 0:
			e.link, err = os.Readlink(path)
			if err != nil {
				return err
			}
		}
		snap[path] = e
		return nil
	})
	if err != nil {
		t.Fatalf("snapshot %s: %v", root, err)
	}
	return snap
}

// changedPaths lists every path created, modified or deleted between two
// snapshots, each with a short reason.
func changedPaths(before, after map[string]entry) []string {
	var out []string
	for p, a := range after {
		b, ok := before[p]
		switch {
		case !ok:
			out = append(out, "created: "+p)
		case a != b:
			out = append(out, "modified: "+p)
		}
	}
	for p := range before {
		if _, ok := after[p]; !ok {
			out = append(out, "deleted: "+p)
		}
	}
	sort.Strings(out)
	return out
}

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	return filepath.Join(filepath.Dir(file), "..", "..")
}

func mustMkdir(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
}

func mustWrite(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// pathUnder reports whether path is dir or inside it.
func pathUnder(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
