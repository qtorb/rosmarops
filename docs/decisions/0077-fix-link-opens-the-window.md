# 0077. A rosmarops:// link opens the findings window on one finding

Date: 2026-12-21

## Context

«Fix it» ([ADR 0070](0070-fix-with-one-click.md)) only starts from RosmarOps's own findings window or from `rosmarops fix <id>` in a console. The HTML report and the space can only show the command. The owner signed, on 2026-12-21, a way in from the report and the space: a link that opens RosmarOps on the person's computer, as video-call apps do. It is built on Guard, with no new write target and no new recipe.

## Decision

Signed by the owner on 2026-12-21 (the revised «Arregla-ho» proposal, points 1 to 5).

**The link.** `rosmarops://fix/<finding id>`, where the id is the one in the report (`f_` and 16 lowercase hexadecimal digits). It carries only the id, never the change: RosmarOps works the change out from its own last review, as `rosmarops fix` does.

**Who registers it.** Only the Store package, declaratively: `packaging/msix/AppxManifest.xml` declares the protocol `rosmarops` (`windows.protocol`, the link passed as the only argument). Windows registers it when it installs the package and removes it when it uninstalls it. The program never writes the Windows registry; `tests/trust/no_registry_write_test.go` reads every source file of the program and fails on any way to write it (the Win32 calls, the .NET registry classes, the PowerShell cmdlets, `reg.exe`, Go's registry package). Installed with winget or from the zip, the link does not exist and the report keeps showing the command.

**What it does.** An argument that starts with `rosmarops:` is never read as a command. If it is the only argument and has exactly the form above, RosmarOps runs `rosmarops findings` on that finding (a hidden `--finding` flag), with the same integrity check as every command:
- the finding must be in the last review and have a fix recipe (`guard.PlanFor`); otherwise it prints «RosmarOps has no one-click fix for {id}. The report shows how to fix it by hand.» and opens nothing;
- the window opens on that finding with its panel open: «Now», «After the fix», and which file changes and what;
- opening changes nothing. Only «Fix it» in the window writes, exactly as before, under the rules of invariant 2.

(Replaced by [ADR 0087](0087-scan-my-network-from-the-report.md): `rosmarops://network/scan/<code>` with the latest report's code is the one other link RosmarOps opens; it opens the «Scan my network» window.) Anything else (another action, a trailing slash, a query or fragment, an escaped character, an id of another form, a second argument) prints «This is not a link RosmarOps can open. Nothing was changed.» and does nothing else. On Windows the link's console is the program's own, so it waits for Enter before closing. On macOS and Linux the link is not registered; started by hand, it ends in the console list of `rosmarops findings`.

**Proof.** `tests/trust/guard_link_test.go` starts the real program as Windows would, with the link as its only argument, and fails if a valid link writes anything, in the sandbox or, under strace, anywhere (a file opened for writing or created, a rename, a removal, a new folder); and if an invented id, an id of a finding with no fix, an id from another computer's review, or a link with anything more does more than say so. `TestMapWindowScreenshots` (Windows) opens the window as a link does and checks it is on that finding and sends nothing to the program.

## Consequences

- No new write target, recipe, text for «Fix it», schema or network use. One new text: `guard.link.invalid`.
- The report's button (BV-404) and the space's (BA-143) can use the link; until a package that declares it is installed, it does nothing on that computer.
- Codex (`codex_workspace_sandbox`, TOML and two keys) and a company switch-off (`"fixes": false`, a change to `company.v1.json`) are not part of this decision.
- Test with Microsoft Defender and two other antivirus products before release, by the same procedure as the network scan.
- See [how to fix a finding with one click](../how-to/fix-a-finding-with-one-click.md#from-the-report-or-your-space).
