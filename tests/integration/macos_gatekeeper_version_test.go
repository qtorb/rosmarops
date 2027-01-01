package integration_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

// An unbraced expansion right before a non-ASCII character: macOS's bash
// (3.2) reads the character as part of the variable's name, so with set -u
// «$version»» stops the script with «unbound variable».
var bareExpansionBeforeNonASCII = regexp.MustCompile(`\$([A-Za-z_][A-Za-z0-9_]*|[0-9@*#?$!-])[^\x00-\x7F]`)

func TestScriptsBraceExpansionsBeforeNonASCII(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("..", "..", ".github", "scripts", "*.sh"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no scripts found: %v", err)
	}
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(string(raw), "\n") {
			if m := bareExpansionBeforeNonASCII.FindString(line); m != "" {
				t.Errorf("%s:%d: write ${...} before a non-ASCII character: %q", filepath.Base(f), i+1, m)
			}
		}
	}
}

// The --version check of macos-gatekeeper.sh, run on its own with a fake
// binary: it must compare stdout only, whatever the program logs to stderr,
// and a wrong version must fail the check without stopping the script.
func TestMacGatekeeperVersionCheck(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the script runs on macOS; bash is not assumed on Windows")
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("no bash")
	}
	raw, err := os.ReadFile(filepath.Join("..", "..", ".github", "scripts", "macos-gatekeeper.sh"))
	if err != nil {
		t.Fatal(err)
	}
	sh := string(raw)
	const start = "  if [ \"$f\" = \"$native\" ]; then\n"
	i := strings.Index(sh, start)
	if i < 0 {
		t.Fatal("macos-gatekeeper.sh has no --version block")
	}
	j := strings.Index(sh[i:], "\n  fi\n")
	if j < 0 {
		t.Fatal("the --version block has no end")
	}
	block := sh[i : i+j+len("\n  fi\n")]

	dir := t.TempDir()
	fake := filepath.Join(dir, "rosmarops-macos-apple-silicon")
	if err := os.WriteFile(fake, []byte("#!/bin/sh\n"+
		"echo 'INFO language: system display language' >&2\n"+
		"echo 'rosmarops version 1.2.3'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	run := func(version string) string {
		t.Helper()
		script := "set -uo pipefail\n" +
			"f=rosmarops-macos-apple-silicon; native=$f; bad=0\n" +
			"p=\"$1\"; version=\"$2\"\n" + block +
			"echo \"bad=$bad\"\n"
		cmd := exec.Command(bash, "-c", script, "check", fake, version)
		cmd.Env = append(os.Environ(), "LC_ALL=en_US.UTF-8")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("the --version block stopped the script: %v\n%s", err, out)
		}
		return string(out)
	}

	ok := run("1.2.3")
	if !strings.Contains(ok, "bad=0") {
		t.Errorf("the right version with noise on stderr must pass:\n%s", ok)
	}
	if !strings.Contains(ok, "INFO language") {
		t.Errorf("stderr must still be shown in the log:\n%s", ok)
	}

	wrong := run("9.9.9")
	if !strings.Contains(wrong, "bad=1") || !strings.Contains(wrong, "did not print «rosmarops version 9.9.9»") {
		t.Errorf("a different version must fail the check and say so:\n%s", wrong)
	}
	if strings.Contains(wrong, "unbound variable") {
		t.Errorf("the message must not stop on an unbound variable:\n%s", wrong)
	}
}
