# 0095. sleepytoken, an orchestrator that runs agents at night

Date: 2026-12-30

Builds on [ADR 0023](0023-orchestrators-read-at-rest.md) (orchestrators read at rest).

## Context

sleepytoken (`erkamyaman/sleepytoken`, MIT) runs coding agents unattended overnight. It picks ideas from the person's agent sessions, notes, repositories and trackers, and starts one of fourteen agents on each idea with a fixed command line. The CTO read it at commit `db9c4fe` (30 December 2026, version 1.1.0) for the research note `2026-12-30-lectura-CTO-120.md`. Albert signed its scope, the classification below and the report text on 30 December 2026.

What matters for RosmarOps:

- **Its folder.** Everything lives in `~/.sleepytoken`, or in `SLEEPYTOKEN_HOME` when that is set (`src/util.rs:133-138`). It has the same path on Windows, macOS and Linux.
- **Its factory commands.** Each of its fourteen agents has one (`src/agents.rs:65-273`). Each makes the agent act without asking: Claude Code with `--permission-mode acceptEdits` and Bash allowed, Gemini CLI with `--approval-mode yolo`, Cursor with `--force`, Codex with `codex exec`, and so on. Four have blocklists or a sandbox on top: Claude Code, GitHub Copilot, Antigravity CLI and Codex. Its own README says the blocklists can be bypassed: «`git -C . push` or `sh -c 'git push'` gets past them» (`README.md:350`).
- **Its settings.** `config.toml` can turn an agent off (`[agents.<name>] enabled = false`). It can also replace the agent's whole command, blocklist included (`command`, `src/agents.rs:725-733`).
- **Their environment.** The agents inherit sleepytoken's environment (`src/runner.rs:78-83`), and with it tokens such as `GH_TOKEN` or `NOTION_TOKEN`.

## Decision

- **Knowledge.** `internal/knowledge/orchestrators.json` (version `2026-12-30`) adds the product `sleepytoken`. For each of its fourteen launches it holds:
  - the RosmarOps agent it starts;
  - the factory command, word by word;
  - the options of that command that make the agent act without asking (`permission_flags`);
  - a source URL at commit `db9c4fe` and the date it was checked.

  The loader now also accepts a source at the product's commit, not only at its release tag. The v1.1.0 tag is an earlier commit than the one that was read.

  Six of the agents are not RosmarOps agents yet: Qwen Code, Droid, Amp, goose, Crush and aider. They are in the knowledge base, but no edge goes to them until RosmarOps detects them.
- **Classification.** All fourteen factory commands count as `skips_all`, including Claude Code, GitHub Copilot, Antigravity CLI and Codex: their blocklists are not a question to the person, and its own README says they can be bypassed. Codex's `workspace-write` sandbox with network is not modelled as an approval. It stays what Codex's own reader says about the sandbox. No schema change: `approval_override` keeps its three values.
- **Detection.** sleepytoken is present when its folder exists.
- **What is read.** Of `config.toml`, only the `[agents.<name>]` tables of its built-in agents, and of each only `enabled` and `command`.
  - Every other line is skipped as text, without being parsed. That covers `[sources]`, `notify_url`, `[stops]` and the rest.
  - Agents written any other way (`[agents]` alone, a deeper table, an array of tables, a dotted key or an inline table) make the file unread, so a half-read file is never taken for the whole.
  - The command itself is not kept: only how it changes the factory one.
  - `night.pid`, `queue.md`, `history.json`, the night folders under `~/sleepytoken/` and the branches and worktrees it makes are never opened.
  - The tokens it reads from the environment are not read.
- **A command of the person's own** replaces the factory one:
  - **the same, or empty:** the factory's `skips_all`;
  - **only removes words from the factory command** (same program, nothing added):
    - `skips_all` if it keeps one of the permission flags;
    - `keeps_agent_settings` if it drops them all;
  - **anything else** (another program, a word the factory command does not have, a flag written as `--flag=value`): `unknown`. RosmarOps does not know whether a new word makes the agent skip its approvals. The same goes for Codex, Grok Build, OpenCode, goose and Crush, which have no permission flag to drop.
- **The graph.** sleepytoken is an `orchestrator` node with a `launches` edge to each installed agent it would start, carrying `env_passthrough: true`.
  - **Normal case:** the edges are observed, with `basis: configured` and `config.toml` as their source. That holds also when the file does not exist: then the factory table is what runs.
  - **Agent turned off:** it has no edge.
  - **`config.toml` that cannot be read:** every edge is `unknown`, inferred from the factory table (`basis: product_default`).
- **The rule.** `orchestrator_skips_approvals` is unchanged. It is red for `skips_all` and yellow for `unknown`.
- **The report.** «Your orchestrators» shows sleepytoken like the others. The analysis assumptions add the signed sentence `html.assume.sleepytoken` when sleepytoken starts at least one installed agent.

## Consequences

- A person who runs sleepytoken with its factory commands sees one red finding for each installed agent it starts.
- Removing the permission flags from an agent's command in `config.toml` turns that finding off. Anything RosmarOps cannot follow makes it yellow, not off.
- **Not covered:**
  - agents of the person's own under other names;
  - extra accounts made with `like` (`[agents.claude-work]`);
  - the `--agents` option, which leaves no trace at rest.
- `config.toml`'s other values (the idea sources, the notification address, the stops) are never seen.
