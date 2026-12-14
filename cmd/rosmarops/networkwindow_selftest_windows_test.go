//go:build windows

package main

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/qtorb/rosmarops/internal/catalog"
)

// TestNetworkWindowSelfTest runs the real «Scan my network» window on
// windows-latest. It is gated on ROSMAROPS_NETWORK_WINDOW_SELFTEST_RUN so the
// normal `go test ./...` never opens a GUI; the network-window job in
// diagnostic-windows.yml sets it. It checks the layout and texts, that Enter
// and the space bar do nothing and Esc answers «Not now», and each button.
func TestNetworkWindowSelfTest(t *testing.T) {
	if os.Getenv("ROSMAROPS_NETWORK_WINDOW_SELFTEST_RUN") == "" {
		t.Skip("set ROSMAROPS_NETWORK_WINDOW_SELFTEST_RUN=1 on a Windows runner with a desktop session")
	}
	for _, lang := range []string{"es", "en"} {
		t.Run(lang+" layout", func(t *testing.T) { testNetworkLayout(t, lang) })
		t.Run(lang+" keys", func(t *testing.T) {
			lines := runNetworkWindow(t, lang, "keys", "")
			found := false
			for _, l := range lines {
				if strings.HasPrefix(l, "AFTERKEYS=") {
					found = true
					if l != "AFTERKEYS=open:True result:" {
						t.Errorf("after Enter and the space bar: %q, want the window open with no answer", l)
					}
				}
				if l == "scan" {
					t.Error("a key started the scan")
				}
			}
			if !found {
				t.Fatal("the keys step did not run")
			}
			if lastLine(lines) != "notnow" {
				t.Errorf("Esc: last line %q, want notnow", lastLine(lines))
			}
		})
		t.Run(lang+" scan", func(t *testing.T) {
			if got := lastLine(runNetworkWindow(t, lang, "scan", "")); got != "scan" {
				t.Errorf("«Scan my network»: last line %q, want scan", got)
			}
		})
		t.Run(lang+" not now", func(t *testing.T) {
			if got := lastLine(runNetworkWindow(t, lang, "notnow", "")); got != "notnow" {
				t.Errorf("«Not now»: last line %q, want notnow", got)
			}
		})
	}
}

// TestNetworkWindowScreenshots captures the window in ES and EN at 100 % and
// 150 % into ROSMAROPS_NETWORK_WINDOW_SHOT_DIR, for the pull request.
func TestNetworkWindowScreenshots(t *testing.T) {
	dir := os.Getenv("ROSMAROPS_NETWORK_WINDOW_SHOT_DIR")
	if dir == "" {
		t.Skip("set ROSMAROPS_NETWORK_WINDOW_SHOT_DIR on a Windows runner with a desktop session")
	}
	for _, lang := range []string{"es", "en"} {
		for _, scale := range []string{"1", "1.5"} {
			png := filepath.Join(dir, "network-window-"+lang+"-"+strings.ReplaceAll(scale, ".", "")+".png")
			runNetworkWindow(t, lang, "", "ROSMAROPS_NETWORK_WINDOW_SHOT="+png, "ROSMAROPS_NETWORK_WINDOW_SHOT_SCALE="+scale)
			if fi, err := os.Stat(png); err != nil || fi.Size() == 0 {
				t.Errorf("%s: no capture (%v)", png, err)
			}
		}
	}
}

