# 0081. The agent knowledge read again on 23 December 2026

Date: 2026-12-23

## Context

`ReviewedOn` was 18 December 2026 ([0073](0073-knowledge-review-december-2026-part-3.md)), which the release check accepts until 25 December. Version 0.27 needs a new review. This one reads every file of `internal/knowledge/` against the official sources as they are on 23 December, and what each product published since 17 December.

## Decision

Proposed for Albert's decision (CTO-100). Only official sources: each product's own documentation, changelog and source code at its latest tag.

- **No value changes in this review.** No approval, scope, score, class, finding code, text or schema changes. Each file records what was read today in its `verified` texts, and each product's version moves to 23 December 2026, except Claude Code's.
- **Claude Code.** Its file is not changed here. What it says about reading outside the working directories was read on 22 December and is in ADR 0080, which arrives with its own pull request. The changelog from 2.1.352 to 2.1.356 was read: 2.1.354 sends local files to connectors, after a question before the first file to each one, and no default this file records changes.
- **Sources that moved.**
  - Grok Build (ex Cursor): cursor.com/docs now redirects to docs.grok.com/build/agents-window, with the same sentences. The file keeps the cursor.com addresses, which still open, and says where they lead.
  - Kilo Code: read at v7.11.2. The default block is at lines 136 to 158 of `agent.ts`, not 119 to 136; the links now say so.
  - OpenCode: `packages/opencode` no longer exists in version 2. Every entry now cites `packages/schema/src/agent.ts` at v2.6.7.
  - Hermes Agent: read at v1.0.8. Three cited files moved; the links stay on the pinned commit and each entry says where the code is now.
  - Grok Bot: the advice on local execution moved to another page, and the connectors page now names Grok Build's connector backend.
  - GitHub Copilot: the setting for more read folders is now `github.copilot.chat.additionalReadAccessPaths`.
- **Now verified.** Antigravity CLI's documentation opens again. `network_request_review` and `mcp_request_review` are verified as written.
- **Read, different from the value, and left for the owner.** The file says what was read and keeps the value:
  - Codex 0.180.0 (23 December): a session in `workspace-write` with no reviewer set now sends its approvals to an automatic reviewer, not to the person. Codex's own configuration reference still says the terminal uses the person.
  - Antigravity CLI in Auto, its default mode since 1.5.7: reads outside the workspace are approved since 1.5.14, some edits outside it are approved, and commands run in its sandbox without asking.
- **Still not verified.** GitHub Copilot's `read_workspace`, `write_outside` and `write_workspace`, and the value a newly connected tool starts with in Grok Bot. Each says what was tried.
- **Not changed.** The MCP catalog, the startup files, the orchestrators and Paperclip keep their text. Their sources were read at each project's latest tag (Paseo v0.22.4, Claude Squad v1.0.20, Orca v1.4.320, Paperclip v2026.1221.0) and every cited default is still there.
- **The date.** `ReviewedOn` is 23 December 2026. The release check allows a release up to 7 days after it.

## Consequences

- The report says «Agent knowledge reviewed on 23 DEC 2026».
- `knowledge_version` in the graph and the report changes with the product versions. Scores, findings and texts do not.
- `graph.v2` and `report.v2` do not change.
