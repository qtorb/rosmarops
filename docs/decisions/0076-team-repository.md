# 0076. The team repository: agent files with uncommitted changes

Date: 2026-12-20

## Context

A team keeps its agents' configuration in one git repository: `CLAUDE.md`, `.mcp.json`, `.claude/settings.json`, the skills and the rest. Each person clones it. When a clone carries changes to those files that are not committed, that computer's agents run with a configuration the team has not reviewed, and nobody else sees it.

RosmarOps already reads every repository under the person's project roots with a hardened `git` that loads no global or system configuration and runs no program the repository configures. It did not know which repository is the team's, nor whether its agent files differ from the last commit.

## Decision

Signed by the owner on 2026-12-17 (points 1 to 6 of that day's proposal, then the weight, the versions, the new trust test and the texts).

1. **The person names the repository, by hand.** `config.json` gets `team_repositories`, a list of at most 16 clean remotes (`{"remote": "github.com/team/config"}`). The program never writes this field; writing it would change invariant 2. An entry that does not match the schema stops the run like any invalid configuration; one that matches the schema but is not already clean (a trailing `.git`, for example) is ignored and only counted in the log.
2. **A repository is the team's when any of its remotes, cleaned, is on the list.** Cleaning removes the scheme, the user and password, the scheme's default port (443, 80, 22 or 9418), `.git` and the final slash, and puts the whole address in lower case; `git@host:owner/name` becomes `host/owner/name`. The raw address is never kept or written. When several remotes match, the first in alphabetical order is the one shown.
3. **The agent files are a fixed list** (`internal/agentfiles`): Claude Code's project files, `AGENTS.md` at any depth, `GEMINI.md`, `.agents/`, Cursor's project files, `.gemini/settings.json`, `.codex/`, `.grok/`, Cline's, Continue's MCP servers, VS Code's `settings.json` and `mcp.json`, the shared skills folders and Hermes Agent's files.
4. **«Uncommitted»** means a tracked agent file whose index entry differs from `HEAD` (or is not in `HEAD`), or whose content on disk differs from the index, or that was deleted. A new file not added to git does not count.
5. **Line endings do not count.** The disk is compared in Go: first the raw bytes, hashed as git hashes a blob; if they differ and the file is text (no zero byte in its first 8,000 bytes, git's own test), again with every CRLF turned into LF. A CRLF checkout of an LF commit, the usual case on Windows with `core.autocrlf=true`, is not a change; any change of content is.
6. **One finding per clone,** `team_repo_agent_file_uncommitted`, yellow, in the group «agent configuration». It names the clean remote, the files (at most 20, sorted, relative to the repository; the rest only counted) and whether any change is staged. Its evidence is each file's full path, which the report already shows for this computer. It belongs to no agent, since a file can change several.

**Weight 0.** The finding is shown and does not count: the score's index stays at version 9 and no score or band changes. A weight needs its own decision.

**No schema version goes up.** `config.v1` gains an optional field; `graph.v2` gains three optional fields on `git_repository` nodes (`team_remote`, `head_commit`, `agent_files_uncommitted`); `report.v2` gains one rule code; `space-view.v1` gains the optional `team_repositories` list (clean remote, commit, whether there are uncommitted agent files, `files` and `files_more`). A file written before still validates. The app's copy of `space-view.v1` accepts the new list before the program sends it.

**Why not `git diff-files` or `git status`.** Both apply the repository's clean filters, and a `filter.<name>.clean` in `.git/config` is any command the repository's author chose. So the only new git command is `git ls-tree -r -z --full-tree HEAD -- <paths>`, which runs no filter and no external diff, through the same hardened path as every git command; the index comes from `git ls-files -s`, already used. To tell an LFS pointer from a real change, a file that differs on disk has its index blob read with `git cat-file` (size, then content), which runs no filter either; a pointer is not counted. Files over 2 MB are not read and not counted.

If a git command fails, the repository is reported through the existing failed-check path (`repo_check_failed`): no «yes» or «no» is made up, and the review is not green.

## Consequences

- `tests/trust/team_repo_test.go` runs the real program on a repository whose remote carries a fake user and token: the token, the user and the raw address appear in no output, `config.json` does not change, nothing is written outside invariant 2, and a `filter.x.clean` script in the repository's `.git/config` never runs. The same file checks that a package with team repositories is admitted by the app's copy of `space-view.v1` and carries no path of the computer. No existing trust test changes.
- `TestTeamRepo_AutoCRLF` runs on Windows in CI with `core.autocrlf=true` in the repository's own `.git/config`.
- The report shows the finding with the family «Project»: there is no «repository» family label, and adding one needs a new text.
- Not in this version: a command that writes `team_repositories`, the field in `company.json`, counting new agent files not added, «behind the shared branch» (it needs the network) and `.claude/commands/`.
- How to use it: [mark your team repository](../how-to/mark-your-team-repository.md).
