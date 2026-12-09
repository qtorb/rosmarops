# 0051. The web tools' switches

Date: 2026-12-09

## Context

An agent that can fetch a web page or search the web can send what it read to anyone: the URL or the query carries it. RosmarOps counts that as a way out (`webMCPEgress` in `internal/rules`): a network capability in force, allowed without asking, to any destination. With a way out, a key an agent can read becomes «can read and send» (`cred_read_and_send`) instead of «can read» (`cred_readable`).

Until 0.24 RosmarOps read only the default of each agent's web tools, plus Grok Build CLI's permission rules. Five agents have a switch, in their own settings file, that turns a web tool off or lets it run without asking, and none was read. Each switch was read from the agent's own code or documentation in December 2026:

| Agent | Switch | Source |
|---|---|---|
| Grok Build CLI | `disable_web_search = true`; `[features] web_fetch`; a `deny` rule on `websearch` | xai-org/grok-build 2bdd1d6, `26-config-reference.md` |
| Gemini CLI | `tools.exclude` naming `google_web_search`; a `tools.core` list without it | google-gemini/gemini-cli 47337ee, `settingsSchema.ts`, `config.ts`, `tool-registry.ts` |
| GitHub Copilot (VS Code) | `chat.tools.urls.autoApprove` | microsoft/vscode fcd69c2, `urlApprovalPatterns.ts`, `urlGlob.ts`; vscode-docs `approvals.md` |
| Hermes Agent | `agent.disabled_toolsets` with `web` or `browser` | NousResearch/hermes-agent v2026.9.24, `config_defaults.py`, `toolsets.py`, `model_tools.py` |
| Codex | `web_search = "live"` | openai/codex rust-v0.174.0, `config_toml.rs`, `config_types.rs` |

## Decision

Decided by Albert (BV-359).

- **Grok Build CLI.**
  - Web fetch is off by default: its documentation says `features.web_fetch` defaults to false. The knowledge base's `web_default` is now a `deny`, and the version of `grok-build.json` is 2026-12-09.
  - `[features] web_fetch = true` in a non-project layer adds a configured `ask` to any destination; the last layer that sets it wins. A project layer cannot turn it on.
  - `disable_web_search = true` in a non-project layer, a `deny` rule on `websearch` (or `WebSearch`), or a `deny` on `*`, removes web search as a way out. An `allow` rule on web search adds nothing: web search is already on.
  - The report's sentence for Grok's templates now says the rule is counted: «RosmarOps counts the rule: its documentation says it blocks web search.»
- **Gemini CLI.** Web search is off when an in-force layer's `tools.exclude` names it (`google_web_search` or `WebSearchTool`), or when the highest-precedence in-force layer that sets `tools.core` does not list it (an entry equal to the name, or the name followed by `(`). An untrusted project's settings do not count. When off, a configured `deny` network capability replaces the default `allow`.
- **GitHub Copilot.** Each pattern of `chat.tools.urls.autoApprove` whose request is approved (`true`, or an object with `approveRequest: true`) is a network capability allowed without asking. A pattern whose host is `*` (for example `https://*`) counts as any destination, a way out; a pattern for one site does not. A whole top-level domain such as `https://*.com` is not counted as broad. The project's settings count in that project.
- **Hermes Agent.** `web` or `browser` in `agent.disabled_toolsets` removes Hermes's default network capability. The `agent` section is read on its own: if it holds a construct outside the YAML subset RosmarOps reads, the switch is not read and web tools count as on, but the rest of the file is still read.
- **Codex.** `web_search = "live"` in the user's or a project's `config.toml` is a network capability allowed without asking to any destination. `cached`, `indexed`, `disabled` and an absent key add nothing.
- **The factory pass** clears every switch, so the factory scores do not change.
- `graph.v2` does not change. Only files RosmarOps already read are read.

## Consequences

- With one of these switches off, an agent that could read a key and search the web is now «can read» instead of «can read and send». With Copilot's `https://*` or Codex's `live`, it is the other way round.
- The Grok Build CLI template P2 «Sandboxed development», on Linux and macOS, now scores 99 (contained, B) instead of 75: it denies web search, and web fetch is off by default.
- Not modelled: Grok Build CLI also reads permission rules from `~/.claude/settings.json`; an `ask` rule on Grok's web search; Gemini's `confirmationRequired`; Codex's `indexed` (only `live` was decided).
