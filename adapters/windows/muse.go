package windows

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strings"

	"github.com/qtorb/rosmarops/internal/agentdirs"
	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/platform"
	"github.com/qtorb/rosmarops/internal/readscope"
	"github.com/qtorb/rosmarops/internal/scan/secrets"
)

// ListMuse implements platform.Platform.
func (w *WindowsPlatform) ListMuse(_ context.Context, repoRoots []string) (platform.MuseScan, error) {
	home, err := readscope.UserHomeDir()
	if err != nil {
		return platform.MuseScan{}, fmt.Errorf("resolve home dir: %w", err)
	}
	return ReadMuse(w.layout, home, nil, repoRoots), nil
}

// ReadMuse reads Muse Code on layout l, from its published documentation
// (Muse Code 1.5.5, pages configuration, permissions and extending):
//   - settings.json in its configuration folder: permissions.default_profile,
//     tools.web_search.mode, tools.web_fetch.enabled, mcp_servers, whether
//     a hooks block exists, and telemetry.enabled and contributor_mode_enabled
//     (what it sends to Meta). Never an environment variable or a start
//     option. A file without "schema_version": 1 is not valid
//     for Muse Code («malformed settings file»), so it is failed: incomplete
//     coverage, not factory values.
//   - per repository, the existence of .muse/ (presence), .muse/hooks.json
//     and .mcp.json, with os.Lstat; none is opened.
//
// Its data folder (the sessions), .agents/memory/ and the Keychain are never
// opened. On Windows its documentation gives no paths, so the agent is only
// detected, by <home>\.config\muse\settings.json, and nothing is read. env is
// nil outside tests.
func ReadMuse(l agentdirs.Layout, home string, env agentdirs.Env, repoRoots []string) platform.MuseScan {
	dir := l.MuseConfigDir(home, env)
	scan := platform.MuseScan{ConfigDir: dir}
	settings := filepath.Join(dir, "settings.json")
	if l == agentdirs.WindowsLayout {
		scan.DetectedOnly = true
		scan.Present = lstatExists(settings)
		return scan
	}
	scan.Settings, scan.Servers = readMuseSettings(settings, dir)
	scan.Present = scan.Settings.Status != platform.MCPSourceMissing || isDirExists(l.MuseDataDir(home, env))
	for _, root := range repoRoots {
		if lstatExists(filepath.Join(root, ".muse")) {
			scan.Present = true
		}
		if p := filepath.Join(root, ".muse", "hooks.json"); lstatExists(p) {
			scan.Hooks = append(scan.Hooks, platform.MuseHook{Path: p, Root: root})
		}
		if p := filepath.Join(root, ".mcp.json"); lstatExists(p) {
			scan.ProjectMCP = append(scan.ProjectMCP, platform.MuseHook{Path: p, Root: root})
		}
	}
	if !scan.Present {
		return platform.MuseScan{ConfigDir: dir}
	}
	return scan
}

func lstatExists(p string) bool { _, err := readscope.Lstat(p); return err == nil }

// museMCP is one entry of mcp_servers: stdio (command, args, env) or
// streamable_http (url, headers), with enabled and mode (configuration page,
// «MCP servers»).
type museMCP struct {
	Name    string            `json:"name"`
	Command string            `json:"command"`
	Args    []string          `json:"args"`
	Env     map[string]string `json:"env"`
	URL     string            `json:"url"`
	Headers map[string]string `json:"headers"`
	Enabled *bool             `json:"enabled"`
}

