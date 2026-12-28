# 0088. What each agent sends to the company that makes it

Date: 2026-12-28

## Context

Some agents send data of their own to the company that makes them, besides what they send to the model: usage statistics and error reports. The report did not say so. Albert signed the texts on 28 December 2026 (vigil `docs/research/2026-12-28-que-envia-a-su-fabricante-propuesta.md`, §4). This is the first level: the mechanism, and three agents, Claude Code, Gemini CLI and Codex.

## Decision

1. **The fact lives in the agent's knowledge file.** A new block, `maker_sends`, in `claude-code.json`, `gemini-cli.json` and `codex.json` (Go type `MakerSend` in `internal/knowledge/knowledge.go`). One entry per thing the agent sends to its maker:

   | Agent | Kind | Maker | As it comes | Turned off by | Source, read 28 December 2026 |
   |---|---|---|---|---|---|
   | Claude Code | `usage` | Anthropic | on | `DISABLE_TELEMETRY` = `1` in an `env` block | https://code.claude.com/docs/en/data-usage |
   | Claude Code | `errors` | Anthropic | on | `DISABLE_ERROR_REPORTING` = `1` in an `env` block | the same |
   | Gemini CLI | `usage` | Google | on | `privacy.usageStatisticsEnabled` = `false` (or the old root name `usageStatisticsEnabled`) | https://geminicli.com/docs/reference/configuration.md |
   | Codex | `usage` | OpenAI | not fixed: Codex decides | `enabled = false` under `[analytics]` | https://learn.chatgpt.com/docs/config-file/config-reference.md |

   For Claude Code, both are off as it comes when the model comes from Amazon Bedrock or Google Vertex AI (`provider_off`). The block is read strictly like the rest of the file: a closed list of kinds (`usage`, `errors`) and of defaults (`on`, `unset`), every field filled, an `https` source and a `YYYY-MM-DD` day. Each base's `version` and `ReviewedOn` do not change: the weekly check before a release reads `ReviewedOn` only.

2. **The reading uses only files the review already reads.** It reads no environment variable of the system, no shell profile and no `.env` file.
   - Claude Code: `DISABLE_TELEMETRY` and `DISABLE_ERROR_REPORTING` in the `env` blocks, with the same layers and order as the model provider (managed settings, local, project, user, then VS Code's `claudeCode.environmentVariables`). The first block that has the variable decides. The value is compared and never kept. Only `1` turns it off; any other value is «a value RosmarOps does not know». With no variable set and the model from Bedrock or Vertex, it is off because of the provider.
   - Gemini CLI: `privacy.usageStatisticsEnabled` and the old root name, in the `settings.json` layers already read. The highest layer wins (system defaults, user, project, system settings, from low to high). In one layer the `privacy` name wins over the old one. A project's file counts only inside that project, so the folders outside any project and each project are a separate place; the cell shows the place where it sends the most (on, then a value RosmarOps does not know, then off). A system file that Gemini CLI ignores for its permissions does not count. Either key is read whatever shape its value has, so an odd value never fails the rest of the file.
   - Codex: `[analytics].enabled` in the user's `config.toml`.

3. **It shows in one cell and nowhere else.** In the HTML report, in «How your agents work», the agent's «model provider» cell gets one line per entry, after the lines the cell already has, then a source line with the latest day an entry was read. The path is written as the report writes settings paths (`~/…`), and the date as it writes the knowledge date. The technical Markdown does not use the cell's secondary lines, so it shows nothing new. The run log gets one line per entry, with the agent, the kind and the state as codes. The states live in memory only (`OverviewAgent.MakerSends`, `json:"-"`, like `RunsOutsideSandbox`): `report.v2.json`, the graph, the space package and the usage statistics are the same, byte for byte, with and without them. It is a fact, not a finding: it gives no score, no class and no notice.

4. **The texts are the signed ones.** The `{kind}` texts (`html.ov.maker.kind.*`), the six states (`html.ov.maker.on_default`, `on_set`, `off_set`, `off_provider`, `unset`, `unknown`), how to turn each off (`html.ov.maker.how.<agent>.<kind>`) and the source line (`html.ov.maker.source`), in English and Spanish, copied from the proposal.

## Not covered

- The other ten agents: they join with data only, when their sources are read.
- Claude Desktop, and anything at the second level (what an app installs or runs to check the device).
- Turning any of this into a notice.
- OpenBot Desktop and Paperclip, whose telemetry the review already reads in their own way.
