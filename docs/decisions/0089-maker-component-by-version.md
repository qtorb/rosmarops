# 0089. A part of the maker's, known by the installed version

Date: 2026-12-28

## Context

A public analysis (LiteLoaderCC, «claude-risk-control-report», read on 28 December 2026) found a part in Claude Desktop, `umber-finch.bin`, that can check the computer when Anthropic's servers ask for it: debuggers, virtual machines, hardware, network settings, and how many keys are pressed and how much the mouse moves, not what is typed. Anthropic replied on 27 December 2026, as reported in the press, that it was a test on some accounts against shared and resold accounts, that it did not read conversations, and that it is turned off.

RosmarOps read the maker's own installers on 28 December 2026, without running the app. The part is not a file on the disk: it is an entry packed inside the app's archive, `resources/app.asar`. Knowing whether it is there would mean opening that archive. It was found in these versions:

- Windows: 19.39161.4, 19.39161.7 and 20.3155.1;
- macOS: 20.3155.1 (the only macOS 19.x version offered, 19.39161.8, does not have it).

Neither the analysis nor its report names a version that no longer carries it, so the knowledge records none. (Until 28 December 2026 the block had a `gone_in` 20.3155.2 and the fix text said the analysis gave it; that came from unchecked press reports, and both were removed before any release.)

## Decision

Signed by Albert on 28 December 2026: the six points of the proposal at 14:16, and at 17:24 option B: read only the version and open nothing of the app.

- **What is read: the installed version, and nothing else.**
  - Windows, the installer from the web: the names of the `app-<version>` folders under `%LOCALAPPDATA%\AnthropicClaude`. Only the names are read. The newest version counts, because it is the one the launcher opens.
  - Windows, the MSIX package: the version Windows gives for the package installed for this user, with the family `Claude_pzs8sxrjxfjjc`. It is asked through the same PowerShell call the scheduled tasks and Defender use: `powershell.exe` by its absolute path, no profile, no prompt, and the system's `Appx` module loaded by its absolute path. It is asked only when Windows has given the package a data folder for the user, `%LOCALAPPDATA%\Packages\Claude_pzs8sxrjxfjjc`. `C:\Program Files\WindowsApps` is never listed. No administrator rights are needed.
  - macOS: the key `CFBundleShortVersionString` of `Contents/Info.plist` in `/Applications/Claude.app` and `~/Applications/Claude.app`. Only that key is kept. The file is read with the in-house property-list reader, so no dependency is added.
  - Linux: nothing.
  - A version that is not two to four numbers separated by dots is not kept.
  - `app.asar` and every other file of the app are never opened. The app is never run, nothing is hashed, and the Microsoft Store is not involved.
- **The catalog.** A new block `maker_components` in `internal/knowledge/claude-desktop.json`, read strictly. It is rejected if:
  - a field is empty;
  - the source is not https;
  - a day is not `YYYY-MM-DD`;
  - a version is not numbers and dots;
  - an id repeats.

  It has one entry, `umber_finch`, with:
  - the versions above, and only those;
  - the analysis as source, with the day it was read;
  - the day the installers were read;
  - the day of the maker's reply.

  The base's `version` and `ReviewedOn` do not change, so the release freshness check is not touched.
- **The rule `maker_component_present`:** the installed version is on the list of its own system.
  - It is yellow, weight 0, as OpenBot's usage data finding: it is shown, not counted, and does not mark Claude Desktop's band.
  - It is in the «agent configuration» group, like `openbot_usage_data_on`, and in the «Desktop» family of the report.
  - A version that is not on the list gives nothing: no finding and no «clean».
  - It has no «Fix it» recipe, because no setting turns the part off.
  - It goes away when the installed version is no longer listed.
  - With both the web installer and the MSIX package installed, each copy whose version is listed has its own finding.
- **Texts**, signed, in English and Spanish:
  - `html.headline.maker_component_present`, with `{version}`;
  - `html.meaning.maker_component_present`;
  - `html.fix.maker_component_present`;
  - `html.source.maker_component_present`, with its two `{date}`s and its `{reply_date}`. The first `{date}` is the day the analysis was read; the second, the day the installers were read; `{reply_date}` is the day of the maker's reply (`maker_reply`). All three are written as the report writes the knowledge base's dates (changed after review, signed by Albert on 28 December 2026).
- **Where it shows:**
  - In the HTML report, the finding's card shows the title, the «What it means» line, the step and then the sources line. The sources line is new: no other finding has one. It is a plain paragraph after the step, in the row and in the map's panel.
  - The other places that show a finding's title (the findings window, the space view, the Markdown and the export for your AI) show the title alone, as for the other one-sentence rules.
- **Schema:** the rule enum of `report.v2` adds `maker_component_present`. `schema_version` stays 2; `graph.v2` does not change. The index stays at version 9.

## Consequences

- A computer with a listed version of Claude Desktop shows one more yellow finding under Claude Desktop. Its score and band, and the machine's, do not change: the finding weighs 0 (`TestMakerComponentWeighsNothing` pins it).
- The report's status does change: it takes the worst severity of the findings, so a report that was green becomes yellow.
- The finding says what that version carries, according to the analysis and RosmarOps's reading of the installers. It does not say whether the check ever ran, what it sent, or whether the account was one of those tested.
- A version that nobody has looked at says nothing. When a new version is read, the list changes in the knowledge file and the finding follows; see [the how-to](../how-to/add-a-maker-component.md).
- Windows may take a second longer, only for people who have the MSIX package, because of the one PowerShell call.
