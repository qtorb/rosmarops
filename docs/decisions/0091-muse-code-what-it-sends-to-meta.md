# 0091. Muse Code read again, and what it sends to Meta

Date: 2026-12-29

Extends [0066](0066-muse-code.md) (Muse Code) and [0088](0088-what-it-sends-to-its-maker.md) (what each agent sends to the company that makes it).

## Context

Muse Code's knowledge was read on 13 December 2026, from version 1.4.28. Its pages were read again on 29 December 2026, from version 1.5.5 (vigil `docs/research/2026-12-29-lectura-CTO-115-segunda-entrega.md`). Two of them say what it sends to Meta and which settings key turns each one off. Albert signed the texts on 29 December 2026.

## Decision

1. **The knowledge is the one of 1.5.5.** Every source of `muse-code.json` now says Muse Code 1.5.5, read on 2026-12-29. Its `version` and `ReviewedOn` are 2026-12-29. The values do not change, so no score changes. The notes add three things:
   - writing a protected file such as `.mcp.json` asks for approval since 1.5.5;
   - `tools.web_search.mode` is `client` by default, which sends each search query to Meta's search service;
   - the «Always allow in this workspace» rules, the trust it remembers for each workspace and a project settings file are not on disk where RosmarOps can read them. Meta does not publish where they are. Nothing new is read from disk.

2. **A new kind, `training`.** The closed list of `maker_sends` kinds becomes `usage`, `errors` and `training`: the person's code and conversations, used for training. It is a Go constant and a check in `checkMakerSends`. No published JSON schema changes.

3. **Muse Code joins the table of 0088.**

   | Agent | Kind | Maker | As it comes | Turned off by | Source, read 29 December 2026 |
   |---|---|---|---|---|---|
   | Muse Code | `usage` | Meta | on | `telemetry.enabled` = `false` | https://dev.meta.ai/docs/muse-code/configuration |
   | Muse Code | `training` | Meta | not fixed: Muse Code decides | `contributor_mode_enabled` = `false` | https://dev.meta.ai/docs/muse-code/subscriptions |

   With the key or the file missing, `usage` is on as it comes and `training` is «nothing is set». `false` is off, `true` is on, and any other value is «a value RosmarOps does not know».

4. **Only `settings.json` is read.** The two keys are read from `~/.config/muse/settings.json` (or `$XDG_CONFIG_HOME/muse/settings.json`), the file the review already reads, and only when it is valid for Muse Code (`"schema_version": 1`). RosmarOps reads no environment variable (`MUSE_CONTRIBUTOR_MODE` included) and no start option. On Windows Muse Code stays only detected, so its cell gets no line.

5. **The same rules as 0088.** The lines go only in Muse Code's «model provider» cell. `report.v2.json`, the graph, the space package and the usage statistics are the same, byte for byte, with and without them. The texts are the signed ones: `html.ov.maker.kind.training`, `html.ov.maker.how.muse_code.usage` and `html.ov.maker.how.muse_code.training`, in English and Spanish.

## Not covered

- Muse Code on Windows.
- The environment variable and the start option that also change training: they cannot be read from disk.
