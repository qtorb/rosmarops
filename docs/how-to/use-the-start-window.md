# Use the start window

On Windows, opening RosmarOps from the Start menu, with a double click on `rosmarops.exe`, or from the button in your space opens the start window. It shows your last review and starts a new one only when you press «Review now». See [ADR 0094](../decisions/0094-start-window.md).

## What it shows

The start window counts problems the way your Workspace does: the notices one change fixes are one problem, and the red and amber problems are counted apart ([ADR 0101](../decisions/0101-confirmation-window-and-problem-links.md)).

- **Before the first review:** «You haven't reviewed this computer yet» and «Review now».
- **After a review:** the day of the last review; the score and its band, then the red and amber problems; «Review now»; «See the problems» when the computer has no Workspace and there are problems; «Open my Workspace» (or «Connect to my Workspace»); and «Scan my network».
- **While it reviews:** a progress bar, the agents and repositories found, what it is doing, and «Cancel».
- **When the review ends:** the score and its band as the title, the red and amber problems, how many notices are gone since the previous review and how many can be fixed with one click, and whether the results reached your Workspace. With a Workspace, the main button is «Open my Workspace» and the report is under it; without one, the main button opens the report, with «See the problems» and «Connect» under it. The report no longer opens in your browser by itself: it opens when you press its button.
- **The score** is the one the report shows. When an agent found cannot be evaluated yet, it is the score of the lowest evaluated agent. «No score» appears only when no agent found can be evaluated.
- **«Scan my network»** opens the «Scan my network» window, as the report's link does ([how-to](scan-your-home-network.md)); it checks RosmarOps's integrity first, and the scan still needs «Scan my network» in that window.

## What it does and does not do

- Opening it reads the last review and writes nothing. It does not check whether RosmarOps changed: that happens when you press «Review now» or «See findings».
- «Review now» runs the review. If RosmarOps or its configuration changed, a console opens to ask you to confirm, as before.
- «Cancel», or closing the window while it reviews, stops the review and keeps the previous report. Once the review is writing its results, it cannot be cancelled; closing the window then waits for it to finish.
- «Open my space» opens https://app.rosmarops.com in your browser.
- Only one start window is open. Opening RosmarOps again brings it to the front.
- If the window cannot open (PowerShell is missing or blocked on the computer), a Windows message says so and how to review anyway: open a terminal and run `rosmarops run`.
- With a screen reader, the window is named after what it shows, and each change (reviewing, the result, cancelled) is read out once; the review's progress is not read out at every step.
- On the taskbar the window shows as RosmarOps, with its icon, and so do RosmarOps's other windows ([ADR 0098](../decisions/0098-windows-on-the-taskbar.md)).
- The keyboard: no button is chosen when the window opens, so Enter and the space bar do nothing until you press Tab. Esc closes the window.

## For developers

- What each state shows is in `cmd/rosmarops/startwindow.go`; the window script, which only draws it, is `startwindowscript.go` (the confirmation window uses the same script, with its notice and its change box); the Windows parts (the lock, the hidden child, the console for a question) are in `startwindow_windows.go`; the child is `startchild.go`.
- `TestStartWindowUnavailable` runs the start window with PowerShell missing and checks the message, the exit code 1 and that nothing is written; on the runner it also runs the real exe with `ROSMAROPS_START_WINDOW_SELFTEST_NO_POWERSHELL` (development builds only) and closes its message box from outside.
- `TestWindowsSetTheirIdentityBeforeTheForm` checks that every window script sets the taskbar identity before its form; on Windows, `TestTaskbarIdentityOnWindows` runs it on PowerShell 5.1 and reads back what it set.
- `go test ./cmd/rosmarops -run 'TestStartWindow'` runs the states, the window's logic with a fake window, and the check that it writes nothing.
- On Windows, with `ROSMAROPS_START_WINDOW_SELFTEST_RUN=1`, `TestStartWindowSelfTest`, `TestStartWindowPresses` and `TestStartWindowExe` open the real window; with `ROSMAROPS_START_WINDOW_SHOT_DIR` they also save a picture of each state. Only a development build lets the window answer by itself. The `start-window` job of `diagnostic-windows.yml` runs them.
