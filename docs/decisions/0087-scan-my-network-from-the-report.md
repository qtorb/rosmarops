# 0087. «Scan my network» can start from the report

Date: 2026-12-27

## Context

The empty «My home» in the HTML report told the person to open a console on their home network and type `rosmarops network scan`. Most people who read the report never open a console. [ADR 0064](0064-local-network-scan-only-when-asked.md) allowed the scan only from that command, typed by the person. [ADR 0077](0077-fix-link-opens-the-window.md) allowed only one `rosmarops://` link, `rosmarops://fix/<finding id>`, and refused everything else.

The owner signed the change on 27 December 2026: the report may show a `rosmarops://network/scan/<code>` link that opens RosmarOps's own «Scan my network» window. The project rules (invariant 1) say so in their own words.

## Decision

**The link.** The empty «My home», in the map and in the list, shows a «Scan my network» button (the same `fixgo`/`fixbtn` classes as «Fix it»), with the line saying it opens RosmarOps on this computer, which asks before it scans. Under it, as before, the command for when the button opens nothing.

The link is exactly `rosmarops://network/scan/` followed by 16 lowercase hexadecimal digits, compared as it is, letter case included. Nothing else is accepted: no trailing slash, query, fragment, escaped character, other action, other length, capital letters (in the code or in the prefix: `ROSMAROPS://NETWORK/SCAN/…` and `Rosmarops://…` are refused), a space or line break before or after it, another form of the scheme (`rosmarops:network/…`, `rosmarops:///…`) or a second argument. The «Fix it» link keeps its own rule. Anything else is refused exactly as a link that is not «Fix it» is refused today («This is not a link RosmarOps can open. Nothing was changed.»).

**The code.** It is the first 16 hexadecimal digits of the SHA-256 of `<reports folder>/data/report.v2.json`. The reports folder is the one the review wrote in, decided by the review's own function: with a trusted company configuration that is the usual folder, whatever `config.json` says. A file that is empty or not a valid JSON object has no code: the review then shows no link, and no link opens, not even the one with the empty file's well-known code. A review writes the file and then puts its code in the button. A link only opens when its code is the code of that file now: a link from an older review, from another computer or written by hand opens nothing. Nothing new is stored for this: the code is worked out from the file each time.

**What the link opens.** The link becomes `rosmarops network scan --link <code>`, with a hidden flag. It goes through the same command the person types: its integrity check, and in `runNetworkScan` the code checked again and every check in the same order (a network that can be identified, not a public one, the signed question, the person's own network, the organisation question). The link never starts a scan. The scan starts only when the person presses «Scan my network» in the window.

**One window at a time.** A named Windows mutex, `Local\RosmarOps.ScanMyNetwork` (`CreateMutexW`), held while the conversation lasts. A second `network scan`, by link or typed, ends without a window and without scanning; typed, it prints «Nothing was scanned.». The mutex is a kernel object that ends with the program: nothing is written to disk or to the registry. macOS and Linux need none: the link is not registered there, and the console the person types in is the conversation.

**The conversation, all in the window (Windows).** From the first question to the end, every step is shown in the one «Scan my network» window: the same size, fonts, margins and button positions as before, only the text and buttons change. Each text is the catalog's, split as before (first sentence on top, the rest under it, without the console's `[y/N]`). The split is made on the catalog's text before its values are put in, so a value never moves it: a router maker called «Acme Co. Ltd» stays in the title. The console says the whole text, as before.

| Step | Text | Buttons |
|---|---|---|
| No network | `network.no_network` | Close |
| Not on this system | `network.unsupported` | Close |
| Public network | `network.public` | Close |
| The main question | `network.scan.ask` | Scan my network · Not now |
| Is this your network? | `network.confirm.own` | Yes · No |
| An organisation's computer | `network.confirm.organisation` | Yes · No |
| A no to either | `network.confirm.declined` | Close |
| Scanning | `network.window.running` | Stop now |
| The scan fails | `network.scan.failed` | Close |
| No report to draw in | `network.window.no_report` | Close |

