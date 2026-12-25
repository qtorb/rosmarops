package windows

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/qtorb/rosmarops/internal/agentdirs"
	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/platform"
	"github.com/qtorb/rosmarops/internal/readscope"
	"github.com/qtorb/rosmarops/internal/yamlsubset"
)

// ListHermes implements platform.Platform (decision 2026-10-27, agentes
// nuevos, N2a; LECTURA-100 §4, steps 2, 3 and 5).
func (w *WindowsPlatform) ListHermes(_ context.Context) (platform.HermesScan, error) {
	home, err := readscope.UserHomeDir()
	if err != nil {
		return platform.HermesScan{}, fmt.Errorf("resolve home dir: %w", err)
	}
	return readHermes(w.layout, home, nil), nil
}

// ReadHermes reads <HERMES_HOME>\config.yaml (HERMES_HOME, or
// %LOCALAPPDATA%\hermes: hermes_constants.py:57-64, 194-201 @ 8acb7f6) and
// every <HERMES_HOME>\profiles\<name>\config.yaml, with the YAML subset
// reader (internal/yamlsubset). A file outside the subset is not read
// (parse_error): never guessed. env is nil outside tests.
func ReadHermes(home string, env agentdirs.Env) platform.HermesScan {
	return readHermes(agentdirs.WindowsLayout, home, env)
}

// readHermes is ReadHermes on layout l (~/.hermes on macOS).
func readHermes(l agentdirs.Layout, home string, env agentdirs.Env) platform.HermesScan {
	hermes := l.HermesHome(home, env)
	var scan platform.HermesScan
	dirs := []string{hermes}
	if entries, err := readscope.ReadDir(filepath.Join(hermes, "profiles")); err == nil {
		for _, e := range entries {
			if e.IsDir() && e.Type()&os.ModeSymlink == 0 {
				dirs = append(dirs, filepath.Join(hermes, "profiles", e.Name()))
			}
		}
	}
	for _, dir := range dirs {
		path := filepath.Join(dir, "config.yaml")
		cfg, servers := readHermesConfig(path, dir)
		if cfg.Status == platform.MCPSourceMissing {
			continue
		}
		scan.Configs = append(scan.Configs, cfg)
		scan.Sources = append(scan.Sources, platform.MCPSource{
			Platform: agentdirs.Hermes, ConfigPath: path, ConfigDir: dir,
			Status: cfg.Status, Reason: cfg.Reason, LoadsMCP: true,
		})
		scan.Servers = append(scan.Servers, servers...)
		if cfg.Status == platform.MCPSourceRead {
			protected := "absent"
			if cfg.ProtectedInstructionFiles != nil {
				protected = fmt.Sprint(*cfg.ProtectedInstructionFiles)
			}
			slog.Info("hermes: config", "path", path, "approvals_mode", cfg.ApprovalMode,
				"protected_instruction_files", protected, "mcp_servers", len(servers))
		}
	}
	return scan
}

// hermesModes are approvals.mode's values (tools/approval_context.py:263).
var hermesModes = map[string]bool{"manual": true, "smart": true, "off": true}

