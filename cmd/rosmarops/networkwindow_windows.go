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

// networkAnswerLimit: a window nobody answers closes as «Not now».
const networkAnswerLimit = 10 * time.Minute

// networkWindowConfig is the window's text, all from the catalog, passed as
// base64 JSON on the first stdin line so no code page touches it.
type networkWindowConfig struct {
	Title        string `json:"title"`
	TitleText    string `json:"titletext"`
	Body         string `json:"body"`
	Scan         string `json:"scan"`
	NotNow       string `json:"notnow"`
	Icon         string `json:"icon"`
	IconFallback string `json:"iconfallback"`
}

func networkWindowConfigFrom(cat catalog.Catalog) networkWindowConfig {
	icon, _ := os.Executable()
	title, body := networkWindowTexts(cat.Text("network.scan.ask", nil))
	return networkWindowConfig{
		Title:     "RosmarOps",
		TitleText: title,
		Body:      body,
		Scan:      cat.Text("network.window.scan", nil),
		NotNow:    cat.Text("network.window.not_now", nil),
		Icon:      icon,
	}
}

func networkWindowInput(c networkWindowConfig) string {
	b, _ := json.Marshal(c)
	return base64.StdEncoding.EncodeToString(b)
}

// askNetworkWindow shows the «Scan my network» window and returns the
// person's answer. A window that could not be shown, or that ended before it
// painted, is networkWindowNotShown: the question is then asked in the
// console.
func askNetworkWindow(cat catalog.Catalog) networkWindowAnswer {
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
		return networkWindowNotShown
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		recordWindowFailure()
		return networkWindowNotShown
	}
	if err := cmd.Start(); err != nil {
		slog.Info("network window not shown", "err", err)
		recordWindowFailure()
		return networkWindowNotShown
	}
	if err := writeWindowScript(stdin, networkWindowScript); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		recordWindowFailure()
		return networkWindowNotShown
	}
	fmt.Fprintln(stdin, networkWindowInput(networkWindowConfigFrom(cat)))
	ans := awaitNetworkWindow(readNetworkWindow(stdout), networkAnswerLimit, time.After, func() { _ = cmd.Process.Kill() })
	if ans == networkWindowNotShown {
		slog.Info("network window ended before it showed; asking in the console")
		recordWindowFailure()
	}
	_ = stdin.Close()
	waitWindowExit(cmd, "network", windowExitLimit)
	return ans
}
