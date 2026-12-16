//go:build windows

package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// mapAccessibleProbeScript checks, on a real Windows desktop, that types
// emitted in memory with System.Reflection.Emit (no compiler and no
// temporary files) can give a drawn control its own accessible children, with their name, role and the
// «Selected» state, as Windows Forms only allows by inheriting the class. It
// reads them back through MSAA (oleacc) and the managed UI Automation client.
// The C# below is the test's reader only; the window does not use it.
const mapAccessibleProbeScript = `$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing
Add-Type -AssemblyName UIAutomationClient
Add-Type -AssemblyName UIAutomationTypes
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
# Emitted in memory (no compiler, no file): every overridden member calls a
# PowerShell script block held in a static delegate field.
$ab = [AppDomain]::CurrentDomain.DefineDynamicAssembly((New-Object System.Reflection.AssemblyName 'ROMapProbe'), [System.Reflection.Emit.AssemblyBuilderAccess]::Run)
$mb = $ab.DefineDynamicModule('ROMapProbe')
$allInst = [System.Reflection.BindingFlags]'Public,NonPublic,Instance'
function Emit-Override($tb, [type]$base, [string]$name, [type[]]$params) {
  $bm = $base.GetMethod($name, $allInst, $null, $params, $null)
  $ft = [System.Linq.Expressions.Expression]::GetFuncType([type[]](@([object]) + $params + @($bm.ReturnType)))
  if ($bm.ReturnType -eq [void]) { $ft = [System.Linq.Expressions.Expression]::GetActionType([type[]](@([object]) + $params)) }
  $fld = $tb.DefineField('F_' + $name, $ft, [System.Reflection.FieldAttributes]'Public,Static')
  $vis = if ($bm.IsFamily) { 'Family' } else { 'Public' }
  $m = $tb.DefineMethod($name, [System.Reflection.MethodAttributes]($vis + ',Virtual,HideBySig'), $bm.ReturnType, $params)
  $il = $m.GetILGenerator()
  $il.Emit([System.Reflection.Emit.OpCodes]::Ldsfld, $fld)
  $il.Emit([System.Reflection.Emit.OpCodes]::Ldarg_0)
  for ($i = 1; $i -le $params.Count; $i++) { $il.Emit([System.Reflection.Emit.OpCodes]::Ldarg_S, [byte]$i) }
  $il.Emit([System.Reflection.Emit.OpCodes]::Callvirt, $ft.GetMethod('Invoke'))
  $il.Emit([System.Reflection.Emit.OpCodes]::Ret)
  $tb.DefineMethodOverride($m, $bm)
}
function Set-Override([type]$t, [string]$name, [scriptblock]$sb) {
  $f = $t.GetField('F_' + $name)
  $f.SetValue($null, [System.Management.Automation.LanguagePrimitives]::ConvertTo($sb, $f.FieldType))
}
$AOT = [System.Windows.Forms.AccessibleObject]
$CAOT = [System.Windows.Forms.Control+ControlAccessibleObject]
$accMembers = 'get_Name', 'get_Description', 'get_Role', 'get_State', 'get_Bounds', 'get_Parent', 'GetChildCount', 'GetFocused', 'GetSelected'
# The map itself: Windows Forms keeps a control's accessible object only when
# it is a ControlAccessibleObject.
$tb = $mb.DefineType('ROProbeRoot', [System.Reflection.TypeAttributes]'Public,Class', $CAOT)
$ctor = $tb.DefineConstructor([System.Reflection.MethodAttributes]'Public', [System.Reflection.CallingConventions]::Standard, [type[]]@([System.Windows.Forms.Control]))
$il = $ctor.GetILGenerator()
$il.Emit([System.Reflection.Emit.OpCodes]::Ldarg_0)
$il.Emit([System.Reflection.Emit.OpCodes]::Ldarg_1)
$il.Emit([System.Reflection.Emit.OpCodes]::Call, $CAOT.GetConstructor([type[]]@([System.Windows.Forms.Control])))
$il.Emit([System.Reflection.Emit.OpCodes]::Ret)
foreach ($n in $accMembers) { Emit-Override $tb $CAOT $n ([type[]]@()) }
Emit-Override $tb $CAOT 'GetChild' ([type[]]@([int]))
$rootT = $tb.CreateType()
# Each element and line of the map.
$tb = $mb.DefineType('ROProbeAcc', [System.Reflection.TypeAttributes]'Public,Class', $AOT)
[void]$tb.DefineField('Owner', [System.Windows.Forms.Control], [System.Reflection.FieldAttributes]'Public')
[void]$tb.DefineField('Index', [int], [System.Reflection.FieldAttributes]'Public')
[void]$tb.DefineField('Up', $AOT, [System.Reflection.FieldAttributes]'Public')
foreach ($n in $accMembers) { Emit-Override $tb $AOT $n ([type[]]@()) }
Emit-Override $tb $AOT 'GetChild' ([type[]]@([int]))
$accT = $tb.CreateType()
$tb = $mb.DefineType('ROProbeCanvas', [System.Reflection.TypeAttributes]'Public,Class', [System.Windows.Forms.Panel])
Emit-Override $tb ([System.Windows.Forms.Control]) 'CreateAccessibilityInstance' ([type[]]@())
$nm = $tb.DefineMethod('Notify', [System.Reflection.MethodAttributes]'Public,HideBySig', [void], [type[]]@([System.Windows.Forms.AccessibleEvents], [int]))
$il = $nm.GetILGenerator()
$il.Emit([System.Reflection.Emit.OpCodes]::Ldarg_0)
$il.Emit([System.Reflection.Emit.OpCodes]::Ldarg_1)
$il.Emit([System.Reflection.Emit.OpCodes]::Ldarg_2)
$il.Emit([System.Reflection.Emit.OpCodes]::Call, [System.Windows.Forms.Control].GetMethod('AccessibilityNotifyClients', $allInst, $null, [type[]]@([System.Windows.Forms.AccessibleEvents], [int]), $null))
$il.Emit([System.Reflection.Emit.OpCodes]::Ret)
$canvasT = $tb.CreateType()
$names = @('agent one', 'line one')
$script:root = $null
$script:kids = @()
Set-Override $canvasT 'CreateAccessibilityInstance' {
  param($c)
  $r = New-Object -TypeName $rootT.FullName -ArgumentList $c
  $script:kids = @(0, 1 | ForEach-Object { $k = [Activator]::CreateInstance($accT); $k.Owner = $c; $k.Index = $_; $k.Up = $r; $k })
  $script:root = $r
  return $r
}
# The root's members.
Set-Override $rootT 'get_Name' { param($a) 'probe map' }
Set-Override $rootT 'get_Description' { param($a) '' }
Set-Override $rootT 'get_Role' { param($a) [System.Windows.Forms.AccessibleRole]::Grouping }
Set-Override $rootT 'get_State' { param($a) [System.Windows.Forms.AccessibleStates]::Focusable }
Set-Override $rootT 'get_Bounds' { param($a) $a.Owner.RectangleToScreen($a.Owner.ClientRectangle) }
Set-Override $rootT 'get_Parent' { param($a) $a.Owner.Parent.AccessibilityObject }
Set-Override $rootT 'GetChildCount' { param($a) 2 }
Set-Override $rootT 'GetChild' { param($a, $i) if ($i -ge 0 -and $i -lt 2) { $script:kids[$i] } else { $null } }
Set-Override $rootT 'GetFocused' { param($a) $script:kids[1] }
Set-Override $rootT 'GetSelected' { param($a) $script:kids[1] }
# The children's.
Set-Override $accT 'get_Name' { param($a) $names[$a.Index] }
Set-Override $accT 'get_Description' { param($a) 'desc ' + $names[$a.Index] }
Set-Override $accT 'get_Role' { param($a) [System.Windows.Forms.AccessibleRole]::PushButton }
Set-Override $accT 'get_State' { param($a)
  $s = [System.Windows.Forms.AccessibleStates]::Focusable -bor [System.Windows.Forms.AccessibleStates]::Selectable
  if ($a.Index -eq 1) { $s = $s -bor [System.Windows.Forms.AccessibleStates]::Selected -bor [System.Windows.Forms.AccessibleStates]::Focused }
  $s }
Set-Override $accT 'get_Bounds' { param($a) $a.Owner.RectangleToScreen([System.Drawing.Rectangle]::new(10 + 30 * $a.Index, 10, 20, 20)) }
Set-Override $accT 'get_Parent' { param($a) $a.Up }
Set-Override $accT 'GetChildCount' { param($a) 0 }
Set-Override $accT 'GetChild' { param($a, $i) $null }
Set-Override $accT 'GetFocused' { param($a) $null }
Set-Override $accT 'GetSelected' { param($a) $null }
$form = New-Object System.Windows.Forms.Form
$form.ClientSize = New-Object System.Drawing.Size(300, 200)
$m = [Activator]::CreateInstance($canvasT)
$m.Size = New-Object System.Drawing.Size(200, 100)
$m.TabStop = $true
$form.Controls.Add($m)
$out = New-Object System.Collections.ArrayList
$diag = New-Object System.Collections.ArrayList
try {
  $fn = $canvasT.GetField('F_CreateAccessibilityInstance').GetValue($null)
  [void]$diag.Add('FN ' + ($fn -ne $null) + ' ' + $fn.GetType().FullName)
  $x = $fn.Invoke($m)
  [void]$diag.Add('FNRET ' + ($x -ne $null))
  if ($x -ne $null) { [void]$diag.Add('FNTYPE ' + $x.GetType().FullName + ' name=' + $x.Name + ' count=' + $x.GetChildCount()) }
} catch { [void]$diag.Add('FNERR ' + $_.Exception.ToString()) }
try {
  $cm = $m.GetType().GetMethod('CreateAccessibilityInstance', $allInst)
  [void]$diag.Add('DECL ' + $cm.DeclaringType.FullName + ' ' + $cm.Attributes)
} catch { [void]$diag.Add('DECLERR ' + $_.Exception.Message) }
$form.Add_Shown({
  foreach ($d in $diag) { [void]$out.Add($d) }
  try { $ao0 = $m.AccessibilityObject; [void]$out.Add('AO ' + ($ao0 -ne $null)) } catch { [void]$out.Add('AOERR ' + $_.Exception.ToString()) }
  try {
    [void]$m.Focus()
    $m.Notify([System.Windows.Forms.AccessibleEvents]::Focus, 1)
    [void]$out.Add('MSAA ' + [ROProbeMsaa]::Read($m.Handle))
    $ao = $m.AccessibilityObject
    [void]$out.Add('TYPE ' + $ao.GetType().FullName + ' count=' + $ao.GetChildCount())
    $mo = $ao.GetChild(1)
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
