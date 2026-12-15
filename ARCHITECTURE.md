# Architecture

This page is a map of the RosmarOps code for someone who arrives with no context. It describes the code as it is. When this page and the code disagree, the code is right and this page needs a fix.

## What RosmarOps is

RosmarOps is a local security auditor for AI agents, written in Go.
It reads the configuration of the AI agents on the computer, the repositories and the local credential files. It only reads files at rest and never changes them.
From what it reads it builds a capability graph: which agent can do what, which keys it can reach, and which agent can change another.
Rules turn the graph into findings, and each evaluated agent gets a posture score out of 100.
The person-facing description is in [README.md](README.md). The promises the code must keep, and how to check them, are in [docs/trust-model.md](docs/trust-model.md).

## The flow of a review

`rosmarops run` and a double click both end in `runWith` in `cmd/rosmarops/cmd_run.go`. Its steps, in order:

1. On Linux, move `~/.rosmarops/reports/` to `~/RosmarOps/` once, when the person's configuration sets no `report_directory` and only the old folder exists (`cmd/rosmarops/reportsmove.go`, `report.MoveOldReports`). Then load the configuration (`internal/config`) and the state (`internal/state`). On a computer a company manages, the company configuration (`internal/company`) is read first; it is the configuration in use only when the person has none of their own. A missing state is replaced by a default one with a fresh salt, and the run says it cannot be compared.
2. Check integrity: the binary and the configuration against the references in the state. The person confirms a change in the console, a Microsoft Store update is accepted on its own, and anything else stops the run with a red report (`cmd/rosmarops/integrity.go`, `storeaccept.go`). The other commands (`status`, `findings`, `kit`, `connect` and the rest) run the same check before they start (`integrityCheck` in `cmd/rosmarops/main.go`), in the system's language.
3. Only now use the configured reports directory, and mark the review as in progress in the problem notebook (`internal/problems`).
4. Find the projects (`internal/scan/projects`) and compute the global time limit from their number (`scan.GlobalTimeoutFor`).
5. Run the scan steps one after another under that limit (`scan.Run`): `vscode`, `mcp`, `credentials`, `graph`, `shellprofile`, `scheduledtasks`, `avexclusions`, `globals`, `repos`. A step that panics or runs out of time is recorded as a scan error. The others still run.
6. The `graph` step reads every agent through the platform adapter and assembles the v2 graph (`pipeline.Assemble`). A graph that fails validation is not written.
7. Build the reports: the v1 report (`report.Build`) and the v2 report (`report.BuildV2`). The v2 report runs the rules (`internal/rules`), the score (`internal/index`), the exposure class (`internal/exposure`) and the memory of the previous run (`internal/memory`).
8. If this computer is connected to its space, seal the results package (`internal/results`) and send it (`internal/spacenet`).
9. Write the report files, the score history, the findings memory and the status line, then save the state.
10. Print the summary and open the report. With someone at a console and at least one new finding, one line says that `rosmarops findings` dismisses or accepts findings, or marks a key saved in git as changed; `run` itself never asks.
11. After the report, the problem-report step and the usage statistics step (`cmd/rosmarops/cmd_usage.go`). In the installation's first review (`firstReviewThisRun`, no `last_run` and no earlier reports), only these two, the problem list first; in the following reviews the usage statistics step comes first, then the connect offer, the «No me afecta» window and the problem list ([ADR 0034](docs/decisions/0034-one-question-after-the-first-review.md)). The usage step, with someone at a console and no answer yet (an answer to an earlier text stands), asks «Help us improve RosmarOps» (text 3, [ADR 0067](docs/decisions/0067-usage-statistics-a-clearer-question.md)): on Windows in its own window (`usageWindowScript`, two buttons of the same size and style, none chosen in advance), elsewhere or when the window cannot be shown in the console (only `y`/`s` or `n` answer; Enter alone leaves it for the next review, ADR 0033; that review's report then has no usage line); with usage statistics on, build this review's `usage.v1` summary (`internal/usage`) and send it once (`internal/spacenet`). `spacenet.SendUsage` reads the state again before it connects and opens no connection without a «yes» there with its date and text version (`spacenet.UsageAllowed`), whoever calls it. On an installation marked as the RosmarOps team's (`rosmarops usage team on`, `usage_team` in the state), the summary's channel is `internal` instead of the real one; nothing else changes. Only a published version (exactly `X.Y.Z`) asks or sends usage statistics: a development or test build never does ([ADR 0032](docs/decisions/0032-only-published-versions-send-usage.md)). Neither step changes the report or the exit code.

Ctrl+C, or closing the console or terminal, cancels a review started at a console (`cmd/rosmarops/cancel.go`): before it writes its results, the review stops, clears its in-progress mark and says so, so the previous report stays and the next review records no `run_unfinished`; once the results are being written, the cancellation waits for them to end. A scheduled review keeps its behaviour ([ADR 0041](docs/decisions/0041-a-review-that-ends.md)).

