package main

// mapWindowScript is the findings window drawn as a map of what each agent
// reaches: the map on the left, the panel of the chosen thing on the right,
// and "Save" and "Cancel" at the foot. It speaks with the program over
// standard input and output, one request and one answer line at a time
// (see mapWindowSession), and only the program writes anything.
//
// It is Windows PowerShell 5.1 with Windows Forms, ASCII only, so it is
// read the same whatever the console's code page; every text it shows
// arrives in its configuration.
const mapWindowScript = `$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing
try { [Console]::OutputEncoding = [System.Text.Encoding]::UTF8 } catch { }
$cfg = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String([Console]::In.ReadLine().Trim())) | ConvertFrom-Json
try {
  Add-Type -Namespace RO -Name Dpi -MemberDefinition '[DllImport("user32.dll")] public static extern bool SetProcessDpiAwarenessContext(System.IntPtr value);'
  [void][RO.Dpi]::SetProcessDpiAwarenessContext([System.IntPtr](-4))
} catch {
  try {
    Add-Type -Namespace RO -Name Dpi2 -MemberDefinition '[DllImport("user32.dll")] public static extern bool SetProcessDPIAware();'
    [void][RO.Dpi2]::SetProcessDPIAware()
  } catch { }
}
$shot = $env:ROSMAROPS_FINDINGS_WINDOW_SHOT
$shotScale = $env:ROSMAROPS_FINDINGS_WINDOW_SHOT_SCALE
$shotSize = $env:ROSMAROPS_FINDINGS_WINDOW_SHOT_SIZE      # "min": the smallest window; otherwise the first one
$shotState = $env:ROSMAROPS_FINDINGS_WINDOW_SHOT_STATE    # "", "select", "done", "refused" or "intro"
$shotReply = $env:ROSMAROPS_FINDINGS_WINDOW_SHOT_REPLY    # the program's answer to "fix", for "done" and "refused"
$selftest = -not [string]::IsNullOrEmpty($env:ROSMAROPS_FINDINGS_WINDOW_SELFTEST)

# Every measure of the specification is in points at 100 %; Px turns one into
# pixels for this screen (or for the screenshot's scale), and fonts are made
# in pixels too, so the window scales as one piece.
$f = 1.0
try { $g0 = [System.Drawing.Graphics]::FromHwnd([System.IntPtr]::Zero); $f = $g0.DpiX / 96.0; $g0.Dispose() } catch { }
if ($shot -and $shotScale) { $f = [double]$shotScale }
function Px($n) { return [int][math]::Round([double]$n * $f) }
function Pt($px) { return [double]$px / $f }
function T($k) { $v = $cfg.t.$k; if ($v -eq $null) { return '' }; return [string]$v }
function Fill($s, $map) { foreach ($k in $map.Keys) { $s = $s.Replace('{' + $k + '}', [string]$map[$k]) }; return $s }
$ell = [string][char]0x2026
$arrow = ' ' + [char]0x2192 + ' '
$mid = ' ' + [char]0x00B7 + ' '
function Trunc($s, $n) { $s = [string]$s; if ($s.Length -gt $n) { return $s.Substring(0, $n - 1) + $ell }; return $s }

function Col($hex) { return [System.Drawing.ColorTranslator]::FromHtml($hex) }
function Alpha($c, $a) { return [System.Drawing.Color]::FromArgb([int][math]::Round(255 * $a), $c) }
$Colors = @{
  ink = Col '#1B1A18'; surface = Col '#F6F5F2'; white = Col '#FFFFFF'; line = Col '#D9D5CC'; rule = Col '#E3E0D8'
  muted = Col '#4F4C46'; body = Col '#3A3833'; grey = Col '#8A867D'; code = Col '#F0EEE8'
  red = Col '#C2381C'; redBg = Col '#FDECE7'; redTx = Col '#94200B'
  amb = Col '#B07A00'; ambBg = Col '#FDF5DF'; ambTx = Col '#6B4700'
  grn = Col '#2E8B57'; grnBg = Col '#E8F5EE'; grnTx = Col '#1A5532'
  blue = Col '#2346B8'; tint = Col '#E6ECFB'; onTint = Col '#1E3C9E'
}
function SevStroke($s) { switch ($s) { 'red' { return $Colors.red } 'amb' { return $Colors.amb } 'ok' { return $Colors.grn } }; return $Colors.muted }
function SevFill($s) { switch ($s) { 'red' { return $Colors.redBg } 'amb' { return $Colors.ambBg } 'ok' { return $Colors.grnBg } }; return $Colors.white }
function SevText($s) { switch ($s) { 'red' { return $Colors.redTx } 'amb' { return $Colors.ambTx } 'ok' { return $Colors.grnTx } }; return $Colors.muted }
function CardSev($c) { if ($c.sev -eq 'red') { return 'red' }; return 'amb' }

function Font($px, $style) {
  $name = 'Segoe UI'
  $st = [System.Drawing.FontStyle]::Regular
  if ($style -eq 'semi') { $name = 'Segoe UI Semibold' }
  elseif ($style -eq 'bold') { $st = [System.Drawing.FontStyle]::Bold }
  elseif ($style -eq 'under') { $st = [System.Drawing.FontStyle]::Underline }
  elseif ($style -eq 'mono') { $name = 'Consolas' }
  return (New-Object System.Drawing.Font($name, [single]($px * $f), $st, [System.Drawing.GraphicsUnit]::Pixel))
}
$Fonts = @{
  q = Font 15 'semi'; small = Font 13 ''; smallSemi = Font 13 'semi'; body = Font 14 ''; bodySemi = Font 14 'semi'
  title = Font 17 'semi'; tag = Font 12 'semi'; caps = Font 12 'bold'; code = Font 13 'mono'
  link = Font 14 'under'; linkSmall = Font 13 'under'
}
$np = [System.Windows.Forms.TextFormatFlags]::NoPadding
$npSingle = $np -bor [System.Windows.Forms.TextFormatFlags]::SingleLine
$vcenter = $npSingle -bor [System.Windows.Forms.TextFormatFlags]::VerticalCenter
$center = $vcenter -bor [System.Windows.Forms.TextFormatFlags]::HorizontalCenter
$ellipsis = $vcenter -bor [System.Windows.Forms.TextFormatFlags]::EndEllipsis
# Text is measured on a device context: without one, MeasureText adds its
# padding even with NoPadding, and words laid out one after another drift
# apart.
$measureBmp = New-Object System.Drawing.Bitmap(1, 1)
$measureG = [System.Drawing.Graphics]::FromImage($measureBmp)
function TextW($s, $font) { if ([string]::IsNullOrEmpty([string]$s)) { return 0 }; return [System.Windows.Forms.TextRenderer]::MeasureText($measureG, [string]$s, $font, (New-Object System.Drawing.Size(32767, 32767)), $npSingle).Width }
# Letters one by one (the capitals' 0.06 em spacing): the typographic
# advance of each, without the space GDI+ keeps around a string.
$typo = [System.Drawing.StringFormat]::GenericTypographic.Clone()
$typo.FormatFlags = $typo.FormatFlags -bor [System.Drawing.StringFormatFlags]::MeasureTrailingSpaces
function CharW($ch, $font) { return $measureG.MeasureString([string]$ch, $font, (New-Object System.Drawing.PointF(0, 0)), $typo).Width }
function Pen($c, $w) {
  $p = New-Object System.Drawing.Pen($c, [single]$w)
  $p.StartCap = [System.Drawing.Drawing2D.LineCap]::Round; $p.EndCap = [System.Drawing.Drawing2D.LineCap]::Round
  $p.LineJoin = [System.Drawing.Drawing2D.LineJoin]::Round
  return $p
}
function Dashed($c, $w, $on, $off) {
  $p = New-Object System.Drawing.Pen($c, [single]$w)
  $p.DashPattern = [single[]]@(($on / $w), ($off / $w))
  return $p
}
function Brush($c) { return (New-Object System.Drawing.SolidBrush($c)) }
function RoundRect($x, $y, $w, $h, $r) {
  $p = New-Object System.Drawing.Drawing2D.GraphicsPath
  $d = 2 * $r
  if ($d -gt $w) { $d = $w }
  if ($d -gt $h) { $d = $h }
  if ($d -le 0) { $p.AddRectangle((New-Object System.Drawing.RectangleF([single]$x, [single]$y, [single]$w, [single]$h))); return $p }
  $p.AddArc([single]$x, [single]$y, [single]$d, [single]$d, 180, 90)
  $p.AddArc([single]($x + $w - $d), [single]$y, [single]$d, [single]$d, 270, 90)
  $p.AddArc([single]($x + $w - $d), [single]($y + $h - $d), [single]$d, [single]$d, 0, 90)
  $p.AddArc([single]$x, [single]($y + $h - $d), [single]$d, [single]$d, 90, 90)
  $p.CloseFigure()
  return $p
}
function Circle($g, $c, $x, $y, $r) { $g.FillEllipse((Brush $c), [single]($x - $r), [single]($y - $r), [single](2 * $r), [single](2 * $r)) }
function Smooth($g) {
  $g.SmoothingMode = [System.Drawing.Drawing2D.SmoothingMode]::AntiAlias
  $g.TextRenderingHint = [System.Drawing.Text.TextRenderingHint]::AntiAliasGridFit
  $g.PixelOffsetMode = [System.Drawing.Drawing2D.PixelOffsetMode]::HighQuality
}

# Text on the map, drawn as a path so it can carry the report's halo: a 4
# point outline in the colour behind it. x is the anchor ("start" or the
# middle), y the baseline, both in points.
$famUI = New-Object System.Drawing.FontFamily('Segoe UI')
function MapText($g, $s, $x, $y, $size, $bold, $color, $halo, $anchor) {
  if ([string]::IsNullOrEmpty($s)) { return }
  $st = [System.Drawing.FontStyle]::Regular
  if ($bold) { $st = [System.Drawing.FontStyle]::Bold }
  $asc = $size * $famUI.GetCellAscent($st) / $famUI.GetEmHeight($st)
  $fmt = New-Object System.Drawing.StringFormat([System.Drawing.StringFormat]::GenericTypographic)
  if ($anchor -ne 'start') { $fmt.Alignment = [System.Drawing.StringAlignment]::Center }
  $p = New-Object System.Drawing.Drawing2D.GraphicsPath
  $p.AddString([string]$s, $famUI, [int]$st, [single]$size, (New-Object System.Drawing.PointF([single]$x, [single]($y - $asc))), $fmt)
  if ($halo -ne $null) { $hp = Pen $halo 4; $g.DrawPath($hp, $p); $hp.Dispose() }
  $g.FillPath((Brush $color), $p)
  $p.Dispose()
}

# A cubic curve c (8 numbers): its point at t, the t where it ends cut
# points before its end, and its first part up to t (de Casteljau).
function Bz($c, $t) {
  $u = 1 - $t
  return @(($u * $u * $u * $c[0] + 3 * $u * $u * $t * $c[2] + 3 * $u * $t * $t * $c[4] + $t * $t * $t * $c[6]),
           ($u * $u * $u * $c[1] + 3 * $u * $u * $t * $c[3] + 3 * $u * $t * $t * $c[5] + $t * $t * $t * $c[7]))
}
function CutT($c, $cut) {
  $n = 64; $q = Bz $c 1; $len = 0.0
  for ($i = $n - 1; $i -ge 0; $i--) {
    $p = Bz $c ($i / $n)
    $len += [math]::Sqrt(($q[0] - $p[0]) * ($q[0] - $p[0]) + ($q[1] - $p[1]) * ($q[1] - $p[1]))
    if ($len -ge $cut) { return $i / $n }
    $q = $p
  }
  return 0
}
function SplitBz($c, $t) {
  function L($a, $b) { return @(($a[0] + ($b[0] - $a[0]) * $t), ($a[1] + ($b[1] - $a[1]) * $t)) }
  $p0 = @($c[0], $c[1]); $p1 = @($c[2], $c[3]); $p2 = @($c[4], $c[5]); $p3 = @($c[6], $c[7])
  $a = L $p0 $p1; $b = L $p1 $p2; $d = L $p2 $p3; $e = L $a $b; $g2 = L $b $d; $k = L $e $g2
  return @($p0[0], $p0[1], $a[0], $a[1], $e[0], $e[1], $k[0], $k[1])
}
function BzPath($c) {
  $p = New-Object System.Drawing.Drawing2D.GraphicsPath
  $p.AddBezier([single]$c[0], [single]$c[1], [single]$c[2], [single]$c[3], [single]$c[4], [single]$c[5], [single]$c[6], [single]$c[7])
  return $p
}
# The SVG arcs of the report's cloud, as GDI+ arcs (circles only).
function AddArcTo($path, $x1, $y1, $r, $large, $sweep, $x2, $y2) {
  $dx = ($x2 - $x1) / 2; $dy = ($y2 - $y1) / 2
  $d2 = $dx * $dx + $dy * $dy
  if ($r * $r -lt $d2) { $r = [math]::Sqrt($d2) }
  $h = [math]::Sqrt([math]::Max(0, $r * $r - $d2) / $d2)
  if ($large -eq $sweep) { $h = -$h }
  $cx = ($x1 + $x2) / 2 - $h * $dy; $cy = ($y1 + $y2) / 2 + $h * $dx
  $a1 = [math]::Atan2($y1 - $cy, $x1 - $cx) * 180 / [math]::PI
  $a2 = [math]::Atan2($y2 - $cy, $x2 - $cx) * 180 / [math]::PI
  $sw = $a2 - $a1
  if ($sweep -eq 1 -and $sw -lt 0) { $sw += 360 }
  if ($sweep -eq 0 -and $sw -gt 0) { $sw -= 360 }
  $path.AddArc([single]($cx - $r), [single]($cy - $r), [single](2 * $r), [single](2 * $r), [single]$a1, [single]$sw)
}
function CloudPath($x, $y, $s) {
  $p = New-Object System.Drawing.Drawing2D.GraphicsPath
  $pts = @(@(-70, 14), @(-62, -14), @(-22, -22), @(60, -8), @(62, 14))
  $rs = @(16, 22, 18, 14)
  for ($i = 0; $i -lt 4; $i++) {
    AddArcTo $p ($x + $pts[$i][0] * $s) ($y + $pts[$i][1] * $s) ($rs[$i] * $s) 0 1 ($x + $pts[$i + 1][0] * $s) ($y + $pts[$i + 1][1] * $s)
  }
  $p.CloseFigure()
  return $p
}

# Accessible children for the drawn map. Windows Forms only gives a control
# children of its own when its class says so, so the classes are made here,
# in memory (System.Reflection.Emit: no compiler and no file): each member
# Windows asks for calls a script block held in a static field.
$ab = [AppDomain]::CurrentDomain.DefineDynamicAssembly((New-Object System.Reflection.AssemblyName 'RosmarOpsMap'), [System.Reflection.Emit.AssemblyBuilderAccess]::Run)
$mb = $ab.DefineDynamicModule('RosmarOpsMap')
$allInst = [System.Reflection.BindingFlags]'Public,NonPublic,Instance'
$OP = [System.Reflection.Emit.OpCodes]
function Emit-Override($tb, [type]$base, [string]$name, [type[]]$params) {
  $bm = $base.GetMethod($name, $allInst, $null, $params, $null)
  if ($bm.ReturnType -eq [void]) { $ft = [System.Linq.Expressions.Expression]::GetActionType([type[]](@([object]) + $params)) }
  else { $ft = [System.Linq.Expressions.Expression]::GetFuncType([type[]](@([object]) + $params + @($bm.ReturnType))) }
  $fld = $tb.DefineField('F_' + $name, $ft, [System.Reflection.FieldAttributes]'Public,Static')
  $vis = 'Public'
  if ($bm.IsFamily) { $vis = 'Family' } elseif ($bm.IsFamilyOrAssembly) { $vis = 'Family' }
  $m = $tb.DefineMethod($name, [System.Reflection.MethodAttributes]($vis + ',Virtual,HideBySig'), $bm.ReturnType, $params)
  $il = $m.GetILGenerator()
  $il.Emit($OP::Ldsfld, $fld)
  $il.Emit($OP::Ldarg_0)
  for ($i = 1; $i -le $params.Count; $i++) { $il.Emit($OP::Ldarg_S, [byte]$i) }
  $il.Emit($OP::Callvirt, $ft.GetMethod('Invoke'))
  $il.Emit($OP::Ret)
  $tb.DefineMethodOverride($m, $bm)
}
function Set-Override([type]$t, [string]$name, [scriptblock]$sb) {
  $fd = $t.GetField('F_' + $name)
  $fd.SetValue($null, [System.Management.Automation.LanguagePrimitives]::ConvertTo($sb, $fd.FieldType))
}
$AOT = [System.Windows.Forms.AccessibleObject]
$CAOT = [System.Windows.Forms.Control+ControlAccessibleObject]
$accMembers = 'get_Name', 'get_Description', 'get_Role', 'get_State', 'get_Bounds', 'get_Parent', 'GetChildCount', 'GetFocused', 'GetSelected'
$tb = $mb.DefineType('RosmarOpsMapRoot', [System.Reflection.TypeAttributes]'Public,Class', $CAOT)
$ctor = $tb.DefineConstructor([System.Reflection.MethodAttributes]'Public', [System.Reflection.CallingConventions]::Standard, [type[]]@([System.Windows.Forms.Control]))
$il = $ctor.GetILGenerator()
$il.Emit($OP::Ldarg_0); $il.Emit($OP::Ldarg_1)
$il.Emit($OP::Call, $CAOT.GetConstructor([type[]]@([System.Windows.Forms.Control])))
$il.Emit($OP::Ret)
foreach ($n in $accMembers) { Emit-Override $tb $CAOT $n ([type[]]@()) }
Emit-Override $tb $CAOT 'GetChild' ([type[]]@([int]))
$rootT = $tb.CreateType()
$tb = $mb.DefineType('RosmarOpsMapItem', [System.Reflection.TypeAttributes]'Public,Class', $AOT)
[void]$tb.DefineField('Owner', [System.Windows.Forms.Control], [System.Reflection.FieldAttributes]'Public')
[void]$tb.DefineField('Index', [int], [System.Reflection.FieldAttributes]'Public')
[void]$tb.DefineField('Up', $AOT, [System.Reflection.FieldAttributes]'Public')
foreach ($n in $accMembers) { Emit-Override $tb $AOT $n ([type[]]@()) }
Emit-Override $tb $AOT 'GetChild' ([type[]]@([int]))
Emit-Override $tb $AOT 'DoDefaultAction' ([type[]]@())
$itemT = $tb.CreateType()
$tb = $mb.DefineType('RosmarOpsMapCanvas', [System.Reflection.TypeAttributes]'Public,Class', [System.Windows.Forms.Panel])
Emit-Override $tb ([System.Windows.Forms.Control]) 'CreateAccessibilityInstance' ([type[]]@())
Emit-Override $tb ([System.Windows.Forms.Control]) 'IsInputKey' ([type[]]@([System.Windows.Forms.Keys]))
$nm = $tb.DefineMethod('Notify', [System.Reflection.MethodAttributes]'Public,HideBySig', [void], [type[]]@([System.Windows.Forms.AccessibleEvents], [int]))
$il = $nm.GetILGenerator()
$il.Emit($OP::Ldarg_0); $il.Emit($OP::Ldarg_1); $il.Emit($OP::Ldarg_2)
$il.Emit($OP::Call, [System.Windows.Forms.Control].GetMethod('AccessibilityNotifyClients', $allInst, $null, [type[]]@([System.Windows.Forms.AccessibleEvents], [int]), $null))
$il.Emit($OP::Ret)
$canvasT = $tb.CreateType()
# Screenshots only: a form that Windows Forms does not shrink to the screen
# it is on, so the window is drawn at its real size even on a small screen
# (it calls Control.SetBoundsCore, past the clamp in Form.SetBoundsCore).
$shotFormT = $null
if ($shot) {
  $tb = $mb.DefineType('RosmarOpsShotForm', [System.Reflection.TypeAttributes]'Public,Class', [System.Windows.Forms.Form])
  [void]$tb.DefineDefaultConstructor([System.Reflection.MethodAttributes]::Public)
  $sbp = [type[]]@([int], [int], [int], [int], [System.Windows.Forms.BoundsSpecified])
  $sbm = $tb.DefineMethod('SetBoundsCore', [System.Reflection.MethodAttributes]'Family,Virtual,HideBySig', [void], $sbp)
  $il = $sbm.GetILGenerator()
  $il.Emit([System.Reflection.Emit.OpCodes]::Ldarg_0)
  for ($i = 1; $i -le 5; $i++) { $il.Emit([System.Reflection.Emit.OpCodes]::Ldarg_S, [byte]$i) }
  $il.Emit([System.Reflection.Emit.OpCodes]::Call, [System.Windows.Forms.Control].GetMethod('SetBoundsCore', [System.Reflection.BindingFlags]'NonPublic,Instance', $null, $sbp, $null))
  $il.Emit([System.Reflection.Emit.OpCodes]::Ret)
  $shotFormT = $tb.CreateType()
}
$notifyMI = [System.Windows.Forms.Control].GetMethod('AccessibilityNotifyClients', $allInst, $null, [type[]]@([System.Windows.Forms.AccessibleEvents], [int]), $null)
function Announce($ctrl) { try { [void]$notifyMI.Invoke($ctrl, @([System.Windows.Forms.AccessibleEvents]::NameChange, -1)) } catch { } }

# The map, as the program placed it, and the findings as cards.
$MapData = $cfg.map
$hasMap = ($MapData -ne $null) -and $MapData.available
$cards = @{}
$cardOrder = New-Object System.Collections.ArrayList
foreach ($c in @($cfg.cards)) { if ($c -ne $null) { $cards[$c.id] = $c; [void]$cardOrder.Add($c) } }
$script:choice = @{}
foreach ($c in $cardOrder) { $script:choice[$c.id] = [string]$c.state }
# The list's rows: one per problem, the findings one change fixes. A problem
# of one finding is that finding's own row.
$problems = New-Object System.Collections.ArrayList
$ProblemById = @{}
foreach ($p in @($cfg.problems)) {
  if ($p -eq $null) { continue }
  $fs = @(@($p.findings) | Where-Object { $_ -and $cards[$_] })
  if ($fs.Count -eq 0) { continue }
  $pr = @{ id = [string]$p.id; title = [string]$p.title; ntext = [string]$p.count; findings = $fs }
  $ProblemById[$pr.id] = $pr
  [void]$problems.Add($pr)
}
# Every finding in a row, also when the program sent no problems or left
# one out: such a finding is a row of its own.
$inProblem = @{}
foreach ($pr in $problems) { foreach ($x in $pr.findings) { $inProblem[$x] = 1 } }
foreach ($c in $cardOrder) {
  if ($inProblem[$c.id]) { continue }
  $pr = @{ id = ('one/' + $c.id); title = [string]$c.title; ntext = ''; findings = @($c.id) }
  $ProblemById[$pr.id] = $pr
  [void]$problems.Add($pr)
}
# What happened to a fix on each finding in this window: "done", "undone",
# or the refusal's code; and the program's text for it.
$script:fixState = @{}
$script:fixText = @{}
$keepRefusals = @('fix.refused.managed', 'fix.refused.link', 'fix.refused.format', 'fix.refused.outside_home')
$byHandRefusals = @('fix.refused.link', 'fix.refused.format', 'fix.refused.outside_home')
# A change that only lowers the exposure ("reduced") leaves its finding as
# it was: it is never drawn as fixed, whatever its Undo answers later.
$script:reduced = @{}
function IsDone($id) { if ($script:reduced[$id]) { return $false }; $s = $script:fixState[$id]; return ($s -eq 'done' -or $s -eq 'undo.refused' -or $s -eq 'undo.nothing') }
# "Fixable" (the blue dot, the chip and the header's count) is only a
# finding whose change makes it go away; one whose change only lowers the
# exposure has its button, under another name, and nothing else.
function CanFix($id) {
  $c = $cards[$id]
  if ($c -eq $null -or -not $c.fix -or -not $c.fixable) { return $false }
  if (IsDone $id) { return $false }
  return -not ($keepRefusals -contains $script:fixState[$id])
}

$NodeById = @{}
$LineById = @{}
$script:Lay = $null
$drawn = @()
if ($hasMap) {
  foreach ($n in @($MapData.agents)) { if ($n) { $NodeById[$n.id] = $n } }
  foreach ($n in @($MapData.outside)) { if ($n) { $NodeById[$n.id] = $n } }
  foreach ($g in @($MapData.groups)) { if ($g) { foreach ($n in @($g.items)) { if ($n) { $NodeById[$n.id] = $n } } } }
  foreach ($n in @($MapData.folded)) { if ($n) { $NodeById[$n.id] = $n } }
  $drawn = @($MapData.lines | Where-Object { $_ -ne $null })
  foreach ($d in $drawn) { $LineById[$d.id] = $d }
  if ($MapData.layout -ne $null) { $script:Lay = $MapData.layout.computer }
}
function NodeName($id) { $n = $NodeById[$id]; if ($n -eq $null) { return '' }; return [string]$n.label }
function Vis($id) { $v = $MapData.vis.$id; if ($v) { return [string]$v }; return [string]$id }
function LineFindings($did) { return @($MapData.line_findings.$did | Where-Object { $_ }) }
function FindingOf($id) { if ($hasMap) { return $MapData.findings.$id }; return $null }
# The drawn line a finding is on, or $null.
function LineOf($fid) {
  foreach ($d in $drawn) { if ((LineFindings $d.id) -contains $fid) { return $d.id } }
  return $null
}
$rank = @{ red = 0; amb = 1; ok = 2; '' = 3 }
function Worse($a, $b) { if ($rank[[string]$b] -lt $rank[[string]$a]) { return $b }; return $a }

# A line as it is now: its colour, whether it is fixed (green, dotted and
# cut) and whether it carries the blue dot. A line whose findings were all
# fixed here is drawn fixed; one with a finding still to fix keeps its blue
# dot.
function LineNow($d) {
  $fs = LineFindings $d.id
  $sev = [string]$d.sev; $fixed = [bool]$d.fixed; $dot = $false; $anyDone = $false; $pend = ''
  foreach ($id in $fs) {
    if (IsDone $id) { $anyDone = $true; continue }
    $fd = FindingOf $id
    $s = 'amb'; if ($fd -ne $null -and $fd.sev) { $s = [string]$fd.sev } elseif ($cards[$id] -ne $null) { $s = CardSev $cards[$id] }
    $pend = Worse $pend $s
    if (CanFix $id) { $dot = $true }
  }
  if ($anyDone) {
    if ($pend -eq '') { $sev = 'ok'; $fixed = $true } else { $sev = $pend; $fixed = $false }
  }
  if ($fixed) { $dot = $false }
  return @{ sev = $sev; fixed = ($fixed -and $sev -eq 'ok'); dot = $dot }
}
# An element's colour now: what the program said, unless something on it was
# fixed here, then the worst of what is left on it.
function NodeSev($n) {
  $sev = [string]$n.sev
  if ($script:fixState.Count -eq 0 -or ($sev -ne 'red' -and $sev -ne 'amb')) { return $sev }
  $w = ''
  foreach ($id in @($n.findings)) { if ($id -and -not (IsDone $id) -and $cards[$id]) { $w = Worse $w (CardSev $cards[$id]) } }
  foreach ($d in $drawn) {
    if ($d.from -eq $n.id -or $d.to -eq $n.id) { $ln = LineNow $d; if ($ln.sev -eq 'red' -or $ln.sev -eq 'amb') { $w = Worse $w $ln.sev } }
  }
  if ($w -eq '') { return 'ok' }
  return $w
}
function Reds($id) {
  $k = 0
  foreach ($d in $drawn) {
    if ($d.from -eq $id -or $d.to -eq $id) {
      foreach ($fid in (LineFindings $d.id)) { $fd = FindingOf $fid; if ($fd -and $fd.sev -eq 'red' -and -not (IsDone $fid)) { $k++ } }
    }
  }
  $n = $NodeById[$id]
  if ($n) { foreach ($fid in @($n.findings)) { $fd = FindingOf $fid; if ($fd -and $fd.sev -eq 'red' -and -not (IsDone $fid)) { $k++ } } }
  return $k
}

# The map's items in keyboard order: each agent from left to right followed
# by its lines (red, amber, fixed, fine), then the services, then each
# folder's elements row by row.
$script:items = New-Object System.Collections.ArrayList
function Pos($id) { if ($script:Lay -eq $null) { return $null }; return $script:Lay.pos.$id }
function Build-Items {
  $script:items.Clear()
  if (-not $hasMap -or $script:Lay -eq $null) { return }
  $ags = @($MapData.agents | Where-Object { $_ -and (Pos $_.id) } | Sort-Object { (Pos $_.id).x })
  foreach ($a in $ags) {
    [void]$script:items.Add(@{ type = 'node'; id = $a.id; kind = 'agent' })
    $ls = @($drawn | Where-Object { $_.from -eq $a.id -and $script:Lay.curves.($_.id) })
    $ls = @($ls | Sort-Object { $ln = LineNow $_; $r = 3; if ($ln.sev -eq 'red') { $r = 0 } elseif ($ln.sev -eq 'amb') { $r = 1 } elseif ($ln.fixed) { $r = 2 }; $r })
    foreach ($d in $ls) { [void]$script:items.Add(@{ type = 'line'; id = $d.id }) }
  }
  foreach ($n in @($MapData.outside)) { if ($n -and (Pos $n.id)) { [void]$script:items.Add(@{ type = 'node'; id = $n.id; kind = 'service' }) } }
  foreach ($g in @($MapData.groups)) {
    $its = @($g.items | Where-Object { $_ -and (Pos $_.id) } | Sort-Object { (Pos $_.id).y }, { (Pos $_.id).x })
    foreach ($n in $its) { [void]$script:items.Add(@{ type = 'node'; id = $n.id; kind = 'item' }) }
  }
}
function ItemIndex($type, $id) {
  for ($i = 0; $i -lt $script:items.Count; $i++) { if ($script:items[$i].type -eq $type -and $script:items[$i].id -eq $id) { return $i } }
  return -1
}
function ItemName($it) {
  if ($it.type -eq 'node') {
    $n = $NodeById[$it.id]
    $s = [string]$n.label
    if ($n.kicker) { $s += $mid + $n.kicker }
    return $s
  }
  $d = $LineById[$it.id]
  $ln = LineNow $d
  return (Fill (T 'map.level3.from') @{ from = (NodeName $d.from); to = (NodeName $d.to) }) + ': ' + (T ('map.sev.' + $ln.sev))
}
function ItemDesc($it) {
  if ($it.type -eq 'node') { $s = NodeSev $NodeById[$it.id]; if ($s) { return (T ('map.sev.' + $s)) }; return '' }
  $ln = LineNow $LineById[$it.id]
  if ($ln.fixed) { return (T 'guard.map.fixed') }
  if ($ln.dot) { return (T 'guard.map.fixable') }
  return ''
}

# Selection and keyboard focus on the map.
$script:sel = $null        # @{ type = 'node'|'line'|'finding'; id = ... }
$script:fi = -1            # the item with the keyboard focus
$script:hover = $null      # the item under the mouse
$script:introLine = $null  # the line "How to read the map" points at
function SelLine {
  if ($script:sel -eq $null) { return $null }
  if ($script:sel.type -eq 'line') { return $script:sel.id }
  if ($script:sel.type -eq 'finding') { return (LineOf $script:sel.id) }
  return $null
}
function LitSets {
  if ($script:sel -eq $null) { return $null }
  $nodes = @{}; $lines = @{}
  $keys = @()
  if ($script:sel.type -eq 'node') { $keys = @('n:' + $script:sel.id) }
  elseif ($script:sel.type -eq 'finding') { $keys = @('f:' + $script:sel.id) }
  elseif ($script:sel.type -eq 'problem') { $pr = $ProblemById[$script:sel.id]; if ($pr) { foreach ($x in $pr.findings) { $keys += ('f:' + $x) } } }
  else { foreach ($lid in @($LineById[$script:sel.id].lines)) { $keys += ('l:' + $lid) } }
  foreach ($k in $keys) {
    $s = $MapData.lit.$k
    if ($s) { foreach ($x in @($s.n)) { if ($x) { $nodes[[string]$x] = 1 } }; foreach ($x in @($s.l)) { if ($x) { $lines[[string]$x] = 1 } } }
  }
  if ($script:sel.type -eq 'node') { $nodes[(Vis $script:sel.id)] = 1 }
  $sl = SelLine
  if ($sl) { $lines[$sl] = 1; $d = $LineById[$sl]; $nodes[$d.from] = 1; $nodes[$d.to] = 1 }
  return @{ nodes = $nodes; lines = $lines }
}

# Drawing the map, in points: the same shapes, colours and widths as the
# report (map.js drawComputer), and the states of the window (chosen,
# keyboard focus, dimmed, fixed, fixable).
$script:hits = @()   # @{ index; kind = 'circle'|'rect'|'line'; ... } in points
function Ring($g, $it, $selected, $focused) {
  if (-not $selected -and -not $focused) { return }
  $sp = Pen $Colors.blue 2
  $dp = Dashed $Colors.blue 2 4 3
  $shape = $it.ring
  foreach ($k in @('sel', 'foc')) {
    if ($k -eq 'sel' -and -not $selected) { continue }
    if ($k -eq 'foc' -and -not $focused) { continue }
    $grow = 0; if ($k -eq 'foc' -and $selected) { $grow = 4 }
    $p = $sp; if ($k -eq 'foc') { $p = $dp }
    if ($shape.kind -eq 'circle') {
      $r = $shape.r + $grow
      $g.DrawEllipse($p, [single]($shape.x - $r), [single]($shape.y - $r), [single](2 * $r), [single](2 * $r))
    } else {
      $rp = RoundRect ($shape.x - $grow) ($shape.y - $grow) ($shape.w + 2 * $grow) ($shape.h + 2 * $grow) ($shape.rx + $grow)
      $g.DrawPath($p, $rp); $rp.Dispose()
    }
  }
}
function Paint-Map($g) {
  Smooth $g
  $g.Clear($Colors.white)
  $Ylay = $script:Lay
  if ($Ylay -eq $null) { return }
  $ClientWpt = [double]$Ylay.w; $top = [double]$Ylay.top; $Lx = [double]$Ylay.l; $Rx = [double]$Ylay.r; $pad = [double]$Ylay.pad; $bottom = [double]$Ylay.bottom
  $narrow = [bool]$Ylay.narrow
  $lit = LitSets
  $dimA = 0.18
  $hits = New-Object System.Collections.ArrayList
  $fr = RoundRect $Lx $top ($Rx - $Lx) ($bottom - $top) 16; $g.FillPath((Brush $Colors.ink), $fr)
  $gl = RoundRect ($Lx + 8) ($top + 8) ($Rx - $Lx - 16) ($bottom - $top - 16) 10; $g.FillPath((Brush $Colors.surface), $gl)
  $st = New-Object System.Drawing.Drawing2D.GraphicsPath
  $x0 = $ClientWpt / 2 - 40
  $st.AddPolygon([System.Drawing.PointF[]]@((New-Object System.Drawing.PointF([single]$x0, [single]$bottom)), (New-Object System.Drawing.PointF([single]($x0 - 12), [single]($bottom + 40))), (New-Object System.Drawing.PointF([single]($x0 + 92), [single]($bottom + 40))), (New-Object System.Drawing.PointF([single]($x0 + 80), [single]$bottom))))
  $g.FillPath((Brush $Colors.line), $st)
  $sb = RoundRect ($ClientWpt / 2 - 80) ($bottom + 40) 160 6 3; $g.FillPath((Brush $Colors.line), $sb)
  $dk = RoundRect ($Lx + $pad) ([double]$Ylay.dock_y) ($Rx - $Lx - 2 * $pad) ([double]$Ylay.dock_h) 18
  $g.FillPath((Brush $Colors.white), $dk); $g.DrawPath((Pen $Colors.line 1.5), $dk)
  $wins = @($Ylay.windows)
  foreach ($w in $wins) {
    if ($w -eq $null) { continue }
    $wp = RoundRect $w.x $w.y $w.w $w.h 8; $g.FillPath((Brush $Colors.white), $wp); $g.DrawPath((Pen $Colors.line 1.5), $wp)
    $bp = RoundRect $w.x $w.y $w.w 24 8; $g.FillPath((Brush $Colors.line), $bp)
  }
  if (@($MapData.groups).Count -eq 0) { MapText $g (T 'map.screen') ($ClientWpt / 2) ($top + $pad + 34) 12 $false $Colors.muted $null 'middle' }

  $selLine = SelLine
  foreach ($d in $drawn) {
    $c = $Ylay.curves.($d.id)
    if ($c -eq $null) { continue }
    $c = @($c | ForEach-Object { [double]$_ })
    $idx = ItemIndex 'line' $d.id
    $ln = LineNow $d
    $on = ($lit -eq $null) -or $lit.lines[$d.id]
    $a = 1.0; if (-not $on) { $a = $dimA }
    $isSel = ($selLine -eq $d.id)
    $isFoc = (($script:fi -eq $idx -and $script:canvas.Focused) -or ($script:introLine -eq $d.id))
    $w = 1.5; if ($ln.sev -eq 'red') { $w = 4 } elseif ($ln.sev -eq 'amb' -or $ln.fixed) { $w = 2.5 }
    if ($script:hover -eq $idx) { $w += 1 }
    $col = $Colors.grey
    if ($ln.fixed) { $col = $Colors.grn } elseif ($ln.sev -eq 'red') { $col = $Colors.red } elseif ($ln.sev -eq 'amb') { $col = $Colors.amb }
    $path = BzPath $c
    if ($ln.sev -eq 'red') { $hp = Pen (Alpha $Colors.red (0.13 * $a)) 10; $g.DrawPath($hp, $path) }
    $lw = $w
    if ($isFoc) {
      $g.DrawPath((Dashed (Alpha $Colors.blue $a) ($w + 16) 4 3), $path)
      $g.DrawPath((Pen $Colors.white ($w + 12)), $path)
    }
    if ($isSel) {
      $lw = $w + 2
      $g.DrawPath((Pen $Colors.blue ($w + 8)), $path)
      $g.DrawPath((Pen $Colors.white ($w + 4)), $path)
    }
    if ($ln.fixed) {
      $t = CutT $c 18
      $sub = BzPath (SplitBz $c $t)
      $fp = New-Object System.Drawing.Pen((Alpha $col $a), [single]$lw)
      $fp.DashPattern = [single[]]@((2.0 / $lw), (6.0 / $lw))
      $fp.DashCap = [System.Drawing.Drawing2D.DashCap]::Round
      $g.DrawPath($fp, $sub)
      $p = Bz $c $t; $u = 1 - $t
      $dx = 3 * $u * $u * ($c[2] - $c[0]) + 6 * $u * $t * ($c[4] - $c[2]) + 3 * $t * $t * ($c[6] - $c[4])
      $dy = 3 * $u * $u * ($c[3] - $c[1]) + 6 * $u * $t * ($c[5] - $c[3]) + 3 * $t * $t * ($c[7] - $c[5])
      $l = [math]::Sqrt($dx * $dx + $dy * $dy); if ($l -eq 0) { $l = 1 }
      $nx = -$dy / $l * 8; $ny = $dx / $l * 8
      $bar = New-Object System.Drawing.Pen((Alpha $Colors.grn $a), [single]3)
      $g.DrawLine($bar, [single]($p[0] - $nx), [single]($p[1] - $ny), [single]($p[0] + $nx), [single]($p[1] + $ny))
      $m = Bz $c 0.5
      $s = T 'guard.map.fixed'
      $tw = (TextW $s $Fonts.tag) / $f + 16
      $tp = RoundRect ($m[0] - $tw / 2) ($m[1] - 10) $tw 20 10
      $g.FillPath((Brush (Alpha $Colors.grnBg $a)), $tp); $g.DrawPath((Pen (Alpha $Colors.grn $a) 1), $tp)
      $sf = New-Object System.Drawing.Font('Segoe UI Semibold', [single]12, [System.Drawing.FontStyle]::Regular, [System.Drawing.GraphicsUnit]::Pixel)
      $fmt = New-Object System.Drawing.StringFormat; $fmt.Alignment = 'Center'; $fmt.LineAlignment = 'Center'
      $g.DrawString($s, $sf, (Brush (Alpha $Colors.grnTx $a)), (New-Object System.Drawing.RectangleF([single]($m[0] - $tw / 2), [single]($m[1] - 10), [single]$tw, [single]20)), $fmt)
    } else {
      $g.DrawPath((Pen (Alpha $col $a) $lw), $path)
    }
    if ($ln.dot) {
      $m = Bz $c 0.5
      Circle $g (Alpha $Colors.white $a) $m[0] $m[1] 10
      Circle $g (Alpha $Colors.blue $a) $m[0] $m[1] 8
      Circle $g (Alpha $Colors.white $a) $m[0] $m[1] 3
    }
    [void]$hits.Add(@{ index = $idx; kind = 'line'; path = $path; dot = $ln.dot; mid = (Bz $c 0.5) })
  }
  # The folders' names over the lines, so they stay readable.
  for ($i = 0; $i -lt $wins.Count; $i++) {
    $w = $wins[$i]; $gr = @($MapData.groups)[$i]
    if ($w -eq $null -or $gr -eq $null) { continue }
    MapText $g (Trunc $gr.label $w.tmax) ($w.x + 10) ($w.y + 17) 12 $false $Colors.muted $Colors.line 'start'
  }
  $nodeHits = New-Object System.Collections.ArrayList
  function NodeOn($id) { return ($lit -eq $null) -or $lit.nodes[$id] }
  function NodeSel($id) { return ($script:sel -ne $null -and $script:sel.type -eq 'node' -and (Vis $script:sel.id) -eq $id) }
  function Badge($x, $y, $k) { if ($k -le 0) { return }; Circle $g $Colors.red $x $y 9; MapText $g ([string]$k) $x ($y + 4) 11 $true $Colors.white $null 'middle' }
  # Services outside.
  foreach ($n in @($MapData.outside)) {
    $p = Pos $n.id; if ($n -eq $null -or $p -eq $null) { continue }
    $idx = ItemIndex 'node' $n.id
    $s = 0.75; if ($narrow) { $s = 0.55 }
    $sv = NodeSev $n; $a = 1.0; if (-not (NodeOn $n.id)) { $a = $dimA }
    $x = [double]$p.x; $y = [double]$p.y
    if ($n.kind -eq 'home') {
      $sh = New-Object System.Drawing.Drawing2D.GraphicsPath
      $sh.AddPolygon([System.Drawing.PointF[]]@((New-Object System.Drawing.PointF([single]($x - 34 * $s), [single]($y + 18 * $s))), (New-Object System.Drawing.PointF([single]($x - 34 * $s), [single]($y - 6 * $s))), (New-Object System.Drawing.PointF([single]$x, [single]($y - 30 * $s))), (New-Object System.Drawing.PointF([single]($x + 34 * $s), [single]($y - 6 * $s))), (New-Object System.Drawing.PointF([single]($x + 34 * $s), [single]($y + 18 * $s)))))
    } elseif ($n.kind -eq 'more') {
      $sh = New-Object System.Drawing.Drawing2D.GraphicsPath
      $sh.AddRectangle((New-Object System.Drawing.RectangleF([single]($x - 38 * $s), [single]($y - 18 * $s), [single](76 * $s), [single](36 * $s))))
    } else { $sh = CloudPath $x $y $s }
    $g.FillPath((Brush (Alpha (SevFill $sv) $a)), $sh)
    $op = Pen (Alpha (SevStroke $sv) $a) 2
    if ($n.kind -eq 'more') { $op.DashPattern = [single[]]@(2, 2) }
    $g.DrawPath($op, $sh)
    if ($n.kind -eq 'more') { MapText $g $n.label $x ($y + 5) 13 $true (Alpha (SevText $sv) $a) $null 'middle' }
    else { $lb = 20; if ($narrow) { $lb = 12 }; MapText $g (Trunc $n.label $lb) $x ($y + 34 * $s + 18) 13 $false $Colors.ink $Colors.white 'middle' }
    $it = @{ ring = @{ kind = 'circle'; x = $x; y = $y; r = (34 * $s + 10) } }
    Ring $g $it (NodeSel $n.id) ($script:fi -eq $idx -and $script:canvas.Focused)
    [void]$nodeHits.Add(@{ index = $idx; kind = 'circle'; x = $x; y = $y; r = (34 * $s + 10) })
  }
  # The folders' elements.
  foreach ($gr in @($MapData.groups)) {
    foreach ($n in @($gr.items)) {
      $p = Pos $n.id; if ($n -eq $null -or $p -eq $null) { continue }
      $idx = ItemIndex 'node' $n.id
      $r = 17; if ($narrow) { $r = 14 }
      $sv = NodeSev $n; $a = 1.0; if (-not (NodeOn $n.id)) { $a = $dimA }
      $x = [double]$p.x; $y = [double]$p.y
      if ($sv -eq 'red') { Circle $g (Alpha $Colors.red (0.16 * $a)) $x $y ($r * 1.8) } elseif ($sv -eq 'amb') { Circle $g (Alpha $Colors.amb (0.14 * $a)) $x $y ($r * 1.8) }
      $sh = New-Object System.Drawing.Drawing2D.GraphicsPath
      if ($n.kind -eq 'key') {
        $sh.AddPolygon([System.Drawing.PointF[]]@((New-Object System.Drawing.PointF([single]$x, [single]($y - $r))), (New-Object System.Drawing.PointF([single]($x + $r), [single]$y)), (New-Object System.Drawing.PointF([single]$x, [single]($y + $r))), (New-Object System.Drawing.PointF([single]($x - $r), [single]$y))))
      } elseif ($n.kind -eq 'file') {
        $sh.AddPolygon([System.Drawing.PointF[]]@((New-Object System.Drawing.PointF([single]($x - $r * 0.8), [single]($y - $r))), (New-Object System.Drawing.PointF([single]($x + $r * 0.35), [single]($y - $r))), (New-Object System.Drawing.PointF([single]($x + $r * 0.8), [single]($y - $r * 0.55))), (New-Object System.Drawing.PointF([single]($x + $r * 0.8), [single]($y + $r))), (New-Object System.Drawing.PointF([single]($x - $r * 0.8), [single]($y + $r)))))
      } else {
        $sh.AddRectangle((New-Object System.Drawing.RectangleF([single]($x - $r), [single]($y - $r * 0.75), [single](2 * $r), [single](1.5 * $r))))
      }
      $g.FillPath((Brush (Alpha (SevFill $sv) $a)), $sh)
      $op = Pen (Alpha (SevStroke $sv) $a) 2.5
      if ($n.kind -eq 'more') { $op.DashPattern = [single[]]@(1.6, 1.6); MapText $g ('+' + @($n.hidden).Count) $x ($y + 5) 13 $true (Alpha (SevText $sv) $a) $null 'middle' }
      $g.DrawPath($op, $sh)
      if (@($n.findings).Count -gt 0) { Badge ($x + $r) ($y - $r) (Reds $n.id) }
      $lb = 16; if ($narrow) { $lb = 11 }
      MapText $g (Trunc $n.label $lb) $x ($y + $r + 17) 13 $false $Colors.ink $Colors.white 'middle'
      $it = @{ ring = @{ kind = 'circle'; x = $x; y = $y; r = ($r + 8) } }
      Ring $g $it (NodeSel $n.id) ($script:fi -eq $idx -and $script:canvas.Focused)
      [void]$nodeHits.Add(@{ index = $idx; kind = 'circle'; x = $x; y = $y; r = ($r + 8) })
    }
  }
  # The agents in the bar.
  foreach ($n in @($MapData.agents)) {
    $p = Pos $n.id; if ($n -eq $null -or $p -eq $null) { continue }
    $idx = ItemIndex 'node' $n.id
    $r = 21; if ($narrow) { $r = 17 }
    $sv = NodeSev $n; $a = 1.0; if (-not (NodeOn $n.id)) { $a = $dimA }
    $x = [double]$p.x; $y = [double]$p.y
    if ($sv -eq 'red') { Circle $g (Alpha $Colors.red (0.16 * $a)) $x $y ($r * 1.8) } elseif ($sv -eq 'amb') { Circle $g (Alpha $Colors.amb (0.14 * $a)) $x $y ($r * 1.8) }
    $sh = RoundRect ($x - $r) ($y - $r) (2 * $r) (2 * $r) ($r * 0.35)
    $g.FillPath((Brush (Alpha (SevFill $sv) $a)), $sh)
    $op = Pen (Alpha (SevStroke $sv) $a) 2.5
    if ($n.kind -eq 'more') { $op.DashPattern = [single[]]@(1.6, 1.6) }
    $g.DrawPath($op, $sh)
    $in = [string]$n.short; if ($n.kind -eq 'more') { $in = '+' + @($n.hidden).Count }
    MapText $g $in $x ($y + 5) 13 $true (Alpha (SevText $sv) $a) $null 'middle'
    Badge ($x + $r * 0.85) ($y - $r * 0.85) (Reds $n.id)
    $lb = 16; if ($narrow) { $lb = 9 }
    MapText $g (Trunc $n.label $lb) $x ($y + $r + 16) 13 $false $Colors.ink $Colors.white 'middle'
    $it = @{ ring = @{ kind = 'rect'; x = ($x - $r - 6); y = ($y - $r - 6); w = (2 * $r + 12); h = (2 * $r + 12); rx = 14 } }
    Ring $g $it (NodeSel $n.id) ($script:fi -eq $idx -and $script:canvas.Focused)
    [void]$nodeHits.Add(@{ index = $idx; kind = 'rect'; x = ($x - $r - 6); y = ($y - $r - 6); w = (2 * $r + 12); h = (2 * $r + 12) })
  }
  $script:hits = @($nodeHits) + @($hits)
}
# The item under a point of the canvas (pixels), or -1: an element first,
# then the lines, the one drawn last first; a line is the curve widened to 18
# points outside the elements, and its blue dot with 12 points around it.
$hitPen = Pen $Colors.ink 18
function HitAt($px, $py) {
  $x = (Pt $px); $y = (Pt $py)
  foreach ($h in $script:hits) {
    if ($h.kind -eq 'circle') { if ((($x - $h.x) * ($x - $h.x) + ($y - $h.y) * ($y - $h.y)) -le ($h.r * $h.r)) { return $h.index } }
    elseif ($h.kind -eq 'rect') { if ($x -ge $h.x -and $x -le ($h.x + $h.w) -and $y -ge $h.y -and $y -le ($h.y + $h.h)) { return $h.index } }
  }
  $ls = @($script:hits | Where-Object { $_.kind -eq 'line' })
  for ($i = $ls.Count - 1; $i -ge 0; $i--) {
    $h = $ls[$i]
    if ($h.dot -and ((($x - $h.mid[0]) * ($x - $h.mid[0]) + ($y - $h.mid[1]) * ($y - $h.mid[1])) -le 144)) { return $h.index }
    if ($h.path.IsOutlineVisible([single]$x, [single]$y, $hitPen)) { return $h.index }
  }
  return -1
}
# An item's box on the canvas, in pixels, for scrolling it into view and for
# its accessible bounds.
function ItemBox($i) {
  if ($i -lt 0 -or $i -ge $script:items.Count -or $script:Lay -eq $null) { return (New-Object System.Drawing.Rectangle(0, 0, 0, 0)) }
  $it = $script:items[$i]
  if ($it.type -eq 'line') {
    $c = $script:Lay.curves.($it.id)
    $xs = @($c[0], $c[2], $c[4], $c[6]); $ys = @($c[1], $c[3], $c[5], $c[7])
    $x0 = ($xs | Measure-Object -Minimum).Minimum; $x1 = ($xs | Measure-Object -Maximum).Maximum
    $y0 = ($ys | Measure-Object -Minimum).Minimum; $y1 = ($ys | Measure-Object -Maximum).Maximum
    return (New-Object System.Drawing.Rectangle((Px ($x0 - 6)), (Px ($y0 - 6)), (Px ($x1 - $x0 + 12)), (Px ($y1 - $y0 + 12))))
  }
  $p = Pos $it.id
  $r = 34; if ($it.kind -eq 'agent') { $r = 30 } elseif ($it.kind -eq 'item') { $r = 26 }
  return (New-Object System.Drawing.Rectangle((Px ($p.x - $r)), (Px ($p.y - $r)), (Px (2 * $r)), (Px (2 * $r + 24))))
}

# The window: sizable, 1200 x 760 points when it fits, never under 760 x 560
# (or the whole working area on a smaller screen), centred on the cursor's
# screen and kept on top, as before.
if ($shotFormT) { $form = [Activator]::CreateInstance($shotFormT); $form.MaximumSize = New-Object System.Drawing.Size(6000, 6000) }
else { $form = New-Object System.Windows.Forms.Form }
Set-RosmarOpsWindowIdentity $form
$form.Text = $cfg.title
$form.AutoScaleMode = [System.Windows.Forms.AutoScaleMode]::None
$form.TopMost = $true
$form.FormBorderStyle = [System.Windows.Forms.FormBorderStyle]::Sizable
$form.MaximizeBox = $true
$form.MinimizeBox = $true
$form.StartPosition = [System.Windows.Forms.FormStartPosition]::Manual
$form.BackColor = $Colors.surface
$iconSet = $false
if ($cfg.icon -and (Test-Path -LiteralPath $cfg.icon)) {
  try { $ic0 = [System.Drawing.Icon]::ExtractAssociatedIcon($cfg.icon); if ($ic0 -ne $null) { $form.Icon = $ic0; $iconSet = $true } } catch { }
}
if (-not $iconSet -and $cfg.iconfallback -and (Test-Path -LiteralPath $cfg.iconfallback)) {
  try { $form.Icon = New-Object System.Drawing.Icon($cfg.iconfallback) } catch { }
}
$wa = [System.Windows.Forms.Screen]::FromPoint([System.Windows.Forms.Cursor]::Position).WorkingArea
$waW = Pt $wa.Width; $waH = Pt $wa.Height
$minW = [math]::Min(760, $waW); $minH = [math]::Min(560, $waH)
$iniW = [math]::Max($minW, [math]::Min(1200, $waW - 64)); $iniH = [math]::Max($minH, [math]::Min(760, $waH - 64))
if ($shot) {
  $minW = 760; $minH = 560; $iniW = 1200; $iniH = 760
  if ($shotSize -eq 'min') { $iniW = 760; $iniH = 560 }
}
$form.ClientSize = New-Object System.Drawing.Size((Px $iniW), (Px $iniH))
$frameW = $form.Width - $form.ClientSize.Width; $frameH = $form.Height - $form.ClientSize.Height
$form.MinimumSize = New-Object System.Drawing.Size(((Px $minW) + $frameW), ((Px $minH) + $frameH))
$form.Location = New-Object System.Drawing.Point(([int]($wa.X + ($wa.Width - $form.Width) / 2)), ([int]($wa.Y + ($wa.Height - $form.Height) / 2)))
if ($shot) { $form.Location = New-Object System.Drawing.Point($wa.X, $wa.Y) }

function DoubleBuffer($ctrl) {
  try { $ctrl.GetType().GetProperty('DoubleBuffered', $allInst).SetValue($ctrl, $true, $null) } catch { }
}
# A white card with a 1 point border and rounded corners, the surface colour
# around them. The border is the separator colour; the darker line colour is
# kept for the drawing inside the map.
function Paint-Card($s, $e, $r) {
  $g = $e.Graphics; Smooth $g
  $g.Clear($Colors.surface)
  $p = RoundRect 0.5 0.5 ($s.Width - 1) ($s.Height - 1) (Px $r)
  $g.FillPath((Brush $Colors.white), $p); $g.DrawPath((Pen $Colors.rule 1), $p)
}

# The map's card: its header, the map's room and the legend under it.
$cardMap = New-Object System.Windows.Forms.Panel
$cardMap.TabIndex = 0
DoubleBuffer $cardMap
$form.Controls.Add($cardMap)
$qLabel = New-Object System.Windows.Forms.Label
$qLabel.AutoSize = $false; $qLabel.AutoEllipsis = $true; $qLabel.UseMnemonic = $false
$qLabel.Font = $Fonts.q; $qLabel.ForeColor = $Colors.ink; $qLabel.BackColor = $Colors.white; $qLabel.Text = $cfg.q
$qLabel.TextAlign = [System.Drawing.ContentAlignment]::MiddleLeft
$cardMap.Controls.Add($qLabel)
$script:pillOn = $false
$countPill = New-Object System.Windows.Forms.Panel
$countPill.BackColor = $Colors.white
$countPill.AccessibleRole = [System.Windows.Forms.AccessibleRole]::StaticText
$countPill.Add_Paint({
  param($s, $e)
  $g = $e.Graphics; Smooth $g
  $p = RoundRect 0 0 ($s.Width - 1) ($s.Height - 1) (Px 14)
  $g.FillPath((Brush $Colors.tint), $p)
  Circle $g $Colors.blue ((Px 10) + (Px 5)) ($s.Height / 2) (Px 5)
  [System.Windows.Forms.TextRenderer]::DrawText($g, $s.AccessibleName, $Fonts.smallSemi, (New-Object System.Drawing.Rectangle(((Px 10) + (Px 10) + (Px 6)), 0, $s.Width, $s.Height)), $Colors.onTint, $vcenter)
})
$cardMap.Controls.Add($countPill)
$hole = New-Object System.Windows.Forms.Panel
$hole.BackColor = $Colors.white
$hole.AutoScroll = $true
$hole.TabIndex = 0
$cardMap.Controls.Add($hole)
$canvas = [Activator]::CreateInstance($canvasT)
$script:canvas = $canvas
$canvas.BackColor = $Colors.white
$canvas.TabStop = $true
$canvas.TabIndex = 0
$canvas.Location = New-Object System.Drawing.Point(0, 0)
DoubleBuffer $canvas
$hole.Controls.Add($canvas)
$unavail = New-Object System.Windows.Forms.Label
$unavail.AutoSize = $false; $unavail.Font = $Fonts.body; $unavail.ForeColor = $Colors.muted; $unavail.BackColor = $Colors.white
$unavail.TextAlign = [System.Drawing.ContentAlignment]::MiddleCenter; $unavail.UseMnemonic = $false
$unavail.Visible = $false
$hole.Controls.Add($unavail)
if (-not $hasMap) {
  $canvas.Visible = $false
  $unavail.Visible = $true
  if ($MapData -ne $null -and $MapData.unavailable) { $unavail.Text = [string]$MapData.unavailable }
}

# The legend: fixed under the map, out of its scrolling. Its samples are
# drawn on the card (hidden from screen readers); its texts are labels.
$legendDefs = @(
  @{ k = 'guard.legend.red'; s = 'red' }, @{ k = 'guard.legend.amber'; s = 'amb' }, @{ k = 'guard.legend.blue'; s = 'dot' },
  @{ k = 'guard.legend.green'; s = 'fix' }, @{ k = 'map.legend.ok'; s = 'ok' }
)
$legendLabels = @()
foreach ($d in $legendDefs) {
  $lb = New-Object System.Windows.Forms.Label
  $lb.AutoSize = $false; $lb.UseMnemonic = $false; $lb.Padding = New-Object System.Windows.Forms.Padding(0); $lb.Font = $Fonts.small; $lb.ForeColor = $Colors.muted; $lb.BackColor = $Colors.white
  $lb.Text = T $d.k; $lb.TextAlign = [System.Drawing.ContentAlignment]::MiddleLeft
  $cardMap.Controls.Add($lb)
  $legendLabels += $lb
}
$reopen = New-Object System.Windows.Forms.LinkLabel
$reopen.AutoSize = $false; $reopen.UseMnemonic = $false; $reopen.Font = $Fonts.linkSmall
# Its pressable height reaches into the legend row above; a transparent
# background lets that row's samples show through it.
$reopen.BackColor = [System.Drawing.Color]::Transparent
$reopen.Text = T 'guard.legend.reopen'
$reopen.LinkColor = $Colors.blue; $reopen.ActiveLinkColor = $Colors.blue; $reopen.VisitedLinkColor = $Colors.blue
$reopen.LinkBehavior = [System.Windows.Forms.LinkBehavior]::AlwaysUnderline
$reopen.TextAlign = [System.Drawing.ContentAlignment]::MiddleLeft
$reopen.TabStop = $true; $reopen.TabIndex = 1
$cardMap.Controls.Add($reopen)
$script:legendSamples = @()
$script:legendTop = 0
$cardMap.Add_Paint({
  param($s, $e)
  Paint-Card $s $e 16
  $g = $e.Graphics
  $g.DrawLine((Pen $Colors.rule 1), 1, (Px 44), $s.Width - 2, (Px 44))
  $g.DrawLine((Pen $Colors.rule 1), 1, $script:legendTop, $s.Width - 2, $script:legendTop)
  foreach ($sm in $script:legendSamples) {
    $x = $sm.x; $y = $sm.y + (Px 10)
    switch ($sm.s) {
      'red' { $g.DrawLine((New-Object System.Drawing.Pen($Colors.red, [single](Px 4))), $x, $y, $x + (Px 24), $y) }
      'amb' { $g.DrawLine((New-Object System.Drawing.Pen($Colors.amb, [single](Px 2.5))), $x, $y, $x + (Px 24), $y) }
      'ok' { $g.DrawLine((New-Object System.Drawing.Pen($Colors.grey, [single](Px 1.5))), $x, $y, $x + (Px 24), $y) }
      'dot' { Circle $g $Colors.blue ($x + (Px 12)) $y (Px 8); Circle $g $Colors.white ($x + (Px 12)) $y (Px 3) }
      'fix' {
        $dp = New-Object System.Drawing.Pen($Colors.grn, [single](Px 2.5)); $dp.DashPattern = [single[]]@(0.8, 2.4); $dp.DashCap = [System.Drawing.Drawing2D.DashCap]::Round
        $g.DrawLine($dp, $x, $y, $x + (Px 18), $y)
        $g.DrawLine((New-Object System.Drawing.Pen($Colors.grn, [single](Px 3))), $x + (Px 21), $y - (Px 7), $x + (Px 21), $y + (Px 7))
      }
    }
  }
})

# The panel's card and its scrolling content.
$cardPanel = New-Object System.Windows.Forms.Panel
$cardPanel.TabIndex = 1
DoubleBuffer $cardPanel
$cardPanel.Add_Paint({ param($s, $e) Paint-Card $s $e 16 })
$form.Controls.Add($cardPanel)
$pscroll = New-Object System.Windows.Forms.Panel
$pscroll.BackColor = $Colors.white
$pscroll.AutoScroll = $true
$pscroll.TabIndex = 0
$cardPanel.Controls.Add($pscroll)
$actions = New-Object System.Windows.Forms.Panel
$actions.BackColor = $Colors.white
$actions.TabIndex = 1

# The footer: today's tally, "Not now" and "Save".
$tally = New-Object System.Windows.Forms.Label
$tally.AutoSize = $false; $tally.UseMnemonic = $false; $tally.Font = $Fonts.small; $tally.ForeColor = $Colors.muted; $tally.BackColor = $Colors.surface
$tally.TextAlign = [System.Drawing.ContentAlignment]::MiddleLeft
$form.Controls.Add($tally)

# Buttons are drawn by hand to the specification (3.5): each keeps its
# look in a table its Paint reads.
function Paint-Btn($s, $e) {
  $st = $s.Tag
  $g = $e.Graphics; Smooth $g
  $bg = $s.Parent.BackColor
  $g.Clear($bg)
  $w = $s.Width; $h = $s.Height
  $on = ($s -is [System.Windows.Forms.CheckBox]) -and $s.Checked
  $fill = $Colors.white; $tx = $Colors.ink; $border = $Colors.ink; $bw = 1; $font = $Fonts.body; $dash = $false
  if ($st.kind -eq 'primary') { $fill = $Colors.ink; $tx = $Colors.white; $border = $Colors.ink; $font = $Fonts.bodySemi; if ($st.hover) { $fill = $Colors.body; $border = $Colors.body } }
  elseif ($st.kind -eq 'save') { $bw = 2; $font = $Fonts.bodySemi; if ($st.hover) { $fill = $Colors.surface } }
  else {
    # A secondary button's border is the control grey (3.6:1 on white); the
    # chosen one of a pair keeps the ink border, 2 points.
    $border = $Colors.grey
    if ($on) { $fill = $Colors.surface; $bw = 2; $border = $Colors.ink; $font = $Fonts.bodySemi } elseif ($st.hover) { $fill = $Colors.surface }
  }
  if (-not $s.Enabled) { $fill = $Colors.surface; $tx = $Colors.muted; $border = $Colors.grey; $bw = 1; $dash = $true; $font = $Fonts.body; if ($st.kind -eq 'primary') { $font = $Fonts.bodySemi } }
  $inset = (Px 4)
  $p = RoundRect ($inset + $bw / 2) ($inset + $bw / 2) ($w - 2 * $inset - $bw) ($h - 2 * $inset - $bw) (Px 10)
  $g.FillPath((Brush $fill), $p)
  $bp = New-Object System.Drawing.Pen($border, [single]$bw)
  if ($dash) { $bp.DashPattern = [single[]]@(3, 2) }
  $g.DrawPath($bp, $p)
  if ($s.Focused -and $s.Enabled) {
    $fp = RoundRect 1 1 ($w - 3) ($h - 3) ((Px 10) + 3)
    $g.DrawPath((New-Object System.Drawing.Pen($Colors.blue, [single]2)), $fp)
  }
  $tw = TextW $s.Text $font
  $x = [int](($w - $tw) / 2)
  if ($on) {
    $dotW = (Px 8) + (Px 8)
    $x = [int](($w - $tw - $dotW) / 2)
    Circle $g $Colors.ink ($x + (Px 4)) ($h / 2) (Px 4)
    $x += $dotW
  }
  [System.Windows.Forms.TextRenderer]::DrawText($g, $s.Text, $font, (New-Object System.Drawing.Rectangle($x, 0, ($tw + 2), $h)), $tx, $vcenter)
}
# A button 40 points high (48 with the room its focus ring needs), as wide
# as its text and padding; a toggle keeps room for its dot.
function New-Btn($text, $kind, $toggle) {
  if ($toggle) { $b = New-Object System.Windows.Forms.CheckBox; $b.Appearance = [System.Windows.Forms.Appearance]::Button; $b.AutoCheck = $true }
  else { $b = New-Object System.Windows.Forms.Button }
  $b.Text = $text; $b.UseMnemonic = $false
  $b.FlatStyle = [System.Windows.Forms.FlatStyle]::Flat
  $b.FlatAppearance.BorderSize = 0
  $b.BackColor = $Colors.white
  $b.Tag = @{ kind = $kind; hover = $false }
  $font = $Fonts.body; if ($kind -eq 'primary' -or $kind -eq 'save') { $font = $Fonts.bodySemi }
  $w = (TextW $text $font) + (Px 32)
  if ($toggle) { $w = (TextW $text $Fonts.bodySemi) + (Px 32) + (Px 16) }
  $b.Size = New-Object System.Drawing.Size(($w + (Px 8)), (Px 48))
  $b.Add_Paint({ param($s, $e) Paint-Btn $s $e })
  $b.Add_MouseEnter({ param($s, $e) $s.Tag.hover = $true; $s.Invalidate() })
  $b.Add_MouseLeave({ param($s, $e) $s.Tag.hover = $false; $s.Invalidate() })
  $b.Add_GotFocus({ param($s, $e) $s.Invalidate() })
  $b.Add_LostFocus({ param($s, $e) $s.Invalidate() })
  return $b
}
$no = New-Btn $cfg.no 'secondary' $false
$no.BackColor = $Colors.surface; $no.TabIndex = 2
$save = New-Btn $cfg.save 'save' $false
$save.BackColor = $Colors.surface; $save.TabIndex = 3
$form.Controls.Add($no); $form.Controls.Add($save)
$form.AcceptButton = $save
$form.CancelButton = $no

$script:anyRotatable = $false
foreach ($c in $cardOrder) { if ($c.rotatable) { $script:anyRotatable = $true } }
# A window opened on a finding to fix it (a rosmarops:// link) does not show
# the footer's tally, "Not now" and "Save" while there is nothing to save:
# no choice that differs from the one the window opened with.
function Show-Footer {
  $on = $true
  if ([string]$cfg.focus) {
    $on = $false
    foreach ($c in $cardOrder) { if ([string]$script:choice[$c.id] -ne [string]$c.state) { $on = $true; break } }
  }
  $tally.Visible = $on; $no.Visible = $on; $save.Visible = $on
}
function Update-Count {
  $na = 0; $nd = 0; $nr = 0
  foreach ($k in $script:choice.Keys) {
    if ($script:choice[$k] -eq 'accepted') { $na++ }
    elseif ($script:choice[$k] -eq 'dismissed') { $nd++ }
    elseif ($script:choice[$k] -eq 'rotated') { $nr++ }
  }
  Show-Footer
  if ($na -eq 0 -and $nd -eq 0 -and $nr -eq 0) { $tally.Text = $cfg.tally_none; return }
  if ($na -eq 1) { $ta = $cfg.tally_a_one } else { $ta = ($cfg.tally_a_other -replace '\{n\}', $na) }
  if ($nd -eq 1) { $td = $cfg.tally_d_one } else { $td = ($cfg.tally_d_other -replace '\{n\}', $nd) }
  $text = (($cfg.tally -replace '\{accepted\}', $ta) -replace '\{dismissed\}', $td)
  if ($script:anyRotatable) {
    if ($nr -eq 1) { $tr = $cfg.tally_r_one } else { $tr = ($cfg.tally_r_other -replace '\{n\}', $nr) }
    $text = $text + $mid + $tr
  }
  $tally.Text = $text
}
# The header's count of fixable findings; not drawn at 0.
function Update-Fixable {
  $n = 0
  foreach ($c in $cardOrder) { if (CanFix $c.id) { $n++ } }
  if ($n -eq 0) { $script:pillOn = $false; $countPill.Visible = $false; Place-Header; return }
  $s = Fill (T 'guard.map.count') @{ n = $n }
  if ($n -eq 1) { $s = T 'guard.map.count.one' }
  $countPill.AccessibleName = $s
  $script:pillOn = $true
  $countPill.Visible = $true
  Place-Header
  $countPill.Invalidate()
}

# The map's accessible children: one per item, in keyboard order.
$script:accRoot = $null
$script:accKids = @()
Set-Override $canvasT 'CreateAccessibilityInstance' {
  param($c)
  $script:accRoot = New-Object -TypeName $rootT.FullName -ArgumentList $c
  return $script:accRoot
}
function AccKid($i) {
  while ($script:accKids.Count -le $i) {
    $k = [Activator]::CreateInstance($itemT); $k.Owner = $script:canvas; $k.Index = $script:accKids.Count; $k.Up = $script:accRoot
    $script:accKids += $k
  }
  return $script:accKids[$i]
}
Set-Override $rootT 'get_Name' { param($a) T 'map.aria' }
Set-Override $rootT 'get_Description' { param($a) '' }
Set-Override $rootT 'get_Role' { param($a) [System.Windows.Forms.AccessibleRole]::Grouping }
Set-Override $rootT 'get_State' { param($a) $s = [System.Windows.Forms.AccessibleStates]::Focusable; if ($script:canvas.Focused) { $s = $s -bor [System.Windows.Forms.AccessibleStates]::Focused }; $s }
Set-Override $rootT 'get_Bounds' { param($a) $a.Owner.RectangleToScreen($a.Owner.ClientRectangle) }
Set-Override $rootT 'get_Parent' { param($a) $a.Owner.Parent.AccessibilityObject }
Set-Override $rootT 'GetChildCount' { param($a) $script:items.Count }
Set-Override $rootT 'GetChild' { param($a, $i) if ($i -ge 0 -and $i -lt $script:items.Count) { AccKid $i } else { $null } }
Set-Override $rootT 'GetFocused' { param($a) if ($script:canvas.Focused -and $script:fi -ge 0) { AccKid $script:fi } else { $null } }
Set-Override $rootT 'GetSelected' { param($a) $i = SelIndex; if ($i -ge 0) { AccKid $i } else { $null } }
Set-Override $itemT 'get_Name' { param($a) if ($a.Index -lt $script:items.Count) { ItemName $script:items[$a.Index] } else { '' } }
Set-Override $itemT 'get_Description' { param($a) if ($a.Index -lt $script:items.Count) { ItemDesc $script:items[$a.Index] } else { '' } }
Set-Override $itemT 'get_Role' { param($a) [System.Windows.Forms.AccessibleRole]::PushButton }
Set-Override $itemT 'get_State' {
  param($a)
  $s = [System.Windows.Forms.AccessibleStates]::Focusable -bor [System.Windows.Forms.AccessibleStates]::Selectable
  if ((SelIndex) -eq $a.Index) { $s = $s -bor [System.Windows.Forms.AccessibleStates]::Selected }
  if ($script:canvas.Focused -and $script:fi -eq $a.Index) { $s = $s -bor [System.Windows.Forms.AccessibleStates]::Focused }
  $s
}
Set-Override $itemT 'get_Bounds' { param($a) $a.Owner.RectangleToScreen((ItemBox $a.Index)) }
Set-Override $itemT 'get_Parent' { param($a) $a.Up }
Set-Override $itemT 'GetChildCount' { param($a) 0 }
Set-Override $itemT 'GetChild' { param($a, $i) $null }
Set-Override $itemT 'GetFocused' { param($a) $null }
Set-Override $itemT 'GetSelected' { param($a) $null }
Set-Override $itemT 'DoDefaultAction' { param($a) Choose-Item $a.Index }
$inputKeys = @([System.Windows.Forms.Keys]::Left, [System.Windows.Forms.Keys]::Right, [System.Windows.Forms.Keys]::Up, [System.Windows.Forms.Keys]::Down,
  [System.Windows.Forms.Keys]::Home, [System.Windows.Forms.Keys]::End, [System.Windows.Forms.Keys]::Enter, [System.Windows.Forms.Keys]::Space, [System.Windows.Forms.Keys]::Escape)
Set-Override $canvasT 'IsInputKey' { param($c, $k) $inputKeys -contains $k }

# The item the selection stands on: the chosen element, or the chosen line.
function SelIndex {
  if ($script:sel -eq $null) { return -1 }
  if ($script:sel.type -eq 'node') { return (ItemIndex 'node' (Vis $script:sel.id)) }
  $l = SelLine
  if ($l) { return (ItemIndex 'line' $l) }
  return -1
}
$canvas.Add_Paint({
  param($s, $e)
  $e.Graphics.ScaleTransform([single]$f, [single]$f)
  Paint-Map $e.Graphics
})
# Moving the keyboard focus inside the map: it scrolls the item into view
# and tells screen readers.
function Focus-Item($i) {
  if ($script:items.Count -eq 0) { return }
  if ($i -lt 0) { $i = $script:items.Count - 1 }
  if ($i -ge $script:items.Count) { $i = 0 }
  $script:fi = $i
  Show-Item $i
  $canvas.Invalidate()
  try { $canvas.Notify([System.Windows.Forms.AccessibleEvents]::Focus, $i) } catch { }
}
function Show-Item($i) {
  $b = ItemBox $i
  $top = -$hole.AutoScrollPosition.Y
  $vh = $hole.ClientSize.Height
  $m = Px 16
  $y = $top
  if ($b.Top - $m -lt $top) { $y = [math]::Max(0, $b.Top - $m) }
  elseif ($b.Bottom + $m -gt $top + $vh) { $y = $b.Bottom + $m - $vh }
  if ($y -ne $top) { $hole.AutoScrollPosition = New-Object System.Drawing.Point(0, [int]$y); Place-Intro }
}
# The first item the keyboard reaches: the chosen one, else the first line
# with a blue dot, else the first agent.
function Entry-Item {
  $i = SelIndex
  if ($i -ge 0) { return $i }
  for ($k = 0; $k -lt $script:items.Count; $k++) { $it = $script:items[$k]; if ($it.type -eq 'line' -and (LineNow $LineById[$it.id]).dot) { return $k } }
  return 0
}
$canvas.Add_GotFocus({ if ($script:fi -lt 0 -or -not $script:mouseFocus) { $script:fi = Entry-Item }; $script:mouseFocus = $false; Focus-Item $script:fi })
$canvas.Add_LostFocus({ $canvas.Invalidate() })
$canvas.Add_KeyDown({
  param($s, $e)
  $k = $e.KeyCode
  if ($k -eq 'Right' -or $k -eq 'Down') { Focus-Item ($script:fi + 1); $e.Handled = $true }
  elseif ($k -eq 'Left' -or $k -eq 'Up') { Focus-Item ($script:fi - 1); $e.Handled = $true }
  elseif ($k -eq 'Home') { Focus-Item 0; $e.Handled = $true }
  elseif ($k -eq 'End') { Focus-Item ($script:items.Count - 1); $e.Handled = $true }
  elseif ($k -eq 'Enter' -or $k -eq 'Space') { Choose-Item $script:fi; $e.Handled = $true; $e.SuppressKeyPress = $true }
  elseif ($k -eq 'Escape') {
    $e.Handled = $true; $e.SuppressKeyPress = $true
    if ($script:sel -ne $null) { Select-Thing $null } else { $no.PerformClick() }
  }
})
$script:mouseFocus = $false
$canvas.Add_MouseDown({
  param($s, $e)
  $i = HitAt $e.X $e.Y
  if ($i -ge 0) { $script:mouseFocus = $true; $script:fi = $i; [void]$canvas.Focus(); Choose-Item $i }
})
$canvas.Add_MouseMove({
  param($s, $e)
  $i = HitAt $e.X $e.Y
  $h = $null; if ($i -ge 0 -and $script:items[$i].type -eq 'line') { $h = $i }
  if ($h -ne $script:hover) { $script:hover = $h; $canvas.Invalidate() }
  if ($i -ge 0) { $canvas.Cursor = [System.Windows.Forms.Cursors]::Hand } else { $canvas.Cursor = [System.Windows.Forms.Cursors]::Default }
})
$canvas.Add_MouseLeave({ if ($script:hover -ne $null) { $script:hover = $null; $canvas.Invalidate() } })
function Choose-Item($i) {
  if ($i -lt 0 -or $i -ge $script:items.Count) { return }
  $it = $script:items[$i]
  Select-Thing @{ type = $it.type; id = $it.id }
}

# Placing the map for the room it has: the program places it again for the
# new width (only when the width changed), and the canvas takes its height;
# the vertical scroll bar appears only when the map is taller than its room,
# and then the map is placed for the room left beside the bar.
$vsb = [System.Windows.Forms.SystemInformation]::VerticalScrollBarWidth
$pins = Px 4
$script:mapW = 0
function Ask-Layout($wPt) {
  $w = [math]::Round($wPt, 1)
  if ([math]::Abs($w - $script:mapW) -lt 0.5 -and $script:Lay -ne $null) { return }
  $line = $null
  try {
    [Console]::Out.WriteLine('layout ' + $w.ToString([System.Globalization.CultureInfo]::InvariantCulture)); [Console]::Out.Flush()
    $line = [Console]::In.ReadLine()
  } catch { $line = $null }
  if ($line) {
    try {
      $y = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String($line.Trim())) | ConvertFrom-Json
      if ($y -ne $null -and $y.computer -ne $null) { $script:Lay = $y.computer; $script:mapW = $w }
    } catch { }
  }
}
function Fit-Map {
  if (-not $hasMap) { $unavail.Size = $hole.ClientSize; return }
  $hw = Pt $hole.Width
  $hh = $hole.Height
  Ask-Layout $hw
  if ($script:Lay -ne $null -and (Px $script:Lay.h) -gt $hh) { Ask-Layout ((Pt ($hole.Width - $vsb))) }
  if ($script:Lay -eq $null) { return }
  $cw = Px $script:Lay.w; $ch = Px $script:Lay.h
  if ($ch -gt $hh) { $cw = [math]::Min($cw, $hole.Width - $vsb) } else { $cw = [math]::Min($cw, $hole.Width) }
  $canvas.Size = New-Object System.Drawing.Size($cw, $ch)
  Build-Items
  if ($script:fi -ge $script:items.Count) { $script:fi = -1 }
  $canvas.Invalidate()
  Place-Intro
}

# The grid (1.2): 16 points around, the body 88 less than the window, 16
# between body and footer, the footer 40; the panel 400, 360 or 320 wide by
# the window's width, always beside the map.
function PanelW { $w = Pt $form.ClientSize.Width; if ($w -ge 1280) { return 400 }; if ($w -ge 1000) { return 360 }; return 320 }
function Place-Header {
  # The count sits at the right of the card's header (2.4), the question
  # takes the rest; it is placed from its own flag, since a control is not
  # Visible before the window is shown.
  $cw = $cardMap.Width
  $pw = 0
  if ($script:pillOn) {
    $pw = (Px 10) + (Px 10) + (Px 6) + (TextW $countPill.AccessibleName $Fonts.smallSemi) + (Px 12)
    $countPill.Bounds = New-Object System.Drawing.Rectangle(($cw - (Px 16) - $pw), [int](((Px 44) - (Px 28)) / 2), $pw, (Px 28))
  }
  $qw = $cw - (Px 32) - $pw; if ($pw -gt 0) { $qw -= (Px 12) }
  $qLabel.Bounds = New-Object System.Drawing.Rectangle((Px 16), 1, [math]::Max(10, $qw), ((Px 44) - 2))
}
# The legend's entries in rows that wrap: 20 between entries, 4 between
# rows, 20 high, and the link at the end of the last row.
function Place-Legend {
  $maxW = $cardMap.Width - (Px 32)
  $x = 0; $row = 0
  $pos = @()
  for ($i = 0; $i -lt $legendDefs.Count; $i++) {
    $tw = $legendLabels[$i].PreferredWidth
    $w = (Px 24) + (Px 8) + $tw
    if ($x -gt 0 -and $x + $w -gt $maxW) { $row++; $x = 0 }
    $pos += @{ x = $x; row = $row; tw = $tw; s = $legendDefs[$i].s }
    $x += $w + (Px 20)
  }
  $rw = $reopen.PreferredWidth
  if ($x -gt 0 -and $x + $rw -gt $maxW) { $row++; $x = 0 }
  $rows = $row + 1
  $h = (Px 12) + $rows * (Px 20) + ($rows - 1) * (Px 4) + (Px 12)
  $top = $cardMap.Height - 1 - $h
  $script:legendTop = $top
  $samples = @()
  for ($i = 0; $i -lt $pos.Count; $i++) {
    $p = $pos[$i]
    $y = $top + (Px 12) + $p.row * ((Px 20) + (Px 4))
    $samples += @{ x = ((Px 16) + $p.x); y = $y; s = $p.s }
    $legendLabels[$i].Bounds = New-Object System.Drawing.Rectangle(((Px 16) + $p.x + (Px 32)), $y, $p.tw, (Px 20))
  }
  $script:legendSamples = $samples
  # The link's pressable height is 44, centred on its row.
  $ry = $top + (Px 12) + $row * ((Px 20) + (Px 4))
  $reopen.Bounds = New-Object System.Drawing.Rectangle(((Px 16) + $x), ($ry + (Px 10) - (Px 22)), $rw, (Px 44))
  $reopen.BringToFront()
  return $h
}
function Do-Layout {
  $ClientWpt = Pt $form.ClientSize.Width; $ClientHpt = Pt $form.ClientSize.Height
  $pw = PanelW
  $bodyH = [math]::Max(100, $ClientHpt - 88)
  $cardW = $ClientWpt - 48 - $pw
  $cardMap.Bounds = New-Object System.Drawing.Rectangle((Px 16), (Px 16), (Px $cardW), (Px $bodyH))
  $cardPanel.Bounds = New-Object System.Drawing.Rectangle((Px (32 + $cardW)), (Px 16), (Px $pw), (Px $bodyH))
  Place-Header
  $lh = Place-Legend
  $holeTop = (Px 44) + 1
  $hole.Bounds = New-Object System.Drawing.Rectangle(1, $holeTop, ($cardMap.Width - 2), ($script:legendTop - $holeTop))
  $fy = Px (16 + $bodyH + 16)
  $save.Location = New-Object System.Drawing.Point(($form.ClientSize.Width - (Px 16) - $save.Width + (Px 4)), ($fy - (Px 4)))
  $no.Location = New-Object System.Drawing.Point(($save.Left - (Px 12) + (Px 8) - $no.Width), ($fy - (Px 4)))
  $tally.Bounds = New-Object System.Drawing.Rectangle((Px 16), $fy, [math]::Max(10, $no.Left - (Px 32)), (Px 40))
  # The scrolling content is 4 points wider on each side than the text, so
  # the buttons' focus margin fits and nothing reaches out to the left.
  $pscroll.Bounds = New-Object System.Drawing.Rectangle(((Px 20) - $pins), (Px 20), ($cardPanel.Width - (Px 40) + 2 * $pins), ($cardPanel.Height - (Px 40)))
  $cardMap.Invalidate(); $cardPanel.Invalidate()
}

# Paragraphs with their own line height, and pieces in another font (the
# bold label, the file in a fixed-width font on its tint): laid out line by
# line to the width, drawn by hand, read by screen readers as their text.
function Wrap-Runs($runs, $maxW, $lh) {
  # Words go on a line while the whole line, measured as one string, still
  # fits; each run's piece of a line is then drawn as one string, so the
  # spaces are the font's own.
  $lines = New-Object System.Collections.ArrayList
  $cur = New-Object System.Collections.ArrayList
  [void]$lines.Add($cur)
  # A run that ends in a space (a label before its text) passes it on.
  $pending = $false
  foreach ($r in $runs) {
    $paras = ([string]$r.t) -split "\n"
    for ($pi = 0; $pi -lt $paras.Count; $pi++) {
      if ($pi -gt 0) { $cur = New-Object System.Collections.ArrayList; [void]$lines.Add($cur) }
      if ($r.code) { $toks = @($paras[$pi]) } else { $toks = @([regex]::Matches($paras[$pi], '\s*\S+') | ForEach-Object { $_.Value }) }
      if ($pending -and $r.code) { if ($cur.Count -gt 0) { $cur[$cur.Count - 1].t += ' ' }; $pending = $false }
      if ($pending -and $toks.Count -gt 0) { $toks[0] = ' ' + $toks[0]; $pending = $false }
      foreach ($tok in $toks) {
        if ([string]::IsNullOrEmpty($tok)) { continue }
        $last = $null; if ($cur.Count -gt 0) { $last = $cur[$cur.Count - 1] }
        if ($last -ne $null -and $last.run -eq $r) { $try = $last.t + $tok } else { $try = $tok }
        if ($cur.Count -eq 0) { $try = $tok.TrimStart() }
        # The width of the line if the word goes on it.
        $lw = 0
        foreach ($fr in $cur) { if ($fr -ne $last -or $last.run -ne $r) { $lw += (SegW $fr.t $fr.run) } }
        $lw += (SegW $try $r)
        if ($cur.Count -gt 0 -and $lw -gt $maxW) {
          $cur = New-Object System.Collections.ArrayList; [void]$lines.Add($cur)
          [void]$cur.Add(@{ t = $tok.TrimStart(); run = $r })
        } elseif ($last -ne $null -and $last.run -eq $r -and $cur.Count -gt 0) {
          $last.t = $try
        } else {
          [void]$cur.Add(@{ t = $try; run = $r })
        }
      }
      if ($paras[$pi] -match '\s$') { $pending = $true }
    }
  }
  $frags = New-Object System.Collections.ArrayList
  for ($ln = 0; $ln -lt $lines.Count; $ln++) {
    $x = 0
    foreach ($fr in $lines[$ln]) {
      $w = SegW $fr.t $fr.run
      [void]$frags.Add(@{ t = $fr.t; x = $x; line = $ln; font = $fr.run.font; color = $fr.run.color; code = [bool]$fr.run.code; w = $w })
      $x += $w
    }
  }
  return @{ frags = $frags; lines = $lines.Count; lh = $lh }
}
# A piece of a line: the text's width, and for a file name the tint's 4
# points on each side.
function SegW($t, $r) { $w = TextW $t $r.font; if ($r.code) { $w += (Px 8) }; return $w }
function New-Runs($runs, $width, $lhPt) {
  $p = New-Object System.Windows.Forms.Panel
  $p.BackColor = $Colors.white
  $lay = Wrap-Runs $runs $width (Px $lhPt)
  $p.Size = New-Object System.Drawing.Size($width, [int]($lay.lines * $lay.lh))
  $txt = ''; foreach ($r in $runs) { $txt += [string]$r.t }
  $p.AccessibleName = $txt
  $p.AccessibleRole = [System.Windows.Forms.AccessibleRole]::StaticText
  $p.Tag = $lay
  $p.Add_Paint({
    param($s, $e)
    $g = $e.Graphics; Smooth $g
    $lay = $s.Tag
    foreach ($fr in $lay.frags) {
      $fh = $fr.font.Height
      $y = [int]($fr.line * $lay.lh + ($lay.lh - $fh) / 2)
      if ($fr.code) {
        $bp = RoundRect $fr.x ($y - (Px 1)) $fr.w ($fh + (Px 2)) (Px 4)
        $g.FillPath((Brush $Colors.code), $bp)
        [System.Windows.Forms.TextRenderer]::DrawText($g, $fr.t, $fr.font, (New-Object System.Drawing.Point(($fr.x + (Px 4)), $y)), $fr.color, $np)
      } else {
        [System.Windows.Forms.TextRenderer]::DrawText($g, $fr.t, $fr.font, (New-Object System.Drawing.Point($fr.x, $y)), $fr.color, $np)
      }
    }
  })
  return $p
}
function Para($text, $font, $color, $lhPt) { return (New-Runs @(@{ t = $text; font = $font; color = $color }) (InnerW) $lhPt) }
function InnerW { return $pscroll.ClientSize.Width - $vsb - 1 - 2 * $pins }

# The panel is rebuilt for each choice: blocks one under the other, 16
# apart, and the action buttons in their row, which stays at the panel's
# foot when it would fall out of view.
$script:py = 0
$script:tabi = 0
$script:focusTo = $null
function Clear-Panel {
  # The buttons' row is one panel kept for the window's life: it is taken
  # off its parent first, or, when it sat in the panel's flow, disposing the
  # panel's blocks would dispose it too, and every later row would keep its
  # room but never be drawn.
  if ($actions.Parent -ne $null) { $actions.Parent.Controls.Remove($actions) }
  $oldA = @($actions.Controls)
  $actions.Controls.Clear()
  foreach ($c in $oldA) { $c.Dispose() }
  $old = @($pscroll.Controls)
  $pscroll.Controls.Clear()
  foreach ($c in $old) { $c.Dispose() }
  $pscroll.AutoScrollPosition = New-Object System.Drawing.Point(0, 0)
  $pscroll.Height = $cardPanel.Height - (Px 40)
  $pscroll.AutoScrollMinSize = New-Object System.Drawing.Size(0, 0)
  $script:py = 0; $script:tabi = 0; $script:focusTo = $null
}
function Add-Block($ctrl, $gap) {
  if ($script:py -gt 0) { $script:py += (Px $gap) }
  $ctrl.Location = New-Object System.Drawing.Point($pins, $script:py)
  $ctrl.TabIndex = $script:tabi; $script:tabi++
  $pscroll.Controls.Add($ctrl)
  $script:py += $ctrl.Height
}
function CapsW($text) { $x = 0.0; foreach ($ch in $text.ToUpper().ToCharArray()) { $x += (CharW $ch $Fonts.caps) + (12 * 0.06 * $f) }; return $x - (12 * 0.06 * $f) }
function CapsLabel($text) {
  $p = New-Object System.Windows.Forms.Panel
  $p.BackColor = $Colors.white
  $p.Size = New-Object System.Drawing.Size((InnerW), (Px 16))
  $p.AccessibleName = $text; $p.AccessibleRole = [System.Windows.Forms.AccessibleRole]::StaticText
  $p.Tag = $text.ToUpper()
  $p.Add_Paint({
    param($s, $e)
    $g = $e.Graphics; Smooth $g
    $g.TextRenderingHint = [System.Drawing.Text.TextRenderingHint]::AntiAliasGridFit
    $x = 0.0
    $br = Brush $Colors.muted
    foreach ($ch in $s.Tag.ToCharArray()) {
      $g.DrawString([string]$ch, $Fonts.caps, $br, (New-Object System.Drawing.PointF([single]$x, 0)), $typo)
      $x += (CharW $ch $Fonts.caps) + (12 * 0.06 * $f)
    }
  })
  return $p
}
# A row of the list (3.3): a button with the severity dot, the title and, on
# the right, "Fixable" or "by hand".
function New-Row($text, $sev, $right, $act) {
  $b = New-Object System.Windows.Forms.Button
  $b.FlatStyle = [System.Windows.Forms.FlatStyle]::Flat; $b.FlatAppearance.BorderSize = 0
  $b.BackColor = $Colors.white; $b.UseMnemonic = $false
  $rtext = ''; $rfont = $Fonts.small; $rcol = $Colors.muted; $rdot = $false
  if ($right -eq 'fix') { $rtext = T 'guard.map.fixable'; $rfont = $Fonts.smallSemi; $rcol = $Colors.onTint; $rdot = $true }
  elseif ($right -eq 'hand') { $rtext = T 'guard.map.by_hand' }
  elseif ($right) { $rtext = [string]$right }
  $rw = 0; if ($rtext) { $rw = (TextW $rtext $rfont) + 2; if ($rdot) { $rw += (Px 14) } }
  $w = InnerW
  $colW = $w - (Px 12) - (Px 10) - $rw; if ($rw -gt 0) { $colW -= (Px 10) }
  $lay = Wrap-Runs @(@{ t = $text; font = $Fonts.body; color = $Colors.ink }) ($colW - (Px 8)) (Px (14 * 1.4))
  $h = [math]::Max((Px 44), [int]($lay.lines * $lay.lh) + (Px 22))
  $b.Size = New-Object System.Drawing.Size($w, $h)
  $b.Text = $text
  $b.AccessibleName = $text
  if ($rtext) { $b.AccessibleName = $text + ', ' + $rtext }
  $b.Tag = @{ lay = $lay; sev = $sev; rtext = $rtext; rfont = $rfont; rcol = $rcol; rdot = $rdot; rw = $rw; act = $act; hover = $false }
  $b.Add_Paint({
    param($s, $e)
    $t = $s.Tag
    $g = $e.Graphics; Smooth $g
    $bg = $Colors.white; if ($t.hover) { $bg = $Colors.surface }
    $g.Clear($bg)
    $g.DrawLine((Pen $Colors.rule 1), 0, 0, $s.Width, 0)
    $col = $Colors.grey; if ($t.sev -eq 'red') { $col = $Colors.red } elseif ($t.sev -eq 'amb') { $col = $Colors.amb }
    $ty = (Px 11)
    Circle $g $col ((Px 4) + (Px 6)) ($ty + $t.lay.lh / 2) (Px 6)
    foreach ($fr in $t.lay.frags) {
      $y = [int]($ty + $fr.line * $t.lay.lh + ($t.lay.lh - $fr.font.Height) / 2)
      [System.Windows.Forms.TextRenderer]::DrawText($g, $fr.t, $fr.font, (New-Object System.Drawing.Point(((Px 4) + (Px 12) + (Px 10) + $fr.x), $y)), $fr.color, $np)
    }
    if ($t.rtext) {
      $x = $s.Width - (Px 4) - $t.rw
      if ($t.rdot) { Circle $g $Colors.blue ($x + (Px 4)) ($ty + $t.lay.lh / 2) (Px 4); $x += (Px 14) }
      [System.Windows.Forms.TextRenderer]::DrawText($g, $t.rtext, $t.rfont, (New-Object System.Drawing.Rectangle($x, $ty, ($t.rw + 2), [int]$t.lay.lh)), $t.rcol, $vcenter)
    }
    if ($s.Focused) {
      $fp = RoundRect 1 2 ($s.Width - 3) ($s.Height - 4) (Px 6)
      $g.DrawPath((New-Object System.Drawing.Pen($Colors.blue, [single]2)), $fp)
    }
  })
  $b.Add_MouseEnter({ param($s, $e) $s.Tag.hover = $true; $s.Invalidate() })
  $b.Add_MouseLeave({ param($s, $e) $s.Tag.hover = $false; $s.Invalidate() })
  $b.Add_GotFocus({ param($s, $e) $s.Invalidate(); Keep-InView $s })
  $b.Add_LostFocus({ param($s, $e) $s.Invalidate() })
  $b.Add_Click({ param($s, $e) & $s.Tag.act })
  return $b
}
function Keep-InView($ctrl) {
  if ($ctrl.Parent -ne $pscroll) { return }
  $pscroll.ScrollControlIntoView($ctrl)
}
# Rows for findings: with a recipe first, then by severity; past five rows,
# the sixth is "+{n} more", which shows the rest.
function Finding-Rows($ids, $all) {
  $list = @($ids | Where-Object { $_ -and $cards[$_] } | Sort-Object { if (CanFix $_) { 0 } else { 1 } }, { if ((CardSev $cards[$_]) -eq 'red') { 0 } else { 1 } })
  $shown = $list
  if (-not $all -and $list.Count -gt 6) { $shown = $list[0..4] }
  foreach ($id in $shown) {
    $right = 'hand'; if (CanFix $id) { $right = 'fix' }
    $fid = $id
    $row = New-Row $cards[$id].title (CardSev $cards[$id]) $right ([scriptblock]::Create("Select-Thing @{ type = 'finding'; id = '" + ($fid -replace "'", "''") + "' }"))
    Add-Block $row 0
  }
  if ($shown.Count -lt $list.Count) {
    $script:moreIds = $ids
    $more = New-Row (Fill (T 'map.more') @{ n = ($list.Count - $shown.Count) }) '' '' { $script:moreAll = $true; Render-Panel; Focus-Row 5 }
    Add-Block $more 0
  }
}
# The worst level of a problem's findings.
function ProblemSev($pr) {
  foreach ($x in $pr.findings) { if ((CardSev $cards[$x]) -eq 'red') { return 'red' } }
  return 'amb'
}
# Rows for problems, in the report's order: a problem of several findings
# shows how many and opens them; a problem of one finding is its row, as
# before. Past five rows, the sixth is "+{n} more", which shows the rest.
function Problem-Rows($skip, $all) {
  $list = @($problems | Where-Object { -not ($_.findings.Count -eq 1 -and $_.findings[0] -eq $skip) })
  $shown = $list
  if (-not $all -and $list.Count -gt 6) { $shown = $list[0..4] }
  foreach ($pr in $shown) {
    if ($pr.findings.Count -eq 1) {
      $fid = $pr.findings[0]
      $right = 'hand'; if (CanFix $fid) { $right = 'fix' }
      $row = New-Row $cards[$fid].title (CardSev $cards[$fid]) $right ([scriptblock]::Create("Select-Thing @{ type = 'finding'; id = '" + ($fid -replace "'", "''") + "' }"))
    } else {
      $prid = $pr.id
      $row = New-Row $pr.title (ProblemSev $pr) $pr.ntext ([scriptblock]::Create("Select-Thing @{ type = 'problem'; id = '" + ($prid -replace "'", "''") + "' }"))
    }
    Add-Block $row 0
  }
  if ($shown.Count -lt $list.Count) {
    $more = New-Row (Fill (T 'map.more') @{ n = ($list.Count - $shown.Count) }) '' '' { $script:moreAll = $true; Render-Panel; Focus-Row 5 }
    Add-Block $more 0
  }
}
function Focus-Row($n) {
  $rows = @($pscroll.Controls | Where-Object { $_ -is [System.Windows.Forms.Button] })
  if ($n -lt $rows.Count) { [void]$rows[$n].Focus() }
}

# Choosing something on the map or in the list.
$script:moreAll = $false
$script:howOpen = $false
function Select-Thing($s) {
  $script:sel = $s
  $script:moreAll = $false
  $script:howOpen = $false
  $i = SelIndex
  if ($i -ge 0) { Show-Item $i }
  $canvas.Invalidate()
  Render-Panel
  if ($script:canvas.Focused) { try { $canvas.Notify([System.Windows.Forms.AccessibleEvents]::Selection, $i) } catch { } }
}

# The "before and after" pieces (3.2, point 4): two drawings of the agent
# and what it reaches, with the line as it is now and as it will be.
function New-Pieces {
  $p = New-Object System.Windows.Forms.Panel
  $p.BackColor = $Colors.white
  $hgt = 104; if ((PanelW) -le 320) { $hgt = 120 }
  $p.Size = New-Object System.Drawing.Size((InnerW), (Px $hgt))
  $p.AccessibleRole = [System.Windows.Forms.AccessibleRole]::None
  $p.Add_Paint({
    param($s, $e)
    $g = $e.Graphics; Smooth $g
    $pw = [int](($s.Width - (Px 8)) / 2)
    foreach ($k in 0, 1) {
      $x0 = $k * ($pw + (Px 8))
      $bp = RoundRect ($x0 + 0.5) 0.5 ($pw - 1) ($s.Height - 1) (Px 10)
      $g.FillPath((Brush $Colors.surface), $bp); $g.DrawPath((Pen $Colors.rule 1), $bp)
      $lab = T 'guard.map.before'; $lc = $Colors.redTx
      if ($k -eq 1) { $lab = T 'guard.map.after'; $lc = $Colors.grnTx }
      $tf = [System.Windows.Forms.TextFormatFlags]::WordBreak -bor $np
      $lr = New-Object System.Drawing.Rectangle(($x0 + (Px 8)), (Px 8), ($pw - (Px 16)), (Px 32))
      [System.Windows.Forms.TextRenderer]::DrawText($g, $lab, $Fonts.tag, $lr, $lc, $tf)
      $lh = [System.Windows.Forms.TextRenderer]::MeasureText($lab, $Fonts.tag, (New-Object System.Drawing.Size(($pw - (Px 16)), 0)), $tf).Height
      $avail = Pt ($pw - (Px 16))
      $sc = [math]::Min(1.0, $avail / 148.0)
      $dy = (Px 8) + $lh + (Px 6)
      $st = $g.Save()
      $g.TranslateTransform([single]($x0 + (Px 8)), [single]$dy)
      $g.ScaleTransform([single]($f * $sc), [single]($f * $sc))
      $ap = RoundRect 0 21 56 22 6
      $g.FillPath((Brush $Colors.white), $ap); $g.DrawPath((Pen $Colors.ink 1.5), $ap)
      $tp = RoundRect 108 21 40 22 6
      if ($k -eq 0) {
        $g.FillPath((Brush $Colors.redBg), $tp); $g.DrawPath((Pen $Colors.red 1.5), $tp)
        $g.DrawLine((Pen $Colors.red 4), 58, 32, 106, 32)
        Circle $g $Colors.white 82 32 7; Circle $g $Colors.blue 82 32 5.5; Circle $g $Colors.white 82 32 2
      } else {
        $g.FillPath((Brush $Colors.white), $tp); $g.DrawPath((Pen $Colors.muted 1.5), $tp)
        $dp = New-Object System.Drawing.Pen($Colors.grn, [single]2.5); $dp.DashPattern = [single[]]@(0.8, 2.4); $dp.DashCap = [System.Drawing.Drawing2D.DashCap]::Round
        $g.DrawLine($dp, 58, 32, 96, 32)
        $g.DrawLine((New-Object System.Drawing.Pen($Colors.grn, [single]3)), 99, 24, 99, 40)
      }
      $g.Restore($st)
    }
  })
  return $p
}
# A chip: 24 high, fully round, text 13 Semibold, an optional dot of 8.
function New-Chips($chips) {
  $p = New-Object System.Windows.Forms.Panel
  $p.BackColor = $Colors.white
  $p.Size = New-Object System.Drawing.Size((InnerW), (Px 24))
  $names = @(); foreach ($c in $chips) { $names += $c.t }
  $p.AccessibleName = ($names -join ', '); $p.AccessibleRole = [System.Windows.Forms.AccessibleRole]::StaticText
  $p.Tag = $chips
  $p.Add_Paint({
    param($s, $e)
    $g = $e.Graphics; Smooth $g
    $x = 0
    foreach ($c in $s.Tag) {
      $tw = TextW $c.t $Fonts.smallSemi
      $w = $tw + (Px 20); if ($c.dot) { $w += (Px 14) }
      $rp = RoundRect $x 0 $w ((Px 24) - 1) (Px 999)
      $g.FillPath((Brush $c.bg), $rp)
      if ($c.border) { $g.DrawPath((Pen $c.border 1), $rp) }
      $tx = $x + (Px 10)
      if ($c.dot) { Circle $g $Colors.blue ($tx + (Px 4)) ((Px 24) / 2) (Px 4); $tx += (Px 14) }
      [System.Windows.Forms.TextRenderer]::DrawText($g, $c.t, $Fonts.smallSemi, (New-Object System.Drawing.Rectangle($tx, 0, ($tw + 2), (Px 24))), $c.fg, $vcenter)
      $x += $w + (Px 8)
    }
  })
  return $p
}
# A box that says what happened (3.4): green when done, neutral otherwise;
# screen readers announce it.
function New-StatusBox($text, $done) {
  $inner = (InnerW) - (Px 28)
  $col = $Colors.ink; if ($done) { $col = $Colors.grnTx }
  $r = New-Runs @(@{ t = $text; font = $Fonts.body; color = $col }) $inner (14 * 1.45)
  $box = New-Object System.Windows.Forms.Panel
  $box.BackColor = $Colors.white
  $box.Size = New-Object System.Drawing.Size((InnerW), ($r.Height + (Px 24)))
  $r.Location = New-Object System.Drawing.Point((Px 14), (Px 12))
  $bg = $Colors.surface; $bd = $Colors.grey; if ($done) { $bg = $Colors.grnBg; $bd = $Colors.grn }
  $r.BackColor = $bg
  $box.Tag = @{ bg = $bg; bd = $bd }
  $box.AccessibleName = $text; $box.AccessibleRole = [System.Windows.Forms.AccessibleRole]::StaticText
  $box.Controls.Add($r)
  $box.Add_Paint({
    param($s, $e)
    $g = $e.Graphics; Smooth $g
    $p = RoundRect 0.5 0.5 ($s.Width - 1) ($s.Height - 1) (Px 10)
    $g.FillPath((Brush $s.Tag.bg), $p); $g.DrawPath((Pen $s.Tag.bd 1), $p)
  })
  return $box
}
function New-Link($text, $act) {
  $l = New-Object System.Windows.Forms.LinkLabel
  $l.AutoSize = $false; $l.UseMnemonic = $false; $l.Font = $Fonts.link; $l.BackColor = $Colors.white
  $l.Text = $text; $l.LinkColor = $Colors.blue; $l.ActiveLinkColor = $Colors.blue; $l.VisitedLinkColor = $Colors.blue
  $l.LinkBehavior = [System.Windows.Forms.LinkBehavior]::AlwaysUnderline
  $l.TextAlign = [System.Drawing.ContentAlignment]::MiddleLeft
  # The link takes the width it needs on one line, as the control itself
  # measures it, and wraps only when that is wider than the panel.
  $w = [math]::Min($l.PreferredWidth + 2, (InnerW))
  $h = [math]::Max((Px 44), $l.GetPreferredSize((New-Object System.Drawing.Size($w, 0))).Height)
  $l.Size = New-Object System.Drawing.Size($w, $h)
  $l.TabStop = $true
  $l.Add_LinkClicked($act)
  return $l
}

# The panel's levels (3.1).
function Render-Panel {
  $pscroll.SuspendLayout()
  Clear-Panel
  $s = $script:sel
  if ($s -eq $null) { Panel-All }
  elseif ($s.type -eq 'node') { Panel-Node $s.id }
  elseif ($s.type -eq 'problem') { Panel-Problem $s.id }
  elseif ($s.type -eq 'line') {
    $fs = @(LineFindings $s.id | Where-Object { $cards[$_] })
    if ($fs.Count -eq 1) { Panel-Finding $fs[0] } else { Panel-Line $s.id }
  }
  else { Panel-Finding $s.id }
  Place-Actions
  $pscroll.ResumeLayout()
  if ($script:focusTo -ne $null -and -not $script:canvas.Focused) { [void]$script:focusTo.Focus() }
}
function Panel-All {
  # What the review "Check it now" ran found, above everything.
  if ($cfg.checked) { Add-Block (New-StatusBox ([string]$cfg.checked) ([bool]$cfg.checked_fewer)) 16 }
  Add-Block (CapsLabel (T 'map.level1')) 0
  $u = 0; $r = 0
  foreach ($c in $cardOrder) { if ((CardSev $c) -eq 'red') { $u++ } else { $r++ } }
  Add-Block (Para (Fill (T 'map.level1.counts') @{ urgent = $u; review = $r }) $Fonts.title $Colors.ink (17 * 1.3)) 8
  Add-Block (Para $cfg.text $Fonts.body $Colors.body (14 * 1.45)) 8
  $script:py += (Px 16)
  Problem-Rows $null $script:moreAll
}
# The chosen problem: its title, "I accept it" and "Dismiss" for all its
# findings at once, and its findings, each of which opens as before. A
# button is pressed while every finding of the problem has its state; inside
# a finding, its own buttons still change that finding alone.
function Panel-Problem($prid) {
  $pr = $ProblemById[$prid]
  if ($pr -eq $null) { Panel-All; return }
  Add-Block (New-Chips @((SevChip (ProblemSev $pr)))) 0
  Add-Block (Para ([string]$pr.title) $Fonts.title $Colors.ink (17 * 1.3)) 16
  $acc = New-Btn $cfg.accept 'toggle' $true
  $dis = New-Btn $cfg.dismiss 'toggle' $true
  $acc.Tag.state = 'accepted'; $dis.Tag.state = 'dismissed'
  $grp = @($acc, $dis)
  foreach ($b in $grp) {
    $all = $true
    foreach ($x in $pr.findings) { if ($script:choice[$x] -ne $b.Tag.state) { $all = $false } }
    $b.Checked = $all
    $b.Tag.group = $grp; $b.Tag.ids = $pr.findings
    $b.Add_CheckedChanged({
      param($s, $e)
      if ($script:inToggle) { return }
      $script:inToggle = $true
      if ($s.Checked) {
        foreach ($o in $s.Tag.group) { if ($o -ne $s) { $o.Checked = $false; $o.Invalidate() } }
        foreach ($x in $s.Tag.ids) { $script:choice[$x] = $s.Tag.state }
      } else {
        foreach ($x in $s.Tag.ids) { if ($script:choice[$x] -eq $s.Tag.state) { $script:choice[$x] = '' } }
      }
      $script:inToggle = $false
      $s.Invalidate(); Update-Count
    })
  }
  $script:actionBtns = $grp
  $script:innerIds = $pr.findings
}
$script:innerIds = $null
function Panel-Node($id) {
  $n = $NodeById[$id]
  if ($n -eq $null) { Panel-All; return }
  Add-Block (CapsLabel ([string]$n.kicker)) 0
  Add-Block (Para ([string]$n.label) $Fonts.title $Colors.ink (17 * 1.3)) 8
  if ($n.sum) { Add-Block (Para ([string]$n.sum) $Fonts.body $Colors.body (14 * 1.45)) 8 }
  if ($n.kind -eq 'more') {
    Add-Block (CapsLabel (T 'map.level2.hidden')) 16
    foreach ($h in @($n.hidden)) {
      $m = $NodeById[$h]; if ($m -eq $null) { continue }
      Add-Block (New-Row ([string]$m.label) ([string]$m.sev) '' ([scriptblock]::Create("Select-Thing @{ type = 'node'; id = '" + ($h -replace "'", "''") + "' }"))) 0
    }
    return
  }
  Add-Block (CapsLabel (T 'map.level2.can')) 16
  $fids = @(); foreach ($x in @($n.findings)) { if ($x) { $fids += $x } }
  $vid = Vis $id
  $plain = @()
  foreach ($d in $drawn) {
    if ($d.from -ne $vid -and $d.to -ne $vid) { continue }
    $fs = @(LineFindings $d.id | Where-Object { $cards[$_] })
    if ($fs.Count -gt 0) { $fids += $fs } else { $plain += $d }
  }
  $fids = @($fids | Select-Object -Unique)
  if ($fids.Count -eq 0 -and $plain.Count -eq 0) { Add-Block (Para (T 'map.level2.none') $Fonts.body $Colors.body (14 * 1.45)) 8; return }
  Finding-Rows $fids $true
  foreach ($d in $plain) {
    $text = Fill (T 'map.level3.from') @{ from = (NodeName $d.from); to = (NodeName $d.to) }
    $did = $d.id
    Add-Block (New-Row $text ([string](LineNow $d).sev) '' ([scriptblock]::Create("Select-Thing @{ type = 'line'; id = '" + ($did -replace "'", "''") + "' }"))) 0
  }
}
function SevChip($sev) {
  if ($sev -eq 'red') { return @{ t = (T 'map.sev.red'); bg = $Colors.redBg; fg = $Colors.redTx } }
  if ($sev -eq 'ok') { return @{ t = (T 'map.sev.ok'); bg = $Colors.grnBg; fg = $Colors.grnTx } }
  return @{ t = (T 'map.sev.amb'); bg = $Colors.ambBg; fg = $Colors.ambTx }
}
function Panel-Line($did) {
  $d = $LineById[$did]
  $ln = LineNow $d
  Add-Block (New-Chips @((SevChip $ln.sev))) 0
  Add-Block (Para (Fill (T 'map.level3.from') @{ from = (NodeName $d.from); to = (NodeName $d.to) }) $Fonts.title $Colors.ink (17 * 1.3)) 8
  $fs = @(LineFindings $did | Where-Object { $cards[$_] })
  if ($fs.Count -gt 0) {
    Add-Block (CapsLabel (T 'map.line.findings')) 16
    Finding-Rows $fs $true
  } elseif ($MapData.line_text.$did) {
    Add-Block (Para ([string]$MapData.line_text.$did) $Fonts.body $Colors.body (14 * 1.45)) 8
  }
}
# The chosen finding (3.2) and what happened to its fix (3.4).
function Panel-Finding($fid) {
  $c = $cards[$fid]
  if ($c -eq $null) { Panel-All; return }
  $st = [string]$script:fixState[$fid]
  $done = IsDone $fid
  $chips = @()
  if ($done) { $chips += @{ t = (T 'guard.map.fixed'); bg = $Colors.grnBg; fg = $Colors.grnTx; border = $Colors.grn } }
  else {
    $chips += (SevChip (CardSev $c))
    if (CanFix $fid) { $chips += @{ t = (T 'guard.map.fixable'); bg = $Colors.tint; fg = $Colors.onTint; dot = $true } }
  }
  Add-Block (New-Chips $chips) 0
  Add-Block (Para ([string]$c.title) $Fonts.title $Colors.ink (17 * 1.3)) 16
  if (-not $done) {
    Add-Block (New-Runs @(@{ t = ([string]$cfg.what_label + ' '); font = $Fonts.bodySemi; color = $Colors.muted }, @{ t = [string]$c.what; font = $Fonts.body; color = $Colors.body }) (InnerW) (14 * 1.45)) 16
    # Why the finding still stands; after a change that left it standing,
    # the line goes under the box that says so.
    if ($c.why -and $st -ne 'reduced') { Add-Block (Para ([string]$c.why) $Fonts.body $Colors.body (14 * 1.45)) 16 }
    if ($c.applied) { Add-Block (Para ([string]$c.applied) $Fonts.body $Colors.body (14 * 1.45)) 16 }
    if ($c.fixable -and ((CanFix $fid) -or ($c.fix -and -not ($keepRefusals -contains $st)))) { Add-Block (New-Pieces) 16 }
    if ($st -eq 'undone' -and $script:fixText[$fid]) { $sb = New-StatusBox $script:fixText[$fid] $false; Add-Block $sb 16; $script:announce = $sb }
    if ($c.fix -and $st -ne 'reduced' -and -not ($keepRefusals -contains $st)) {
      $body = [string]$c.fix_body; $file = [string]$c.fix_file
      $runs = @()
      $k = -1; if ($file) { $k = $body.IndexOf($file) }
      if ($k -ge 0) {
        $runs += @{ t = $body.Substring(0, $k); font = $Fonts.body; color = $Colors.body }
        $runs += @{ t = $file; font = $Fonts.code; color = $Colors.ink; code = $true }
        $runs += @{ t = $body.Substring($k + $file.Length); font = $Fonts.body; color = $Colors.body }
      } else { $runs += @{ t = $body; font = $Fonts.body; color = $Colors.body } }
      Add-Block (New-Runs $runs (InnerW) (14 * 1.45)) 16
      # One more line under it: the one change fixes several findings, or
      # it does not remove this one.
      if ($c.fix_note) { Add-Block (Para ([string]$c.fix_note) $Fonts.body $Colors.body (14 * 1.45)) 16 }
    }
  }
  if ($st -and $st -ne 'undone' -and $script:fixText[$fid]) {
    $sb = New-StatusBox $script:fixText[$fid] ($st -eq 'done')
    Add-Block $sb 16
    $script:announce = $sb
  }
  if ($st -eq 'reduced' -and $c.why) { Add-Block (Para ([string]$c.why) $Fonts.body $Colors.body (14 * 1.45)) 16 }
  if ($byHandRefusals -contains $st) {
    $hl = New-Link (T 'guard.fix.how_by_hand') { $script:howOpen = -not $script:howOpen; Render-Panel; Focus-How }
    Add-Block $hl 8
    $script:focusTo = $hl
    $how = $null; $fd = FindingOf $fid; if ($fd) { $how = [string]$fd.how }
    if ($script:howOpen -and $how) {
      Add-Block (CapsLabel (T 'map.level3.fix')) 8
      Add-Block (Para $how $Fonts.body $Colors.body (14 * 1.45)) 8
    }
  }
  # The buttons, together.
  $btns = @()
  if ($done) {
    $u = New-Btn $cfg.undo 'secondary' $false
    $u.Enabled = ($st -eq 'done')
    Arm-Press $u 'undo' $fid
    $btns += $u
    if ($st -eq 'done') { $script:focusTo = $u }
    # "Check it now": the window closes, a review runs and the window opens
    # again on what it found.
    if ($st -eq 'done' -and $cfg.check) {
      $ck = New-Btn ([string]$cfg.check) 'secondary' $false
      Arm-Press $ck 'check' $fid
      $btns += $ck
    }
  } else {
    if ($st -eq 'reduced') {
      # The change is made and the finding stays: Undo, and the finding's
      # own choices as before.
      $u = New-Btn $cfg.undo 'secondary' $false
      Arm-Press $u 'undo' $fid
      $btns += $u
      $script:focusTo = $u
    } elseif ($c.fix) {
      $lbl = [string]$cfg.fix_button; if ($c.fix_label) { $lbl = [string]$c.fix_label }
      $fx = New-Btn $lbl 'primary' $false
      $fx.Enabled = -not ($keepRefusals -contains $st)
      Arm-Press $fx 'fix' $fid
      $btns += $fx
      if ($st -eq 'undone' -or $st -eq 'fix.refused.changed' -or $st -eq 'fix.refused.locked') { $script:focusTo = $fx }
    }
    $acc = New-Btn $cfg.accept 'toggle' $true
    $dis = New-Btn $cfg.dismiss 'toggle' $true
    $acc.Checked = ($script:choice[$fid] -eq 'accepted'); $dis.Checked = ($script:choice[$fid] -eq 'dismissed')
    $acc.Tag.state = 'accepted'; $dis.Tag.state = 'dismissed'
    $grp = @($acc, $dis)
    if ($c.rotatable -and -not $c.fix) {
      $rot = New-Btn $cfg.rotate 'toggle' $true
      $rot.Checked = ($script:choice[$fid] -eq 'rotated'); $rot.Tag.state = 'rotated'
      $grp = @($rot, $acc, $dis)
    }
    foreach ($b in $grp) {
      $b.Tag.group = $grp; $b.Tag.fid = $fid
      $b.Add_CheckedChanged({
        param($s, $e)
        if ($script:inToggle) { return }
        $script:inToggle = $true
        if ($s.Checked) { foreach ($o in $s.Tag.group) { if ($o -ne $s) { $o.Checked = $false; $o.Invalidate() } }; $script:choice[$s.Tag.fid] = $s.Tag.state }
        elseif ($script:choice[$s.Tag.fid] -eq $s.Tag.state) { $script:choice[$s.Tag.fid] = '' }
        $script:inToggle = $false
        $s.Invalidate(); Update-Count
      })
      $btns += $b
    }
    if ($st -eq 'fix.refused.managed') { $script:focusTo = $acc }
  }
  $script:actionBtns = $btns
  $script:sel.fid = $fid
  # The rest of the map: the other findings.
  $rest = @(); foreach ($o in $cardOrder) { if ($o.id -ne $fid) { $rest += $o.id } }
  if ($rest.Count -gt 0) {
    $script:restStart = $true
    $script:restSkip = $fid
  } else { $script:restStart = $false }
}
$script:inToggle = $false
$script:actionBtns = @()
$script:restStart = $false
$script:announce = $null
function Focus-How { foreach ($c in $pscroll.Controls) { if ($c -is [System.Windows.Forms.LinkLabel]) { [void]$c.Focus(); return } } }
# The buttons' row: in one row when they fit, else "Fix it" alone and the
# others under it; after them the separator and "Also on the map". When the
# row would fall under the panel, it stays at the panel's foot.
function Place-Actions {
  $btns = @($script:actionBtns)
  $script:actionBtns = @()
  if ($btns.Count -gt 0) {
    $inner = InnerW
    $ins = Px 4
    $sum = 0; foreach ($b in $btns) { $sum += $b.Width - 2 * $ins }; $sum += ($btns.Count - 1) * (Px 8)
    $x = 0; $y = 0
    $first = $true
    foreach ($b in $btns) {
      if (-not $first -and $sum -gt $inner -and $b -eq $btns[1] -and $btns[0].Tag.kind -eq 'primary') { $x = 0; $y += (Px 48) }
      $b.Location = New-Object System.Drawing.Point($x, $y)
      $x += $b.Width - 2 * $ins + (Px 8)
      $first = $false
      $actions.Controls.Add($b)
    }
    $actions.Size = New-Object System.Drawing.Size(($inner + 2 * $ins), ($y + (Px 48)))
    $tab = 0; foreach ($b in $btns) { $b.TabIndex = $tab; $tab++ }
    $script:py += (Px 12)
    $flowY = $script:py
    $fits = ($flowY + $actions.Height) -le $pscroll.ClientSize.Height
    if ($fits) {
      $actions.Location = New-Object System.Drawing.Point(($pins - $ins), $flowY)
      $actions.TabIndex = $script:tabi; $script:tabi++
      $pscroll.Controls.Add($actions)
      $script:py += $actions.Height
    } else {
      # Sticky: at the panel's foot, white, with 12 points of air above.
      $actions.Location = New-Object System.Drawing.Point(((Px 20) - $ins), ($cardPanel.Height - (Px 20) - $actions.Height + $ins))
      $actions.TabIndex = 1
      $cardPanel.Controls.Add($actions)
      $actions.BringToFront()
      $pscroll.Height = $actions.Top - (Px 12) - $pscroll.Top + $ins
    }
  } else {
    $pscroll.Height = $cardPanel.Height - (Px 40)
  }
  if ($script:innerIds -ne $null) {
    $innerF = $script:innerIds; $script:innerIds = $null
    $script:py += (Px 16)
    $isep = New-Object System.Windows.Forms.Panel
    $isep.BackColor = $Colors.rule; $isep.Size = New-Object System.Drawing.Size((InnerW), 1)
    Add-Block $isep 0
    $script:py += (Px 8)
    Finding-Rows $innerF $true
  }
  if ($script:restStart) {
    $script:restStart = $false
    $script:py += (Px 16)
    $sep = New-Object System.Windows.Forms.Panel
    $sep.BackColor = $Colors.rule; $sep.Size = New-Object System.Drawing.Size((InnerW), 1)
    Add-Block $sep 0
    Add-Block (CapsLabel (T 'guard.map.others')) 16
    $script:py += (Px 8)
    Problem-Rows $script:restSkip $script:moreAll
  }
  # Room at the end so the last row is not glued to the panel's edge.
  $pad = New-Object System.Windows.Forms.Panel
  $pad.Size = New-Object System.Drawing.Size(1, 1); $pad.Location = New-Object System.Drawing.Point(0, $script:py); $pad.TabStop = $false
  $pscroll.Controls.Add($pad)
  if ($script:announce -ne $null) {
    $ab = $script:announce; $script:announce = $null
    $pscroll.ScrollControlIntoView($ab)
    Announce $ab
  }
}

# "Fix it" and "Undo" are the only ways to change an agent's file, and only
# when the person presses the button: the button names its own finding, and
# acts only while it is alive, shown in its drawn row, wholly in view, for
# the finding the panel shows, and once it has been on screen for at least
# a double-click's time. A click that reaches it before the person could see
# it (the second half of a double click on a row, a button whose row was
# never drawn) does nothing.
function Arm-Press($b, $op, $fid) {
  $b.Tag.op = $op; $b.Tag.fid = $fid; $b.Tag.shownAt = $null
  $b.Add_Paint({ param($s, $e) if ($s.Tag.shownAt -eq $null -and $s.Visible) { $s.Tag.shownAt = [DateTime]::UtcNow } })
  $b.Add_Click({ param($s, $e) if (Press-Ok $s) { Send-Fix $s.Tag.op $s.Tag.fid } else { $script:pressRefused++ } })
}
$script:pressRefused = 0
function Press-Ok($b) {
  if ($b -eq $null -or $b.IsDisposed -or -not $b.IsHandleCreated -or -not $b.Visible -or -not $b.Enabled) { return $false }
  if ($actions.IsDisposed -or -not $actions.Visible -or -not $actions.IsHandleCreated -or $b.Parent -ne $actions) { return $false }
  $host2 = $actions.Parent
  if ($host2 -ne $pscroll -and $host2 -ne $cardPanel) { return $false }
  if ($script:sel -eq $null -or $script:sel.fid -ne $b.Tag.fid) { return $false }
  if ($b.Tag.shownAt -eq $null) { return $false }
  if (([DateTime]::UtcNow - $b.Tag.shownAt).TotalMilliseconds -lt [System.Windows.Forms.SystemInformation]::DoubleClickTime) { return $false }
  $r = $b.RectangleToScreen($b.ClientRectangle)
  $v = $host2.RectangleToScreen($host2.ClientRectangle)
  return $v.Contains($r)
}
# "Fix it" and "Undo" act at once, with no further question: the panel has
# already said which file changes and what (3.2, point 5). A capture with a
# made-up answer never reaches the program.
function Send-Fix($op, $fid) {
  if (-not $fid) { return }
  if ($op -eq 'check') {
    if ($shot -or $selftest) { return }
    $script:result = 'check'
    try { [Console]::Out.WriteLine('check'); [Console]::Out.Flush() } catch { }
    $form.Close()
    return
  }
  $line = $null
  if ($shot -and $shotReply) { $line = $shotReply }
  else {
    try { [Console]::Out.WriteLine($op + ' ' + $fid); [Console]::Out.Flush(); $line = [Console]::In.ReadLine() } catch { $line = $null }
  }
  $ans = $null
  if ($line) { try { $ans = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String($line.Trim())) | ConvertFrom-Json } catch { $ans = $null } }
  if ($ans -eq $null) { return }
  $state = [string]$ans.state
  if (-not $state -and -not $ans.text) { return }
  if (-not $state) { $state = 'error' }
  $script:fixState[$fid] = $state
  $script:fixText[$fid] = [string]$ans.text
  if ($state -eq 'reduced') { $script:reduced[$fid] = $true } elseif ($state -eq 'undone') { $script:reduced.Remove($fid) }
  # The other findings the same change fixed, or that its Undo put back.
  foreach ($x in @($ans.also)) {
    if ($x) { $script:fixState[[string]$x] = $state; $script:fixText[[string]$x] = [string]$ans.text }
  }
  $script:sel = @{ type = 'finding'; id = $fid; fid = $fid }
  $canvas.Invalidate()
  Update-Fixable
  Render-Panel
  if ($script:focusTo -eq $null) {
    $got = $false
    foreach ($b in $actions.Controls) { if ($b.Enabled -and $b.TabStop) { [void]$b.Focus(); $got = $true; break } }
    if (-not $got) { [void]$cardPanel.SelectNextControl($null, $true, $true, $true, $true) }
  }
}

# "How to read the map" (4.2): over the map, pointing at a real line, the
# first time and from the legend's link.
$intro = New-Object System.Windows.Forms.Panel
$intro.BackColor = $Colors.white
$intro.Visible = $false
$intro.AccessibleRole = [System.Windows.Forms.AccessibleRole]::Dialog
$intro.AccessibleName = T 'guard.intro.title'
$cardMap.Controls.Add($intro)
$introOk = New-Btn (T 'guard.intro.ok') 'primary' $false
$introOk.BackColor = $Colors.white
$script:introUp = $true
$script:introFrom = $null
# The line it points at (4.2): the first with the blue dot, else the first
# red one, else the first line, in the keyboard's order inside the map
# (each agent from left to right, then its lines).
function Intro-Target {
  $lines = @($script:items | Where-Object { $_.type -eq 'line' -and $script:Lay.curves.($_.id) })
  foreach ($it in $lines) { if ((LineNow $LineById[$it.id]).dot) { return $it.id } }
  foreach ($it in $lines) { if ((LineNow $LineById[$it.id]).sev -eq 'red') { return $it.id } }
  foreach ($it in $lines) { return $it.id }
  return $null
}
function Build-Intro {
  $intro.Controls.Clear()
  $holeWpt = Pt $hole.Width
  $w = [math]::Min(360, $holeWpt - 32)
  $iw = (Px $w) - (Px 40)
  $t = New-Runs @(@{ t = (T 'guard.intro.title'); font = $Fonts.title; color = $Colors.ink }) $iw (17 * 1.3)
  $b = New-Runs @(@{ t = (T 'guard.intro.body'); font = $Fonts.body; color = $Colors.body }) $iw (14 * 1.5)
  $t.Location = New-Object System.Drawing.Point((Px 20), ((Px 20) + (Px 10)))
  $b.Location = New-Object System.Drawing.Point((Px 20), ($t.Bottom + (Px 12)))
  $introOk.Location = New-Object System.Drawing.Point(((Px $w) - (Px 20) - $introOk.Width + (Px 4)), ($b.Bottom + (Px 12) - (Px 4)))
  $intro.Controls.Add($t); $intro.Controls.Add($b); $intro.Controls.Add($introOk)
  $intro.Size = New-Object System.Drawing.Size((Px $w), ($introOk.Bottom - (Px 4) + (Px 20) + (Px 10)))
}
function Place-Intro {
  if (-not $intro.Visible) { return }
  $did = $script:introLine
  if ($did -eq $null -or $script:Lay -eq $null) { return }
  $c = @($script:Lay.curves.$did | ForEach-Object { [double]$_ })
  $m = Bz $c 0.5
  $mx = $hole.Left + (Px $m[0]); $my = $hole.Top + (Px $m[1]) + $hole.AutoScrollPosition.Y
  $h = $intro.Height
  $below = ($my + (Px 10) + $h) -le ($hole.Top + $hole.Height)
  $script:introUp = $below
  $x = $mx - (Px 60)
  $x = [math]::Max($hole.Left + (Px 16), [math]::Min($x, $hole.Left + $hole.Width - (Px 16) - $intro.Width))
  $y = $my + (Px 10); if (-not $below) { $y = $my - (Px 10) - $h }
  $intro.Location = New-Object System.Drawing.Point([int]$x, [int]$y)
  $script:introTip = $mx - $x
  # Its shape: the card, always 10 points from the top and the foot, and
  # the tip in the zone that points at the line, nothing around.
  $bodyTop = (Px 10)
  $rg = RoundRect 0 $bodyTop $intro.Width ($h - (Px 20)) (Px 12)
  $tip = New-Object System.Drawing.Drawing2D.GraphicsPath
  $tx = [math]::Max((Px 22), [math]::Min($script:introTip, $intro.Width - (Px 22)))
  if ($below) { $tip.AddPolygon([System.Drawing.PointF[]]@((New-Object System.Drawing.PointF([single]($tx - (Px 10)), [single]((Px 10) + 1))), (New-Object System.Drawing.PointF([single]$tx, 0)), (New-Object System.Drawing.PointF([single]($tx + (Px 10)), [single]((Px 10) + 1))))) }
  else { $tip.AddPolygon([System.Drawing.PointF[]]@((New-Object System.Drawing.PointF([single]($tx - (Px 10)), [single]($h - (Px 10) - 1))), (New-Object System.Drawing.PointF([single]$tx, [single]$h)), (New-Object System.Drawing.PointF([single]($tx + (Px 10)), [single]($h - (Px 10) - 1))))) }
  $reg = New-Object System.Drawing.Region($rg); $reg.Union($tip)
  $intro.Region = $reg
  $intro.Tag = @{ body = $rg; tip = $tip; top = $bodyTop }
  $intro.BringToFront()
  $intro.Invalidate()
}
$intro.Add_Paint({
  param($s, $e)
  $g = $e.Graphics; Smooth $g
  $t = $s.Tag; if ($t -eq $null) { return }
  $g.FillPath((Brush $Colors.white), $t.body)
  $g.DrawPath((New-Object System.Drawing.Pen($Colors.blue, [single](Px 2))), $t.body)
  $g.FillPath((Brush $Colors.blue), $t.tip)
})
function Open-Intro($from) {
  if (-not $hasMap -or $script:Lay -eq $null) { return }
  $script:introLine = Intro-Target
  if ($script:introLine -eq $null) { return }
  $script:introFrom = $from
  Build-Intro
  $intro.Visible = $true
  $i = ItemIndex 'line' $script:introLine
  if ($i -ge 0) { Show-Item $i }
  Place-Intro
  $form.CancelButton = $null
  $canvas.Invalidate()
  [void]$introOk.Focus()
}
function Close-Intro {
  if (-not $intro.Visible) { return }
  $intro.Visible = $false
  $form.CancelButton = $no
  $line = $script:introLine
  $script:introLine = $null
  if (-not $cfg.intro_seen -and -not $shot -and -not $selftest) {
    try { [Console]::Out.WriteLine('intro_seen'); [Console]::Out.Flush(); [void][Console]::In.ReadLine() } catch { }
    $cfg.intro_seen = $true
  }
  if ($script:introFrom -eq 'link') { [void]$reopen.Focus() }
  else {
    $i = ItemIndex 'line' $line
    if ($i -ge 0) { $script:fi = $i; $script:mouseFocus = $true }
    [void]$canvas.Focus()
  }
  $canvas.Invalidate()
}
$introOk.Add_Click({ Close-Intro })
$introOk.Add_KeyDown({ param($s, $e) if ($e.KeyCode -eq 'Escape') { $e.Handled = $true; Close-Intro } })
$introOk.Add_Leave({ if ($intro.Visible) { [void]$form.BeginInvoke([Action]{ if ($intro.Visible) { [void]$introOk.Focus() } }) } })
$reopen.Add_LinkClicked({ Open-Intro 'link' })

$script:result = 'cancel'
$save.Add_Click({
  $dis = @(); $acc = @(); $rot = @()
  foreach ($k in $script:choice.Keys) {
    if ($script:choice[$k] -eq 'dismissed') { $dis += $k }
    elseif ($script:choice[$k] -eq 'accepted') { $acc += $k }
    elseif ($script:choice[$k] -eq 'rotated') { $rot += $k }
  }
  $script:result = 'save'
  if (-not $shot -and -not $selftest) {
    [Console]::Out.WriteLine('save')
    [Console]::Out.WriteLine([string]::Join(' ', $dis))
    [Console]::Out.WriteLine([string]::Join(' ', $acc))
    [Console]::Out.WriteLine([string]::Join(' ', $rot))
    [Console]::Out.Flush()
  }
  $form.Close()
})
$no.Add_Click({ $form.Close() })

# Resizing lays everything out again at once and places the map again for
# its new width 120 ms after the last change.
$relayout = New-Object System.Windows.Forms.Timer
$relayout.Interval = 120
$relayout.Add_Tick({ $relayout.Stop(); Fit-Map; Render-Panel })
$script:ready = $false
$form.Add_Resize({
  if (-not $script:ready -or $form.WindowState -eq 'Minimized') { return }
  Do-Layout
  $relayout.Stop(); $relayout.Start()
})
$hole.Add_Scroll({ Place-Intro })
$hole.Add_MouseWheel({ Place-Intro })

Update-Count
Update-Fixable
Do-Layout
$form.Add_Shown({
  Fit-Map
  Render-Panel
  # A rosmarops:// link opens the window on its finding, with the panel
  # that says which file changes and what. Choosing it changes nothing.
  $focusId = [string]$cfg.focus
  if ($focusId -and $cards[$focusId] -ne $null) { Select-Thing @{ type = 'finding'; id = $focusId } }
  $script:ready = $true
  $form.Activate()
  if (-not $cfg.intro_seen -or $shotState -eq 'intro') { Open-Intro 'first' } else { [void]$canvas.Focus() }
})

# Capture: the window drawn into a bitmap (DrawToBitmap), so the whole
# client area is captured even where it is larger than the runner's screen;
# only the client area is kept.
function Capture-Client($path) {
  $form.Refresh(); [System.Windows.Forms.Application]::DoEvents()
  Start-Sleep -Milliseconds 300
  $all = New-Object System.Drawing.Bitmap($form.Width, $form.Height)
  $form.DrawToBitmap($all, (New-Object System.Drawing.Rectangle(0, 0, $form.Width, $form.Height)))
  $o = $form.PointToScreen([System.Drawing.Point]::Empty)
  $dx = $o.X - $form.Left; $dy = $o.Y - $form.Top
  $bmp = $all.Clone((New-Object System.Drawing.Rectangle($dx, $dy, $form.ClientSize.Width, $form.ClientSize.Height)), $all.PixelFormat)
  # DrawToBitmap does not keep the order of overlapping children, so what
  # lies on top (the first-time explanation, the actions held at the
  # panel's foot) is drawn again over the capture, inside its own shape.
  if ($intro.Visible) { Overlay $bmp $intro }
  if ($actions.Parent -eq $cardPanel) { Overlay $bmp $actions }
  $bmp.Save($path, [System.Drawing.Imaging.ImageFormat]::Png)
  $bmp.Dispose(); $all.Dispose()
}
function Overlay($bmp, $ctrl) {
  if ($ctrl.Width -le 0 -or $ctrl.Height -le 0) { return }
  $one = New-Object System.Drawing.Bitmap($ctrl.Width, $ctrl.Height)
  $ctrl.DrawToBitmap($one, (New-Object System.Drawing.Rectangle(0, 0, $ctrl.Width, $ctrl.Height)))
  $p = $form.PointToClient($ctrl.PointToScreen([System.Drawing.Point]::Empty))
  $g = [System.Drawing.Graphics]::FromImage($bmp)
  if ($ctrl.Region -ne $null) { $r = $ctrl.Region.Clone(); $r.Translate($p.X, $p.Y); $g.Clip = $r }
  $g.DrawImage($one, $p.X, $p.Y)
  $g.Dispose(); $one.Dispose()
}
# The layout checks the self-test and every capture print: the count in
# the header clear of the question, every legend text whole and inside the
# card, nothing in the panel wider than it (no horizontal bar), and every
# action button whole inside its row.
function RectOf($c) { return (New-Object System.Drawing.Rectangle($c.Left, $c.Top, $c.Width, $c.Height)) }
function Layout-Checks {
  $chip = $true
  if ($script:pillOn) {
    $pr = RectOf $countPill
    $chip = (-not $pr.IntersectsWith((RectOf $qLabel))) -and ($pr.Bottom -le (Px 44)) -and ($pr.Right -le $cardMap.Width - (Px 16) + 1) -and ($pr.Left -gt $qLabel.Left)
  }
  $leg = $true
  $all = @($legendLabels) + @($reopen)
  foreach ($lb in $all) {
    if ($lb.PreferredWidth -gt $lb.Width -or $lb.Right -gt $cardMap.Width - (Px 16) + 1 -or $lb.Bottom -gt $cardMap.Height -or $lb.Top -lt $script:legendTop) { $leg = $false }
  }
  for ($i = 0; $i -lt $script:legendSamples.Count; $i++) {
    $sm = $script:legendSamples[$i]
    foreach ($lb in $all) {
      # The link's text sits in the middle 20 of its 44 pressable height.
      $top = $lb.Top; $bot = $lb.Bottom
      if ($lb -eq $reopen) { $top = $lb.Top + (Px 12); $bot = $top + (Px 20) }
      if ($lb.Left -lt $sm.x + (Px 24) -and $lb.Right -gt $sm.x -and $top -lt $sm.y + (Px 20) -and $bot -gt $sm.y) { $leg = $false }
    }
  }
  if ($reopen.BackColor.A -ne 0) { $leg = $false
  }
  $fit = $true
  foreach ($c in $pscroll.Controls) { if ($c.Left -lt 0 -or $c.Right -gt $pscroll.ClientSize.Width) { $fit = $false } }
  $btn = $true
  foreach ($b in $actions.Controls) { if ($b.Left -lt 0 -or $b.Right -gt $actions.Width -or $b.Bottom -gt $actions.Height) { $btn = $false } }
  if ($actions.Parent -eq $pscroll -and ($actions.Left -lt 0 -or $actions.Right -gt $pscroll.ClientSize.Width)) { $btn = $false }
  if ($actions.Parent -eq $cardPanel -and ($actions.Left -lt 0 -or $actions.Right -gt $cardPanel.Width)) { $btn = $false }
  # A link wraps only when its one line is wider than the panel.
  $lnk = $true
  $stack = New-Object System.Collections.Stack
  foreach ($c in $pscroll.Controls) { $stack.Push($c) }
  while ($stack.Count -gt 0) {
    $c = $stack.Pop()
    foreach ($k in $c.Controls) { $stack.Push($k) }
    if ($c -is [System.Windows.Forms.LinkLabel] -and $c.PreferredWidth + 2 -le (InnerW) -and $c.Width -lt $c.PreferredWidth) { $lnk = $false }
  }
  return ('LINKOK=' + $lnk + ' CHIPCLEAR=' + $chip + ' LEGENDOK=' + $leg + ' PANELHSCROLL=' + $pscroll.HorizontalScroll.Visible + ' PANELFIT=' + $fit + ' BTNOK=' + $btn)
}
function Out($s) { [Console]::Out.WriteLine($s); [Console]::Out.Flush() }
function FirstDotLine {
  foreach ($it in $script:items) { if ($it.type -eq 'line' -and (LineNow $LineById[$it.id]).dot) { return $it.id } }
  foreach ($it in $script:items) { if ($it.type -eq 'line') { return $it.id } }
  return $null
}
function FirstFixableFinding($did) {
  foreach ($id in (LineFindings $did)) { if (CanFix $id) { return $id } }
  foreach ($id in (LineFindings $did)) { if ($cards[$id]) { return $id } }
  return $null
}
# "press": the first fixable finding chosen, then the window waits for a
# press from outside, as a person's, on its own "Fix it" (or 90 seconds),
# and captures what the program answered. It never presses anything itself.
function Shot-Capture {
  try {
    [System.Windows.Forms.Application]::DoEvents()
    Out ('SHOTFIT=client:' + $form.ClientSize.Width + 'x' + $form.ClientSize.Height + ' panel:' + $cardPanel.Width + ' sticky:' + ($actions.Parent -eq $cardPanel) + ' ' + (Layout-Checks))
    Capture-Client $shot
  } catch {
    Out ('SHOTERR=' + ($_.Exception.Message -replace '\s+', ' '))
  } finally {
    $form.Close()
  }
}
if ($shot -and $shotState -eq 'press') {
  $form.Add_Shown({
    [System.Windows.Forms.Application]::DoEvents()
    $did = FirstDotLine
    if ($did) { Select-Thing @{ type = 'finding'; id = (FirstFixableFinding $did) } }
    $script:pressUntil = [DateTime]::UtcNow.AddSeconds(90)
    $pt = New-Object System.Windows.Forms.Timer
    $pt.Interval = 200
    $pt.Add_Tick({ param($s, $e) if ($script:fixState.Count -gt 0 -or [DateTime]::UtcNow -gt $script:pressUntil) { $s.Stop(); Shot-Capture } })
    $pt.Start()
  })
} elseif ($shot) {
  $form.Add_Shown({
    try {
      [System.Windows.Forms.Application]::DoEvents()
      $did = FirstDotLine
      if ($shotState -eq 'select' -and $did) { Select-Thing @{ type = 'line'; id = $did } }
      if (($shotState -eq 'done' -or $shotState -eq 'refused') -and $did -and $shotReply) {
        $fid = FirstFixableFinding $did
        Select-Thing @{ type = 'finding'; id = $fid }
        Send-Fix 'fix' $fid
      }
      [System.Windows.Forms.Application]::DoEvents()
      Out ('SHOTFIT=client:' + $form.ClientSize.Width + 'x' + $form.ClientSize.Height + ' panel:' + $cardPanel.Width + ' hole:' + $hole.Width + 'x' + $hole.Height + ' canvas:' + $canvas.Width + 'x' + $canvas.Height + ' hscroll:' + $hole.HorizontalScroll.Visible + ' sticky:' + ($actions.Parent -eq $cardPanel) + ' ' + (Layout-Checks) + ' INTROCARD=' + ($intro.Visible -and $intro.Width -gt 0 -and $intro.Tag -ne $null) + ' SEL=' + $(if ($script:sel -ne $null -and $script:sel.type -eq 'finding') { [string]$script:sel.id } else { '' }))
      Capture-Client $shot
    } catch {
      Out ('SHOTERR=' + ($_.Exception.Message -replace '\s+', ' '))
    } finally {
      $form.Close()
    }
  })
}

# The self-test: the window's geometry, the keyboard inside the map, the
# Tab order, and a pause in which the test reads the map's accessible
# children from outside (MSAA) with a line chosen.
if ($selftest) {
  $script:step = 0
  $script:waitUntil = $null
  $stt = New-Object System.Windows.Forms.Timer
  $stt.Interval = 400
  function Act { $a = $form.ActiveControl; while ($a -is [System.Windows.Forms.ContainerControl] -and $a.ActiveControl -ne $null) { $a = $a.ActiveControl }; return $a }
  function ActName { $a = Act; if ($a -eq $canvas) { return 'map' }; if ($a -eq $reopen) { return 'reopen' }; if ($a -eq $no) { return 'no' }; if ($a -eq $save) { return 'save' }; if ($a -eq $null) { return 'none' }; if ($cardPanel.Contains($a)) { return 'panel' }; return $a.GetType().Name }
  function FiName { if ($script:fi -lt 0) { return 'none' }; $it = $script:items[$script:fi]; return ($it.type + ':' + $it.id) }
  # One step at a time: a step that lets the window handle its messages
  # (DoEvents) must not let the next tick start the next step inside it.
  $script:inStep = $false
  $stt.Add_Tick({
    if ($script:inStep) { return }
    $script:inStep = $true
    try {
      if ($script:waitUntil -ne $null) { if ([DateTime]::UtcNow -lt $script:waitUntil) { return }; $script:waitUntil = $null }
      $script:step++
      switch ($script:step) {
        1 {
          $mc = $form.MinimumSize
          Out ('SHOWN')
          Out ('CLIENT=' + $form.ClientSize.Width + ',' + $form.ClientSize.Height + ' MINCLIENT=' + ($mc.Width - $frameW) + ',' + ($mc.Height - $frameH) + ' WA=' + $wa.Width + ',' + $wa.Height + ' SCALE=' + $f)
          Out ('BORDER=' + $form.FormBorderStyle + ' MAX=' + $form.MaximizeBox + ' MIN=' + $form.MinimizeBox + ' TOP=' + $form.TopMost)
          Out ('PANELW=' + $cardPanel.Width + ' CARDW=' + $cardMap.Width + ' HOLE=' + $hole.Width + ',' + $hole.Height + ' CANVAS=' + $canvas.Width + ',' + $canvas.Height + ' HSCROLL=' + $hole.HorizontalScroll.Visible)
          Out ('ITEMS=' + $script:items.Count + ' LINES=' + $drawn.Count + ' CARDS=' + $cardOrder.Count + ' FIXABLE=' + $countPill.Visible + ' ENCOK=' + ($cfg.enc_probe -eq ([string][char]0x00B7 + [char]0x00E1 + [char]0x00F1)))
          Out ('TALLY=' + ($tally.Text -replace '\s', '_'))
          # One line of text, laid out by the panel, against the same string
          # measured whole.
          $tx = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String([string]$env:ROSMAROPS_FINDINGS_WINDOW_SELFTEST_TEXT))
          $tl = Wrap-Runs @(@{ t = $tx; font = $Fonts.title; color = $Colors.ink }) 100000 20
          $laid = 0; foreach ($fr in $tl.frags) { $laid = [math]::Max($laid, $fr.x + $fr.w) }
          $refDC = TextW $tx $Fonts.title
          $refTR = [System.Windows.Forms.TextRenderer]::MeasureText($tx, $Fonts.title).Width
          $capsT = T 'map.level1'
          $capsNat = $measureG.MeasureString($capsT.ToUpper(), $Fonts.caps, (New-Object System.Drawing.PointF(0, 0)), $typo).Width
          Out ('TEXTLINES=' + $tl.lines + ' TEXTLAID=' + $laid + ' TEXTREFDC=' + $refDC + ' TEXTREFTR=' + $refTR + ' CAPSW=' + [int](CapsW $capsT) + ' CAPSNAT=' + [int]$capsNat + ' CAPSN=' + $capsT.Length)
          Out ('INTROTARGET=' + (Intro-Target) + ' FIRSTDOT=' + (FirstDotLine))
          Out ('LAYOUTALL ' + (Layout-Checks))
          $form.Activate(); [void]$canvas.Focus()
        }
        2 { Out ('KEYSTART=' + (FiName) + ' DOT=' + ((FiName) -eq ('line:' + (FirstDotLine)))); [System.Windows.Forms.SendKeys]::SendWait('{RIGHT}') }
        3 { Out ('KEYRIGHT=' + $script:fi); [System.Windows.Forms.SendKeys]::SendWait('{END}') }
        4 { Out ('KEYEND=' + $script:fi + ' LAST=' + ($script:items.Count - 1)); [System.Windows.Forms.SendKeys]::SendWait('{HOME}') }
        5 { Out ('KEYHOME=' + $script:fi); $script:fi = ItemIndex 'line' (FirstDotLine); $canvas.Invalidate(); [System.Windows.Forms.SendKeys]::SendWait('{ENTER}') }
        6 {
          $sl = SelLine
          Out ('SELECTED=' + $sl + ' SELINDEX=' + (SelIndex) + ' FOCUSMAP=' + $canvas.Focused + ' ACTIONS=' + $actions.Controls.Count)
          $ao = $canvas.AccessibilityObject
          $nm = [string](ItemName $script:items[(SelIndex)])
          Out ('ACC=' + $ao.GetChildCount() + ' ACCNAME64=' + [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes($nm)))
          Out ('LAYOUTSEL ' + ((Layout-Checks) -replace '(\w+)=', 'SEL$1='))
          Out ('MSAA_READY=' + $canvas.Handle.ToInt64())
          $script:waitUntil = [DateTime]::UtcNow.AddSeconds(20)
        }
        7 { [System.Windows.Forms.SendKeys]::SendWait('{ESC}') }
        8 { Out ('ESCSEL=' + ($script:sel -eq $null) + ' OPEN=' + $form.Visible); [System.Windows.Forms.SendKeys]::SendWait('{TAB}') }
        9 { Out ('TAB1=' + (ActName)); [System.Windows.Forms.SendKeys]::SendWait('{TAB}') }
        10 { Out ('TAB2=' + (ActName)); [void]$canvas.Focus(); Open-Intro 'link' }
        11 { $ir = RectOf $intro; $hr = RectOf $hole; Out ('INTROIN=' + ($hr.Contains($ir)) + ' INTROLINE=' + $script:introLine); Out ('INTRO=' + $intro.Visible + ' INTROFOCUS=' + ($introOk.Focused) + ' CANCEL=' + ($form.CancelButton -eq $null)); [System.Windows.Forms.SendKeys]::SendWait('{TAB}') }
        12 { Out ('INTROTRAP=' + $introOk.Focused); [System.Windows.Forms.SendKeys]::SendWait('{ESC}') }
        13 { Out ('INTROESC=' + (-not $intro.Visible) + ' OPEN=' + $form.Visible + ' BACK=' + (ActName)); $form.WindowState = [System.Windows.Forms.FormWindowState]::Maximized }
        14 {
          # A finding whose buttons sit in the panel's flow, chosen and then
          # laid out again, as another choice or a resize does: the row must
          # still be drawn, with every button on screen.
          $script:actFid = $null
          foreach ($c in $cardOrder) { Select-Thing @{ type = 'finding'; id = $c.id }; if ($actions.Parent -eq $pscroll) { $script:actFid = $c.id; break } }
          if ($script:actFid) { Select-Thing @{ type = 'finding'; id = $script:actFid }; Render-Panel }
          [System.Windows.Forms.Application]::DoEvents()
          $bs = @($actions.Controls)
          $line = 'ACTFLOW=' + ($script:actFid -ne $null) + ' ACTPANEL=' + (-not $actions.IsDisposed -and $actions.Visible -and $actions.IsHandleCreated -and $actions.Parent -eq $pscroll) + ' ACTN=' + $bs.Count
          $names = @()
          for ($i = 0; $i -lt $bs.Count; $i++) {
            $b = $bs[$i]
            $line += ' ACTBTN' + $i + '=' + (-not $b.IsDisposed -and $b.Visible -and $b.IsHandleCreated -and $b.Width -gt 0 -and $b.Height -gt 0)
            $names += [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes([string]$b.Text))
          }
          Out $line
          Out ('ACTNAMES=' + ($names -join ','))
          Out ('ACTUIA_READY=' + $form.Handle.ToInt64())
          $script:waitUntil = [DateTime]::UtcNow.AddSeconds(20)
        }
        15 {
          # "Fix it" clicked in the same moment it is placed, before it was
          # ever drawn: nothing may reach the program.
          $script:pfid = FirstFixableFinding (FirstDotLine)
          Out ('PHASE=unseen')
          Select-Thing @{ type = 'finding'; id = $script:pfid }
          foreach ($b in @($actions.Controls)) { if ($b.Text -eq [string]$cfg.fix_button) { $b.PerformClick() } }
          Out ('UNSEENREFUSED=' + $script:pressRefused)
        }
        16 {
          # A real double click from outside on the finding's row in its
          # agent's list: its second click lands where "Fix it" appears an
          # instant later.
          Out ('PHASE=double')
          # Each phase starts with the finding not fixed, whatever the one
          # before did, so that "Fix it" is offered again.
          $script:fixState.Remove($script:pfid)
          $did = FirstDotLine
          Select-Thing @{ type = 'finding'; id = $script:pfid }
          [System.Windows.Forms.Application]::DoEvents()
          $fx = $null; foreach ($b in @($actions.Controls)) { if ($b.Text -eq [string]$cfg.fix_button) { $fx = $b } }
          $fp = $fx.PointToScreen((New-Object System.Drawing.Point([int]($fx.Width / 2), [int]($fx.Height / 2))))
          Select-Thing @{ type = 'node'; id = [string]$LineById[$did].from }
          [System.Windows.Forms.Application]::DoEvents()
          $row = $null; foreach ($c in @($pscroll.Controls)) { if ($c -is [System.Windows.Forms.Button] -and $c.Text -eq [string]$cards[$script:pfid].title) { $row = $c } }
          $rp = $row.PointToScreen((New-Object System.Drawing.Point([int]($row.Width / 2), [int]($row.Height / 2))))
          $form.Activate()
          Out ('CLICKPLAN=' + $rp.X + ',' + $rp.Y + ',' + $fp.X + ',' + $fp.Y + ',100')
          $script:waitUntil = [DateTime]::UtcNow.AddSeconds(10)
        }
        17 {
          # The person's own press, once "Fix it" has been on screen: it
          # still reaches the program.
          Out ('PHASE=real')
          $script:fixState.Remove($script:pfid)
          Select-Thing @{ type = 'finding'; id = $script:pfid }
          [System.Windows.Forms.Application]::DoEvents()
          $fx = $null; foreach ($b in @($actions.Controls)) { if ($b.Text -eq [string]$cfg.fix_button) { $fx = $b } }
          $fp = $fx.PointToScreen((New-Object System.Drawing.Point([int]($fx.Width / 2), [int]($fx.Height / 2))))
          $form.Activate()
          Out ('CLICKPLAN=' + $fp.X + ',' + $fp.Y + ',0,0,1500')
          $script:waitUntil = [DateTime]::UtcNow.AddSeconds(10)
        }
        18 {
          # The list has one row per problem; a problem of several findings
          # opens them, and its two buttons mark all of them at once.
          Out ('PHASE=problems')
          $script:sel = $null; $script:moreAll = $true; Render-Panel
          [System.Windows.Forms.Application]::DoEvents()
          $rows = @($pscroll.Controls | Where-Object { $_ -is [System.Windows.Forms.Button] }).Count
          $big = $null; foreach ($pr in $problems) { if ($pr.findings.Count -gt 1 -and $big -eq $null) { $big = $pr } }
          $line = 'PROBLEMS=' + $problems.Count + ' PROWS=' + $rows + ' PBIG=' + ($big -ne $null)
          if ($big -ne $null) {
            $before = @{}; foreach ($x in $big.findings) { $before[$x] = $script:choice[$x] }
            $ta = 0; foreach ($k in @($script:choice.Keys)) { if ($script:choice[$k] -eq 'accepted') { $ta++ } }
            Select-Thing @{ type = 'problem'; id = $big.id }
            [System.Windows.Forms.Application]::DoEvents()
            $inside = @($pscroll.Controls | Where-Object { $_ -is [System.Windows.Forms.Button] }).Count
            $bs = @($actions.Controls)
            $acc = $null; foreach ($b in $bs) { if ($b.Tag.state -eq 'accepted') { $acc = $b } }
            $acc.Checked = $true
            $na = 0; foreach ($x in $big.findings) { if ($script:choice[$x] -eq 'accepted') { $na++ } }
            $tb = 0; foreach ($k in @($script:choice.Keys)) { if ($script:choice[$k] -eq 'accepted') { $tb++ } }
            $tallyOn = ($tally.Text -replace '\s', '_')
            $acc.Checked = $false
            $nc = 0; foreach ($x in $big.findings) { if ($script:choice[$x] -eq 'accepted') { $nc++ } }
            foreach ($x in $big.findings) { $script:choice[$x] = $before[$x] }
            Update-Count
            $line += ' PN=' + $big.findings.Count + ' PINSIDE=' + $inside + ' PBTNS=' + $bs.Count + ' PACC=' + $na + ' PTALLYBEFORE=' + $ta + ' PTALLYAFTER=' + $tb + ' PCLEAR=' + $nc
            Out ('PTALLY=' + $tallyOn)
            Out ('PCOUNT64=' + [Convert]::ToBase64String([Text.Encoding]::UTF8.GetBytes([string]$big.ntext)))
          }
          Out $line
          $script:sel = $null; $script:moreAll = $false; Render-Panel
        }
        19 { Out ('PHASE=end'); $stt.Stop(); $form.Close() }
      }
    } catch {
      Out ('SELFTESTERR=' + ($_.Exception.Message -replace '\s+', ' ') + ' AT=' + $_.InvocationInfo.ScriptLineNumber + ':' + ($_.InvocationInfo.Line.Trim() -replace '\s+', ' '))
      $stt.Stop(); $form.Close()
    } finally {
      $script:inStep = $false
    }
  })
  $form.Add_Shown({ $stt.Start() })
}

[void]$form.ShowDialog()
if ($script:result -ne 'save' -and $script:result -ne 'check' -and -not $shot -and -not $selftest) { [Console]::Out.WriteLine('cancel'); [Console]::Out.Flush() }
`
