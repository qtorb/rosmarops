# Fix a finding with one click

For five findings, RosmarOps can make the change the report recommends itself: one setting in one file of Claude Code or Grok Build (ex Cursor). It does it only when you ask, tells you first which file changes and what for, keeps what was there before, and lets you undo it ([ADR 0070](../decisions/0070-fix-with-one-click.md)).

## Which findings

A finding can be fixed this way when its recommended fix is one of these, in your own user settings (not a project's):

| Agent | File | What changes | What RosmarOps says it does |
|---|---|---|---|
| Claude Code | `~/.claude/settings.json` (or `$CLAUDE_CONFIG_DIR/settings.json`) | adds `Edit(//path)` to `permissions.ask` | «ask you before it edits {target}» |
| Claude Code | same | adds `Read(//path)` to `permissions.ask` | «ask you before it reads {target}» |
| Claude Code | same | `permissions.blockReadsOutsideWorkingDirectories`: `true` | «not read files outside the folder of the project you open» |
| Claude Code | same | `permissions.defaultMode`: `"default"` | «ask you before every change it makes (manual mode)» |
| Grok Build (ex Cursor) | `~/.cursor/sandbox.json` | `readBoundary`: `"workspace"` | «only read inside the folder you are working in» |

`{target}` is the file or folder the finding is about, with your home shown as `~`. For other findings, the report's «How to fix it» box still tells you what to change by hand. The HTML report never changes anything: under a finding that can be fixed this way it shows «To fix it with one click, open RosmarOps or run: rosmarops fix {id}».

## In the findings window (Windows)

1. Run `rosmarops findings`, or answer the window after a review.
2. Open a finding. If it can be fixed, it has a «Fix it» button.
3. RosmarOps asks «Fix this in {agent}?» and says which file changes and what for. Press «Fix it» to go on, or «Cancel».
4. It says «Done. {agent} uses the new setting the next time you open it.», and offers «Undo».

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
| «RosmarOps has no one-click fix for {id}. The report shows how to fix it by hand.» | The finding has no fix recipe, or it is not in the last review. |
