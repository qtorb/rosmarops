# 0060. Codex's remote MCP servers

Date: 2026-12-13

## Context

RosmarOps read each `[mcp_servers.<id>]` of Codex's `config.toml` with its `command`, `args`, `env`, `http_headers` and `enabled`, but not its `url`. A remote server configured in Codex therefore had no origin and no `sends_to` edge, was not recognised in the catalog of external services (Stripe, GitHub, Home Assistant…), and did not count as remote. Claude Code, Cursor and the other clients already read their servers' address.

Codex's MCP settings were read from Codex's code (openai/codex 6837a0f, `codex-rs/config/src/mcp_types.rs`, `McpServerTransportConfig` and the conversion from the raw entry). Its documentation page (`developers.openai.com/codex/mcp`) could not be reached from the environment where this was built.

- An entry with a `command` is a stdio server; Codex refuses it if it also sets `url`, `bearer_token_env_var`, `http_headers` or `env_http_headers`.
- An entry without a `command` and with a `url` is a streamable HTTP server. Codex has no other remote transport: there is no SSE and no `transport` or `type` field.
- `bearer_token_env_var` is the name of the environment variable that holds the token; Codex sends it as `Authorization: Bearer <token>`. `env_http_headers` maps a header to the name of the variable that holds its value. `http_headers` holds header values in clear. `bearer_token`, a token in clear, is refused by Codex for both transports.

## Decision

Decided by Albert (BV-378).

- RosmarOps reads `url` of an entry without a `command`, and only then. It goes to the shared MCP pipeline as the server's address with the `http` transport, as for Claude Code and Cursor. The address is kept in memory only: the graph gets the origin (scheme, host and a non-default port) and a salted `destination_ref`, never the path, the query or the address in full.
- An entry with a `command` is read as before: its transport stays empty and its `url`, which Codex refuses, is not read. A local bridge (`npx mcp-remote <url>`) keeps its address in `args`, as before.
- `http_headers` values are, as before, credentials the server receives, by fingerprint only.
- `bearer_token_env_var` and `env_http_headers` add no credential (Albert, 13-12, with no schema change). They only name environment variables, and RosmarOps does not read the person's environment, so there is no value to fingerprint. Showing «this server receives the variable X» would need a credential without a fingerprint, which graph.v2 does not have. A `Bearer ${TOKEN}` header in Claude Code is skipped the same way.
- `bearer_token` is not read: Codex refuses it.

## Consequences

- A remote MCP server in Codex now gets the same checks as in Claude Code and Cursor: its destination, the catalog (for example `mcp_external_action` for Stripe) and the rules that look at remote servers. A Codex user with a remote server in the catalog can see a new finding, and their Codex score can go down.
- Servers with a command give the same result as before; no reference score changes.
- Tests: `TestReadCodex_RemoteMCPServerURL` (the reader), `TestCodexRemoteMCPServers` (the catalog, the `sends_to` edge, the header credential, and the address in neither the graph nor the report) and `TestNoCodexRemoteMCPSecretInOutputs` (the binary's run: no file it writes holds the path, the query or the header token).
