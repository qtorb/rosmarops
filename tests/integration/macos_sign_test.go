package integration_test

// The Mac binaries are signed and notarised with Apple before anything is
// published (.github/workflows/macos-sign.yml, called by release.yml). These
// tests pin what the release relies on: the order of the jobs, so that
// SHA256SUMS.txt and the attestation cover the signed bytes; the signing job's
// environment, flags, secrets and cleanup; the dry run publishing nothing; and
// the comparisons with the signature removed.

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// job returns the text of one job of a workflow: from its key to the next job.
func job(t *testing.T, wf, name string) string {
	t.Helper()
	start := strings.Index(wf, "\n  "+name+":\n")
	if start < 0 {
		t.Fatalf("no job %s", name)
	}
	rest := wf[start+1:]
	next := regexp.MustCompile(`\n  [a-z][a-z0-9-]*:\n`).FindStringIndex(rest[1:])
	if next == nil {
		return rest
	}
	return rest[:next[0]+1]
}

func TestReleaseSignsTheMacBinariesBeforeTheChecksums(t *testing.T) {
	wf := workflowText(t, "release.yml")
	build := job(t, wf, "build")
	if strings.Contains(build, "SHA256SUMS.txt") || strings.Contains(build, "name: release-candidate") {
		t.Error("build must not write SHA256SUMS.txt or the candidate: the Mac binaries are not signed yet")
	}
	if !strings.Contains(build, "name: release-macos-unsigned") || !strings.Contains(build, "name: release-unsigned") {
		t.Error("build must hand over the unsigned Mac binaries and the others")
	}
	macos := job(t, wf, "macos")
	for _, want := range []string{"needs: build", "uses: ./.github/workflows/macos-sign.yml", "unsigned: release-macos-unsigned", "signed: release-macos-signed"} {
		if !strings.Contains(macos, want) {
			t.Errorf("release.yml macos lacks %q", want)
		}
	}
	cand := job(t, wf, "candidate")
	for _, want := range []string{"needs: [build, macos]", "needs.macos.result == 'success'", "name: release-macos-signed", "> SHA256SUMS.txt", "name: release-candidate"} {
		if !strings.Contains(cand, want) {
			t.Errorf("release.yml candidate lacks %q", want)
		}
	}
	if !strings.Contains(job(t, wf, "journeys"), "needs: [build, candidate]") {
		t.Error("the journeys must test the candidate, with the signed Mac binaries")
	}
	pub := job(t, wf, "publish")
	for _, want := range []string{"needs: [build, candidate, journeys]", "needs.candidate.result == 'success'", "sha256sum -c SHA256SUMS.txt", "attest-build-provenance", "gh release create"} {
		if !strings.Contains(pub, want) {
			t.Errorf("release.yml publish lacks %q", want)
		}
	}
	if strings.Index(pub, "sha256sum -c SHA256SUMS.txt") > strings.Index(pub, "attest-build-provenance") {
		t.Error("publish must check the candidate's checksums before it attests")
	}
}

