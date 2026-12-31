# Fix a finding with one click

For six kinds of fix, RosmarOps can make the change the report recommends itself: one setting in one file of Claude Code, Grok Build (ex Cursor) or Codex. It does it only when you ask, tells you first which file changes and what for, keeps what was there before, and lets you undo it ([ADR 0070](../decisions/0070-fix-with-one-click.md)).

## Which findings

A finding can be fixed this way when its recommended fix is one of these, in your own user settings (not a project's):

| Agent | File | What changes | What RosmarOps says it does |
|---|---|---|---|
| Claude Code | `~/.claude/settings.json` (or `$CLAUDE_CONFIG_DIR/settings.json`) | adds `Edit(//path)` to `permissions.ask` | «ask you before it edits {target}» |
| Claude Code | same | adds `Read(//path)` to `permissions.ask` | «ask you before it reads {target}» |
| Claude Code | same | `permissions.blockReadsOutsideWorkingDirectories`: `true` | «refuse to open files outside the folder of the project you open with its file tools. Its shell commands can still read them: they ask you first, or in auto mode its classifier decides» |
| Claude Code | same | `permissions.defaultMode`: `"default"` | «ask you before every change it makes (manual mode)» |
| Grok Build (ex Cursor) | `~/.cursor/sandbox.json` | `readBoundary`: `"workspace"` | «only read inside the folder you are working in» |
| Codex | `~/.codex/config.toml` (or `$CODEX_HOME/config.toml`) | `sandbox_mode`: from `"danger-full-access"` to `"workspace-write"` | «ask you before editing outside the project it is working in» |

The Codex fix is offered only when that file is what removes the sandbox: its own `sandbox_mode` line says `danger-full-access`. It is not offered when a project you trust sets `danger-full-access` in its own `.codex/config.toml` (RosmarOps never changes a project's file), when the file also names `default_permissions`, or when `approval_policy` is `never` (Codex would then not ask, whatever the sandbox). In those cases the report still tells you what to change by hand. RosmarOps changes only the value on that line: comments, other keys and a `sandbox_mode` inside a profile stay as they are. It never widens a setting: if the line no longer says `danger-full-access` when you press «Fix it», nothing is written.

## «Fix it», «Apply it» and «Already applied»

Not every one of these changes makes the finding go away, and RosmarOps tells you which is which ([ADR 0085](../decisions/0085-fix-it-only-when-it-fixes.md)):

- **«Fix it»** is only for a change that makes the finding go away at the next review. Only these are counted as fixable and marked with the blue dot.
- **«Apply it»** is for a change that helps but leaves the finding standing. Before it, RosmarOps says «This lowers the exposure but does not remove the notice.»; after it, «Applied. The notice stays: see why below.» when the finding says why below, and otherwise «Applied. The notice stays: this change lowers the exposure but does not remove it.». You can undo it the same way.
- **Already applied.** When the agent's file already has the change, there is no button and `rosmarops fix` changes nothing. For a rule that asks before editing, the finding says «Already applied: {agent} asks you before editing this with its file tools.»; for one that asks before reading, «Already applied: {agent} asks you before reading this with its file tools.».

The usual reason a finding stands after «Apply it»: the agent is allowed to run console commands without asking, and with them it can still change the file. The finding then says «{agent} can still change it with console commands it is allowed to run without asking. Those permissions are in: {files}.», where `{files}` are the settings files those permissions are in (at most three, and then «{files} and {n} more»). To make the finding go away, remove or narrow those permissions in those files.

When one change fixes several findings, RosmarOps says «This one change fixes {n} notices.» before, and «Done. This one change fixes {n} notices. {agent} uses the new setting the next time you open it.» after. The window marks all of them as fixed, and «Undo» on any of them puts all of them back.

`{target}` is the file or folder the finding is about, with your home shown as `~`. For other findings, the report's «How to fix it» box still tells you what to change by hand. The HTML report never changes anything. Under a finding that can be fixed this way, in the list and in the map's panel for that finding, it shows first:

1. a «Fix it» button. It is a plain link to `rosmarops://fix/<finding id>`, so it works with JavaScript off. It carries only the finding's id, never the change. With RosmarOps from the Microsoft Store (see «From the report or your space» below), it opens RosmarOps's own window, which looks the finding up in its own last report and shows you the exact change; nothing is written until you press «Fix it» there. (The report's only other link of this kind is «Scan my network» in an empty «My home», [ADR 0087](../decisions/0087-scan-my-network-from-the-report.md).) Where nothing handles those links, the browser does nothing or says it cannot open it; use the command below.
2. «Opens RosmarOps on this computer, which shows you the exact change before applying it.»
3. «If the button doesn't open RosmarOps, run: rosmarops fix {id}».

In the list, the instructions to copy for the agent and «I'd rather do it by hand» come after these, as the second choice. Where there is no button, the command line keeps its earlier text: «To fix it with one click, open RosmarOps or run: rosmarops fix {id}».

## In the findings window (Windows)

The findings window is a map: each line goes from an agent to something it can reach, coloured by how urgent it is, and the panel on the right explains what you choose.

1. Run `rosmarops findings`, or double-click RosmarOps: after the review and its report, the window it opens shows the same map, with the blue dots and «Fix it». Opening the window changes nothing; only pressing «Fix it» or «Undo» does. `rosmarops run`, the weekly review, `session-check`, `statusline` and the Claude Code plugin never open it.
2. A line with a blue dot has a finding RosmarOps can fix («Blue dot: RosmarOps can fix it with one click»). The count at the top of the map says how many («{n} fixable»). The keyboard starts on the first of these lines; the arrows move between lines and elements, Enter chooses, Esc clears the choice.
3. Choose the line or the finding. The panel shows «Now» and «After the fix», and says which file changes and what: «RosmarOps will change one setting in {file} so that {agent} will {change}. Nothing else in the file changes, and you can undo it from here.»
4. Press «Fix it». The window asks nothing else: the panel already said what changes. A click that reaches «Fix it» as it appears (for example the second click of a double click on a row) does nothing; press it again once you have read the panel. It shows «Done. {agent} uses the new setting the next time you open it.», the line turns green and dotted («Green dotted: fixed»), the finding is marked «Fixed by you», and «Undo» is offered.
5. To see it gone without leaving, press «Check it now», beside «Undo». The window closes, RosmarOps runs a normal review in its console, and the window opens again on what that review found, saying «Checked again: {n} fewer notices.» or «Checked again: the notices are the same.». The review asks and sends what any review of yours does, nothing more. Save your «Lo asumo» and «Descartar» first: what is not saved is lost when the window closes.
6. «Lo asumo» and «Descartar» (and «Ya la he cambiado» for a key saved in git) are kept only when you press «Save»; «Fix it» and «Undo» act at once.

The panel's list has one row per problem, as the report's first screen: the findings one change fixes are one row, with how many they are. Choose the row to see its findings; each opens as above. «Lo asumo» and «Descartar» on the problem mark all its findings at once, and inside a finding they mark that one. The count at the foot of the window is of findings.

The first time the window opens it shows «How to read the map» pointing at a real line: the first line with a blue dot in the order the arrow keys go through the map (otherwise the first red line, otherwise the first line); «Got it» closes it, and RosmarOps records in `state.json` (`ui.map_intro_seen`) that you saw it, so it does not open by itself again. The legend's «How to read the map» link opens it again. Only fixes made in that window show as «Fixed by you» there. Screen readers that use UI Automation (Narrator) or MSAA read every element and line of the map by name, and the chosen line as selected.

The console still asks before a fix, as below.

## From the report or your space

A link `rosmarops://fix/<finding id>` opens RosmarOps on your computer on that finding ([ADR 0077](../decisions/0077-fix-link-opens-the-window.md)). It works only with RosmarOps from the Microsoft Store, whose package tells Windows to open these links with RosmarOps; RosmarOps itself never writes the registry. With winget or the zip, the report keeps showing the command. The same package also opens the report's `rosmarops://network/scan/<code>` link, which opens the «Scan my network» window ([ADR 0087](../decisions/0087-scan-my-network-from-the-report.md)); any other `rosmarops://` link is refused.

1. Open the link. Your browser may ask whether to open RosmarOps; that is the browser's question, not RosmarOps's.
2. RosmarOps checks that the finding is in your last review and has a one-click fix. If it is not in the last review, the window says «This finding is not in the last review of this computer. Nothing was changed.»; if it is there and has no one-click fix, «RosmarOps has no one-click fix for {id}. The report shows how to fix it by hand.». Any other link, or a link with anything more, gets «This is not a link RosmarOps can open. Nothing was changed.»
3. The confirmation window opens on that finding ([ADR 0101](../decisions/0101-confirmation-window-and-problem-links.md)): the notice with its colour, what the fix does, the file that changes and what it adds, then «Fix it» (or «Reduce it» for a fix that lowers the exposure without removing the notice) and «Not now». Opening it changes nothing. For a key saved in git, the window offers «I have changed it», which records the key in `config.json` as changed.
4. Press the action to apply it; the buttons are off while RosmarOps writes. The window then says what changed and offers «Check it now» (the start window, reviewing), «Undo» and «Close». «Not now», Esc or the X leave everything as it was.

## Accept or dismiss a problem from your Workspace

Your Workspace can show, for each problem, a link `rosmarops://accept/<problem id>` or `rosmarops://dismiss/<problem id>`. The problem id is the package's `issues[].id`: `p_` and 16 hexadecimal digits. RosmarOps accepts only that exact form and looks the id up among the problems of its own latest report.

1. The confirmation window opens on that problem: its title, «This applies to the {n} notices of this problem.» when it has more than one, what accepting or dismissing means, and the file that changes (`~/.rosmarops/config.json`) with the entries it adds to `allow_list.accepted` or `allow_list.dismissed`.
2. Accepting covers every pending notice of the problem; dismissing covers its accepted ones too. What you had already accepted, dismissed or marked as changed stays as it is in `config.json`, even if you decided it after the last review.
3. «Undo» puts the lists back as they were. A problem whose notices are all accepted already opens nothing to accept.

The link carries only the finding's id. What changes is always worked out by RosmarOps from your own last review, never from the link, so a page that imitates the link cannot change anything: the change still needs your «Fix it» in the window.

## In the console

```
rosmarops fix <finding id>
```

The finding id is the one in the report. RosmarOps prints «Change {file} so that {agent} will {change}. Continue? [y/N]». Type `y` and Enter to go on; anything else, or no console at all, changes nothing.

To undo the last fix of that finding:

```
rosmarops fix <finding id> --undo
```

## What it changes, and what it never touches

- Only that one key or list in that one file. Every other byte of the file stays as it was: the order of the keys, the indentation, the line endings.
- Never a key, token or password, and never another file. Your `env` block, your hooks and your other rules are not read into the log nor changed.
- Before writing, it records the previous value of that key (or that it did not exist) in `~/.rosmarops/guard/log.jsonl`, with the time, the finding, the file and its SHA-256 before and after. The log is kept 400 days. Nothing of it leaves your computer.
- It writes a new file next to the old one and then replaces it, so the file is never half written. The new file is created with the old one's permissions, so the keys in it are never readable by anyone else, not even for an instant.
- On Windows, the fixed file keeps the original's access list, protected, and stops inheriting permissions from its folder. Who can open it stays the same. «Undo» puts the key back, not the inheritance.

## What your space sees

If this computer is connected to your space, the encrypted results package says, for each finding, whether «Fix it» makes it go away on this computer (`fixable`; false for a change that only lowers the exposure or is already applied), and lists the findings you fixed with «Fix it» that are gone since the last check and still fixed (`guard_fixed`). A fix you undid is not listed. Both are always there, `false` and an empty list when there is nothing. RosmarOps only checks whether the log has the fix; the log itself, and the previous value it keeps, never leave your computer.

## When it does not change anything

| What you see | Why |
|---|---|
| «Nothing was changed: {file} changed while you were reading. Check it again.» | The file changed between the question and your answer. Run it again. |
| «Your organisation manages this setting, so RosmarOps does not change it. Ask whoever manages your computer.» | The file is managed (for example Claude Code's `managed-settings.json`) or belongs to another account. |
| «{file} is outside your user folder, so RosmarOps does not change it. You can fix it by hand.» | The file is outside your home, for example because `CLAUDE_CONFIG_DIR` points elsewhere. |
| «Nothing was changed: another program has {file} open. Close {agent} and try again.» | On Windows, another program holds the file open, so it cannot be read or replaced. |
| «{file} is a link to another file, so RosmarOps does not change it. You can fix it by hand.» | The file is a symbolic link, junction or other reparse point. |
| «RosmarOps cannot change {file} without losing part of it, such as its comments. You can fix it by hand.» | The file has comments or trailing commas, a key twice, or the key holds something unexpected. |
| «Nothing was undone: this setting changed after the fix.» | You, or something else, changed the key after the fix; Undo would overwrite that, so it does nothing. |
| «There is nothing to undo for {id}.» | There is no fix of that finding in the log. |
| «RosmarOps has no one-click fix for {id}. The report shows how to fix it by hand.» | The finding is in the last review and has no fix recipe. |
| «Already applied: {agent} asks you before editing this with its file tools.» | The rule is already in the agent's file. Nothing to do. |
| «This finding is not in the last review of this computer. Nothing was changed.» | The id is not in the last review: run a review and use its report. |
