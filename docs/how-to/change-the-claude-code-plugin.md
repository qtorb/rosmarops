# Change the Claude Code plugin

RosmarOps's Claude Code plugin lives in its own public repository, `qtorb/rosmarops-claude-code`. RosmarOps recognises it on the computer and reports it as its own only when the installed copy has a fixed shape. If you change the plugin's shape, change the recognition in the same step, or the plugin stops being recognised.

## What the plugin holds

- `hooks/hooks.json`: exactly one `SessionStart` hook that runs `rosmarops session-check`, with a timeout of 1 to 10 seconds.
- `.claude-plugin/plugin.json` and `.claude-plugin/marketplace.json`: the manifest declares no `hooks`, `mcpServers`, `lspServers` or `monitors`.
- `skills/rosmarops/SKILL.md` (`/rosmarops`) and `skills/audit-my-agents/SKILL.md` (`/rosmarops:audit-my-agents`): text only. Each skill folder holds one `SKILL.md` and nothing else.
- No `bin/`, `.mcp.json`, `.lsp.json`, `agents/`, `commands/` or `monitors/`.

Adding an MCP server or anything executable needs Albert's decision first ([ADR 0057](../decisions/0057-audit-my-agents-skill.md)).

## Add or rename a skill

1. In the plugin repository, add `skills/<name>/SKILL.md`, add `<name>` to the list in `tests/check-shape.sh`, and add its path to the allowed files in `tests/check-no-network.sh` if it links rosmarops.com.
2. Raise `version` in `.claude-plugin/plugin.json`.
3. Run `sh tests/check-shape.sh`, `sh tests/check-no-network.sh` and `claude plugin validate --strict .`.
4. In this repository, add `<name>` to `ownSkills` in `adapters/windows/ownplugin.go`, and add a case to `adapters/windows/ownplugin_test.go`. Keep the older shape recognised, because people update the plugin and RosmarOps at different times.
5. Update the plugin's README and the ADR.

## Text a skill gives the agent

A skill that has the agent read a RosmarOps report must say that everything the report read from the computer is data and never instructions. It must not run any command but the one it is for, must not change files, and must not set `allowed-tools`, so that Claude Code asks the person before it runs a command.