func TestMacSigningJob(t *testing.T) {
	wf := workflowText(t, "macos-sign.yml")
	sign := job(t, wf, "sign")
	for _, want := range []string{
		"runs-on: macos-latest",
		"environment: release-macos",
		"permissions: {}",
		"codesign --force --options runtime --timestamp --identifier com.rosmarops.cli",
		`--keychain "$KEYCHAIN" --sign "$IDENTITY"`,
		"security create-keychain",
		"xcrun notarytool submit",
		`auth=(--key "$key" --key-id "$ASC_API_KEY_ID" --issuer "$ASC_API_ISSUER_ID")`,
		"timeout-minutes: 120",
		`--no-wait --output-format json`,
		`xcrun notarytool wait "$(cat "$RUNNER_TEMP/notary/$f.id")" "${auth[@]}"`,
		"--timeout 110m",
		`xcrun notarytool log "$id" "${auth[@]}"`,
		`if [ "$status" != "Accepted" ]; then`,
		"if: always()",
		`security delete-keychain "$KEYCHAIN"`,
	} {
		if !strings.Contains(sign, want) {
			t.Errorf("macos-sign.yml sign lacks %q", want)
		}
	}
	// Both binaries go to Apple before either is waited for.
	if strings.Contains(sign, "submit \"$zip\" \"${auth[@]}\" --wait") || strings.Index(sign, "xcrun notarytool wait") < strings.LastIndex(sign, "xcrun notarytool submit") {
		t.Error("the signing job must send both binaries before it waits for them")
	}
	// Each submission id reaches the run's summary as soon as it is sent,
	// before anything waits, so a wait that runs out still leaves the ids
	// to look up with notary-status.yml.
	sent := strings.Index(sign, `echo "$f: sent to the notary service as $id" | tee -a "$GITHUB_STEP_SUMMARY"`)
	if sent < 0 || sent > strings.Index(sign, "xcrun notarytool wait") {
		t.Error("the signing job must write each submission id to the summary before it waits")
	}
	if !strings.Contains(sign, "Run the workflow notary-status (with id $id for its log)") {
		t.Error("a wait that runs out must point to notary-status with the id")
	}
	// It runs only its own commands: no checkout, so no repository code
	// runs next to the secrets.
	if strings.Contains(sign, "actions/checkout") {
		t.Error("the signing job must not check out the repository")
	}
	if strings.Contains(sign, "set -x") {
		t.Error("the signing job must not trace its commands")
	}
	// The five secrets, each read only into the step that needs it, and
	// nowhere else in the workflow.
	secrets := regexp.MustCompile(`secrets\.([A-Z0-9_]+)`).FindAllStringSubmatch(wf, -1)
	got := map[string]int{}
	for _, m := range secrets {
		got[m[1]]++
	}
	want := []string{"MACOS_CERT_P12_BASE64", "MACOS_CERT_PASSWORD", "ASC_API_KEY_P8_BASE64", "ASC_API_KEY_ID", "ASC_API_ISSUER_ID"}
	if len(got) != len(want) {
		t.Errorf("macos-sign.yml reads the secrets %v; want exactly %v", got, want)
	}
	for _, name := range want {
		if got[name] != 1 {
			t.Errorf("secret %s is read %d times; want once", name, got[name])
		}
		if strings.Count(wf, "secrets."+name) != strings.Count(sign, "secrets."+name) {
			t.Errorf("secret %s is read outside the signing job", name)
		}
	}
	for _, other := range []string{"rebuild", "check"} {
		if strings.Contains(job(t, wf, other), "environment:") {
			t.Errorf("macos-sign.yml %s must not use an environment", other)
		}
	}
	check := job(t, wf, "check")
	for _, want := range []string{
		"needs: [sign, rebuild]",
		"codesign --verify --strict",
		"Identifier=com.rosmarops.cli",
		"flags=0x10000(runtime)",
		"Authority=Developer ID Application: ",
		"source=Notarized Developer ID",
		`macos-compare-unsigned.sh "$RUNNER_TEMP/signed/$f" "$RUNNER_TEMP/unsigned/$f"`,
		`macos-compare-unsigned.sh "$RUNNER_TEMP/signed/$f" "$RUNNER_TEMP/rebuilt/$f"`,
	} {
		if !strings.Contains(check, want) {
			t.Errorf("macos-sign.yml check lacks %q", want)
		}
	}
}

// The Go of every Mac build is release.yml's, so the rebuild and the dry run
// build what the release builds.
func TestMacSigningUsesTheReleaseGo(t *testing.T) {
	goVersion := regexp.MustCompile(`go-version:\s*"([0-9.]+)"`)
	versions := func(name string) map[string]bool {
		set := map[string]bool{}
		for _, m := range goVersion.FindAllStringSubmatch(workflowText(t, name), -1) {
			set[m[1]] = true
		}
		return set
	}
	rel := versions("release.yml")
	if len(rel) != 1 {
		t.Fatalf("release.yml pins %v; want one Go", rel)
	}
	for _, name := range []string{"macos-sign.yml", "macos-sign-dry-run.yml"} {
		got := versions(name)
		for v := range got {
			if !rel[v] {
				t.Errorf("%s pins Go %s; release.yml pins %v", name, v, rel)
			}
		}
		if len(got) == 0 {
			t.Errorf("%s pins no Go", name)
		}
	}
}