On Windows a double click asks through RosmarOps's own windows after the report (usage statistics, connect, findings, problems), each a PowerShell WinForms process that talks to RosmarOps over its standard streams (`cmd/rosmarops/windowscripts.go`). No window can hold the run without a limit (`cmd/rosmarops/connectwindow.go`):
- a window nobody answers closes as «Not now»: the connect window after 10 minutes (`connectAnswerLimit`), the findings and problems windows after 15, and the usage statistics window after 10 (`usageAnswerLimit`, recording nothing); after «Yes, help» its thank-you closes by itself after 60 seconds, and RosmarOps ends it after 70 (`usageThanksLimit`);
- once «Save to my space» is pressed, the connect window closes 21 minutes later at most (`connectPressedLimit`: the connection's own 11 minutes plus 10 to press OK on the result), and the connection's result stands;
- when RosmarOps is done with a window it closes the window's input, and the window closes too. The connect window now does this like the findings window. RosmarOps only closes the input after the window was answered or to end it, so a person never sees a window close under them;
- a window process that has not ended 10 seconds after its input is closed (`windowExitLimit`) is ended, and the run log says so.

With a window's self-test hook set (`ROSMAROPS_CONNECT_WINDOW_SELFTEST`, `ROSMAROPS_FINDINGS_WINDOW_SELFTEST`, `ROSMAROPS_USAGE_WINDOW_SELFTEST`, `ROSMAROPS_NETWORK_WINDOW_SELFTEST`), which a person never sets, the real window opens and answers itself, and RosmarOps writes `window self-test: shown` with the window's name to the run's log. The journey tests on Windows use this (see [docs/how-to/journeys.md](docs/how-to/journeys.md) and [ADR 0021](docs/decisions/0021-journey-tests-before-publishing.md)).

```mermaid
flowchart TD
    A[config + state] --> B{integrity check}
    B -- changed, not accepted --> R[red report, stop]
    B -- ok --> C[project search]
    C --> D[time limit]
    D --> E[scan steps under scan.Run]
    E --> G[pipeline.Assemble: v2 graph]
    E --> V1[v1 findings]
    G --> RU[rules]
    RU --> IX[index: score and band]
    RU --> EX[exposure: class A-D]
    RU --> ME[memory: new, still, gone]
    V1 --> RP[report v1 + v2]
    IX --> RP
    EX --> RP
    ME --> RP
    RP --> W[write reports, history, memory, state]
    RP --> S[sealed package, sent only if connected]
```

## Layers and packages

The entry point is `cmd/rosmarops`. Data flows from the readers to the engine to the outputs. Every package of `internal/` is listed below.

### Entry

- `cmd/rosmarops`: the program. Command tree in `main.go`; one `cmd_*.go` file per command; the console, windows and prompts of each system. The findings window and the console list (`findings.go`, `findingswindow_*.go`, the window script in `windowscripts.go`) offer «Lo asumo» and «Descartar» on every finding, and «Ya la he cambiado» on a key saved in git. `writeFindingLists` writes `allow_list.dismissed`, `allow_list.accepted` and `allow_list.rotated_credentials` atomically into `~/.rosmarops/config.json` and re-points the configuration's integrity reference, so the next review does not ask ([ADR 0043](docs/decisions/0043-i-have-changed-it.md)).
- `internal/cli`: the command dispatcher on the standard `flag` package, with help texts from the catalog.

### Reading

- `adapters/windows`: the readers of every agent's files. Despite its name, macOS and Linux use them too (see Known oddities).
- `adapters/darwin`, `adapters/linux`: the macOS and Linux platforms. They call the readers of `adapters/windows` with their own folder layout.
- `internal/platform`: the `Platform` interface and the data types every reader returns.
- `internal/agentdirs`: the configuration folders of each agent on Windows, macOS and Linux. OpenCode and Kilo Code (the OpenCode family) resolve their folder from `XDG_CONFIG_HOME` or `~/.config` on every system; OpenCode's is `OPENCODE_CONFIG_DIR` when set. Kilo Code is read with the 1.x model (`adapters/windows/opencode.go`) and OpenCode with its 2.x model (`adapters/windows/opencode2.go`, [ADR 0052](docs/decisions/0052-opencode-2x-reader.md)). Claude Desktop's folder is `%APPDATA%\Claude`, `~/Library/Application Support/Claude` or `~/.config/Claude`; Continue's is `~/.continue` or `CONTINUE_GLOBAL_DIR` (ADR 0030).
- `internal/scan`: runs the scan steps under the global time limit.
- `internal/scan/avexclusions`: new Windows Defender exclusions since the baseline (v1).
- `internal/scan/configkeys`: configuration keys an agent reads differently from RosmarOps, as red findings.
- `internal/scan/credfiles`: `.env` files of each repository and a fixed list of the user's credential files.
- `internal/scan/deps`: empty (a `.gitkeep` only).
- `internal/scan/globals`: new global npm and pnpm packages and non-default registries (v1).
- `internal/scan/mcp`: where each MCP server's command lives (v1).
- `internal/scan/n8n`: an n8n user folder at rest.
- `internal/scan/projects`: the project search under the user's folder and the configured roots.
- `internal/scan/pyenv`: installed Python packages, from their folder names.
- `internal/scan/repos`: per-repository checks: git status, hooks and committed secrets.
- `internal/scan/scheduledtasks`: new Windows scheduled tasks since the baseline (v1).
- `internal/scan/secrets`: the secret patterns and the redacted preview. A pattern's id maps to a credential type and a service in `credentialKinds` (`internal/graph/credentials.go`); Google API keys (`AIza…`) are `google` ([ADR 0044](docs/decisions/0044-google-api-keys.md), [how to add a pattern](docs/how-to/add-a-key-pattern.md)). Before a pattern's regex runs on a file, cheap checks that every match passes skip the files that cannot match: a literal every match contains, and for three patterns a further shape (`builtinShapes`); none changes what is found ([ADR 0041](docs/decisions/0041-a-review-that-ends.md)). A pattern can also carry a check its match must pass (`builtinValidators`): a WIF key's base58check checksum, a BIP-39 phrase's word list and checksum. A wallet recovery phrase's preview is only its number of words (`SeedPreview`). Payment keys named by their variable, Stripe's webhook secret (`whsec_`) and wallet keys are in [ADR 0049](docs/decisions/0049-payment-and-wallet-keys.md). Amazon Bedrock API keys, also known by their variable (`AWS_BEARER_TOKEN_BEDROCK`), are `aws_bedrock` ([ADR 0050](docs/decisions/0050-amazon-bedrock-key.md)).
- `internal/scan/shellprofile`: changes to the PowerShell profile (v1).
- `internal/scan/vscode`: new VS Code extensions (v1).
- `internal/scan/wallets`: which of six desktop wallets' folders exist (Bitcoin Core, Geth, Electrum, Solana CLI, Foundry, Hardhat), with their owner and permissions. It only calls `os.Stat`: a wallet folder is never opened nor listed, and a trust test checks it. The folders of each system are `Layout.WalletDirs` in `internal/agentdirs` ([ADR 0049](docs/decisions/0049-payment-and-wallet-keys.md)).
- `internal/scan/workflows`: empty (a `.gitkeep` only).
- `internal/skills`: the agent skills on disk (`SKILL.md` and scripts). A folder several agents load is one entry with each agent: the user's `~/.agents/skills` belongs to Cursor, Codex, Antigravity CLI (since its v1.5.16), GitHub Copilot, Gemini CLI and Cline, and a project's `.agents/skills` to those and Hermes Agent when it trusts the project (`userFolders` and `repoFolders` in `skills.go`).
- `internal/firstrun`: finds the projects of a first use, or asks for the folder.
- `internal/company`: a managed computer's company configuration and administrator fingerprint list: their machine folder, the ownership check, and reading both files (see [docs/company.md](docs/company.md)). `ReadAdminFile` gives the same ownership check to another product's managed file (Claude Desktop's, ADR 0030); on macOS it checks the file but there is no company mode.
- `internal/hostenv`: tells whether the review runs in a container, WSL, a virtual machine or Windows Sandbox.
- `internal/jsonc`, `internal/jsonkeys`, `internal/tomlsubset`, `internal/yamlsubset`, `internal/plistsubset`: in-house readers for JSON with comments, JSON with exact keys, and the small parts of TOML, YAML and property lists the agents use. `yamlsubset.ParseKeysWithMapItems` also reads lists of mappings, for Claude Code's subagent headers and Continue's MCP servers. `plistsubset` reads the top-level booleans, integers and strings of an XML or binary property list, for Claude Desktop's managed preferences on macOS.

### Engine

- `internal/pipeline`: assembles the v2 graph, the one way `rosmarops run` and the tests build it.
- `internal/graph`: the graph types, the per-agent graph builders, inference, crosses, and validation against the schema.
- `internal/rules`: turns the graph into v2 findings with their actions, and picks the one thing to do today. A few rules also read a scan the graph does not carry: the orchestrator rules (Paperclip's files, Paseo's `daemon.listen`, OpenBot Desktop's usage-data, approvals and browser link files), the four subagent rules (the headers of Claude Code's subagents, ADR 0023) and `opencode_browser_available` (whether the OpenCode desktop app's browser profile folder exists, and whether OpenCode's configuration denies `browser`, [ADR 0056](docs/decisions/0056-opencode-browser-available.md)).
- `internal/index`: the posture score, its bands and the score history.
- `internal/exposure`: the six exposure axes and the class A-D.
- `internal/knowledge`: documented product behaviour, dated and sourced, plus the MCP server catalog.
- `internal/finding`: the v1 `Finding` type and the status reducer.
- `internal/declared`: the questions about settings RosmarOps cannot read at rest (Cursor, Grok Bot), and their answers.
- `internal/profiles`: the Claude Code sandbox templates P0-P3 and their measured scores.
- `internal/agents`: the registry of scored products and their configuration sources.
- `internal/intel`: the embedded threat-data snapshot and the local cross against what was read.
- `internal/memory`: the findings memory between runs (`findings-memory.json`, v4). Each entry keeps salted references to its finding, agent, credentials and repositories, and the last checked run keeps the salted references of the repositories whose check finished (`repos_complete`). A finding that is gone is `resolved` only where this run checked its place in full, `not_checked` (still open) where it did not, and `no_longer_observed` where a v3 memory cannot tell ([ADR 0025](docs/decisions/0025-fixed-only-where-checked.md)). The repository scanner reports the repositories that finished (`ScanConfig.OnCompleted`), and `rosmarops run` keeps those whose root the project search finished.
- `internal/profiles`: the templates, and which one the person already uses (`InUse`, `GrokInUse`, `CursorInUse`), read from the settings the graph is built from.

### Output

- `internal/report`: builds and writes the reports: Markdown, JSON, the v2 JSON, the HTML pages and the export for your AI. The HTML's first screen (`html_r3.go`) groups the findings by problem while it draws the page (`issues.go`): by the service a credential opens, and by the agent that can change other agents' settings. There is no field for it in `report.v2`: the groups are drawn from data the JSON already has, so the findings and their counts stay the same for every other reader. See [the decision](docs/decisions/0020-report-in-three-blocks.md). Between block 3 and the folds, «Your orchestrators» (`html_fleet.go`) shows each orchestrator's `launches` edges, kept in memory by `BuildV2`, with the agent's own score and a link to the problem of its warning ([ADR 0031](docs/decisions/0031-orchestrators-card-and-report-treatments.md)). Block 1 opens with a verdict for the score's level and ends with the «Start here» card (`html_r3_start.go`), whose numbers come from the same counting functions as blocks 2 and 3; «What it means» (`meaning.go`) is drawn only in the HTML report's finding cards, never in the export for your AI, the findings window, the space view or the Markdown ([ADR 0035](docs/decisions/0035-verdict-start-here-and-what-it-means.md)). Each problem's family, and its icon box, come from its kind or its rule (`family.go`); two or more agents that can change other agents' settings are joined into one problem with a part per agent (`mergeConfigIssues` in `issues.go`), still only while the page is drawn ([ADR 0037](docs/decisions/0037-problem-families-and-single-row.md)). The detail (`detail.go`) joins problems with the same title, rule and level when their rows are told apart by their place, shows one folded line per agent in the single «between agents» problem, folds every problem but the one the «Start here» card leads to (none when the card proposes a template; `startPick` in `html_r3_start.go` decides it for both, so the card and the detail agree), folds each problem's «How to fix it» boxes but its first (`renderFixBox` counts them through `htmlCtx.fixes`), and opens a folded problem from a link with a local script (`foldJS`). Folded content stays in the HTML, so nothing is lost without the script ([ADR 0038](docs/decisions/0038-a-detail-you-can-manage.md)). Three agents or more with the same problem of their own (their own instructions, their own settings, acting without you) at the same level are one row with a line per agent (`mergeOwnIssues` in `ownmany.go`), still only while the page is drawn; a desktop finding's title sums up its apps and its «where» line names them all (`computerUseKey`, `computerUseWhere`) ([ADR 0039](docs/decisions/0039-titles-that-say-whom-they-are-about.md)). «What we could not read» (`renderCoverage`) names the repositories that went over their own time limit (`timedOutRepos`, from the `scan_timeout` group of the legacy findings), and the findings line links to that paragraph; each source not read says why with the catalog's text for its reason code (`reasonText`), in the report and in the space view; a problem whose only row has its title draws that row open under the header (`soleRowOf`) ([ADR 0040](docs/decisions/0040-what-the-report-could-not-check-in-words.md)). In «How your agents work» (`html_overview.go`), a sandboxed «runs any command» cell says that the sandbox only covers terminal commands. For Claude Code, Codex, Cursor and Hermes Agent, when the agent has a local MCP server or a command hook, a line under it says these run with your permissions. The rules set `OverviewAgent.RunsOutsideSandbox`, which is kept in memory and never written to `report.v2.json`. A folded «several agents» problem (`foldedTitle` in `detail.go`) shows its sentence without the list of agents ([ADR 0045](docs/decisions/0045-what-the-sandbox-does-not-cover.md)). «Not checked yet» (`notChecked` in `v2.go`) lists the checks this system does not run: on macOS every code the adapter returns `ErrNotApplicable` for, and on Linux only scheduled tasks other than the weekly review, antivirus exclusions, shell startup files and the Python cross-check, with Linux's own title, intro and texts where macOS's name macOS (`naKey`) ([ADR 0046](docs/decisions/0046-not-checked-on-linux.md)).
- `internal/report` draws the first screen as a map of the computer too (`html_map.go`, `map.js`, `map.css`): `buildMap` takes the graph nodes `BuildV2` keeps in memory (`mapNodes`, never written to `report.v2.json`) and the pending findings, and places each finding's first agent (an AI client of its evidence) in the bar, its first drawable evidence node (a key, a file, a local MCP server, a service) in its project's folder or outside the screen, and a line between them coloured by the worst finding. The model, with each finding's proof, unknowns and fix rendered by the same functions as the list, goes into the page as JSON (`#map-data`) and the page's own inline script draws it in SVG, with three levels, breadcrumbs and `#map/...` addresses. The list is the same, wrapped in `#list`; without JavaScript, or with «List», only the list shows. A report read back from its JSON has no map. Past 6 agents, 10 services, 4 folders or 8 elements in a folder, the rest goes into «+N more» ([ADR 0062](docs/decisions/0062-report-as-a-map.md), [how to read it](docs/how-to/read-your-report-as-a-map.md)).
- The map's second view, «My home» (`html_home.go`, `home.go`), draws the last network scan behind the «My computer / My home» tabs. `cmd_run` reads `~/.rosmarops/home/` with `internal/homestore` and puts it in `V2.Home`, which is never marshalled (`json:"-"`): the devices reach only the HTML pages and their list («Your home»), not `report.v2.json`, the AI export, the results package or the usage statistics. `homeType` guesses each device's type from the words it calls itself by, then the services it announces; the router is the gateway. Two warnings, shown and never counted in a score: a device new since the previous scan, and one that says nothing about itself. No line leaves the house: who a device talks to needs the home's DNS. `tests/trust/home_map_local_test.go` checks that the devices are in the pages and in nothing else the program writes ([ADR 0068](docs/decisions/0068-home-map-level-1.md), [how to read it](docs/how-to/read-your-home-map.md)).
- `internal/report` also exports the templates for the open repository `qtorb/rosmarops-templates` (`templates_export.go`): each template «Choose a template» offers, as the text the report copies, with a README made of the catalog's English texts that describe it. `tools/exporttemplates` writes them, with the Claude Code skill `skills/rosmarops-templates/SKILL.md`. Nothing in them comes from the computer that runs the export. See [how to export the templates](docs/how-to/export-the-templates.md).
- `internal/spacenet`: the only package that uses the network: HTTPS to `app.rosmarops.com`, only with permission.
- `internal/results`: the sealed results package for the space.
- `internal/kit`: the user's kit key, its file format and its storage on each computer.
- `internal/agenthooks`: RosmarOps inside Claude Code: the session check and the status line.
- `internal/notify`: the Windows notification after a scheduled review.
- `internal/problems`: the local problem notebook and the problem report.
- `internal/usage`: the usage statistics summary (`usage.v1`): `Build` keeps only fixed values and closed lists, and the result is checked against the schema before it is sent. See [docs/usage-statistics.md](docs/usage-statistics.md).

### Support

- `internal/catalog`: the message catalog; one JSON file per language in `internal/catalog/messages/`.
- `internal/config`: loads and validates `config.json`.
- `internal/state`: loads and saves `state.json` atomically.
- `internal/schemas`: the embedded copies of the JSON schemas in `schemas/`.
- `internal/schemaval`: the in-house JSON Schema validator.
- `internal/hash`: SHA-256 and HMAC-SHA256 helpers.
- `internal/untrusted`: makes text read from disk safe to show.
- `internal/proc`: starts child processes without a window.
- `internal/winpath`: trusted Windows system paths from the Windows API.
- `internal/localscan`: the local network scan, run only by `rosmarops network scan` after the person presses «Scan my network» (a window on Windows, `networkwindow*.go`) or answers yes in the console ([ADR 0064](docs/decisions/0064-local-network-scan-only-when-asked.md)). It reads the neighbour table and default route, sends one mDNS query and one SSDP search from the computer's own address on that network (with the multicast interface set to that address and a TTL of 1, because on Windows the routing table, not the bound address, picks the interface for multicast, so a VPN or second adapter could otherwise carry the question to a network the person never confirmed; a method whose interface cannot be set is not used and is reported as not read), and reads announced UPnP descriptions in the same subnet. It sends at most 5 per second and stops at 120 s. With `internal/spacenet`, it is the only package that opens a socket. It also reads, without sending, whether Windows marks the network as public and whether the computer looks like an organisation's. Its maker table is the IEEE MA-L listing (`oui.txt.gz`, made by `tools/ouitable`).
- `internal/homestore`: what the network scan keeps in `~/.rosmarops/home/`: the networks the person confirmed (`networks.json`) and each network's devices with when each was first seen (`devices.json`), and the names the person gives devices with `rosmarops network name` (`names.json`). Only the scan, that command and the HTML report's «My home» read it, and it never leaves the computer. The format of both files is in [docs/home-folder.md](docs/home-folder.md).
- `internal/winpkg`: the Microsoft Store package identity of the running process, and the checks on it: `IdentityIsOwn` (RosmarOps's own package, run from its own folder) and `Accepts` (a Store update the integrity check accepts). The usage statistics' channel `store` uses `IdentityIsOwn`.

## The graph

The contract is [schemas/v2/graph.v2.schema.json](schemas/v2/graph.v2.schema.json). The engine writes it to `graph.v2.json` in the reports data folder.

Node kinds:

- `agent`: `ai_client`, `mcp_server`, `extension`, `bot`, `orchestrator` (a program that starts other agents, such as Paperclip, Paseo, Claude Squad or Orca; OpenBot Desktop is one too, though it runs its Bots in its own containers and so has no `launches` edge).
- `capability`: `execute_shell`, `read_files`, `write_files`, `network`, `invoke_mcp_tool`, `permission_mode`, `operate_app`. A configured capability carries its rule; a product-default one carries none, except when its source is the knowledge base (`kb:`), as OpenCode's factory terminal read (ADR 0028).
- `credential`: `api_key`, `db_credential`, `oauth_token`, `webhook_secret`, `ssh_key`, `private_key`, `generic_secret`. A credential node has no field for the secret value. Most are identified by their value's salted fingerprint. A credential with `identified_by: path` is known by where it is, and its content is never read: it has a fingerprint of its normalized path (`path_fingerprint`, which does not change when the content changes) and its file's owner and permissions. Paperclip's `secrets/master.key`, `.env`, `llm.apiKey` and `database.connectionString` are of this kind. In an MCP server's `env` and `headers`, a value with no known prefix is also a credential when its variable's name says so (`TOKEN`, `KEY`, `SECRET`, `PASSWORD`, `PASSWD`; ADR 0026). A desktop wallet's folder that exists is a `private_key` identified by its path (`graph.AddWallets`, called last in `fragment`); a read rule on the folder, `folder/` or `folder/**` reaches it, and the rules give it `wallet_reachable` instead of the credential rules (ADR 0049).
- `resource`: `file`, `database`, `external_service`, `agent_config`, `agent_instructions`, `agent_executable`, `git_repository`, `inbound_channel`, `agent_schedule`, `agent_memory`.

Edge types: `has`, `reaches`, `writes_config_of`, `reads_config_of`, `loads`, `receives`, `authenticates_to`, `reads_env`, `committed_in`, `wakes`, `sends_to`, `launches`. `launches` goes from an orchestrator to an installed agent it can start: whether it skips that agent's approvals (`approval_override`), whether the agent gets its environment (`env_passthrough`), and where that comes from (`basis`). It is observed, with `basis: configured`, when the agent's mode is read in one of the orchestrator's own files (Paseo's agents and schedules, Claude Squad's `config.json` and `state.json`); its source is that file. Otherwise it is inferred from the product's defaults (`basis: product_default`): with `orchestrator_agent_configured` for Paperclip, which keeps its agents in its database, and with `orchestrator_settings_not_read` for Orca, which keeps its permission setting there. `wakes` is inferred when its source is a product default (`kb:`). Each node and edge has a certainty: `observed` (read in a file) or `inferred` (worked out from documented behaviour).

`pipeline.Assemble` builds the graph in this order:

1. `fragment`: the agent readers and merges. First the scans of Claude Code, Cursor, the credential files, the repositories, Hermes Agent, Codex and Grok Build. Then GitHub Copilot, Antigravity CLI, Gemini CLI and Cline. Then the shared instruction and skills files, the VS Code extensions, Grok Bot, and what can wake an agent without the person. Last, Paperclip (`graph.AddPaperclip`) and the other orchestrators (`graph.AddOrchestrators`: Paseo, Claude Squad, Orca, OpenBot Desktop): their `launches` and `writes_config_of` edges point at the agents, skills and configuration files already merged. Then the desktop wallet folders (`graph.AddWallets`).
2. `BuildGraph`: build, mark the untrusted folders of Codex and Gemini CLI and the Claude Code mode under the VS Code extension, infer the `reaches` and `writes_config_of` edges (with Hermes Agent in an isolated backend, only those of its memory and skill tools, which still write on the computer, `graph.HermesWritesOnHost`; Claude Code in Manual mode also writes its own auto memory unless `autoMemoryEnabled` is false, [ADR 0042](docs/decisions/0042-memory-and-skills-written-on-the-computer.md)), mark the MCP servers launched without an exact version (`graph.MarkUnpinned`) and those that launch one of the 13 MCP reference servers archived on 29 May 2025 (`graph.MarkArchivedReference`, [ADR 0047](docs/decisions/0047-archived-mcp-reference-servers.md)), both in memory only, and cross with the threat data.
3. The MCP catalog cross and the n8n cross.
4. `graph.Encode`: validation against the schema and referential integrity. A graph that fails is never returned.

**The order inside `fragment` matters.** Every `ai_client` must be merged before `AddInstructions` and `AddSkills`, because those attach the shared files (`AGENTS.md`, a skills folder) only to the agents already in the fragment. A new agent merged after them silently misses its instructions and skills.

## Score, class and status

**Posture score** (`index.Compute` in `internal/index/index.go`). Each evaluated agent gets a score out of 100 inside the band of its worst v2 finding:

| Band | Worst finding | Range |
|---|---|---|
| `exposed` | red | 0-49 |
| `open_gaps` | yellow of weight above 0, no red | 50-79 |
| `contained` | none, or only yellow findings of weight 0 (shown, not counted) | 80-100 |

Inside the band, the score is `floor(span × K / (K + P))` above the band's floor, with `K = 80`. The span is 49, 29 or 20 points. `P` is the sum of the weights of the agent's findings plus the posture weight. `weightIn(version, finding)` gives the weight of each finding by rule, severity and credential class, ×1.5 when it reaches every project. Old index versions keep their weights, so two reports with different versions can still be compared. The current version is `index.Version`. The computer's score is the worst agent's, and only when every agent present has a score.

**Exposure class** (`classify` in `internal/exposure/exposure.go`). There are six axes: autonomy, reach, contagion, delegation, opacity and complexity. Each has a level from 0 to 3. Autonomy, reach and contagion weigh 2; the others weigh 1. `F = Σ weight × level / Σ weight × 3` over the axes with data. The class is A when F is below 0.25, B below 0.50, C below 0.75, and D otherwise. The class is `provisional` while an axis has no data. `AllowedClasses` says which classes are coherent with each band.

**Status** (`finding.Reducer` in `internal/finding/finding.go`). Any red finding gives red. Any scan error, or any yellow finding, gives yellow. Green needs no red or yellow finding and no scan error. The v2 report has its own reduction (`reduceV2`): a source that could not be read gives at least yellow, and no graph gives yellow. The report's status is the higher of the two.

## What is written to disk and where

Only these places receive writes (invariant 2 in [CLAUDE.md](CLAUDE.md)):

- `~/.rosmarops/state.json`: the state, written atomically.
- `~/.rosmarops/config.json`: created once by `init`, and rewritten only when the person dismisses or accepts findings, or marks a key saved in git as changed ([ADR 0043](docs/decisions/0043-i-have-changed-it.md)).
- `~/.rosmarops/kit.dpapi` (Windows) or `~/.rosmarops/kit.key` (macOS, Linux): the kit key.
- `~/.rosmarops/home/`: written only by `rosmarops network scan`, after the person's yes: `networks.json` and `devices.json` ([ADR 0064](docs/decisions/0064-local-network-scan-only-when-asked.md)).
- The reports directory, `~/.rosmarops/reports/` (`~/RosmarOps/` on Linux) unless the configuration sets another:
  - `report.html` and `report.<lang>.html`: the visual report, one page per language;
  - `data/`: everything else. That is `report.md`, `report.json`, `report.v2.json`, the export for your AI, `graph.v2.json`, `index-history.json`, `findings-memory.json`, `config.accepted.json`, the run logs, `rosmarops-sends.log`, `rosmarops-problems.jsonl`, `rosmarops-usage-last.json` (the last usage summary sent or tried), `rosmarops-run.inprogress`, `statusline.txt`, the Claude Code session snapshots in `data/session/`, the sealed `rosmarops-results-*.locked.json` packages, and, on a computer a company manages with the summary on, `rosmarops-summary.json`;
  - `rosmarops-kit-<id>.json`: the exported kit file, when the person creates one.

`tests/trust/no_writes_out_of_scope_test.go` runs the program in a sandbox and fails if anything is written elsewhere.

## Tests that run the real program

- `tests/trust`: the invariants, mechanically (network, writes, secrets, integrity, and that what reaches the console comes from the catalog). `localscan_scope_test.go` runs `rosmarops network scan` in a Linux network namespace under `strace`, with pretend devices from `internal/localscan`'s `TestScopeResponder`.
- `tests/integration`: the real binary on fixture computers.
- `tests/journeys` and `.github/workflows/journeys.yml`: the journey tests R1-R3, a candidate driven as a person would through a pseudo-terminal (ConPTY on Windows) on ubuntu-24.04 with Firefox as a snap, windows-latest (also through the MSIX test package) and macos-latest, with test computers built by `tests/journeys/makehome`. `release.yml` runs them between `build` and `publish`, on the same bytes; they block the publication once `JOURNEYS_GATE` is `on`. See [docs/how-to/journeys.md](docs/how-to/journeys.md) and [ADR 0021](docs/decisions/0021-journey-tests-before-publishing.md).

## Known oddities

- **`adapters/windows` is used on all three systems.** Its files have no build constraint. `adapters/darwin` and `adapters/linux` call its readers with their own folder layout (`internal/agentdirs`). Off Windows, every path comes from that layout: VS Code's user settings, read for GitHub Copilot and for Claude Code's VS Code mode, are in `~/Library/Application Support/Code/User` on macOS and `$XDG_CONFIG_HOME` or `~/.config/Code/User` on Linux, and Codex's system `requirements.toml` is `/etc/codex/requirements.toml` (ADR 0036). Grok Bot's app folder is looked for only on Windows and macOS: its documentation gives no install folder on Linux, where only `~/.grokbot/settings.json` is read.
- **Codex's read-only sandbox removes a factory default.** Codex's product defaults come from the knowledge base and sit beside the capabilities its config sets. When the user config sets `sandbox_mode = "read-only"` (or `default_permissions = ":read-only"`), the factory write to the workspace (`write_workspace`) is not added: what is configured overrides the default (`graph.withoutCodexReadOnlyWrite`, ADR 0036). Reading, commands and network keep their defaults.
- **v1 and v2 live side by side.** The v2 graph and rules are the product. The v1 scanners `vscode`, `mcp`, `shellprofile`, `scheduledtasks`, `avexclusions`, `globals` and `repos` still run and still produce v1 findings. The v2 report keeps only the v1 findings that have not moved to v2. Each v1 scanner is removed when v2 replaces it, not before.
- **Product ids keep their old names.** Cursor is shown as «Grok Build (ex Cursor)» and xAI's terminal tool as «Grok Build CLI» since 30 Nov 2026, but their product ids are still `cursor` and `grok-build`, and every path, rule, score and finding id keeps using them. Only the display names (`clientDisplayNames` in `internal/graph/mcp.go`, the problem list's `agentNames`, the exported templates' names and the catalog's sentences) changed.
- **Cursor's IDE and CLI are one agent.** Cursor's run mode comes from the IDE (`permissions.json`, or the person's answer) and from the CLI (`cli-config.json`'s `approvalMode`). When they differ, the least controlled one counts (`graph.CursorModeRank`). The CLI's `sandbox.mode: disabled` counts as `type: insecure_none`. The CLI's capabilities carry `applies_in` `cli:user`.
- **Where Antigravity CLI's level comes from.** The writes, runs and sends rows (`antigravityWritesCell`, `antigravityRunsCell`, `antigravitySendsCell` in `internal/rules/overview.go`) take their origin from the in-force permission-mode capability (`antigravityModeBasis`): product default when no `agentMode` is written (the factory Auto), configured when the person wrote `agentMode`, `toolPermission` or a `command(*)` allow. A configured part on top of the factory mode, such as `allowNonWorkspaceAccess` or a configured egress way, makes the row mixed. Scores and classes do not use the origin.
- **Who receives what an agent reads.** The agents table's provider row (`providerCell` in `internal/rules/overview.go`) comes from Claude Code's provider variables (`claudeRecipient`) and from Codex's `model_provider`, `openai_base_url` and `model_providers.<id>.base_url` (`codexRecipient`: `requirements.toml`, then the profiles, then the user config; never a project). Only the code reaches the report, never an address (ADR 0053).
- **A shared memory is found in the graph step.** `addMCPDestinations` marks each MCP server of the closed list of memory servers (`internal/graph/sharedmemory.go`) with its code and its store, keyed with the salt, in memory only (`Node.MemoryServer`, `Node.MemoryStore`). `internal/rules/sharedmemory.go` groups the loaded servers by store and emits `mcp_shared_memory` when two different agents load one. The finding weighs on every agent it names (`rules.FindingAgentIDs`), not only the first evidence node (ADR 0054).
- **Web tools' switches change the way out.** A network capability in force, allowed without asking, to any destination is a way out (`webMCPEgress` in `internal/rules`). Five settings change that: Grok Build CLI's `disable_web_search`, `[features] web_fetch` (off by default, so `web_default` is a `deny` in its knowledge base) and a deny rule on `websearch`; Gemini CLI's `tools.exclude` and `tools.core`; GitHub Copilot's `chat.tools.urls.autoApprove`; Hermes Agent's `agent.disabled_toolsets`; and Codex's `web_search = "live"`. Grok's default is dropped by `graph.withoutGrokWebFetchOff`, following `withoutCodexReadOnlyWrite`; the factory pass clears every switch (ADR 0051).
- **OpenCode 2.x keeps its rules in order.** For OpenCode, an `OpenCodeLayer` carries its permission rules in written order (`Rules`: `tools` booleans, `permission` keys, the `permissions` list) and its `policies` (`Policies`), and a project file found in a parent folder carries every repository it applies to (`Roots`). `graph.OpenCodeDecisions` applies the universal rules in order, last wins, then a `tool.use` deny that covers a whole category; Kilo Code's layers keep the 1.x `Permission` map. The macOS managed plist and the project overlay folder are reported as `source_unsupported` without being opened ([ADR 0052](docs/decisions/0052-opencode-2x-reader.md)).
- **OpenCode's browser profile is only looked at.** `adapters/windows/opencode_browser.go` calls `os.Lstat` on the desktop app's data folder and on its browser profile folder (`internal/agentdirs/opencode_desktop.go`), and nothing else: the profile can hold imported sign-ins. A trust test (`tests/trust/opencode_browser_test.go`) checks the reader's code, as the wallet folders' test does. The factory pass drops the profile, so `opencode_browser_available` never changes a factory score ([ADR 0056](docs/decisions/0056-opencode-browser-available.md)).
- **Grok Build's layers come in precedence order.** `GrokScan.Layers` lists the system's and the user's managed config, the user's `config.toml`, then the user's and the system's requirements, lowest first; the projects' layers come after. The last layer that sets a value wins. A custom sandbox profile counts as the built-in profile it `extends`.
- **Two `Finding` types.** `finding.Finding` is v1. `rules.Finding` is v2.
- **Two meanings of "class".** A credential's class (`high`, `medium`, ... in `internal/rules`) sets the weight of its findings. An agent's exposure class (A-D in `internal/exposure`) describes how exposed it is.
- **`allow` and `schedule` are not built.** The commands exist and print «not implemented yet».
- **`internal/scan/deps` and `internal/scan/workflows` are empty folders.**
- **Where the configuration is looked up.** `rosmarops run` from a console reads `rosmarops.config.json` in the working folder if it exists, and `~/.rosmarops/config.json` otherwise. A scheduled review and a double click read only `~/.rosmarops/config.json`. Without either, on a computer a company manages, the company configuration is used in memory (see [docs/company.md](docs/company.md)).
- **Very long files.** These go over 1,400 lines: `internal/rules/overview.go`, `internal/rules/rules.go`, `internal/report/html.go`, `internal/platform/interface.go` and `cmd/rosmarops/cmd_run.go`. In the last one, `runWith` alone is about 1,050 lines.
