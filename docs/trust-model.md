# RosmarOps — Trust Model

## Why this document exists

RosmarOps reads the configuration of the AI agents on your computer, your repositories and parts of your operating system. From a permissions standpoint, that is the same shape malware has.

The only reason to trust RosmarOps is that **you can check what it does**. This document lists every claim we make and how you can check it yourself.

---

## What RosmarOps never does

If you ever see RosmarOps doing any of these things, treat it as a critical bug.

- **It never connects anywhere without your permission.** Without it, the program opens no connection at all: not to send data, not to check for updates, not for anything. With it, see «What it sends, only with your permission» below.
- **It never sends anything you haven't approved.** It keeps a local list of problems it runs into (error codes, version and system, never your files, paths, names or keys). It sends that list only when you press «Send», or after you tick «Send the next ones without asking», which you can untick at any time. Every send is listed in rosmarops-sends.log.
- **It never changes your files, settings, repositories, keys or agents, unless you press «Fix it».** It reads. The report tells you what to change; you, or your own agent with your approval, make the change. For five findings RosmarOps can make that change itself, only when you press «Fix it» on that finding in RosmarOps's own window or answer yes to `rosmarops fix <id>`, after it tells you which file changes and what for: it changes that one setting and nothing else in the file, never a key or other secret, keeps the previous value in `~/.rosmarops/guard/log.jsonl` so that «Undo» can put it back, and never does it during a review, from Claude Code, from the plugin or from the report (see claim 3).
- **It never prints a secret in full.** Not in the report, not in its logs, not in its state.
- **It never writes outside its own folders** (see claim 3).
- **It only lists folders when it looks for your projects.** The project search never enters, below a root: a hidden folder; `AppData` (Windows), `Library` (macOS) or `snap` (Linux) under the user's folder; a symbolic link, junction or any other reparse point; a folder on another file system than its root's; a network file system; or a cloud placeholder not present on disk. It only lists folders: it never opens a file. Project search: at most 30 seconds and 200,000 folders read, at most 6 levels below each root, and at most 100 repositories found (`MaxRepos`; repositories listed by the person are always kept). A search over budget stops, keeps what it found and the previous run's repositories that still exist, and adds a yellow finding `project_search_incomplete`.
- **It only checks that your apps' folders exist.** On Windows, to say which apps with personal data an agent that trusts your home folder can reach, RosmarOps asks whether the folders of ten apps exist (Signal, Telegram Desktop, Slack, Discord, Chrome, Edge, Brave, Firefox, Thunderbird and Outlook), at the place each vendor documents. It never opens, lists or reads anything inside them, and never asks about a folder on the network. The list stays in memory: it appears in the HTML report and, encrypted, in your results package, and in no other file. On macOS and Linux it asks about none of them.
- **It never creates scheduled tasks.** The report gives you the exact command for a weekly review; you, or your agent with your approval, create the task.

## What it sends, only with your permission

Nothing leaves your devices unless you approve it first.

- RosmarOps sends nothing unless you approve it. If you connect this computer to your space, it sends only your results, encrypted, only to app.rosmarops.com, after each check. You can disconnect at any time. Every send is listed in rosmarops-sends.log, in the data subfolder of your reports folder (on Windows, %USERPROFILE%\.rosmarops\reports\data\rosmarops-sends.log).
- It connects only to app.rosmarops.com, over HTTPS on port 443. It never sends your keys, files, settings or the report in clear, and never checks for updates.
- If you press «Send» when RosmarOps finds a problem, it sends that problem list to app.rosmarops.com. No account is needed and nothing links it to your space. If you write your email, we use it only to answer you.
- If you turn on usage statistics, after each check it sends a short summary (format usage.v1) to app.rosmarops.com, only while the state records that you turned them on: its version, your system and how you installed it, the agents it found, the score, class and finding codes, whether your space and the Claude Code plugin are connected, and a random install id. Never paths, file, project or computer names, keys or the content of your settings. Turn them off at any time with `rosmarops usage off`; the last summary sent is in rosmarops-usage-last.json, next to rosmarops-sends.log. Details: [usage-statistics.md](usage-statistics.md).

---

## Claims and how to check them

