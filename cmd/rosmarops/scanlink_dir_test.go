package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/qtorb/rosmarops/internal/company"
	"github.com/qtorb/rosmarops/internal/config"
	"github.com/qtorb/rosmarops/internal/report"
)

// linkHome is a fresh user folder for the link's tests.
func linkHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Chdir(home)
	return home
}

// TestReportCodeNeedsAReport: a report file that is empty or not a valid JSON
// object has no code; a JSON object has one.
func TestReportCodeNeedsAReport(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{
		"empty": "", "blank": " \n\t", "array": "[]", "null": "null", "string": `"x"`,
		"broken": `{"schema_version":2`, "trailing": `{} x`,
	} {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if code, err := reportCodeOf(p); err == nil {
			t.Errorf("%s: code %q", name, code)
		}
	}
	p := filepath.Join(dir, "ok")
	if err := os.WriteFile(p, []byte(`{"schema_version":2}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, err := reportCodeOf(p); err != nil || len(code) != 16 {
		t.Fatalf("a report's code: %q %v", code, err)
	}
}

// TestEmptyReportOpensNoLink: with an empty latest report no link opens,
// not even the one with the empty file's well-known code.
func TestEmptyReportOpensNoLink(t *testing.T) {
	home := linkHome(t)
	data := report.DataDir(report.DefaultReportDirIn(home))
	if err := os.MkdirAll(data, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data, report.V2FileName), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if code, ok := latestReportCode(); ok {
		t.Fatalf("an empty report has code %q", code)
	}
	if _, ok := scanLinkArgs([]string{"rosmarops://network/scan/e3b0c44298fc1c14"}); ok {
		t.Fatal("the empty file's code opens the window")
	}
}

// TestLinkUsesTheReviewsFolder: the link's code and the redrawn home use the
// folder the review writes in, decided by the same function: with a trusted
// company configuration the usual folder, whatever config.json says; without
// one, config.json's folder.
func TestLinkUsesTheReviewsFolder(t *testing.T) {
	home := linkHome(t)
	other := filepath.Join(home, "elsewhere")
	cfg := config.DefaultConfig()
	cfg.ReportDirectory = other
	cfgPath := filepath.Join(home, ".rosmarops", "config.json")
	if err := os.MkdirAll(filepath.Dir(cfgPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := config.WriteConfig(cfgPath, cfg); err != nil {
		t.Fatal(err)
	}
	defaultDir, err := report.DefaultReportDir()
	if err != nil {
		t.Fatal(err)
	}
	for state, want := range map[string]string{company.Trusted: defaultDir, company.Absent: other, company.Untrusted: other} {
		comp := &companyRun{loaded: company.Loaded{State: state}, source: configSourceUser, noSummary: true}
		got, err := lastReportDirWith(cfgPath, comp)
		if err != nil || got != want {
			t.Errorf("%s: link folder %q %v, want %q", state, got, err, want)
		}
		review := &companyRun{loaded: company.Loaded{State: state}, source: configSourceUser}
		if r := review.reportDirFor(cfg.ReportDirectory, defaultDir); r != got {
			t.Errorf("%s: the review writes in %q, the link reads %q", state, r, got)
		}
	}
}
