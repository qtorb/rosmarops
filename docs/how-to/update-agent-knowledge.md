# How to update the agent knowledge

The knowledge base says what each agent product does by default, with a source for every fact. It is knowledge, not judgement: it says «Cline reads files without asking on a fresh install», not whether that is dangerous. The rules layer decides that.

The base is embedded JSON in `internal/knowledge/`, decoded strictly: an unknown field, an empty required field or trailing data is an error. A run with a broken base fails with a «knowledge base» error, and the tests fail.

## The files

| File | What it holds | Go type |
|---|---|---|
| `internal/knowledge/<product>.json` (one per product: `claude-code.json`, `cursor.json`, `cline.json`, `codex.json`, `gemini-cli.json`, `github-copilot.json`, `grok-build.json`, `grok-bot.json`, `hermes.json`, `antigravity-cli.json`) | The product's defaults, mitigations and command lists | `Base` in `internal/knowledge/knowledge.go` |
| `internal/knowledge/mcp_catalog.json` | Known MCP servers whose tools act outside the computer | `MCPCatalog` in `internal/knowledge/mcp_catalog.go` |
| `internal/knowledge/startup-files.json` | Files the system runs later (a terminal's startup file, autostart folders), per system | `StartupFile` in `internal/knowledge/knowledge.go` |

A product file may also carry `maker_sends`, what the agent sends to its maker; its `verified` is a plain `YYYY-MM-DD` day, since the report shows it. See [how to add an agent to it](add-what-an-agent-sends-its-maker.md).

Claude Desktop's file also lists the versions that carry a part its maker put in the app (`maker_components`); [Add or remove a part of the maker's](add-a-maker-component.md) explains it.

There is no JSON Schema for these files. The Go structs, decoded with unknown fields disallowed, and the checks in `decode`, `LoadMCPCatalog` and `StartupFiles` are the contract.

## The mandatory source

Every fact carries where it comes from and when it was read:

- `source_url`: the official documentation page or the source file of the product. Required (not empty) on every entry, mitigation, code launcher, command and startup file.
- `verified`: what was read, the date it was read (`YYYY-MM-DD`), and the sentence or the setting that proves the fact. Required everywhere.

Cline's `read_default` entry is a good model:

```json
{
  "id": "read_default",
  "type": "read_files",
  "approval": "allow",
  "target_scope": "machine",
  "source_url": "https://docs.cline.bot/features/auto-approve",
  "verified": "... read 2026-11-07: AutoApprovalSettings.ts DEFAULT_AUTO_APPROVAL_SETTINGS.actions.readFiles=true — a fresh install reads files without asking."
}
```

In `mcp_catalog.json` the source is `docs_url`. `verified` says what was checked: the date and the official repository commit read, or «not verified on <date>» with the source that was tried and why. The decoder requires `verified` but not `docs_url`; fill both.

Do not write a fact you have not read in a source. If the documentation and the code disagree, write what you read in both and ask the owner.

## Fields of a product base

Top level (`Base`):

| Field | Required | Meaning |
|---|---|---|
| `product` | yes | The product code, the same as the agent node's `platform` (`cline`). |
| `version` | yes | The date of this base, `YYYY-MM-DD`. Must equal the product's version constant in `knowledge.go`. |
| `entries` | | Default behaviours (below). |
| `mitigations` | | Documented settings that cut a way to a finding (below). |
| `code_launchers` | | Command forms that run code given in their arguments. Only Claude Code's table is used: every other loader replaces its own list with Claude Code's, so a list in another file has no effect. |
| `read_commands`, `network_commands` | | Closed lists of commands that read files or send to the network (used for Cursor). Each: `program` (lowercase, no `.exe`, no spaces), `source_url`, `verified`. |
| `session_files` | | Base names of the agent's own session or account files in its configuration folder (Cline: `secrets.json`). Reading one is not a finding against its own agent, but is against any other agent that reaches it. |
| `settings_commands` | | Settings keys whose value is a command the agent runs on its own (Claude Code: `customHeadersHelper`), each with `key`, `source_url` and `verified`. Knowledge only: the settings reader lists these keys as executables of the file, and the list adds no capability to the graph. |

An entry (`Entry`):