| # | Claim | How to check it |
|---|-------|-----------------|
| 1 | The source code is public, under AGPL-3.0 | The GitHub repository and its `LICENSE` file. The full commit history is visible. |
| 2 | Only one part of the program can use the network, and only with your permission | Run `go list -deps ./cmd/rosmarops` with `GOOS=windows`, with `GOOS=darwin` and with `GOOS=linux`: only `internal/spacenet` brings in `net`, a package starting with `net/`, or `crypto/tls`. `tests/trust/no_network_test.go` checks this for each system and checks the compiled binary. It also runs the program on Linux while tracing its network system calls: without permission, a single connection attempt fails the test. With permission and a local proxy that only records, the only connection the program may ask for is `app.rosmarops.com:443`, and a program built to send anywhere else fails. |
| 3 | It writes only inside `~/.rosmarops/`, where it keeps its state, its configuration (created once at install, and changed only when you dismiss or accept a finding, or mark a key saved in git as changed) and the kit key file (`~/.rosmarops/kit.dpapi` on Windows, `~/.rosmarops/kit.key` on macOS and Linux), and the reports folder you configure (by default `~/.rosmarops/reports/`; `~/RosmarOps/` on Linux); and, only when you press «Fix it», the one agent settings file that fix names | Every file write in the source goes to one of those two places. `tests/trust/no_writes_out_of_scope_test.go` runs the program in a sandbox and fails if anything is written outside `~/.rosmarops/` and the reports folder in use. RosmarOps never writes, creates or changes the permissions of the company configuration, the administrator fingerprint list, or their folders. **One exception, only when you ask:** «Fix it» writes the one agent settings file a fix recipe names (Claude Code's `settings.json` in your home, or Grok Build (ex Cursor)'s `~/.cursor/sandbox.json`) and its log in `~/.rosmarops/guard/`. It refuses a link, a managed or company file, a file that changed while you read the question, and a file it cannot write back without losing part of it, such as one with comments. `tests/trust/guard_fix_scope_test.go` runs the program answering yes and no and fails on any other write, any secret in the log, or an Undo that does not restore the file exactly; `TestGuardNeverFromReview` fails if a review writes either. |
| 4 | Secrets are never shown in full | The preview must be: first 4 chars + ` ... ` + last 4 chars of the matched value; for a wallet recovery phrase, no characters at all, only the number of words. Never the full value. Never the middle. Tested. The graph of what each agent can reach stores only a salted fingerprint of each key, never the value. `tests/trust/no_full_secret_leak_test.go` and `no_secret_in_graph_test.go` feed known fake secrets and fail if the full value appears in any output, log or state; for a fake recovery phrase, if any one of its words does. |
| 5 | The visual report loads nothing from outside your computer | The HTML report has its styles and script inside the file, and no external fonts, images or links. `tests/trust/no_external_in_html_test.go` checks it. |
| 6 | The export for your AI never includes secrets | The «Copy for your AI» text contains no secret values, previews or fingerprints, and replaces your user folder with `~`. If you paste it into an AI in the cloud, it leaves your computer because you paste it, and the report says so next to the button. Checked by `no_full_secret_leak_test.go`. |
| 7 | The share card identifies nothing | The card contains only the score, the band, the counts, the date and the method version. `tests/trust/no_identity_in_card_test.go` checks it. |
| 8 | Its configuration is plain data | `config.json` is JSON with no executable content, validated against `schemas/config.v1.json` every time it is read. |
| 9 | It checks its own integrity | The first time you set it up, RosmarOps records a fingerprint of its own program and of its configuration. On every later run it compares them. If the configuration changed, it shows you what changed and asks whether you made the change. If the program changed, it shows the old and new version and fingerprint and asks whether you installed it; compare the new fingerprint with the one published for that release. If you say no, nobody answers, or it is running as a scheduled review, it stops with a red report. If its state is lost, it treats that as a change, never as a fresh start. On a computer your company manages, a new version is also accepted without asking you when the administrator fingerprint list holds it with its version: `binaries.sha256` in the RosmarOps folder of ProgramData (Windows) or in `/etc/rosmarops/` (Linux), read only if that list and its folder are owned by, and writable only by, administrators. Neither the list nor the Store ever accepts an older version, or the same version with another fingerprint. The company configuration (`company.json`, same folder) is read only after the same check, and when it is the configuration in use, a change to it is recorded and reported, not aborted. **Limit:** this catches unintended changes to the program and its configuration. It does not protect against someone who can already write with your user account: a replaced program does not check itself. For that, check the attestation and the published checksum (see «At release»). |
| 10 | The weekly review notification names nothing | When a scheduled review finishes, Windows shows a notification with an agent's name, its score and the counts: no repositories, services, paths or secrets in its text. RosmarOps registers nothing in Windows: the notification appears under Windows PowerShell's app identity, and Windows keeps it in its notification center with the path to the report, so that clicking it opens the report. If Windows does not allow notifications, RosmarOps opens the report in your default browser instead. `tests/trust/no_identity_in_notification_test.go` checks the text. |
| 11 | It never looks inside your apps' folders | `tests/trust/personal_apps_test.go` locks everything inside the folders and still finds them; it parses the reader's code and fails on anything of `os` but `Stat` or anything that walks a folder; on macOS and Linux it fails if any folder would be asked about. `cmd/rosmarops/personalapps_test.go` runs a review and fails if any file other than the HTML pages and the encrypted package names an app or its folder ([ADR 0102](decisions/0102-personal-data-apps-in-home-folder-trusted.md)). |

