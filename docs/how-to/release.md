# How to release a version

A release is a version tag `vX.Y.Z` on `master`. The tag starts `.github/workflows/release.yml`, which checks, builds, signs and notarises the Mac binaries with Apple, attests and publishes the GitHub release. The Microsoft Store, winget and Homebrew are separate steps after it. The owner decides and starts every release, and the Partner Center upload is the owner's alone.

A tag with a hyphen (`v0.5.0-alpha.1`, `v0.5.0-rc.1`) is published as a prerelease and never as «latest» (`.github/scripts/release-flags.sh`).

## 1. Review the agent knowledge

Before every release, review the agent knowledge against the Observatory and set `ReviewedOn` in `internal/knowledge/knowledge.go` to the day you reviewed it, as [update-agent-knowledge.md](update-agent-knowledge.md) explains. Merge it to `master`.

`release.yml` stops if `ReviewedOn`, at the commit being released, is more than 7 days before the run's day in UTC: «The agent knowledge was last reviewed on <date>, more than 7 days ago: review it before releasing». A review 7 days old still passes. The check is `.github/scripts/knowledge-fresh.sh`, which reads the date from its source line without building anything; it runs in the `tag` job on a manual run and first in `verify` on a tag push. There is no setting to skip it. This is separate from the report's own warning, which tells the person when their program is more than 14 days older than its review.

## 1b. Check that the deployed app accepts the package

The Workspace (app.rosmarops.com) refuses a results package with a field its schema does not know: `findings[]` and `issues[]` admit no other property. So the app must accept a new field before a RosmarOps that sends it is published ([ADR 0101](../decisions/0101-confirmation-window-and-problem-links.md)).

Before releasing a version whose `space-view.v1` package carries a field the last release did not send:

1. Check that `qtorb/rosmarops-app` has merged and deployed the schema with that field: its `space-view.v1.schema.json` on `main`, and the deploy run of «Deploy app.rosmarops.com to the VPS» after that commit.
2. Copy that schema byte for byte to `tests/trust/testdata/app/space-view.v1.schema.json` and update the commit named in `tests/trust/app_contract_test.go`.
3. `TestAppSpaceViewContract` and `TestTeamRepositoryAppContract` must pass at the commit being released. While the vendored copy does not admit the new fields they fail, and `ci` stays red, which blocks the release by design. Never weaken them to release.

## 2. Write the release note

Create `docs/release-notes/vX.Y.Z.md`. The file name is the tag, exactly. The workflow fails without it, and the file becomes the text of the GitHub release. Follow the latest notes in [`docs/release-notes/`](../release-notes/):

1. `# RosmarOps vX.Y.Z`.
2. One short paragraph: what the version does for the person, whether their score may change, and who should update.
3. A list of changes, in plain words, as the person sees them.
4. `*En español, más abajo.*`
5. `## Which file to download`, with every asset and who it is for (copy it from the last note and add any new asset).
6. `---`, then the same note in Spanish. The Spanish part is written by the owner.

Merge the note to `master` with the code it describes. Wait until `ci` (`.github/workflows/ci.yml`) is green on that commit.

## 3. Start the release

Either way works:

- **Push a tag:**

  ```
  git tag -a vX.Y.Z -m "RosmarOps vX.Y.Z"
  git push origin vX.Y.Z
  ```

- **Run workflow:** in GitHub Actions, open `release`, choose «Run workflow» on `master`, and enter the tag (`vX.Y.Z`). The `tag` job checks that it runs on `master`, that the tag has the form `vX.Y.Z` or `vX.Y.Z-prerelease`, that the tag does not exist yet, that `docs/release-notes/vX.Y.Z.md` exists, that `ci.yml` is green on the commit, and that the agent knowledge was reviewed at most 7 days ago. It does not create the tag yet: `publish` creates the annotated tag on that same `master` commit, after `verify`, `build`, the Mac signing and `journeys` have passed. A run that stops before `publish` (a failed check, a failed build, the journeys gate) leaves no tag, so you can fix the cause and start «Run workflow» again with the same version.

## 4. What `release.yml` does

