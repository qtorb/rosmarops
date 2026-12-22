# 0080. Claude Code outside the project: who is asked, and a fix that announces no rise it will not give

Date: 2026-12-22

## Context

RosmarOps draws a line from an agent to a credential only where the agent reaches it without asking the person. For Claude Code, the knowledge file said that the read-only commands of its terminal run «on any path», restricted only by `permissions.blockReadsOutsideWorkingDirectories`. That came from the documentation read on 23 October 2026.

Claude Code's documentation, read again on 22 December 2026, says otherwise:

- [permissions](https://code.claude.com/docs/en/permissions), «Read-only commands»: «A built-in set of read-only Bash commands can run without a prompt on paths in your working directories.» And: «In Manual mode, commands from this set still prompt in cases such as these: Paths outside your working directories: most of these commands prompt.» In auto mode they «can also wait for the classifier's review».
- [permission-modes](https://code.claude.com/docs/en/permission-modes): `dontAsk` runs «actions that need no approval in Manual mode, such as file reads inside your working directories and read-only Bash commands»; `bypassPermissions` approves «Everything, with a few exceptions»; and, with `blockReadsOutsideWorkingDirectories` set, «recognized file-reading Bash commands, such as `cat`, prompt even in `bypassPermissions` mode», while «In auto mode, the classifier can review file-reading and untraceable commands instead of prompting you.»
- [settings-reference](https://code.claude.com/docs/en/settings-reference#permissions-blockreadsoutsideworkingdirectories): with that setting, «Claude Code denies `Read`, `Grep`, `Glob`, and `LSP` calls on those paths» and «doesn't refuse shell commands the same way».

Two things followed from the old reading:

- In Manual, `acceptEdits`, `plan` and `dontAsk`, RosmarOps reported a credential outside every project as readable without asking, and a credential inside a project as reachable from any project. Today Claude Code asks there.
- «Block reads outside the project» was offered as an action that takes a finding from «any project» to «its own project», and the report announced the score after it. In auto mode, which is the mode Claude Code starts in, the finding kept its reach and the score did not move: the report announced 27 → 30 and the next review said 27.

This decision replaces the reason [ADR 0055](0055-knowledge-review-december-2026.md) gave for Claude Code's factory score («Claude Code stays at 31: its Bash read already reached the same credentials»). The score stays at 31; the reason is the one below.

## Decision

- **The read-only commands of the terminal reach outside the project only where nobody is asked.**
  - Manual, `acceptEdits`, `plan` and `dontAsk`: they reach a credential inside the working directories and none outside them. A prompt draws no line.
  - `bypassPermissions`: they reach any path, unless `blockReadsOutsideWorkingDirectories` is set.
  - Auto: they reach any path, with the caveat that the classifier lets them (`auto_classifier_permits`), with `blockReadsOutsideWorkingDirectories` set or not. With the setting, the file tools refuse and the terminal's way is the one that stays.
- **A way from a credential's own project is not «any project».** In the modes that ask, the terminal's read-only way no longer widens a finding's reach.
- **An action that only narrows the reach is partial where the reach stays.** Some ways keep a finding at «any project» whatever `blockReadsOutsideWorkingDirectories` (or Grok Build (ex Cursor)'s `readBoundary`) says: the terminal's read-only commands in auto mode, a startup file the agent can write outside the project, and Grok Build (ex Cursor)'s «run everything». On a finding with one of those ways, the action's `completeness` is `partial`, not `radius_only`:
  - the report announces no score after it;
  - its «after» line is the one of a partial action («This reduces the risk but does not remove it: other ways remain. Your score does not change until the warning disappears.»);
  - `today.remains` carries no `radius`;
  - the space's `top_action` ([ADR 0078](0078-one-rise-for-one-fix.md)) uses the same projection, so its `score_to` equals `score_from`.
- **«Block reads outside» is not the main action while another one moves the score** (signed by the owner on 22 December 2026). Where it leaves a finding's reach as it is, Claude Code's `block_reads_outside` is the finding's main action, and today's, only when no other action of the finding removes the finding or narrows its reach. Otherwise the usual order decides among the other actions. The window and `rosmarops fix` decide with the same list of actions as the report (`rules.BestActionAmong`), so they offer the fix the report explains.
- **Factory score of Claude Code: 31, unchanged.** With no mode saved Claude Code starts in auto. There its file tools read outside the working directories without asking, and the terminal's commands reach them when the classifier lets them.

The knowledge file's version and the review date (`ReviewedOn`) stay at 2026-12-18: only Claude Code was read again, and both dates move with the next full review of the agents (signed by the owner on 22 December 2026). The two entries carry their own reading date, 2026-12-22, in their `verified` text.

`graph.v2` and `report.v2` do not change: no new enum value, and `remains.radius` was already optional.

## What is not known

The documentation does not say these, and RosmarOps assumes none of them:

- Which read-only commands do not prompt outside the working directories in Manual mode («most of these commands prompt»). RosmarOps draws no line there.
- In auto mode without the setting, whether a read-only command outside the working directories is approved on its own or goes to the classifier. Nobody is asked in either case; RosmarOps keeps the classifier's caveat.
- In `bypassPermissions` with the setting, what happens to a program that reads a file without being a command Claude Code recognises.
- Whether a computer's auto mode has the classifier's review of those commands: with a cloud provider, a gateway or no server-side review, «you're prompted as in other modes». RosmarOps does not read which one a computer uses and keeps the line, with the caveat.
- Since which version the read-only commands prompt outside the working directories in Manual mode.

## Consequences

- A person who uses Claude Code in Manual, `acceptEdits`, `plan` or `dontAsk` can see fewer findings and a higher score: a credential outside every project is no longer reported as readable without asking, and one inside a project counts from its own project only. Reference scores that change, on the test machines of `tests/trust`:

  | Machine | Before | After |
  |---|---|---|
  | Manual mode, with auto memory | 73, `open_gaps`, class B | 76, `open_gaps`, class A |
  | Manual mode, auto memory off | 74, `open_gaps`, class B | 99, `contained`, class A |
  | `plan` | 74, `open_gaps`, class B | 99, `contained`, class A |

- The factory scores, the sandbox template scores and the exposure classes published with each release do not change.
- In auto mode nothing changes in the findings or the score. What changes is what the report says about «Block reads outside the project»: no announced rise, and the partial action's «after» line.
- In Claude Code, an action that only narrows the reach is now rare: wherever something reads outside the project without asking, a startup file or the classifier keeps the reach. The action still closes the file tools.
- On the realistic test computer in auto mode, today's action goes from «block reads outside» to «ask before it reads» the file of the key. That one is partial too and announces no rise; the actions that move the score there (manual mode, taking the key off the computer) are larger changes and keep their place in the order.
- `TestIndex_RealShape` checks that the score announced for today's action is the score of the next review with the setting on. `TestInfer_BashReadOnlyStaysInsideWhereTheModeAsks` and `TestInfer_AutoBlockReadsLeavesTheClassifierWay` check the lines.
