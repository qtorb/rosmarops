# 0065. Where text reaches each agent

Date: 2026-12-14

## Context

The report says what each agent can do: read, write, run, send, change other agents. It did not say who can put text in front of an agent. Any text an agent takes as context can carry instructions: its instructions files, its skills, its memory, its past conversations, what connected services return and what comes from the web. Whoever writes that text can steer the agent. Until 0.25 the report showed some of this only through findings (`foreign_agent_instructions_writable`, `mcp_shared_memory`) and never in one place per agent.

## Decision

Decided by Albert: the proposal on 8 Dec 2026, the design on 13 Dec 2026 (A yes, B (b), C yes, D yes, E yes).

- **The block.** In each evaluated agent's detail in «How your agents work», below its other blocks, «Where text reaches it from»: six rows (its instructions, skills, memory, past conversations, knowledge from connected services, web pages and other outside text) and three columns (Reads it, Who can write it, Related finding). It adds no finding and no weight: a row links to findings that already exist.
- **«Only you» is earned.** «Only you» only when no other evaluated agent has a write edge to the row's resources. With agents detected and not evaluated, «Only you, among the agents RosmarOps evaluates». When a source inside an agent's configuration folder could not be read, that agent's write edges may be missing, so «Cannot be known from your disk». Missing data never gives «Only you».
- **No file means no.** For the products whose files of a row RosmarOps looks for, no file on disk means «No»: the agent has none to read today. For the others the row says «Cannot be known from your disk».
- **Past conversations are a new resource (B (b)).** `agent_history` joins `graph.v2`'s resource type enum (`schema_version` stays 2). One node per history whose path is in its maker's own code or documentation: Claude Code (`<config>/projects`), Codex (`CODEX_HOME/sessions`, `rollout-*.jsonl` and `.jsonl.zst`), Grok Build CLI (`GROK_HOME/sessions`), OpenCode (`opencode.db` in its data folder, `XDG_DATA_HOME` or `~/.local/share`) and Hermes Agent (`state.db` and `sessions/`, in each profile). Only metadata: existence, number of files and size, through `os.Lstat` and folder listings. No history is ever opened. Cursor, Antigravity and Continue have no verified path and no node.
- **Writing another agent's history counts as writing its instructions.** A write edge from one agent to another's history gives `foreign_agent_instructions_writable`, like memory (BV-351 §3); a history written by its own agent gives nothing. This can lower the score of a computer with histories that other agents can write.
- **Reading another agent's history is not a finding.** Grok Build CLI continues Claude Code's and Codex's sessions by default (`[compat.<vendor>] sessions`, read from its configuration); Codex continues Claude Code's with `/import`. Those owners show as writers on the reader's row.
- **When a history is read back.** «When you resume a session» for Claude Code, Codex, Grok Build CLI and OpenCode. Hermes Agent loads it on every turn of its messaging gateway and through `session_search`, so «Yes».
- **Outside text (A, C).** A closed list of MCP servers that bring outside text, kept in memory like `ExternalAction` and never written to `graph.v2.json`: Fetch, Brave Search, Exa, Tavily, Firecrawl, Perplexity, Playwright MCP, Chrome DevTools MCP, Browserbase, Microsoft 365 Mail and Work IQ; the catalog's GitHub and Slack entries are marked too; the archived Brave Search, Puppeteer, GitHub and Slack reference servers are marked and keep their archived warning. Each entry carries its official source. Gmail is not marked until its remote server has a source. The agents' own web tools come from the network rules already read: Claude Code's WebFetch and WebSearch (not its sandbox's network rules, nor its built-in documentation domains), Codex's `web_search` (one more key of the `config.toml` already read; factory on), Grok Build CLI's web tools and their deny switches. A value that is the product default says «(factory setting)».
- **Connected services.** The catalog's servers with an external action: «Whoever can write in {service}». A server the catalog does not recognise makes the row «Cannot be known from your disk» rather than «No».
- **`report.v2` (D).** `agents_overview[].context_surfaces[]`, enums and ids only: `surface`, `reads`, `factory`, `writers[]` (`kind`, `agent_id`, `service`, the catalog id) and `finding_ids`. `factory` and `writers[].service` carry the «(factory setting)» mark and the service of «Whoever can write in {service}». `schema_version` stays 2. `space-view.v1` does not change. The export for your AI adds one line per surface.
- **Texts.** The 23 `html.surfaces.*` English texts as signed. Spanish is Albert's.

## Consequences

- The block changes no score. The `agent_history` nodes can: a computer where an agent can write another agent's history gets a `foreign_agent_instructions_writable` location more. The sample computer (`testdata/sample-home`) has no histories, so its score and index do not change.
- The factory pass keeps the histories, as it keeps the memory files.
- A history an agent keeps somewhere else (a custom `CLAUDE_CONFIG_DIR` is followed; other relocations are not) is not found, and its row says «No».
- In 0.26 the block also goes on the map (BV-380), out of this decision.