| Job | Runs on | What it does |
|---|---|---|
| `tag` | manual runs only | The checks above, the agent knowledge review age included. It does not create the tag. |
| `verify` | Linux | On a tag push, first the agent knowledge review age (step 1). Then the same checks as CI: `go vet` and `staticcheck` for Linux, Windows and macOS, `gofumpt`, the release flags, `go test -count=1 ./...`. |
| `build` | Linux | Builds `rosmarops.exe` (with the icon and version resource from `go run ./tools/winres -version X.Y.Z`), runs `govulncheck` on it, builds `rosmarops-macos-apple-silicon`, `rosmarops-macos-intel`, `rosmarops-linux-amd64` and `rosmarops-linux-arm64`, and runs the network trust tests. It keeps the two Mac binaries as the artifact `release-macos-unsigned` and the others as `release-unsigned`. |
| `macos` | macOS and Linux | Signs and notarises the two Mac binaries (`macos-sign.yml`): see «Signing the Mac binaries» below. It waits until the owner approves the environment `release-macos`. |
| `candidate` | Linux | Writes `SHA256SUMS.txt` over the five binaries as they will be published, the Mac ones signed, and keeps them as the artifact `release-candidate`. |
| `journeys` | Linux, Windows, macOS | The journey tests (`journeys.yml`) on exactly those binaries: see [journeys](journeys.md). They block `publish` only when the repository variable `JOURNEYS_GATE` is `on`. |
| `publish` | Linux | On a manual run, first creates and pushes the annotated tag on the run's `master` commit (and stops if it already exists). Then checks every file against `candidate`'s `SHA256SUMS.txt`, creates the build provenance attestation and the GitHub release. |
| `sample-report` | Windows | Checks the released `rosmarops.exe` by its SHA-256, makes the sample report with `scripts/sample-report/generate.ps1`, and adds `sample-report.en.html` and `sample-report.es.html` to the release. |
| `factory-scores` | Linux | Runs `TestR2FactoryScores`, `TestExposurePotential` and `TestProfileScores` in `tests/trust` with their output variables set, and adds `factory-scores.json`, `exposure-potential.json` and `profile-scores.json` to the release. |
| `e2e-realistic` | Windows | Runs the released `rosmarops.exe` on a test computer with 48 projects (`scripts/e2e/make-home.ps1`, `scripts/e2e/run.ps1`). A failure turns the whole run red. |
| `gatekeeper` | macOS | Takes the two signed Mac binaries from this run's artifact `release-macos-signed`, never from the release. It checks each one's SHA-256 against the release's `SHA256SUMS.txt` and against the published asset's digest from the releases API (`.github/scripts/check-release-mac.sh`). Then it runs the Gatekeeper check below. A failure turns the whole run red. |

Until `publish`, every job checks out the run's own commit (`github.sha`): on a manual run, the `master` commit the run started on; on a tag push, the tagged commit. The version comes from the tag's name, never from the tag itself, so nothing before `publish` needs the tag to exist. One thing does read the checkout's tags: Go stamps the main module's version into the binary from them (`go version -m rosmarops.exe`, line `mod`). So on a manual run `build` first creates the tag locally, never pushed, and the binaries carry `vX.Y.Z` as a build of the tag would. v0.17.0 was built without it and carries a pseudo-version (`v0.0.0-20261120161256-3e9d09c6fb3b`).

Every executable is built with `CGO_ENABLED=0`, `-trimpath` and `-ldflags="-X main.version=X.Y.Z"`. `SHA256SUMS.txt` covers only the executables, not the JSON files or the sample report. For the Mac binaries it covers the signed files.

### Signing the Mac binaries

`macos-sign.yml` has three jobs ([ADR 0097](../decisions/0097-mac-binaries-signed-and-notarised.md)). If any of them fails, nothing is published.

- **`sign`** runs on macOS in the environment `release-macos`, which only the owner can approve. It does not check out the repository.
  1. It puts the Developer ID Application certificate in a temporary keychain.
  2. It signs each binary with `codesign --force --options runtime --timestamp --identifier com.rosmarops.cli`.
  3. It sends both binaries to Apple's notary service as zips, one right after the other, with `xcrun notarytool submit --no-wait`, and writes the two submission ids to the run's summary as soon as they are sent. Then it waits for both at the same time, one `xcrun notarytool wait <id> --timeout 110m` each. Each one must come back `Accepted`. If one comes back `Invalid`, the job prints the notary's log for that id and fails. If the wait runs out first, the summary names the ids still pending and points to `notary-status`. The job allows 120 minutes in all.
  4. Its last step deletes the keychain and the key files, whatever happened.
