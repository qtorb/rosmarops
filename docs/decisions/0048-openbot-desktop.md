# 0048. OpenBot Desktop

Date: 2026-12-04

## Context

OpenBot Desktop is CopilotKit's desktop app. It runs «Bots» with the Claude Agent SDK inside its own containers. It does not start the agents installed on the computer, and it asks before a Bot runs a command on the computer unless the person chose «Always allow in this folder». The reading is in vigil `docs/research/` (BV-324) and was made on CopilotKit/OpenBot at commit `5e5bf0b`, read as data and never run.

Three things it leaves on the computer matter to the person:

- it sends usage data (errors, hangs, updates, available memory) to CopilotKit unless they turn it off;
- its browser extension talks to the app through a native messaging host, and can record what the person does in that browser;
- the folders where a Bot may run read-only commands without asking again.

## Decision

Decided by Albert (BV-327).

- **What RosmarOps reads.** In OpenBot's configuration folder `ai.copilotkit.openbot.desktop` (`%APPDATA%`, `~/Library/Application Support`, or `$XDG_CONFIG_HOME` / `~/.config`):
  - `usage-data.json`: only its `share` boolean. Missing, unreadable or without it, OpenBot shares, and so RosmarOps says it shares.
  - `host-command-approvals.json`: only the number of entries in `folders`. Neither the Bot nor the folder is kept. An unreadable file counts as empty, as OpenBot does, and the failed read is reported as a source not read.
- **The browser link** is found by the native host manifest `ai.copilotkit.openbot.recorder.json`, whose existence only is checked (it is never opened):
  - Windows: the one file in `%LOCALAPPDATA%\OpenBot\recorder\`, for each of Chrome, Edge and Chromium whose `User Data` folder exists. OpenBot points each browser at that file with a registry key; RosmarOps does not read the registry.
  - macOS: in each browser's `NativeMessagingHosts` folder.
  - Linux: not detected.
- **What it never opens:** the vault in `~/OpenBot/.secrets`, the `.env`, the model token files, the engine's disk, the system keychain, the registry. A trust test checks the reader names none of them.
- **The graph.** An `orchestrator` node named «OpenBot Desktop», with no `launches` edge. `graph.v2` does not change.
- **The findings.** Three, yellow, weight 0 like every orchestrator rule, group `agent_config`:
  - `openbot_usage_data_on`;
  - `openbot_browser_link`, one per browser; the browser's name rides in `target_agent`, a field `report.v2` already has;
  - `openbot_host_commands_allowed`, with `count` the number of allowed entries.
- **Texts.** `html.headline`, `html.meaning` and `html.fix` of each rule, in English and Spanish, as signed. Catalan falls back to Spanish.
- **Not in «Your orchestrators».** The card is built from `launches` edges; OpenBot Desktop is named only in its findings in this release.
- **Schemas.** The three codes enter `report.v2`'s rule enum, the only schema change.

## Consequences

- A computer with OpenBot Desktop shows it in the report with up to three findings. No score changes and the index stays at version 7: the three weigh 0.
- On Linux the browser link is not reported.
- The usage statistics (`usage.v1`) do not carry OpenBot or its findings: their lists of agents and codes are closed.
- If OpenBot changes where it keeps these files or what they hold, the reader changes in a new release.
