package trust_test

// Trust test (CLAUDE.md invariant 2, «Fix with one click»; the rosmarops://
// link): the real binary is started the way Windows starts it for a link,
// with the link as its only argument. It fails if:
//   - opening a valid link writes anything, anywhere: in the sandbox, and,
//     under strace, any file opened for writing, created, renamed, removed
//     or any folder made, outside the terminal devices;
//   - an invented id, an id of a finding with no fix, an id from another
//     computer's review, or a link with anything more
//     (a slash, a query, another action, a second argument) does more than
//     say so;
//   - a link is ever read as a command.
// The window itself runs only on Windows; on Linux the same path ends in the
// console list, which is answered with Enter (no change).

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/qtorb/rosmarops/internal/guard"
	"github.com/qtorb/rosmarops/internal/report"
)

// linkRun is one start of the binary with args, its output and, when traced,
// the strace log's path.
func (g *guardSandbox) linkRun(t *testing.T, traced bool, args ...string) (string, string) {
	t.Helper()
	argv := append([]string{g.binary}, args...)
	trace := ""
	if traced {
		strace, err := exec.LookPath("strace")
		if err != nil {
			t.Log("strace not available: only the sandbox is checked")
		} else {
			trace = filepath.Join(t.TempDir(), "link.strace")
			argv = append([]string{strace, "-f", "-qq", "-e", "trace=" + linkTrace, "-o", trace}, argv...)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir = g.work
	cmd.Env = append(append([]string{}, g.env...), "LANG=en_US.UTF-8")
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			t.Fatalf("rosmarops %v: %v\n%s", args, err, out.String())
		}
		t.Fatalf("rosmarops %v exited %d:\n%s", args, exitErr.ExitCode(), out.String())
	}
	return out.String(), trace
}

// tracedCalls are the calls linkRun traces.
var tracedCalls = map[string]bool{}

func init() {
	for _, c := range strings.Split(linkTrace, ",") {
		tracedCalls[c] = true
	}
}

// linkTrace is strace's list of the calls that open, create, rename, remove
// or change a file or folder.
const linkTrace = "open,openat,creat,rename,renameat,renameat2,unlink,unlinkat,rmdir,mkdir,mkdirat,truncate,ftruncate,chmod,fchmodat,link,linkat,symlink,symlinkat"

// checkNoWriteInTrace fails on any write-like call in the trace: a file
// opened for writing or created, a rename, a removal, a new folder, a
// truncation, a mode change or a new link. Terminal devices are not files.
func checkNoWriteInTrace(t *testing.T, trace string) {
	t.Helper()
	if trace == "" {
		return
	}
	raw, err := os.ReadFile(trace)
	if err != nil {
		t.Fatal(err)
	}
	writes, seen := traceWrites(string(raw))
	if seen == 0 {
		t.Errorf("the trace holds no call: strace did not follow the program\n%s", raw)
	}
	for _, w := range writes {
		t.Errorf("opening a link wrote: %s", w)
	}
}

// traceWrites are the lines of an strace log that write, and how many traced
// calls the log holds.
func traceWrites(raw string) (writes []string, seen int) {
	for _, line := range strings.Split(raw, "\n") {
		// "<pid> <call>(<args>) = <result>": only the traced calls count;
		// strace's own notes (a detached process, a signal) are not calls.
		call := line
		if _, rest, ok := strings.Cut(line, " "); ok {
			call = strings.TrimLeft(rest, " ")
		}
		name, _, ok := strings.Cut(call, "(")
		if !ok || !tracedCalls[name] {
			continue
		}
		seen++
		if strings.Contains(line, "= -1 ") || strings.Contains(line, `"/dev/`) {
			continue
		}
		write := true // rename, unlink, mkdir, truncate, chmod, link
		if strings.HasPrefix(name, "open") {
			write = strings.Contains(line, "O_WRONLY") || strings.Contains(line, "O_RDWR") ||
				strings.Contains(line, "O_CREAT") || strings.Contains(line, "O_TRUNC")
		}
		if write {
			writes = append(writes, line)
		}
	}
	return writes, seen
}

