# 0085. «Fix it» only when it fixes

Date: 2026-12-23

## Context

RosmarOps offered «Fix it» for every finding whose recommended change was one of the fix recipes. Some of those changes do not make the finding go away. The clearest case: Claude Code can change another agent's settings, and the recipe adds a rule so that Claude Code asks before its file tools edit that file. When Claude Code is also allowed to run console commands without asking (a broad `Bash(...)` rule in `permissions.allow`), it can still change the file that way, so the finding is still true after the change.

What the person saw was: «Fix it», «Done», and at the next review the same finding offering the same «Fix it», with the rules already in the file. On one real computer that was 20 of 27 «fixable» findings.

The finding was right. The button was not.

## Decision

A finding with a fix recipe gets one of three offers (`guard.OfferFor`):

- **Fix.** The change makes the finding go away at the next review. Only this is «Fix it», only this counts as fixable (the blue dot, «{n} fixable», `fixable` in the space package), and only this answers «Done».
- **Lower the exposure.** The change helps but the finding stays. The button is «Apply it». Before the change RosmarOps says «This lowers the exposure but does not remove the notice.», and after it «Applied. The notice stays: see why below.» when the finding shows the line about console commands below, and otherwise «Applied. The notice stays: this change lowers the exposure but does not remove it.» (the console always says the second: it shows nothing below). It is not counted as fixable anywhere. It is logged and undone like a fix.
- **Already applied.** The agent's file already holds everything the recipe would write. There is no button, no `rosmarops fix`, no `fixable`. For the two recipes that add an ask rule, the finding says «Already applied: {agent} asks you before editing this with its file tools.» (or «…before reading this…»).

How RosmarOps knows which one it is:

- *Already applied* is read from the agent's own file at that moment: every rule of the recipe is in the list, or the key already holds the recipe's value. RosmarOps reads the file to know and writes nothing. A file it cannot read or could not rewrite is not taken as already changed.
- *Fix* is what the review already works out for each action: the action closes, on its own, every way of one of the things the finding needs (`completeness: full` in `report.v2.json`). Every other recipe action lowers the exposure. Two recipes are never a fix by their own definition in the knowledge base: the ask rule for reading, and keeping reads inside the project.

A finding about a file an agent can change, that rests on console commands the agent may run without asking, says so: «{agent} can still change it with console commands it is allowed to run without asking. Those permissions are in: {files}.» `{files}` are the settings files those `allow` rules are in, with `~` for the home folder, at most three. The rule itself is never shown, only where it is.

One change that fixes several findings says so: «This one change fixes {n} notices.» before, and «Done. This one change fixes {n} notices. …» after. The window marks all of them as fixed, and «Undo» on any of them undoes the one change and puts all of them back. Only findings that the same change (same file, same key, same value) makes go away are counted.

A window opened from a `rosmarops://fix/<finding id>` link does not show the foot's «Not now» and «Save» while there is nothing to save.

After «Done» the window offers «Check it now» beside «Undo». It closes the window, runs a normal review in the console (`rosmarops run`, with its usual progress lines and its usual rules for what it asks and what it sends: nothing is sent that would not be sent by any other review), and opens the window again on what that review found, with «Checked again: {n} fewer notices.» or «Checked again: the notices are the same.» above the findings. `{n}` is the difference in the number of findings the window lists. A choice of «Lo asumo» or «Descartar» not yet saved is lost, as with «Not now».

## Consequences

- Fewer findings are «fixable» than before, and the count is now true: pressing «Fix it» makes the finding go away.
- The score does not change, nor what a finding is or how it is scored. Only what is offered for it.
- Nothing new is written. The fix log records the same as before. To know whether a change is already applied, RosmarOps reads the same agent file the recipe would write, at the time of the review and when the window opens.
- Nothing new leaves the computer. In the encrypted space package, `fixable` is now false for a change that only lowers the exposure or is already applied, and the finding's text carries the line about console commands, with the paths of the settings files (the package already carried the paths of the files a finding is about). No schema changes.
- The line about console commands names the settings file of a project when the permission is in a project's `.claude/settings.local.json`. The report already named such files when they were themselves what a finding was about; now it also names them as the place of a permission.
- With more than three such files the line names three and says how many more there are: «{files} and {n} more».
- «Check it now» starts a review from the findings window. That review is `rosmarops run` itself, as a process of its own: it never opens a window and never fixes anything.
- When the main recipe is already applied and the finding has a second recipe, the second one is not offered with a button; the report still explains it in words.