func TestMacSigningDryRunPublishesNothing(t *testing.T) {
	wf := workflowText(t, "macos-sign-dry-run.yml")
	on := wf[strings.Index(wf, "\non:\n"):strings.Index(wf, "\npermissions:")]
	if strings.TrimSpace(on) != "on:\n  workflow_dispatch:" {
		t.Errorf("the dry run must start only by hand:\n%s", on)
	}
	if !strings.Contains(wf, "if: github.ref == 'refs/heads/master'") {
		t.Error("the dry run must build master")
	}
	if !strings.Contains(wf, "uses: ./.github/workflows/macos-sign.yml") {
		t.Error("the dry run must sign with the release's own workflow")
	}
	for _, bad := range []string{"contents: write", "id-token", "attestations", "gh release", "git tag", "git push", "SHA256SUMS", "tag:"} {
		if strings.Contains(wf, bad) {
			t.Errorf("the dry run must publish nothing; it has %q", bad)
		}
	}
}

func TestJourneysCompareBothMacBinaries(t *testing.T) {
	wf := workflowText(t, "journeys.yml")
	prev := job(t, wf, "previous")
	for _, f := range []string{"rosmarops-macos-apple-silicon", "rosmarops-macos-intel"} {
		if !strings.Contains(prev, "-o ../prev/"+f+" ./cmd/rosmarops") {
			t.Errorf("journeys previous does not rebuild %s", f)
		}
	}
	mac := job(t, wf, "previous-macos")
	for _, want := range []string{
		"needs: previous",
		"runs-on: macos-latest",
		"for f in rosmarops-macos-apple-silicon rosmarops-macos-intel; do",
		`[ "$built" = "$released" ] && continue`,
		`if [ "$got" != "$released" ]; then`,
		`macos-compare-unsigned.sh "$RUNNER_TEMP/released/$f" "prev/$f"`,
	} {
		if !strings.Contains(mac, want) {
			t.Errorf("journeys previous-macos lacks %q", want)
		}
	}
	if !strings.Contains(job(t, wf, "journey"), "needs: [candidate, previous, previous-macos]") {
		t.Error("the journeys must wait for the Mac comparison")
	}
}

// The comparison script removes a signature only where there is one, and
// compares the files with tools/machocmp; every job that runs it has Go.
func TestMacCompareScript(t *testing.T) {
	raw := readRepoFile(t, ".github/scripts/macos-compare-unsigned.sh")
	for _, want := range []string{"set -euo pipefail", `codesign --display "$2"`, `codesign --remove-signature "$2"`, `go run ./tools/machocmp "$work/a" "$work/b"`} {
		if !strings.Contains(raw, want) {
			t.Errorf("macos-compare-unsigned.sh lacks %q", want)
		}
	}
	for name, jobName := range map[string]string{"macos-sign.yml": "check", "journeys.yml": "previous-macos"} {
		if !strings.Contains(job(t, workflowText(t, name), jobName), "actions/setup-go@") {
			t.Errorf("%s %s runs the comparison without Go", name, jobName)
		}
	}
	ci := job(t, workflowText(t, "ci.yml"), "verify-macos")
	for _, want := range []string{
		"codesign --force --options runtime --identifier com.rosmarops.cli --sign -",
		`macos-compare-unsigned.sh "$t/a/$arch/rosmarops" "$t/b/$arch/rosmarops"`,
		`macos-compare-unsigned.sh "$t/a/$arch/rosmarops" "$t/b/$arch/signed"`,
	} {
		if !strings.Contains(ci, want) {
			t.Errorf("ci.yml verify-macos lacks %q", want)
		}
	}
}

// readRepoFile reads a file of the repository by its slash path.
func readRepoFile(t *testing.T, rel string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return strings.ReplaceAll(string(raw), "\r\n", "\n")
}

