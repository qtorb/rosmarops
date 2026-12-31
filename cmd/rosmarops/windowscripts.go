package main

// BV-211b (CTO-34): the PowerShell window scripts live here (the findings window in mapwindowscript.go), not in the
// _windows.go files, so the launcher tests can check them on every system. They
// run through windowBootstrap over standard input (consolewin.go); only the
// exec calls that use them are Windows-only.

// connectWindowScript shows the window with System.Windows.Forms and talks to
// the program over the standard streams. The first stdin line is the base64 JSON
// config, read with [Console]::In.ReadLine() before the window shows (as v0.7.0
// did). The window shows the question; on "Connect" it writes "connect", hides
// the buttons and starts a dedicated runspace that reads the program's state
// lines ("number <N>", "wait <base64 JSON>" with the address and the code to
// show while it waits (BV-227), then "done", "expired" or "failed") from [Console]::In on
// its own thread into a concurrent queue, which a UI Timer drains - so the
// interface thread is never blocked on a read (BV-145, BV-146, BV-147). The final
// state shows an OK button that, clicked, writes "ok" and closes; closing stops
// the reader runspace. "Not now" or closing before connecting writes "no" and
// ends. Under Constrained Language Mode Add-Type fails and PowerShell exits, which
// the caller treats as "Not now" (fail closed). With
// ROSMAROPS_CONNECT_WINDOW_SELFTEST set the window drives itself, echoes its label
// values and writes TICK on every Timer tick, for the Windows CI self-test only;
// ROSMAROPS_CONNECT_WINDOW_READMODE selects a broken reader (BV-145's
// consolein_async or v0.7.0's backgroundworker) so that self-test can prove each
// one fails (test only, never set in production).
const connectWindowScript = `$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing
$selftest = -not [string]::IsNullOrEmpty($env:ROSMAROPS_CONNECT_WINDOW_SELFTEST)
# ROSMAROPS_CONNECT_WINDOW_READMODE selects the reader for the state lines.
# Default (empty) is the fix: a dedicated runspace (below). 'consolein_async' is
# BV-145's reader and 'backgroundworker' is v0.7.0's, kept only so the Windows
# self-test can prove each fails. Never set in production.
$readmode = $env:ROSMAROPS_CONNECT_WINDOW_READMODE
# The config line is read on this thread, before the window shows, exactly as
# v0.7.0 did (this always worked). Everything after it is read by the reader
# runspace, so the interface thread never touches [Console]::In again (BV-147):
# mixing a second reader over the same input is not reliable (its buffer and the
# host's would split the stream).
$cfg = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String([Console]::In.ReadLine().Trim())) | ConvertFrom-Json
# BV-178: make the process DPI-aware before any window exists, so the window is
# crisp at 125/150 % instead of a stretched bitmap. PerMonitorV2 (-4) on Windows
# 10 1703+; if that is not available, fall back to system-DPI aware. Both are
# wrapped so a locked-down host (no Add-Type) just keeps the default (the
# WinForms Add-Type above would already have failed there).
try {
  Add-Type -Namespace RO -Name Dpi -MemberDefinition '[DllImport("user32.dll")] public static extern bool SetProcessDpiAwarenessContext(System.IntPtr value);'
  [void][RO.Dpi]::SetProcessDpiAwarenessContext([System.IntPtr](-4))
} catch {
  try {
    Add-Type -Namespace RO -Name Dpi2 -MemberDefinition '[DllImport("user32.dll")] public static extern bool SetProcessDPIAware();'
    [void][RO.Dpi2]::SetProcessDPIAware()
  } catch { }
}
# BV-178: the RosmarOps look - a white dialog, dark ink, a cobalt primary button
# and a flat outlined secondary, no grey chrome.
#
# One scale mechanism. In production $f is 1 and AutoScaleMode Dpi lets Windows
# scale the 96-DPI design to the real monitor (fonts, in points, scale with it):
# this is the single production mechanism. For the CI screenshots a 96-DPI runner
# cannot drive a real 150 % monitor, so shot mode scales everything by $f
# manually (fonts AND geometry together) with AutoScaleMode None - a true
# 100 %/150 % window, not a stretched bitmap.
$shot = $env:ROSMAROPS_CONNECT_WINDOW_SHOT
$shotScale = $env:ROSMAROPS_CONNECT_WINDOW_SHOT_SCALE
$f = 1.0
if ($shot -and $shotScale) { $f = [double]$shotScale }
function Px($n) { return [int][math]::Round([double]$n * $f) }
$cWhite  = [System.Drawing.ColorTranslator]::FromHtml('#FFFFFF')
$cInk    = [System.Drawing.ColorTranslator]::FromHtml('#1B1A18')
$cMuted  = [System.Drawing.ColorTranslator]::FromHtml('#4F4C46')
$cBorder = [System.Drawing.ColorTranslator]::FromHtml('#C9C5BC')
$cCobalt = [System.Drawing.ColorTranslator]::FromHtml('#2346B8')
$fTitle  = New-Object System.Drawing.Font('Segoe UI Semibold', [single](15 * $f))
$fBody   = New-Object System.Drawing.Font('Segoe UI', [single](10.5 * $f))
$fBtnP   = New-Object System.Drawing.Font('Segoe UI Semibold', [single](10.5 * $f))
$fBtnS   = New-Object System.Drawing.Font('Segoe UI', [single](10.5 * $f))
$form = New-Object System.Windows.Forms.Form
Set-RosmarOpsWindowIdentity $form
$form.Text = $cfg.title
if ($shot) { $form.AutoScaleMode = [System.Windows.Forms.AutoScaleMode]::None }
else { $form.AutoScaleMode = [System.Windows.Forms.AutoScaleMode]::Dpi; $form.AutoScaleDimensions = New-Object System.Drawing.SizeF(96, 96) }
$form.TopMost = $true
$form.FormBorderStyle = 'FixedSingle'
$form.StartPosition = 'CenterScreen'
$form.BackColor = $cWhite
$form.ClientSize = New-Object System.Drawing.Size((Px 480), (Px 248))
$form.MaximizeBox = $false
$form.MinimizeBox = $false
# Title-bar icon: the rosemary of rosmarops.exe (os.Executable, BV-149's embedded
# icon), never PowerShell's own process icon. If that path carries no icon (a
# test binary), fall back to assets/windows/rosmarops.ico.
$iconSet = $false
if ($cfg.icon -and (Test-Path -LiteralPath $cfg.icon)) {
  try { $ic = [System.Drawing.Icon]::ExtractAssociatedIcon($cfg.icon); if ($ic -ne $null) { $form.Icon = $ic; $iconSet = $true } } catch { }
}
if (-not $iconSet -and $cfg.iconfallback -and (Test-Path -LiteralPath $cfg.iconfallback)) {
  try { $form.Icon = New-Object System.Drawing.Icon($cfg.iconfallback); $iconSet = $true } catch { }
}
$script:answered = $false
# Title (connect.q): Segoe UI Semibold 15, ink, wraps within 424 px.
$ql = New-Object System.Windows.Forms.Label
$ql.AutoSize = $true
$ql.MaximumSize = New-Object System.Drawing.Size((Px 424), 0)
$ql.Font = $fTitle; $ql.ForeColor = $cInk; $ql.BackColor = $cWhite
$ql.Text = $cfg.q
$ql.Location = New-Object System.Drawing.Point((Px 28), (Px 28))
$form.Controls.Add($ql)
# Body (connect.text): Segoe UI 10.5, muted, 12 px under the title, 424 wide.
$tl = New-Object System.Windows.Forms.Label
$tl.AutoSize = $true
$tl.MaximumSize = New-Object System.Drawing.Size((Px 424), 0)
$tl.Font = $fBody; $tl.ForeColor = $cMuted; $tl.BackColor = $cWhite
$tl.Text = $cfg.text
$tl.Location = New-Object System.Drawing.Point((Px 28), ($ql.Bottom + (Px 12)))
$form.Controls.Add($tl)
# The result text replaces the title/body once connecting starts; same muted
# body style, at the top-left content origin.
$resultl = New-Object System.Windows.Forms.Label
$resultl.AutoSize = $true
$resultl.MaximumSize = New-Object System.Drawing.Size((Px 424), 0)
$resultl.Font = $fBody; $resultl.ForeColor = $cMuted; $resultl.BackColor = $cWhite
$resultl.Location = New-Object System.Drawing.Point((Px 28), (Px 28))
$resultl.Visible = $false
$form.Controls.Add($resultl)
# BV-164: the connect offer no longer shows a number. $numValue stays an
# invisible label, set only so the Windows self-test can prove the reader thread
# is alive (it echoes NUMLABEL); the person never sees it.
$numValue = New-Object System.Windows.Forms.Label
$numValue.AutoSize = $true; $numValue.Visible = $false
$form.Controls.Add($numValue)
# The window grows in height if the text needs it; the buttons never wrap.
$clientH = Px 248
$minH = $tl.Bottom + (Px 16) + (Px 40) + (Px 28)
if ($minH -gt $clientH) { $clientH = $minH }
$form.ClientSize = New-Object System.Drawing.Size((Px 480), $clientH)
$btnY = $clientH - (Px 28) - (Px 40)
# A flat button sized to its text (one line) plus 18 px each side, 40 px tall.
function New-FlatButton($text, $font, $back, $fore, $borderSize, $primary) {
  $b = New-Object System.Windows.Forms.Button
  $b.Text = $text
  $b.Font = $font
  $b.FlatStyle = [System.Windows.Forms.FlatStyle]::Flat
  $b.FlatAppearance.BorderSize = $borderSize
  if ($borderSize -gt 0) { $b.FlatAppearance.BorderColor = $cBorder }
  $b.BackColor = $back
  $b.ForeColor = $fore
  $b.AutoSize = $false
  $m = [System.Windows.Forms.TextRenderer]::MeasureText($text, $font)
  $b.Height = Px 40
  $b.Width = $m.Width + (Px 36)
  if ($primary) { $b.Cursor = [System.Windows.Forms.Cursors]::Hand }
  $form.Controls.Add($b)
  return $b
}
# Primary "Save to my space" (connect.yes), the web's cobalt (--brand #2346B8,
# ink on hover/press), on the right; secondary "Not now" (connect.no) 12 px to
# its left.
$yes = New-FlatButton $cfg.yes $fBtnP $cCobalt $cWhite 0 $true
$yes.FlatAppearance.MouseOverBackColor = $cInk
$yes.FlatAppearance.MouseDownBackColor = $cInk
$no  = New-FlatButton $cfg.no  $fBtnS $cWhite $cInk 1 $false
$ok  = New-FlatButton $cfg.ok  $fBtnP $cCobalt $cWhite 0 $true
$ok.FlatAppearance.MouseOverBackColor = $cInk
$ok.FlatAppearance.MouseDownBackColor = $cInk
$yes.Location = New-Object System.Drawing.Point(((Px 480) - (Px 28) - $yes.Width), $btnY)
$no.Location  = New-Object System.Drawing.Point(($yes.Left - (Px 12) - $no.Width), $btnY)
$ok.Location  = New-Object System.Drawing.Point(((Px 480) - (Px 28) - $ok.Width), $btnY)
$ok.Visible = $false
$form.AcceptButton = $yes
$form.CancelButton = $no
if ($shot) {
  $form.Add_Shown({
    Start-Sleep -Milliseconds 500
    $b = $form.Bounds
    $bmp = New-Object System.Drawing.Bitmap($b.Width, $b.Height)
    $g = [System.Drawing.Graphics]::FromImage($bmp)
    $g.CopyFromScreen($b.Location, [System.Drawing.Point]::Empty, $b.Size)
    $bmp.Save($shot, [System.Drawing.Imaging.ImageFormat]::Png)
    $g.Dispose(); $bmp.Dispose()
    $script:answered = $true
    $form.Close()
  })
}
# Read the program's state lines without blocking the interface thread (BV-145,
# BV-146, BV-147). A dedicated runspace reads [Console]::In line by line on its
# own thread into $q; the UI Timer drains $q and handles each line ("number <N>",
# "done", "expired", "failed"), stopping on the end marker. The message loop stays
# free to paint throughout, and the interface thread never reads [Console]::In
# after the config line.
$script:q = New-Object System.Collections.Concurrent.ConcurrentQueue[string]
$script:eof = [char]0 + 'eof'
$script:reader = $null
$script:rsps = $null
$script:rs = $null
$timer = New-Object System.Windows.Forms.Timer
$timer.Interval = 200
# BV-227: while it waits for the confirmation, the window shows, in this order,
# connect.waiting, the address in a read-only box the person can select and copy,
# connect.code with the code as XXXX-XXXX (when the program sends one) and
# connect.time. They come in one "wait <base64 JSON>" line; the final state hides
# them.
$waitl = New-Object System.Windows.Forms.Label
$waitl.AutoSize = $true; $waitl.MaximumSize = New-Object System.Drawing.Size((Px 424), 0)
$waitl.Font = $fBody; $waitl.ForeColor = $cInk; $waitl.BackColor = $cWhite
$waitl.Location = New-Object System.Drawing.Point((Px 28), (Px 28)); $waitl.Visible = $false
$form.Controls.Add($waitl)
$urlBox = New-Object System.Windows.Forms.TextBox
$urlBox.ReadOnly = $true; $urlBox.Multiline = $true; $urlBox.WordWrap = $true
$urlBox.BorderStyle = [System.Windows.Forms.BorderStyle]::FixedSingle
$urlBox.Font = $fBody; $urlBox.ForeColor = $cInk; $urlBox.BackColor = $cWhite
$urlBox.Width = Px 424; $urlBox.Visible = $false
$form.Controls.Add($urlBox)
$codel = New-Object System.Windows.Forms.Label
$codel.AutoSize = $true; $codel.MaximumSize = New-Object System.Drawing.Size((Px 424), 0)
$codel.Font = $fBody; $codel.ForeColor = $cInk; $codel.BackColor = $cWhite; $codel.Visible = $false
$form.Controls.Add($codel)
$timel = New-Object System.Windows.Forms.Label
$timel.AutoSize = $true; $timel.MaximumSize = New-Object System.Drawing.Size((Px 424), 0)
$timel.Font = $fBody; $timel.ForeColor = $cMuted; $timel.BackColor = $cWhite; $timel.Visible = $false
$form.Controls.Add($timel)
function Show-Wait($b64) {
  $w = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String(([string]$b64).Trim())) | ConvertFrom-Json
  $waitl.Text = $w.waiting; $waitl.Visible = $true
  $urlBox.Text = $w.url
  $lines = [System.Windows.Forms.TextRenderer]::MeasureText($w.url, $fBody, (New-Object System.Drawing.Size((Px 416), 0)), [System.Windows.Forms.TextFormatFlags]::WordBreak).Height
  $urlBox.Height = $lines + (Px 10)
  $urlBox.Location = New-Object System.Drawing.Point((Px 28), ($waitl.Bottom + (Px 8))); $urlBox.Visible = $true
  $y = $urlBox.Bottom + (Px 12)
  if ($w.code) {
    $codel.Text = $w.code; $codel.Location = New-Object System.Drawing.Point((Px 28), $y); $codel.Visible = $true
    $y = $codel.Bottom + (Px 8)
  }
  $timel.Text = $w.time; $timel.Location = New-Object System.Drawing.Point((Px 28), $y); $timel.Visible = $true
  $need = $timel.Bottom + (Px 28)
  if ($need -gt $form.ClientSize.Height) { $form.ClientSize = New-Object System.Drawing.Size((Px 480), $need) }
  if ($selftest) {
    [Console]::Out.WriteLine('WAITLABEL=' + $waitl.Text); [Console]::Out.WriteLine('URLBOX=' + $urlBox.Text)
    [Console]::Out.WriteLine('CODELABEL=' + $codel.Text); [Console]::Out.WriteLine('TIMELABEL=' + $timel.Text); [Console]::Out.Flush()
  }
}
function Show-Result($text) {
  $waitl.Visible = $false; $urlBox.Visible = $false; $codel.Visible = $false; $timel.Visible = $false
  $resultl.Text = $text
  $resultl.Visible = $true
  $ok.Visible = $true
  if ($selftest) { [Console]::Out.WriteLine('RESULT=' + $text); [Console]::Out.Flush(); $form.Close() }
}
function Handle-Line($line) {
  $parts = ([string]$line).Split(' ', 2)
  switch ($parts[0]) {
    'number' {
      # BV-164: not shown; $numValue is set only for the self-test's liveness echo.
      $numValue.Text = $parts[1]
      if ($selftest) { [Console]::Out.WriteLine('NUMLABEL=' + $numValue.Text); [Console]::Out.Flush() }
    }
    'wait'    { Show-Wait $parts[1] }
    'done'    { Show-Result $cfg.done }
    'expired' { Show-Result $cfg.expired }
    'failed'  { Show-Result $cfg.failed }
  }
}
function Start-Reading {
  $ql.Visible = $false; $tl.Visible = $false
  $yes.Visible = $false; $no.Visible = $false
  $timer.Start()
  if ($readmode -eq 'consolein_async') {
    # BV-145's reader: [Console]::In is a SyncTextReader whose ReadLineAsync is
    # Task.FromResult(ReadLine()), so this first poll blocks the interface thread.
    $script:reader = [Console]::In.ReadLineAsync()
    return
  }
  if ($readmode -eq 'backgroundworker') {
    # v0.7.0's reader: the DoWork scriptblock runs on a thread-pool thread with no
    # runspace, so it fails ("There is no Runspace available...") and the worker
    # ends in error; ProgressChanged never fires and the window stays blank.
    $worker = New-Object System.ComponentModel.BackgroundWorker
    $worker.WorkerReportsProgress = $true
    $worker.Add_DoWork({
      while ($true) {
        $line = [Console]::In.ReadLine()
        if ($line -eq $null) { break }
        $worker.ReportProgress(0, $line)
      }
    })
    $worker.Add_ProgressChanged({ Handle-Line $_.UserState })
    $worker.Add_RunWorkerCompleted({
      if ($selftest -and $_.Error -ne $null) { [Console]::Out.WriteLine('WORKERERROR=' + $_.Error.GetType().Name); [Console]::Out.Flush() }
    })
    $worker.RunWorkerAsync()
    return
  }
  # The fix: a dedicated runspace reads [Console]::In on its own thread into $q,
  # ending with the marker. The interface thread only drains $q (from the Timer).
  $script:rs = [runspacefactory]::CreateRunspace()
  $script:rs.Open()
  $script:rs.SessionStateProxy.SetVariable('q', $script:q)
  $script:rs.SessionStateProxy.SetVariable('eofmarker', $script:eof)
  $script:rsps = [powershell]::Create()
  $script:rsps.Runspace = $script:rs
  [void]$script:rsps.AddScript('while ($null -ne ($l = [Console]::In.ReadLine())) { $q.Enqueue($l) }; $q.Enqueue($eofmarker)')
  [void]$script:rsps.BeginInvoke()
}
$timer.Add_Tick({
  if ($selftest) { [Console]::Out.WriteLine('TICK'); [Console]::Out.Flush() }
  if ($readmode -eq 'backgroundworker') { return }
  if ($readmode -eq 'consolein_async') {
    if ($script:reader -ne $null -and $script:reader.IsCompleted) {
      $line = $script:reader.Result
      if ($line -eq $null) { $timer.Stop(); $script:reader = $null; return }
      Handle-Line $line
      if ($script:reader -ne $null) { $script:reader = [Console]::In.ReadLineAsync() }
    }
    return
  }
  $line = $null
  while ($script:q.TryDequeue([ref]$line)) {
    # Input ended: RosmarOps is done with the window (it only closes the input
    # after the window was answered, or to end it), so the window closes too.
    if ($line -eq $script:eof) { $timer.Stop(); $form.Close(); return }
    Handle-Line $line
  }
})
$yes.Add_Click({
  $script:answered = $true
  [Console]::Out.WriteLine('connect')
  [Console]::Out.Flush()
  Start-Reading
})
$no.Add_Click({ $form.Close() })
$ok.Add_Click({ [Console]::Out.WriteLine('ok'); [Console]::Out.Flush(); $form.Close() })
if ($selftest) {
  # Drive the window without a click: prove it painted (Shown), then read, so a
  # headless CI run can check the number appears and the Timer keeps ticking
  # while no line has arrived yet (the interface thread is alive). Test only.
  $form.Add_Shown({
    [Console]::Out.WriteLine('SHOWN')
    [Console]::Out.WriteLine('DPI=' + $form.DeviceDpi)
    [Console]::Out.WriteLine('CLIENT=' + $form.ClientSize.Width + ',' + $form.ClientSize.Height)
    [Console]::Out.WriteLine('TITLE=' + $ql.Left + ',' + $ql.Top + ',' + $ql.Width + ',' + $ql.Height)
    [Console]::Out.WriteLine('BODY=' + $tl.Left + ',' + $tl.Top + ',' + $tl.Width + ',' + $tl.Height)
    [Console]::Out.WriteLine('YES=' + $yes.Left + ',' + $yes.Top + ',' + $yes.Width + ',' + $yes.Height)
    [Console]::Out.WriteLine('NO=' + $no.Left + ',' + $no.Top + ',' + $no.Width + ',' + $no.Height)
    [Console]::Out.WriteLine('CLIENTRECT=' + $form.ClientRectangle.Width + ',' + $form.ClientRectangle.Height)
    [Console]::Out.WriteLine('VIS=' + $yes.Visible + ',' + $no.Visible)
    [Console]::Out.WriteLine('PT=' + $ql.Font.SizeInPoints + ',' + $tl.Font.SizeInPoints + ',' + $yes.Font.SizeInPoints + ',' + $no.Font.SizeInPoints)
    [Console]::Out.WriteLine('TEXTW=' + ([System.Windows.Forms.TextRenderer]::MeasureText($cfg.yes, $fBtnP).Width) + ',' + ([System.Windows.Forms.TextRenderer]::MeasureText($cfg.no, $fBtnS).Width) + ',' + (Px 36))
    [Console]::Out.WriteLine('BORDER=' + $form.FormBorderStyle + ' MAX=' + $form.MaximizeBox + ' MIN=' + $form.MinimizeBox + ' TOP=' + $form.TopMost)
    [Console]::Out.WriteLine('FORMBACK=' + $form.BackColor.ToArgb())
    [Console]::Out.WriteLine('YESBACK=' + $yes.BackColor.ToArgb() + ' YESFORE=' + $yes.ForeColor.ToArgb() + ' YESBORDER=' + $yes.FlatAppearance.BorderSize + ' YESFLAT=' + $yes.FlatStyle + ' YESMOVER=' + $yes.FlatAppearance.MouseOverBackColor.ToArgb() + ' YESMDOWN=' + $yes.FlatAppearance.MouseDownBackColor.ToArgb())
    [Console]::Out.WriteLine('NOBACK=' + $no.BackColor.ToArgb() + ' NOFORE=' + $no.ForeColor.ToArgb() + ' NOBORDER=' + $no.FlatAppearance.BorderSize + ' NOBORDERCOLOR=' + $no.FlatAppearance.BorderColor.ToArgb() + ' NOFLAT=' + $no.FlatStyle)
    # Icon: scan the title-bar icon for a rosemary-green (#6F8F78 +/-10) pixel, as
    # BV-149 does for the exe icon, so the self-test can prove it is not the
    # generic WinForms/PowerShell icon.
    $iconRosemary = $false
    try {
      $ib = $form.Icon.ToBitmap()
      for ($yy = 0; $yy -lt $ib.Height -and -not $iconRosemary; $yy++) {
        for ($xx = 0; $xx -lt $ib.Width -and -not $iconRosemary; $xx++) {
          $p = $ib.GetPixel($xx, $yy)
          if (([math]::Abs($p.R - 111) -le 10) -and ([math]::Abs($p.G - 143) -le 10) -and ([math]::Abs($p.B - 120) -le 10)) { $iconRosemary = $true }
        }
      }
      $ib.Dispose()
    } catch { }
    [Console]::Out.WriteLine('ICONROSEMARY=' + $iconRosemary)
    [Console]::Out.Flush()
    $script:answered = $true
    Start-Reading
  })
}
[void]$form.ShowDialog()
# Stop the reader runspace on close; closing stdin (the caller does) ends its
# ReadLine, so Stop returns without hanging. Guarded so close never fails.
try {
  if ($script:rsps -ne $null) { $script:rsps.Stop() }
  if ($script:rs -ne $null) { $script:rs.Dispose() }
} catch { }
if (-not $script:answered) { [Console]::Out.WriteLine('no'); [Console]::Out.Flush() }`