// TestTraceWrites checks that the trace check catches each kind of write,
// with one or two spaces after the process id, and lets reads, failed calls,
// terminal devices and strace's notes through.
func TestTraceWrites(t *testing.T) {
	raw := strings.Join([]string{
		`100 openat(AT_FDCWD, "/h/.rosmarops/state.json", O_RDONLY|O_CLOEXEC) = 3`,
		`100  openat(AT_FDCWD, "/h/.rosmarops/x", O_WRONLY|O_CREAT|O_TRUNC|O_CLOEXEC, 0666) = 3`,
		`101  openat(AT_FDCWD, "/h/.claude/settings.json", O_RDWR|O_CLOEXEC <unfinished ...>`,
		`100 mkdirat(AT_FDCWD, "/h/.rosmarops/guard", 0700) = 0`,
		`100 renameat(AT_FDCWD, "/h/a", AT_FDCWD, "/h/b") = 0`,
		`100 unlinkat(AT_FDCWD, "/h/c", 0) = 0`,
		`100 openat(AT_FDCWD, "/h/d", O_WRONLY|O_CREAT, 0600) = -1 EACCES (Permission denied)`,
		`100 openat(AT_FDCWD, "/dev/tty", O_RDWR) = 3`,
		`100 ???( <detached ...>`,
		`100  --- SIGURG {si_signo=SIGURG} ---`,
		`100 +++ exited with 0 +++`,
	}, "\n")
	writes, seen := traceWrites(raw)
	if seen != 8 {
		t.Errorf("seen %d calls, want 8", seen)
	}
	if len(writes) != 5 {
		t.Errorf("caught %d writes, want 5:\n%s", len(writes), strings.Join(writes, "\n"))
	}
}

