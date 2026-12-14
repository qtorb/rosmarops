# 0057. The agent knowledge read again in December 2026, part 2

Date: 2026-12-14

## Context

[0055](0055-knowledge-review-december-2026.md) applied the first half of the December review and left out the date of the review (`ReviewedOn`). Two files were still to be read against their sources: the catalog of known MCP servers (`mcp_catalog.json`, last read on 30 October 2026) and the shell and login startup files (`startup-files.json`, last read on 16 November 2026). Some entries of other files could not be confirmed because their sources are blocked from the environment where the review is made, or only the start of their changelog note is kept.

## Decision

Decided by Albert (BV-364, signed 9 December 2026), after the reading of 9 December 2026 and a short review of the Observatory's changelog texts from 10 to 14 December 2026 (Cursor, Antigravity, Grok Build and Grok Bot), which changed no value.

- **MCP catalog.** Six values come from the servers' official repositories, read on 9 December 2026:
  - GitHub's remote `https://api.githubcopilot.com/mcp/insiders`;
  - Square's `https://mcp.squareup.com/sse`;
  - Supabase's package `@supabase/mcp-server-supabase`;
  - Notion's package `@notionhq/notion-mcp-server` and image `mcp/notion`;
  - Sentry's command `sentry`;
  - Stripe's package `@stripe/mcp`, retired upstream but still found in older configurations with a Stripe secret key.

  Each entry's `verified` now says what was read: the date and the repository commit, or «not verified on <date>» with the source that was tried and why. Ten entries keep their values unverified.
- **Startup files.** zsh reads `~/.zshenv` in every instance, non-interactive ones such as `zsh -c` too, and a login shell reads `~/.zprofile` and `~/.zlogin` (zsh's manual, `Doc/Zsh/files.yo`). `~/.zshenv` and `~/.zlogin` are added on Linux and macOS, and `~/.zprofile` on Linux. The bash files and `~/.config/autostart/` keep their values, marked not verified.
- **Entries not verified.** They keep their value and say why in `verified`:
  - Grok Bot `cloud_connectors` and `cloud_auto_review_default`;
  - Antigravity CLI `shell_request_review`, `network_request_review`, `mcp_request_review` and `write_outside`, which depend on what its factory Auto decides;
  - GitHub Copilot `read_workspace` and `write_outside`;
  - Claude Code's `builtin_default_mode`, where two official sources disagree on which models get auto mode on Bedrock.
- **Not changed.** GitHub's `/mcp/x/<toolset>` addresses, its read-only switches (`GITHUB_READ_ONLY`, `X-MCP-Readonly`) and Cloudflare's per-product servers wait for a later reading.
- **The date.** `ReviewedOn` is 14 December 2026, the day of the last review. The release check allows a release up to 7 days after it.

## Consequences

- RosmarOps recognises more configurations of these MCP servers. A server it now recognises can raise a finding that it did not raise before. It still never opens the server or its tokens.
- An agent that can write `~/.zshenv`, `~/.zlogin` or, on Linux, `~/.zprofile` without a person reaches the computer's credentials, as it already did through `~/.zshrc`. RosmarOps only reasons about these paths: it does not open them.
- No factory score or class changes.
- The report says «Agent knowledge reviewed on 14 DEC 2026».
- `graph.v2` and `report.v2` do not change.
