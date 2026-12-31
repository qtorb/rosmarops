package integration_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// stepScript returns the run script of the job's first step, without its
// indentation.
func stepScript(t *testing.T, jb string) string {
	t.Helper()
	at := strings.Index(jb, "        run: |\n")
	if at < 0 {
		t.Fatal("the job has no run script")
	}
	var out []string
	for _, l := range strings.Split(jb[at+len("        run: |\n"):], "\n") {
		if l != "" && !strings.HasPrefix(l, "          ") {
			break
		}
		out = append(out, strings.TrimPrefix(l, "          "))
	}
	return strings.Join(out, "\n")
}

// Stand-ins for Apple's tools: xcrun answers as the notary service would for
// one submission whose status is $STATUS, and fails `log` when $LOG_FAILS is
// set; plutil reads the few keys the script asks for.
const (
	fakeXcrun = `#!/bin/bash
shift; cmd=$1; shift
echo "$cmd $1" >> "$CALLS"
case $cmd in
history) echo '{"history":[{"id":"969b5e5f-5685-4f6d-accf-eea2a06a7889"}]}';;
info) echo "{\"id\":\"$1\",\"createdDate\":\"2026-12-31T15:53:00Z\",\"name\":\"rosmarops-macos-apple-silicon.zip\",\"status\":\"$STATUS\"}";;
log) [ -z "$LOG_FAILS" ] || { echo "the log is not available" >&2; exit 1; }; echo '{"status":"Accepted","issues":null}';;
*) exit 2;;
esac
`
	fakePlutil = `#!/bin/bash
while [ "$1" != -extract ]; do shift; done
k=$2; f=${@: -1}
case $k in
history) grep -o '"id"' "$f" | wc -l | tr -d ' ';;
history.*.id) n=$(echo "$k" | cut -d. -f2); grep -o '"id":"[^"]*"' "$f" | sed -n "$((n + 1))p" | cut -d'"' -f4;;
*) v=$(grep -o "\"$k\":\"[^\"]*\"" "$f" | cut -d'"' -f4); [ -n "$v" ] || exit 1; echo "$v";;
esac
`
)

// notary-status asks Apple for a submission's log only once the submission
// is finished: while it is in progress the run says so and ends green, and a
// failed log of a finished submission fails the run.
func TestNotaryStatusLogOnlyWhenFinished(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("runs the workflow's bash script")
	}
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("no bash")
	}
	script := stepScript(t, job(t, workflowText(t, "notary-status.yml"), "status"))
	const id = "969b5e5f-5685-4f6d-accf-eea2a06a7889"

	run := func(t *testing.T, status string, logFails bool) (summary, calls string, err error) {
		dir := t.TempDir()
		bin := filepath.Join(dir, "bin")
		if err := os.Mkdir(bin, 0o755); err != nil {
			t.Fatal(err)
		}
		for name, body := range map[string]string{"xcrun": fakeXcrun, "plutil": fakePlutil} {
			if err := os.WriteFile(filepath.Join(bin, name), []byte(body), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		sum, rec := filepath.Join(dir, "summary"), filepath.Join(dir, "calls")
		cmd := exec.Command("bash", "-c", script)
		cmd.Env = append(os.Environ(),
			"PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
			"RUNNER_TEMP="+dir, "GITHUB_STEP_SUMMARY="+sum, "CALLS="+rec,
			"ASC_API_KEY_P8_BASE64=a2V5", "ASC_API_KEY_ID=key-id", "ASC_API_ISSUER_ID=issuer",
			"SUBMISSION_ID="+id, "STATUS="+status)
		if logFails {
			cmd.Env = append(cmd.Env, "LOG_FAILS=1")
		}
		out, err := cmd.CombinedOutput()
		s, _ := os.ReadFile(sum)
		c, _ := os.ReadFile(rec)
		t.Logf("%s", out)
		return string(s), string(c), err
	}

	t.Run("in progress", func(t *testing.T) {
		summary, calls, err := run(t, "In Progress", true)
		if err != nil {
			t.Fatalf("a submission still under review must end green: %v", err)
		}
		if !strings.Contains(summary, id+": In Progress, no log yet") {
			t.Errorf("summary lacks the pending line:\n%s", summary)
		}
		if strings.Contains(calls, "log ") {
			t.Errorf("asked for the log of a submission in progress:\n%s", calls)
		}
	})
	t.Run("finished, log fails", func(t *testing.T) {
		_, calls, err := run(t, "Accepted", true)
		if err == nil {
			t.Fatal("a failed log of a finished submission must fail the run")
		}
		if !strings.Contains(calls, "log "+id) {
			t.Errorf("did not ask for the log:\n%s", calls)
		}
	})
	t.Run("finished, log given", func(t *testing.T) {
		if _, _, err := run(t, "Invalid", false); err != nil {
			t.Fatalf("the log of a finished submission must end green: %v", err)
		}
	})
}