func TestGuardLinkOpensWithoutWriting(t *testing.T) {
	g := newGuardSandbox(t)
	id := g.finding.ID
	link := "rosmarops://fix/" + id

	t.Run("a valid link writes nothing", func(t *testing.T) {
		before := snapshot(t, g.root)
		out, trace := g.linkRun(t, true, link)
		if strings.Contains(out, g.cat.Text("guard.link.invalid", nil)) || strings.Contains(out, "no one-click fix") {
			t.Errorf("a valid link was refused:\n%s", out)
		}
		if changes := changedPaths(before, snapshot(t, g.root)); len(changes) > 0 {
			t.Errorf("opening a link wrote:\n%s", strings.Join(changes, "\n"))
		}
		checkNoWriteInTrace(t, trace)
	})

	t.Run("a valid link in a terminal opens the list and writes nothing", func(t *testing.T) {
		before := snapshot(t, g.root)
		out := g.linkPTY(t, link, "\n")
		if !strings.Contains(out, g.cat.Text("findings.q.accept", nil)) {
			t.Errorf("the findings list did not open:\n%s", out)
		}
		if changes := changedPaths(before, snapshot(t, g.root)); len(changes) > 0 {
			t.Errorf("opening a link wrote:\n%s", strings.Join(changes, "\n"))
		}
	})

	noRecipe := ""
	v, err := report.ReadV2(report.DataDir(report.DefaultReportDirIn(g.home)), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range v.Findings {
		if _, err := guard.PlanFor(f, g.home, func(string) string { return "" }); err != nil {
			noRecipe = f.ID
			break
		}
	}

	refused := []struct {
		name string
		args []string
		text string
	}{
		{"an invented id", []string{"rosmarops://fix/f_0000000000000000"}, g.cat.Text("guard.cli.no_recipe", map[string]string{"id": "f_0000000000000000"})},
		{"a trailing slash", []string{link + "/"}, g.cat.Text("guard.link.invalid", nil)},
		{"a query", []string{link + "?apply=yes"}, g.cat.Text("guard.link.invalid", nil)},
		{"a fragment", []string{link + "#fix"}, g.cat.Text("guard.link.invalid", nil)},
		{"more path", []string{link + "/apply"}, g.cat.Text("guard.link.invalid", nil)},
		{"another action", []string{"rosmarops://undo/" + id}, g.cat.Text("guard.link.invalid", nil)},
		{"an id of another form", []string{"rosmarops://fix/settings.json"}, g.cat.Text("guard.link.invalid", nil)},
		{"a command in the link", []string{"rosmarops://run"}, g.cat.Text("guard.link.invalid", nil)},
		{"a second argument", []string{link, "--undo"}, g.cat.Text("guard.link.invalid", nil)},
		{"a link then a command", []string{"rosmarops:fix", "run"}, g.cat.Text("guard.link.invalid", nil)},
	}
	if noRecipe != "" {
		refused = append(refused, struct {
			name string
			args []string
			text string
		}{"a finding with no fix", []string{"rosmarops://fix/" + noRecipe}, g.cat.Text("guard.cli.no_recipe", map[string]string{"id": noRecipe})})
	} else {
		t.Log("every finding of the review has a fix: the no-fix case is not executed")
	}
	for _, c := range refused {
		t.Run(c.name+" does nothing", func(t *testing.T) {
			before := snapshot(t, g.root)
			out, trace := g.linkRun(t, true, c.args...)
			if !strings.Contains(out, c.text) {
				t.Errorf("no text %q:\n%s", c.text, out)
			}
			if changes := changedPaths(before, snapshot(t, g.root)); len(changes) > 0 {
				t.Errorf("a refused link wrote:\n%s", strings.Join(changes, "\n"))
			}
			checkNoWriteInTrace(t, trace)
		})
	}

	t.Run("an id from another review does nothing", func(t *testing.T) {
		// A second computer's review: its finding has a fix there, and is
		// not in this computer's last review.
		other := newGuardSandbox(t).finding.ID
		for _, f := range v.Findings {
			if f.ID == other {
				t.Skipf("the other review's finding %s is also in this one", other)
			}
		}
		before := snapshot(t, g.root)
		out, trace := g.linkRun(t, true, "rosmarops://fix/"+other)
		if want := g.cat.Text("guard.cli.no_recipe", map[string]string{"id": other}); !strings.Contains(out, want) {
			t.Errorf("no text %q:\n%s", want, out)
		}
		if changes := changedPaths(before, snapshot(t, g.root)); len(changes) > 0 {
			t.Errorf("a link from another review wrote:\n%s", strings.Join(changes, "\n"))
		}
		checkNoWriteInTrace(t, trace)
	})
}

// linkPTY opens link in a pseudo-terminal and, once the findings list asks,
// types answer.
func (g *guardSandbox) linkPTY(t *testing.T, link, answer string) string {
	t.Helper()
	master, slave, err := openPTY()
	if err != nil {
		t.Skipf("no pseudo-terminal: %v", err)
	}
	defer master.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, g.binary, link)
	cmd.Dir = g.work
	cmd.Env = append(append([]string{}, g.env...), "LANG=en_US.UTF-8")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
	if err := cmd.Start(); err != nil {
		slave.Close()
		t.Fatal(err)
	}
	slave.Close()
	var buf bytes.Buffer
	mu := make(chan struct{}, 1)
	mu <- struct{}{}
	done := make(chan struct{})
	go func() {
		b := make([]byte, 4096)
		for {
			n, err := master.Read(b)
			if n > 0 {
				<-mu
				buf.Write(b[:n])
				mu <- struct{}{}
			}
			if err != nil {
				close(done)
				return
			}
		}
	}()
	read := func() string {
		<-mu
		defer func() { mu <- struct{}{} }()
		return buf.String()
	}
	prompt := strings.TrimSpace(g.cat.Text("findings.console.prompt.accept", nil))
	deadline := time.Now().Add(time.Minute)
	for !strings.Contains(read(), prompt) {
		if time.Now().After(deadline) {
			_ = cmd.Process.Kill()
			t.Fatalf("no findings list; output:\n%s", read())
		}
		time.Sleep(20 * time.Millisecond)
	}
	if _, err := master.Write([]byte(answer)); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) {
			t.Fatalf("rosmarops %s: %v\n%s", link, err, read())
		}
	}
	select {
	case <-done:
	case <-time.After(10 * time.Second):
	}
	return read()
}
