# 0075. «Fix it» acts only on a press of the drawn button

Date: 2026-12-19

## Context

Invariant 2 lets RosmarOps change an agent's settings file only when the person presses «Fix it» on that finding, at that moment, after reading which file changes and what ([ADR 0070](0070-fix-with-one-click.md)). The Guard log of a person testing a build showed two fixes they did not mean to apply: they were choosing lines and rows in the map window's panel, and never saw a «Fix it» button at those moments.

Reading the window showed three ways a fix could start without a seen press:

- The button's click handler applied the fix to whatever finding the panel showed when the click arrived, and accepted any click that reached the button. Choosing a finding's row puts «Fix it» in the panel at once, so the second click of a double click (or a quick repeat click) on a row could land on a «Fix it» that appeared under the pointer an instant earlier.
- A click could reach the button before it was ever drawn, or while its row was not shown.
- The window's capture mode, set through environment variables, applied a fix by itself (state `done` with no made-up answer). The program passes its own environment to the window, so that variable alone could start a real fix.

## Decision

In the map window (`cmd/rosmarops/mapwindowscript.go`):

- «Fix it» and «Undo» each carry their own finding. A click reaches the program only when the button is alive and enabled; it is in the action row, and the row is shown in the panel or at its foot; the panel shows that same finding; the button has been painted on screen for at least the system's double-click time; and the whole button is inside the visible part of the panel. Any other click does nothing.
- The capture mode never sends «fix» or «undo» to the program. It shows a made-up answer, or (state `press`) waits for a press from outside the window.
- The window still asks nothing after «Fix it»: the panel already says which file changes and what. The console (`rosmarops fix`) keeps its `y` question.

What a fix writes, the recipes, the Guard log and the texts do not change.

## Consequences

- A double click on a row only selects it. A press on «Fix it» within half a second (the usual double-click time) of it appearing does nothing; the person presses again.
- `TestMapWindowSelfTest` (Windows) clicks «Fix it» as it is placed, double-clicks a finding's row with the real mouse, and presses the drawn button; only the last reaches the program. `TestFixFromWindowAfterReview` presses «Fix it» with the real mouse from another process and checks that the capture's `done` state alone changes nothing.
- A «Fix it» on a key that already holds the recipe's value writes nothing and adds no log line, and the window says it is done; that is unchanged.
