# 0070. Fix with one click (Guard v1)

Date: 2026-12-16

## Context

Until now RosmarOps never changed the person's files: the report said what to change, and the person, or their own agent with their approval, made the change ([ADR 0002](0002-four-write-targets.md)). For five findings the change is one setting in one file the agent reads, and the report already knows the file, the key and the value: the actions `ask_edit_rule`, `ask_read_rule`, `block_reads_outside`, `manual_default_mode` and `sandbox_read_boundary_workspace` (`internal/rules/actions.go`). The owner signed Guard v1 on 2026-12-16: RosmarOps may apply those five changes itself, only when the person asks for it at that moment, and record enough to undo them.

## Decision

Signed by the owner on 2026-12-16 (Guard v1 and its texts). Invariant 2 in [CLAUDE.md](../../CLAUDE.md) now has six write targets and a «Fix with one click» rule.

**What it writes.** Five recipes, fixed in `internal/guard/recipes.go`, each with a stable code. Only the user's own file; projects are not in v1.

| Recipe | Agent | File | Key | Value |
|---|---|---|---|---|
| `ask_edit_rule` | Claude Code | `~/.claude/settings.json` (or `$CLAUDE_CONFIG_DIR/settings.json`) | `permissions.ask` | adds `Edit(//path)` for each path of the finding |
| `ask_read_rule` | Claude Code | same | `permissions.ask` | adds `Read(//path)` for each path of the finding |
| `block_reads_outside` | Claude Code | same | `permissions.blockReadsOutsideWorkingDirectories` | `true` |
| `manual_default_mode` | Claude Code | same | `permissions.defaultMode` | `"default"` |
| `sandbox_read_boundary_workspace` | Grok Build (ex Cursor) | `~/.cursor/sandbox.json` | `readBoundary` | `"workspace"` |

`block_reads_outside` does not stop every read: Claude Code's file tools refuse files outside the project, and its shell commands can still read them after asking the person, or after its classifier decides in auto mode. Since v0.26.0 the text RosmarOps shows before applying it says so: «refuse to open files outside the folder of the project you open with its file tools. Its shell commands can still read them: they ask you first, or in auto mode its classifier decides».

A finding gets a recipe only when its best action is one of these and names exactly that file. The value comes from the code, never from the report.

**2026-12-22: «Fix it» applies the change the report explains (v0.26.1).** In v0.25.0 and v0.26.0 the window and `rosmarops fix` could offer another recipe than the action the report explained for the same finding. The cause: a finding's main action is chosen by two figures that order its actions (its reduction points and the number of files the person changes), and the report file does not carry them. The report chose while it was built; the window and the command read the finding back from the file, where every action tied and the lowest action id won. On the test machines, 14 of 22 fixable findings (all agents configured) and 11 of 13 (detected only) got another recipe, for example manual mode where the report explained `Edit(...)` rules in `permissions.ask`. The window always showed the change before applying it, and the log and «Undo» worked as designed.

The fix: `rules.RestoreOrder` computes both figures again from what the file already has (the action's completeness and code, the finding's reach and locations), and `report.ReadV2`, the one function that reads a report back, calls it. `report.v2` does not change. `TestFixAppliesTheChangeTheReportExplains` checks, for every fixable finding of both test machines, that the recipe planned from the file is the report's main action.

A link or `rosmarops fix` with a well-formed id that is not in the last review now has its own text, signed by the owner on 22 December 2026 (`guard.link.not_found`): «This finding is not in the last review of this computer. Nothing was changed.» «RosmarOps has no one-click fix for {id}…» stays for a finding that is in the review and has no recipe.

**When.** Only when the person presses «Fix it» on that finding in RosmarOps's own findings window (`rosmarops findings`, Windows), or runs `rosmarops fix <id>` in a console and answers `y`. Both first show which file changes and what it adds or changes. Never from `run`, `session-check`, `statusline`, the weekly task, the Claude Code plugin or the HTML report: the HTML only shows the command (`guard.html.console`). Without a console, `rosmarops fix` writes nothing.

**How the JSON is written.** Only the bytes of the one key or list change; every other byte of the file stays as it was: key order, indentation (spaces or tabs), line endings (LF or CRLF), a UTF-8 byte order mark, and the one-line or multi-line layout of the object. After the edit the file is decoded again and compared with the original: anything else that differs is a refusal. A file with comments or trailing commas (JSONC), a duplicate key, or a key of an unexpected type is refused: RosmarOps cannot write it back without losing part of it.