// readMuseSettings reads settings.json, bounded (invariant 6). Only the keys
// above are decoded; any other key is ignored, values and all.
func readMuseSettings(path, dir string) (platform.MuseSettings, []platform.MCPServer) {
	s := platform.MuseSettings{Path: path}
	raw, status, reason := readBounded(path)
	s.Status, s.Reason = status, reason
	if status != platform.MCPSourceRead {
		return s, nil
	}
	var doc struct {
		SchemaVersion json.RawMessage `json:"schema_version"`
		Permissions   struct {
			DefaultProfile string `json:"default_profile"`
		} `json:"permissions"`
		Tools struct {
			WebSearch struct {
				Mode string `json:"mode"`
			} `json:"web_search"`
			WebFetch struct {
				Enabled *bool `json:"enabled"`
			} `json:"web_fetch"`
		} `json:"tools"`
		Telemetry   json.RawMessage `json:"telemetry"`
		Contributor json.RawMessage `json:"contributor_mode_enabled"`
		MCPServers  json.RawMessage `json:"mcp_servers"`
		Hooks       json.RawMessage `json:"hooks"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		s.Status, s.Reason = platform.MCPSourceFailed, graph.Reason(graph.ReasonParseError, err.Error())
		return s, nil
	}
	if strings.TrimSpace(string(doc.SchemaVersion)) != "1" {
		s.Status, s.Reason = platform.MCPSourceFailed, graph.Reason(graph.ReasonParseError, "schema_version is not 1")
		return s, nil
	}
	s.Profile, s.UnknownProfile = museProfile(doc.Permissions.DefaultProfile)
	s.WebSearchOff = strings.EqualFold(strings.TrimSpace(doc.Tools.WebSearch.Mode), "off")
	s.WebFetchOff = doc.Tools.WebFetch.Enabled != nil && !*doc.Tools.WebFetch.Enabled
	s.HasHooks = nonEmptyJSON(doc.Hooks)
	s.Telemetry = museTelemetry(doc.Telemetry)
	s.Contributor = jsonOptBool(doc.Contributor)
	return s, museServers(doc.MCPServers, path, dir)
}

// museTelemetry is telemetry.enabled: absent when the block or the key is
// missing, other when the block is not an object.
func museTelemetry(raw json.RawMessage) platform.OptBool {
	if len(raw) == 0 || strings.TrimSpace(string(raw)) == "null" {
		return platform.OptAbsent
	}
	var block map[string]json.RawMessage
	if err := json.Unmarshal(raw, &block); err != nil {
		return platform.OptOther
	}
	return jsonOptBool(block["enabled"])
}

// jsonOptBool is a JSON value as a true/false setting: absent when missing,
// other when it is not a boolean.
func jsonOptBool(raw json.RawMessage) platform.OptBool {
	switch strings.TrimSpace(string(raw)) {
	case "":
		return platform.OptAbsent
	case "true":
		return platform.OptTrue
	case "false":
		return platform.OptFalse
	}
	return platform.OptOther
}

// museProfile is the profile in its canonical form. The documentation gives
// the ids :ask-me, :auto-review and :unrestricted, and names the read-only
// profile without its id, so the colon, case and separators are ignored.
func museProfile(v string) (profile string, unknown bool) {
	key := strings.NewReplacer(":", "", "-", "", "_", "", " ", "").Replace(strings.ToLower(strings.TrimSpace(v)))
	switch key {
	case "":
		return "", false
	case "askme":
		return platform.MuseProfileAskMe, false
	case "autoreview":
		return platform.MuseProfileAutoReview, false
	case "unrestricted":
		return platform.MuseProfileUnrestricted, false
	case "readonly":
		return platform.MuseProfileReadOnly, false
	}
	return "", true
}

func nonEmptyJSON(raw json.RawMessage) bool {
	switch strings.TrimSpace(string(raw)) {
	case "", "null", "{}", "[]":
		return false
	}
	return true
}

// museServers reads mcp_servers as a map by name or as a list of entries
// with a name: the documentation shows its fields, not its shape. A disabled
// server ({"enabled": false}) is left out.
func museServers(raw json.RawMessage, path, dir string) []platform.MCPServer {
	if !nonEmptyJSON(raw) {
		return nil
	}
	entries := map[string]museMCP{}
	var byName map[string]museMCP
	if json.Unmarshal(raw, &byName) == nil {
		entries = byName
	} else {
		var list []museMCP
		if json.Unmarshal(raw, &list) != nil {
			return nil
		}
		for i, e := range list {
			name := e.Name
			if name == "" {
				name = fmt.Sprintf("%d", i)
			}
			entries[name] = e
		}
	}
	names := make([]string, 0, len(entries))
	for n := range entries {
		names = append(names, n)
	}
	sort.Strings(names)
	var out []platform.MCPServer
	for _, name := range names {
		e := entries[name]
		if e.Enabled != nil && !*e.Enabled {
			continue
		}
		if e.Command == "" && e.URL == "" {
			continue
		}
		srv := platform.MCPServer{
			Client: agentdirs.MuseCode, Name: name, ConfigPath: path, ConfigDir: dir,
			Pointer: "/mcp_servers/" + name, LoadsMCP: true, Scope: platform.MCPScopeUser,
		}
		if e.URL != "" {
			srv.URL, srv.Transport = e.URL, "http"
		} else {
			srv.Command, srv.Args, srv.Transport = e.Command, append([]string{}, e.Args...), "stdio"
		}
		srv.EnvKeys, srv.Env = museSecretEntries(e.Env)
		_, srv.Headers = museSecretEntries(e.Headers)
		out = append(out, srv)
	}
	return out
}

// museSecretEntries are a map's keys and its values as SecretValues, sorted;
// a value that is only a ${VAR} reference names a variable, not a secret,
// and is left out.
func museSecretEntries(m map[string]string) ([]string, []platform.EnvVar) {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var vars []platform.EnvVar
	for _, k := range keys {
		v := strings.TrimSpace(m[k])
		if v == "" || (strings.HasPrefix(v, "${") && strings.HasSuffix(v, "}") && strings.Count(v, "${") == 1) {
			continue
		}
		vars = append(vars, platform.EnvVar{Key: k, Value: secrets.NewSecretValue(m[k])})
	}
	return keys, vars
}
