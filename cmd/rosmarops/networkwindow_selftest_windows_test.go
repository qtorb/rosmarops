//go:build windows

package main

import (
	"bufio"
	"fmt"
	"io"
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
// diagnostic-windows.yml sets it. It walks the conversation in one window:
// each step's layout and texts, that Enter and the space bar do nothing and
// Esc closes it, each button's answer, and that the end of the input closes
// the window.
func TestNetworkWindowSelfTest(t *testing.T) {
	if os.Getenv("ROSMAROPS_NETWORK_WINDOW_SELFTEST_RUN") == "" {
		t.Skip("set ROSMAROPS_NETWORK_WINDOW_SELFTEST_RUN=1 on a Windows runner with a desktop session")
	}
	for _, lang := range []string{"es", "en"} {
		cat, err := catalog.Load(lang)
		if err != nil {
			t.Fatal(err)
		}
		t.Run(lang+" conversation", func(t *testing.T) {
			// «Scan my network», «Yes», «Yes», the scan, «Stop now».
			steps := []netStep{
				netAskScan(),
				netAskYesNo("network.confirm.own", map[string]string{"gateway": "192.168.1.1", "maker": "IGT"}),
				netAskYesNo("network.confirm.organisation", nil),
				{Key: "network.window.running", Buttons: []netButton{{ID: netAnswerStop, Key: "network.window.stop"}}, Closed: netAnswerStop},
			}
			answers := []string{netAnswerScan, netAnswerYes, netAnswerYes, netAnswerStop}
			lines := runNetworkConversation(t, cat, steps, answers, "")
			for i, want := range answers {
				if got := answerOf(lines, i+1); got != want {
					t.Errorf("step %d: answer %q, want %q", i+1, got, want)
				}
				checkStepLayout(t, cat, steps[i], i+1, lines)
			}
		})
		t.Run(lang+" not now", func(t *testing.T) {
			lines := runNetworkConversation(t, cat, []netStep{netAskScan()}, []string{netAnswerNotNow}, "")
			if got := answerOf(lines, 1); got != netAnswerNotNow {
				t.Errorf("«Not now»: %q", got)
			}
		})
		t.Run(lang+" keys", func(t *testing.T) {
			lines := runNetworkConversation(t, cat, []netStep{netAskScan()}, []string{"keys"}, "")
			found := false
			for _, l := range lines {
				if strings.HasPrefix(l, "AFTERKEYS=") {
					found = true
					if l != "AFTERKEYS=open:True answered:False" {
						t.Errorf("after Enter and the space bar: %q, want the window open with no answer", l)
					}
				}
			}
			if !found {
				t.Fatal("the keys step did not run")
			}
			if got := answerOf(lines, 1); got != netAnswerClosed {
				t.Errorf("Esc: answer %q, want closed", got)
			}
		})
		t.Run(lang+" the X", func(t *testing.T) {
			steps := []netStep{netAskScan(), netAskYesNo("network.confirm.organisation", nil)}
			lines := runNetworkConversation(t, cat, steps, []string{netAnswerScan, "x"}, "")
			if got := answerOf(lines, 2); got != netAnswerClosed {
				t.Errorf("the X on the second step: %q, want closed", got)
			}
		})
		t.Run(lang+" tell and end", func(t *testing.T) {
			// A step with «Close», then the end of the input with no answer:
			// the window closes by itself.
			steps := []netStep{netTell("network.public", nil), netTell("network.window.no_report", nil)}
			lines := runNetworkConversation(t, cat, steps, []string{netAnswerClose, "none"}, "")
			if got := answerOf(lines, 1); got != netAnswerClose {
				t.Errorf("«Close»: %q", got)
			}
			checkStepLayout(t, cat, steps[0], 1, lines)
		})
	}
}

// TestNetworkWindowScreenshots captures every step of the window, in ES at
// 100 % and in EN at 100 %, into ROSMAROPS_NETWORK_WINDOW_SHOT_DIR, for the
// pull request. The texts are the catalog's, with an invented router.
func TestNetworkWindowScreenshots(t *testing.T) {
	dir := os.Getenv("ROSMAROPS_NETWORK_WINDOW_SHOT_DIR")
	if dir == "" {
		t.Skip("set ROSMAROPS_NETWORK_WINDOW_SHOT_DIR on a Windows runner with a desktop session")
	}
	gw := map[string]string{"gateway": "192.168.1.1", "maker": "IGT"}
	steps := []struct {
		name string
		s    netStep
		a    string
	}{
		{"1-scan-ask", netAskScan(), netAnswerScan},
		{"2-confirm-own", netAskYesNo("network.confirm.own", gw), netAnswerYes},
		{"3-confirm-organisation", netAskYesNo("network.confirm.organisation", nil), netAnswerYes},
		{"4-running", netStep{Key: "network.window.running", Buttons: []netButton{{ID: netAnswerStop, Key: "network.window.stop"}}, Closed: netAnswerStop}, "wait"},
		{"5-no-report", netTell("network.window.no_report", nil), netAnswerClose},
		{"6-confirm-declined", netTell("network.confirm.declined", nil), netAnswerClose},
		{"7-public", netTell("network.public", nil), netAnswerClose},
		{"8-no-network", netTell("network.no_network", nil), netAnswerClose},
		{"9-unsupported", netTell("network.unsupported", nil), netAnswerClose},
		{"10-scan-failed", netTell("network.scan.failed", map[string]string{"error": "the scan stopped"}), netAnswerClose},
	}
	for _, lang := range []string{"es", "en"} {
		cat, err := catalog.Load(lang)
		if err != nil {
			t.Fatal(err)
		}
		// Each step alone in its window, so a close button ends the shot.
		for _, st := range steps {
			// At 100 % every step; at 150 % the main question and «is this
			// your network?», the two with the longest texts.
			scales := []string{"1"}
			if st.name == "1-scan-ask" || st.name == "2-confirm-own" {
				scales = append(scales, "1.5")
			}
			for _, scale := range scales {
				sub := t.TempDir()
				runNetworkConversation(t, cat, []netStep{st.s}, []string{st.a}, sub, scale)
				src := filepath.Join(sub, "step-1.png")
				name := "network-window-" + lang + "-" + st.name
				if scale != "1" {
					name += "-150"
				}
				b, err := os.ReadFile(src)
				if err != nil || len(b) == 0 {
					t.Errorf("%s %s at %s: no capture (%v)", lang, st.name, scale, err)
					continue
				}
				if err := os.WriteFile(filepath.Join(dir, name+".png"), b, 0o600); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
}

// runNetworkConversation runs the window on steps, answering each with
// answers (the self-test's), and sends each next step once the window
// answered the one before (or at once for 'wait' and 'none'); it then ends
// the input and returns every line the window wrote. With shotDir, each step
// is captured there as step-<n>.png.
func runNetworkConversation(t *testing.T, cat catalog.Catalog, steps []netStep, answers []string, shotDir string, scale ...string) []string {
	t.Helper()
	ps1 := filepath.Join(t.TempDir(), "networkwindow.ps1")
	if err := os.WriteFile(ps1, []byte(windowScript(networkWindowScript)), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-STA", "-File", ps1)
	cmd.Env = append(os.Environ(), "ROSMAROPS_NETWORK_WINDOW_SELFTEST=1", "ROSMAROPS_NETWORK_WINDOW_SELFTEST_ANSWERS="+strings.Join(answers, ","))
	if shotDir != "" {
		sc := "1"
		if len(scale) > 0 {
			sc = scale[0]
		}
		cmd.Env = append(cmd.Env, "ROSMAROPS_NETWORK_WINDOW_SHOT_DIR="+shotDir, "ROSMAROPS_NETWORK_WINDOW_SHOT_SCALE="+sc)
	}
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
	writeHarnessIdentity(stdin)
	cfg := networkWindowConfig{Title: "RosmarOps", Step: windowStep(cat, steps[0], 1)}
	if ico, err := filepath.Abs(filepath.Join("..", "..", "assets", "windows", "rosmarops.ico")); err == nil {
		cfg.IconFallback = ico
	}
	if _, err := io.WriteString(stdin, networkWindowEncode(cfg)+"\n"); err != nil {
		t.Fatal(err)
	}
	lineCh := make(chan string, 64)
	go func() {
		sc := bufio.NewScanner(stdout)
		for sc.Scan() {
			lineCh <- strings.TrimSpace(sc.Text())
		}
		close(lineCh)
	}()
	var lines []string
	deadline := time.After(90 * time.Second)
	next := 1 // the next step to send, 0-based index into steps
	waiting := func() bool {
		// The step shown is answered, or its answer is not a press.
		a := answers[next-1]
		return a == "wait" || a == "none" || answerOf(lines, next) != ""
	}
	ended := false
	for {
		if !ended && len(lines) > 0 && lines[0] == "SHOWN" && waiting() {
			if next < len(steps) && answerOf(lines, next) != netAnswerClosed {
				next++
				if err := writeNetworkStep(stdin, windowStep(cat, steps[next-1], next)); err != nil {
					t.Logf("send step %d: %v", next, err)
				}
			} else {
				ended = true
				_ = stdin.Close()
			}
		}
		select {
		case l, ok := <-lineCh:
			if !ok {
				_ = stdin.Close()
				_ = cmd.Wait()
				return lines
			}
			t.Logf("network window [%s]: %s", cat.Lang(), l)
			lines = append(lines, l)
		case <-time.After(1500 * time.Millisecond):
			// No line: a step that waits gives the window time to draw
			// before the next one.
		case <-deadline:
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			t.Fatalf("%s: the window did not end", cat.Lang())
			return lines
		}
	}
}

// answerOf is the window's answer to step seq, or "".
func answerOf(lines []string, seq int) string {
	prefix := strconv.Itoa(seq) + " "
	for _, l := range lines {
		if strings.HasPrefix(l, prefix) {
			return strings.TrimPrefix(l, prefix)
		}
	}
	return ""
}

// checkStepLayout checks step seq as the window drew it at 96 DPI: 480 wide,
// the question at (28, 28), the rest 12 px under it, at most 424 wide; the
// buttons 40 tall, 16 px under the text and 28 px from the bottom, the first
// 28 px from the right and each next 12 px to its left, the primary cobalt
// with white text and the others white with ink text and a 1 px border; the
// texts the catalog's; no default or cancel button and no focus.
func checkStepLayout(t *testing.T, cat catalog.Catalog, s netStep, seq int, lines []string) {
	t.Helper()
	raw := map[string]string{}
	in := false
	for _, l := range lines {
		if strings.HasPrefix(l, "STEP=") {
			in = l == fmt.Sprintf("STEP=%d", seq)
			continue
		}
		if k, v, ok := strings.Cut(l, "="); ok && in {
			raw[k] = v
		}
	}
	if raw["CLIENT"] == "" {
		t.Fatalf("step %d: no layout lines", seq)
	}
	nums := func(v string) []int {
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
	client, title, body := nums(raw["CLIENT"]), nums(raw["TITLE"]), nums(raw["BODY"])
	if client[0] != 480 {
		t.Errorf("step %d: client width %d, want 480", seq, client[0])
	}
	if title[0] != 28 || title[1] != 28 {
		t.Errorf("step %d: title at (%d, %d), want (28, 28)", seq, title[0], title[1])
	}
	textBottom := title[1] + title[3]
	if _, b := networkWindowTexts(cat.Text(s.Key, nil)); b != "" {
		if !strings.HasSuffix(raw["BODY"], ",True") {
			t.Errorf("step %d: the body is not shown", seq)
		}
		if body[0] != 28 || body[2] > 424 || body[1] != textBottom+12 {
			t.Errorf("step %d: body at (%d, %d) %d wide", seq, body[0], body[1], body[2])
		}
		textBottom = body[1] + body[3]
	}
	white, ink, muted, cobalt := "-1", "-15001064", "-11580346", "-14465352"
	if want := white + "," + ink + "," + muted; raw["COLORS"] != want {
		t.Errorf("step %d: colours %q, want %q", seq, raw["COLORS"], want)
	}
	right := 480 - 28
	for i, b := range s.Buttons {
		v := raw[fmt.Sprintf("BUTTON%d", i)]
		n := nums(v)
		if len(n) < 4 {
			t.Fatalf("step %d: button %d missing: %q", seq, i, v)
		}
		if n[3] != 40 || n[1] != textBottom+16 || n[1]+n[3] != client[1]-28 || n[0]+n[2] != right {
			t.Errorf("step %d: button %d at %v, want 40 tall, 16 under the text, 28 from the bottom, ending at %d", seq, i, n, right)
		}
		right = n[0] - 12
		colours := strings.Join(strings.Split(v, ",")[5:], ",")
		want := white + "," + ink + ",1,True"
		if b.Primary {
			want = cobalt + "," + white + ",0,True"
		}
		if colours != want {
			t.Errorf("step %d: button %d colours/text %q, want %q", seq, i, colours, want)
		}
	}
	if raw["TEXT"] != "True,True" {
		t.Errorf("step %d: texts from the catalog: %q", seq, raw["TEXT"])
	}
	if raw["KEYS"] != "accept:True cancel:True preview:True focus:True" {
		t.Errorf("step %d: keys %q", seq, raw["KEYS"])
	}
}