// problemWindowScript is the WinForms window. It reads the base64 JSON config
// on the first stdin line, draws the question with a primary "Send" button, a
// "Not now" button, a "See what is sent" toggle that reveals the exact JSON, an
// "Add a comment" toggle that reveals a comment box and an email box, and the
// "send the next ones without asking" checkbox. On Send/Not now/close it prints
// four lines (decision, remember, base64 comment, base64 email) and exits.
const problemWindowScript = `
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing
[System.Windows.Forms.Application]::EnableVisualStyles()

$b64 = [Console]::In.ReadLine()
$json = [System.Text.Encoding]::UTF8.GetString([Convert]::FromBase64String($b64))
$cfg = $json | ConvertFrom-Json

$cInk    = [System.Drawing.Color]::FromArgb(17,24,39)
$cCobalt = [System.Drawing.Color]::FromArgb(37,99,235)
$cWhite  = [System.Drawing.Color]::White
$cPaper  = [System.Drawing.Color]::FromArgb(249,250,251)
$cBorder = [System.Drawing.Color]::FromArgb(209,213,219)

$fTitle = New-Object System.Drawing.Font('Segoe UI',13,[System.Drawing.FontStyle]::Bold)
$fBody  = New-Object System.Drawing.Font('Segoe UI',10)
$fMono  = New-Object System.Drawing.Font('Consolas',9)

$form = New-Object System.Windows.Forms.Form
Set-RosmarOpsWindowIdentity $form
$form.Text = 'RosmarOps'
$form.StartPosition = 'CenterScreen'
$form.FormBorderStyle = 'FixedDialog'
$form.MaximizeBox = $false
$form.MinimizeBox = $false
$form.BackColor = $cWhite
$form.Font = $fBody
try { if ($cfg.icon -and (Test-Path $cfg.icon)) { $form.Icon = [System.Drawing.Icon]::ExtractAssociatedIcon($cfg.icon) } } catch {}

$title = New-Object System.Windows.Forms.Label
$title.Text = $cfg.title
$title.Font = $fTitle
$title.ForeColor = $cInk
$title.AutoSize = $false
$title.SetBounds(24,0,412,28)
$form.Controls.Add($title)

$text = New-Object System.Windows.Forms.Label
$text.Text = $cfg.text
$text.Font = $fBody
$text.ForeColor = $cInk
$text.AutoSize = $false
$text.SetBounds(24,0,412,70)
$form.Controls.Add($text)

$see = New-Object System.Windows.Forms.LinkLabel
$see.Text = $cfg.see
$see.SetBounds(24,0,412,20)
$form.Controls.Add($see)

# BV-211 S4: one line per field, monospaced, vertical scroll. Go's indented
# JSON uses LF; a WinForms TextBox needs its Lines set so each field shows on
# its own line instead of a single strip.
$preview = New-Object System.Windows.Forms.TextBox
$preview.Multiline = $true
$preview.ReadOnly = $true
$preview.WordWrap = $false
$preview.ScrollBars = 'Vertical'
$preview.Font = $fMono
$preview.BackColor = $cPaper
$preview.Lines = [regex]::Split($cfg.preview, "\r?\n")
$preview.SetBounds(24,0,412,120)
$preview.Visible = $false
$form.Controls.Add($preview)

$fold = New-Object System.Windows.Forms.LinkLabel
$fold.Text = $cfg.fold
$fold.SetBounds(24,0,412,20)
$form.Controls.Add($fold)

$commentLbl = New-Object System.Windows.Forms.Label
$commentLbl.Text = $cfg.comment_q
$commentLbl.AutoSize = $false
$commentLbl.SetBounds(24,0,412,18)
$commentLbl.Visible = $false
$form.Controls.Add($commentLbl)

$comment = New-Object System.Windows.Forms.TextBox
$comment.Multiline = $true
$comment.ScrollBars = 'Vertical'
$comment.SetBounds(24,0,412,44)
$comment.Visible = $false
$form.Controls.Add($comment)

$emailLbl = New-Object System.Windows.Forms.Label
$emailLbl.Text = $cfg.email_q
$emailLbl.AutoSize = $false
$emailLbl.SetBounds(24,0,412,18)
$emailLbl.Visible = $false
$form.Controls.Add($emailLbl)

$email = New-Object System.Windows.Forms.TextBox
$email.SetBounds(24,0,412,24)
$email.Visible = $false
$form.Controls.Add($email)

$remember = New-Object System.Windows.Forms.CheckBox
$remember.Text = $cfg.remember
$remember.AutoSize = $true
$remember.SetBounds(24,0,412,22)
$form.Controls.Add($remember)

$send = New-Object System.Windows.Forms.Button
$send.Text = $cfg.send
$send.BackColor = $cCobalt
$send.ForeColor = $cWhite
$send.FlatStyle = 'Flat'
$send.FlatAppearance.BorderSize = 0
$send.SetBounds(236,0,100,32)
$form.Controls.Add($send)

$no = New-Object System.Windows.Forms.Button
$no.Text = $cfg.not_now
$no.BackColor = $cWhite
$no.ForeColor = $cInk
$no.FlatStyle = 'Flat'
$no.FlatAppearance.BorderColor = $cBorder
$no.SetBounds(120,0,110,32)
$form.Controls.Add($no)

# BV-211 S4: lay the window out to fit what is visible, with no white gap when
# the folds are closed, and grow it when one opens.
function Relayout {
  $y = 20
  $title.Top = $y; $y += 36
  $text.Top = $y; $y += 74
  $see.Top = $y; $y += 24
  if ($preview.Visible) { $preview.Top = $y; $y += $preview.Height + 10 }
  $fold.Top = $y; $y += 26
  if ($comment.Visible) {
    $commentLbl.Top = $y; $y += 20
    $comment.Top = $y; $y += $comment.Height + 8
    $emailLbl.Top = $y; $y += 20
    $email.Top = $y; $y += $email.Height + 10
  }
  $remember.Top = $y; $y += 32
  $send.Top = $y; $no.Top = $y; $y += 32 + 20
  $form.ClientSize = New-Object System.Drawing.Size(460, $y)
}

$see.Add_LinkClicked({ $preview.Visible = -not $preview.Visible; Relayout })

$foldState = $false
$fold.Add_LinkClicked({
  $script:foldState = -not $script:foldState
  $commentLbl.Visible = $script:foldState
  $comment.Visible = $script:foldState
  $emailLbl.Visible = $script:foldState
  $email.Visible = $script:foldState
  Relayout
})

Relayout
$script:decision = 'cancel'
$send.Add_Click({ $script:decision = 'send'; $form.Close() })
$no.Add_Click({ $script:decision = 'cancel'; $form.Close() })
$form.AcceptButton = $send

[void]$form.ShowDialog()

function Enc([string]$s) { if ([string]::IsNullOrEmpty($s)) { return '' } else { return [Convert]::ToBase64String([System.Text.Encoding]::UTF8.GetBytes($s)) } }
$rememberOut = '0'; if ($remember.Checked) { $rememberOut = '1' }
[Console]::Out.WriteLine($script:decision)
[Console]::Out.WriteLine($rememberOut)
[Console]::Out.WriteLine((Enc $comment.Text))
[Console]::Out.WriteLine((Enc $email.Text))
`

