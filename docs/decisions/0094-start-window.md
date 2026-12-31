# 0094. The start window: a review starts only with a click

Date: 2026-12-30

Replaces, on Windows, the double click that reviewed at once ([ADR 0034](0034-one-question-after-the-first-review.md) still decides which questions come after a review).

Extended by [0098](0098-windows-on-the-taskbar.md): the start window, and every other RosmarOps window drawn by PowerShell, shows as RosmarOps on the taskbar.

## Context

Until now, opening RosmarOps with no arguments (the Start menu, a double click on `rosmarops.exe`) started a review straight away, in a console. The person could not see the last result without reviewing again, and the space had no way to send them back to the program. Albert signed the start window, its link from the space, its texts and the invariants below on 30 December 2026, with the advisor's review of the spec (research note `2026-12-30-uxr-12-ventana-de-inicio.md`, section A and its review).

## Decision

1. **No arguments and `rosmarops://run` open the start window (Windows).** It is RosmarOps's own window, WinForms from PowerShell like the others. It shows the last review (day, red findings not accepted, score), «Review now», «See findings (n)» and «Connect to my space» or «Open my space». Before the first review it shows only «Review now», or «Open my space» on a computer already connected. On macOS and Linux no arguments keeps the review it always ran.

2. **It never starts a review on its own.** Opening it reads the state, `report.v2.json` and its graph, and whether the space's credential is there. It writes nothing: no log, no state, no report. It does not search for projects; it reads the report as it was written. The integrity check runs when the person presses «Review now», as at the start of every review, and «See findings» and «Connect to my space» run it as `rosmarops findings` and `rosmarops connect` do (invariant 8).

3. **The review runs in a hidden child process.** «Review now» starts `rosmarops start-child review` with no console window. The child does what the double click did, from the first use (the project search and, when it finds nothing, the folder picker) to the problem list, and tells the window its phases on its standard output. «Cancel», or closing the window while it reviews, closes the child's standard input, which it takes as Ctrl+C: before the review writes its results it stops and the previous report stays; once they are being written, «Cancel» is disabled and closing the window waits for them to end. The child has no console: only when the integrity check has to ask (the program or its configuration changed) does it open one for the question, and close it once answered.

4. **After the review.** The report opens as before. The usage statistics question and the problem list come before the window shows the result. The connect offer and the findings window no longer open on their own: they are the window's buttons. The result shows the red findings and the score, how many findings this review found gone since the previous one, and how many have a fix; it is not stored, and a window opened later does not show it. «See findings» and «Connect to my space» hide the start window while their own window is open, and show it again with its data read anew.

5. **One window at a time.** A named lock of the user's session (`Local\RosmarOps.StartWindow`) keeps one start window. A second opening, from the Start menu or the space, signals a named event; the open window comes to the front, and the second opening ends. Nothing is written to disk or to the registry.

6. **The space's link is `rosmarops://run`, exactly.** It carries no code and nothing else; anything after or before it is refused like any unknown link. The protocol is registered only in the MSIX package manifest. «Open my space» asks the system to open `https://app.rosmarops.com` in the default browser; RosmarOps opens no socket for it (invariant 1).

7. **When the window cannot show.** If PowerShell is missing or blocked, or ends before the window is on the screen (or takes more than 60 seconds to show it), RosmarOps shows a message box of Windows itself (`MessageBoxW`, no PowerShell), titled «RosmarOps», with `start.unavailable`: it cannot open its window, and to review the computer the person opens a terminal and runs `rosmarops run`. It then ends with 1. It reviews nothing and writes nothing.

8. **Screen readers.** The window's accessible name is the state's title. Each change of state is announced once, with a UI Automation notification (`RaiseAutomationNotification`, part of Windows Forms since .NET Framework 4.8; with an older one, the window's name change). The notification says the state's title and its text. A review's progress (its counter and phase) is the same state and is not announced, and neither is a view shown again unchanged.

9. **The console.** The program lets go of the console Windows gives it as soon as it starts, before anything else. On the Windows Server 2025 runner, with Windows Terminal as the console host, the console is visible about 0.1 s.

## Consequences

- On Windows the journeys R1 and R2 open the start window with no arguments and close it from outside, as its X does: it ends with 0, asks nothing and writes nothing. R1's first review then runs from the console (`init`, then `run`), and R2 pictures the update question from `run`.
- `cmd/rosmarops/startwindow.go` holds what each state shows; `startwindowscript.go` only draws it.

## Not covered

- The integrity question in a window of its own: it stays in the console.
- The start window on macOS and Linux: there no arguments keeps reviewing at once, as the invariant says («On Windows, …»).
- A configuration outside `~/.rosmarops`, a failed send to the space and Windows high contrast in the start window.
- A desktop shortcut.
