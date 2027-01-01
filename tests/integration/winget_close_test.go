package integration_test

import (
	"strings"
	"testing"
)

// winget-close.yml writes to microsoft/winget-pkgs with the qtorb token. These
// checks pin what keeps it narrow: by hand only, inputs only through the
// environment, only open RosmarOps pull requests of qtorb, checked before
// anything is written, and nothing but a comment and a close.
func TestWingetCloseIsNarrow(t *testing.T) {
	wf := workflowText(t, "winget-close.yml")
	on := wf[strings.Index(wf, "\non:\n"):strings.Index(wf, "\npermissions:")]
	if strings.Contains(on, "push") || strings.Contains(on, "schedule") || strings.Contains(on, "pull_request") || !strings.Contains(on, "workflow_dispatch:") {
		t.Errorf("winget-close must run by hand only: %s", on)
	}
	for _, want := range []string{
		"permissions: {}",
		"GH_TOKEN: ${{ secrets.WINGET_TOKEN }}",
		"REPO: microsoft/winget-pkgs",
		`[ "$state" = open ]`,
		`[ "$login" = qtorb ]`,
		`"RosmarOps.RosmarOps version "*) ;;`,
		`''|*[!0-9]*)`,
	} {
		if !strings.Contains(wf, want) {
			t.Errorf("winget-close.yml lacks %q", want)
		}
	}
	// The inputs are used only through the environment.
	for _, line := range strings.Split(wf, "\n") {
		if strings.Contains(line, "${{ inputs.") && !strings.HasPrefix(strings.TrimSpace(line), "PRS:") && !strings.HasPrefix(strings.TrimSpace(line), "COMMENT:") {
			t.Errorf("an input is used outside the environment: %s", line)
		}
	}
	check := job(t, wf, "winget-close")
	if strings.Index(check, "is not open") > strings.Index(check, "issues/$pr/comments") {
		t.Error("the pull requests must be checked before anything is written")
	}
	// Only a comment and a close.
	writes := 0
	for _, line := range strings.Split(wf, "\n") {
		if strings.Contains(line, "gh api -X") {
			writes++
			if !strings.Contains(line, "-X POST \"repos/$REPO/issues/$pr/comments\"") && !strings.Contains(line, "-X PATCH \"repos/$REPO/pulls/$pr\" -f state=closed") {
				t.Errorf("unexpected write: %s", line)
			}
		}
	}
	if writes != 2 {
		t.Errorf("want exactly the comment and the close, got %d writes", writes)
	}
	for _, bad := range []string{"merge", "state=open", "git push", "actions/checkout"} {
		if strings.Contains(check, bad) {
			t.Errorf("winget-close must not %q", bad)
		}
	}
}
