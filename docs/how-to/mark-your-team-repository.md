# How to mark your team repository

If your team keeps its agents' configuration in a git repository (`CLAUDE.md`, `.mcp.json`, `.claude/settings.json`, skills and so on) and each person works on a clone of it, RosmarOps can tell you when your clone has agent files with changes that are not committed: your agents then run with a configuration the rest of the team has not seen. See [the decision](../decisions/0076-team-repository.md).

## 1. Find the clean remote

Open the repository's `.git/config` and look at its remotes, or run, in the repository:

```
git config --get-regexp "^remote\..*\.url$"
```

Write the address in its clean form:

- no scheme (`https://`, `http://`, `ssh://`, `git://`);
- no user or password (anything up to the `@`);
- no default port (443, 80, 22 or 9418); another port stays as `host:port`;
- no `.git` and no final `/`;
- all in lower case.

For example, all of these are `github.com/team/config-claude`:

- `https://github.com/Team/config-claude.git`
- `https://someone:ghp_xxxx@github.com/team/config-claude`
- `git@github.com:team/config-claude.git`
- `ssh://git@github.com:22/team/config-claude/`

and `ssh://git@gitlab.example.com:2222/a/b.git` is `gitlab.example.com:2222/a/b`.

**If you use `insteadOf`.** RosmarOps runs git without your global or system configuration, where `url.<base>.insteadOf` usually lives, so it never rewrites the address. Write the clean form of the address exactly as it is in the repository's `.git/config`, not the one git rewrites it to.

## 2. Add it to `config.json`, by hand

Edit `~/.rosmarops/config.json` and add, at its top level:

```json
"team_repositories": [
  { "remote": "github.com/team/config-claude" }
]
```

At most 16 entries, each different. RosmarOps never writes this field: only you do.

- An entry that is not a valid remote (upper case, a scheme, a user, a space) makes the configuration invalid, and RosmarOps stops and says so, as with any other mistake in `config.json`.
- An entry that is valid but not clean, such as one ending in `.git`, is ignored; the log says how many were ignored.

**The next review asks you to confirm.** Editing `config.json` changes its fingerprint, so the next `rosmarops run` says the configuration changed and asks you to confirm it in the console (invariant 8 of the [trust model](../trust-model.md)). That is expected: confirm it.

## 3. Make sure RosmarOps finds the folder

RosmarOps looks only at the repositories its project search finds. If your clone is somewhere the search does not reach, add its folder to `repo_roots` in the same `config.json`: the folders listed there are always kept.

## What counts

A **tracked** agent file of the team repository is uncommitted when its staged version differs from the last commit (a staged change, a new file added, a deletion staged), or when the file on disk differs from its staged version, or was deleted.

The agent files are those the agents read inside a project:

- Claude Code: `CLAUDE.md`, `.claude/CLAUDE.md`, `CLAUDE.local.md`, `.claude/rules/`, `.claude/settings.json`, `.claude/settings.local.json`, `.claude/agents/`, `.claude/skills/`, `.mcp.json`;
- several agents: `AGENTS.md` at any depth, `GEMINI.md`, `.agents/`;
- Cursor and Grok Build: `.cursorrules`, `.cursor/rules/`, `.cursor/mcp.json`, `.cursor/skills/`, and the permissions, sandbox, CLI and hooks files in `.cursor/`;
- others: `.gemini/settings.json`, `.codex/`, `.grok/`, `.clinerules/`, `.cline/`, `.continue/mcpServers/`, `.vscode/settings.json`, `.vscode/mcp.json`, `.github/skills/`, `.agent/skills/`, `.hermes/skills/`, `.hermes.md` and `HERMES.md`.

The full list is `Patterns` in `internal/agentfiles/agentfiles.go`.

## What does not count

- **Line endings.** A file committed with LF and checked out with CRLF (Git for Windows with `core.autocrlf=true`) is the same file. Any change of content counts.
- **New files you have not added** with `git add`.
- Files that are not agent files: `README.md`, workflows, `package.json`, `.claude/commands/` and the rest.
- A file over 2 MB, a Git LFS pointer and a submodule: they are not checked.
- A repository with no commit yet.

RosmarOps never runs your repository's filters (`filter.<name>.clean` in `.git/config`) to find out: it compares the files itself.

## What you see

One yellow finding per clone, «team_repo_agent_file_uncommitted», with the clean remote and the files (at most 20 named, the rest counted). It is shown and not counted: your score does not change. If you are connected to your space, the results package lists each team repository with its clean remote, its commit and those files as paths inside the repository, never a path of your computer.

To clear it, commit the changes (and open the pull request your team uses), or undo them with `git restore`.
