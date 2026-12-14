//go:build windows

package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"time"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/winpath"
)

// usageWindowConfig is the usage statistics window's text, all from the
// catalog, passed as base64 JSON on the first stdin line so no code page
// touches it (as the connect window's).
type usageWindowConfig struct {
	Title        string `json:"title"`
	TitleText    string `json:"titletext"`
	Why          string `json:"why"`
	Body         string `json:"body"`
	Never        string `json:"never"`
	Check        string `json:"check"`
	Yes          string `json:"yes"`
	No           string `json:"no"`
	Thanks       string `json:"thanks"`
	OK           string `json:"ok"`
	Icon         string `json:"icon"`
	IconFallback string `json:"iconfallback"`
}

func usageWindowConfigFrom(cat catalog.Catalog) usageWindowConfig {
	icon, _ := os.Executable()
	return usageWindowConfig{
		Title: "RosmarOps",
		// The notice (BV-386): title, what is sent, what is never sent and how
		// to turn it off, then «OK» and «Turn off». The earlier question's why,
		// check and thank-you are empty, so the window leaves them out.
		TitleText: cat.Text("usage.notice.title", nil),
		Body:      cat.Text("usage.notice.body", nil),
		Never:     cat.Text("usage.notice.never", nil),
		Yes:       cat.Text("usage.window.ok", nil),
		No:        cat.Text("usage.notice.turn_off", nil),
		OK:        cat.Text("usage.window.ok", nil),
		Icon:      icon,
	}
}

func usageWindowInput(c usageWindowConfig) string {
	b, _ := json.Marshal(c)
	return base64.StdEncoding.EncodeToString(b)
}

// askUsageWindow shows the usage statistics notice in its window (BV-286,
// BV-386) and returns the person's choice, and a function the caller runs once
// it has recorded it, which waits for the window to close. A window that could
// not be shown, or that ended before it painted, is usageWindowNotShown: the
// notice is then printed in the console.
func askUsageWindow(cat catalog.Catalog) (usageWindowAnswer, func()) {
	// PowerShell by absolute path, with PSModulePath narrowed to the system
	// modules, as for every RosmarOps window.
	ps := winpath.PowerShellExe()
	if ps == "" {
		ps = "powershell"
	}
	cmd := exec.Command(ps, windowCmdArgs()...)
	cmd.Env = winpath.ChildEnv(os.Environ())
	stdin, err := cmd.StdinPipe()
	if err != nil {
		recordWindowFailure()
		return usageWindowNotShown, nil
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		recordWindowFailure()
		return usageWindowNotShown, nil
	}
	if err := cmd.Start(); err != nil {
		slog.Info("usage window not shown", "err", err)
		recordWindowFailure()
		return usageWindowNotShown, nil
	}
	if err := writeWindowScript(stdin, usageWindowScript); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		recordWindowFailure()
		return usageWindowNotShown, nil
	}
	fmt.Fprintln(stdin, usageWindowInput(usageWindowConfigFrom(cat)))
	ans := awaitUsageWindow(readUsageWindow(stdout), usageAnswerLimit, time.After, func() { _ = cmd.Process.Kill() })
	if ans == usageWindowNotShown {
		slog.Info("usage window ended before it showed; showing the notice in the console")
		recordWindowFailure()
	}
	return ans, func() {
		_ = stdin.Close()
		waitWindowExit(cmd, "usage", windowExitLimit)
	}
}