**Refusals, each with its own text and no write.** The file changed between the question and the answer (or between the check and the rename); the file is a managed or company file (Claude Code's `managed-settings.json`, `managed-settings.d/`, `managed-mcp.json`), or is owned by another account; the file lies outside the person's home (`CLAUDE_CONFIG_DIR` pointing elsewhere); another program holds the file open (Windows); the file is a symbolic link, junction or other reparse point; the file cannot be written back without loss.

**The log, `~/.rosmarops/guard/log.jsonl`.** One line per fix or undo, written before the rename: the time, the finding and recipe codes, the file's path, the key, its previous value (or that it did not exist) or the list entries added, and the SHA-256 of the file before and after, plus the SHA-256 of the key's new value. Never any other part of the file: a recipe only replaces a value that is `true`/`false` or a short word, so no secret can reach the log. Lines older than 400 days are deleted each time the command runs.

**Atomic write.** A new file in the same folder (`.settings.json.rosmarops-*`), written and synced, then renamed over the original. The file is read again just before: if it changed, nothing is written.

**The new file is born with the original's permissions.** A settings file can hold keys (Claude Code's `env`, for example), so the new file holds them too until the rename. It is created already with the original's access, before any byte is written, and never created with the default access and changed afterwards:
- macOS and Linux: the file is opened with `O_CREAT|O_EXCL` and the original's mode (`0600` for a file that does not exist yet). If the umask removed bits the original has, they are put back before writing, so the file never ends with more than the original.
- Windows: the file is created with `CreateFile` and a copy of the original's access list, marked protected, so the folder's inheritable entries are not added. After the rename, the settings file keeps that list and stops inheriting from its folder. Who can open it stays the same; «Undo» puts the key back, not the inheritance. A file that does not exist yet gets a list that gives access only to the person. Only the standard library is used (`syscall`, `advapi32.dll` from the system folder).
- The same rule applies to the fix log.

`tests/trust/guard_fix_scope_test.go` checks under strace on Linux that the `openat` of the new file carries `O_EXCL` and the original's mode (`0600` in the test), and that its mode is never changed by name. `internal/guard/temp_windows_test.go` checks on Windows that no other account can read the new file, even in a folder that lets every account read new files.

**Undo.** `rosmarops fix <id> --undo`, or «Undo» in the window after a fix. It puts back the previous value, removes the list entries the fix added, or removes the key (and the `permissions` object if the fix created it), only if the key still holds exactly the value the fix set. Otherwise it writes nothing and shows «Nothing was undone: this setting changed after the fix.» Undo is logged the same way.

**What it never touches.** Any key other than the recipe's, any other file, a key, token, password or other secret (they are never written, moved or deleted), and nothing of this leaves the computer.

**Proof.** `tests/trust/guard_fix_scope_test.go` runs the real program in a sandbox with a fake key in the settings' `env`: answering no writes nothing; answering yes changes only the settings file and `~/.rosmarops/guard/`, through a rename seen under strace; the log has no secret and no other part of the file; Undo restores the file byte for byte; a refused Undo, a file changed while the question was shown, JSONC, a link and a managed file write nothing. `TestGuardNeverFromReview` checks that a review never creates the Guard folder nor changes the settings, and `no_writes_out_of_scope_test.go` still proves that `run`, `session-check` and `statusline` write only to the five earlier targets.

## Consequences

- «It never changes your files» in [docs/trust-model.md](../trust-model.md) now has one exception, the person's own «Fix it».
- A new recipe needs the owner's sign-off and its text in the catalog.
- Project settings files are not written in v1; the rule in CLAUDE.md already says how a later version may (a project's personal file unless the person chooses the shared one).
- Windows may refuse to read or replace the file while another program holds it open; the fix then says so («Nothing was changed: another program has {file} open. Close {agent} and try again.») and writes nothing.
- See [how to fix a finding with one click](../how-to/fix-a-finding-with-one-click.md).
- The window a double-click review opens after the report, which the person started, also offers «Fix it» and shows the blue dots, with the same engine as `rosmarops findings`; opening it changes nothing, and the review itself (`run`) still never writes an agent file.
- The findings window became a map of what each agent reaches (the signed window specification, option A): «Fix it» acts from the panel, which already says which file changes and what, with no second question in the window; the console still asks `y/N`. A blue dot marks what «Fix it» can fix, a green dotted line what the person fixed, and «How to read the map» is recorded as seen in `state.json` (`ui.map_intro_seen`, the state schema 2.x adds this one optional field).
- A `rosmarops://fix/<finding id>` link opens the findings window on one finding; it writes nothing until «Fix it». See [ADR 0077](0077-fix-link-opens-the-window.md).