- **`rebuild`** builds the two Mac binaries again from the same commit, on Linux. It writes them outside the checkout, in `$RUNNER_TEMP/rebuilt/`: a binary written inside the checkout is an untracked file, so Go stamps the next one `+dirty` (`vcs.modified=true`) and it no longer matches the build.
- **`check`** runs on macOS with no secret. It checks that:
  - the signature is valid;
  - it is a Developer ID signature with the hardened runtime, a timestamp and the identifier `com.rosmarops.cli`;
  - Gatekeeper accepts it as notarised;
  - each signed binary is the same build as the binary it was made from and as the rebuild.

«The same build» for a Mac binary: once `codesign --remove-signature` has run on both, they are byte for byte identical except the `vmsize` field (8 bytes) of the `__LINKEDIT` segment command. Removing a signature does not put that field back. They must also agree on the number and size of the load commands, each segment's `filesize` and the file size. `tools/machocmp` checks this, and `.github/scripts/macos-compare-unsigned.sh` removes the signatures first. To check by hand on a Mac, from the repository root:

```
.github/scripts/macos-compare-unsigned.sh <downloaded rosmarops-macos-apple-silicon> <your build of the tag>
```

The secrets of `release-macos`, set by the owner only:

| Secret | What it is |
|---|---|
| `MACOS_CERT_P12_BASE64` | The Developer ID Application certificate and its private key, as a `.p12`, in base64. |
| `MACOS_CERT_PASSWORD` | The `.p12`'s password. |
| `ASC_API_KEY_P8_BASE64` | The App Store Connect API key used to notarise, as its `.p8`, in base64. |
| `ASC_API_KEY_ID` | That key's id. |
| `ASC_API_ISSUER_ID` | Its issuer id. |

No agent keeps the private key or the `.p12`. They exist only in these secrets.

`macos-sign.yml` is a reusable workflow. A reusable workflow gets an environment secret only when the job that calls it passes that secret by name. That job cannot set the environment itself. The job in `macos-sign.yml` that sets `release-macos` then gets the environment's value. A secret the caller does not pass reads as empty, and GitHub shows no error. So `macos-sign.yml` declares the five secrets as required. `release.yml`'s `macos` job and the dry run's `sign` job each pass the five by name (`MACOS_CERT_P12_BASE64: ${{ secrets.MACOS_CERT_P12_BASE64 }}`), never `secrets: inherit`. They are still environment secrets only, not repository or organization secrets. See [GitHub's documentation](https://docs.github.com/en/actions/how-tos/reuse-automations/reuse-workflows#using-inputs-and-secrets-in-a-reusable-workflow).

**Waiting for Apple.** The first notarisation of an Apple account can take hours, while Apple reviews it; later ones usually take minutes. Until both binaries come back `Accepted`, the release waits and publishes nothing: `candidate`, `journeys` and `publish` need `macos`. If the wait runs out, the job fails and nothing is published. Start the release again once the notary service shows the submissions as `Accepted`.

**What the notary service has.** In GitHub Actions, open `notary-status`, choose «Run workflow» on `master`, and approve `release-macos` when the run asks. It lists every submission of the App Store Connect key: `xcrun notarytool history`, then `xcrun notarytool info` for each. The log shows each one's id, date, name and status. Give it a submission id (the input `id`, as the signing run's summary shows it) and it also prints `xcrun notarytool log` for that submission, once Apple has finished with it (`Accepted` or `Invalid`). While the submission is still under review, the summary says «<id>: In Progress, no log yet» and the run ends green. If Apple refuses the log of a finished submission, the run fails. It sends nothing for review, publishes nothing and writes no secret to the log. Use it while a signing run waits on Apple, or after one ran out of time.

**Dry run.** In GitHub Actions, open `macos-sign-dry-run`, choose «Run workflow» on `master`, and approve `release-macos` when the run asks. It builds the two Mac binaries of `master` with the version `0.0.0-signing-dry-run.<run>`, then signs, notarises and checks them exactly as a release does. Its job `gatekeeper` then checks the signed binaries as a person gets them (below). It publishes nothing. The signed binaries stay as the run's artifact `dry-run-macos-signed` for three days. Use it after creating or renewing a secret.

**The Gatekeeper check** (`.github/scripts/macos-gatekeeper.sh`, on a macOS runner) runs in `release.yml`'s job `gatekeeper` after `publish`, and in the dry run. For each Mac binary it:

