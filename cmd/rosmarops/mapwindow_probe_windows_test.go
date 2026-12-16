//go:build windows

package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// mapAccessibleProbeScript checks, on a real Windows desktop, that a
// PowerShell class (in memory, no compiler and no temporary files) can give a
// drawn control its own accessible children, with their name, role and the
// «Selected» state, as Windows Forms only allows by inheriting the class. It
// reads them back through MSAA (oleacc) and the managed UI Automation client.
// The C# below is the test's reader only; the window does not use it.
const mapAccessibleProbeScript = `$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing
Add-Type -AssemblyName UIAutomationClient
Add-Type -AssemblyName UIAutomationTypes
Invoke-Expression @'
class ROProbeChild : System.Windows.Forms.AccessibleObject {
  [System.Windows.Forms.AccessibleObject] $Owner
  [string] $N
  [bool] $Sel
  ROProbeChild([System.Windows.Forms.AccessibleObject] $owner, [string] $n, [bool] $sel) { $this.Owner = $owner; $this.N = $n; $this.Sel = $sel }
  [string] get_Name() { return $this.N }
  [string] get_Description() { return 'desc ' + $this.N }
  [System.Windows.Forms.AccessibleRole] get_Role() { return [System.Windows.Forms.AccessibleRole]::PushButton }
  [System.Windows.Forms.AccessibleStates] get_State() {
    $s = [System.Windows.Forms.AccessibleStates]::Focusable -bor [System.Windows.Forms.AccessibleStates]::Selectable
    if ($this.Sel) { $s = $s -bor [System.Windows.Forms.AccessibleStates]::Selected }
    return $s
  }
  [System.Windows.Forms.AccessibleObject] get_Parent() { return $this.Owner }
  [System.Drawing.Rectangle] get_Bounds() { return [System.Drawing.Rectangle]::new(10, 10, 20, 20) }
}
class ROProbeAcc : System.Windows.Forms.AccessibleObject {
  [System.Windows.Forms.Control] $C
  [System.Collections.ArrayList] $Kids
  ROProbeAcc([System.Windows.Forms.Control] $c) { $this.C = $c; $this.Kids = New-Object System.Collections.ArrayList }
  [string] get_Name() { return 'probe map' }
  [System.Windows.Forms.AccessibleRole] get_Role() { return [System.Windows.Forms.AccessibleRole]::Grouping }
  [System.Drawing.Rectangle] get_Bounds() { return $this.C.RectangleToScreen($this.C.ClientRectangle) }
  [System.Windows.Forms.AccessibleObject] get_Parent() { return $this.C.Parent.AccessibilityObject }
  [int] GetChildCount() { return $this.Kids.Count }
  [System.Windows.Forms.AccessibleObject] GetChild([int] $i) { return $this.Kids[$i] }
}
'@
Add-Type -ReferencedAssemblies Accessibility -TypeDefinition @'
using System;
using System.Runtime.InteropServices;
using Accessibility;
public static class ROProbeMsaa {
  [DllImport("oleacc.dll")] static extern int AccessibleObjectFromWindow(IntPtr hwnd, uint id, ref Guid iid, [MarshalAs(UnmanagedType.IUnknown)] out object acc);
  public static string Read(IntPtr hwnd) {
    Guid iid = new Guid("618736E0-3C3D-11CF-810C-00AA00389B71");
    object o;
    int hr = AccessibleObjectFromWindow(hwnd, 0xFFFFFFFC, ref iid, out o);
    if (hr != 0) return "hr=" + hr;
    IAccessible a = (IAccessible)o;
    string s = "self=" + a.get_accName(0) + "|role=" + a.get_accRole(0) + "|count=" + a.accChildCount;
    for (int i = 1; i <= a.accChildCount; i++) {
      s += "|child" + i + "=" + a.get_accName(i) + "/" + a.get_accRole(i) + "/" + Convert.ToInt32(a.get_accState(i)) + "/" + a.get_accDescription(i);
    }
    return s;
  }
}
'@
# The control type, emitted in memory (no compiler, no file): a Panel whose
# protected CreateAccessibilityInstance calls a factory, and a public Notify
# that raises its protected AccessibilityNotifyClients.
$F = [System.Windows.Forms.Control]
$AO = [System.Windows.Forms.AccessibleObject]
$facT = [Func[System.Windows.Forms.Control, System.Windows.Forms.AccessibleObject]]
$ab = [AppDomain]::CurrentDomain.DefineDynamicAssembly((New-Object System.Reflection.AssemblyName 'ROMapProbe'), [System.Reflection.Emit.AssemblyBuilderAccess]::Run)
$mb = $ab.DefineDynamicModule('ROMapProbe')
$tb = $mb.DefineType('ROProbeCanvas', [System.Reflection.TypeAttributes]'Public,Class', [System.Windows.Forms.Panel])
$fld = $tb.DefineField('Factory', $facT, [System.Reflection.FieldAttributes]'Public,Static')
$baseM = $F.GetMethod('CreateAccessibilityInstance', [System.Reflection.BindingFlags]'NonPublic,Instance')
$cm = $tb.DefineMethod('CreateAccessibilityInstance', [System.Reflection.MethodAttributes]'Family,Virtual,HideBySig', $AO, [type[]]@())
$il = $cm.GetILGenerator()
$il.Emit([System.Reflection.Emit.OpCodes]::Ldsfld, $fld)
$il.Emit([System.Reflection.Emit.OpCodes]::Ldarg_0)
$il.Emit([System.Reflection.Emit.OpCodes]::Callvirt, $facT.GetMethod('Invoke'))
$il.Emit([System.Reflection.Emit.OpCodes]::Ret)
$tb.DefineMethodOverride($cm, $baseM)
$nm = $tb.DefineMethod('Notify', [System.Reflection.MethodAttributes]'Public,HideBySig', [void], [type[]]@([System.Windows.Forms.AccessibleEvents], [int]))
$il = $nm.GetILGenerator()
$il.Emit([System.Reflection.Emit.OpCodes]::Ldarg_0)
$il.Emit([System.Reflection.Emit.OpCodes]::Ldarg_1)
$il.Emit([System.Reflection.Emit.OpCodes]::Ldarg_2)
$il.Emit([System.Reflection.Emit.OpCodes]::Call, $F.GetMethod('AccessibilityNotifyClients', [System.Reflection.BindingFlags]'NonPublic,Instance', $null, [type[]]@([System.Windows.Forms.AccessibleEvents], [int]), $null))
$il.Emit([System.Reflection.Emit.OpCodes]::Ret)
$canvasT = $tb.CreateType()
$canvasT.GetField('Factory').SetValue($null, [Func[System.Windows.Forms.Control, System.Windows.Forms.AccessibleObject]]{
  param($c)
  $a = [ROProbeAcc]::new($c)
  [void]$a.Kids.Add([ROProbeChild]::new($a, 'agent one', $false))
  [void]$a.Kids.Add([ROProbeChild]::new($a, 'line one', $true))
  return $a
})
$form = New-Object System.Windows.Forms.Form
$form.ClientSize = New-Object System.Drawing.Size(300, 200)
$m = [Activator]::CreateInstance($canvasT)
$m.Size = New-Object System.Drawing.Size(200, 100)
$m.TabStop = $true
$form.Controls.Add($m)
$out = New-Object System.Collections.ArrayList
$form.Add_Shown({
  try {
    [void]$m.Focus()
    $m.Notify([System.Windows.Forms.AccessibleEvents]::Focus, 1)
    [void]$out.Add('MSAA ' + [ROProbeMsaa]::Read($m.Handle))
    $mo = $m.AccessibilityObject.GetChild(1)
    [void]$out.Add('MANAGED ' + $mo.Name + '/' + [int]$mo.State)
    $el = [System.Windows.Automation.AutomationElement]::FromHandle($m.Handle)
    $kids = $el.FindAll([System.Windows.Automation.TreeScope]::Children, [System.Windows.Automation.Condition]::TrueCondition)
    $names = @()
    foreach ($k in $kids) {
      $sel = ''
      try { $p = $k.GetCurrentPattern([System.Windows.Automation.SelectionItemPattern]::Pattern); $sel = [string]$p.Current.IsSelected } catch { $sel = 'nopattern' }
      $names += ($k.Current.Name + '/' + $k.Current.ControlType.ProgrammaticName + '/' + $sel)
    }
    [void]$out.Add('UIA ' + $el.Current.ControlType.ProgrammaticName + ' ' + ($names -join ';'))
  } catch { [void]$out.Add('ERROR ' + $_.Exception.ToString()) }
  $form.Close()
})
[void]$form.ShowDialog()
$out | ForEach-Object { [Console]::Out.WriteLine($_) }
`

