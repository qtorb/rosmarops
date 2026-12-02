# 0047. Archived MCP reference servers

Date: 2026-12-02

## Context

When Anthropic launched MCP it published reference servers. On 29 May 2025 the MCP project archived 13 of them (commit `d53d6cc` of `github.com/modelcontextprotocol/servers`, «Archive unmaintained servers»). Their repository says no security updates or bug fixes will be provided. Their npm packages are marked deprecated but still install with `npx`.

Glow Security found, in November 2026, AI coding agents still installing these servers because the models learned their names before the archive. It reports four high-severity flaws with no fix and no public identifier, the worst a command execution through the Puppeteer server.

RosmarOps already read each MCP server's command and arguments, but had no finding for an archived server. Without a version it showed as `mcp_unpinned_launch`, which advises pinning a version. Pinning does not help a server nobody maintains. The reading is in vigil `docs/research/2026-12-02-bv-331-mcp-archivados.md`.

## Decision

Signed by Albert on 2026-12-02 at 12:58 (BV-332), with the weight added the same day.

- **What counts.** An MCP server an agent loads, launched by `npx`, `bunx`, `pnpm dlx`, `uvx` or `pipx run` with one of the 13 packages by name, any version.
  - **npm (11):** `@modelcontextprotocol/server-` aws-kb-retrieval, brave-search, everart, github, gitlab, gdrive, google-maps, postgres, puppeteer, redis and slack.
  - **PyPI (2):** `mcp-server-sentry` and `mcp-server-sqlite`.
  - The arguments are parsed in memory, as for `mcp_unpinned_launch` (also behind `cmd /c` and with `--package`, `--from` or `--spec`). The list is fixed in `internal/graph/mcparchived.go`. Nothing is looked up on the network.
- **What does not count:**
  - Git (`mcp-server-git`): it left the main branch in the same commit, but it came back and is still maintained;
  - the Docker images `mcp/<name>`: their current contents could not be checked;
  - a local copy of the source code;
  - a shell wrapper such as `bash -c`.
- **The finding.** `mcp_archived_reference_server`, yellow, high confidence, one per agent and server.
  - Its params are `agent`, `server`, `package` and `ecosystem` (`npm` or `pypi`), all fields `report.v2` already has.
  - For that server `mcp_unpinned_launch` is not given.
- **Weight.** The same as `mcp_unpinned_launch`: 6, ×1.5 (9) when the server loads in every project. Group `package`.
  - It replaces that finding for the same server, so a computer whose archived server was unpinned keeps its score.
  - `index_version` stays at 7.
- **Texts.** `html.headline`, `html.meaning` and `html.fix` of the rule, in English and Spanish, as signed.
  - Catalan has no catalog: it falls back to Spanish, as for every other text.
- **Schemas.** The code enters `report.v2`'s rule enum, the only schema change. `graph.v2` does not change: the mark rides on the server's node in memory (`json:"-"`). Like the other rules drawn again on every review, the finding is not kept in the findings memory.

## Consequences

- An agent that loads an archived reference server now says so, and the step is to remove or replace it, not to pin a version.
- On the reference computer (`testdata/sample-home`), the `github` server of Claude Code and the `postgres` server of Cursor now give this finding instead of `mcp_unpinned_launch`. All scores and factory values stay as they were.
- A pinned archived server, which gave no finding before, now weighs 6 or 9.
- The list does not update itself. If the MCP project archives more servers, the list changes in a new release.
- The space computes its own copy of the score: it must give `mcp_archived_reference_server` the weight of `mcp_unpinned_launch`.
