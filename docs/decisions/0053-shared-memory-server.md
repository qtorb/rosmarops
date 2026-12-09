# 0053. The same memory server in two agents or more

Date: 2026-12-09

## Context

Some MCP servers keep what an agent saves and give it back to any agent that connects to the same store: a memory. When two agents load the same memory, what one saves the others read as context. If someone tricks one of them, through a web page, an issue or a file it reads, it can leave notes the others will follow. Until 0.24 RosmarOps saw each server on its own and never said that two agents shared one.

## Decision

Decided by Albert (BV-354).

- **The rule.** `mcp_shared_memory`, new in `report.v2`'s rule enum (`schema_version` stays 2). One finding per shared store, with every agent that loads it; at least two different agents. Yellow, weight 6, as `foreign_agent_instructions_writable`; it weighs on every agent that shares the store. The index goes to version 9, with weight 0 before it. Group «agent instructions», family «Between your agents». It proposes no settings change: its step is its own sentence.
- **The closed list v1.** How each server is recognised and what says two of them are the same store:

  | Server | Recognised by | Compared |
  |---|---|---|
  | Memory (MCP project) | npm `@modelcontextprotocol/server-memory`, image `mcp/memory` | `MEMORY_FILE_PATH`; unset in both counts as the same |
  | Basic Memory | `basic-memory` | `BASIC_MEMORY_HOME`; unset is `~/basic-memory` |
  | Qdrant | `mcp-server-qdrant` | `QDRANT_URL` or `QDRANT_LOCAL_PATH`, and `COLLECTION_NAME` |
  | Neo4j Memory | `mcp-neo4j-memory`, image `mcp/neo4j-memory` | `--db-url`, else `NEO4J_URL`, else `NEO4J_URI`; unset is the default address |
  | OpenMemory (local) | a URL on `localhost:8765` with the path `/mcp/<client>/sse/<user>` or `/mcp/<client>/http/<user>` | host, port and the user of the path |
  | Supermemory | `mcp.supermemory.ai` | the host |
  | Zep | `api.getzep.com` | the host |

  Sources and their versions are in `internal/graph/sharedmemory.go`. A server's variable is read from its `env`, or from `-e NAME=value` when it runs in a container. Graphiti and Mem0's cloud service are outside v1 until they are verified. OpenMemory left the mem0 repository on 29 Jul 2026; its path is taken from the last code published there.
- **What is compared, and how.** The values are compared in memory, keyed with the machine's salt, and never kept, written or shown. An address is reduced to scheme, host, port and path: its user and password and its query are dropped. A password, a key or a token is never compared.
- **Supermemory and Zep.** The same host does not prove the same account, so their «What it means» says «If they use the same account».
- **Texts.** The headline, «What it means» (and its remote variant) and the step, in English and Spanish, as signed. `{agents}` is the list of agents joined in the page's language. In `report.v2`, `params.agent` is the first agent and `params.target_agent` the others, separated by «, »; `params.service` is the server's code.
- The findings memory does not track this rule: it is derived again each run.

## Consequences

- An agent that shares a memory with another loses up to 6 points; the factory scores do not change.
- A memory server reached through a local bridge (for example `mcp-remote` to Supermemory) is not recognised.
