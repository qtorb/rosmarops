# How to add a finding

A finding is what the rules layer concludes from the capability graph: for example, «n8n keeps the key to its credentials next to them». This guide adds a new v2 finding. The worked example is `n8n_key_with_data`, a finding with its own file and its own texts.

Read [ARCHITECTURE.md](../../ARCHITECTURE.md), [the capability graph decision](../decisions/0009-capability-graph-v2.md) and [the posture score decision](../decisions/0010-posture-score.md) first.

## Before you start

- A new finding changes what the product reports. Agree it with the owner first, and write an ADR in `docs/decisions/` if it changes what RosmarOps reads.
- The finding needs facts in the graph. If the graph does not have them yet, add them first (for `n8n_key_with_data`: the folder resource node with `N8NKey` set, from `internal/scan/n8n` and `internal/graph/n8n.go`).
- A finding carries only ids, enums, codes and technical detail. Every sentence a person reads comes from the message catalog by code.
- The new rule code must be added to two schemas (steps 3 and 4). Schema changes need the owner's explicit decision. Ask before you write the code.

## Steps

### 1. The rule: `internal/rules/<rule>.go`

Add the rule code and a function that builds the finding. `internal/rules/n8n.go` has both:

```go
const RuleN8NKeyWithData = "n8n_key_with_data"

func n8nKeyFinding(in Input, n graph.Node) Finding
```

Fill every field of `Finding`:

- `ID`: `findingID(rule, nodeIDs...)`. It must be stable across runs for the same facts, because the findings memory follows it.
- `Rule`, `RuleVersion` (the `RuleVersion` constant in `internal/rules/rules.go`).
- `Severity` (`SeverityRed` or `SeverityYellow`) and `Confidence`. Any finding raises the run's status to at least yellow ([fail-secure](../decisions/0004-fail-secure-status.md)).
- `Params`: the values the texts fill in, such as `{agent}` or `{path}`. Never a secret, a token or a full header ([no secrets in outputs](../decisions/0003-no-secrets-in-outputs.md)).
- `Evidence`: node ids, edge ids, file locations and assumption codes. Use empty slices, not nil.
- `Group` and `Actions`.

The first evidence node decides the score. If it is an evaluated agent, the finding enters that agent's score. If it is something else (the n8n folder), the finding weighs 0 and stays outside every agent's band.

A fact the graph schema has no field for can ride on a node in memory only (a field tagged `json:"-"`), so `graph.v2` does not change. `package_known_malicious` (`Malicious`), `mcp_unpinned_launch` (`Unpinned`, ADR 0026) and `mcp_archived_reference_server` (`ArchivedReference`, ADR 0047) work this way: the mark carries only what the text shows, and the encoded graph never holds it. The same goes for a param the texts need but `report.v2` has no field for (`Params.Launcher`).

### 2. Register and emit it: `internal/rules/rules.go`

- Add the code to `AllRules`.
- Call the builder in `Evaluate`. `n8n_key_with_data` is one finding per graph node with `N8NKey` set.
- If you change what an existing rule finds, raise `Version` in the same file.

### 3. The report schema

Add the code to the enum at `definitions/finding/properties/rule` in `schemas/v2/report.v2.schema.json`. Copy the same change into `internal/schemas/v2/report.v2.schema.json`; the two files must be byte-identical.

If the finding belongs to a new group (step 5), the group code is also an enum in both report schemas and in `schemas/v2/space-view.v1.schema.json`.

### 4. The findings memory: `internal/report/v2.go`

Either the memory tracks the rule (its code is in the rule enum of `schemas/v2/findings-memory.v3.schema.json` and its copy in `internal/schemas/v2/`, another schema change), or the rule is listed in `MemoryUntracked`. `n8n_key_with_data` is in `MemoryUntracked`: it is derived again on every run.

### 5. The group: `internal/index/index.go`

Return a group for the rule in `GroupOf`. `n8n_key_with_data` is in `GroupN8N`. A new group also goes in `GroupOrder`.

A rule that loads an MCP server should read its `loads` edges with `rules.LoadsInForce`: a project server the person rejected is not loaded and gives no finding.

### 5b. The weight: `internal/index/index.go`

A rule that enters an agent's score gets its weight in `weightIn`, from a new `index_version` on (`Version`), and 0 before it, so reports of two versions can still be compared. A rule that takes over another rule's findings for the same thing can take that rule's weight instead, so the scores and `Version` do not move: `mcp_archived_reference_server` weighs as `mcp_unpinned_launch`, which it replaces for an archived server (ADR 0047). Raising `Version` changes the method line of the reference pages in `internal/report/testdata/`. The space computes its own copy of the score: say in the PR which weights and version it must take.

