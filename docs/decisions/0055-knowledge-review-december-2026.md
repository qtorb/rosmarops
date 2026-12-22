# 0055. The agent knowledge read again in December 2026

Date: 2026-12-09

## Context

Each agent's defaults in `internal/knowledge/` come from its documentation or its code, read on a given day. Several agents released new versions after the day their file was read. Reading those versions again found three changes that alter what RosmarOps reports, and some sources and citations that were out of date.

## Decision

Decided by Albert (BV-364, signed 9 December 2026). The dates that say when the knowledge was last fully reviewed (`ReviewedOn`) are not part of this change.

- **Antigravity CLI starts in Auto.** Since version 1.5.7 (12 November 2026), a session with no saved mode starts in Auto wherever Auto is available, headless `-p` runs included (its changelog: «Changed the default Agent Mode from Default to Auto: sessions with no saved mode, including headless -p runs, now start in Auto wherever Auto mode is available and in Default elsewhere»). With `agentMode` not written, RosmarOps now takes Auto as the factory mode: the mode capability and the terminal read of the whole computer are `product_default`, with the source `kb:antigravity-cli/mode_auto@<version>`. A reviewer model decides writing, running commands and sending out (`reviewer_model_permits`). The rows that depend on the installed version still carry `default_mode_depends_on_version`, because an older version asks instead. `agentMode: default` keeps the mode that asks. The knowledge entry `mode_request_review` becomes `mode_auto`, with `target_scope` `auto`.
- **Claude Code's Auto reads outside the working directories without asking.** Version 2.1.339 removed Auto's one-time question before its first read outside the working directories. `permissions.blockReadsOutsideWorkingDirectories` still blocks those reads. In Auto, a credential outside the working directories is now reached, unless that setting is on.
- **OpenCode reads outside the project without asking.** Since v2.0.25 the default agent has no `external_directory` rule, so its catch-all `allow` decides. Only `.env` files ask. `read_outside_ask` now says `allow`, with the source at v2.5.0.
- **Sources and citations.** Codex (rust-v0.175.0), Gemini CLI (v0.73.0), GitHub Copilot (the default harness's keys and pages), Claude Code (2.1.314 to 2.1.339), Claude Desktop (the changelog's new address), Kilo Code (v7.8.36) and Hermes Agent (the real path of its page) now cite what is true today. None of these changes a value.
- **Not changed.** Claude Code's `sandbox.autoAllowBashIfSandboxed`, its new mitigations, Hermes Agent's new backends and Paseo's bypass mode wait for a later reading. `orchestrators.json` keeps the releases it cites. Its citations are still exact for those releases. Raising them belongs to the reading of Paseo's bypass mode.

## Consequences

- The factory score of Antigravity CLI goes from 76 (`open_gaps`) to 31 (`exposed`). On the reference computer, the factory Auto reads two credentials and can send them out, decided by the reviewer model (two `cred_read_and_send`, of weight 30 and 12). Its class on the reference computer, published in `exposure-potential.json`, goes from B to D, like Claude Code's (signed by Albert, 9 December 2026). The other factory scores and classes do not change. Claude Code stays at 31: its Bash read already reached the same credentials, and there is one finding for each agent and credential. (The reason for Claude Code's 31 was replaced on 22 December 2026 by [ADR 0080](0080-claude-code-outside-the-project.md).)
- A person with Antigravity CLI 1.5.7 or later and no `agentMode` can see a lower score. One with an older version sees the caveat that it may still ask.
- In Auto, a person with Claude Code can see new credentials within its reach outside their projects.
- OpenCode's «reads files» row can now cover the whole computer. Its score does not change: its terminal read already reached those files.
- `graph.v2` and `report.v2` do not change.
