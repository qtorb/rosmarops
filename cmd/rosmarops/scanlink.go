package main

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/qtorb/rosmarops/internal/config"
	"github.com/qtorb/rosmarops/internal/guard"
	"github.com/qtorb/rosmarops/internal/report"
)

// The report's «Scan my network» link, rosmarops://network/scan/<code>. The
// empty «My home» shows it as a button. It only opens the «Scan my network»
// window, through `rosmarops network scan` and every check of that command,
// and only when its code is the one of the latest report on this computer:
// a link from an older report, another computer or anywhere else opens
// nothing. The scan still needs «Scan my network» in the window.

// linkScanFlag is the hidden flag of `rosmarops network scan` the link
// becomes: the link's code.
const linkScanFlag = "link"

// reportCodeOf is a report's code: the first 16 hexadecimal digits of the
// SHA-256 of the report file. It changes with every review and cannot be
// guessed from outside the computer.
func reportCodeOf(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("report code: %w", err)
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])[:guard.NetworkScanCodeLen], nil
}

// lastReportDir is the reports directory the findings window reads the last
// review from: the configuration's, or the default one.
func lastReportDir(cfgPath string) (string, error) {
	cfg, err := config.LoadConfig(cfgPath)
	if err != nil {
		return "", fmt.Errorf("load config: %w", err)
	}
	if cfg.ReportDirectory != "" {
		return cfg.ReportDirectory, nil
	}
	return report.DefaultReportDir()
}

// latestReportCode is the code of the latest report on this computer, from
// the file the findings window reads the last review from; false when there
// is none.
func latestReportCode() (string, bool) {
	cfgPath, err := config.ResolveConfigPath()
	if err != nil {
		return "", false
	}
	dir, err := lastReportDir(cfgPath)
	if err != nil {
		return "", false
	}
	code, err := reportCodeOf(filepath.Join(report.DataDir(dir), report.V2FileName))
	if err != nil {
		return "", false
	}
	return code, true
}

// latestReportCodeHook is latestReportCode; the tests replace it.
var latestReportCodeHook = latestReportCode

// scanLinkCurrent reports whether code is the latest report's.
func scanLinkCurrent(code string) bool {
	latest, ok := latestReportCodeHook()
	return ok && guard.IsNetworkScanCode(code) && subtle.ConstantTimeCompare([]byte(code), []byte(latest)) == 1
}

// scanLinkArgs turns the command line of a «Scan my network» link into the
// command it opens: `rosmarops network scan --link <code>`. ok is false
// unless the link is the only argument, has the exact form and carries the
// latest report's code. Nothing of the link but the code reaches the
// program, and the code only says the link is from the latest report.
func scanLinkArgs(args []string) ([]string, bool) {
	if len(args) != 1 {
		return nil, false
	}
	code, ok := guard.ParseNetworkScanLink(args[0])
	if !ok || !scanLinkCurrent(code) {
		return nil, false
	}
	return []string{"network", "scan", "--" + linkScanFlag, code}, true
}

// rewriteHomeReport draws «My home» from the last scan in the last review's
// pages, in the reports directory the findings window reads, and returns
// report.html's path: report.ErrNoHomeReport when there is none to draw in,
// or nothing to draw. It writes only those pages.
func rewriteHomeReport() (string, error) {
	cfgPath, err := config.ResolveConfigPath()
	if err != nil {
		return "", report.ErrNoHomeReport
	}
	dir, err := lastReportDir(cfgPath)
	if err != nil {
		return "", report.ErrNoHomeReport
	}
	home := reportHome()
	if home == nil {
		return "", report.ErrNoHomeReport
	}
	path, err := report.RewriteHome(dir, home, time.Local)
	if errors.Is(err, report.ErrNoHomeReport) {
		return "", err
	}
	if err != nil {
		return "", fmt.Errorf("rewrite home: %w", err)
	}
	return path, nil
}