// problemBoxScript draws the box from the base64 JSON config on stdin, prints
// "primary" or "secondary" on the click, and auto-closes after 60 s as primary.
const problemBoxScript = `
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing
[System.Windows.Forms.Application]::EnableVisualStyles()
$b64 = [Console]::In.ReadLine()
$cfg = [System.Text.Encoding]::UTF8.GetString([Convert]::FromBase64String($b64)) | ConvertFrom-Json

$cInk    = [System.Drawing.Color]::FromArgb(17,24,39)
$cCobalt = [System.Drawing.Color]::FromArgb(37,99,235)
$cWhite  = [System.Drawing.Color]::White
$cBorder = [System.Drawing.Color]::FromArgb(209,213,219)

$form = New-Object System.Windows.Forms.Form
Set-RosmarOpsWindowIdentity $form
$form.Text = 'RosmarOps'
$form.StartPosition = 'CenterScreen'
$form.FormBorderStyle = 'FixedDialog'
$form.MaximizeBox = $false
$form.MinimizeBox = $false
$form.BackColor = $cWhite
$form.ClientSize = New-Object System.Drawing.Size(420,130)
$form.Font = New-Object System.Drawing.Font('Segoe UI',10)
try { if ($cfg.icon -and (Test-Path $cfg.icon)) { $form.Icon = [System.Drawing.Icon]::ExtractAssociatedIcon($cfg.icon) } } catch {}

$label = New-Object System.Windows.Forms.Label
$label.Text = $cfg.body
$label.ForeColor = $cInk
$label.AutoSize = $false
$label.SetBounds(24,20,372,56)
$form.Controls.Add($label)

$script:choice = 'primary'

$primary = New-Object System.Windows.Forms.Button
$primary.Text = $cfg.primary
$primary.BackColor = $cCobalt
$primary.ForeColor = $cWhite
$primary.FlatStyle = 'Flat'
$primary.FlatAppearance.BorderSize = 0
$primary.SetBounds(320,88,76,30)
$primary.Add_Click({ $script:choice = 'primary'; $form.Close() })
$form.Controls.Add($primary)
$form.AcceptButton = $primary

if ($cfg.secondary) {
  $secondary = New-Object System.Windows.Forms.Button
  $secondary.Text = $cfg.secondary
  $secondary.BackColor = $cWhite
  $secondary.ForeColor = $cInk
  $secondary.FlatStyle = 'Flat'
  $secondary.FlatAppearance.BorderColor = $cBorder
  $secondary.SetBounds(96,88,216,30)
  $secondary.Add_Click({ $script:choice = 'secondary'; $form.Close() })
  $form.Controls.Add($secondary)
}

$timer = New-Object System.Windows.Forms.Timer
$timer.Interval = 60000
$timer.Add_Tick({ $script:choice = 'primary'; $timer.Stop(); $form.Close() })
$timer.Start()

[void]$form.ShowDialog()
[Console]::Out.WriteLine($script:choice)
`

