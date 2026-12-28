//go:build windows

package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"syscall"
	"time"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/winpath"
)

// createNoWindow is CREATE_NO_WINDOW: with the program's own console freed
// (it came from the report's link), PowerShell gets no console window of
// its own either, so the «Scan my network» window is the only thing on the
// screen.
const createNoWindow = 0x08000000

// newNetworkWindowTalk is the conversation in the «Scan my network» window;
// fallback asks in the console when the window cannot be shown. noConsole
// says the program has no console (it came from a link).
func newNetworkWindowTalk(cat catalog.Catalog, fallback netTalker, noConsole bool) (netTalker, bool) {
	return &windowTalk{
		cat: cat, fallback: fallback, after: time.After, windowFailed: recordWindowFailure,
		start: func(first netWindowStep) (*netWindowProc, bool) {
			p, ok := startNetworkWindow(first, noConsole)
			if !ok {
				recordWindowFailure()
			}
			return p, ok
		},
	}, true
}

// networkWindowCommand is the window's PowerShell, with the environment of
// networkWindowEnv.
func networkWindowCommand() *exec.Cmd {
	ps := winpath.PowerShellExe()
	if ps == "" {
		ps = "powershell"
	}
	cmd := exec.Command(ps, windowCmdArgs()...)
	cmd.Env = winpath.ChildEnv(networkWindowEnv(os.Environ()))
	return cmd
}

// startNetworkWindow starts the window on its first step and waits until it
// has painted; false when it could not be shown.
func startNetworkWindow(first netWindowStep, noConsole bool) (*netWindowProc, bool) {
	// PowerShell by absolute path, with PSModulePath narrowed to the system
	// modules, as for every RosmarOps window.
	cmd := networkWindowCommand()
	if noConsole {
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNoWindow}
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, false
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, false
	}
	if err := cmd.Start(); err != nil {
		slog.Info("network window not shown", "err", err)
		return nil, false
	}
	kill := func() { _ = cmd.Process.Kill() }
	if err := writeWindowScript(stdin, networkWindowScript); err != nil {
		kill()
		_ = cmd.Wait()
		return nil, false
	}
	icon, _ := os.Executable()
	cfg := networkWindowConfig{Title: "RosmarOps", Icon: icon, Step: first}
	if _, err := fmt.Fprintln(stdin, networkWindowEncode(cfg)); err != nil {
		kill()
		_ = cmd.Wait()
		return nil, false
	}
	ev := readNetworkWindow(stdout)
	select {
	case e, ok := <-ev:
		if !ok || !e.shown {
			_ = stdin.Close()
			waitWindowExit(cmd, "network", windowExitLimit)
			return nil, false
		}
	case <-time.After(networkAnswerLimit):
		kill()
		_ = cmd.Wait()
		return nil, false
	}
	return &netWindowProc{
		send: func(s netWindowStep) error { return writeNetworkStep(stdin, s) },
		ev:   ev,
		end: func() {
			_ = stdin.Close()
			waitWindowExit(cmd, "network", windowExitLimit)
		},
		kill: kill,
	}, true
}

// writeNetworkStep is one step line for a running window.
func writeNetworkStep(stdin io.Writer, s netWindowStep) error {
	_, err := fmt.Fprintln(stdin, "step "+networkWindowEncode(s))
	return err
}

// networkWindowConfig is the window's first line: its title, its icon and
// the first step, all from the catalog, as base64 JSON so no code page
// touches it.
type networkWindowConfig struct {
	Title        string        `json:"title"`
	Icon         string        `json:"icon"`
	IconFallback string        `json:"iconfallback"`
	Step         netWindowStep `json:"step"`
}

// networkWindowEncode is v as base64 JSON, one line.
func networkWindowEncode(v any) string {
	b, _ := json.Marshal(v)
	return base64.StdEncoding.EncodeToString(b)
}