| Field | Required | Meaning |
|---|---|---|
| `id` | yes | Stable, unique in the base. The capability node id and its `source` (`kb:<product>/<id>@<version>`) are built from it. |
| `type` | yes | A capability type of `schemas/v2/graph.v2.schema.json`: `execute_shell`, `read_files`, `write_files`, `network`, `invoke_mcp_tool`, `permission_mode` or `operate_app`. |
| `approval` | yes | `allow`, `ask`, `deny` or `unknown`. |
| `target_scope` | yes | Where it applies, such as `machine`, `any_path`, `any_destination`, `workspace`. Reuse a value the code already reads; a new one does nothing until the rules read it. |
| `source_url`, `verified` | yes | The source, as above. |
| `paths`, `exceptions` | | A documented path list (only Claude Code's `protected_paths`). A trailing `/` marks a folder. Forward slashes only, no duplicates, `exceptions` only with `paths`. An entry with `paths` is knowledge only, not a capability. |

How entries reach the graph depends on the product:

- Claude Code, Grok Build (ex Cursor), Codex and Grok Build CLI: each capability entry becomes a `product_default` capability on every agent of that product (`ProductDefaults` in `internal/graph/permissions.go`, called from `FromScansWithGrok`). Hermes Agent does the same in `internal/graph/hermes.go`. Changing `approval` or `type` changes the graph and can change scores. With an isolated terminal backend, Hermes's read, write and shell capabilities are scoped `isolated_backend`: they reach nothing on the computer, except the writes of its memory and skill tools (`HermesWritesOnHost` in `hermes.go`). If a new Hermes version changes where those tools write, change that function and its test (`tests/trust/bv310_memory_skills_test.go`), and run the lab test «Hermes H1» again (ADR 0042).
- The other products (for example Cline, Gemini CLI, GitHub Copilot, Antigravity CLI): their graph builder in `internal/graph/` writes the factory defaults in Go (Cline: `clineEffectiveActions` in `internal/graph/cline.go`). Their entries are the sourced record of those defaults, but editing an entry alone does not change the graph. Change the builder in the same pull request, and keep the two in agreement. Some builders also name an entry in a capability's `source`: Antigravity CLI's factory Auto (`antigravityResolveLevel` and `FromAntigravityCLI` in `internal/graph/antigravity.go`) cites `kb:antigravity-cli/mode_auto@<version>`, so renaming that entry means changing the builder too.

For every product, the rules layer reads the base's `mitigations`, `code_launchers`, command lists and `session_files` (`baseFor` in `internal/rules/rules.go`).

A mitigation (`Mitigation`): `id`, `setting` (the settings key, `permissions.ask`, or `credential_file`), `rule_tool` (only with `permissions.ask`), `file` (under `~/`, when not the user settings file), `value` (a JSON literal), `completeness` (`full`, `partial`, `radius_only` or `by_cuts`), `cuts` and `narrows` (way codes from `mitigationWays` in `knowledge.go`), `magnitude` (above 0), `source_url`, `verified`.

## Steps to change a product base

1. Read the source. Note the URL, the date and the exact sentence or setting.
2. Edit the entry in `internal/knowledge/<product>.json`. Write the new `source_url` and `verified`.
3. Set `version` in the file to today's date.
4. Set the product's version constant in `internal/knowledge/knowledge.go` to the same date (Cline: `ClineVersion`).
5. Update `Composite` in the same file if a constant it names changed. It is built from the constants, so usually nothing to do; `TestComposite` checks it.
6. Set `ReviewedOn` in `knowledge.go` to a date not before any base's `version`. The report shows this date («Agent knowledge reviewed on …») and warns when the program is more than 14 days older than it. A release stops if this date is more than 7 days before the release's day (see [release.md](release.md)).
7. A new `ReviewedOn` changes the date on the golden report pages in `internal/report/testdata/`. Update them as «Golden pages» in [change-a-text.md](change-a-text.md) explains.
8. If a default changed, scores may change. Run the score tests (below) and give the new figures to the owner before you change any pin.
9. Say what changed in the next release note ([release.md](release.md)).

To add a whole new product, follow [add-an-agent.md](add-an-agent.md).

### A setting that turns a default off

When an agent's own setting removes one of its product defaults (Codex's read-only sandbox, Grok Build CLI's web fetch), do not change the knowledge entry: drop the default in `internal/graph/permissions.go` with a `withoutX` function, as `withoutCodexReadOnlyWrite` and `withoutGrokWebFetchOff` do, and clear the setting in the factory pass (`internal/pipeline/factory.go`) so the factory scores do not move. A setting that turns a web tool off or on changes the agent's way out; see [ADR 0051](../decisions/0051-web-tool-switches.md).


## Steps to change the MCP catalog

1. Edit `internal/knowledge/mcp_catalog.json`. Each entry needs `id`, `service`, `category`, `verified`, and at least one way to recognise it: `remote_urls`, `packages`, `images`, `url_suffix` or `url_prefix`. `url_prefix` matches a URL path that starts with it and goes on after it, so `/api/mcp/` matches `/api/mcp/office` but not `/other/api/mcp/x`. The first entry that matches wins, so put a more specific entry first (`home_assistant_assist` before `home_assistant`).
2. `category` is one of `AllMCPCategories` in `internal/knowledge/mcp_catalog.go`. A new category needs its `category.<code>` text (see [change-a-text.md](change-a-text.md)).
3. Set `version` in the file and `MCPCatalogVersion` in `mcp_catalog.go` to the same date.
4. The finding records the entry's `id` in `report.v2.json` (`params.mcp_id`). A text that depends on the entry, not only on its category (Home Assistant's `/api/mcp/assist`, a provider note), is chosen with it in `internal/report/mcpexternal.go`, and the findings window gets it back when it reads the report (`rules.RestoreMCPParams`).

## Steps to change the startup files

Edit `internal/knowledge/startup-files.json`. Each file needs `os` (`linux`, `darwin` or `windows`), `path`, `source_url` and `verified`. A path ending in `/` is a folder.

## Tests that must pass

- `go test -count=1 ./internal/knowledge/`: strict decoding (`TestDecode_RejectsUnknownFieldsAndGaps`, `TestDecode_PathListValidatedStrictly`, `TestDecode_RejectsBadMitigation`), `TestComposite`, `TestReviewedOn`, `TestSessionFilesPerProduct`, `TestCodeLaunchersHaveSources`, `TestCursor_LoadsStrictlyWithSources`, and the schema enum checks for Claude Code and Codex (`TestClaudeCode_EntriesUseSchemaEnums`, `TestCodex_EntriesUseSchemaEnums`).
- `go test -count=1 -run 'TestCrossMCPCatalog' ./internal/graph/`: the MCP catalog is recognised.
- `go test -count=1 -run 'TestKnowledgeReviewDate|TestRenderHTML_OneAgentUnchanged|TestAssumeTextPerAgent' ./internal/report/`.
- `go test -count=1 -run 'TestAllAgentsGraphValidates|TestR2FactoryScores|TestProfileScores' ./tests/trust/`: the graph still validates against its schema (this catches a bad `type` or `approval` for every product), and the pinned scores.

And what CI runs:

```
go test -count=1 ./...
go vet ./...
staticcheck ./...
gofumpt -l .
```
