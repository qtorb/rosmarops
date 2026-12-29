# 0092. Strix and Shannon, two penetration-testing agents

Date: 2026-12-29

Extends [0088](0088-what-it-sends-to-its-maker.md) (what each agent sends to the company that makes it).

## Context

Strix (`usestrix/strix`, Apache-2.0) and Shannon (`KeygraphHQ/shannon`, AGPL-3.0) are AI agents that run real attacks against an application, from a container. Both keep the person's AI keys in a fixed file in the home folder. Their repositories were read at `usestrix/strix` 0477eb6 and `KeygraphHQ/shannon` 3bee258 on 29 December 2026 (vigil `docs/research/2026-12-29-lectura-CTO-119.md`). Nothing was installed or run. Albert signed the scope and the texts on 29 December 2026.

## Decision

1. **Strix, on Windows, macOS and Linux.** Strix is detected by its program, `~/.strix/bin/strix`, the same path on every system. RosmarOps reads `~/.strix/cli-config.json`, the settings Strix saves:
   - which credential keys its `env` block holds: `LLM_API_KEY`, `STRIX_MODEL_CONNECTIONS` (one credential), `PERPLEXITY_API_KEY`, `EXA_API_KEY`, `POSTMAN_API_KEY`, `DEDUPE_LLM_API_KEY`, `ACTION_APPROVAL_API_KEY` and `TRACELOOP_API_KEY`. A key counts when its value is not null or empty. The value is never kept;
   - `STRIX_ACTION_APPROVALS`, read as Strix reads a true/false value;
   - `STRIX_TELEMETRY`, compared with the values that turn it off.

   It also reads whether `~/.strix/platform-auth.json` holds `api_token`, and whether `~/.strix/subscription-auth.json` exists (from its metadata only). It never opens `~/.strix/mcp-servers.json` (its format is not documented) or the `strix_runs/` folders.

2. **Shannon, on macOS and Linux.** Shannon is detected by `~/.shannon/config.toml`. RosmarOps reads only the names of its sections and keys: `[anthropic] api_key` or `oauth_token`, `[openai] api_key`, `[xai] api_key`, `[bedrock] token` and `[provider] api_key`. On Windows Shannon runs only inside WSL2, which RosmarOps does not read, so nothing is read there. It never opens `~/.shannon/configs/`, `~/.shannon/workspaces/`, a repository's `.shannon/` folder or its plugin. The `.env` of a Shannon clone is already read by the credential files collector, like any other `.env`.

3. **A TOML reader of names only.** `credfiles.TOMLKeyNames` lists the `[table]` headers and the `key =` names of a TOML file. It never decodes a value: after the `=` it only looks for where the value ends, so a line inside a multi-line string or array is never taken for a key. It uses no library.

4. **Credentials identified by their path.** Each credential of Strix and Shannon is a graph node with `identified_by: path` and a `path_fingerprint` of its file and pointer (`<file>#/env/<KEY>`, `<file>#/api_token`, `<file>#/<section>/<key>`). Its value is not read, not even to take a fingerprint. These nodes feed the credential findings that already exist (`cred_read_and_send`, `cred_readable`) of the agents that reach them. Like every agent's own account file, they are not a finding against Strix or Shannon themselves (`session_files`). Services: Shannon's `anthropic` keys are Anthropic's, `openai` OpenAI's, `bedrock` AWS Bedrock's; the rest, and every Strix key but the ChatGPT subscription (OpenAI's), are of an unknown service.

5. **Strix's capabilities, from `strix.json`.**

   | Capability | Approval | Scope | Source |
   |---|---|---|---|
   | `permission_mode` | `allow` as it comes; `ask` when `STRIX_ACTION_APPROVALS` is true | `approvals_off` / `approvals_on` | `strix/config/settings.py:186` |
   | `write_files` | `allow` | `workspace` | `docs/usage/cli.mdx:20` |
   | `network` | `allow` | `any_destination` | `strix/agents/prompts/scope.jinja:7` |

   The folder it mounts is chosen on each run, so the repositories the review found stand for it. Strix writes the agent files inside them, except `.git`. Its report rows: it writes the project and sends anywhere without asking as it comes, and the person decides both when approvals are on. What it reads and the commands it runs in its container are not modelled, so those two rows are «not evaluated». Who receives what it reads is «not readable» (`STRIX_LLM` is not read).

6. **Shannon has no capability.** What it attacks and what it mounts are decided on each run. Its rows are «not evaluated», except who receives what it reads: with a key in exactly one provider section of `config.toml`, Anthropic's API, OpenAI's API, AWS Bedrock, or a gateway the person chose for `xai` and `provider`. With none, or with several, it is «not readable». Variables set in the terminal come first and cannot be read.

7. **What Strix sends to its maker.**

   | Agent | Kind | Maker | As it comes | Turned off by | Source, read 29 December 2026 |
   |---|---|---|---|---|---|
   | Strix | `usage` | Strix | on | `STRIX_TELEMETRY` = `0`, `false`, `no` or `off`, in any case | `docs/advanced/configuration.mdx:234` |

   `MakerSend.Off` becomes a list of values. In the knowledge files it is still a single string for the other agents, compared exactly as before. Strix's entry is a list with `off_any_case: true`. A value Strix reads as true turns it on; any other value is «a value RosmarOps does not know». This is Go and knowledge only: no published JSON schema changes.

8. **The texts are the signed ones:** `html.assume.strix`, `html.assume.shannon` and `html.ov.maker.how.strix.usage`, in English and Spanish.

9. **Factory scores, for the owner to sign.** On the reference computer R2, Strix and Shannon score 100 (`contained`), and their classes are B and A. Nothing modelled makes them read a credential, so no credential finding falls on them.

## Not covered

- Shannon on Windows (inside WSL2), and `~/.shannon/configs/*.yaml`, where the passwords of the attacked app may be.
- Strix's MCP servers (`mcp-servers.json`) and its runs (`strix_runs/*/run.json`).
- The Docker images and volumes of either agent.
- Variables set in the terminal, and the options passed when they start.
