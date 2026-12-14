# Changelog of the v2 schemas

Changes to the schemas in this folder that keep their version: the values an enum accepts grow, and a reader of the earlier file still reads every file written before. A change that removes or renames a value, or a field, makes a new version.

## report.v2

- **2026-12-14** (0.25): each entry of `agents_overview` can carry `context_surfaces`, «Where text reaches it from»: up to six rows with `surface`, `reads`, `factory`, `writers` (`kind`, `agent_id`, `service`) and `finding_ids`, enums and ids only ([ADR 0065](../../docs/decisions/0065-where-text-reaches-each-agent.md)). Optional, so a file without it is still valid. `schema_version` stays 2. The embedded copy in `internal/schemas/v2/` is the same file.

- **2026-12-09** (0.24): the rule enum adds `opencode_browser_available`, the OpenCode desktop app's built-in browser has been used and OpenCode's configuration does not deny it to the agent ([ADR 0056](../../docs/decisions/0056-opencode-browser-available.md)). `schema_version` stays 2. The embedded copy in `internal/schemas/v2/` is the same file.
- **2026-12-09** (0.24): the rule enum adds `mcp_shared_memory`, the same memory server, with the same store, loaded by two agents or more ([ADR 0054](../../docs/decisions/0054-shared-memory-server.md)). `schema_version` stays 2. The embedded copy in `internal/schemas/v2/` is the same file.
- **2026-12-09** (0.24): the recipient enum adds `openai_api` (OpenAI's API, Codex's default) and `local_server` (a model server on this computer, Ollama or LM Studio), for where Codex sends what it reads ([ADR 0053](../../docs/decisions/0053-codex-model-recipient.md)). `schema_version` stays 2. The embedded copy in `internal/schemas/v2/` is the same file.
- **2026-12-06** (0.23): the rule enum adds `wallet_reachable`, an agent that can read a desktop wallet's folder without asking ([ADR 0049](../../docs/decisions/0049-payment-and-wallet-keys.md)). `schema_version` stays 2. The embedded copy in `internal/schemas/v2/` is the same file.

## graph.v2

- **2026-12-14** (0.25): the resource type enum adds `agent_history`, an agent's past conversations, with `configures`, `file_count` and `total_bytes` as `agent_memory` ([ADR 0065](../../docs/decisions/0065-where-text-reaches-each-agent.md)). `schema_version` stays 2. The embedded copy in `internal/schemas/v2/` is the same file.
