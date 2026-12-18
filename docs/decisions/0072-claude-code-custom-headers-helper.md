# 0072. Claude Code's customHeadersHelper is a command it runs

Date: 2026-12-18

## Context

Claude Code 2.1.341 added `customHeadersHelper`, a settings key whose value is a command Claude Code runs to get extra HTTP headers for its model requests. The official note (changelog 2.1.341, <https://github.com/anthropics/claude-code/blob/main/CHANGELOG.md>, published to npm on 2026-12-09, read on 2026-12-18) says: «Added `customHeadersHelper`, a setting for a command that adds HTTP headers to model requests, for gateways that need a short-lived token». It works like `apiKeyHelper`, which RosmarOps already reads as a command Claude Code runs. On 2026-12-18 the settings pages (<https://code.claude.com/docs/en/settings.md>, <https://code.claude.com/docs/en/settings-reference.md>) did not mention it yet.

Until now RosmarOps did not read the key, so a settings file that made Claude Code run a command through it showed no executable.

## Decision

Signed by Albert on 2026-12-18 (BV-400).

- **Read like `apiKeyHelper`.** The Claude Code settings reader (`adapters/windows/claude_settings.go`) reads `customHeadersHelper`. A value that is not blank adds the executable `/customHeadersHelper` to the file, after `/apiKeyHelper`. The command text is read only to see that it exists and is never kept.
- **A script inside the project.** In a project settings file, a `customHeadersHelper` command that names a regular file inside the project resolves to that script, as hooks, `statusLine` and `apiKeyHelper` already do. The existing `project_hook_runs_repo_script` finding then covers it.
- **Managed settings.** The same rule as `apiKeyHelper` (`internal/graph/managed.go`): one value applies. Within the managed settings files, a later file replaces an earlier one. Under `managedSourcesBehavior: "merge"`, only the highest-ranked source's value applies.
- **The knowledge card cites the note.** Claude Code's knowledge card (`internal/knowledge/claude-code.json`) gains a list, `settings_commands`: settings keys whose value is a command the agent runs, each with its source and the day it was read. Its first entry is `customHeadersHelper`, citing the changelog note 2.1.341. The list is knowledge only: it adds no capability to the graph. The card's version moves to 2026-12-18, so the graph's `knowledge_version` and the report's «knowledge checked on» date for Claude Code change with it. The knowledge review date (`ReviewedOn`, shown in the report and checked by the release) moves to 2026-12-18 too, since it may not be before any card's version (decided by Albert on 2026-12-18).
- **No new text, finding code or schema.** The key becomes an `agent_executable` resource, as `apiKeyHelper` does, and the rules that already read executables apply to it.
