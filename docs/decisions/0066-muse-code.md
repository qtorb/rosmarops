# 0066. Muse Code: partial knowledge on macOS and Linux, detected only on Windows

Date: 2026-12-14

## Context

Muse Code is Meta's coding agent for the terminal. Its documentation (dev.meta.ai/docs/muse-code: configuration, permissions, extending, auth, cloud-providers and the changelog) was read on 2026-12-13, when the latest version was 1.4.28. That reading is the only source for this change: what it does not say is not written.

What the documentation says, in short:

- Its settings live in `~/.config/muse/settings.json`, or `$XDG_CONFIG_HOME/muse/settings.json`, and must carry `"schema_version": 1`; without it, every command fails with «malformed settings file». Its data (the sessions) live in `~/.local/share/muse/`, or `$XDG_DATA_HOME/muse/`. A project carries `.muse/hooks.json` and can carry `.mcp.json`, the same file Claude Code loads.
- It has four permission profiles (`permissions.default_profile`): Ask me, Auto-review, Unrestricted and Read-only. New sessions start in Auto-review since 1.2.1: another AI model, the «approval judge», decides the approvals the person would otherwise be asked for.
- In any approval mode, file reads and writes inside the workspace pass without approval. The file tools refuse credential files by name; the shell does not. The sandbox is on by default: the workspace and a temporary folder are writable, the rest is read-only, and `.git`, `.muse` and `.agents` are read-only inside the workspace. Recognised commands run in the sandbox without asking; dangerous ones go to the approver. Each new network destination goes to the approver. Web search and web fetch are on by default. Hooks and MCP tools run outside the sandbox.
- At each folder level it loads the first of `AGENTS.md`, `CLAUDE.md`, `.agents/AGENTS.md` and `.claude/CLAUDE.md`, and it loads skills from `~/.claude/skills`, `$CODEX_HOME/skills`, `.claude/skills` and `.codex/skills`, besides its own `.agents/skills` and `~/.config/muse/skills`.

What it does not say: the Windows paths of the settings, the data and the credentials; where the «Always allow in this workspace» rules and the workspace trust are kept; where the company policy lives; and which model reviews the requests.

## Decision

Signed by Albert on 2026-12-14 («firmo els tres»):

1. **Muse Code enters the 0.25 with partial knowledge on macOS and Linux, and on Windows only as «detected, not evaluated yet».** The documentation gives no Windows paths and does not say where it keeps credentials there.
2. **The edges with Claude Code and Codex.** Whoever writes `CLAUDE.md` or `.claude/skills` also instructs Muse Code, with the rules that already exist. This can change the score of a computer that has both agents.
3. **No notice to Meta for now.** The gaps are noted, to be asked when there is a channel.

What was built:

- **Detection, with `os.Lstat` only.** `settings.json` in its configuration folder, its data folder, or a project's `.muse/` folder. `.agents/` and `AGENTS.md` do not identify Muse Code: other agents use them too. On Windows, only `%USERPROFILE%\.config\muse\settings.json`, which is an assumption; `XDG_CONFIG_HOME` is ignored there and nothing is read.
- **Knowledge base:** `internal/knowledge/muse-code.json`, version 2026-12-13, each entry with its page and version: reads any path, writes the workspace, the outside and the protected folders are read-only, the shell in the sandbox, the network and the web tools to the approver, hooks and MCP outside the sandbox, and Auto-review as the factory mode. `ReviewedOn` moves to 2026-12-13, the day the base was read, because no base may be newer than the last review.
- **What is read in `settings.json`:** `permissions.default_profile`, `tools.web_search.mode`, `tools.web_fetch.enabled`, `mcp_servers` (as a map by name or as a list, since the documentation shows its fields but not its shape; values as secrets, `${VAR}` references left out) and whether a `hooks` block exists, never its entries. Any other key is not decoded. A file without `"schema_version": 1` is a failed source: Muse Code shows as not evaluated for coverage, never with factory values.
- **Never opened:** the sessions (`~/.local/share/muse/`), the memory (`.agents/memory/`), the Keychain, `.muse/hooks.json` and the project's `.mcp.json` (only their existence is known).
- **Graph:** `graph.FromMuse` builds the agent, its `settings.json` (an `agent_config`), each `.muse/hooks.json` and the settings' hooks block (an `agent_executable`), each project's `.mcp.json` as an `agent_config` of Muse Code (one resource per agent, as for a shared instruction file), and the capabilities of the profile in force. The inference reaches every credential (the file tools read any path, and the sandboxed shell reads the whole computer), and writes the agent files of the project except under `.git`, `.muse` and `.agents`. Read-only reads the project only; Unrestricted reads, writes and runs on the whole computer. `graph.v2` does not change.
- **Rows in «How your agents work»:**

| Profile | Reads | Writes | Runs | Sends |
|---|---|---|---|---|
| Auto-review (factory) | nobody, whole computer | nobody, same project | nobody, sandbox | another AI model |
| Ask me | nobody, whole computer | nobody, same project | nobody, sandbox | you |
| Read-only | nobody, same project | blocked | blocked | you (assumed) |
| Unrestricted | nobody, whole computer | nobody, whole computer | nobody, whole computer | nobody |

  Every row rests on `launch_flags_not_readable` and `ui_mode_choice_unknown`: a launch flag (`--yolo`, `--disable-sandbox`, `--approval-judge off`) and the permission choices it remembers are not readable. The sends row under Auto-review also rests on `reviewer_model_permits`.
- **Instructions and skills:** on macOS and Linux only, Muse Code gets, per repository, the first existing of the four instruction files, and the skills folders above, as shared files. Antigravity CLI, for instance, which writes the project without asking, then changes Muse Code's instructions through `CLAUDE.md` (`foreign_agent_instructions_writable`), and Muse Code changes Claude Code's.
- **«What we don't know»:** a new English text `html.assume.muse-code` names the three gaps: the remembered rules and workspace trust, the company policy, and the reviewing model.
- **Usage statistics and problem reports:** `muse-code` joins the closed list of products. The app accepts any product id of up to 40 lowercase letters, digits and hyphens, so it needs no change.
- **Factory score:** 73 («open gaps») on the reference computer R2, from `cred_readable` and `own_instructions_writable`. The other twelve factory scores do not change.

## Consequences

- On macOS and Linux, a computer with Muse Code gets one more scored agent. Its score can change the computer's, and Claude Code's or Codex's findings can grow when Muse Code writes their instruction files, or another agent writes the ones Muse Code loads.
- On Windows, Muse Code is listed as «detected, not evaluated yet» with the generic reason, and no file of it is read.
- If Muse Code remembers an «Always allow» rule or a different profile, the real profile can be more permissive than `settings.json` says; the report says so in «What we don't know».
- Muse Code is not in the full-machine fixture nor in the agent registry's sources yet: adding it there changes the reference figures, which the owner signs.
