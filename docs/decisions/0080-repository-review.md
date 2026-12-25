# 0080. A review of one repository folder

Date: 2026-12-23

## Context

RosmarOps reviews a person's computer: the agents installed on it, what each can reach and which keys are within reach. A team also wants to know, before anyone clones it, what a repository does to the agent of whoever opens it: the allow rules it brings, the MCP servers it starts, the hooks it runs. That question is asked where there is no person and no computer of theirs: a CI runner.

The design of the GitHub Action was signed on 12 December 2026 (option C): the program gets a repository mode with no state, the caller checks the binary, and the results go to a folder given with `--out`. The owner signed the first delivery of that mode, and the optional schema fields below, on 23 December 2026.

A review of a computer cannot simply be pointed at a runner. It reads the user's folder, the environment, managed settings, the registry and the output of `git` and `code`, none of which is the repository's. And it would find almost nothing, because on a runner no agent is installed, and a project file of an agent that is not installed is skipped.

## Decision

- **A new command**, `rosmarops repo <path> --out <folder>`. It reviews only what is inside `<path>` and writes `report.v2.json` and `graph.v2.json` in `<folder>`. No HTML in this delivery.
- **It reads only the folder.** The agent readers reach the file system, the user's folder and the environment through one package, `internal/readscope`. In a review of a computer it is the standard library. In a repository review it is limited to `<path>`: a path outside does not exist, the user's folder is a path that cannot exist, and no environment variable is set. The command builds its platform with no managed location and no registry reader, and calls no reader that starts a program. It runs no `git`, so it does not read a repository's history; the keys saved in git, the workflows and the dependencies are not part of this delivery.
- **No state, no integrity check of its own.** The command has no startup check and never reads or writes `state.json` or `config.json`: a runner starts empty, so there is no earlier run to compare the binary with. The caller checks the binary's SHA-256 against the release, and the report says `"integrity": "checked_by_caller"` (invariant 8).
- **`--out` is its only write target** (invariant 2).
- **An agent's own project file is enough for the agent to exist.** `pipeline.Repository` marks as present each agent whose settings file the repository carries: Codex, Grok Build (ex Cursor), Grok Build CLI, Gemini CLI, Antigravity CLI, Continue and, by a hook file, Cline. Claude Code, GitHub Copilot, OpenCode and Kilo Code already existed by their project file. Hermes Agent keeps no settings file in a repository: its own instruction file (`.hermes.md` or `HERMES.md`) shows it, with nothing to read. An instruction file or a skills folder that several agents load brings no agent. Outside this command nothing changes.
- **The folder counts as trusted.** Each agent's trust record is set for `<path>`, in memory: the project's allow rules are in force, `enableAllProjectMcpServers` gives `mcp_project_autoapprove`, and the project MCP servers of Codex, Grok Build CLI and Gemini CLI are read. The report says `"assumed": ["folder_trusted"]`.
- **Only findings located in the folder.** A finding stays when one of its evidence locations is a file inside `<path>`. A finding that stands only on the product's knowledge base is left out.
- **No score and no class.** `index.agents[]` and `index.machine` have no value, band, class or factory score; `unavailable` is `repository_review`. There is no factory pass and no profile pass.
- **Links.** A symbolic link, junction or other reparse point is followed only when its target is inside `<path>`. The target is worked out from the link's own text, so nothing outside is touched even to see whether it exists. A link that leads outside is listed in `coverage.sources_failed` with the reason `link_outside_folder`; as any source not read, it makes the status at least yellow.
- **Fingerprints.** With no state there is no local salt. Each run makes a random one and never writes it, so a fingerprint or an id cannot be compared between runs and cannot be tested against guessed values afterwards.
- **Schemas** (optional fields; `schema_version` stays 2): `report.v2` and `graph.v2` add `mode: "repository"` at the root; `report.v2` adds `integrity: "checked_by_caller"` and `assumed: ["folder_trusted"]` at the root, and the value `repository_review` in `index.machine.unavailable` and `index.agents[].unavailable`.
- **Texts.** Four, English only, in the catalog: the command's help, the help of `--out`, and what it says when the folder is not given or does not exist.

## Consequences

- `rosmarops run` and every other command give the same results as before: the limit is off unless `rosmarops repo` sets it, and the rule that an agent's project file is enough is applied only by that command.
- The folder does not have to hold `.git`. The signed design asked for one; nothing of `.git` is read, and requiring it would only refuse a subfolder or an unpacked archive.
- Every repository with an agent settings file gets the finding that the agent can change its own settings (`own_config_writable`, red) unless the settings forbid it, since the file is in the repository. Whether a repository review should show it is open.
- The results hold the absolute paths of the machine that ran the review.
- A reader added to `adapters/windows`, `internal/skills` or `internal/agentdirs` must reach files through `internal/readscope`. `TestReadersReadThroughReadscope` reads their code and fails on a direct call, and `TestRepoCommand_ReadsOnlyTheFolder` runs the real binary under `strace` on a computer with a full user folder and fails on any path outside the repository, any socket and any other program started.
- Tests: `cmd/rosmarops/cmd_repo_test.go` (the eight agents, shared instruction files, the trusted folder, no score, links, a full user folder changing nothing, the command's answers), `internal/readscope/readscope_test.go`, and `tests/trust/repo_command_test.go` (only the two results written, only the folder read, no full key, no state needed or changed).
