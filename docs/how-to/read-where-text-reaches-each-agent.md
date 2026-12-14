# Read where text reaches each agent

Each evaluated agent's detail in «How your agents work» ends with «Where text reaches it from». It lists six places the agent takes text from as context, whether it reads each one, and who can write that text. Whoever writes it can put words in front of the agent. The table does not say whether the model would follow them, and it changes no score. The decision behind it is [ADR 0065](../decisions/0065-where-text-reaches-each-agent.md).

## Reading the table

| Row | What it is | «Reads it» |
|---|---|---|
| Its instructions | `CLAUDE.md`, `AGENTS.md`, `GEMINI.md`, rules files | «Yes» when a file exists, «No» when none does |
| Skills | `SKILL.md` folders, the user's, the project's and the shared ones | the same |
| Memory | what the agent writes for itself, and a memory server it shares | «Yes»; «No» for Claude Code with `autoMemoryEnabled` false |
| Past conversations | the history the agent loads back | «When you resume a session»; Hermes Agent «Yes» |
| Knowledge from connected services | MCP servers the catalog knows, such as Notion or Linear | from who approves the server's tools |
| Web pages, searches and other outside text | the agent's own web tools, and MCP servers that fetch, search or browse | from the rule that allows them; «(factory setting)» when nobody changed it |

«Who can write it»:

- **Only you.** RosmarOps evaluated every agent on the computer and none can write these files.
- **Only you, among the agents RosmarOps evaluates.** Some agent was found and not evaluated; it might.
- **{agents} too.** These agents can write them: a write edge in the graph, or, for past conversations, an agent whose sessions this one continues (Grok Build CLI continues Claude Code's and Codex's; Codex imports Claude Code's).
- **Whoever can write in {service}.** Anyone who can add a page, a message or an issue there.
- **Anyone, from the internet.** The agent reads the web. This is not a finding: it matters when the same agent can also reach a key or act without asking you.
- **Cannot be known from your disk.** Something RosmarOps needed was not readable, or the agent keeps that text where RosmarOps does not look.

«Related finding» links to findings that already exist, such as «Another agent can change its instructions» or a shared memory.

## Where it comes from

- `internal/rules/surfaces.go` builds the rows from the graph and the findings already made (`OverviewAgent.ContextSurfaces`). It never opens an instructions file, a memory or a history.
- `adapters/windows/history.go` finds the past conversations from their metadata only (`HistoryStat`, `HistoryWalk`): how many files and their size.
- `internal/graph/alwayson.go` adds them as `agent_history` resources; `internal/graph/infer.go` gives them write edges like memory.
- `internal/knowledge/mcp_catalog.json` marks the servers that bring outside text: `brings_outside_text` on a catalog entry, or an entry of the `outside_text` list. Both stay in memory (`Node.OutsideText`).
- `internal/report/html_surfaces.go` draws the block; `internal/report/ai.go` writes one line per row in the export for your AI.
- In `report.v2.json`: `agents_overview[].context_surfaces[]`, enums and ids only.

## Adding a server that brings outside text

1. Find its official source: the maker's repository or documentation, at a fixed version.
2. Add an entry to `outside_text` in `internal/knowledge/mcp_catalog.json` with `id`, `service`, `verified`, `source`, `brings_outside_text: true` and a way to recognise it (`packages`, `images`, `remote_urls` or `url_suffix`). Mark it `archived` if its maker archived it. If the server is already a catalog entry, set `brings_outside_text` and `source` there instead.
3. Bump the catalog's `version`, and add a case to the catalog tests.
4. `go test ./internal/knowledge/ ./internal/graph/ ./internal/rules/`.

## Adding an agent's past conversations

Only when the path is in the maker's own code or documentation. Add it in `readHistory` (`adapters/windows/history.go`) with the source in the comment, add the product to `historyReads` and `lookedFor[SurfaceHistory]` in `internal/rules/surfaces.go`, and extend `TestReadAlwaysOnHistory`.
