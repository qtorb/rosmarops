# Context for Claude Code

You are helping build **RosmarOps** — a local security auditor for AI-first builders that maps the agentic attack surface: what each AI agent on the machine can do, which credentials it can reach, and how one agent can compromise another. It reads configuration at rest (read-only, local, zero network), builds a capability graph, and reports findings with evidence. For an installed AI app it may also read the app's version, to say what that version is known to carry; it never runs the app and opens nothing inside it except, on a Mac, the version key of its `Info.plist`. v0.1 is Windows-first, written in Go, open source under AGPL-3.0.

This file is read by Claude Code on every session. Treat its contents as fixed unless explicitly told otherwise by the human owner.

---

## Read first, before writing any code

1. `docs/trust-model.md` — non-negotiable invariants this project must satisfy.
2. `schemas/v2/graph.v2.schema.json` — the capability-graph model the engine emits. This is the contract for the v2 engine.
3. `schemas/report.v1.json`, `schemas/config.v1.json`, `schemas/state.v1.json` — the legacy v1 data model. Being retired: v2 is the product’s data model going forward, and the v1 collectors (the code that reads configs from disk, notably `internal/scan/mcp`) are migrated to populate the v2 graph and removed as each is replaced — not before.

If you have not read these in the current session, stop and read them. Do not skip.

---

## Project status

- **Phase**: 2B (engine + Windows adapter for personal dogfood use).
- **Out of scope for now**: macOS/Linux adapters, signed releases, web viewer, hosted layer, suite abstractions. (scope under review against the v2 graph model)
- **In scope**: everything listed in `README.md` under "What it audits (v0.1, Windows)".

### Note on Claude Code self-audit