// readHermesConfig reads one config.yaml: its outcome, its security keys and
// its MCP servers.
func readHermesConfig(path, dir string) (platform.HermesConfig, []platform.MCPServer) {
	cfg := platform.HermesConfig{Path: path, ConfigDir: dir}
	raw, status, reason := readBounded(path)
	cfg.Status, cfg.Reason = status, reason
	if status != platform.MCPSourceRead {
		return cfg, nil
	}
	// Read only the keys RosmarOps uses; an unsupported YAML construct outside
	// them is skipped, not a failure (BV-101, decision 1). A construct inside one
	// of these sections is still a parse_error (fail-secure).
	doc, err := yamlsubset.ParseKeys(raw, "approvals", "security", "mcp_servers", "terminal")
	if err != nil {
		slog.Warn("hermes: config not read: outside the YAML subset", "path", path, "err", err)
		cfg.Status, cfg.Reason = platform.MCPSourceFailed, graph.Reason(graph.ReasonParseError, err.Error())
		return cfg, nil
	}
	root, _ := doc.(yamlsubset.Map)

	// approvals.mode: absent → «smart», the Hermes default (config_defaults.py:
	// approvals.mode @ bf0203a; comment «manual | smart | off»). When the key is
	// present, Hermes normalizes it (tools/approval_context.py:263-280): YAML 1.1
	// false («off») → off, true → manual; a valid mode string wins; anything
	// else (an unknown string, or a non-scalar) → manual.
	cfg.ApprovalMode = "smart"
	if mode, present := mapOf(root, "approvals")["mode"]; present {
		cfg.ApprovalMode = "manual"
		if s, ok := mode.(yamlsubset.Scalar); ok {
			if b, isBool := s.Bool(); isBool {
				if !b {
					cfg.ApprovalMode = "off"
				}
			} else if m := strings.ToLower(strings.TrimSpace(s.Text)); hermesModes[m] {
				cfg.ApprovalMode = m
			}
		}
	}
	if s, ok := mapOf(root, "security")["protected_instruction_files"].(yamlsubset.Scalar); ok {
		if b, isBool := s.Bool(); isBool {
			cfg.ProtectedInstructionFiles = &b
		}
	}
	// terminal.backend: "local" when absent (Hermes docs, user-guide/features/
	// tools, read 2026-10-29). An isolated backend keeps the tools inside it; an
	// unrecognized value is treated as local (BV-111, decision 4).
	cfg.TerminalBackend = "local"
	if s, ok := mapOf(root, "terminal")["backend"].(yamlsubset.Scalar); ok {
		if v := strings.ToLower(strings.TrimSpace(s.Text)); v != "" {
			cfg.TerminalBackend = v
		}
	}
	// agent.disabled_toolsets is read on its own: the agent section holds many
	// keys RosmarOps does not use, so a construct outside the YAML subset there
	// must not fail the whole file. When it cannot be read, the web toolsets
	// count as on, the riskier reading.
	agentDoc, err := yamlsubset.ParseKeys(raw, "agent")
	if err != nil {
		slog.Warn("hermes: agent section not read: outside the YAML subset; web tools count as on", "path", path, "err", err)
	}
	agentRoot, _ := agentDoc.(yamlsubset.Map)
	for _, t := range stringList(mapOf(agentRoot, "agent")["disabled_toolsets"]) {
		if t = strings.ToLower(strings.TrimSpace(t)); t != "" {
			cfg.DisabledToolsets = append(cfg.DisabledToolsets, t)
		}
	}
	hermesApprovers(&cfg, mapOf(root, "approvals")["approvers"])
	hermesGateway(&cfg, raw, path)
	return cfg, hermesServers(mapOf(root, "mcp_servers"), path, dir)
}

// hermesApprovers reads approvals.approvers (BV-251, CTO-53 §3;
// hermes_cli/config_defaults.py: ["*"] by default, «lets any admitted member
// answer»): whether it is set, holds "*", and how many entries — never who.
func hermesApprovers(cfg *platform.HermesConfig, v any) {
	if v == nil {
		return
	}
	cfg.ApproversSet = true
	var items []string
	switch t := v.(type) {
	case yamlsubset.Seq:
		for _, it := range t {
			if s, ok := it.(yamlsubset.Scalar); ok && !s.IsNull() {
				items = append(items, strings.TrimSpace(s.Text))
			}
		}
	case yamlsubset.Scalar:
		if !t.IsNull() {
			items = append(items, strings.TrimSpace(t.Text))
		}
	default:
		cfg.ApproversAnyone = true // not a list Hermes reads: assume the default, fail-secure
		return
	}
	cfg.ApproversCount = len(items)
	for _, it := range items {
		if it == "*" {
			cfg.ApproversAnyone = true
		}
	}
}