// TestMapAccessibleProbe runs the probe on the Windows runner (only with
// ROSMAROPS_FINDINGS_WINDOW_SELFTEST_RUN, like the other window checks): the
// second child must carry «Selected» through MSAA.
func TestMapAccessibleProbe(t *testing.T) {
	if os.Getenv("ROSMAROPS_FINDINGS_WINDOW_SELFTEST_RUN") == "" {
		t.Skip("needs a Windows desktop (ROSMAROPS_FINDINGS_WINDOW_SELFTEST_RUN)")
	}
	// The same way the windows run: the fixed bootstrap reads the script
	// from standard input up to the sentinel.
	cmd := exec.Command("powershell", windowCmdArgs()...)
	var in strings.Builder
	if err := writeWindowScript(&in, mapAccessibleProbeScript); err != nil {
		t.Fatal(err)
	}
	cmd.Stdin = strings.NewReader(in.String())
	out, err := cmd.CombinedOutput()
	t.Logf("probe output:\n%s", out)
	if err != nil {
		t.Fatalf("probe: %v", err)
	}
	s := string(out)
	if !strings.Contains(s, "count=2") || !strings.Contains(s, "child2=line one/43/") {
		t.Fatalf("MSAA did not see the two children")
	}
	i := strings.Index(s, "child2=line one/43/")
	rest := s[i+len("child2=line one/43/"):]
	n := 0
	for _, r := range rest {
		if r < '0' || r > '9' {
			break
		}
		n = n*10 + int(r-'0')
	}
	if n&0x2 == 0 {
		t.Errorf("MSAA state %#x has no «Selected»", n)
	}
}
