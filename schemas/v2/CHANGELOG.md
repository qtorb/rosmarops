# Changelog of the v2 schemas

Changes to the schemas in this folder that keep their version: the values an enum accepts grow, and a reader of the earlier file still reads every file written before. A change that removes or renames a value, or a field, makes a new version.

## report.v2

- **2026-12-09** (0.24): the rule enum adds `opencode_browser_available`, the OpenCode desktop app's built-in browser has been used and OpenCode's configuration does not deny it to the agent ([ADR 0053](../../docs/decisions/0053-opencode-browser-available.md)). `schema_version` stays 2. The embedded copy in `internal/schemas/v2/` is the same file.
- **2026-12-06** (0.23): the rule enum adds `wallet_reachable`, an agent that can read a desktop wallet's folder without asking ([ADR 0049](../../docs/decisions/0049-payment-and-wallet-keys.md)). `schema_version` stays 2. The embedded copy in `internal/schemas/v2/` is the same file.