// hermesGateway reads gateway.platforms.<name>.enabled (BV-251, CTO-53 §1.1;
// gateway/config.py:468). It parses the gateway section on its own, so a
// construct outside the YAML subset there leaves the rest of config.yaml read
// and marks the gateway as unread (its platforms are then unknown). Only the
// platform names and enabled leave this function: the same blocks can hold
// tokens and keys, which are never kept.
func hermesGateway(cfg *platform.HermesConfig, raw []byte, path string) {
	doc, err := yamlsubset.ParseKeys(raw, "gateway")
	if err != nil {
		slog.Warn("hermes: gateway section not read: outside the YAML subset", "path", path, "err", err)
		cfg.GatewayUnread = true
		return
	}
	root, _ := doc.(yamlsubset.Map)
	platforms := mapOf(mapOf(root, "gateway"), "platforms")
	names := make([]string, 0, len(platforms))
	for n := range platforms {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		p := platform.HermesPlatform{Name: strings.ToLower(n)}
		if s, ok := mapOf(platforms, n)["enabled"].(yamlsubset.Scalar); ok {
			if b, isBool := s.Bool(); isBool {
				p.Enabled, p.EnabledSet = b, true
			}
		}
		cfg.GatewayPlatforms = append(cfg.GatewayPlatforms, p)
	}
}

// hermesServers are the mcp_servers entries as MCPServer
// (cli-config.yaml.example:1621-1657; tools/mcp_tool_transport.py:117-134;
// mcp_tool_registration.py:498): url makes a remote server (it wins over
// command, mcp_tool_server_run.py:277-279), transport: sse forces SSE;
// otherwise command and args run a stdio server. env and headers are
// credentials, read as every agent's.
func hermesServers(servers yamlsubset.Map, path, dir string) []platform.MCPServer {
	names := make([]string, 0, len(servers))
	for n := range servers {
		names = append(names, n)
	}
	sort.Strings(names)
	var out []platform.MCPServer
	for _, name := range names {
		entry, ok := servers[name].(yamlsubset.Map)
		if !ok {
			continue // not a server entry
		}
		envMap, headerMap := stringMap(entry["env"]), stringMap(entry["headers"])
		envKeys := sortedKeys(envMap)
		args := stringList(entry["args"])
		command, url := text(entry["command"]), strings.TrimSpace(text(entry["url"]))
		transport := ""
		switch {
		case url != "" && strings.EqualFold(text(entry["transport"]), "sse"):
			transport = "sse"
		case url != "" && (strings.HasPrefix(strings.ToLower(url), "ws://") || strings.HasPrefix(strings.ToLower(url), "wss://")):
			transport = "ws"
		case url != "":
			transport = "http"
		case strings.TrimSpace(command) != "":
			transport = "stdio"
		}
		srv := platform.MCPServer{
			Client: agentdirs.Hermes, Name: name, Command: command, Args: args,
			EnvKeys: envKeys, Env: secretVars(envMap, envKeys),
			Headers:    secretVars(headerMap, sortedKeys(headerMap)),
			ConfigPath: path, Pointer: "/mcp_servers/" + pointerEscape(name), LoadsMCP: true,
			ConfigDir: dir, Scope: platform.MCPScopeUser, Transport: transport, URL: url,
		}
		if url != "" {
			srv.Command = "" // the URL wins: Hermes does not run the command
		} else {
			srv.CommandFileDigest = programFileDigest(command, args, "")
		}
		out = append(out, srv)
	}
	return out
}

func mapOf(m yamlsubset.Map, key string) yamlsubset.Map {
	v, _ := m[key].(yamlsubset.Map)
	return v
}

// text is a scalar's text; "" for anything else or a null.
func text(v any) string {
	s, ok := v.(yamlsubset.Scalar)
	if !ok || s.IsNull() {
		return ""
	}
	return s.Text
}

// stringMap is a mapping of scalars as strings; other values are skipped.
func stringMap(v any) map[string]string {
	m, _ := v.(yamlsubset.Map)
	out := make(map[string]string, len(m))
	for k, val := range m {
		if s, ok := val.(yamlsubset.Scalar); ok {
			out[k] = s.Text
		}
	}
	return out
}

// stringList is a sequence of scalars as strings.
func stringList(v any) []string {
	seq, _ := v.(yamlsubset.Seq)
	out := []string{}
	for _, item := range seq {
		if s, ok := item.(yamlsubset.Scalar); ok {
			out = append(out, s.Text)
		}
	}
	return out
}
