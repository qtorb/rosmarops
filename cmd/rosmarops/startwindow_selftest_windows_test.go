//go:build windows

package main

import (
	"bufio"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/report"
	"github.com/qtorb/rosmarops/tests/journeys/drive/winclose"
)

// startShots are the start window's states, drawn from invented data, in
// the order the self-test shows them.
func startShots(cat catalog.Catalog) []struct {
	name string
	v    startView
} {
	now := time.Now()
	yesterday := now.Add(-24 * time.Hour)
	p := reviewProgress{agents: []string{"Claude Code", "Cursor", "Codex", "Gemini CLI"}}
	p.apply("phase repos 7 12", now.Add(-40*time.Second))
	return []struct {
		name string
		v    startView
	}{
		{"1-first-time", idleView(cat, startData{}, now, noteNone)},
		{"2-review-no-space", idleView(cat, startData{hasRun: true, lastRun: yesterday, reds: 3, score: intp(72), band: "exposed", tally: report.ProblemTally{Red: 5, Yellow: 2}}, now, noteNone)},
		{"3-review-and-space", idleView(cat, startData{hasRun: true, lastRun: yesterday, reds: 3, score: intp(72), band: "exposed", tally: report.ProblemTally{Red: 5, Yellow: 2}, space: true}, now, noteNone)},
		{"4-reviewing", checkingView(cat, p, now)},
		{"5-result-no-space", resultView(cat, startData{hasRun: true, reds: 2, score: intp(78), band: "exposed", tally: report.ProblemTally{Red: 4, Yellow: 2}}, startResult{Fixable: 3, Fixed: 1, Report: `C:\r\report.html`}, yesterday, now)},
		{"5b-result-space", resultView(cat, startData{hasRun: true, reds: 2, score: intp(78), band: "exposed", tally: report.ProblemTally{Red: 4, Yellow: 2}, space: true}, startResult{Fixable: 3, Fixed: 1, Sent: true, Report: `C:\r\report.html`}, yesterday, now)},
		{"6-cancelled", idleView(cat, startData{hasRun: true, lastRun: yesterday, reds: 3, score: intp(72), band: "exposed", tally: report.ProblemTally{Red: 5, Yellow: 2}}, now, noteCancelled)},
		{"7-cancelled-first", idleView(cat, startData{}, now, noteCancelled)},
		{"8-failed", failedView(cat)},
		{"9-result-no-findings", resultView(cat, startData{hasRun: true, reds: 0, score: intp(100), band: "contained"}, startResult{Report: `C:\r\report.html`}, yesterday, now)},
		{"10-unreadable", idleView(cat, startData{hasRun: true, lastRun: yesterday, unreadable: true}, now, noteNone)},
		{"11-long-numbers", idleView(cat, startData{hasRun: true, lastRun: now.Add(-128 * 24 * time.Hour), reds: 1073, score: intp(9), band: "exposed", tally: report.ProblemTally{Red: 2193, Yellow: 2}}, now, noteNone)},
	}
}

// runStartScript runs the real start window with views shown one after the
// other, under its self-test hook, and returns what it wrote. shotDir, when
// set, receives a picture of each view.
func runStartScript(t *testing.T, views []startView, answers []string, shotDir string) []string {
	t.Helper()
	ps := os.Getenv("SystemRoot") + `\System32\WindowsPowerShell\v1.0\powershell.exe`
	cmd := exec.Command(ps, windowCmdArgs()...)
	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, startShotDirEnv+"=") { // only where asked for
			env = append(env, kv)
		}
	}
	cmd.Env = append(env, startSelfTestEnv+"=1", startSelfTestAnswersEnv+"="+strings.Join(answers, ","))
	if shotDir != "" {
		cmd.Env = append(cmd.Env, startShotDirEnv+"="+shotDir)
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if err := writeWindow(stdin, startWindowScript); err != nil {
		t.Fatal(err)
	}
	icon, _ := filepath.Abs(filepath.Join("..", "..", "assets", "windows", "rosmarops.ico"))
	fmt.Fprintln(stdin, encodeLine(startWindowConfig{Title: "RosmarOps", IconFallback: icon, View: views[0]}))
	lineCh := make(chan string, 256)
	go func() {
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			lineCh <- sc.Text()
		}
		close(lineCh)
	}()
	var lines []string
	sent := 1
	deadline := time.After(180 * time.Second)
	views1 := func() int {
		n := 0
		for _, l := range lines {
			if strings.HasPrefix(l, "VIEW=") {
				n++
			}
		}
		return n
	}
	for {
		select {
		case l, ok := <-lineCh:
			if !ok {
				_ = cmd.Wait()
				return lines
			}
			t.Logf("start window: %s", l)
			lines = append(lines, l)
		case <-time.After(1200 * time.Millisecond):
			if views1() < sent {
				continue
			}
			if sent < len(views) {
				fmt.Fprintln(stdin, "view "+encodeLine(views[sent]))
				sent++
			} else {
				_ = stdin.Close()
			}
		case <-deadline:
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			t.Fatal("the start window did not end")
		}
	}
}

