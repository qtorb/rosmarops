//go:build windows

package main

// Throwaway probe, never merged: the map drawn in the findings window with
// GDI+, three boxes and two curves, keyboard focus and accessible names.

import (
	"bufio"
	"encoding/base64"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/qtorb/rosmarops/internal/catalog"
)

func mapProbeConfig(t *testing.T, cat catalog.Catalog) string {
	t.Helper()
	agent, file, service := "Claude Code", `~\.ssh\id_ed25519`, "api.github.com"
	m := map[string]string{
		"aria": cat.Text("map.aria", nil), "agent": agent, "file": file, "service": service,
		"line_red": agent + " · " + file + " · " + cat.Text("map.sev.red", nil),
		"line_ok":  agent + " · " + service + " · " + cat.Text("map.sev.ok", nil),
		"sev_red":  cat.Text("map.sev.red", nil), "sev_ok": cat.Text("map.sev.ok", nil),
	}
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(b)
}

func startMapProbe(t *testing.T, lang string, env ...string) (*exec.Cmd, *bufio.Scanner) {
	t.Helper()
	ps1 := filepath.Join(t.TempDir(), "findingswindow.ps1")
	if err := os.WriteFile(ps1, []byte(dismissWindowScript), 0o600); err != nil {
		t.Fatal(err)
	}
	cat, err := catalog.Load(lang)
	if err != nil {
		t.Fatal(err)
	}
	cfg := dismissWindowConfigFrom(cat, sampleDismissCards(cat))
	cfg.Icon = ""
	ico, _ := filepath.Abs(filepath.Join("..", "..", "assets", "windows", "rosmarops.ico"))
	cfg.IconFallback = ico
	cmd := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-STA", "-File", ps1)
	cmd.Env = append(os.Environ(), append(env, "ROSMAROPS_FINDINGS_WINDOW_MAPPROBE="+mapProbeConfig(t, cat))...)
	cmd.Stderr = os.Stderr
	stdin, _ := cmd.StdinPipe()
	stdout, _ := cmd.StdoutPipe()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	if _, err := stdin.Write([]byte(dismissWindowInput(cfg) + "\n")); err != nil {
		t.Fatal(err)
	}
	return cmd, bufio.NewScanner(stdout)
}

func TestMapProbeScreenshots(t *testing.T) {
	dir := os.Getenv("ROSMAROPS_MAPPROBE_SHOT_DIR")
	if dir == "" {
		t.Skip("set ROSMAROPS_MAPPROBE_SHOT_DIR")
	}
	for _, lang := range []string{"en", "es"} {
		for _, s := range []struct{ scale, pct string }{{"1", "100"}, {"1.5", "150"}} {
			for _, focus := range []string{"box", "line"} {
				out := filepath.Join(dir, "map-"+lang+"-"+s.pct+"-"+focus+".png")
				cmd, sc := startMapProbe(t, lang,
					"ROSMAROPS_FINDINGS_WINDOW_SHOT="+out,
					"ROSMAROPS_FINDINGS_WINDOW_SHOT_SCALE="+s.scale,
					"ROSMAROPS_FINDINGS_WINDOW_MAPPROBE_FOCUS="+focus)
				go func() {
					for sc.Scan() {
						t.Log(sc.Text())
					}
				}()
				done := make(chan error, 1)
				go func() { done <- cmd.Wait() }()
				select {
				case err := <-done:
					if err != nil {
						t.Errorf("%s: %v", out, err)
					}
				case <-time.After(40 * time.Second):
					_ = cmd.Process.Kill()
					t.Errorf("%s: timed out", out)
				}
				if fi, err := os.Stat(out); err != nil || fi.Size() == 0 {
					t.Errorf("no screenshot %s: %v", out, err)
				}
			}
		}
	}
}

