# How to add an agent to «what it sends to its maker»

The report's «How your agents work» table says, in each agent's «model provider» cell, what the agent sends to the company that makes it (usage statistics, error reports, code and conversations for training), whether that is on and how to turn it off. Claude Code, Gemini CLI, Codex, Muse Code and Strix have it today. This page explains how to add another agent. See [the decision](../decisions/0088-what-it-sends-to-its-maker.md).

## Before you start

You need:

- the agent's official documentation page that says what it sends, whether it is on as the agent comes, and the setting that turns it off;
- a settings file that RosmarOps already reads for that agent. The reading never adds a file, a registry key, a system environment variable, a shell profile or a `.env` file: if the setting lives only somewhere RosmarOps does not read, stop and ask the owner;
- the texts for how to turn it off, in English and Spanish, signed by the owner. Never write them yourself.

## 1. The knowledge file

Add a `maker_sends` block to `internal/knowledge/<product>.json`, one entry per thing the agent sends:

```json
"maker_sends": [
  {
    "kind": "usage",
    "maker": "Google",
    "default": "on",
    "setting": "privacy.usageStatisticsEnabled",
    "legacy": "usageStatisticsEnabled",
    "off": "false",
    "source_url": "https://geminicli.com/docs/reference/configuration.md",
    "verified": "2026-12-28"
  }
]
```

- `kind` is `usage`, `errors` or `training`. A new kind needs a signed `html.ov.maker.kind.<kind>` text and a change to `checkMakerSends`.
- `maker` is the company's name as it writes it.
- `default` is `on` (on as the agent comes) or `unset` (the documentation fixes no default: the agent decides).
- `setting` and `off` are the key and the value that turn it off; `legacy` is an older name the agent still reads, if any. When the agent accepts several values, write `off` as a list (Strix: `["0", "false", "no", "off"]`), and add `"off_any_case": true` only if the agent itself reads the value without case. Otherwise the comparison is exact.
- `provider_off` lists the model recipients (the rules layer's codes, such as `aws_bedrock`) under which it is off as the agent comes, if the documentation says so.
- `verified` is the day you read the source, `YYYY-MM-DD`. The report shows the latest one of the agent's entries.

The entries show in the order of the block.

## 2. The reading

- In the adapter that already reads the agent's settings file, read the key into the layer as a `platform.OptBool` (absent, true, false or another value). Read it whatever shape its value has, so an odd value never fails the rest of the file. Keep only that state, never the value.
- In `internal/rules/maker.go`, add a case for the product to `makerSends`, with a function that walks the layers in the agent's own order of precedence and returns the state and the file that decides it.

## 3. The texts

Add `html.ov.maker.how.<product with _>.<kind>` to `internal/catalog/messages/en.json` and `es.json`, and to `docs/copy/report-html-en.json` and `report-html-es.json` (the Spanish file must stay identical to the catalog), and to `makerKeys` in `internal/report/html_overview.go`.

## 4. The tests

- Each state for the agent with a fake settings scan, in `internal/rules/maker_test.go`, including precedence between its layers.
- The reader on a temporary file, in the adapter's tests.
- Add the product to `TestMakerSendsNoneWithoutTheBlock` and `TestMakerSendsOfTheFourAgents`. With a list of off values, test each of them and one value that does not turn it off (`TestMakerSendsStrix`).

Nothing in `tests/trust/` changes, and `report.v2.json`, the graph, the space package and the usage statistics stay the same: `TestMakerNotInV2OrSpacePackage` and `TestMakerSendsNotInUsage` check it.
