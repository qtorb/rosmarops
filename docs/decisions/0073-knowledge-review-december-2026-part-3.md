# 0073. The agent knowledge read again on 18 December 2026

Date: 2026-12-18

## Context

The last full review ([0057](0057-knowledge-review-december-2026-part-2.md)) set `ReviewedOn` to 14 December 2026, which the release check accepts until 21 December. [0072](0072-claude-code-custom-headers-helper.md) moved Claude Code's file to 18 December for `customHeadersHelper` and set `ReviewedOn` to 18 December. This review reads every other file against the official changelogs and documentation published since 10 December, so that the date says what was read.

## Decision

Proposed for Albert's decision (CTO-95). Only official sources: each product's own changelog and documentation.

- **What was read.** The Observatory's changelog texts from 10 to 17 December 2026 for every product the knowledge covers, and the official page behind each change that could touch a value:
  - Claude Code 2.1.345 to 2.1.352 (sandbox settings, the prompt after auto mode blocks an action, `xargs` no longer covered by `Bash(rm *)` rules, hook attachments, MCP events, deny and ask rules on one MCP tool parameter, `pluginRedirects`): no default value changes. `customHeadersHelper` (2.1.341) is in 0072 and is not repeated here.
  - GitHub Copilot CLI 1.0.125 to 1.0.128: the knowledge covers the VS Code agent, not the CLI; no value changes.
  - Grok Bot 1.11.1 and 1.11.3 (purchase approval from the chat, fewer workspace writes flagged by Auto-review, a OneNote connector): no value changes.
  - OpenCode 2.6.3 (credentials of the web interface): no value changes.
  - Cursor, Cline, Codex, Gemini CLI, Grok Build, Antigravity CLI, Hermes, Kilo Code and Claude Desktop: no changes published in those days. The MCP catalog, the startup files and the orchestrators keep their sources.
- **Grok Bot.** Its documentation can now be read (docs.grok.com):
  - `cloud_auto_review_default` keeps its value and is now verified: «Auto Review is on by default» (approvals-security-and-privacy), and it checks «shell commands, connector calls, computer use, routine changes, and starting Cloud Agents» (security), so it is not limited to the cloud computer. Its source is now the documentation page.
  - `cloud_connectors` keeps its value. Release 1.2.3 lets each connector tool be Always allow, Auto-review, Needs approval or Blocked, and «No access by default» holds for the accounts and apps the Bot is given; no official page says which of the four values a newly connected tool starts with, so it stays not verified on 18 December 2026.
  - Its file and `GrokBotVersion` move to 18 December 2026.
- **The routines sentence.** The window says that Grok Bot's routines have no setting of their own and that their approvals expire after 30 minutes (catalog `gp.bot.use.tasks`). No official page shows an approval setting that belongs to a routine: the documentation describes the same Auto-review and Custom rules for routines, enforceable by an Enterprise admin, and lists «the approval boundary» as something to write when creating one. The sentence is not shown to be wrong and is not changed.
- **The date.** `ReviewedOn` stays at 18 December 2026, as 0072 set it. The release check allows a release up to 7 days after it.

## Consequences

- No value, approval, score or class changes. No new text, finding code or schema.
- The report says «Agent knowledge reviewed on 18 DEC 2026», as with 0072.
- `graph.v2` and `report.v2` do not change.