// usageWindowScript is the usage statistics window (BV-286), built from the
// connect window's pieces (connectWindowScript: the same form, colours, fonts,
// scale and flat buttons) without changing it. A paragraph with no text is
// left out. The first stdin line is the
// base64 JSON config. The window writes SHOWN once it has painted, then one
// answer line: "yes" («Allow statistics»: the window then shows its thank-you, which
// closes with OK, the X, or by itself after 60 seconds), "no" («Don't send
// statistics»: the window closes) or "later" (closed with the X or Esc before
// answering).
// There is no default or cancel button and no button has the focus when it
// opens, so Enter and the space bar do nothing until the person moves the
// focus to a button with Tab; Esc closes like the X. Under Constrained
// Language Mode Add-Type fails and PowerShell exits before SHOWN, which the
// caller treats as «no window» and asks in the console.
//
// ROSMAROPS_USAGE_WINDOW_SELFTEST makes the window report its layout and
// close itself as "later" (the journeys on Windows); with
// ROSMAROPS_USAGE_WINDOW_SELFTEST_ANSWER set to yes, no or keys it presses
// that button, or types Enter, the space bar and Esc, for the Windows CI
// self-test. ROSMAROPS_USAGE_WINDOW_SHOT (a PNG path), _SHOT_SCALE and
// _SHOT_STATE (question or thanks) capture the window for the screenshots.
// None is ever set in production.
const usageWindowScript = `$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing
$selftest = -not [string]::IsNullOrEmpty($env:ROSMAROPS_USAGE_WINDOW_SELFTEST)
$stAnswer = $env:ROSMAROPS_USAGE_WINDOW_SELFTEST_ANSWER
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
# The connect window's look and its single scale mechanism (see
# connectWindowScript): $f is 1 in production, and only the screenshots scale.
$shot = $env:ROSMAROPS_USAGE_WINDOW_SHOT
$shotScale = $env:ROSMAROPS_USAGE_WINDOW_SHOT_SCALE
$shotState = $env:ROSMAROPS_USAGE_WINDOW_SHOT_STATE
$f = 1.0
if ($shot -and $shotScale) { $f = [double]$shotScale }
function Px($n) { return [int][math]::Round([double]$n * $f) }
$cWhite  = [System.Drawing.ColorTranslator]::FromHtml('#FFFFFF')
$cInk    = [System.Drawing.ColorTranslator]::FromHtml('#1B1A18')
$cMuted  = [System.Drawing.ColorTranslator]::FromHtml('#4F4C46')
$cBorder = [System.Drawing.ColorTranslator]::FromHtml('#C9C5BC')
$cCobalt = [System.Drawing.ColorTranslator]::FromHtml('#2346B8')
$fTitle  = New-Object System.Drawing.Font('Segoe UI Semibold', [single](15 * $f))
$fBody   = New-Object System.Drawing.Font('Segoe UI', [single](10.5 * $f))
$fStrong = New-Object System.Drawing.Font('Segoe UI Semibold', [single](10.5 * $f))
$fBtnP   = New-Object System.Drawing.Font('Segoe UI Semibold', [single](10.5 * $f))
$fBtnS   = New-Object System.Drawing.Font('Segoe UI', [single](10.5 * $f))
$form = New-Object System.Windows.Forms.Form
Set-RosmarOpsWindowIdentity $form
$form.Text = $cfg.title
if ($shot) { $form.AutoScaleMode = [System.Windows.Forms.AutoScaleMode]::None }
else { $form.AutoScaleMode = [System.Windows.Forms.AutoScaleMode]::Dpi; $form.AutoScaleDimensions = New-Object System.Drawing.SizeF(96, 96) }
$form.TopMost = $true
$form.FormBorderStyle = 'FixedSingle'
$form.StartPosition = 'CenterScreen'
$form.BackColor = $cWhite
$form.ClientSize = New-Object System.Drawing.Size((Px 480), (Px 248))
$form.MaximizeBox = $false
$form.MinimizeBox = $false
$iconSet = $false
if ($cfg.icon -and (Test-Path -LiteralPath $cfg.icon)) {
  try { $ic = [System.Drawing.Icon]::ExtractAssociatedIcon($cfg.icon); if ($ic -ne $null) { $form.Icon = $ic; $iconSet = $true } } catch { }
}
if (-not $iconSet -and $cfg.iconfallback -and (Test-Path -LiteralPath $cfg.iconfallback)) {
  try { $form.Icon = New-Object System.Drawing.Icon($cfg.iconfallback); $iconSet = $true } catch { }
}
# '' until the person answers; 'yes' or 'no' once written.
$script:result = ''
function New-Para($text, $font, $fore, $y) {
  $l = New-Object System.Windows.Forms.Label
  $l.AutoSize = $true
  $l.MaximumSize = New-Object System.Drawing.Size((Px 424), 0)
  $l.Font = $font; $l.ForeColor = $fore; $l.BackColor = $cWhite
  $l.Text = $text
  $l.Location = New-Object System.Drawing.Point((Px 28), $y)
  $form.Controls.Add($l)
  return $l
}
# Title at (28, 28); then why, body, never (Semibold, ink) and check, each 424
# wide: the first 12 px under the title, the others 10 px apart. A paragraph
# with no text (the question has only a body) is hidden and takes no
# room: the next one goes where it would have gone. (A control reads as not
# visible until the form is shown, so this looks at the text, not Visible.)
function Next-Y($prev, $gap) { if ([string]::IsNullOrEmpty($prev.Text)) { return $prev.Top } else { return $prev.Bottom + (Px $gap) } }
function Hide-Empty($l) { if ([string]::IsNullOrEmpty($l.Text)) { $l.Visible = $false; $l.Height = 0 } }
$tl = New-Para $cfg.titletext $fTitle $cInk (Px 28)
$wl = New-Para $cfg.why $fBody $cMuted ($tl.Bottom + (Px 12)); Hide-Empty $wl
$bl = New-Para $cfg.body $fBody $cMuted (Next-Y $wl 10); Hide-Empty $bl
$nl = New-Para $cfg.never $fStrong $cInk (Next-Y $bl 10); Hide-Empty $nl
$cl = New-Para $cfg.check $fBody $cMuted (Next-Y $nl 10); Hide-Empty $cl
# The last paragraph with text: a hidden auto-sized label keeps its height,
# so its Bottom cannot place the buttons.
$last = $tl
foreach ($para in @($wl, $bl, $nl, $cl)) { if (-not [string]::IsNullOrEmpty($para.Text)) { $last = $para } }
# The thank-you (usage.window.thanks) replaces them at (28, 28).
$thl = New-Para $cfg.thanks $fBody $cMuted (Px 28)
$thl.Visible = $false
# The window grows with the text; the buttons never wrap: 16 px under the last
# paragraph and 28 px from the bottom edge.
$clientH = $last.Bottom + (Px 16) + (Px 40) + (Px 28)
$form.ClientSize = New-Object System.Drawing.Size((Px 480), $clientH)
$btnY = $clientH - (Px 28) - (Px 40)
function New-FlatButton($text, $font, $back, $fore, $borderSize, $primary) {
  $b = New-Object System.Windows.Forms.Button
  $b.Text = $text
  $b.Font = $font
  $b.FlatStyle = [System.Windows.Forms.FlatStyle]::Flat
  $b.FlatAppearance.BorderSize = $borderSize
  if ($borderSize -gt 0) { $b.FlatAppearance.BorderColor = $cBorder }
  $b.BackColor = $back
  $b.ForeColor = $fore
  $b.AutoSize = $false
  $m = [System.Windows.Forms.TextRenderer]::MeasureText($text, $font)
  $b.Height = Px 40
  $b.Width = $m.Width + (Px 36)
  if ($primary) { $b.Cursor = [System.Windows.Forms.Cursors]::Hand }
  $form.Controls.Add($b)
  return $b
}
# The two answers weigh the same: "Allow statistics" on the right, 28 px from
# the edge, and "Don't send statistics" 12 px to its left, both white with a
# 1 px border and ink text, the same font, the same hand cursor and the same
# width (the wider of the two). The thank-you has one primary button, OK, on
# the right.
$yes = New-FlatButton $cfg.yes $fBtnS $cWhite $cInk 1 $true
$no  = New-FlatButton $cfg.no  $fBtnS $cWhite $cInk 1 $true
$bw = [math]::Max($yes.Width, $no.Width)
$yes.Width = $bw; $no.Width = $bw
$ok  = New-FlatButton $cfg.ok  $fBtnP $cCobalt $cWhite 0 $true
$ok.FlatAppearance.MouseOverBackColor = $cInk
$ok.FlatAppearance.MouseDownBackColor = $cInk
$yes.Location = New-Object System.Drawing.Point(((Px 480) - (Px 28) - $yes.Width), $btnY)
$no.Location  = New-Object System.Drawing.Point(($yes.Left - (Px 12) - $no.Width), $btnY)
$ok.Location  = New-Object System.Drawing.Point(((Px 480) - (Px 28) - $ok.Width), $btnY)
$ok.Visible = $false
# No default button and no cancel button: Enter and Esc are handled below.
$form.AcceptButton = $null
$form.CancelButton = $null
# The window sees the keys first. Esc closes it like the X. Until the person
# moves the focus to a button with Tab, Enter and the space bar do nothing.
$form.KeyPreview = $true
$script:tabbed = $false
$form.Add_KeyDown({
  param($s, $e)
  if ($e.KeyCode -eq [System.Windows.Forms.Keys]::Escape) { $e.Handled = $true; $e.SuppressKeyPress = $true; $form.Close(); return }
  if ($e.KeyCode -eq [System.Windows.Forms.Keys]::Tab) { $script:tabbed = $true; return }
  if (-not $script:tabbed -and ($e.KeyCode -eq [System.Windows.Forms.Keys]::Return -or $e.KeyCode -eq [System.Windows.Forms.Keys]::Space)) { $e.Handled = $true; $e.SuppressKeyPress = $true }
})
$form.Add_KeyUp({
  param($s, $e)
  if (-not $script:tabbed -and ($e.KeyCode -eq [System.Windows.Forms.Keys]::Return -or $e.KeyCode -eq [System.Windows.Forms.Keys]::Space)) { $e.Handled = $true }
})
# The thank-you closes by itself after 60 seconds.
$thanksTimer = New-Object System.Windows.Forms.Timer
$thanksTimer.Interval = 60000
$thanksTimer.Add_Tick({ $thanksTimer.Stop(); $form.Close() })
# The thank-you fits its content: 28 px above the text, 16 px between it and
# OK, 28 px below. The width stays and so does the top-left corner. Sizes are
# in the window's current scale (the window may be scaled for the screen's
# DPI by now), read from its width, which is 480 at that scale.
function Show-Thanks {
  $tl.Visible = $false; $wl.Visible = $false; $bl.Visible = $false; $nl.Visible = $false; $cl.Visible = $false
  $yes.Visible = $false; $no.Visible = $false
  $k = $form.ClientSize.Width / 480.0
  $at = $form.Location
  $okY = $thl.Bottom + [int][math]::Round(16 * $k)
  $ok.Location = New-Object System.Drawing.Point($ok.Left, $okY)
  $form.ClientSize = New-Object System.Drawing.Size($form.ClientSize.Width, ($okY + $ok.Height + [int][math]::Round(28 * $k)))
  $form.Location = $at
  $thl.Visible = $true
  $ok.Visible = $true
  $script:tabbed = $false
  $form.ActiveControl = $null
  $thanksTimer.Start()
}
$yes.Add_Click({
  if ($script:result -ne '') { return }
  $script:result = 'yes'
  [Console]::Out.WriteLine('yes'); [Console]::Out.Flush()
  Show-Thanks
})
$no.Add_Click({
  if ($script:result -ne '') { return }
  $script:result = 'no'
  [Console]::Out.WriteLine('no'); [Console]::Out.Flush()
  $form.Close()
})
$ok.Add_Click({ $form.Close() })
function Write-Layout($prefix) {
  [Console]::Out.WriteLine($prefix + 'CLIENT=' + $form.ClientSize.Width + ',' + $form.ClientSize.Height)
  [Console]::Out.WriteLine($prefix + 'POS=' + $form.Location.X + ',' + $form.Location.Y)
  [Console]::Out.WriteLine($prefix + 'THFONT=' + $thl.Font.Name + ',' + $thl.Font.SizeInPoints + ',' + $thl.ForeColor.ToArgb() + ',' + $thl.MaximumSize.Width)
  foreach ($p in @(@('TITLE', $tl), @('WHY', $wl), @('BODY', $bl), @('NEVER', $nl), @('CHECK', $cl), @('THANKS', $thl), @('YES', $yes), @('NO', $no), @('OK', $ok))) {
    $c = $p[1]
    [Console]::Out.WriteLine($prefix + $p[0] + '=' + $c.Left + ',' + $c.Top + ',' + $c.Width + ',' + $c.Height + ',' + $c.Visible)
  }
  [Console]::Out.WriteLine($prefix + 'PT=' + $tl.Font.SizeInPoints + ',' + $wl.Font.SizeInPoints + ',' + $nl.Font.Bold + ',' + $nl.Font.Name + ',' + $yes.Font.SizeInPoints)
  [Console]::Out.WriteLine($prefix + 'TEXTW=' + ([System.Windows.Forms.TextRenderer]::MeasureText($cfg.yes, $fBtnS).Width) + ',' + ([System.Windows.Forms.TextRenderer]::MeasureText($cfg.no, $fBtnS).Width) + ',' + ([System.Windows.Forms.TextRenderer]::MeasureText($cfg.ok, $fBtnP).Width) + ',' + (Px 36))
  [Console]::Out.WriteLine($prefix + 'COLORS=' + $form.BackColor.ToArgb() + ',' + $tl.ForeColor.ToArgb() + ',' + $wl.ForeColor.ToArgb() + ',' + $nl.ForeColor.ToArgb() + ',' + $yes.BackColor.ToArgb() + ',' + $yes.ForeColor.ToArgb() + ',' + $yes.FlatAppearance.BorderSize + ',' + $no.BackColor.ToArgb() + ',' + $no.ForeColor.ToArgb() + ',' + $no.FlatAppearance.BorderSize)
  [Console]::Out.WriteLine($prefix + 'KEYS=accept:' + ($form.AcceptButton -eq $null) + ' cancel:' + ($form.CancelButton -eq $null) + ' preview:' + $form.KeyPreview + ' focus:' + ($form.ActiveControl -eq $null) + ' timer:' + $thanksTimer.Interval)
  [Console]::Out.WriteLine($prefix + 'FORM=' + $form.FormBorderStyle + ',' + $form.TopMost + ',' + $form.StartPosition + ',' + $form.Text)
  [Console]::Out.Flush()
}
$form.Add_Shown({
  # No button has the focus when the window opens.
  $form.ActiveControl = $null
  [Console]::Out.WriteLine('SHOWN'); [Console]::Out.Flush()
  if ($shot) {
    if ($shotState -eq 'thanks') { $script:result = 'shot'; Show-Thanks }
    $form.Refresh()
    Start-Sleep -Milliseconds 500
    $b = $form.Bounds
    $bmp = New-Object System.Drawing.Bitmap($b.Width, $b.Height)
    $g = [System.Drawing.Graphics]::FromImage($bmp)
    $g.CopyFromScreen($b.Location, [System.Drawing.Point]::Empty, $b.Size)
    $bmp.Save($shot, [System.Drawing.Imaging.ImageFormat]::Png)
    $g.Dispose(); $bmp.Dispose()
    $script:result = 'shot'
    $form.Close()
    return
  }
  if (-not $selftest) { return }
  Write-Layout ''
  switch ($stAnswer) {
    'yes' {
      $yes.PerformClick()
      Write-Layout 'T'
      $form.Close()
    }
    'no' { $no.PerformClick() }
    'keys' {
      # Type Enter and the space bar with no button chosen: the window must stay
      # open with no answer; then Esc closes it like the X.
      $kt = New-Object System.Windows.Forms.Timer
      $kt.Interval = 400
      $script:kstep = 0
      $kt.Add_Tick({
        $script:kstep++
        if ($script:kstep -eq 1) { $form.Activate(); [System.Windows.Forms.SendKeys]::SendWait('{ENTER}'); [System.Windows.Forms.SendKeys]::SendWait(' ') }
        elseif ($script:kstep -eq 2) { [Console]::Out.WriteLine('AFTERKEYS=open:' + $form.Visible + ' result:' + $script:result); [Console]::Out.Flush(); [System.Windows.Forms.SendKeys]::SendWait('{ESC}') }
        else { $kt.Stop(); if ($form.Visible) { $form.Close() } }
      })
      $kt.Start()
    }
    default { $form.Close() }
  }
})
[void]$form.ShowDialog()
if ($script:result -eq '') { [Console]::Out.WriteLine('later'); [Console]::Out.Flush() }`

