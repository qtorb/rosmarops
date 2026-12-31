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
	"sort"
	"strconv"
	"strings"
	"sync"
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
	recipesFix(&v)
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
	var fixable []string
	for id, f := range wm.Findings {
		if f.Fixable {
			fixable = append(fixable, id)
		}
	}
	sort.Strings(fixable)
	// Two recipes, so the sample has both kinds of panel: the first fixable
	// finding gets the recipe with the longest text, which pins the buttons
	// at the bottom of the panel on a small screen; the others get a short
	// one, whose buttons stay in the panel's flow.
	for i, id := range fixable {
		plan := guard.Plan{
			FindingID: id, Recipe: rules.ActionManualDefaultMode, Agent: "Claude Code", Home: home, Path: path,
			Change: guard.Change{Key: "permissions.defaultMode", Value: "default"},
		}
		if i == 0 {
			plan.Recipe = rules.ActionBlockReadsOutside
			plan.Change = guard.Change{Key: "permissions.blockReadsOutsideWorkingDirectories", Value: true}
		}
		o.plans[id] = plan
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
	cfg.Problems = windowProblemsFrom(report.Problems(v, cat, "/h", report.FindingCards(v, cat, "/h")))
	return cfg, &mapWindowSession{fix: o, m: m}
}

// runMapWindow runs the map window with env added, answers its requests
// through s as the program does, and hands every other line to onLine. It
// returns when the window closes, or fails after limit.
func runMapWindow(t *testing.T, env []string, cfg dismissWindowConfig, s *mapWindowSession, limit time.Duration, onLine func(string)) {
	t.Helper()
	ps1 := filepath.Join(t.TempDir(), "mapwindow.ps1")
	if err := os.WriteFile(ps1, []byte(windowScript(mapWindowScript)), 0o600); err != nil {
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
	writeHarnessIdentity(stdin)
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
			if op, _, _ := strings.Cut(l, " "); op == "fix" || op == "undo" {
				// Every change the window asks of the program is seen.
				onLine("SENT=" + strings.ReplaceAll(l, " ", ":"))
			}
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

// uiaReaderScript reads the same window handle as msaaReaderScript, from
// another process, through UI Automation, the interface Narrator reads.
// It reads it twice: through UIAutomationCore's own client (the one a
// screen reader uses, reached here through its COM interfaces) and through
// the .NET System.Windows.Automation client, whose own proxies answer for
// some window classes. Only the first is checked; the second is printed so
// a difference between them shows in the log. The C# is the test's reader
// only; the window does not use it. The interfaces declare only the slots
// the reader calls, with placeholders before them to keep their order.
const uiaReaderScript = `$ErrorActionPreference = 'Stop'
Add-Type -TypeDefinition @'
using System;
using System.Runtime.InteropServices;
[ComImport, Guid("D22108AA-8AC5-49A5-837B-37BBB3D7591E"), InterfaceType(ComInterfaceType.InterfaceIsIUnknown)]
public interface ROUiaElement {
  void _0(); void _1(); void _2(); void _3(); void _4(); void _5(); void _6();
  [return: MarshalAs(UnmanagedType.Struct)] object GetCurrentPropertyValue(int id);
}
[ComImport, Guid("4042C624-389C-4AFC-A630-9DF854A541FC"), InterfaceType(ComInterfaceType.InterfaceIsIUnknown)]
public interface ROUiaWalker {
  void _0();
  ROUiaElement GetFirstChildElement(ROUiaElement e);
  void _2();
  ROUiaElement GetNextSiblingElement(ROUiaElement e);
}
[ComImport, Guid("30CBE57D-D9D0-452A-AB13-7AC5AC4825EE"), InterfaceType(ComInterfaceType.InterfaceIsIUnknown)]
public interface ROUiaAutomation {
  void _0(); void _1(); void _2();
  ROUiaElement ElementFromHandle(IntPtr hwnd);
  void _4(); void _5(); void _6(); void _7(); void _8(); void _9(); void _10(); void _11(); void _12();
  ROUiaWalker get_RawViewWalker();
}
public static class ROUiaRead {
  public static string Read(IntPtr hwnd, int child) {
    ROUiaAutomation a = (ROUiaAutomation)Activator.CreateInstance(Type.GetTypeFromCLSID(new Guid("FF48DBA4-60EF-4201-AA87-54103EEF594E")));
    ROUiaElement root = a.ElementFromHandle(hwnd);
    ROUiaWalker w = a.get_RawViewWalker();
    int n = 0; string res = "";
    for (ROUiaElement c = w.GetFirstChildElement(root); c != null; c = w.GetNextSiblingElement(c)) {
      n++;
      if (n == child) {
        res = "\nUIANAME64=" + Convert.ToBase64String(System.Text.Encoding.UTF8.GetBytes(c.GetCurrentPropertyValue(30005) + "")) +
          "\nUIASTATE=" + c.GetCurrentPropertyValue(30096) + "\nUIASELECTED=" + c.GetCurrentPropertyValue(30079);
      }
    }
    return "UIACOUNT=" + n + "\nUIATYPE=" + root.GetCurrentPropertyValue(30003) + res;
  }
}
'@
[ROUiaRead]::Read([IntPtr][long]$env:ROSMAROPS_MSAA_HWND, [int]$env:ROSMAROPS_MSAA_CHILD)
Add-Type -AssemblyName UIAutomationClient, UIAutomationTypes
$e = [System.Windows.Automation.AutomationElement]::FromHandle([IntPtr][long]$env:ROSMAROPS_MSAA_HWND)
$tw = [System.Windows.Automation.TreeWalker]::RawViewWalker
$n = 0; $c = $tw.GetFirstChild($e); while ($c -ne $null) { $n++; $c = $tw.GetNextSibling($c) }
'NETUIACOUNT=' + $n
'NETUIATYPE=' + $e.Current.ControlType.ProgrammaticName
`

// readUIA runs uiaReaderScript on hwnd for child (1-based).
func readUIA(t *testing.T, hwnd string, child int) map[string]string {
	t.Helper()
	ps1 := filepath.Join(t.TempDir(), "uia.ps1")
	if err := os.WriteFile(ps1, []byte(uiaReaderScript), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-File", ps1)
	cmd.Env = append(os.Environ(), "ROSMAROPS_MSAA_HWND="+hwnd, "ROSMAROPS_MSAA_CHILD="+strconv.Itoa(child))
	out, err := cmd.CombinedOutput()
	t.Logf("UIA reader:\n%s", out)
	if err != nil {
		t.Errorf("UIA reader: %v", err)
	}
	kv := map[string]string{}
	for _, l := range strings.Split(string(out), "\n") {
		if k, v, ok := strings.Cut(strings.TrimSpace(l), "="); ok {
			kv[k] = v
		}
	}
	return kv
}

// uiaButtonsScript finds, from another process through UI Automation, every
// element of the window in ROSMAROPS_MSAA_HWND named as one of the
// base64 names in ROSMAROPS_UIA_NAMES, and prints for each name how many it
// found and the first one's size and whether it is off screen: a button that
// is not drawn has no window and is not in the tree.
const uiaButtonsScript = `$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName UIAutomationClient, UIAutomationTypes
$root = [System.Windows.Automation.AutomationElement]::FromHandle([IntPtr][long]$env:ROSMAROPS_MSAA_HWND)
$i = 0
foreach ($n64 in ($env:ROSMAROPS_UIA_NAMES -split ',')) {
  $name = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String($n64))
  $cond = New-Object System.Windows.Automation.PropertyCondition([System.Windows.Automation.AutomationElement]::NameProperty, $name)
  $found = $root.FindAll([System.Windows.Automation.TreeScope]::Descendants, $cond)
  $w = 0; $h = 0; $off = 'none'
  if ($found.Count -gt 0) { $r = $found[0].Current.BoundingRectangle; $w = [int]$r.Width; $h = [int]$r.Height; $off = $found[0].Current.IsOffscreen }
  'UIABTN' + $i + '=' + $found.Count + ',' + $w + ',' + $h + ',' + $off
  $i++
}
`

// readUIAButtons runs uiaButtonsScript on hwnd for the base64 names.
func readUIAButtons(t *testing.T, hwnd, names string) map[string]string {
	t.Helper()
	ps1 := filepath.Join(t.TempDir(), "uiabtn.ps1")
	if err := os.WriteFile(ps1, []byte(uiaButtonsScript), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-File", ps1)
	cmd.Env = append(os.Environ(), "ROSMAROPS_MSAA_HWND="+hwnd, "ROSMAROPS_UIA_NAMES="+names)
	out, err := cmd.CombinedOutput()
	t.Logf("UIA buttons reader:\n%s", out)
	if err != nil {
		t.Errorf("UIA buttons reader: %v", err)
	}
	kv := map[string]string{}
	for _, l := range strings.Split(string(out), "\n") {
		if k, v, ok := strings.Cut(strings.TrimSpace(l), "="); ok {
			kv[k] = v
		}
	}
	return kv
}

// clickerScript clicks with the real mouse, as a person does, from another
// process: at ROSMAROPS_CLICK_A, then, after ROSMAROPS_CLICK_GAP
// milliseconds, at ROSMAROPS_CLICK_B when it is not "0,0". The C# is the
// test's own; the window does not use it.
const clickerScript = `$ErrorActionPreference = 'Stop'
Add-Type -TypeDefinition @'
using System;
using System.Runtime.InteropServices;
public static class ROClick {
  [DllImport("user32.dll")] static extern bool SetCursorPos(int x, int y);
  [DllImport("user32.dll")] static extern void mouse_event(uint f, uint x, uint y, uint d, UIntPtr e);
  public static void At(int x, int y) { SetCursorPos(x, y); mouse_event(2, 0, 0, 0, UIntPtr.Zero); mouse_event(4, 0, 0, 0, UIntPtr.Zero); }
}
'@
$a = $env:ROSMAROPS_CLICK_A -split ','
$b = $env:ROSMAROPS_CLICK_B -split ','
if ([int]$env:ROSMAROPS_CLICK_GAP -gt 0 -and $env:ROSMAROPS_CLICK_B -eq '0,0') { Start-Sleep -Milliseconds ([int]$env:ROSMAROPS_CLICK_GAP) }
[ROClick]::At([int]$a[0], [int]$a[1])
if ($env:ROSMAROPS_CLICK_B -ne '0,0') { Start-Sleep -Milliseconds ([int]$env:ROSMAROPS_CLICK_GAP); [ROClick]::At([int]$b[0], [int]$b[1]) }
'clicked'
`

// clickPlan runs clickerScript for a CLICKPLAN the window printed:
// ax,ay,bx,by,gap.
func clickPlan(t *testing.T, plan string) {
	t.Helper()
	f := strings.Split(plan, ",")
	if len(f) != 5 {
		t.Errorf("CLICKPLAN %q", plan)
		return
	}
	ps1 := filepath.Join(t.TempDir(), "click.ps1")
	if err := os.WriteFile(ps1, []byte(clickerScript), 0o600); err != nil {
		t.Error(err)
		return
	}
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-File", ps1)
	cmd.Env = append(os.Environ(), "ROSMAROPS_CLICK_A="+f[0]+","+f[1], "ROSMAROPS_CLICK_B="+f[2]+","+f[3], "ROSMAROPS_CLICK_GAP="+f[4])
	out, err := cmd.CombinedOutput()
	t.Logf("clicker %s: %s", plan, out)
	if err != nil {
		t.Errorf("clicker: %v", err)
	}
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
	// The sample review is small and each of its findings is a problem of
	// its own, so the first two rows are joined here into one problem: what
	// is checked is the window's row, its panel and its two buttons.
	if len(cfg.Problems) < 3 {
		t.Fatalf("the sample review has %d problems, want three or more", len(cfg.Problems))
	}
	joined := cfg.Problems[0]
	joined.ID = "open/test"
	joined.Findings = append(append([]string{}, cfg.Problems[0].Findings...), cfg.Problems[1].Findings...)
	joined.Count = strconv.Itoa(len(joined.Findings)) + " avisos"
	cfg.Problems = append([]windowProblem{joined}, cfg.Problems[2:]...)
	kv := map[string]string{}
	env := []string{
		"ROSMAROPS_FINDINGS_WINDOW_SELFTEST=1",
		"ROSMAROPS_FINDINGS_WINDOW_SELFTEST_TEXT=" + base64.StdEncoding.EncodeToString([]byte(selfTestLine)),
	}
	sent := map[string][]string{}
	var clicks sync.WaitGroup
	runMapWindow(t, env, cfg, s, 180*time.Second, func(l string) {
		t.Logf("window: %s", l)
		if v, ok := strings.CutPrefix(l, "SENT="); ok {
			sent[kv["PHASE"]] = append(sent[kv["PHASE"]], v)
			return
		}
		if v, ok := strings.CutPrefix(l, "CLICKPLAN="); ok {
			clicks.Add(1)
			go func() { defer clicks.Done(); clickPlan(t, v) }()
			return
		}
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
				for mk, mv := range readUIA(t, v, child+1) {
					kv[mk] = mv
				}
			}
			if k == "ACTUIA_READY" {
				for mk, mv := range readUIAButtons(t, v, kv["ACTNAMES"]) {
					kv[mk] = mv
				}
			}
		}
	})
	clicks.Wait()
	if e, ok := kv["SELFTESTERR"]; ok {
		t.Fatalf("the window's self-test raised an error: %s", e)
	}
	checkOnlyPressFixes(t, kv, sent)
	checkProblemRows(t, kv, cfg)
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
	// The same through UI Automation, as Narrator reads it.
	if kv["UIACOUNT"] != kv["ITEMS"] {
		t.Errorf("UI Automation children %s, want %s (the map is a %s)", kv["UIACOUNT"], kv["ITEMS"], kv["UIATYPE"])
	}
	if got, _ := base64.StdEncoding.DecodeString(kv["UIANAME64"]); len(want) == 0 || string(got) != string(want) {
		t.Errorf("UI Automation name %q, want %q", got, want)
	}
	if st, _ := strconv.Atoi(kv["UIASTATE"]); st&0x2 == 0 && kv["UIASELECTED"] != "True" {
		t.Errorf("UI Automation: the chosen line is not selected (state %s, selected %s)", kv["UIASTATE"], kv["UIASELECTED"])
	}
	// Layout, with every line on the map and again with a line chosen.
	for _, p := range []string{"", "SEL"} {
		checkMapLayout(t, "self-test "+p, func(k string) string { return kv[p+k] })
	}
	// Text is laid out as whole strings: one line laid out by the panel is
	// no wider than the same string measured whole, plus 2 pixels.
	laid, _ := strconv.ParseFloat(kv["TEXTLAID"], 64)
	ref, _ := strconv.ParseFloat(kv["TEXTREFDC"], 64)
	if kv["TEXTLINES"] != "1" || ref <= 0 || laid > ref+2 {
		t.Errorf("«%s» laid out %s px on %s lines, measured whole %s px (without a device context %s px)", selfTestLine, kv["TEXTLAID"], kv["TEXTLINES"], kv["TEXTREFDC"], kv["TEXTREFTR"])
	}
	// The caps labels: their natural width plus 0.06 em between letters.
	capsW, _ := strconv.ParseFloat(kv["CAPSW"], 64)
	capsNat, _ := strconv.ParseFloat(kv["CAPSNAT"], 64)
	capsN, _ := strconv.ParseFloat(kv["CAPSN"], 64)
	if extra := capsW - capsNat; capsN < 2 || extra > (capsN-1)*12*0.06*f+2 {
		t.Errorf("caps label %s px against %s px natural: %.1f px between %s letters", kv["CAPSW"], kv["CAPSNAT"], extra, kv["CAPSN"])
	}
	// «How to read the map» points at the first line with the blue dot, in
	// the keyboard's order, and lies inside the map's hole.
	if kv["INTROTARGET"] == "" || kv["INTROTARGET"] != kv["FIRSTDOT"] {
		t.Errorf("«How to read the map» points at %s, want the first line with the blue dot %s", kv["INTROTARGET"], kv["FIRSTDOT"])
	}
	if kv["INTROIN"] != "True" {
		t.Error("«How to read the map» does not lie inside the map's hole")
	}
	checkActionRowDrawn(t, kv)
}

// checkOnlyPressFixes checks that «Fix it» reaches the program only when
// the person presses it once it is on screen: never when it is clicked as
// it is placed, never from the second click of a double click on a row,
// and still from a real click on the drawn button.
func checkOnlyPressFixes(t *testing.T, kv map[string]string, sent map[string][]string) {
	t.Helper()
	if kv["PHASE"] != "end" {
		t.Fatalf("the self-test did not reach its end (last phase %q)", kv["PHASE"])
	}
	for ph, v := range sent {
		if ph != "real" {
			t.Errorf("phase %s: the window asked the program to change a file without the person pressing «Fix it»: %v", ph, v)
		}
	}
	if len(sent["real"]) != 1 || !strings.HasPrefix(sent["real"][0], "fix:") {
		t.Errorf("a real click on the drawn «Fix it» sent %v, want one fix", sent["real"])
	}
}

// checkProblemRows checks the list: one row per problem and not per finding,
// a problem of several findings that opens them with its two buttons, and
// those buttons marking every finding of the problem while the tally still
// counts findings.
func checkProblemRows(t *testing.T, kv map[string]string, cfg dismissWindowConfig) {
	t.Helper()
	num := func(k string) int { n, _ := strconv.Atoi(kv[k]); return n }
	if len(cfg.Problems) == 0 || len(cfg.Problems) >= len(cfg.Cards) {
		t.Fatalf("the sample has %d problems for %d findings: nothing is grouped", len(cfg.Problems), len(cfg.Cards))
	}
	if num("PROBLEMS") != len(cfg.Problems) || num("PROWS") != len(cfg.Problems) {
		t.Errorf("the list has %d rows for %d problems (the window counts %s)", num("PROWS"), len(cfg.Problems), kv["PROBLEMS"])
	}
	if kv["PBIG"] != "True" {
		t.Fatalf("no problem of several findings in the window")
	}
	n := num("PN")
	if n < 2 || num("PINSIDE") != n {
		t.Errorf("the problem has %d findings and its panel lists %d", n, num("PINSIDE"))
	}
	if num("PBTNS") != 2 {
		t.Errorf("the problem's panel has %d buttons, want «Lo asumo» and «Descartar»", num("PBTNS"))
	}
	if num("PACC") != n {
		t.Errorf("«Lo asumo» on the problem marked %d of its %d findings", num("PACC"), n)
	}
	if num("PCLEAR") != 0 {
		t.Errorf("taking «Lo asumo» back left %d findings marked", num("PCLEAR"))
	}
	if num("PTALLYAFTER") < n || num("PTALLYAFTER") <= num("PTALLYBEFORE") {
		t.Errorf("the tally went from %d to %d accepted for a problem of %d findings: it must count findings", num("PTALLYBEFORE"), num("PTALLYAFTER"), n)
	}
	if !strings.Contains(kv["PTALLY"], strconv.Itoa(num("PTALLYAFTER"))) {
		t.Errorf("the tally reads %q with %d findings accepted", kv["PTALLY"], num("PTALLYAFTER"))
	}
	count, _ := base64.StdEncoding.DecodeString(kv["PCOUNT64"])
	if !strings.HasPrefix(string(count), strconv.Itoa(n)+" ") {
		t.Errorf("the problem's row says %q for %d findings", count, n)
	}
}

// checkActionRowDrawn checks the row of action buttons of a finding whose
// row sits in the panel's flow, after the panel was laid out again: the row
// and each of its buttons alive, shown and with a size, and each button in
// the accessibility tree, with a size, on screen.
func checkActionRowDrawn(t *testing.T, kv map[string]string) {
	t.Helper()
	if kv["ACTFLOW"] != "True" {
		t.Fatalf("no finding of the sample has its buttons in the panel's flow in a maximized window: the check proves nothing")
	}
	if kv["ACTPANEL"] != "True" {
		t.Errorf("the row of buttons is not drawn after the panel is laid out again (disposed, hidden or without a window)")
	}
	n, _ := strconv.Atoi(kv["ACTN"])
	if n == 0 {
		t.Fatalf("the row has no buttons")
	}
	for i := 0; i < n; i++ {
		if kv["ACTBTN"+strconv.Itoa(i)] != "True" {
			t.Errorf("button %d of the row is not drawn (disposed, hidden, without a window or without a size)", i)
		}
		u := strings.Split(kv["UIABTN"+strconv.Itoa(i)], ",")
		if len(u) != 4 {
			t.Errorf("button %d: no UI Automation answer (%q)", i, kv["UIABTN"+strconv.Itoa(i)])
			continue
		}
		cnt, _ := strconv.Atoi(u[0])
		w, _ := strconv.Atoi(u[1])
		h, _ := strconv.Atoi(u[2])
		if cnt == 0 || w <= 0 || h <= 0 || u[3] != "False" {
			t.Errorf("button %d in the accessibility tree: %d found, %dx%d, off screen %s; want one on screen with a size", i, cnt, w, h, u[3])
		}
	}
}

// selfTestLine is a sentence of the sample review, laid out on one line by
// the self-test to check that words are not spread apart.
const selfTestLine = "Claude Code puede cambiar su propia configuración"

// checkMapLayout checks the layout flags the window prints: the fixable
// count in the map's header clear of its question, every legend text whole
// and inside the card, no horizontal bar in the panel and nothing wider
// than it, and the action buttons whole.
func checkMapLayout(t *testing.T, where string, get func(string) string) {
	t.Helper()
	for _, k := range []string{"CHIPCLEAR", "LEGENDOK", "PANELFIT", "BTNOK", "LINKOK"} {
		if get(k) != "True" {
			t.Errorf("%s: %s=%q, want True", where, k, get(k))
		}
	}
	if get("PANELHSCROLL") != "False" {
		t.Errorf("%s: the panel shows a horizontal scroll bar", where)
	}
}

// firstFixable is the first fixable finding of the sample, by id.
func firstFixable(s *mapWindowSession) string {
	ids := make([]string, 0, len(s.fix.plans))
	for id := range s.fix.plans {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids[0]
}

// TestMapWindowScreenshots draws the window in English and Spanish at 100 %
// and 150 %: at its first and its smallest size, and with a line chosen,
// after «Fix it», after a refusal, with «How to read the map» open, and as a
// rosmarops:// link opens it, on one finding with its panel open.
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
			for _, v := range []struct {
				name, size, state, reply string
				link                     bool
			}{
				{"", "", "", "", false},
				{"-min", "min", "", "", false},
				{"-select", "", "select", "", false},
				{"-select-min", "min", "select", "", false},
				{"-done", "", "done", done, false},
				{"-refused", "", "refused", refused, false},
				{"-intro", "", "intro", "", false},
				// Opened from a rosmarops://fix/<id> link: on that finding,
				// with its panel open, nothing applied.
				{"-link", "", "", "", true},
				{"-link-min", "min", "", "", true},
			} {
				name := "map-" + lang + "-" + sc.pct + v.name
				out := filepath.Join(dir, name+".png")
				cfg, s := mapSample(t, lang)
				if v.link {
					cfg.Focus = firstFixable(s)
				}
				var lines []string
				runMapWindow(t, []string{
					"ROSMAROPS_FINDINGS_WINDOW_SHOT=" + out,
					"ROSMAROPS_FINDINGS_WINDOW_SHOT_SCALE=" + sc.scale,
					"ROSMAROPS_FINDINGS_WINDOW_SHOT_SIZE=" + v.size,
					"ROSMAROPS_FINDINGS_WINDOW_SHOT_STATE=" + v.state,
					"ROSMAROPS_FINDINGS_WINDOW_SHOT_REPLY=" + v.reply,
				}, cfg, s, 60*time.Second, func(l string) { lines = append(lines, l) })
				flags := map[string]string{}
				for _, l := range lines {
					t.Logf("%s: %s", name, l)
					if strings.HasPrefix(l, "SHOTERR=") {
						t.Errorf("%s: %s", name, l)
					}
					if strings.HasPrefix(l, "SHOTFIT=") {
						for _, tok := range strings.Fields(l) {
							if k, val, ok := strings.Cut(tok, "="); ok {
								flags[k] = val
							}
						}
					}
				}
				checkMapLayout(t, name, func(k string) string { return flags[k] })
				if v.link {
					// Opened from a link: on that finding, and nothing sent to
					// the program, so nothing written.
					if flags["SEL"] != cfg.Focus {
						t.Errorf("%s: the window opened on %q, want the link's finding %s", name, flags["SEL"], cfg.Focus)
					}
					for _, l := range lines {
						if strings.HasPrefix(l, "SENT=") {
							t.Errorf("%s: opening from a link sent %s", name, l)
						}
					}
				}
				if v.state == "intro" && flags["INTROCARD"] != "True" {
					t.Errorf("%s: «How to read the map» is not in the capture", name)
				}
				if fi, err := os.Stat(out); err != nil || fi.Size() == 0 {
					t.Errorf("%s: no screenshot at %s (err=%v)", name, out, err)
				}
			}
		}
	}
}