// startLayoutOf is view seq's layout lines.
func startLayoutOf(lines []string, seq int) map[string]string {
	raw := map[string]string{}
	in := false
	for _, l := range lines {
		if strings.HasPrefix(l, "VIEW=") {
			in = l == fmt.Sprintf("VIEW=%d", seq)
			continue
		}
		if k, v, ok := strings.Cut(l, "="); ok && in {
			raw[k] = v
		}
	}
	return raw
}

func startNums(v string) []int {
	var out []int
	for _, p := range strings.Split(v, ",") {
		n, err := strconv.Atoi(p)
		if err != nil {
			break
		}
		out = append(out, n)
	}
	return out
}

// TestStartWindowSelfTest runs the real start window on windows-latest and
// checks each state as it drew it at 96 DPI: 480 wide and at least 248
// tall, the title at (28, 28), the bar 424 x 6 16 under the title, the
// primary button 424 x 40 and the secondary ones 206 x 40 (424 for one), 28
// from the bottom and 12 apart; no button with the focus, no default or
// cancel button, «Minimize» on, not on top once shown. Gated on
// ROSMAROPS_START_WINDOW_SELFTEST_RUN, which diagnostic-windows.yml sets.
func TestStartWindowSelfTest(t *testing.T) {
	if os.Getenv("ROSMAROPS_START_WINDOW_SELFTEST_RUN") == "" {
		t.Skip("set ROSMAROPS_START_WINDOW_SELFTEST_RUN=1 on a Windows runner with a desktop session")
	}
	for _, lang := range []string{"es", "en"} {
		cat, err := catalog.Load(lang)
		if err != nil {
			t.Fatal(err)
		}
		shots := startShots(cat)
		var views []startView
		for _, s := range shots {
			views = append(views, s.v)
		}
		dir := ""
		if base := os.Getenv(startShotDirEnv); base != "" {
			dir = filepath.Join(base, lang)
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		lines := runStartScript(t, views, nil, dir)
		for i, s := range shots {
			shot := i
			raw := startLayoutOf(lines, i+1)
			if raw["CLIENT"] == "" {
				t.Fatalf("%s %s: no layout", lang, s.name)
			}
			client := startNums(raw["CLIENT"])
			if client[0] != 480 || client[1] < 248 {
				t.Errorf("%s %s: client %v", lang, s.name, client)
			}
			title := startNums(raw["TITLE"])
			if title[0] != 28 || title[1] != 28 || title[2] > 424 || !strings.HasSuffix(raw["TITLE"], ",True") {
				t.Errorf("%s %s: title %q", lang, s.name, raw["TITLE"])
			}
			bar := strings.Split(raw["BAR"], ",")
			if s.v.Bar >= 0 {
				b := startNums(raw["BAR"])
				if b[0] != 28 || b[1] != title[1]+title[3]+16 || b[2] != 424 || b[3] != 6 || bar[4] != "True" || bar[5] != strconv.Itoa(s.v.Bar) {
					t.Errorf("%s %s: bar %q", lang, s.name, raw["BAR"])
				}
			} else if bar[4] != "False" {
				t.Errorf("%s %s: a bar where there is none", lang, s.name)
			}
			// The secondary buttons go two to a row, the last one alone
			// across the whole width; the last row sits 28 from the bottom.
			rows := (len(s.v.Secondary) + 1) / 2
			rowS := client[1] - 28 - 40
			firstRow := rowS - (rows-1)*(40+12)
			i := 0
			if s.v.Primary != nil {
				n := startNums(raw["BUTTON0"])
				want := []int{28, rowS, 424, 40}
				if rows > 0 {
					want[1] = firstRow - 12 - 40
				}
				if !reflect.DeepEqual(n[:4], want) {
					t.Errorf("%s %s: primary at %v, want %v", lang, s.name, n, want)
				}
				i++
			}
			for j, b := range s.v.Secondary {
				n := startNums(raw[fmt.Sprintf("BUTTON%d", i+j)])
				want := []int{28 + (j%2)*218, firstRow + (j/2)*(40+12), 206, 40}
				if j == len(s.v.Secondary)-1 && j%2 == 0 {
					want[2] = 424
				}
				if !reflect.DeepEqual(n[:4], want) {
					t.Errorf("%s %s: secondary %d at %v, want %v", lang, s.name, j, n, want)
				}
				if f := strings.Split(raw[fmt.Sprintf("BUTTON%d", i+j)], ","); f[4] != startPSBool(b.Enabled) || f[6] != b.ID {
					t.Errorf("%s %s: secondary %d %q, want enabled %v id %s", lang, s.name, j, f, b.Enabled, b.ID)
				}
			}
			// The window's accessible name is the state's title, and each
			// state after the first was announced once, by UI Automation.
			// Every view here is a different state.
			wantAcc := fmt.Sprintf("True,%d,uia", shot)
			if shot == 0 {
				wantAcc = "True,0,none"
			}
			if raw["ACCESSIBLE"] != wantAcc {
				t.Errorf("%s %s: accessible %q, want %q", lang, s.name, raw["ACCESSIBLE"], wantAcc)
			}
			if raw["KEYS"] != "accept:True cancel:True preview:True focus:True minimize:True maximize:False topmost:False" {
				t.Errorf("%s %s: keys %q", lang, s.name, raw["KEYS"])
			}
		}
		if dir != "" {
			for i, s := range shots {
				_ = os.Rename(filepath.Join(dir, fmt.Sprintf("view-%d.png", i+1)), filepath.Join(dir, s.name+".png"))
			}
		}
	}
}

// TestStartWindowPresses checks that each button answers with its id, that
// Enter and the space bar press nothing before Tab, and that the X answers
// «closed».
func TestStartWindowPresses(t *testing.T) {
	if os.Getenv("ROSMAROPS_START_WINDOW_SELFTEST_RUN") == "" {
		t.Skip("set ROSMAROPS_START_WINDOW_SELFTEST_RUN=1 on a Windows runner with a desktop session")
	}
	cat, err := catalog.Load("es")
	if err != nil {
		t.Fatal(err)
	}
	v := idleView(cat, startData{hasRun: true, lastRun: time.Now(), reds: 1, band: "exposed", tally: report.ProblemTally{Red: 2, Yellow: 2}}, time.Now(), noteNone)
	lines := runStartScript(t, []startView{v, v, v, v, v}, []string{"keys", startBtnCheck, startBtnFindings, startBtnConnect, "x"}, "")
	var got []string
	for _, l := range lines {
		if strings.HasPrefix(l, "press ") || l == "closed" || strings.HasPrefix(l, "AFTERKEYS=") {
			got = append(got, l)
		}
	}
	want := []string{"AFTERKEYS=open:True", "press check", "press findings", "press connect", "closed"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("answers %q, want %q", got, want)
	}
	// The same view shown again is the same state: it is not announced.
	for seq := 1; seq <= 5; seq++ {
		if a := startLayoutOf(lines, seq)["ACCESSIBLE"]; a != "True,0,none" {
			t.Errorf("view %d: accessible %q, want no announcement", seq, a)
		}
	}
	// A review's progress is the same state: announced once when it starts,
	// not at each step.
	now := time.Now()
	p := reviewProgress{agents: []string{"Claude Code"}}
	steps := []startView{v}
	for _, l := range []string{"phase detecting", "phase repos 1 12", "phase repos 2 12", "phase repos 9 12"} {
		p.apply(l, now)
		steps = append(steps, checkingView(cat, p, now))
	}
	lines = runStartScript(t, steps, []string{"none", "none", "none", "none", "x"}, "")
	for seq := 2; seq <= len(steps); seq++ {
		if a := startLayoutOf(lines, seq)["ACCESSIBLE"]; a != "True,1,uia" {
			t.Errorf("progress view %d: accessible %q, want one announcement", seq, a)
		}
	}
}

// startExe builds rosmarops.exe for the start window's tests: a development
// build, which passes the window its self-test hooks.
func startExe(t *testing.T) string {
	t.Helper()
	exe := filepath.Join(t.TempDir(), "rosmarops.exe")
	if out, err := exec.Command("go", "build", "-o", exe, ".").CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	return exe
}

// startHome is an empty home for the program, and the environment that
// points it there.
func startHome(t *testing.T) (string, []string) {
	t.Helper()
	home := t.TempDir()
	env := []string{}
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		switch strings.ToUpper(name) {
		case "USERPROFILE", "HOME", "LOCALAPPDATA", "APPDATA", startShotDirEnv:
			continue
		}
		env = append(env, kv)
	}
	for _, d := range []string{"AppData/Local", "AppData/Roaming"} {
		if err := os.MkdirAll(filepath.Join(home, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	env = append(env, "USERPROFILE="+home, "HOME="+home,
		"LOCALAPPDATA="+filepath.Join(home, "AppData", "Local"), "APPDATA="+filepath.Join(home, "AppData", "Roaming"))
	return home, env
}

// psBool is how PowerShell writes a boolean.
func startPSBool(b bool) string {
	if b {
		return "True"
	}
	return "False"
}

// startFilesUnder lists what is under home, leaving out AppData\Local\Microsoft:
// Windows itself keeps its icon and shell caches there for any program that
// shows a window, PowerShell's included. RosmarOps writes only under
// .rosmarops and its reports folder, which this list would show.
func startFilesUnder(t *testing.T, dir string) []string {
	t.Helper()
	skip := filepath.Join(dir, "AppData", "Local", "Microsoft")
	var out []string
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || p == dir {
			return nil
		}
		if p == skip {
			return filepath.SkipDir
		}
		out = append(out, p)
		return nil
	})
	return out
}

func startWaitExit(t *testing.T, cmd *exec.Cmd, limit time.Duration) int {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if ee, ok := err.(*exec.ExitError); ok {
			return ee.ExitCode()
		}
		if err != nil {
			t.Fatal(err)
		}
		return 0
	case <-time.After(limit):
		_ = cmd.Process.Kill()
		t.Fatalf("%v did not end", cmd.Args)
		return -1
	}
}