No button is chosen; Enter and the space bar do nothing until Tab, on every step. The X, Esc, ten minutes without an answer, and a window that ends without answering (or writes nothing at all) count as «No» (or «Not now»). «Stop now», and closing the window while it scans, stop the scan as Ctrl+C does. The scan starts only once the window shows that it is running and how to stop it. «Shows» means the step was sent to the window: the program wrote it to the window's input, and the window had not ended; it does not mean the step was seen painted on the screen. If that step cannot be shown, nothing is sent, nothing of the scan is kept, the report is neither drawn nor opened, and a console, if there is one, says `network.scan.failed`. The network's confirmation (and the organisation's) is kept only once the scan has ended without an error: it finished, or it was stopped after it had started sending, with what it found. When the running step cannot be shown, or the scan fails, which includes a stop before its first send (the scan then ends with the stop as its error), nothing in `~/.rosmarops/home/` is written or changed and the next time asks again, as the text that ends in «Nothing was saved.» (`network.scan.failed`) says. A scan that ends well keeps the same files as before. The problems notebook gets the entry of any window that fails (`step_failed` in the `notify` step, from the closed lists), the same one as when the window cannot open.

Only a development build passes the window its self-test variables: the one built without a version (`go build`, `go run` or `go test`, which say `0.1.0-dev`). Any build with a version number drops them: a release `X.Y.Z`, a prerelease `X.Y.Z-something` that `release.yml` publishes, the test exe of the network-window job (`X.Y.Z-test.N`) and a journeys candidate (`X.Y.Z-journeys.N`). So the window never answers a step by itself on a person's computer, «Scan my network» and «Yes» included. The CI self-tests and screenshots run under `go test`, so they still drive the window. The usage statistics window follows the same rule ([ADR 0034](0034-one-question-after-the-first-review.md)). If the scan ends well there is no result screen: the window closes and the report opens.

The window is a PowerShell WinForms script, as before, kept open: a dedicated runspace reads the program's next step from its input into a queue that a UI timer drains, the same reader as the connect window. Each answer carries the step's number, so it is never read for another step.

Arriving by link, Windows gives the program a console of its own. The program leaves it (`FreeConsole`) before the window opens, and starts PowerShell with `CREATE_NO_WINDOW`. The console shows for an instant and closes; nothing else is on the screen while the window is open, or after. Removing that instant would need the executable built as a window program, which would change every command. If the window cannot be shown and there is no console, nobody is asked and nothing is scanned. Typed, the command then says `network.no_console`; arriving by link, nothing is shown at all. A `network scan` typed with no console on Windows is no longer refused: it opens the window. Typed in a console, the console still prints the result and where it is kept.

Before the person presses anything, the command writes only what every command does at its start, plus the problems notebook's entry if the window cannot open: the reports folder is put in order, and the integrity check, common to every command, records an accepted change of the program in `state.json` or, on a mismatch it cannot accept, writes the minimal red report. Nothing else.

On macOS and Linux the conversation does not change. There the link is not registered, so it only arrives typed in a terminal (`rosmarops rosmarops://network/scan/<code>`); it then has the same conversation as `rosmarops network scan` in that console, with every text in view before any answer is read. With no console, nobody is asked and nothing is scanned, as on Windows.

**The report, drawn again.** When a scan ends well, on any system, RosmarOps draws «My home» in the last review's HTML pages, in every language the review wrote: in each page it replaces only the parts between the «My home» marks (the list's section, the map's legend) and, in the map's data, only the home's nodes, lit sets and layouts; every other byte stays as the review wrote it. It does this with the last review saved: no new review, no network, and writing only the pages in the reports folder, each written in full only once all were drawn. The pages then open on «My home» when the address has no fragment; a page a review writes opens as before. Then RosmarOps opens the report as it does after a review on that system. With no review to draw in, or any other failure to draw it, nothing is opened and the window (the console off Windows) says `network.window.no_report`.

A review that is rebuilt after the console's questions now keeps «My home», so the rewritten page draws it.

**A scan that does not finish.** What it found until then is kept, the drawn home uses it, and the report opens as after a scan that finishes. The program tells the two causes apart without changing the scan: the person stopped it (Ctrl+C, «Stop now» or closing the window), or it reached its own 2-minute limit. The console says `network.result.stopped` or, as before, `network.result.incomplete`. The devices file keeps the cause per network in an optional `unfinished` field, `"stopped"` or `"limit"`, beside `not_read`; a scan that finishes removes it, and the file stays at version 1. It never leaves the computer: «My home» is not part of the report's JSON, the results package or any other output. Both views of «My home» say it (`home.unfinished.stopped` or `home.unfinished.limit`), just before the methods the scan could not use and with their classes.

**Scan again.** With devices drawn, «My home» ends with `home.again` and the same block as the empty home: the button (only with the review's code), `home.off.opens`, `home.off.console` and the command. In the map it follows the device lists; in the list it follows the last group of devices, before the closing paragraphs.

**The report's other changes.** With no scan, the «My home» legend is not written. The footer keeps only `html.r3.footer`; `html.r3.method` becomes the last paragraph of the «How was this calculated?» fold.

**Texts.** New: `network.result.stopped`, `home.unfinished.stopped`, `home.unfinished.limit`, `home.again`, `home.off.opens`, `home.off.console`, `network.window.yes`, `network.window.no`, `network.window.close`, `network.window.stop`, `network.window.running`, `network.window.no_report`. Changed: `network.no_console`. Removed: `home.off.how`, `home.off.then`. All signed by the owner.

## What it replaces

- In [ADR 0064](0064-local-network-scan-only-when-asked.md), «only `rosmarops network scan`, typed by the person in a console»: the scan also starts from the report's link, through that same command.
- In [ADR 0077](0077-fix-link-opens-the-window.md), «Anything else (another action, …)»: `rosmarops://network/scan/<code>` is the one other link RosmarOps opens.

## Proof

- `TestNetworkLinkExactForm`, `TestNetworkLinkNoScanWithoutPress`, `TestNetworkLinkGoesThroughCommand`, `TestNetworkOneWindow`, `TestNetworkNoWindowNoConsole`, `TestNetworkScanWindow`, `TestNetworkScanWindowSteps`, `TestNetworkScanStopNow`, `TestNetworkScanLimit`, `TestNetworkScanDrawsTheReport`, `TestWindowTalk`, `TestRunningStopsOnStopNow`, `TestNetworkScanNotWithoutRunningStep`, `TestNetworkNothingSavedWithoutRunningStep`, `TestNetworkNothingSavedWhenScanFails`, `TestNetworkLinkOutsideWindows`, `TestWindowRunningNotShown`, `TestNetworkWindowNoAnswerNoScan`, `TestNetworkWindowNoSelfTestWhenPublished`, `TestNetworkWindowTitleNotSplitByMaker`, `TestNetworkRunningStepNotShownIsNoted` and `TestNetworkWindowCommandEnv` (Windows); for the usage statistics window, `TestUsageWindowNoSelfTestWhenPublished`, `TestUsageWindowCommandEnv` and `TestUsageWindowPublishedClosedFromOutside` (Windows), `TestReportCodeNeedsAReport`, `TestEmptyReportOpensNoLink`, `TestLinkUsesTheReviewsFolder` and `TestScanLinkCodeAndRewrite` (cmd/rosmarops); `TestParseNetworkScanLink` (internal/guard).
- `TestHomeRewriteIsTheSamePage`, `TestHomeRewriteNeedsTheMarks`, `TestHomeRerenderWritesOnlyReports`, `TestEmptyHomeButton`, `TestHomeLegendOnlyWithAScan`, `TestMethodologyInTheFold`, `TestHomeUnfinishedLine` and `TestHomeScanAgain` (internal/report); `TestSetUnfinished` (internal/homestore); `TestRebuiltReviewKeepsTheHome`.
- `tests/trust/home_rerender_test.go`: drawing the home links no network package.
- `tests/trust/scan_link_runtime_test.go`: the real binary, opened with the link and nobody to answer, with the latest report's code and with another one, makes no internet socket call under strace, changes nothing in `~/.rosmarops/home/` and leaves the report's pages byte for byte; another code only says `guard.link.invalid`.
- On Windows, `TestNetworkWindowSelfTest` walks every step in the real window, and the network-window job captures each step, the main question and «Is this your network?» also at 150 %, and the screen right after arriving by link.
- Unchanged and still passing: `tests/trust/guard_link_test.go`, `no_registry_write_test.go`, `localscan_scope_test.go` and `no_network_test.go`.