const mapProbeUIA = `param($pidW, $agentName)
$ErrorActionPreference = 'Continue'
Add-Type -AssemblyName UIAutomationClient, UIAutomationTypes, System.Windows.Forms
Add-Type -ReferencedAssemblies Accessibility -TypeDefinition @"
using System; using System.Runtime.InteropServices; using Accessibility;
public static class Msaa {
  [DllImport("oleacc.dll")] static extern int AccessibleObjectFromWindow(IntPtr hwnd, uint id, ref Guid iid, [MarshalAs(UnmanagedType.IUnknown)] out object obj);
  [DllImport("user32.dll")] static extern bool SetForegroundWindow(IntPtr h);
  [DllImport("user32.dll")] static extern void keybd_event(byte vk, byte scan, uint flags, UIntPtr extra);
  public static bool Front(IntPtr h) { keybd_event(0x12, 0, 0, UIntPtr.Zero); keybd_event(0x12, 0, 2, UIntPtr.Zero); return SetForegroundWindow(h); }
  public static string Info(IntPtr h) {
    Guid g = new Guid("618736E0-3C3D-11CF-810C-00AA00389B71"); object o;
    int hr = AccessibleObjectFromWindow(h, 0xFFFFFFFC, ref g, out o);
    if (hr != 0 || o == null) return "hr=" + hr;
    IAccessible a = (IAccessible)o;
    return "name=" + a.get_accName(0) + "|role=" + a.get_accRole(0) + "|desc=" + a.get_accDescription(0);
  }
}
"@
$AE = [System.Windows.Automation.AutomationElement]
$TS = [System.Windows.Automation.TreeScope]
$cond = New-Object System.Windows.Automation.PropertyCondition($AE::ProcessIdProperty, [int]$pidW)
$win = $null
for ($i = 0; $i -lt 50 -and $win -eq $null; $i++) { $win = $AE::RootElement.FindFirst($TS::Children, $cond); if ($win -eq $null) { Start-Sleep -Milliseconds 200 } }
if ($win -eq $null) { 'NOWINDOW'; exit 1 }
'WINDOW=' + $win.Current.Name + '|' + $win.Current.ControlType.ProgrammaticName + '|fw=' + $win.Current.FrameworkId
foreach ($e in $win.FindAll($TS::Descendants, [System.Windows.Automation.Condition]::TrueCondition)) {
  $c = $e.Current
  'UIA=' + $c.ControlType.ProgrammaticName + '|' + $c.Name + '|help=' + $c.HelpText + '|focusable=' + $c.IsKeyboardFocusable + '|class=' + $c.ClassName + '|fw=' + $c.FrameworkId
  'MSAA=' + [Msaa]::Info([IntPtr]$c.NativeWindowHandle)
}
function Focused { try { $f = $AE::FocusedElement.Current; return $f.ControlType.ProgrammaticName + '|' + $f.Name } catch { return 'ERR' } }
function Front { 'FRONT=' + [Msaa]::Front([IntPtr]$win.Current.NativeWindowHandle); Start-Sleep -Milliseconds 400 }
function Start-Map {
  Front
  for ($i = 0; $i -lt 10; $i++) { if ((Focused) -like ('*|' + $agentName)) { break }; [System.Windows.Forms.SendKeys]::SendWait('{TAB}'); Start-Sleep -Milliseconds 200 }
}
function Keys($tag) {
  Start-Map
  $tag + 'FOCUS0=' + (Focused)
  for ($i = 1; $i -le 6; $i++) { [System.Windows.Forms.SendKeys]::SendWait('{TAB}'); Start-Sleep -Milliseconds 250; $tag + 'TAB' + $i + '=' + (Focused) }
  Start-Map
  $tag + 'ARROWSTART=' + (Focused)
  for ($i = 1; $i -le 5; $i++) { [System.Windows.Forms.SendKeys]::SendWait('{RIGHT}'); Start-Sleep -Milliseconds 250; $tag + 'RIGHT' + $i + '=' + (Focused) }
  for ($i = 1; $i -le 2; $i++) { [System.Windows.Forms.SendKeys]::SendWait('{LEFT}'); Start-Sleep -Milliseconds 250; $tag + 'LEFT' + $i + '=' + (Focused) }
  $f = Focused
  if ($f -notlike '*|Save' -and $f -notlike '*|Guardar' -and $f -notlike '*|Not now' -and $f -notlike '*|Ahora no') { [System.Windows.Forms.SendKeys]::SendWait(' '); Start-Sleep -Milliseconds 300; $tag + 'SPACE_ON=' + $f } else { $tag + 'SPACE_SKIPPED=' + $f }
}
Keys 'A_'
$nar = Join-Path $env:WINDIR 'System32\Narrator.exe'
'NARRATOR_EXISTS=' + (Test-Path $nar)
if (Test-Path $nar) {
  try { Start-Process $nar; Start-Sleep -Seconds 8; 'NARRATOR_PROCS=' + (@(Get-Process Narrator -ErrorAction SilentlyContinue).Count) } catch { 'NARRATOR_ERR=' + $_.Exception.Message }
  'AFTER_NARRATOR_FOCUS=' + (Focused)
  Keys 'N_'
  Get-Process Narrator -ErrorAction SilentlyContinue | ForEach-Object { 'NARRATOR_STOP=' + $_.Id; Stop-Process -Id $_.Id -Force }
}
`

func TestMapProbeUIA(t *testing.T) {
	if os.Getenv("ROSMAROPS_MAPPROBE_UIA") == "" {
		t.Skip("set ROSMAROPS_MAPPROBE_UIA")
	}
	harness := filepath.Join(t.TempDir(), "uia.ps1")
	if err := os.WriteFile(harness, []byte(mapProbeUIA), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, lang := range []string{"en", "es"} {
		cmd, sc := startMapProbe(t, lang, "ROSMAROPS_FINDINGS_WINDOW_MAPPROBE_HOLD=1")
		pid := ""
		deadline := time.After(40 * time.Second)
		ready := make(chan string, 1)
		go func() {
			for sc.Scan() {
				l := sc.Text()
				t.Log(lang + " window: " + l)
				if strings.HasPrefix(l, "MAPREADY ") {
					ready <- strings.Fields(l)[1]
				}
			}
		}()
		select {
		case pid = <-ready:
		case <-deadline:
			_ = cmd.Process.Kill()
			t.Fatalf("%s: window not ready", lang)
		}
		if _, err := strconv.Atoi(pid); err != nil {
			t.Fatalf("pid %q", pid)
		}
		out, err := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-STA", "-File", harness, pid, "Claude Code").CombinedOutput()
		t.Logf("%s UIA:\n%s", lang, out)
		if err != nil {
			t.Errorf("%s harness: %v", lang, err)
		}
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}
}