// The Mac binaries are checked as a person gets them: marked as downloaded by
// a browser, accepted by Gatekeeper as notarised, the signature verified, and
// the one for the runner's processor run with --version. After a release it
// is done on this run's signed binaries, checked against the published ones
// by their SHA-256; the dry run does it on the signed binaries it publishes
// nowhere.
func TestMacGatekeeperCheck(t *testing.T) {
	dry := job(t, workflowText(t, "macos-sign-dry-run.yml"), "gatekeeper")
	for _, want := range []string{
		"needs: [build, sign]",
		"runs-on: macos-latest",
		"name: dry-run-macos-signed",
		`./.github/scripts/macos-gatekeeper.sh "$RUNNER_TEMP/signed" "$VERSION"`,
		"VERSION: ${{ needs.build.outputs.version }}",
	} {
		if !strings.Contains(dry, want) {
			t.Errorf("the dry run's gatekeeper job lacks %q:\n%s", want, dry)
		}
	}
	// After publish: the bytes of this run's signing job, checked against the
	// release by their SHA-256 before they are used, never downloaded.
	rel := job(t, workflowText(t, "release.yml"), "gatekeeper")
	for _, want := range []string{
		"needs: [build, publish]",
		"runs-on: macos-latest",
		"name: release-macos-signed",
		`./.github/scripts/check-release-mac.sh "$TAG" "$RUNNER_TEMP/signed"`,
		`./.github/scripts/macos-gatekeeper.sh "$RUNNER_TEMP/signed" "$VERSION"`,
		"VERSION: ${{ needs.build.outputs.version }}",
	} {
		if !strings.Contains(rel, want) {
			t.Errorf("release.yml's gatekeeper job lacks %q:\n%s", want, rel)
		}
	}
	if strings.Index(rel, "check-release-mac.sh") > strings.Index(rel, "macos-gatekeeper.sh") {
		t.Error("the Mac binaries must be checked by their SHA-256 before they are used")
	}
	if strings.Contains(rel, "curl") {
		t.Error("the gatekeeper job must not download the published binaries")
	}
	chk, err := os.ReadFile(filepath.Join("..", "..", ".github", "scripts", "check-release-mac.sh"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"set -euo pipefail",
		`--pattern SHA256SUMS.txt`,
		`releases/tags/$tag`,
		`^sha256:[0-9a-f]{64}$`,
		"does not match SHA256SUMS.txt",
		"does not match the published asset's digest",
	} {
		if !strings.Contains(string(chk), want) {
			t.Errorf("check-release-mac.sh lacks %q", want)
		}
	}

	raw, err := os.ReadFile(filepath.Join("..", "..", ".github", "scripts", "macos-gatekeeper.sh"))
	if err != nil {
		t.Fatal(err)
	}
	sh := string(raw)
	for _, want := range []string{
		"set -uo pipefail",
		`xattr -w com.apple.quarantine "0081;$(printf %x "$(date +%s)");Safari;" "$p"`,
		`chmod +x "$p"`,
		`spctl --assess --type execute -vv "$p"`,
		`spctl --assess --type open --context context:primary-signature -vv "$p"`,
		`grep -q ': accepted$'`,
		`grep -qx 'source=Notarized Developer ID'`,
		`codesign --verify --strict --verbose=2 "$p"`,
		`"$p" --version`,
		`"rosmarops version $version"`,
		"arm64) native=rosmarops-macos-apple-silicon",
		"x86_64) native=rosmarops-macos-intel",
		"exit 1",
	} {
		if !strings.Contains(sh, want) {
			t.Errorf("macos-gatekeeper.sh lacks %q", want)
		}
	}
}

// macSecrets are the secrets of the environment release-macos.
var macSecrets = []string{"MACOS_CERT_P12_BASE64", "MACOS_CERT_PASSWORD", "ASC_API_KEY_P8_BASE64", "ASC_API_KEY_ID", "ASC_API_ISSUER_ID"}

// jobsOf splits a workflow's jobs: job id to its text.
func jobsOf(wf string) map[string]string {
	out := map[string]string{}
	i := strings.Index(wf, "\njobs:\n")
	if i < 0 {
		return out
	}
	body := wf[i+len("\njobs:\n")-1:]
	starts := regexp.MustCompile(`\n  ([A-Za-z0-9_-]+):\n`).FindAllStringSubmatchIndex(body, -1)
	for k, m := range starts {
		end := len(body)
		if k+1 < len(starts) {
			end = starts[k+1][0]
		}
		out[body[m[2]:m[3]]] = body[m[0]:end]
	}
	return out
}

// The signing secrets live only in the environment release-macos. A job that
// reads them must be in that environment; a job that calls macos-sign.yml
// must pass each of them by name, since a called workflow sees an
// environment secret only when its caller passes it (otherwise it reads as
// an empty string, with no error); and macos-sign.yml requires each one.
func TestMacSigningSecretsComeFromTheEnvironment(t *testing.T) {
	sign := workflowText(t, "macos-sign.yml")
	call := sign[strings.Index(sign, "\non:\n"):strings.Index(sign, "\npermissions:")]
	at := strings.Index(call, "\n    secrets:\n")
	if at < 0 {
		t.Fatal("macos-sign.yml declares no secrets under on.workflow_call: its callers cannot pass the environment's secrets")
	}
	declared := call[at:]
	for _, n := range macSecrets {
		if !strings.Contains(declared, "\n      "+n+":\n        required: true\n") {
			t.Errorf("macos-sign.yml does not require the secret %s from its callers", n)
		}
	}
	entries, err := os.ReadDir(filepath.Join("..", "..", ".github", "workflows"))
	if err != nil {
		t.Fatal(err)
	}
	callers := 0
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".yml") {
			continue
		}
		wf := workflowText(t, e.Name())
		for id, jb := range jobsOf(wf) {
			reads := false
			for _, n := range macSecrets {
				if strings.Contains(jb, "secrets."+n) {
					reads = true
				}
			}
			if strings.Contains(jb, "uses: ./.github/workflows/macos-sign.yml") {
				callers++
				if strings.Contains(jb, "secrets: inherit") {
					t.Errorf("%s job %s passes every secret to macos-sign.yml; pass the five by name", e.Name(), id)
				}
				for _, n := range macSecrets {
					if !strings.Contains(jb, "\n      "+n+": ${{ secrets."+n+" }}\n") {
						t.Errorf("%s job %s calls macos-sign.yml without passing %s", e.Name(), id, n)
					}
				}
				continue
			}
			if reads && !strings.Contains(jb, "\n    environment: release-macos\n") {
				t.Errorf("%s job %s reads a signing secret outside the environment release-macos", e.Name(), id)
			}
		}
	}
	// notary-status.yml reads the notary key: only from master, only in
	// release-macos, and it never sends anything for review.
	ns := job(t, workflowText(t, "notary-status.yml"), "status")
	for _, want := range []string{
		"if: github.ref == 'refs/heads/master'",
		"\n    environment: release-macos\n",
		"xcrun notarytool history",
		`xcrun notarytool info "$id"`,
		"SUBMISSION_ID: ${{ inputs.id }}",
		`xcrun notarytool log "$SUBMISSION_ID"`,
	} {
		if !strings.Contains(ns, want) {
			t.Errorf("notary-status.yml lacks %q", want)
		}
	}
	for _, n := range []string{"ASC_API_KEY_P8_BASE64", "ASC_API_KEY_ID", "ASC_API_ISSUER_ID"} {
		if !strings.Contains(ns, "\n          "+n+": ${{ secrets."+n+" }}\n") {
			t.Errorf("notary-status.yml does not pass %s by name", n)
		}
	}
	// The id input reaches the shell only through the environment.
	if strings.Contains(ns[strings.Index(ns, "run: |"):], "${{") {
		t.Error("notary-status.yml must not put an expression into its script")
	}
	for _, bad := range []string{"notarytool submit", "secrets: inherit", "set -x", "actions/checkout", "MACOS_CERT"} {
		if strings.Contains(ns, bad) {
			t.Errorf("notary-status.yml must not use %q", bad)
		}
	}
	if callers != 2 {
		t.Errorf("%d jobs call macos-sign.yml; want release.yml's macos and the dry run's sign", callers)
	}
}

