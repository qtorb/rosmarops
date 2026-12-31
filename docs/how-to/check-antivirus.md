# Check a release with antivirus products

Since the local network scan ([ADR 0064](../decisions/0064-local-network-scan-only-when-asked.md)), RosmarOps contains code that sends multicast and reads the neighbour table. That is ordinary for a program that finds printers, but some antivirus products look harder at it. Before each release, the candidate is checked with Microsoft Defender and at least two other antivirus products, so that nobody who installs it is told it is dangerous.

## When

For every release, on the files that will be published: `rosmarops.exe` and the MSIX packages above all, and the macOS and Linux executables. Take them from the `release-candidate` artifact of `release.yml`'s `candidate` job (the Mac ones already signed), and check them against its `SHA256SUMS.txt`.

Before the release, a pull request that changes the scan or its window can be checked the same way, earlier: the `network-window` job of `diagnostic-windows.yml` builds a test `rosmarops.exe` of the pull request's commit with the release recipe, versioned `<version>-test.<run>`, where `<version>` is the last release the commit has in its history (the job fails if it finds none), and keeps it 14 days as the `rosmarops-test-exe` artifact, with its `SHA256SUMS.txt`. It is not a release and is never published; it is for trying the scan at home and for this check.

`release.yml` does not wait for this check today: `publish` follows `build` and `journeys` on its own. Until a pause is added (an approval on `publish`, a decision for the owner), the check runs while `journeys` runs. A failed check stops the release from being announced, and the version is withdrawn from the Store, winget and Homebrew before they take it.

## Steps

1. **Microsoft Defender, on a Windows computer with Defender up to date.**
   - Update the definitions: `"%ProgramFiles%\Windows Defender\MpCmdRun.exe" -SignatureUpdate`.
   - Scan the file: `"%ProgramFiles%\Windows Defender\MpCmdRun.exe" -Scan -ScanType 3 -File <path>\rosmarops.exe -DisableRemediation`. It must report no threat.
   - Run `rosmarops network scan` on a private home network and press «Scan my network». Defender must not block or quarantine it. Windows Defender Firewall may ask whether to allow it; that is expected, and the ADR says so.
   - With a second network adapter active as well (a VPN, or a second network card on another network), run the scan again and watch the other adapter with Wireshark or `pktmon`: neither the mDNS query (224.0.0.251, UDP 5353) nor the SSDP search (239.255.255.250, UDP 1900) may leave on it.
2. **At least two other antivirus products.** Each on its own Windows computer or virtual machine, with its definitions up to date: for example Bitdefender, Kaspersky, ESET or Avast. Scan the file and run the same network scan; neither may flag or block it.
3. **The «Fix it» link, when the release carries it** (since v0.26.0, [ADR 0077](../decisions/0077-fix-link-opens-the-window.md)). Windows opens `rosmarops://` links only with RosmarOps installed from its package, so this step uses the test MSIX: before the tag, the `rosmarops-msix-<version>` artifact of the pull request's `msix` review build; after it, the same artifact of the Store build. Trust its `.cer` (Local Machine, Trusted People) and install the `-test.msix`. On each computer of steps 1 and 2:
   - Run a review (`rosmarops run`) on a test account where Claude Code has a finding «Fix it» can fix, and open the HTML report.
   - Press «Fix it» under that finding. The browser asks whether to open RosmarOps; allow it. RosmarOps's findings window opens on that finding and shows the exact change. No file has changed yet.
   - Open a malformed link, for example from Run (Win+R): `rosmarops://fix/x`. It opens a console that says «This is not a link RosmarOps can open. Nothing was changed.» and waits for Enter; no window opens.
   - Open a well-formed link to a finding that is not in the last review: `rosmarops://fix/f_0000000000000000`. It opens a console that says «This finding is not in the last review of this computer. Nothing was changed.» (since v0.26.1; v0.26.0 said «RosmarOps has no one-click fix for f_0000000000000000. …») and waits for Enter; no window opens.
   - In the findings window, press «Fix it» and confirm. It shows «Done. …»; the agent's settings file has the one new setting, and `~/.rosmarops/guard/log.jsonl` has one new line.
   - Press «Undo». It shows «Undone. The setting is back as it was before the fix.»; the file is back as it was, and the log has a second line.
   - No product may flag, block or quarantine `rosmarops.exe`, the window's PowerShell script or the write. If one does, look in its own history (on Defender: Windows Security > Virus & threat protection > Protection history, or `Get-MpThreatDetection` in PowerShell), and check whether Controlled folder access or the product's ransomware protection blocked the write to the settings file.
4. **Record the result** in the release's checklist: the products, their definition versions, the date and the SHA-256 of what was checked. A release whose files changed after the check is checked again.

## If a product flags it

Do not publish. Note the product, its detection name and its version, and send the file to the vendor as a false positive through its own submission form. Publish once the vendor clears it and the check above passes again. Never change the code only to avoid a detection without a decision from the owner.

## Why not an online multi-scanner

Uploading a candidate to an online service that shares files with every vendor publishes it before its release. Checks are done on computers the team controls.
