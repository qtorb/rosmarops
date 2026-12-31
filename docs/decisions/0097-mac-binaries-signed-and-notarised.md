# 0097. The Mac binaries are signed and notarised by Apple

Date: 2026-12-31

## Context

Until now, `rosmarops-macos-apple-silicon` and `rosmarops-macos-intel` were published as the Go linker writes them. On Apple silicon that is an ad hoc signature with no identity; on Intel there is no signature at all. macOS blocks a downloaded program like that as coming from an «unidentified developer», so a person has to get past Gatekeeper by hand. Homebrew does not have the problem, because it builds RosmarOps on the person's computer.

Every release was also reproducible: rebuilding the tag with `release.yml`'s recipe gives the same SHA-256 as `SHA256SUMS.txt`. A signed binary cannot match a rebuild byte for byte, because the signature is only in the published file. A diagnosis on a macOS runner showed what does hold. Once `codesign --remove-signature` has run on both, a binary signed again and a rebuild are identical except the `vmsize` field (8 bytes) of the `LC_SEGMENT_64` load command of `__LINKEDIT`. Removing a signature puts back the file size and `__LINKEDIT`'s `filesize`, but not the `vmsize` the last signer wrote. `__TEXT` (apart from that load command), `__DATA` and `__DATA_CONST` are identical.

Albert signed the proposal on 31 December 2026: a Developer ID Application certificate for RosmarOps only, notarisation with an App Store Connect API key, the secrets in the environment `release-macos` that only he approves, and the bare binary notarised, with no `.pkg` or `.dmg`. He also signed the common rule that no agent keeps the private key or the `.p12`: they exist only in that environment's secrets. He signed the reproducibility criterion above the same day.

## Decision

- **A new job in every release signs and notarises the Mac binaries.** `release.yml`'s `macos` job calls `.github/workflows/macos-sign.yml`. It runs after `build` and before `SHA256SUMS.txt`, the attestation and the GitHub release. If any part fails, nothing is published.
  - **`sign`** runs on macOS in the environment `release-macos` and does not check out the repository. It puts the certificate in a temporary keychain and signs each binary:

    ```
    codesign --force --options runtime --timestamp --identifier com.rosmarops.cli --sign "Developer ID Application: …"
    ```

    It sends both binaries to Apple's notary service as zips without waiting (`xcrun notarytool submit --key --key-id --issuer --no-wait`), then waits for both submissions at the same time (`xcrun notarytool wait <id> --timeout 110m`, in a job of 120 minutes), and requires `Accepted` for each. The first notarisation of an account can take hours. The release waits for it and publishes nothing until both binaries are accepted. The second dry run showed it: Apple took the Apple silicon binary but had not finished with it after 45 minutes, and the 60-minute job was cancelled before the Intel one was sent. The ids now reach the run's summary as soon as they are sent, so a wait that runs out leaves them to look up. Its last step deletes the keychain and the key files, whatever happened.
  - **`rebuild`** builds the two binaries again from the same commit, on Linux, with the release's recipe.
  - **`check`** runs on macOS with no secret. It checks four things:
    - the signature is valid (`codesign --verify --strict`);
    - it is a Developer ID Application signature with the hardened runtime, a secure timestamp and the identifier `com.rosmarops.cli`;
    - Gatekeeper accepts it as notarised (`spctl … source=Notarized Developer ID`);
    - under the criterion below, each signed binary is the same build as the binary it was made from and as the rebuild.
