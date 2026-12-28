package trust_test

// The report's «Scan my network» link, run through the real binary as the
// system opens it: the link as the only argument, nobody to answer. With the
// latest report's code, and with any other code, it opens no internet
// connection and sends nothing, writes nothing in the home folder, and leaves
// the report's pages as they were. Another code only says that the link is
// not valid.

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/report"
)

func TestScanLinkRuntime(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the runtime trace is implemented for Linux")
	}
	s := newSandbox(t)
	for _, args := range [][]string{{"init"}, {"run", "--unattended"}} {
		cmd := exec.Command(s.binary, args...)
		cmd.Dir, cmd.Env = s.work, s.env
		out, err := cmd.CombinedOutput()
		var exitErr *exec.ExitError
		if err != nil && !(errors.As(err, &exitErr) && args[0] == "run") {
			t.Fatalf("rosmarops %v: %v\n%s", args, err, out)
		}
	}
	reportDir := report.DefaultReportDirIn(s.home)
	v2, err := os.ReadFile(filepath.Join(report.DataDir(reportDir), report.V2FileName))
	if err != nil || len(v2) == 0 {
		t.Fatalf("the review wrote no report: %v", err)
	}
	sum := sha256.Sum256(v2)
	code := hex.EncodeToString(sum[:])[:16]
	other := "0123456789abcdef"
	if other == code {
		other = "fedcba9876543210"
	}
	pages := []string{report.HTMLFileName, report.LangFileName("en"), report.LangFileName("es")}
	homeDir := filepath.Join(s.home, ".rosmarops", "home")

	strace, straceErr := exec.LookPath("strace")
	for name, c := range map[string]struct {
		code    string
		refused bool
	}{"latest code": {code, false}, "another code": {other, true}} {
		before := homeSnapshot(t, homeDir)
		pagesBefore := readAll(t, reportDir, pages)
		argv := []string{s.binary, "rosmarops://network/scan/" + c.code}
		trace := filepath.Join(t.TempDir(), "link.strace")
		if straceErr == nil {
			argv = append([]string{strace, "-f", "-qq", "-Y", "-e", "trace=connect,sendto,sendmsg", "-o", trace}, argv...)
		} else {
			t.Log("strace not available: the network part is not checked")
		}
		cmd := exec.Command(argv[0], argv[1:]...)
		cmd.Dir, cmd.Env = s.work, s.env
		cmd.Stdin = nil // nobody to answer
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Logf("%s: exit %v", name, err)
		}
		if straceErr == nil {
			raw, err := os.ReadFile(trace)
			if err != nil {
				t.Fatal(err)
			}
			for _, line := range strings.Split(string(raw), "\n") {
				if strings.Contains(line, "AF_INET") {
					t.Errorf("%s: inet socket call: %s", name, line)
				}
			}
		}
		if after := homeSnapshot(t, homeDir); !sameSnapshot(before, after) {
			t.Errorf("%s: the home folder changed: %v -> %v", name, before, after)
		}
		for i, p := range readAll(t, reportDir, pages) {
			if !bytes.Equal(p, pagesBefore[i]) {
				t.Errorf("%s: %s changed", name, pages[i])
			}
		}
		said := strings.TrimSpace(string(out))
		t.Logf("%s said %q; trace bytes %d", name, said, traceSize(trace))
		if c.refused {
			if !isLinkInvalid(said) {
				t.Errorf("%s: said %q, want only guard.link.invalid", name, said)
			}
		} else if isLinkInvalid(said) {
			t.Errorf("%s: the latest report's link is refused", name)
		}
	}
}

// isLinkInvalid reports whether s is exactly guard.link.invalid in a language.
func isLinkInvalid(s string) bool {
	for _, lang := range []string{"en", "es"} {
		if cat, err := catalog.Load(lang); err == nil && s == strings.TrimSpace(cat.Text("guard.link.invalid", nil)) {
			return true
		}
	}
	return false
}

// homeSnapshot is every file under dir with its SHA-256; empty when dir does
// not exist.
func homeSnapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	m := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(b)
		m[p] = hex.EncodeToString(sum[:])
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func sameSnapshot(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

func readAll(t *testing.T, dir string, names []string) [][]byte {
	t.Helper()
	out := make([][]byte, len(names))
	for i, n := range names {
		b, err := os.ReadFile(filepath.Join(dir, n))
		if err != nil {
			t.Fatalf("report page %s: %v", n, err)
		}
		out[i] = b
	}
	return out
}

func traceSize(p string) int64 {
	fi, err := os.Stat(p)
	if err != nil {
		return -1
	}
	return fi.Size()
}