// networkWindowScript is the «Scan my network» window: one window for the
// whole conversation. The first stdin line is the base64 JSON config (the
// window's title, its icon and the first step); then RosmarOps sends each
// next step as "step <base64 JSON>" and the window draws it in place: the
// text's first sentence on top, the rest under it, and the step's buttons,
// the primary one cobalt on the right. A dedicated runspace reads stdin into
// a concurrent queue that a UI Timer drains, as in the connect window, so
// the window keeps painting while it waits. A button writes "<seq> <id>";
// the X or Esc write "<seq> closed" and close it; the end of stdin closes it.
// No button has the focus and Enter or the space bar do nothing until the
// person moves to a button with Tab, on every step.
const networkWindowScript = `$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing
$selftest = -not [string]::IsNullOrEmpty($env:ROSMAROPS_NETWORK_WINDOW_SELFTEST)
# The self-test's answers, one per step: a button's id, 'keys' (Enter and
# the space bar, then Esc), 'x' (the X), 'wait' (nothing: the program moves
# on) or 'none' (nothing at all). Missing answers are 'none'.
$stAnswers = @()
if ($env:ROSMAROPS_NETWORK_WINDOW_SELFTEST_ANSWERS) { $stAnswers = $env:ROSMAROPS_NETWORK_WINDOW_SELFTEST_ANSWERS.Split(',') }
$shotDir = $env:ROSMAROPS_NETWORK_WINDOW_SHOT_DIR
$shotScale = $env:ROSMAROPS_NETWORK_WINDOW_SHOT_SCALE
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
$cWhite  = [System.Drawing.ColorTranslator]::FromHtml('#FFFFFF')
$cInk    = [System.Drawing.ColorTranslator]::FromHtml('#1B1A18')
$cMuted  = [System.Drawing.ColorTranslator]::FromHtml('#4F4C46')
$cBorder = [System.Drawing.ColorTranslator]::FromHtml('#C9C5BC')
$cCobalt = [System.Drawing.ColorTranslator]::FromHtml('#2346B8')
$fTitle  = New-Object System.Drawing.Font('Segoe UI Semibold', [single](15 * $f))
$fBody   = New-Object System.Drawing.Font('Segoe UI', [single](10.5 * $f))
$fBtnP   = New-Object System.Drawing.Font('Segoe UI Semibold', [single](10.5 * $f))
$fBtnS   = New-Object System.Drawing.Font('Segoe UI', [single](10.5 * $f))
$form = New-Object System.Windows.Forms.Form
Set-RosmarOpsWindowIdentity $form
$form.Text = $cfg.title
if ($shotDir) { $form.AutoScaleMode = [System.Windows.Forms.AutoScaleMode]::None }
else { $form.AutoScaleMode = [System.Windows.Forms.AutoScaleMode]::Dpi; $form.AutoScaleDimensions = New-Object System.Drawing.SizeF(96, 96) }
$form.TopMost = $true
$form.FormBorderStyle = 'FixedSingle'
$form.StartPosition = 'CenterScreen'
$form.BackColor = $cWhite
$form.ClientSize = New-Object System.Drawing.Size((Px 480), (Px 248))
$form.MaximizeBox = $false
$form.MinimizeBox = $false
$iconSet = $false
if ($cfg.icon -and (Test-Path -LiteralPath $cfg.icon)) {
  try { $ic = [System.Drawing.Icon]::ExtractAssociatedIcon($cfg.icon); if ($ic -ne $null) { $form.Icon = $ic; $iconSet = $true } } catch { }
}
if (-not $iconSet -and $cfg.iconfallback -and (Test-Path -LiteralPath $cfg.iconfallback)) {
  try { $form.Icon = New-Object System.Drawing.Icon($cfg.iconfallback); $iconSet = $true } catch { }
}
# The question at (28, 28), the rest of the text 12 px under it, both 424
# wide. The window grows with the text; the buttons sit 16 px under it and
# 28 px from the bottom edge.
function New-Para($font, $fore) {
  $l = New-Object System.Windows.Forms.Label
  $l.AutoSize = $true
  $l.MaximumSize = New-Object System.Drawing.Size((Px 424), 0)
  $l.Font = $font; $l.ForeColor = $fore; $l.BackColor = $cWhite
  $form.Controls.Add($l)
  return $l
}
$tl = New-Para $fTitle $cInk
$bl = New-Para $fBody $cMuted
function New-FlatButton($text, $primary) {
  $b = New-Object System.Windows.Forms.Button
  $b.Text = $text
  $b.FlatStyle = [System.Windows.Forms.FlatStyle]::Flat
  if ($primary) {
    # Cobalt, white text, ink on hover.
    $b.Font = $fBtnP
    $b.FlatAppearance.BorderSize = 0
    $b.BackColor = $cCobalt; $b.ForeColor = $cWhite
    $b.FlatAppearance.MouseOverBackColor = $cInk
    $b.FlatAppearance.MouseDownBackColor = $cInk
  } else {
    # White, 1 px border, ink text.
    $b.Font = $fBtnS
    $b.FlatAppearance.BorderSize = 1
    $b.FlatAppearance.BorderColor = $cBorder
    $b.BackColor = $cWhite; $b.ForeColor = $cInk
  }
  $b.AutoSize = $false
  $m = [System.Windows.Forms.TextRenderer]::MeasureText($text, $b.Font)
  $b.Height = Px 40
  $b.Width = $m.Width + (Px 36)
  $b.Cursor = [System.Windows.Forms.Cursors]::Hand
  $form.Controls.Add($b)
  return $b
}
$form.AcceptButton = $null
$form.CancelButton = $null
$script:seq = 0
$script:answered = $true
$script:buttons = @()
$script:step = $null
$script:closing = $false
function Write-Answer($id) {
  if ($script:answered) { return }
  $script:answered = $true
  foreach ($x in $script:buttons) { $x.Enabled = $false }
  [Console]::Out.WriteLine([string]$script:seq + ' ' + $id); [Console]::Out.Flush()
}
# Draws step $s in place: its texts, and its buttons from the right, the
# first 28 px from the edge and each next one 12 px to the left.
function Show-Step($s) {
  $script:step = $s
  $script:seq = [int]$s.seq
  foreach ($x in $script:buttons) { $form.Controls.Remove($x); $x.Dispose() }
  $script:buttons = @()
  $tl.Text = $s.titletext
  $tl.Location = New-Object System.Drawing.Point((Px 28), (Px 28))
  $bottom = $tl.Bottom
  $bl.Text = [string]$s.body
  # A label's Visible reads false until the window is shown, so the step
  # keeps its own flag.
  $hasBody = -not [string]::IsNullOrEmpty($s.body)
  $bl.Visible = $hasBody
  if ($hasBody) {
    $bl.Location = New-Object System.Drawing.Point((Px 28), ($tl.Bottom + (Px 12)))
    $bottom = $bl.Bottom
  }
  $clientH = $bottom + (Px 16) + (Px 40) + (Px 28)
  $form.ClientSize = New-Object System.Drawing.Size((Px 480), $clientH)
  $btnY = $clientH - (Px 28) - (Px 40)
  $right = (Px 480) - (Px 28)
  foreach ($bd in @($s.buttons)) {
    $b = New-FlatButton $bd.text ([bool]$bd.primary)
    $b.Location = New-Object System.Drawing.Point(($right - $b.Width), $btnY)
    $b.Tag = [string]$bd.id
    $b.Add_Click({ param($sender, $e) Write-Answer ([string]$sender.Tag) })
    $right = $b.Left - (Px 12)
    $script:buttons += $b
  }
  # A new step: no button has the focus, and Enter and the space bar do
  # nothing until Tab.
  $script:tabbed = $false
  $script:answered = $false
  $form.ActiveControl = $null
}
# Esc closes the window like the X. Until the person moves the focus to a
# button with Tab, Enter and the space bar do nothing.
$form.KeyPreview = $true
$script:tabbed = $false
$form.Add_KeyDown({
  param($s, $e)
  if ($e.KeyCode -eq [System.Windows.Forms.Keys]::Escape) { $e.Handled = $true; $e.SuppressKeyPress = $true; $form.Close(); return }
  if ($e.KeyCode -eq [System.Windows.Forms.Keys]::Tab) { $script:tabbed = $true; return }
  if (-not $script:tabbed -and ($e.KeyCode -eq [System.Windows.Forms.Keys]::Return -or $e.KeyCode -eq [System.Windows.Forms.Keys]::Space)) { $e.Handled = $true; $e.SuppressKeyPress = $true }
})
$form.Add_KeyUp({
  param($s, $e)
  if (-not $script:tabbed -and ($e.KeyCode -eq [System.Windows.Forms.Keys]::Return -or $e.KeyCode -eq [System.Windows.Forms.Keys]::Space)) { $e.Handled = $true }
})
# The X, Esc or the end of stdin: a step not answered yet is answered
# "closed" (RosmarOps takes it as the step's no).
$form.Add_FormClosing({ Write-Answer 'closed' })
function Write-Layout {
  [Console]::Out.WriteLine('STEP=' + $script:seq)
  [Console]::Out.WriteLine('CLIENT=' + $form.ClientSize.Width + ',' + $form.ClientSize.Height)
  [Console]::Out.WriteLine('TITLE=' + $tl.Left + ',' + $tl.Top + ',' + $tl.Width + ',' + $tl.Height + ',' + $tl.Visible)
  [Console]::Out.WriteLine('BODY=' + $bl.Left + ',' + $bl.Top + ',' + $bl.Width + ',' + $bl.Height + ',' + $bl.Visible)
  $i = 0
  foreach ($c in $script:buttons) {
    [Console]::Out.WriteLine('BUTTON' + $i + '=' + $c.Left + ',' + $c.Top + ',' + $c.Width + ',' + $c.Height + ',' + $c.Visible + ',' + $c.BackColor.ToArgb() + ',' + $c.ForeColor.ToArgb() + ',' + $c.FlatAppearance.BorderSize + ',' + ($c.Text -eq $script:step.buttons[$i].text))
    $i++
  }
  [Console]::Out.WriteLine('COLORS=' + $form.BackColor.ToArgb() + ',' + $tl.ForeColor.ToArgb() + ',' + $bl.ForeColor.ToArgb())
  [Console]::Out.WriteLine('KEYS=accept:' + ($form.AcceptButton -eq $null) + ' cancel:' + ($form.CancelButton -eq $null) + ' preview:' + $form.KeyPreview + ' focus:' + ($form.ActiveControl -eq $null))
  [Console]::Out.WriteLine('TEXT=' + ($tl.Text -eq $script:step.titletext) + ',' + ($bl.Text -eq [string]$script:step.body))
  [Console]::Out.Flush()
}
function Save-Shot {
  $form.Refresh()
  Start-Sleep -Milliseconds 500
  $b = $form.Bounds
  $bmp = New-Object System.Drawing.Bitmap($b.Width, $b.Height)
  $g = [System.Drawing.Graphics]::FromImage($bmp)
  $g.CopyFromScreen($b.Location, [System.Drawing.Point]::Empty, $b.Size)
  $bmp.Save((Join-Path $shotDir ('step-' + $script:seq + '.png')), [System.Drawing.Imaging.ImageFormat]::Png)
  $g.Dispose(); $bmp.Dispose()
}
# The self-test answers the step it was just shown.
function Answer-Step {
  if ($shotDir) { Save-Shot }
  if (-not $selftest) { return }
  Write-Layout
  $a = 'none'
  if ($script:seq -le $stAnswers.Count) { $a = $stAnswers[$script:seq - 1] }
  switch ($a) {
    'none' { }
    'wait' { }
    'x' { $form.Close() }
    'keys' {
      # Enter and the space bar with no button chosen: the step must stay
      # with no answer; then Esc closes the window like the X.
      $kt = New-Object System.Windows.Forms.Timer
      $kt.Interval = 400
      $script:kstep = 0
      $kt.Add_Tick({
        $script:kstep++
        if ($script:kstep -eq 1) { $form.Activate(); [System.Windows.Forms.SendKeys]::SendWait('{ENTER}'); [System.Windows.Forms.SendKeys]::SendWait(' ') }
        elseif ($script:kstep -eq 2) { [Console]::Out.WriteLine('AFTERKEYS=open:' + $form.Visible + ' answered:' + $script:answered); [Console]::Out.Flush(); [System.Windows.Forms.SendKeys]::SendWait('{ESC}') }
        else { $kt.Stop(); if ($form.Visible) { $form.Close() } }
      })
      $kt.Start()
    }
    default { foreach ($x in $script:buttons) { if ([string]$x.Tag -eq $a) { $x.PerformClick() } } }
  }
}
Show-Step $cfg.step
# A dedicated runspace reads [Console]::In line by line on its own thread
# into $q; the UI Timer drains $q and draws each step. The message loop stays
# free to paint, and the interface thread never reads [Console]::In after
# the config line.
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
    if ($line -eq $script:eof) { $timer.Stop(); $form.Close(); return }
    if ($line.StartsWith('step ')) {
      try { $s = [Text.Encoding]::UTF8.GetString([Convert]::FromBase64String($line.Substring(5).Trim())) | ConvertFrom-Json } catch { continue }
      Show-Step $s
      Answer-Step
    }
  }
})
$form.Add_Shown({
  # No button has the focus when the window opens.
  $form.ActiveControl = $null
  [Console]::Out.WriteLine('SHOWN'); [Console]::Out.Flush()
  [void]$script:rsps.BeginInvoke()
  $timer.Start()
  Answer-Step
})
[void]$form.ShowDialog()
# Stop the reader runspace on close; closing stdin (the caller does) ends its
# ReadLine, so Stop returns without hanging. Guarded so close never fails.
try {
  $timer.Stop()
  if ($script:rsps -ne $null) { $script:rsps.Stop() }
  if ($script:rs -ne $null) { $script:rs.Dispose() }
} catch { }`