The owner uses Claude Code to build this project. Claude Code itself is therefore part of the AI-first attack surface that RosmarOps must audit from v0.1, not deferred. Treat `claude-code` as a first-class MCP host alongside Cline, Cursor, Continue, Aider. Its config locations on Windows (typically under `%USERPROFILE%\.claude\` and `<project>\.claude\settings.json`) must be discovered and hashed like any other agent.

---

## Non-negotiable invariants

These cannot be violated by any code you write. They are the product.

<!-- Albert signed the connected-space change (CTO-13, the nine points, one program) on 2026-11-01 at 11:51; this replaces the former "no outbound network" invariant. -->
1. **Network only in `internal/spacenet`, only with permission.** No package except `internal/spacenet`, and `internal/localscan` as described below, imports `net`, `net/*` or `crypto/tls`, or opens a socket. `internal/spacenet` may only use HTTPS to the fixed host `app.rosmarops.com` (port 443, standard TLS verification, no redirects, no other host except an `HTTPS_PROXY` tunnel to that host); only with the person's permission: for the space, the permission recorded in the state; for the problem list, pressing «Send» at that moment or «Send the next ones without asking» recorded in the state; for usage statistics, the person's «yes» to the question, recorded in the state. Only to connect this computer, send locked results packages of this computer, disconnect, send the problem list (format problems.v1), and send usage statistics (format usage.v1) while the state records the person's «yes» and they have not turned them off. Results packages are always encrypted end to end; the problem list carries only the problems.v1 fields. Any other network use: stop and ask the human owner.

   <!-- Albert signed the «Scan my network» link (rosmarops://network/scan/<code>) on 2026-12-27 (BA-155). -->
   **Local network scan, only when the person asks for it.** Besides `internal/spacenet`, only the package `internal/localscan` may open sockets for the scan, and only when the person presses «Scan my network» at that moment, after reading the text that explains what it will do: never on its own, never scheduled, never from `session-check` or `statusline`. The HTML report may show a `rosmarops://network/scan/<code>` link. The link only opens RosmarOps's own «Scan my network» window, and only if the code is the one in RosmarOps's latest report on this computer; it never starts a scan, which still needs «Scan my network» in that window. The link carries only that code. Only one «Scan my network» window is open at a time. Only on a network the person has marked as theirs: if Windows has it as «public», or the person does not confirm it is their home, it is not scanned. The confirmation is saved per network (identified by the gateway and its MAC) and asked for again if the network changes. If the computer looks like an organization's (joined to a domain, managed by MDM or with a corporate DNS suffix), it also asks the person to confirm that they are responsible for the network or have permission from whoever runs it. It only does three things: read the system's neighbour table, without sending anything; send one mDNS query to 224.0.0.251 and one SSDP search to 239.255.255.250, receiving the answers only on the socket it asked from; and read, with a `GET` request without credentials, the UPnP description at the address the device itself announces, only if that address is in the same subnet; that read checks that the address is private, does not follow redirects, waits at most 3 seconds and reads at most 64 KB. It never listens on a wildcard address or on a fixed port. It never scans ports or sends NetBIOS queries (they need their own sign-off). It never sends credentials, never tries passwords, never exploits flaws. At most 5 sends per second; it stops after 120 seconds. What it gets for each device (address, MAC, manufacturer, announced names and services, model from the UPnP description) is kept only in RosmarOps's folders and only leaves inside the encrypted results packages the person already allows.

   <!-- Albert signed the start window and its link on 2026-12-30 (BV-442). -->
   **The start window may open the space in the browser.** When the person presses «Open my space» in RosmarOps's start window, RosmarOps asks the system to open https://app.rosmarops.com in the default browser. The browser makes that connection; RosmarOps opens no socket for it and adds nothing to that address.

2. **No writes outside scope.** Only six write targets allowed:
   - `~/.rosmarops/state.json`
   - the kit key file: `~/.rosmarops/kit.dpapi` (Windows) or `~/.rosmarops/kit.key` (macOS and Linux)
   - `~/.rosmarops/config.json`: created once at install if it does not exist, and rewritten only when the person changes which findings are dismissed or accepted, or marks a key saved in git as changed.
   - the configured reports directory (default `~/.rosmarops/reports/`; `~/RosmarOps/` on Linux).
   - the data folder of the home part: `~/.rosmarops/home/` (inventory, names the person gives, confirmed networks).
   - the Guard folder `~/.rosmarops/guard/` (the fix log), and the one agent settings file a fix names, under the rule below.
   No other `os.Create`, `os.WriteFile`, `os.OpenFile`, `os.Rename`, `os.Remove` or `os.MkdirAll` calls outside these paths.
   RosmarOps never writes, creates or changes the permissions of the company configuration, the administrator fingerprint list, or their folders.
   In repository mode (`rosmarops repo <path> --out <folder>`) the only write target is the folder given with `--out`; it writes neither `state.json` nor `config.json`.

   <!-- Albert signed the «Fix it» link (rosmarops://fix/<finding id>) on 2026-12-21 (BA-142, on top of Guard v1). -->
   <!-- Albert signed what opening the «Scan my network» link writes on 2026-12-28 (BA-156). -->
   <!-- Albert signed the confirmation window and the accept and dismiss links on 2026-12-31 (BV-455). -->
   **Fix with one click, only when the person asks for it.** RosmarOps writes to an AI agent's settings file only to apply a fix recipe, and only when the person presses «Fix it» on that finding at that moment, in RosmarOps's own window (including the one it opens after a review the person started or from its start window) or in the console (`rosmarops fix`), after reading the text that says which file changes and what it adds or changes: never on its own, never scheduled, never by the review itself (`run` never writes an agent file), `session-check`, `statusline`, the weekly task, the plugin or the HTML report. The HTML report and the person's space may show a `rosmarops://fix/<finding id>` link. The link only opens RosmarOps's own confirmation window on that finding, and only if the finding is in RosmarOps's latest report on this computer; it never applies a fix, which still needs "Fix it" in that window. The link carries only the finding id. The protocol is registered only in the MSIX package manifest; RosmarOps never writes it into the Windows registry. The person's Workspace may also show `rosmarops://accept/<problem id>` and `rosmarops://dismiss/<problem id>` links. They only open RosmarOps's own confirmation window on that problem, and only if it is in RosmarOps's latest report on this computer; they never accept or dismiss anything, which still needs the person to confirm in that window. They carry only the problem id and are registered only in the MSIX package manifest. The other links RosmarOps opens are the report's `rosmarops://network/scan/<code>` link of invariant 1 and the space's `rosmarops://run` link below. Opening it never writes an agent's settings file, and nothing about the home network is scanned or saved until the person presses «Scan my network» in that window.
   - A fix recipe has a stable code and fixes, in the code, the agent, the settings file and its scope, and the exact key or rule it adds or changes and its value. RosmarOps writes nothing that is not a recipe of that list; each new recipe needs the owner's sign-off.
   - It writes only the user or project settings file of an agent that the report names for that finding, in the person's own home or in a project the review found. It writes a project's personal file (such as `.claude/settings.local.json`) and not a file shared in git, unless the person chooses the shared file at that moment.
   - It never writes the agent's managed or company settings (for example Claude Code's `managed-settings.json`, `managed-settings.d/` and `managed-mcp.json`, Gemini CLI's system settings and system defaults, or any file under a system folder or owned by another account), a file that is a symbolic link, junction or other reparse point, or a file it cannot parse and write back without losing anything else in it.
   - It never writes, moves or deletes a key, token, password or other secret, and never writes one into any file.
   - Before writing, it records in `~/.rosmarops/guard/log.jsonl` the previous value of the exact key or list entries the recipe changes (or that they did not exist), never any other part of the file, with the time, the finding and recipe codes, the file's path, and the SHA-256 of the file before and after. It writes atomically (a new file in the same folder, then a rename) and only if the file has not changed since it was read; otherwise it writes nothing and says so.
   - «Undo» puts that previous value back only if the key still holds the value the fix set; otherwise it writes nothing and says so. Undo is logged the same way.
   - The log is kept 400 days; then it is deleted. Nothing of this leaves the computer.

   <!-- Albert signed the start window and its link on 2026-12-30 (BV-442). -->
   **Start window, only a click starts a review.** On Windows, opening RosmarOps with no arguments, from the Start menu or with a double click, shows RosmarOps's own start window; it never starts a review on its own, and a review starts only when the person presses «Review now» there. The person's space may show a `rosmarops://run` link, with no code and no other data: it only opens the start window and never starts a review. The protocol is registered only in the MSIX package manifest. Only one start window is open at a time; opening it again brings the open one to the front. The start window itself writes nothing; «Review now» writes what a review writes.

3. **No secrets in logs or reports.** Secret matchers return `{type, file, line, redacted_preview}`. The preview must be: first 4 chars + ` ... ` + last 4 chars of the matched value; for a wallet recovery phrase, no characters at all, only the number of words. Never the full value. Never the middle. Tested.

4. **Fail-secure.** Any non-recoverable error → overall report status is at least `yellow`. Status `green` requires zero errors and zero new findings. This is enforced in the status reducer, not left to caller discipline.

5. **Forced exclusions in recursive scans.** Always skip, hardcoded, not configurable:
   ```
   node_modules, .git, .next, dist, build, coverage, target,
   .venv, venv, __pycache__, .pytest_cache, .mypy_cache,
   .ruff_cache, .turbo, .parcel-cache
   ```
   The project search never enters, below a root: a hidden folder; `AppData` (Windows), `Library` (macOS) or `snap` (Linux) under the user's folder; a symbolic link, junction or any other reparse point; a folder on another file system than its root's; a network file system; or a cloud placeholder not present on disk. It only lists folders: it never opens a file.

6. **Resource limits, hardcoded:**
   - Files >2 MB are not opened for content scan.
   - Project search: at most 30 seconds and 200,000 folders read, at most 6 levels below each root, and at most 100 repositories found (`MaxRepos`; repositories listed by the person are always kept). A search over budget stops, keeps what it found and the previous run's repositories that still exist, and adds a yellow finding `project_search_incomplete`.
   - Global scan timeout: 15 seconds per project to scan, at least 300 and at most 1,200 seconds, computed once per run after the projects are found and counted from the start of the project search. Hard cap (signed by Albert 03-11 11:06, BV-155).
   - Per-repo timeout: 60 seconds. Repo over budget → yellow finding "scan_timeout", continue with next repo.

7. **Per-repo isolation.** Each repo scan runs in its own context with `defer`/`recover` for the equivalent of try/finally. One repo failing must not abort the run.

8. **Self-integrity check.** On startup, the binary computes its own SHA-256 and compares it against `state.integrity.vigil_binary_sha256`, and the SHA-256 of the configuration in use against `state.integrity.config_sha256`. A mismatch, a lost state, or a reference at zero after a run aborts with a minimal red report and one finding (`binary_hash_changed` or `config_hash_changed`), unless one of these accepts it:
   - **The person**, who confirms it in the console.
   - **The administrator fingerprint list**: `binaries.sha256` in the RosmarOps folder of ProgramData (Windows, resolved with `SHGetKnownFolderPath`, never from the environment) or in `/etc/rosmarops/` (Linux). The running binary's SHA-256 appears in it with the same version as the running binary. Before reading the list, RosmarOps checks that the list and its folder are owned by, and writable only by, administrators: on Windows, Administrators, SYSTEM or TrustedInstaller, with no write, delete or permission-change entry for any other identity, CREATOR OWNER included; on Linux, root, with neither the file nor any parent folder writable by group or others; and neither a link. A list that fails the check, or has a malformed line, does not exist for RosmarOps.
   - **A Microsoft Store update** (Windows): the process runs with RosmarOps's own package identity, the package family name `AlbertGarciaPujadas.RosmarOps_<publisher id>` fixed in the code; its executable is inside the package's own installed folder as Windows reports it (`GetCurrentPackagePath`), never the `%LOCALAPPDATA%` alias; and its package version equals the running binary's version. The package signature is the one Windows verified when it installed the package from the Store; RosmarOps does not accept a package with any other identity.

   Neither the list nor the Store ever accepts a version older than `state.engine_version`, or the same version with a different SHA-256. With the company configuration in use and no user configuration, a lost or missing state is accepted as a first run only if the binary passes the list or the Store check. An accepted change records the new references and how it was accepted (`binary_accepted_via`), and the report says so.

   The company configuration (`company.json`, same folders) is read only if it passes the same ownership check; otherwise it is ignored and the report says so. When it is the configuration in use, a change to it is recorded and reported, not aborted. Signed releases (Authenticode, Apple) will add a signature check; until then these are the only automatic paths.

   `repo` (repository mode) neither reads nor writes the state and does not compare the binary with any earlier run: it is meant for a throwaway runner where the caller has already checked the binary's SHA-256 against the release. Its report says so (`integrity: checked_by_caller`).

   `session-check` and `statusline` check integrity like every command, but on a mismatch they never ask and never write: they print one line saying RosmarOps changed and that running it confirms the change, and exit 0. The next `rosmarops run` handles it as today.

   <!-- Albert signed the start window's integrity rule on 2026-12-30 (BV-442). -->
   The start window (RosmarOps opened with no arguments or through `rosmarops://run`) does not compare the binary when it opens: it only reads the latest report and the state to show them, and writes nothing. The integrity check runs when the person presses «Review now», as at the start of every review, and «See findings» runs it as `rosmarops findings` does.

---

## Coding conventions

- **Language**: Go 1.22+, single module.
- **CLI framework**: Go standard library `flag` with an in-house dispatcher (decision 2026-10-25, G4).
- **JSON Schema validation**: in-house validator limited to the keywords our schemas use; gojsonschema only as a test oracle (decision 2026-10-25, G2–G3). Schemas are loaded on startup; fail fast on invalid config/state.
- **Hashing**: SHA-256 only, lowercase hex.
- **Time**: UTC in JSON outputs (`time.RFC3339`); local time in Markdown headers.
- **Errors**: wrapped with `fmt.Errorf("...: %w", err)`. Never swallow without logging.
- **Logging**: stdlib `log/slog`. No third-party log libraries.
- **Dependencies**: minimal. Each new third-party dep needs explicit human approval. We are a security tool — every dep is part of our attack surface.
- **Language of user-facing text**: English is the default and the source language. Every human-readable string shown to the user (report, CLI messages, finding texts) must come from a message catalog keyed by a stable code (embedded JSON, one file per language); other languages (es, …) are translations that fall back to English for missing keys. When the user does not pass `--lang`, RosmarOps follows the Windows display language if a translation exists for it, and English otherwise; Catalan, Galician and Basque fall back to Spanish; `--lang` always wins. Every run writes the report in every available language, each page linking to the others. The graph and every JSON output carry no user-facing prose — only ids, enums, stable codes and technical detail. Translations are supplied by the human owner: never write or edit translated copy.

---

## Suggested file layout

```
cmd/rosmarops/main.go                 # entrypoint, command dispatch
internal/
  config/                             # load + validate config.json
  state/                              # load + persist state.json
  report/                             # build Markdown + JSON sidecar
  finding/                            # Finding type, severity reducer
  hash/                               # sha256 helpers
  scan/
    runner.go                         # orchestrates all checks with timeouts
    secrets/                          # regex matchers + redaction
    repos/                            # git status, hooks, history scan
    deps/                             # package.json, lockfile parsing
    workflows/                        # .github/workflows analysis
    vscode/                           # extensions + settings.json
    mcp/                              # cline_mcp_settings.json etc.
    shellprofile/                     # platform-agnostic interface
  platform/                           # abstract platform interface
    interface.go
adapters/
  windows/                            # PowerShell-backed implementations
    extensions.go
    profile.go
    defender.go
    scheduled_tasks.go
schemas/                              # vendored copies of the JSON schemas
  v2/graph.v2.schema.json             # v2 capability-graph model (current contract)
  config.v1.json
  state.v1.json
  report.v1.json
tests/
  trust/                              # mechanical enforcement of invariants
    no_network_test.go
    no_writes_out_of_scope_test.go
    no_full_secret_leak_test.go
  unit/
  integration/
```

---

## Quality bar

- Every check has at least one unit test using a fake filesystem (`testing/fstest` or similar).
- Trust tests in `tests/trust/` are mandatory. They mechanically prove the invariants:
  - `no_network_test.go`: checks that the build has no networking packages, symbols or socket calls, then runs the binary on Linux under strace and fails on any internet connect, sendto or sendmsg; expects a clean run.
  - `no_writes_out_of_scope_test.go`: runs in a sandbox, asserts only the allowed paths receive writes.
  - `no_full_secret_leak_test.go`: feeds known fake secrets, asserts the full value never appears in any output (report, logs, state).
- `go vet ./...` clean.
- `staticcheck ./...` clean.
- Formatting: `gofumpt -l -d .` returns nothing.

---

## Human documentation

Every pull request that adds or changes behaviour updates, in the same pull request and in English, the human documentation it affects: ARCHITECTURE.md, the how-to in docs/how-to/, the glossary, and an ADR in docs/decisions/ for any decision that changes what the product does, reads, writes or sends. Code comments explain the why in the code's own words; they do not rely on internal ticket codes. (Albert, 18-11-2026.)

---

## When to STOP and ask the human owner

- adding any third-party Go dependency;
- changing any schema or creating a new schema version (the v2 graph schema at `schemas/v2/` is approved; any change to it, or a future v3, requires an explicit decision from the human owner);
- writing any code path that opens a socket or writes outside the allowed paths of invariant 2;
- relaxing any of the forced-exclusion paths or the resource limits;
- removing or weakening any of the trust tests;
- adding any code that calls out to a network service "just for telemetry" / "anonymous usage" / "crash reports" — the answer is always no.

If you are unsure whether something violates an invariant, assume it does and ask.

---

## Style of human–AI collaboration here

The human owner:
- decides product direction;
- reviews and commits all code;
- holds the AGPL copyright and the brand.

You (Claude Code):
- generate code that implements what the docs and schemas specify;
- write tests alongside code, not after;
- surface tradeoffs proactively;
- never silently expand scope.

Every commit is the human's decision. You propose, they dispose.