// TestStartWindowExe opens the real program as a person does: with no
// arguments and through rosmarops://run, each time closed with its X; it
// starts no review and writes nothing. rosmarops://run with anything after
// it opens no window. A second opening brings the open window forward and
// ends, so only one is open. Gated on ROSMAROPS_START_WINDOW_SELFTEST_RUN.
func TestStartWindowExe(t *testing.T) {
	if os.Getenv("ROSMAROPS_START_WINDOW_SELFTEST_RUN") == "" {
		t.Skip("set ROSMAROPS_START_WINDOW_SELFTEST_RUN=1 on a Windows runner with a desktop session")
	}
	exe := startExe(t)
	for _, args := range [][]string{nil, {"rosmarops://run"}} {
		home, env := startHome(t)
		cmd := exec.Command(exe, args...)
		cmd.Env = append(env, startSelfTestEnv+"=1", startSelfTestAnswersEnv+"=x")
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		if code := startWaitExit(t, cmd, 90*time.Second); code != 0 {
			t.Errorf("%q: exit %d", args, code)
		}
		if got := startFilesUnder(t, home); len(got) != 3 { // AppData, Local and Roaming, made above
			t.Errorf("%q wrote %q", args, got)
		}
	}
	for _, link := range []string{"rosmarops://run/", "rosmarops://run?x=1", "rosmarops://run/0123456789abcdef"} {
		home, env := startHome(t)
		cmd := exec.Command(exe, link)
		cmd.Env = env
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		startWaitExit(t, cmd, 30*time.Second)
		if got := startFilesUnder(t, home); len(got) != 3 {
			t.Errorf("%q wrote %q", link, got)
		}
	}
	t.Run("one window", func(t *testing.T) {
		_, env := startHome(t)
		first := exec.Command(exe)
		first.Env = append(env, startSelfTestEnv+"=1", startSelfTestAnswersEnv+"=none")
		if err := first.Start(); err != nil {
			t.Fatal(err)
		}
		var labels []string
		for _, lang := range catalog.Langs() {
			if cat, err := catalog.Load(lang); err == nil {
				labels = append(labels, cat.Text("start.check", nil))
			}
		}
		label := ""
		for i := 0; i < 120 && label == ""; i++ {
			for _, l := range labels {
				if len(winclose.Find(l)) > 0 {
					label = l
				}
			}
			if label == "" {
				time.Sleep(500 * time.Millisecond)
			}
		}
		if label == "" {
			_ = first.Process.Kill()
			t.Fatal("the start window did not show")
		}
		second := exec.Command(exe)
		second.Env = env
		if err := second.Start(); err != nil {
			t.Fatal(err)
		}
		if code := startWaitExit(t, second, 30*time.Second); code != 0 {
			t.Errorf("the second opening: exit %d", code)
		}
		time.Sleep(2 * time.Second)
		if n := len(winclose.Find(label)); n != 1 {
			t.Errorf("%d start windows open, want 1", n)
		}
		stop := make(chan struct{})
		go winclose.Watch(label, stop, nil)
		if code := startWaitExit(t, first, 30*time.Second); code != 0 {
			t.Errorf("closed from outside: exit %d", code)
		}
		close(stop)
	})
}