A finding counts on the agent of its first evidence node. One that is about several agents at once, as `mcp_shared_memory`, lists them first in `Evidence.Nodes`, sets `Params.Count` to how many they are, and is named in `rules.FindingAgentIDs`, so it weighs on each of them (ADR 0054).

### 6. The texts

A rule with the generic layout needs these keys:

- `finding.<rule>.title`, `finding.<rule>.what`, `finding.<rule>.why` (Markdown report and console);
- `html.headline.<rule>` (HTML report);
- optionally `findings.when.<rule>` (when it is fine to dismiss it; otherwise `findings.when.default` is shown).

A rule whose title is one signed sentence (the orchestrator, subagent and MCP supply rules) uses `html.headline.<rule>`, `html.meaning.<rule>` and, when it has a step of its own, `html.fix.<rule>`. List it in `IsMCPSupplyRule` (or its family's function) in `internal/report/orchestrator.go`, its step in `orchestratorFixKeys` and its meaning in `MeaningKeys` (`internal/report/meaning.go`). `mcp_archived_reference_server` is one; the three OpenBot Desktop rules (`IsOpenBotRule`) are another family, and `opencode_browser_available` (`IsOpenCodeBrowserRule`) one more. A rule that only knows a folder exists, such as that one or `wallet_reachable`, reads it with `os.Lstat` in a file of its own, and a trust test parses that file to show it calls nothing else.

A rule whose agents share a row per folder, as `wallet_reachable` (by wallet) and `home_folder_trusted` (by the folder's code in `params.scope`) do, also renders as one signed sentence, with a `.multi` form of its texts for two agents or more. Add it to `isFolderRowRule` in `internal/report/orchestrator.go` and to the grouping of `credRows` (`internal/report/rows.go`). A parameter that is a word in the page's language, such as `home_folder_trusted`'s `{folder}`, comes from a catalog label (`folder.<code>`), filled by `sentenceParams` in the HTML report and `mdParams` in the Markdown, and its keys are listed in the HTML keys so the Spanish coverage test sees them.

`n8n_key_with_data` has its own layout: `finding.n8n_key_with_data.title`, `.what` and `.step1`, and `findings.when.n8n_key_with_data`. Add each key to `internal/catalog/messages/en.json` and to the English copy in `docs/copy/`, as [change-a-text.md](change-a-text.md) explains. The HTML finding texts must also be in Spanish; the owner supplies them.

### 7. List the keys and render them: `internal/report/`

The catalog coverage test fails if a key exists that nothing emits, or a key is emitted that does not exist. So list every key you use:

- `CatalogKeys` in `internal/report/v2_markdown.go`. The loop over `rules.AllRules` adds the generic keys. For a rule with its own layout, add a case with its keys (see the `rules.RuleN8NKeyWithData` case).
- `HTMLKeys` in `internal/report/html.go`. The loop adds `html.headline.<rule>`; a rule with its own layout is skipped there and its keys are added below.
- `HTMLFindingKeys` in `internal/report/v2_markdown.go`, for a rule whose HTML texts are its own `finding.*` keys.
- `findings.when.<rule>` goes in the static key list at the top of `internal/report/v2_markdown.go`.

For a rule with its own layout, also render it where the other special rules are rendered: search for `rules.RuleN8NKeyWithData` in `internal/report/v2_markdown.go`, `internal/report/html.go` and `internal/report/spaceview_report.go` (`isBespokeFixRule`, `svFixStepsText`).

### 8. Tests

Write a rules test that builds a small graph and calls `rules.Evaluate`. `internal/rules/n8n_test.go` has three: `TestN8NKeyFinding` (the finding exists, with its severity and evidence), `TestN8NBridgeFinding` and `TestN8NDoesNotChangeScore` (the score does not move).

If the finding can enter an agent's score, the pinned factory scores may change (`TestR2FactoryScores` in `tests/trust/`). The new figures are published; the owner signs them.

## Tests that must pass

```
go test -count=1 ./...
go vet ./...
staticcheck ./...
gofumpt -l .
```

The ones a new finding touches:

- `go test -count=1 -run 'TestN8N' ./internal/rules/` (your own rules test);
- `go test -count=1 -run 'TestCatalogCoverage|TestCatalogFilesAreTheSignedCopy|TestSpanishCoverage|TestSpanishHTMLFindingCoverage|TestSchemaEnumsCoverCodeConstants|TestMemoryCoversEveryRule' ./internal/report/`;
- `go test -count=1 -run 'TestGroupsWithout' ./internal/index/`;
- `go test -count=1 -run 'TestSchemasInSync' ./tests/unit/`;
- `go test -count=1 ./tests/trust/` (no secret in any output, the graph and report validate, factory scores).
