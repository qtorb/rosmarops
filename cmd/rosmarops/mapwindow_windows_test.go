//go:build windows

package main

import (
	"bufio"
	"encoding/base64"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/guard"
	"github.com/qtorb/rosmarops/internal/report"
	"github.com/qtorb/rosmarops/internal/rules"
)

// mapSample is the findings window of a real review (testdata/mapreview,
// written by the report package's sample review) in lang: its cards, its
// map placed by the same code as the report, and «Fix it» offered on every
// finding the map marks as fixable, on a settings file in a temporary home.
func mapSample(t *testing.T, lang string) (dismissWindowConfig, *mapWindowSession) {
	t.Helper()
	cat, err := catalog.Load(lang)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join("testdata", "mapreview")
	v, err := report.ReadV2(dir, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := v.LoadMapGraph(dir); err != nil {
		t.Fatal(err)
	}
	wm := report.BuildWindowMap(v, cat, "/h", nil, windowMapWidth)
	if !wm.Available || len(wm.Lines) == 0 {
		t.Fatalf("the sample review has no map: %+v", wm.Unavailable)
	}
	home := t.TempDir()
	path := filepath.Join(home, ".claude", "settings.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	o := &fixOffer{cat: cat, now: time.Now, plans: map[string]guard.Plan{}}
	for id, f := range wm.Findings {
		if f.Fixable {
			o.plans[id] = guard.Plan{
				FindingID: id, Recipe: rules.ActionBlockReadsOutside, Agent: "Claude Code", Home: home, Path: path,
				Change: guard.Change{Key: "permissions.blockReadsOutsideWorkingDirectories", Value: true},
			}
		}
	}
	if len(o.plans) == 0 {
		t.Fatal("no fixable finding in the sample review: the blue dot is not tested")
	}
	restore := offerFixInWindow(o)
	defer restore()
	cfg, m := withMap(dismissWindowConfigFrom(cat, report.FindingCards(v, cat, "/h")), func() report.WindowMap { return wm }, true)
	ico, _ := filepath.Abs(filepath.Join("..", "..", "assets", "windows", "rosmarops.ico"))
	cfg.Icon = ""
	cfg.IconFallback = ico
	cfg.IntroSeen = true
	return cfg, &mapWindowSession{fix: o, m: m}
}

// runMapWindow runs the map window with env added, answers its requests
// through s as the program does, and hands every other line to onLine. It
// returns when the window closes, or fails after limit.
func runMapWindow(t *testing.T, env []string, cfg dismissWindowConfig, s *mapWindowSession, limit time.Duration, onLine func(string)) {
	t.Helper()
	ps1 := filepath.Join(t.TempDir(), "mapwindow.ps1")
	if err := os.WriteFile(ps1, []byte(mapWindowScript), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-STA", "-File", ps1)
	cmd.Env = append(os.Environ(), env...)
	cmd.Stderr = os.Stderr
	stdin, _ := cmd.StdinPipe()
	stdout, _ := cmd.StdoutPipe()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if _, err := io.WriteString(stdin, dismissWindowInput(cfg)+"\n"); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		sc := bufio.NewScanner(stdout)
		sc.Buffer(make([]byte, 1<<20), 1<<20)
		for sc.Scan() {
			l := strings.TrimSpace(sc.Text())
			if ans, ok := s.handle(l); ok {
				_, _ = io.WriteString(stdin, ans+"\n")
				continue
			}
			onLine(l)
		}
	}()
	select {
	case <-done:
	case <-time.After(limit):
		_ = cmd.Process.Kill()
		<-done
		t.Errorf("the map window did not close in %s", limit)
	}
	_ = stdin.Close()
	_ = cmd.Wait()
}

// msaaReaderScript reads, from another process and through MSAA (oleacc),
// the accessible children of the window handle in ROSMAROPS_MSAA_HWND: how
// many, and the name and state of the one in ROSMAROPS_MSAA_CHILD (1-based),
// as a screen reader sees them. The C# is the test's reader only; the
// window does not use it.
const msaaReaderScript = `$ErrorActionPreference = 'Stop'
Add-Type -ReferencedAssemblies Accessibility -TypeDefinition @'
using System;
using System.Runtime.InteropServices;
using Accessibility;
public static class ROMsaaRead {
  [DllImport("oleacc.dll")] static extern int AccessibleObjectFromWindow(IntPtr hwnd, uint id, ref Guid iid, [MarshalAs(UnmanagedType.IUnknown)] out object acc);
  public static string Read(IntPtr hwnd, int child) {
    Guid iid = new Guid("618736E0-3C3D-11CF-810C-00AA00389B71");
    object o;
    int hr = AccessibleObjectFromWindow(hwnd, 0xFFFFFFFC, ref iid, out o);
    if (hr != 0) return "MSAAERR=hr" + hr;
    IAccessible a = (IAccessible)o;
    return "MSAACOUNT=" + a.accChildCount + "\nMSAANAME64=" + Convert.ToBase64String(System.Text.Encoding.UTF8.GetBytes(a.get_accName(child) + "")) + "\nMSAASTATE=" + Convert.ToInt32(a.get_accState(child)) + "\nMSAAROLE=" + Convert.ToInt32(a.get_accRole(child));
  }
}
'@
[ROMsaaRead]::Read([IntPtr][long]$env:ROSMAROPS_MSAA_HWND, [int]$env:ROSMAROPS_MSAA_CHILD)
`

// readMSAA runs msaaReaderScript on hwnd for child (1-based).
func readMSAA(t *testing.T, hwnd string, child int) map[string]string {
	t.Helper()
	ps1 := filepath.Join(t.TempDir(), "msaa.ps1")
	if err := os.WriteFile(ps1, []byte(msaaReaderScript), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-File", ps1)
	cmd.Env = append(os.Environ(), "ROSMAROPS_MSAA_HWND="+hwnd, "ROSMAROPS_MSAA_CHILD="+strconv.Itoa(child))
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Errorf("MSAA reader: %v\n%s", err, out)
	}
	kv := map[string]string{}
	for _, l := range strings.Split(string(out), "\n") {
		if k, v, ok := strings.Cut(strings.TrimSpace(l), "="); ok {
			kv[k] = v
		}
	}
	return kv
}

// TestMapWindowSelfTest opens the map window on a Windows desktop and checks
// its size and chrome (section 1.1 of the window's specification), that the
// map fits its hole without a horizontal scroll bar, the keyboard inside the
// map (arrows, Home, End, Enter, Esc) and the Tab order out of it, «How to
// read the map» keeping the focus until it is closed, and, from another
// process through MSAA, the map's accessible children with the chosen line
// marked as selected. Gated on ROSMAROPS_FINDINGS_WINDOW_SELFTEST_RUN.
func TestMapWindowSelfTest(t *testing.T) {
	if os.Getenv("ROSMAROPS_FINDINGS_WINDOW_SELFTEST_RUN") == "" {
		t.Skip("set ROSMAROPS_FINDINGS_WINDOW_SELFTEST_RUN=1 on a Windows runner with a desktop session")
	}
	cfg, s := mapSample(t, "es")
	kv := map[string]string{}
	runMapWindow(t, []string{"ROSMAROPS_FINDINGS_WINDOW_SELFTEST=1"}, cfg, s, 90*time.Second, func(l string) {
		t.Logf("window: %s", l)
		for _, tok := range strings.Fields(l) {
			k, v, ok := strings.Cut(tok, "=")
			if !ok {
				continue
			}
			kv[k] = v
			if k == "MSAA_READY" {
				child, _ := strconv.Atoi(kv["SELINDEX"])
				for mk, mv := range readMSAA(t, v, child+1) {
					kv[mk] = mv
				}
			}
		}
	})
	if e, ok := kv["SELFTESTERR"]; ok {
		t.Fatalf("the window's self-test raised an error: %s", e)
	}
	if _, ok := kv["CLIENT"]; !ok {
		t.Fatalf("the window printed no geometry: %v", kv)
	}
	pair := func(k string) (float64, float64) {
		a, b, _ := strings.Cut(kv[k], ",")
		x, _ := strconv.ParseFloat(a, 64)
		y, _ := strconv.ParseFloat(b, 64)
		return x, y
	}
	f, _ := strconv.ParseFloat(kv["SCALE"], 64)
	if f <= 0 {
		t.Fatalf("SCALE = %q", kv["SCALE"])
	}
	// Section 1.1: 1200 x 760 points, or the working area less 64, never
	// below the minimum of 760 x 560 (itself cut to the working area).
	waW, waH := pair("WA")
	waW, waH = waW/f, waH/f
	minW, minH := math.Min(760, waW), math.Min(560, waH)
	iniW := math.Max(minW, math.Min(1200, waW-64))
	iniH := math.Max(minH, math.Min(760, waH-64))
	cw, ch := pair("CLIENT")
	if math.Abs(cw-iniW*f) > 1 || math.Abs(ch-iniH*f) > 1 {
		t.Errorf("CLIENT = %s, want %.0f,%.0f (working area %s)", kv["CLIENT"], iniW*f, iniH*f, kv["WA"])
	}
	mw, mh := pair("MINCLIENT")
	if math.Abs(mw-minW*f) > 1 || math.Abs(mh-minH*f) > 1 {
		t.Errorf("MINCLIENT = %s, want %.0f,%.0f", kv["MINCLIENT"], minW*f, minH*f)
	}
	if kv["BORDER"] != "Sizable" || kv["MAX"] != "True" || kv["MIN"] != "True" || kv["TOP"] != "True" {
		t.Errorf("chrome: BORDER=%s MAX=%s MIN=%s TOP=%s, want Sizable True True True", kv["BORDER"], kv["MAX"], kv["MIN"], kv["TOP"])
	}
	if kv["HSCROLL"] != "False" {
		t.Errorf("the map's hole has a horizontal scroll bar (HOLE=%s CANVAS=%s)", kv["HOLE"], kv["CANVAS"])
	}
	if kv["ENCOK"] != "True" {
		t.Error("non-ASCII text did not survive the trip to the window")
	}
	if kv["CARDS"] != strconv.Itoa(len(cfg.Cards)) || kv["LINES"] != strconv.Itoa(len(cfg.Map.Lines)) {
		t.Errorf("CARDS=%s LINES=%s, want %d %d", kv["CARDS"], kv["LINES"], len(cfg.Cards), len(cfg.Map.Lines))
	}
	if kv["FIXABLE"] != "True" {
		t.Error("the fixable count is not shown with fixable findings on the map")
	}
	// The keyboard: the map starts on a line with the blue dot; Right moves
	// on; End and Home go to the last and the first element; Enter chooses;
	// Esc clears the choice without closing the window.
	if kv["DOT"] != "True" {
		t.Errorf("the map's keyboard does not start on a line with the blue dot: %s", kv["KEYSTART"])
	}
	if kv["KEYEND"] != kv["LAST"] || kv["KEYHOME"] != "0" || kv["KEYRIGHT"] == "" {
		t.Errorf("keys: RIGHT=%s END=%s (last %s) HOME=%s", kv["KEYRIGHT"], kv["KEYEND"], kv["LAST"], kv["KEYHOME"])
	}
	if kv["SELECTED"] == "" || kv["FOCUSMAP"] != "True" {
		t.Errorf("Enter did not choose the line: SELECTED=%s FOCUSMAP=%s", kv["SELECTED"], kv["FOCUSMAP"])
	}
	if kv["ESCSEL"] != "True" || kv["OPEN"] != "True" {
		t.Errorf("Esc: choice cleared %s, window open %s", kv["ESCSEL"], kv["OPEN"])
	}
	if kv["TAB1"] != "reopen" {
		t.Errorf("Tab from the map goes to %s, want the legend's link", kv["TAB1"])
	}
	if kv["INTRO"] != "True" || kv["INTROFOCUS"] != "True" || kv["INTROTRAP"] != "True" || kv["CANCEL"] != "True" {
		t.Errorf("«How to read the map»: shown %s, focus %s, keeps focus %s, Esc off the window %s", kv["INTRO"], kv["INTROFOCUS"], kv["INTROTRAP"], kv["CANCEL"])
	}
	if kv["INTROESC"] != "True" || kv["BACK"] != "reopen" {
		t.Errorf("Esc on «How to read the map»: closed %s, focus back on %s", kv["INTROESC"], kv["BACK"])
	}
	// Accessibility, in the window and from outside: one child per element
	// and line, the chosen one named and selected (STATE_SYSTEM_SELECTED).
	if kv["ACC"] != kv["ITEMS"] {
		t.Errorf("accessible children %s, want %s", kv["ACC"], kv["ITEMS"])
	}
	if e, ok := kv["MSAAERR"]; ok {
		t.Fatalf("MSAA: %s", e)
	}
	if kv["MSAACOUNT"] != kv["ITEMS"] {
		t.Errorf("MSAA children %s, want %s", kv["MSAACOUNT"], kv["ITEMS"])
	}
	got, _ := base64.StdEncoding.DecodeString(kv["MSAANAME64"])
	want, _ := base64.StdEncoding.DecodeString(kv["ACCNAME64"])
	if len(want) == 0 || string(got) != string(want) {
		t.Errorf("MSAA name %q, want %q", got, want)
	}
	if st, _ := strconv.Atoi(kv["MSAASTATE"]); st&0x2 == 0 {
		t.Errorf("MSAA state %s has no Selected", kv["MSAASTATE"])
	}
}

// TestMapWindowScreenshots draws the window in English and Spanish at 100 %
// and 150 %: at its first and its smallest size, and with a line chosen,
// after «Fix it», after a refusal, and with «How to read the map» open.
// Every capture must land. Gated on ROSMAROPS_FINDINGS_WINDOW_SHOT_DIR.
func TestMapWindowScreenshots(t *testing.T) {
	dir := os.Getenv("ROSMAROPS_FINDINGS_WINDOW_SHOT_DIR")
	if dir == "" {
		t.Skip("set ROSMAROPS_FINDINGS_WINDOW_SHOT_DIR to capture the findings-window screenshots on a Windows runner")
	}
	for _, lang := range []string{"en", "es"} {
		cat, err := catalog.Load(lang)
		if err != nil {
			t.Fatal(err)
		}
		done := encodeReply(fixReply{Text: cat.Text("guard.fix.done", map[string]string{"agent": "Claude Code"}), Undo: true, State: "done"})
		refused := encodeReply(fixReply{Text: cat.Text("guard.fix.refused.format", map[string]string{"file": `C:\Users\ana\.claude\settings.json`}), State: "fix.refused.format"})
		for _, sc := range []struct{ scale, pct string }{{"1", "100"}, {"1.5", "150"}} {
			for _, v := range []struct{ name, size, state, reply string }{
				{"", "", "", ""},
				{"-min", "min", "", ""},
				{"-select", "", "select", ""},
				{"-select-min", "min", "select", ""},
				{"-done", "", "done", done},
				{"-refused", "", "refused", refused},
				{"-intro", "", "intro", ""},
			} {
				name := "map-" + lang + "-" + sc.pct + v.name
				out := filepath.Join(dir, name+".png")
				cfg, s := mapSample(t, lang)
				var lines []string
				runMapWindow(t, []string{
					"ROSMAROPS_FINDINGS_WINDOW_SHOT=" + out,
					"ROSMAROPS_FINDINGS_WINDOW_SHOT_SCALE=" + sc.scale,
					"ROSMAROPS_FINDINGS_WINDOW_SHOT_SIZE=" + v.size,
					"ROSMAROPS_FINDINGS_WINDOW_SHOT_STATE=" + v.state,
					"ROSMAROPS_FINDINGS_WINDOW_SHOT_REPLY=" + v.reply,
				}, cfg, s, 60*time.Second, func(l string) { lines = append(lines, l) })
				for _, l := range lines {
					t.Logf("%s: %s", name, l)
					if strings.HasPrefix(l, "SHOTERR=") {
						t.Errorf("%s: %s", name, l)
					}
				}
				if fi, err := os.Stat(out); err != nil || fi.Size() == 0 {
					t.Errorf("%s: no screenshot at %s (err=%v)", name, out, err)
				}
			}
		}
	}
}