// runNetworkWindow runs the script with the given self-test answer (or, with
// extra environment, a capture) and returns every line it wrote.
func runNetworkWindow(t *testing.T, lang, answer string, env ...string) []string {
	t.Helper()
	cat, err := catalog.Load(lang)
	if err != nil {
		t.Fatal(err)
	}
	cfg := networkWindowConfigFrom(cat)
	cfg.Icon = ""
	if ico, err := filepath.Abs(filepath.Join("..", "..", "assets", "windows", "rosmarops.ico")); err == nil {
		cfg.IconFallback = ico
	}
	ps1 := filepath.Join(t.TempDir(), "networkwindow.ps1")
	if err := os.WriteFile(ps1, []byte(networkWindowScript), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-STA", "-File", ps1)
	cmd.Env = os.Environ()
	if len(env) == 0 {
		cmd.Env = append(cmd.Env, "ROSMAROPS_NETWORK_WINDOW_SELFTEST=1", "ROSMAROPS_NETWORK_WINDOW_SELFTEST_ANSWER="+answer)
	}
	cmd.Env = append(cmd.Env, env...)
	cmd.Stderr = os.Stderr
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
	if _, err := stdin.Write([]byte(networkWindowInput(cfg) + "\n")); err != nil {
		t.Fatal(err)
	}
	var lines []string
	done := make(chan struct{})
	go func() {
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			l := strings.TrimSpace(sc.Text())
			t.Logf("network window [%s %s]: %s", lang, answer, l)
			lines = append(lines, l)
		}
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(60 * time.Second):
		_ = cmd.Process.Kill()
		<-done
		t.Fatalf("%s %s: the window did not end", lang, answer)
	}
	_ = stdin.Close()
	_ = cmd.Wait()
	return lines
}

// At 96 DPI: 480 wide, the question at (28, 28), the body 12 px under it,
// both at most 424 wide; the buttons 40 tall, 16 px under the body and 28 px
// from the bottom, «Scan my network» 28 px from the right and «Not now» 12 px
// to its left; the texts are the catalog's; no default or cancel button and
// no focus; closed with no answer, it is «Not now».
func testNetworkLayout(t *testing.T, lang string) {
	lines := runNetworkWindow(t, lang, "", "ROSMAROPS_NETWORK_WINDOW_SELFTEST=1")
	if len(lines) == 0 || lines[0] != "SHOWN" {
		t.Fatalf("first line %q, want SHOWN", strings.Join(lines, " | "))
	}
	if lastLine(lines) != "notnow" {
		t.Errorf("closed without an answer: last line %q, want notnow", lastLine(lines))
	}
	r, raw := layoutOf(t, lines, "")
	if raw["CLIENT"] == "" {
		t.Fatal("no layout lines")
	}
	cw, _ := strconv.Atoi(strings.Split(raw["CLIENT"], ",")[0])
	ch, _ := strconv.Atoi(strings.Split(raw["CLIENT"], ",")[1])
	if cw != 480 {
		t.Errorf("client width %d, want 480", cw)
	}
	if r["TITLE"].l != 28 || r["TITLE"].t != 28 {
		t.Errorf("title at (%d, %d), want (28, 28)", r["TITLE"].l, r["TITLE"].t)
	}
	if b := r["BODY"]; b.l != 28 || b.w > 424 || b.t != r["TITLE"].bottom()+12 {
		t.Errorf("body at (%d, %d) %d wide, want x 28, at most 424 wide, 12 px under the title", b.l, b.t, b.w)
	}
	scan, notnow := r["SCAN"], r["NOTNOW"]
	if scan.h != 40 || notnow.h != 40 || scan.t != r["BODY"].bottom()+16 || scan.bottom() != ch-28 || notnow.t != scan.t {
		t.Errorf("buttons at y %d/%d, %d/%d tall (bottom %d of %d), want 40 tall, 16 under the body and 28 from the bottom", scan.t, notnow.t, scan.h, notnow.h, scan.bottom(), ch)
	}
	if scan.right() != 480-28 || notnow.right() != scan.l-12 {
		t.Errorf("buttons end at %d and %d, want 452 and 12 px left of the scan button (%d)", scan.right(), notnow.right(), scan.l-12)
	}
	if raw["TEXT"] != "True,True,True,True" {
		t.Errorf("texts from the catalog: %q", raw["TEXT"])
	}
	if raw["KEYS"] != "accept:True cancel:True preview:True focus:True" {
		t.Errorf("keys %q", raw["KEYS"])
	}
	white, ink, muted, cobalt := "-1", "-15001064", "-11580346", "-14465352"
	if want := strings.Join([]string{white, ink, muted, cobalt, white, white, ink, "1"}, ","); raw["COLORS"] != want {
		t.Errorf("colours %q, want %q", raw["COLORS"], want)
	}
}