- **The secrets** live only in `release-macos`, which only the owner approves: `MACOS_CERT_P12_BASE64`, `MACOS_CERT_PASSWORD`, `ASC_API_KEY_P8_BASE64`, `ASC_API_KEY_ID` and `ASC_API_ISSUER_ID`. Only `sign` reads them, each in the one step that needs it, and none is written to the log.
- **`SHA256SUMS.txt` and the attestation cover the signed binaries.** A new `candidate` job writes `SHA256SUMS.txt` over the five binaries as they will be published: the Mac ones signed, the others as `build` made them. The journeys test exactly those bytes, and `publish` attests them.
- **The reproducibility criterion.** A published Mac binary reproduces the build when, after `codesign --remove-signature` on both, the two are byte for byte identical except the `vmsize` field (8 bytes) of the `LC_SEGMENT_64 __LINKEDIT` command. Both files must also agree on `ncmds`, `sizeofcmds`, each segment's `filesize` and the file size. Any other difference fails.
  - `tools/machocmp` checks the criterion with the standard library only. It finds the `__LINKEDIT` command by reading the load commands, never by a fixed offset, and accepts only 64-bit Mach-O files.
  - `.github/scripts/macos-compare-unsigned.sh` removes the signatures and runs it.
  - It applies to both binaries. Until now nothing compared `rosmarops-macos-intel`.
  - The criterion is checked in the release's `check` job and in the `journeys` workflow's `previous-macos` job.
  - `previous-macos` compares the last published version's two Mac binaries with their rebuild from the tag. It compares them byte for byte when that release was not signed. When it was, it compares them under the criterion, after downloading the two published binaries and checking them against `SHA256SUMS.txt`.
- **A dry run.** `.github/workflows/macos-sign-dry-run.yml` builds the two Mac binaries of `master`, then signs, notarises and checks them with the same workflow. It publishes nothing: no tag, no release, no attestation, no checksums file. The owner starts it by hand.
- **The secrets reach the signing job by name.** A reusable workflow gets an environment secret only when its caller passes it. So `macos-sign.yml` requires the five secrets under `on.workflow_call.secrets`, and its two callers pass them by name. They stay secrets of the environment `release-macos`. The first dry run failed with empty secrets because the callers passed none.
- **The notary's submissions, on request.** `.github/workflows/notary-status.yml` lists every submission of the key, with its id, date, name and status (`notarytool history` and `notarytool info`), and, given an id, that submission's log (`notarytool log`). It runs only from `master`, in `release-macos`, with the three notary secrets passed by name. It sends nothing for review and publishes nothing.
- **Checked as a person gets them.** `.github/scripts/macos-gatekeeper.sh` runs in `release.yml`'s job `gatekeeper` after `publish`, and in the dry run's job `gatekeeper` after signing. After a release it takes the signed binaries from the run's artifact, never from the release, as every job after the release does, so as not to add to the public download counter. First it checks each one's SHA-256 against `SHA256SUMS.txt` and against the published asset's digest from the releases API (`.github/scripts/check-release-mac.sh`). It marks each one as downloaded by a browser (the `com.apple.quarantine` attribute) and requires that `spctl` answer `accepted` with `source=Notarized Developer ID`. It asks with `--type execute` first, then with `--type open --context context:primary-signature`, the form for code that is not an app. It also requires `codesign --verify --strict` to pass, and the binary for the runner's processor to print its version with `--version`.
- **No new dependency.** It uses only `codesign`, `security`, `notarytool`, `ditto`, `plutil` and `spctl`, which the macOS runner already has, and the actions the repository already pins.
- **Invariant 8 does not change.** The program still accepts a new binary on a Mac only when the person confirms it. Using Apple's signature to accept an update automatically is a separate decision.

## Consequences

- Each release waits for the owner to approve `release-macos`.
- The published Mac binaries no longer have the SHA-256 of a plain `go build`. The reproducible build is checked under the criterion above.
- Removing the signature leaves the published file's `__LINKEDIT` `vmsize` as the signature set it. That field is in the load commands, which code signing covers and which the loader uses only to map `__LINKEDIT`. It carries no code or data.
- Each journeys run after a signed release downloads the two published Mac binaries once each, and those downloads add to the public download count, as the download of `rosmarops.exe` in `previous` already does.
- A bare binary cannot carry the notarisation ticket, so Gatekeeper looks it up online the first time it is opened. A `.pkg` or `.dmg` with the ticket stapled is left for when there is a Mac app.
- The README's instruction to remove the quarantine attribute stays until the first signed release, when its new text arrives.