Integrity check (invariant 8). On startup, the binary computes its own SHA-256 and compares it against `state.integrity.vigil_binary_sha256`, and the SHA-256 of the configuration in use against `state.integrity.config_sha256`. A mismatch, a lost state, or a reference at zero after a run aborts with a minimal red report and one finding (`binary_hash_changed` or `config_hash_changed`), unless one of these accepts it:
- **The person**, who confirms it in the console.
- **A Microsoft Store update** (Windows): the process runs with RosmarOps's own package identity, the package family name `AlbertGarciaPujadas.RosmarOps_<publisher id>` fixed in the code; its executable is inside the package's own installed folder as Windows reports it (`GetCurrentPackagePath`), never the `%LOCALAPPDATA%` alias; and its package version equals the running binary's version. The package signature is the one Windows verified when it installed the package from the Store; RosmarOps does not accept a package with any other identity.

The Store never accepts a version older than `state.engine_version`, or the same version with a different SHA-256. An accepted change records the new references and how it was accepted (`binary_accepted_via`), and the report says so. Signed releases (Authenticode, Apple) will add a signature check; until then this is the only automatic path.

`session-check` and `statusline` check integrity like every command, but on a mismatch they never ask and never write: they print one line saying RosmarOps changed and that running it confirms the change, and exit 0. The next `rosmarops run` handles it as today.

Space key on each computer. RosmarOps keeps your space key and this computer's sending credential on each connected computer, so it can lock and send your results after each check without asking you. On Windows they are protected with DPAPI for the current user (~/.rosmarops/kit.dpapi). On macOS they are in a file only your user can read (~/.rosmarops/kit.key, 0600, in a 0700 folder), and protection on disk comes from FileVault. This protects them from other users of the computer and from copies of the disk or backups. It does not protect them from a malicious program running as you: such a program can use them the same way RosmarOps does.

---

## At release

Every release on GitHub includes:

- the Windows program, `rosmarops.exe`, and the macOS preview, `rosmarops-macos-apple-silicon` and `rosmarops-macos-intel`, with a `SHA256SUMS.txt` file;
- a **GitHub artifact attestation** that ties the program to the exact commit and the GitHub workflow that built it. Check it with `gh attestation verify rosmarops.exe --repo qtorb/rosmarops` (on macOS, `gh attestation verify rosmarops-macos-apple-silicon --repo qtorb/rosmarops`);
- a **reproducible build**: building the tagged commit from a clean git clone with Go 1.24.7 and the documented commands (`GOTOOLCHAIN=go1.24.7 go run ./tools/winres -version <tag without v>`, then `GOTOOLCHAIN=go1.24.7 CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-X main.version=<tag without v>"`; before v0.7.3 only the second) produces a `rosmarops.exe` with the same SHA-256 as the one in the release. For macOS, build with `go build` alone, with `GOOS=darwin GOARCH=arm64` or `GOOS=darwin GOARCH=amd64`. Up to v0.29.0 the Mac binaries were not signed, and that build has the same SHA-256 as the release. From the first release signed by Apple on, the published Mac binary carries a signature that a build does not. Once `codesign --remove-signature` has run on both, they are identical except the 8 bytes of `__LINKEDIT`'s `vmsize` (`.github/scripts/macos-compare-unsigned.sh`, [ADR 0097](decisions/0097-mac-binaries-signed-and-notarised.md)).

---

## What we do not claim yet

- **The program is not signed with a code-signing certificate.** Windows SmartScreen may warn you the first time you run it. Use the attestation and the checksum above to check it instead.
- **No independent security review has been published.**
- **RosmarOps does not see everything.** It reads configuration at rest. For an installed AI app it may also read the app's version, to tell you what that version is known to carry according to public sources and to RosmarOps's own reading of the maker's installers. It does not see what an agent does while it runs, settings that exist only inside an app's database or on a vendor's servers, or anything you set only in one terminal session. Nor does it see a usage-statistics or error-report switch that you set only as an environment variable of your system, outside the agent's settings files. The report lists what it assumes and what it could not read, and never counts what it could not read as clean.

---

## Reporting a trust violation

If you see behaviour that contradicts any claim above:

1. Stop running the program.
2. Report it as described in `SECURITY.md`.

A trust violation is the most serious kind of bug in this product.