// The rebuild writes its binaries outside the checkout. A binary written
// inside it is an untracked file: git then reports the tree as modified, and
// Go stamps every binary built after it with «+dirty» and
// vcs.modified=true, so the second binary of the loop is no longer the build's.
func TestMacRebuildWritesOutsideTheCheckout(t *testing.T) {
	rebuild := job(t, workflowText(t, "macos-sign.yml"), "rebuild")
	builds := regexp.MustCompile(`go build [^\n]*`).FindAllString(rebuild, -1)
	if len(builds) == 0 {
		t.Fatal("the rebuild job has no go build")
	}
	for _, b := range builds {
		if !strings.Contains(b, `-o "$RUNNER_TEMP/rebuilt/$name"`) {
			t.Errorf("the rebuild writes inside the checkout: %s", b)
		}
	}
	for _, want := range []string{`mkdir -p "$RUNNER_TEMP/rebuilt"`, "path: ${{ runner.temp }}/rebuilt/"} {
		if !strings.Contains(rebuild, want) {
			t.Errorf("the rebuild job lacks %q", want)
		}
	}
	for _, line := range strings.Split(rebuild, "\n") {
		if l := strings.TrimSpace(line); strings.HasPrefix(l, "path:") && !strings.Contains(l, "runner.temp") {
			t.Errorf("the rebuild uploads from inside the checkout: %s", l)
		}
	}
	// The flags stay those of release.yml's build: no -buildvcs=false.
	if strings.Contains(rebuild, "-buildvcs") {
		t.Error("the rebuild must build with release.yml's flags")
	}
}