1. marks the file as a browser download would, with `xattr -w com.apple.quarantine "0081;<time in hex>;Safari;"`, and makes it executable;
2. requires that Gatekeeper accept it as notarised: `spctl --assess` must answer `accepted` and `source=Notarized Developer ID`. It asks with `--type execute -vv` first. Gatekeeper may refuse a bare command-line tool under that type as «not an app». It then asks with `--type open --context context:primary-signature -vv`, the form for code that is not an app. A bare binary cannot carry the notarisation ticket, so Gatekeeper looks it up online, and the script tries five times, 30 seconds apart;
3. requires `codesign --verify --strict --verbose=2` to pass;
4. runs the binary for the runner's processor (Apple silicon on `macos-latest`) with `--version`, which must print `rosmarops version X.Y.Z`. The other binary gets steps 1 to 3 only.

If anything fails, the job fails, and its log keeps the output of `spctl` and `codesign`.

If a job after `publish` fails, the GitHub release already exists. Fix the cause and re-run the failed job within a day. The jobs after `publish` never download the published binaries, so as not to add to the public download counter. They take `rosmarops.exe` from an Actions artifact kept for one day, and `gatekeeper` takes the Mac binaries from one kept for three days. Each checks them against the release by their SHA-256 first. Do not delete and re-create the tag. If `journeys` fails with the gate on, nothing is published and, on a manual run, no tag exists: fix the cause, then re-run the failed jobs of the run, or start «Run workflow» again with the same version from the new `master`. On a tag push the tag is yours: delete it by hand before you push it again.

Check the candidate with Microsoft Defender and at least two other antivirus products: see [check a release with antivirus products](check-antivirus.md).

## 5. Microsoft Store (MSIX)

`.github/workflows/msix.yml` builds the Store packages. It never touches the GitHub release or winget, and it uploads nothing to Partner Center.

1. In GitHub Actions, open `msix`, choose «Run workflow» on `master`, and enter the version **without** the `v` (`X.Y.Z`). The tag `vX.Y.Z` must exist.
2. The `build` job checks out the tag, reads the Go version from the tag's own `release.yml`, and builds the x64 exe. It must be byte for byte the released `rosmarops.exe` (checked against `SHA256SUMS.txt`); a mismatch fails the run. It also builds the arm64 exe. If the released exe's module version is not `vX.Y.Z`, as with v0.17.0, which was built before its tag existed, it removes the tag from its checkout first, so the build sees what the release saw.
3. The `package` job fills `packaging/msix/AppxManifest.xml` with the package version `X.Y.Z.0` and the architecture, validates it, and packs it with the Windows SDK's MakeAppx. The validation fails if the manifest lacks the `rosmarops.exe` execution alias or the `rosmarops` protocol, which Windows registers from the package so that the report's «Fix it» button opens RosmarOps ([ADR 0077](../decisions/0077-fix-link-opens-the-window.md)).
4. The run's artifact `rosmarops-msix-X.Y.Z` holds, per architecture (x64 and arm64):
   - `rosmarops-X.Y.Z-<arch>.msix`: unsigned, for the Store;
   - `rosmarops-X.Y.Z-<arch>-test.msix` and `rosmarops-X.Y.Z-<arch>-test.cer`: signed with a test certificate made in the job, to install by hand before submitting.
5. **The owner** downloads the artifact and uploads the unsigned packages to Partner Center. The Store signs them.

A pull request that changes `packaging/msix/`, `msix.yml` or `tools/winres/` also runs this workflow, as a review build.

A review build packages the branch's code, not a release. Its package version is `X.Y.Z.0` and its program says `X.Y.Z-pr<number>`, where `X.Y.Z` is the last released tag the branch has and `<number>` is the pull request's; the run fails if the branch does not have the last release. In your space the computer shows as `X.Y.Z`.

A test package (`…-test.msix`) lives beside the RosmarOps you have installed and is uninstalled on its own, in Windows Settings («Apps», «Installed apps»), where it is called «RosmarOps (test)». Its package name is `AlbertGarciaPujadas.RosmarOps.Test` and its command is `rosmarops-test`; `rosmarops` stays the installed one's. The run fails if a test package would carry the Store's package name or its `rosmarops.exe` alias. Both packages declare the `rosmarops://` links, so with both installed Windows asks which one opens a link. The program does not treat a test package as the Store's: its first run asks you to confirm that RosmarOps changed, it is never accepted as a Store update, and usage statistics do not count it as a Store installation. The texts it prints still name the command `rosmarops`.

