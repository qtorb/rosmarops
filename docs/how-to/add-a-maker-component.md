# How to add or remove a part of the maker's

Some agents' apps carry a part their maker put there that people may want to know about. Today there is one: «umber-finch», a device check in some versions of Claude Desktop. RosmarOps never opens the app to look for it. It reads the installed version and compares it with a list in the knowledge file. This guide says how to change that list, and when an entry goes away.

Read [ADR 0089](../decisions/0089-maker-component-by-version.md) first.

## Where the list is

`internal/knowledge/claude-desktop.json`, block `maker_components`:

```json
"maker_components": [
  {
    "id": "umber_finch",
    "maker": "Anthropic",
    "windows": ["19.39161.4", "19.39161.7", "20.3155.1"],
    "macos": ["20.3155.1"],
    "gone_in": "20.3155.2",
    "source_url": "https://github.com/LiteLoaderCC/claude-risk-control-report/blob/main/README.en.md",
    "verified": "2026-12-28",
    "installers_read": "2026-12-28",
    "maker_reply": "2026-12-27"
  }
]
```

- `windows` and `macos` hold only the versions someone saw carry the part, each on its own system. A version that is not listed gives no finding and no «clean».
- `gone_in` is the version that no longer carries it, according to the source. It must not also be listed.
- `source_url` must be https. `verified`, `installers_read` and `maker_reply` must be `YYYY-MM-DD`.
- `verified`, `installers_read` and `maker_reply` fill the three dates of the card's sources line, in that order, all written the same way.

The block is read strictly (`checkMakerComponents` in `internal/knowledge/maker_component.go`): any of these mistakes stops every test that loads the knowledge.

## Add a version

1. Read the maker's installer for that version, without installing it with a person's account and without running the app. List the names in the archive's header and the size of the part's entry, never its content or its hash. Note the day.
2. Add the version to the list of its system, and set `installers_read` to that day.
3. Run `go test ./internal/knowledge ./internal/rules ./internal/report`. `TestUmberFinchEntry` pins the list: change it with the list.
4. Write in the pull request what was read and where, so the reviewers can check it.

## When an entry goes away

The finding disappears by itself when the installed version is no longer listed: for example, after the person updates Claude Desktop to `gone_in` or later. Do not remove a version from the list because a newer one exists. Remove a version only if it turns out it never carried the part.

Remove the whole entry only when the owner decides that nobody should still have a listed version, and take its texts out of the catalog in the same pull request. The rule code stays in the `report.v2` enum, so older reports stay valid.

## A new part, or another agent

A new entry, or a block in another agent's file, is a new decision. It needs:

- the owner's sign-off for the texts (`html.headline`, `html.meaning`, `html.fix` and `html.source` of the rule);
- a check that the version can be read without opening anything of the app;
- an ADR.

The rule (`internal/rules/maker_component.go`) and the reader (`adapters/windows/claudedesktop_install.go`) only know Claude Desktop today.
