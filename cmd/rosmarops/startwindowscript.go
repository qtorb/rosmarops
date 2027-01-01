package main

// startWindowScript is the start window, WinForms from PowerShell like the
// other RosmarOps windows. It decides nothing: the first stdin line is the
// base64 JSON config (the title bar's text, the icon and the first view),
// and RosmarOps then sends "view <base64 JSON>" for each new state, and
// "hide", "show" and "front". The window draws each view in place: the
// title, the progress bar when there is one, a notice with the stripe of its
// colour when the view has one, up to two lines, the box of a change when
// the view has one (the confirmation window's), the primary button across
// the whole width and the secondary ones under it, two to a row. A button
// writes "press <id>"; the X or Esc write "closed" and close the window; the
// end of stdin closes it. A dedicated runspace reads stdin into a concurrent
// queue that a UI Timer drains, as in the connect and network windows, so
// the window keeps painting while it waits. No button has the focus when a
// view is drawn, and Enter or the space bar do nothing until the person
// moves to a button with Tab: a key pressed by mistake never starts a review.
// The window runs under Application.Run, not ShowDialog, so that hiding it
// while the findings or connect window is open does not end it.
const startWindowScript = `$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing
$selftest = -not [string]::IsNullOrEmpty($env:ROSMAROPS_START_WINDOW_SELFTEST)
# The self-test's answers, one per view: a button's id, 'x' (the X), 'keys'
# (Enter and the space bar, then nothing) or 'none'. Missing answers are 'none'.
$stAnswers = @()
if ($env:ROSMAROPS_START_WINDOW_SELFTEST_ANSWERS) { $stAnswers = $env:ROSMAROPS_START_WINDOW_SELFTEST_ANSWERS.Split(',') }
$shotDir = $env:ROSMAROPS_START_WINDOW_SHOT_DIR
$shotScale = $env:ROSMAROPS_START_WINDOW_SHOT_SCALE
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
$f = 1.0
if ($shotDir -and $shotScale) { $f = [double]$shotScale }
function Px($n) { return [int][math]::Round([double]$n * $f) }
function Col($hex) { return [System.Drawing.ColorTranslator]::FromHtml($hex) }
$cWhite   = Col '#FFFFFF'
$cInk     = Col '#1B1A18'
$cMuted   = Col '#4F4C46'
$cBorder  = Col '#C9C5BC'
$cCobalt  = Col '#2346B8'
$cHover   = Col '#F6F5F2'
$cDown    = Col '#E3E0D8'
$cOffLine = Col '#D9D5CC'
$cOffText = Col '#8A867D'
$fTitle  = New-Object System.Drawing.Font('Segoe UI Semibold', [single](15 * $f))
$fBody   = New-Object System.Drawing.Font('Segoe UI', [single](10.5 * $f))
$fBtnP   = New-Object System.Drawing.Font('Segoe UI Semibold', [single](10.5 * $f))
$fBtnS   = New-Object System.Drawing.Font('Segoe UI', [single](10.5 * $f))
$form = New-Object System.Windows.Forms.Form
Set-RosmarOpsWindowIdentity $form
$form.Text = $cfg.title
if ($shotDir) { $form.AutoScaleMode = [System.Windows.Forms.AutoScaleMode]::None }
else { $form.AutoScaleMode = [System.Windows.Forms.AutoScaleMode]::Dpi; $form.AutoScaleDimensions = New-Object System.Drawing.SizeF(96, 96) }
# In front only as it appears: afterwards it must not cover the browser
# it opens itself.
$form.TopMost = $true
$form.FormBorderStyle = 'FixedSingle'
$form.StartPosition = 'CenterScreen'
$form.BackColor = $cWhite
$form.ClientSize = New-Object System.Drawing.Size((Px 480), (Px 248))
$form.MaximizeBox = $false
# A review can take up to twenty minutes: the window can be minimized.
$form.MinimizeBox = $true
$iconSet = $false
if ($cfg.icon -and (Test-Path -LiteralPath $cfg.icon)) {
  try { $ic = [System.Drawing.Icon]::ExtractAssociatedIcon($cfg.icon); if ($ic -ne $null) { $form.Icon = $ic; $iconSet = $true } } catch { }
}
if (-not $iconSet -and $cfg.iconfallback -and (Test-Path -LiteralPath $cfg.iconfallback)) {
  try { $form.Icon = New-Object System.Drawing.Icon($cfg.iconfallback); $iconSet = $true } catch { }
}
function New-Para($font, $fore) {
  $l = New-Object System.Windows.Forms.Label
  $l.AutoSize = $true
  $l.MaximumSize = New-Object System.Drawing.Size((Px 424), 0)
  $l.Font = $font; $l.ForeColor = $fore; $l.BackColor = $cWhite
  $l.UseMnemonic = $false
  $form.Controls.Add($l)
  return $l
}
$tl = New-Para $fTitle $cInk
$l0 = New-Para $fBody $cMuted
$l1 = New-Para $fBody $cMuted
# The confirmation window's two pieces, hidden in the start window's views.
# The notice: a stripe of its colour, 24 x 16 (red stroke 4, amber 2.5),
# named for screen readers, and at 10 from it the notice's title.
$cRed    = Col '#C2381C'
$cAmber  = Col '#B07A00'
$cBoxBg  = Col '#F6F5F2'
$cBoxLn  = Col '#E3E0D8'
$fNotice = New-Object System.Drawing.Font('Segoe UI Semibold', [single](10.5 * $f))
$fLabel  = New-Object System.Drawing.Font('Segoe UI', [single](9 * $f))
$fMono   = New-Object System.Drawing.Font('Consolas', [single](9.75 * $f))
$stripe = New-Object System.Windows.Forms.Panel
$stripe.Size = New-Object System.Drawing.Size((Px 24), (Px 16))
$stripe.BackColor = $cWhite
$stripe.AccessibleRole = [System.Windows.Forms.AccessibleRole]::Graphic
$stripe.Visible = $false
$script:stripeRed = $true
$stripe.Add_Paint({
  param($s, $e)
  $w = 2.5
  $c = $cAmber
  if ($script:stripeRed) { $w = 4; $c = $cRed }
  $pen = New-Object System.Drawing.Pen($c, [single]($w * $f))
  $mid = [single]($s.Height / 2)
  $e.Graphics.DrawLine($pen, 0, $mid, $s.Width, $mid)
  $pen.Dispose()
})
$form.Controls.Add($stripe)
$nt = New-Para $fNotice $cInk
$nt.MaximumSize = New-Object System.Drawing.Size((Px 390), 0)
$nt.Visible = $false
# The change: a box 424 wide, its background and a 1 px line, 12 inside;
# 'File that changes' and the path, which wraps and is never cut, then
# 'What it adds' and one line per entry, in a list that scrolls inside the
# box past 8 lines. The box is read as a group: label and value.
$box = New-Object System.Windows.Forms.Panel
$box.Width = Px 424
$box.BackColor = $cBoxBg
$box.Visible = $false
$box.AccessibleRole = [System.Windows.Forms.AccessibleRole]::Grouping
$box.Add_Paint({
  param($s, $e)
  $pen = New-Object System.Drawing.Pen($cBoxLn, 1)
  $e.Graphics.DrawRectangle($pen, 0, 0, $s.Width - 1, $s.Height - 1)
  $pen.Dispose()
})
$form.Controls.Add($box)
function New-BoxLabel($font, $fore) {
  $l = New-Object System.Windows.Forms.Label
  $l.AutoSize = $true
  $l.MaximumSize = New-Object System.Drawing.Size((Px 400), 0)
  $l.Font = $font; $l.ForeColor = $fore; $l.BackColor = $cBoxBg
  $l.UseMnemonic = $false
  $box.Controls.Add($l)
  return $l
}
$bFileL = New-BoxLabel $fLabel $cMuted
$bFile  = New-BoxLabel $fMono $cInk
$bAddsL = New-BoxLabel $fLabel $cMuted
$bAdds = New-Object System.Windows.Forms.TextBox
$bAdds.Multiline = $true
$bAdds.ReadOnly = $true
$bAdds.WordWrap = $true
$bAdds.BorderStyle = [System.Windows.Forms.BorderStyle]::None
$bAdds.BackColor = $cBoxBg
$bAdds.ForeColor = $cInk
$bAdds.Font = $fMono
$bAdds.Width = Px 400
$box.Controls.Add($bAdds)
# The progress bar: 424 x 6, a flat track and its fill, square corners and
# no animation. Screen readers see a progress bar with its name and value.
$bar = New-Object System.Windows.Forms.Panel
$bar.Size = New-Object System.Drawing.Size((Px 424), (Px 6))
$bar.BackColor = $cDown
$bar.AccessibleRole = [System.Windows.Forms.AccessibleRole]::ProgressBar
$bar.Visible = $false
$script:pct = 0
$bar.Add_Paint({
  param($s, $e)
  $w = [int][math]::Round($s.Width * $script:pct / 100.0)
  if ($w -gt 0) {
    $br = New-Object System.Drawing.SolidBrush($cCobalt)
    $e.Graphics.FillRectangle($br, 0, 0, $w, $s.Height)
    $br.Dispose()
  }
})
$form.Controls.Add($bar)
function New-FlatButton($bd, $primary, $width) {
  $b = New-Object System.Windows.Forms.Button
  $b.Text = [string]$bd.text
  $b.UseMnemonic = $false
  $b.FlatStyle = [System.Windows.Forms.FlatStyle]::Flat
  if ($primary) {
    $b.Font = $fBtnP
    $b.FlatAppearance.BorderSize = 0
    $b.BackColor = $cCobalt; $b.ForeColor = $cWhite
    $b.FlatAppearance.MouseOverBackColor = $cInk
    $b.FlatAppearance.MouseDownBackColor = $cInk
  } else {
    $b.Font = $fBtnS
    $b.FlatAppearance.BorderSize = 1
    $b.FlatAppearance.BorderColor = $cBorder
    $b.BackColor = $cWhite; $b.ForeColor = $cInk
    $b.FlatAppearance.MouseOverBackColor = $cHover
    $b.FlatAppearance.MouseDownBackColor = $cDown
  }
  $b.AutoSize = $false
  $b.Size = New-Object System.Drawing.Size($width, (Px 40))
  $b.Tag = [string]$bd.id
  $b.AccessibleName = [string]$bd.text
  $b.Cursor = [System.Windows.Forms.Cursors]::Hand
  $b.Enabled = [bool]$bd.enabled
  if (-not $b.Enabled) {
    $b.BackColor = $cHover
    $b.FlatAppearance.BorderColor = $cOffLine
  }
  # WinForms draws a disabled button's text in the system's grey; the
  # window's own grey is drawn over it.
  $b.Add_Paint({
    param($s, $e)
    if ($s.Enabled) { return }
    $g = $e.Graphics
    $br = New-Object System.Drawing.SolidBrush($cHover)
    $g.FillRectangle($br, 0, 0, $s.Width, $s.Height)
    $br.Dispose()
    $pen = New-Object System.Drawing.Pen($cOffLine, 1)
    $g.DrawRectangle($pen, 0, 0, $s.Width - 1, $s.Height - 1)
    $pen.Dispose()
    $flags = [System.Windows.Forms.TextFormatFlags]::HorizontalCenter -bor [System.Windows.Forms.TextFormatFlags]::VerticalCenter -bor [System.Windows.Forms.TextFormatFlags]::SingleLine
    [System.Windows.Forms.TextRenderer]::DrawText($g, $s.Text, $s.Font, $s.ClientRectangle, $cOffText, $flags)
  })
  $b.Add_Click({ param($sender, $e) Write-Press ([string]$sender.Tag) })
  $b.Add_Enter({ $form.Invalidate() })
  $b.Add_Leave({ $form.Invalidate() })
  $form.Controls.Add($b)
  return $b
}
# The focus outline: 2 px of cobalt, 2 px out from the button, once the
# person moves with Tab.
$form.Add_Paint({
  param($s, $e)
  if (-not $script:tabbed) { return }
  $c = $form.ActiveControl
  if ($c -eq $null -or -not ($script:buttons -contains $c)) { return }
  $pen = New-Object System.Drawing.Pen($cCobalt, (Px 2))
  $r = $c.Bounds
  $r.Inflate((Px 3), (Px 3))
  $e.Graphics.DrawRectangle($pen, $r.X, $r.Y, $r.Width - 1, $r.Height - 1)
  $pen.Dispose()
})
$form.AcceptButton = $null
$form.CancelButton = $null
$script:seq = 0
$script:buttons = @()
$script:view = $null
$script:tabbed = $false
function Write-Press($id) {
  [Console]::Out.WriteLine('press ' + $id); [Console]::Out.Flush()
}
# A screen reader hears each change of state once: the window's accessible
# name is the state's title, and a new state raises one notification with
# its title and text. A review's progress (its counter and phase) is the
# same state and is not announced; neither is a view shown again unchanged.
$script:lastKey = $null
$script:announceCount = 0
$script:announceHow = 'none'
function Announce($text) {
  $how = 'none'
  try {
    # UI Automation notification, part of Windows Forms since .NET Framework 4.8.
    $kind = [System.Windows.Forms.Automation.AutomationNotificationKind]::Other
    $proc = [System.Windows.Forms.Automation.AutomationNotificationProcessing]::ImportantMostRecent
    [void]$form.AccessibilityObject.RaiseAutomationNotification($kind, $proc, $text)
    $how = 'uia'
  } catch {
    # An older .NET Framework: the window's name change, which screen
    # readers also read out.
    try {
      $flags = [System.Reflection.BindingFlags]'NonPublic, Instance'
      $types = [Type[]]@([System.Windows.Forms.AccessibleEvents], [int])
      $m = [System.Windows.Forms.Control].GetMethod('AccessibilityNotifyClients', $flags, $null, $types, $null)
      [void]$m.Invoke($form, @([System.Windows.Forms.AccessibleEvents]::NameChange, -1))
      $how = 'msaa'
    } catch { }
  }
  $script:announceCount++
  $script:announceHow = $how
}
# Draws view $v in place. The window is at least 248 tall and grows with
# its text; the buttons sit 28 from the bottom edge.
function Show-View($v) {
  $script:view = $v
  $script:seq++
  foreach ($x in $script:buttons) { $form.Controls.Remove($x); $x.Dispose() }
  $script:buttons = @()
  $form.AccessibleName = [string]$v.title
  $tl.Text = [string]$v.title
  $tl.Location = New-Object System.Drawing.Point((Px 28), (Px 28))
  $y = $tl.Bottom
  $hasBar = ([int]$v.bar) -ge 0
  $bar.Visible = $hasBar
  if ($hasBar) {
    $script:pct = [int]$v.bar
    $bar.AccessibleName = [string]$v.barname
    $bar.AccessibleDescription = ([string]$script:pct + ' %')
    $bar.Location = New-Object System.Drawing.Point((Px 28), ($y + (Px 16)))
    $bar.Invalidate()
    $y = $bar.Bottom
  }
  $hasNotice = $v.notice -ne $null
  $stripe.Visible = $hasNotice
  $nt.Visible = $hasNotice
  if ($hasNotice) {
    $script:stripeRed = ([string]$v.notice.severity -eq 'red')
    $stripe.AccessibleName = [string]$v.notice.name
    $nt.Text = [string]$v.notice.text
    $stripe.Location = New-Object System.Drawing.Point((Px 28), ($y + (Px 16)))
    $nt.Location = New-Object System.Drawing.Point((Px 62), ($y + (Px 16)))
    $stripe.Invalidate()
    $y = [math]::Max($stripe.Bottom, $nt.Bottom)
  }
  $lines = @($v.lines)
  $script:lineCount = $lines.Count
  $l0.Visible = $lines.Count -ge 1
  $l1.Visible = $lines.Count -ge 2
  if ($lines.Count -ge 1) {
    $l0.Text = [string]$lines[0]
    $l0.Location = New-Object System.Drawing.Point((Px 28), ($y + (Px 12)))
    $y = $l0.Bottom
  }
  if ($lines.Count -ge 2) {
    $l1.Text = [string]$lines[1]
    $l1.Location = New-Object System.Drawing.Point((Px 28), ($y + (Px 4)))
    $y = $l1.Bottom
  }
  $hasBox = $v.box -ne $null
  $box.Visible = $hasBox
  if ($hasBox) {
    $bFileL.Text = [string]$v.box.filelabel
    $bFileL.Location = New-Object System.Drawing.Point((Px 12), (Px 12))
    $bFile.Text = [string]$v.box.file
    $bFile.Location = New-Object System.Drawing.Point((Px 12), ($bFileL.Bottom + (Px 4)))
    $bAddsL.Text = [string]$v.box.addslabel
    $bAddsL.Location = New-Object System.Drawing.Point((Px 12), ($bFile.Bottom + (Px 12)))
    $adds = @($v.box.adds)
    $bAdds.Text = ($adds -join [Environment]::NewLine)
    $lineH = $fMono.Height
    $shown = [math]::Min([math]::Max($adds.Count, 1), 8)
    # The buttons never leave the screen: the list gives up lines first,
    # down to 3.
    $screenH = [System.Windows.Forms.Screen]::FromControl($form).WorkingArea.Height - (Px 80)
    $rest = ($y + (Px 16)) + $bAddsL.Bottom + (Px 4) + (Px 12) + (Px 24) + (Px 40) * 2 + (Px 12) + (Px 28)
    while ($shown -gt 3 -and ($rest + $shown * $lineH) -gt $screenH) { $shown-- }
    $bAdds.Height = $shown * $lineH + (Px 4)
    if ($adds.Count -gt $shown) { $bAdds.ScrollBars = [System.Windows.Forms.ScrollBars]::Vertical; $bAdds.TabStop = $true }
    else { $bAdds.ScrollBars = [System.Windows.Forms.ScrollBars]::None; $bAdds.TabStop = $false }
    $bAdds.AccessibleName = [string]$v.box.addslabel
    $bAdds.Location = New-Object System.Drawing.Point((Px 12), ($bAddsL.Bottom + (Px 4)))
    $box.Height = $bAdds.Bottom + (Px 12)
    $box.AccessibleName = [string]$v.box.filelabel + ' ' + [string]$v.box.file
    $box.Location = New-Object System.Drawing.Point((Px 28), ($y + (Px 16)))
    $box.Invalidate()
    $y = $box.Bottom
  }
  $hasP = $v.primary -ne $null
  # A view with no secondary buttons sends null, which @() would count as one.
  $sec = @($v.secondary | Where-Object { $_ -ne $null })
  $hasS = $sec.Count -gt 0
  # Secondary buttons go two to a row (206 each); an odd last one takes the
  # whole width.
  $rowsS = [int][math]::Ceiling($sec.Count / 2)
  $block = 0
  if ($hasP) { $block += (Px 40) }
  if ($hasS) { $block += $rowsS * (Px 40) + ($rowsS - 1) * (Px 12) }
  if ($hasP -and $hasS) { $block += (Px 12) }
  $clientH = Px 248
  $need = $y + (Px 24) + $block + (Px 28)
  if ($need -gt $clientH) { $clientH = $need }
  $form.ClientSize = New-Object System.Drawing.Size((Px 480), $clientH)
  $rowS = $clientH - (Px 28) - $rowsS * (Px 40) - ($rowsS - 1) * (Px 12)
  if (-not $hasS) { $rowS = $clientH - (Px 28) - (Px 40) }
  $rowP = $rowS
  if ($hasS) { $rowP = $rowS - (Px 12) - (Px 40) }
  $tab = 0
  if ($hasBox -and $bAdds.TabStop) { $bAdds.TabIndex = $tab; $tab++ }
  if ($hasP) {
    $b = New-FlatButton $v.primary $true (Px 424)
    $b.Location = New-Object System.Drawing.Point((Px 28), $rowP)
    $b.TabIndex = $tab; $tab++
    $script:buttons += $b
  }
  $w = [int][math]::Floor(((Px 424) - (Px 12)) / 2)
  for ($i = 0; $i -lt $sec.Count; $i += 2) {
    $ry = $rowS + ($i / 2) * ((Px 40) + (Px 12))
    if ($i + 1 -ge $sec.Count) {
      $b = New-FlatButton $sec[$i] $false (Px 424)
      $b.Location = New-Object System.Drawing.Point((Px 28), $ry)
      $b.TabIndex = $tab; $tab++
      $script:buttons += $b
    } else {
      $x = Px 28
      foreach ($bd in $sec[$i..($i + 1)]) {
        $b = New-FlatButton $bd $false $w
        $b.Location = New-Object System.Drawing.Point($x, $ry)
        $b.TabIndex = $tab; $tab++
        $script:buttons += $b
        $x = (Px 480) - (Px 28) - $w
      }
    }
  }
  # A new view: no button has the focus, and Enter and the space bar do
  # nothing until Tab.
  $script:tabbed = $false
  $form.ActiveControl = $null
  $form.Invalidate()
  $said = [string]$v.title
  $key = $said
  if (([int]$v.bar) -lt 0) {
    if ($hasNotice) { $said = $said + '. ' + [string]$v.notice.name + ': ' + [string]$v.notice.text }
    if ($lines.Count -gt 0) { $said = $said + '. ' + ($lines -join ' ') }
    $key = $said + '|' + (($script:buttons | ForEach-Object { [string]$_.Tag }) -join ',')
  }
  # The first view is read out with the window itself.
  if ($script:seq -gt 1 -and $key -ne $script:lastKey) { Announce $said }
  $script:lastKey = $key
}
function Bring-Front {
  if (-not $form.Visible) { return }
  if ($form.WindowState -eq [System.Windows.Forms.FormWindowState]::Minimized) { $form.WindowState = [System.Windows.Forms.FormWindowState]::Normal }
  $form.TopMost = $true
  $form.Activate()
  $form.TopMost = $false
}
# Esc closes the window like the X. Until the person moves the focus to a
# button with Tab, Enter and the space bar do nothing.
$form.KeyPreview = $true
$form.Add_KeyDown({
  param($s, $e)
  if ($e.KeyCode -eq [System.Windows.Forms.Keys]::Escape) { $e.Handled = $true; $e.SuppressKeyPress = $true; $form.Close(); return }
  if ($e.KeyCode -eq [System.Windows.Forms.Keys]::Tab) { $script:tabbed = $true; $form.Invalidate(); return }
  if (-not $script:tabbed -and ($e.KeyCode -eq [System.Windows.Forms.Keys]::Return -or $e.KeyCode -eq [System.Windows.Forms.Keys]::Space)) { $e.Handled = $true; $e.SuppressKeyPress = $true }
})
$form.Add_KeyUp({
  param($s, $e)
  if (-not $script:tabbed -and ($e.KeyCode -eq [System.Windows.Forms.Keys]::Return -or $e.KeyCode -eq [System.Windows.Forms.Keys]::Space)) { $e.Handled = $true }
})
$script:closedSent = $false
$form.Add_FormClosing({
  if (-not $script:closedSent) { $script:closedSent = $true; [Console]::Out.WriteLine('closed'); [Console]::Out.Flush() }
})
function Write-Layout {
  [Console]::Out.WriteLine('VIEW=' + $script:seq)
  [Console]::Out.WriteLine('CLIENT=' + $form.ClientSize.Width + ',' + $form.ClientSize.Height)
  [Console]::Out.WriteLine('TITLE=' + $tl.Left + ',' + $tl.Top + ',' + $tl.Width + ',' + $tl.Height + ',' + ($tl.Text -eq [string]$script:view.title))
  [Console]::Out.WriteLine('LINES=' + $script:lineCount + ',' + $l0.Top + ',' + $l1.Top)
  [Console]::Out.WriteLine('ACCESSIBLE=' + ($form.AccessibleName -eq [string]$script:view.title) + ',' + $script:announceCount + ',' + $script:announceHow)
  [Console]::Out.WriteLine('NOTICE=' + $stripe.Visible + ',' + $stripe.Left + ',' + $stripe.Top + ',' + $nt.Left + ',' + $stripe.AccessibleName)
  [Console]::Out.WriteLine('BOX=' + $box.Visible + ',' + $box.Left + ',' + $box.Top + ',' + $box.Width + ',' + $box.Height + ',' + $bAdds.Height + ',' + $bAdds.TabStop)
  [Console]::Out.WriteLine('BAR=' + $bar.Left + ',' + $bar.Top + ',' + $bar.Width + ',' + $bar.Height + ',' + ([int]$script:view.bar -ge 0) + ',' + $script:pct)
  $i = 0
  foreach ($c in $script:buttons) {
    [Console]::Out.WriteLine('BUTTON' + $i + '=' + $c.Left + ',' + $c.Top + ',' + $c.Width + ',' + $c.Height + ',' + $c.Enabled + ',' + $c.BackColor.ToArgb() + ',' + $c.Tag)
    $i++
  }
  [Console]::Out.WriteLine('KEYS=accept:' + ($form.AcceptButton -eq $null) + ' cancel:' + ($form.CancelButton -eq $null) + ' preview:' + $form.KeyPreview + ' focus:' + ($form.ActiveControl -eq $null) + ' minimize:' + $form.MinimizeBox + ' maximize:' + $form.MaximizeBox + ' topmost:' + $form.TopMost)
  [Console]::Out.Flush()
}
function Save-Shot {
  $form.Refresh()
  Start-Sleep -Milliseconds 500
  $b = $form.Bounds
  $bmp = New-Object System.Drawing.Bitmap($b.Width, $b.Height)
  $g = [System.Drawing.Graphics]::FromImage($bmp)
  $g.CopyFromScreen($b.Location, [System.Drawing.Point]::Empty, $b.Size)
  $bmp.Save((Join-Path $shotDir ('view-' + $script:seq + '.png')), [System.Drawing.Imaging.ImageFormat]::Png)
  $g.Dispose(); $bmp.Dispose()
}
# The self-test answers the view it was just shown.
function Answer-View {
  if ($shotDir) { Save-Shot }
  if (-not $selftest) { return }
  Write-Layout
  $a = 'none'
  if ($script:seq -le $stAnswers.Count) { $a = $stAnswers[$script:seq - 1] }
  switch ($a) {
    'none' { }
    'x' { $form.Close() }
    'keys' {
      # Enter and the space bar with no button chosen: nothing is pressed.
      # The timer lives in the script's scope: its handler runs after this
      # function has returned.
      $script:kt = New-Object System.Windows.Forms.Timer
      $script:kt.Interval = 400
      $script:kstep = 0
      $script:kt.Add_Tick({
        $script:kstep++
        if ($script:kstep -eq 1) { $form.Activate(); [System.Windows.Forms.SendKeys]::SendWait('{ENTER}'); [System.Windows.Forms.SendKeys]::SendWait(' ') }
        else { $script:kt.Stop(); [Console]::Out.WriteLine('AFTERKEYS=open:' + $form.Visible); [Console]::Out.Flush() }
      })
      $script:kt.Start()
    }
    default { foreach ($x in $script:buttons) { if ([string]$x.Tag -eq $a) { $x.PerformClick() } } }
  }
}
Show-View $cfg.view
$script:q = New-Object System.Collections.Concurrent.ConcurrentQueue[string]
$script:eof = [char]0 + 'eof'
$script:rs = [runspacefactory]::CreateRunspace()
$script:rs.Open()
$script:rs.SessionStateProxy.SetVariable('q', $script:q)
$script:rs.SessionStateProxy.SetVariable('eofmarker', $script:eof)
$script:rsps = [powershell]::Create()
$script:rsps.Runspace = $script:rs
[void]$script:rsps.AddScript('while ($null -ne ($l = [Console]::In.ReadLine())) { $q.Enqueue($l) }; $q.Enqueue($eofmarker)')
$timer = New-Object System.Windows.Forms.Timer
$timer.Interval = 100
$timer.Add_Tick({
  $line = $null
  while ($script:q.TryDequeue([ref]$line)) {
    # Input ended: RosmarOps is done with the window, so it closes.
    if ($line -eq $script:eof) { $timer.Stop(); $script:closedSent = $true; $form.Close(); return }
    if ($line.StartsWith('view ')) {
      try { $v = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String($line.Substring(5).Trim())) | ConvertFrom-Json } catch { continue }
      Show-View $v
      Answer-View
    } elseif ($line -eq 'hide') { $form.Hide() }
    elseif ($line -eq 'show') { $form.Show(); Bring-Front }
    elseif ($line -eq 'front') { Bring-Front }
  }
})
$form.Add_Shown({
  # No button has the focus when the window opens.
  $form.ActiveControl = $null
  $form.Activate()
  $form.TopMost = $false
  [Console]::Out.WriteLine('SHOWN'); [Console]::Out.Flush()
  [void]$script:rsps.BeginInvoke()
  $timer.Start()
  Answer-View
})
[System.Windows.Forms.Application]::Run($form)
try {
  $timer.Stop()
  if ($script:rsps -ne $null) { $script:rsps.Stop() }
  if ($script:rs -ne $null) { $script:rs.Dispose() }
} catch { }`