## 6. winget

Do sections 6 and 7 for every version, patch versions included, as soon as the release is published: a version is not finished until its winget manifests are submitted and the Homebrew formula points to it. Before v0.26.0 the Homebrew formula had stayed at v0.23.0 for three versions, and winget had never been submitted.

1. Write the manifests for the version, with PowerShell (`pwsh`):

   ```
   pwsh scripts/winget/make-manifests.ps1 -Tag vX.Y.Z
   ```

   It writes four files under `packaging/winget/X.Y.Z/` and reads `InstallerSha256` from the release's `SHA256SUMS.txt` (or from a local copy given with `-Sha256Sums`). Merge them to `master` in a pull request.
2. Optional: run `.github/workflows/winget-check.yml` («Run workflow», version `X.Y.Z`). It validates the manifests and installs from them on a Windows runner. Each run downloads `rosmarops.exe` and adds one to the public download count.
3. Run `.github/workflows/winget-submit.yml` («Run workflow», version `X.Y.Z`). It needs the repository secret `WINGET_TOKEN`, which the owner sets. It downloads a pinned `wingetcreate.exe` and checks its SHA-256, runs `winget validate` (a warning is a failure), checks that the manifest's `InstallerSha256` equals `rosmarops.exe` in `SHA256SUMS.txt`, and opens the pull request to `microsoft/winget-pkgs`. The link is in the run's summary.
4. If earlier RosmarOps pull requests in `microsoft/winget-pkgs` are still open and this version replaces them, run `.github/workflows/winget-close.yml` («Run workflow») with their numbers and the comment to post. It uses the same `WINGET_TOKEN`, checks that each one is open, was opened by `qtorb` and is a RosmarOps submission, then comments on it and closes it. It never merges, reopens or pushes.

## 7. Homebrew

The formula lives in the separate public repository `qtorb/homebrew-rosmarops`. Homebrew builds RosmarOps from the source tarball of the tag, so the formula points to that tarball, not to a release asset.

1. Get the SHA-256 of the tag's source tarball:

   ```
   curl -sL https://github.com/qtorb/rosmarops/archive/refs/tags/vX.Y.Z.tar.gz | sha256sum
   ```

2. In the formula, set `url` to that tarball URL and `sha256` to the value from step 1. Keep the rest as the formula already has it.
3. Commit it to `qtorb/homebrew-rosmarops`.

The program Homebrew builds does not match `SHA256SUMS.txt`, because it is built on the person's computer. That is expected and the README says so.

## 8. Check afterwards

- The `release` run is green, including `sample-report`, `factory-scores` and `e2e-realistic`.
- The release page has `rosmarops.exe`, `rosmarops-macos-apple-silicon`, `rosmarops-macos-intel`, `rosmarops-linux-amd64`, `rosmarops-linux-arm64`, `SHA256SUMS.txt`, `sample-report.en.html`, `sample-report.es.html`, `factory-scores.json`, `exposure-potential.json` and `profile-scores.json`.
- A stable tag is «latest»; a tag with a hyphen is a prerelease.
- The checksum and the attestation verify:

  ```
  sha256sum -c SHA256SUMS.txt --ignore-missing
  gh attestation verify rosmarops.exe --repo qtorb/rosmarops
  ```

- `rosmarops --version` on the downloaded program prints the version `X.Y.Z`.
- The `msix` run shows that x64 reproduces the release exactly.
- The `macos` jobs of the `release` run show both Mac binaries `Accepted` by the notary, accepted by Gatekeeper, and the same build as the rebuild.
- The `gatekeeper` job shows both Mac binaries equal to the published assets, accepted by Gatekeeper as notarised with the quarantine attribute set, and `rosmarops version X.Y.Z` from the Apple silicon one.
- The winget pull request in `microsoft/winget-pkgs` is open and its checks pass.
- `brew install qtorb/rosmarops/rosmarops` (or `brew upgrade rosmarops`) installs `X.Y.Z` on macOS or Linux.
- If the Go version in `release.yml` changed, the reproducible build commands in [the trust model](../trust-model.md) («At release») name the new version.

See also [ARCHITECTURE.md](../../ARCHITECTURE.md) and [the network decision](../decisions/0001-network-only-in-spacenet.md): the `build` job runs the network trust tests again before anything is published.
