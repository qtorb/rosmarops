# 0052. Reading OpenCode 2.x

Date: 2026-12-09

## Context

ADR 0027 read OpenCode with its 1.x model: the user's `opencode.json`, `opencode.jsonc` and `config.json`, each project's root files and `.opencode/`, then the managed folder; `permission` as a map where `"*"` applies first; `mcp.<name>` servers, with `{"enabled": false}` turning a lower one off.

OpenCode 2.x changed that model. RosmarOps read it at the latest release, anomalyco/opencode v2.5.0 (`e6b216fd`, 2026-12-09): `packages/core/src/config.ts`, `config/discovery.ts`, `config/normalize.ts`, `config/plugin/mcp.ts`, `config/plugin/policy.ts`, `managed-policy.ts`, `permission/policy.ts` and `util/wildcard.ts`. The reading behind this record is BV-349 (qtorb/rosmarops-vigil `docs/research/2026-12-09-bv-349-lectura-opencode-2x.md`).

Kilo Code (ADR 0027) is a fork of OpenCode 1.x and has not moved to 2.x.

## Decision

Asked for in BV-352. OpenCode is read with its 2.x model; Kilo Code keeps the 1.x reader unchanged.

- **Files, lowest precedence first:**
  1. the global folder: `opencode.json`, then `opencode.jsonc`. The folder is `OPENCODE_CONFIG_DIR` when set, otherwise `<xdg config>/opencode`. `config.json` is no longer configuration and is not read;
  2. `opencode.json(c)` in every folder from the disk's root down to the repository: the nearest wins;
  3. `.opencode/opencode.json(c)`, the same way, above every file of step 2;
  4. the managed folder's `opencode.json(c)` (unchanged: `/etc/opencode`, `/Library/Application Support/opencode`, `%ProgramData%\opencode`).

  A file above a repository is read once and applies to every repository below it. The global and managed folders never count as a project's folder.
- **Permissions.** A file's rules are, in order: its 1.x `tools` booleans, its `permission` keys in the order written, then its native `permissions` list. The last matching rule wins, across files too. `write`, `patch` and `apply_patch` are `edit`; `bash` is `shell`. A rule counts for a category when its pattern is universal (`*`); a narrower pattern does not change the category's decision. A malformed tool, rule or policy is skipped, as OpenCode skips it; an unknown action in `permission` still fails the file, as before.
- **Policies.** `policies` and `experimental.policies` are read in every file. A `tool.use` deny that covers every action of a category (`shell:*`, `edit:*`…) denies that category, unless a policy of higher precedence allows part of it. An `mcp.use` deny in the global or managed files removes that MCP server; a project's own `mcp.use` is not applied, which can only over-report. OpenCode lets the earliest-loaded managed policy win, and RosmarOps does the same.
- **MCP servers:** `mcp.<name>` and `mcp.servers.<name>` (the second wins); `disabled: true` turns a server off; `{"enabled": false}` alone no longer turns off a server of a lower file, because OpenCode 2.x drops that entry; a later file replaces a server whole; a numeric `mcp.timeout` is a setting, not a server, and does not fail the file.
- **Not read at rest**, reported under «What we could not read» with the existing reason `source_unsupported`:
  - the macOS managed preferences plist (`ai.opencode.managed.plist`), which OpenCode converts with `plutil`; RosmarOps only checks that it exists;
  - the project overlay folder (`<global folder>/project`), used only with the `project_overlay` flag; only checked that it exists.

  The session's variables (`OPENCODE_CONFIG`, `OPENCODE_CONFIG_CONTENT`, `OPENCODE_FLAGS`…) stay covered by the launch-flags assumption every OpenCode edge already carries. The remote documents (well-known and integrations) come over the network: RosmarOps does not read them and adds nothing for them.
- **Unchanged:** `graph.v2`, the rules, weights and texts, the factory scores (`TestR2FactoryScores`) and the index. No new reason code.

## Consequences

- An OpenCode setting in a parent folder of a repository, in `.opencode/` or in the 2.x formats (`shell`, `apply_patch`, `permissions`, `policies`, `mcp.servers`, `disabled`) now changes OpenCode's score where it did not.
- A server turned off only with `{"enabled": false}` in a higher file now stays on, as OpenCode runs it; a `config.json` in the user's folder no longer counts.
- Not adopted: OpenCode 2.5.0 moved its Windows managed folder to `ProgramData\opencode` on the system drive's root, found with `GetSystemWindowsDirectory`, instead of `%ProgramData%`. The managed folder's resolution is shared with Kilo Code, so it was left as it is.