// TestStartWindowUnavailable: when the start window cannot show, here with
// PowerShell missing, RosmarOps shows the message of start.unavailable with
// Windows' own message box, ends with 1, reviews nothing and writes nothing.
// The real exe then shows that message box with no PowerShell at all.
func TestStartWindowUnavailable(t *testing.T) {
	home, env := startHome(t)
	for _, kv := range env {
		if name, val, ok := strings.Cut(kv, "="); ok {
			switch strings.ToUpper(name) {
			case "USERPROFILE", "HOME", "LOCALAPPDATA", "APPDATA":
				t.Setenv(name, val)
			}
		}
	}
	prevPS, prevBox, prevLog := startPowerShell, startUnavailable, slog.Default()
	t.Cleanup(func() { startPowerShell, startUnavailable = prevPS, prevBox; slog.SetDefault(prevLog) })
	startPowerShell = func() string { return filepath.Join(home, "no-powershell.exe") }
	var said []string
	startUnavailable = func(text string) { said = append(said, text) }
	before := startFilesUnder(t, home)
	if code := runStartWindow(); code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
	cat, err := catalog.Load(systemLang())
	if err != nil {
		cat, _ = catalog.Load(catalog.DefaultLang)
	}
	if want := cat.Text("start.unavailable", nil); len(said) != 1 || said[0] != want {
		t.Errorf("message %q, want %q", said, want)
	}
	if after := startFilesUnder(t, home); !reflect.DeepEqual(before, after) {
		t.Errorf("wrote %q", after)
	}

	if os.Getenv("ROSMAROPS_START_WINDOW_SELFTEST_RUN") == "" {
		return
	}
	exe := startExe(t)
	home2, env2 := startHome(t)
	cmd := exec.Command(exe)
	cmd.Env = append(env2, startNoPowerShellEnv+"=1")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	var labels []string
	for _, lang := range catalog.Langs() {
		if c, err := catalog.Load(lang); err == nil {
			labels = append(labels, c.Text("start.unavailable", nil))
		}
	}
	found := ""
	for i := 0; i < 120 && found == ""; i++ {
		for _, l := range labels {
			if len(winclose.Find(l)) > 0 {
				found = l
			}
		}
		if found == "" {
			time.Sleep(500 * time.Millisecond)
		}
	}
	if found == "" {
		_ = cmd.Process.Kill()
		t.Fatal("no message box with start.unavailable")
	}
	stop := make(chan struct{})
	go winclose.Watch(found, stop, nil)
	if code := startWaitExit(t, cmd, 30*time.Second); code != 1 {
		t.Errorf("the exe: exit %d, want 1", code)
	}
	close(stop)
	if got := startFilesUnder(t, home2); len(got) != 3 {
		t.Errorf("the exe wrote %q", got)
	}
}
