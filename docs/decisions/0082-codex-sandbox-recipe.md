# 0082. A fix recipe for Codex's sandbox

Date: 2026-12-23

## Context

When Codex runs with `sandbox_mode = "danger-full-access"`, the report already recommends going back to `workspace-write` (the action `codex_workspace_sandbox`), but only in words: the person had to open `config.toml` and change it by hand. The five fix recipes of [ADR 0070](0070-fix-with-one-click.md) only wrote JSON files of Claude Code and Grok Build (ex Cursor).

The owner signed this recipe on 23 December 2026. Each new recipe needs that sign-off.

The key and its values were checked against Codex's own documentation on 2026-12-23 (`https://learn.chatgpt.com/docs/config-file/config-reference`: `sandbox_mode`, `read-only | workspace-write | danger-full-access`; `https://learn.chatgpt.com/docs/agent-approvals-security`) and match the program's knowledge base (`internal/knowledge/codex.json`).

## Decision

- `codex_workspace_sandbox` is the sixth fix recipe. It writes one file: Codex's user settings, `config.toml` in `CODEX_HOME` or, without it, in `~/.codex`. Never a project's `.codex/config.toml`, a profile file or the system's `requirements.toml`.
- The change is one value: `sandbox_mode` goes from `"danger-full-access"` to `"workspace-write"`. The recipe replaces only that value. If the key holds anything else when the person presses «Fix it» (it is already `workspace-write`, it is `read-only`, it is gone), nothing is written: the recipe never widens a narrower setting and never adds a key.
- The review offers it only when that one change is the whole action:
  - Codex's user file was read and its own `sandbox_mode` is `danger-full-access`;
  - the file does not also set `default_permissions` (Codex's documentation says not to combine the two);
  - no trusted project sets `danger-full-access` in its own file, because changing the user file would leave that project as it is;
  - `approval_policy` is not `never`: with it Codex does not ask, so the recipe's text («ask you before editing outside the project it is working in») would not be true.

  In every other case the action stays as it was: told in words, with no «Fix it».
- The review says so by naming the key (`key: "sandbox_mode"`) on the action. `key` is a field actions already had; the report's schema does not change. `guard.PlanFor` takes the file, the key and both values from the code, never from the report.
- Guard does not rewrite a TOML file. `tomledit.go` finds the key's own line before the first table, replaces the value between its quotes, and reads the result back with the same reader the review uses: it must be the same file with only that key changed. Comments, spacing, line endings, other keys and a `sandbox_mode` inside a table are not touched. A file outside the part of TOML RosmarOps reads, a key written with quotes or not on one plain line, or a key that is not a string is refused with nothing written, and the person is told to do it by hand.
- Everything else is Guard as it was: the change is shown before it is made; the log keeps only that key's previous value, with the file's SHA-256 before and after; the write is atomic and only if the file has not changed since it was read; Undo puts `danger-full-access` back only while the key still holds `workspace-write`, and only if the log's previous value is exactly the one the recipe replaces.
- In the HTML report, the action keeps its text in words; when the recipe applies, «Fix it» and its two lines come first in the box, as for the other recipes.
- One new text, signed in English and Spanish: `guard.recipe.codex_workspace_sandbox`.

## Consequences

- No schema and no invariant changes. The write is to «the one agent settings file a fix names», a user file of an agent the report names.
- A profile chosen at launch (`--profile`) or a launch flag can still remove the sandbox; neither is readable at rest, as before.
- After the fix Codex still edits inside the project it is working in without asking, so a finding about files inside a project can stay; the next review shows the finding as fixed when it is gone.
