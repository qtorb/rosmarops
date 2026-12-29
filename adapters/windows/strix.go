package windows

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/qtorb/rosmarops/internal/agentdirs"
	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/platform"
	"github.com/qtorb/rosmarops/internal/readscope"
)

// ListStrix implements platform.Platform.
func (w *WindowsPlatform) ListStrix(_ context.Context) (platform.StrixScan, error) {
	home, err := readscope.UserHomeDir()
	if err != nil {
		return platform.StrixScan{}, fmt.Errorf("resolve home dir: %w", err)
	}
	return ReadStrix(w.layout, home), nil
}

// ReadStrix reads Strix in <home>/.strix, the same folder on every system
// (usestrix/strix at 0477eb6: Path.home() / ".strix"):
//   - bin/strix (on Windows also bin/strix.exe), the program its installer
//     puts there: its presence;
//   - cli-config.json, the settings Strix saves: which credential keys its
//     env block holds (by name: a key counts when its value is not null or
//     empty, and the value is dropped there and never kept, logged or
//     hashed), and STRIX_ACTION_APPROVALS and STRIX_TELEMETRY, which are not
//     secrets;
//   - platform-auth.json: whether its api_token key holds a value, dropped
//     the same way; subscription-auth.json: only whether it exists.
//
// mcp-servers.json (its format is not documented) and the strix_runs/
// folders are never opened. Variables set in the terminal are not read.
func ReadStrix(l agentdirs.Layout, home string) platform.StrixScan {
	dir := agentdirs.StrixDir(home)
	scan := platform.StrixScan{ConfigDir: dir}
	present := false
	for _, prog := range l.StrixPrograms(home) {
		present = present || lstatExists(prog)
	}
	if !present {
		return scan
	}
	scan.Present = true
	scan.Config = readStrixConfig(filepath.Join(dir, "cli-config.json"))
	scan.PlatformAuth = readStrixAuth(filepath.Join(dir, "platform-auth.json"), "api_token")
	scan.SubscriptionAuth = statStrixFile(filepath.Join(dir, "subscription-auth.json"))
	scan.SubscriptionAuth.Set = scan.SubscriptionAuth.Exists
	return scan
}

// readStrixConfig reads cli-config.json, bounded (invariant 6): the env
// block's key names, and the two settings.
func readStrixConfig(path string) platform.StrixConfig {
	c := platform.StrixConfig{Path: path, Owner: graph.OwnerUnknown}
	raw, status, reason := readBounded(path)
	c.Status, c.Reason = status, reason
	if status != platform.MCPSourceRead {
		return c
	}
	if info, err := readscope.Lstat(path); err == nil {
		c.Mode, c.Owner = fileModeOwner(info)
	}
	var doc struct {
		Env map[string]json.RawMessage `json:"env"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		c.Status, c.Reason = platform.MCPSourceFailed, graph.Reason(graph.ReasonParseError, err.Error())
		return c
	}
	for _, k := range platform.StrixCredentialKeys {
		if strixHolds(doc.Env[k]) {
			c.Keys = append(c.Keys, k)
		}
	}
	c.Approvals = strixBool(doc.Env["STRIX_ACTION_APPROVALS"])
	if v, ok := doc.Env["STRIX_TELEMETRY"]; ok && strings.TrimSpace(string(v)) != "null" {
		c.TelemetrySet = true
		var s string
		if json.Unmarshal(v, &s) == nil {
			c.Telemetry = s
		} else {
			c.Telemetry = strings.TrimSpace(string(v))
		}
	}
	return c
}

// strixHolds reports a JSON value that is there and not null or an empty
// string. It does not look further into it.
func strixHolds(raw json.RawMessage) bool {
	switch strings.TrimSpace(string(raw)) {
	case "", "null", `""`:
		return false
	}
	return true
}

// strixBool reads a true/false setting as Strix's settings read it
// (pydantic): 1, true, yes, on, t, y are true and 0, false, no, off, f, n
// false, without case; JSON true and false too. Absent when the key is not
// there, other for anything else.
func strixBool(raw json.RawMessage) platform.OptBool {
	t := strings.TrimSpace(string(raw))
	if t == "" || t == "null" {
		return platform.OptAbsent
	}
	var s string
	if json.Unmarshal(raw, &s) != nil {
		s = t
	}
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "1", "true", "yes", "on", "t", "y":
		return platform.OptTrue
	case "0", "false", "no", "off", "f", "n":
		return platform.OptFalse
	}
	return platform.OptOther
}

// readStrixAuth reads an account file only to know whether key holds a
// value; the value is dropped and never kept.
func readStrixAuth(path, key string) platform.StrixFile {
	f := statStrixFile(path)
	if !f.Exists {
		return f
	}
	raw, status, reason := readBounded(path)
	f.Status, f.Reason = status, reason
	if status != platform.MCPSourceRead {
		return f
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(raw, &doc); err != nil {
		f.Status, f.Reason = platform.MCPSourceFailed, graph.Reason(graph.ReasonParseError, err.Error())
		return f
	}
	f.Set = strixHolds(doc[key])
	return f
}

// statStrixFile sees a file from its metadata only: never opened, never
// followed.
func statStrixFile(path string) platform.StrixFile {
	f := platform.StrixFile{Path: path, Owner: graph.OwnerUnknown, Status: platform.MCPSourceMissing}
	info, err := readscope.Lstat(path)
	if err != nil {
		return f
	}
	f.Exists, f.Status = true, platform.MCPSourceRead
	f.Mode, f.Owner = fileModeOwner(info)
	return f
}
