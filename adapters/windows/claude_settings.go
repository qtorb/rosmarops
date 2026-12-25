package windows

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/qtorb/rosmarops/internal/agentdirs"
	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/jsonc"
	"github.com/qtorb/rosmarops/internal/jsonkeys"
	"github.com/qtorb/rosmarops/internal/platform"
	"github.com/qtorb/rosmarops/internal/readscope"
	"github.com/qtorb/rosmarops/internal/scan/repos"
	"github.com/qtorb/rosmarops/internal/scan/secrets"
)

// settingsFile is the only part of a Claude Code settings file RosmarOps
// decodes (https://code.claude.com/docs/en/settings-reference): permission
// keys, .mcp.json approvals, env, the commands Claude Code runs (hooks,
// statusLine, apiKeyHelper, customHeadersHelper), two managed-only keys and the auto memory keys. Any other key is
// discarded; keys are matched exactly (jsonkeys.Decode, B5). Command texts are read only to see that a
// command exists; they are never kept.
type settingsFile struct {
	// EnabledPlugins is read for one key only (BV-253 §B.2): whether
	// RosmarOps's own plugin is enabled.
	EnabledPlugins map[string]json.RawMessage `json:"enabledPlugins"`
	Permissions    struct {
		Allow                               []string `json:"allow"`
		Ask                                 []string `json:"ask"`
		Deny                                []string `json:"deny"`
		DefaultMode                         string   `json:"defaultMode"`
		DisableBypassPermissionsMode        string   `json:"disableBypassPermissionsMode"`
		DisableAutoMode                     string   `json:"disableAutoMode"`
		AdditionalDirectories               []string `json:"additionalDirectories"`
		BlockReadsOutsideWorkingDirectories bool     `json:"blockReadsOutsideWorkingDirectories"`
	} `json:"permissions"`
	DisableAutoMode string `json:"disableAutoMode"`

	// Sandbox is the sandbox object (BV-232 §1): the keys the engine models.
	Sandbox struct {
		Enabled                  *bool `json:"enabled"`
		FailIfUnavailable        *bool `json:"failIfUnavailable"`
		AllowUnsandboxedCommands *bool `json:"allowUnsandboxedCommands"`
		// AutoAllowBashIfSandboxed (BV-249 §3.1, CTO-59 §1): true when absent.
		AutoAllowBashIfSandboxed *bool `json:"autoAllowBashIfSandboxed"`
		Network                  struct {
			AllowedDomains  []string `json:"allowedDomains"`
			StrictAllowlist *bool    `json:"strictAllowlist"`
		} `json:"network"`
		Filesystem struct {
			DenyRead   []string `json:"denyRead"`
			AllowRead  []string `json:"allowRead"`
			AllowWrite []string `json:"allowWrite"`
		} `json:"filesystem"`
		// Credentials (BV-273): read only to recognise a template in use.
		Credentials struct {
			Files []struct {
				Path string `json:"path"`
				Mode string `json:"mode"`
			} `json:"files"`
		} `json:"credentials"`
	} `json:"sandbox"`

	EnabledMcpjsonServers      []string `json:"enabledMcpjsonServers"`
	DisabledMcpjsonServers     []string `json:"disabledMcpjsonServers"`
	EnableAllProjectMcpServers *bool    `json:"enableAllProjectMcpServers"`

	Env map[string]string `json:"env"`

	Hooks map[string][]struct {
		// Matcher and If are read only to recognise RosmarOps's own hook
		// (BV-226 §4: neither may be set on it).
		Matcher string `json:"matcher"`
		Hooks   []struct {
			Type    string `json:"type"`
			Command string `json:"command"`
			If      string `json:"if"`
		} `json:"hooks"`
	} `json:"hooks"`
	StatusLine *struct {
		Type    string `json:"type"`
		Command string `json:"command"`
	} `json:"statusLine"`
	APIKeyHelper string `json:"apiKeyHelper"`
	// CustomHeadersHelper is a command Claude Code runs to get extra HTTP
	// headers for its requests (Claude Code 2.1.341), the same way it runs
	// apiKeyHelper; only its presence is kept.
	CustomHeadersHelper string `json:"customHeadersHelper"`

	AllowManagedPermissionRulesOnly bool   `json:"allowManagedPermissionRulesOnly"`
	ManagedSourcesBehavior          string `json:"managedSourcesBehavior"`

	// BV-251 (CTO-53 §1.2): the organization's channel policy, read in the
	// managed settings.
	ChannelsEnabled       *bool    `json:"channelsEnabled"`
	AllowedChannelPlugins []string `json:"allowedChannelPlugins"`

	// Auto memory (code.claude.com/docs/en/memory): whether it is on, and
	// the folder it is moved to. Both are read from any settings scope.
	AutoMemoryEnabled   *bool  `json:"autoMemoryEnabled"`
	AutoMemoryDirectory string `json:"autoMemoryDirectory"`
}

// controlKeys are the managed settings keys that are not policy keys
// (https://code.claude.com/docs/en/managed-settings#how-claude-code-combines-managed-sources).
var controlKeys = map[string]bool{"managedSourcesBehavior": true, "wslInheritsWindowsSettings": true}

// ListClaudeSettings implements platform.Platform.
//
// Files read (https://code.claude.com/docs/en/settings):
//   - user: <configuration folder>/settings.json, where the folder is
//     CLAUDE_CONFIG_DIR or ~/.claude (CLAUDE_CONFIG_DIR moves user settings,
//     https://code.claude.com/docs/en/env-vars);
//   - project: <repo>/.claude/settings.json;
//   - local: <repo>/.claude/settings.local.json;
//   - managed, on Windows only (see readManaged).
//
// Trust comes from ~/.claude.json, which stays in the home directory: the
// documentation does not say CLAUDE_CONFIG_DIR moves it.
func (w *WindowsPlatform) ListClaudeSettings(ctx context.Context, repoRoots []string) (platform.ClaudeSettingsScan, error) {
	home, err := readscope.UserHomeDir()
	if err != nil {
		return platform.ClaudeSettingsScan{}, fmt.Errorf("resolve home dir: %w", err)
	}
	dir := claudeConfigDir(home)

	var scan platform.ClaudeSettingsScan
	scan.Files = append(scan.Files, ReadClaudeSettings(filepath.Join(dir, "settings.json"), platform.MCPScopeUser, "", dir))
	homeIsRoot := false
	for _, root := range repoRoots {
		scan.Files = append(scan.Files,
			ReadClaudeSettings(filepath.Join(root, ".claude", "settings.json"), platform.MCPScopeProject, root, dir),
			ReadClaudeSettings(filepath.Join(root, ".claude", "settings.local.json"), platform.MCPScopeLocal, root, dir),
		)
		homeIsRoot = homeIsRoot || sameDir(root, home)
	}
	// BV-232 §5: ~/.claude/settings.local.json is the local settings of the
	// project that is the home folder itself: Claude Code reads it only in
	// sessions started there, not in every project (permissions,
	// configuration-home exception). It is read like any settings file, so it
	// is a configuration the report knows; its rules count only when the home
	// folder is one of the projects, where the loop above already read it.
	if !homeIsRoot {
		f := ReadClaudeSettings(filepath.Join(home, ".claude", "settings.local.json"), platform.MCPScopeLocal, home, dir)
		f.HomeLocalOnly = true
		scan.Files = append(scan.Files, f)
	}
	scan.Trust = readProjectTrust(filepath.Join(home, ".claude.json"))
	// VS Code's user folder, where Claude Code's VS Code mode lives: the same
	// folder Copilot's reader uses (copilotVSCodeUserDir), so off Windows it is
	// VS Code's own path for this system, not the Windows one.
	vscodeUser := copilotVSCodeUserDir(w.layout, home, agentdirs.Env(readscope.LookupEnv))
	scan.VSCode = readVSCodeMode(filepath.Join(vscodeUser, "settings.json"), dir)
	if w.managed != nil {
		w.managed.read(ctx, dir, &scan)
	}
	scan.OwnPlugin = ownPluginEnabled(scan) && ReadOwnPlugin(pluginsDir(dir))
	return scan, nil
}

// read fills the managed sources of scan, highest priority first
// (https://code.claude.com/docs/en/managed-settings#how-claude-code-combines-managed-sources):
// the remote-settings cache, HKLM, the managed settings files, HKCU.
// Nothing is written.
func (m *managedLocations) read(ctx context.Context, configDir string, scan *platform.ClaudeSettingsScan) {
	managed := func(path string) platform.ClaudeSettingsFile {
		return ReadClaudeSettings(path, platform.MCPScopeManaged, "", configDir)
	}

	// 1. Cache of server-managed settings
	// (https://code.claude.com/docs/en/claude-directory: remote-settings.json).
	scan.Managed = append(scan.Managed, platform.ManagedSource{
		Kind: platform.ManagedRemote, Files: []platform.ClaudeSettingsFile{managed(filepath.Join(configDir, "remote-settings.json"))},
	})
	// 2. HKLM registry (Windows only).
	if m.registry != nil {
		scan.Managed = append(scan.Managed, platform.ManagedSource{
			Kind: platform.ManagedHKLM, Files: []platform.ClaudeSettingsFile{m.readRegistry(ctx, HiveHKLM, configDir)},
		})
	}
	// 3. managed-settings.json, then managed-settings.d/*.json in
	// alphabetical order, hidden files and non-.json files ignored
	// (managed-settings, "Split a file-based policy across teams").
	files := []platform.ClaudeSettingsFile{managed(filepath.Join(m.dir, "managed-settings.json"))}
	dropIn := filepath.Join(m.dir, "managed-settings.d")
	entries, err := readscope.ReadDir(dropIn)
	switch {
	case err == nil:
		var names []string
		for _, e := range entries {
			if !e.IsDir() && !strings.HasPrefix(e.Name(), ".") && strings.HasSuffix(e.Name(), ".json") {
				names = append(names, e.Name())
			}
		}
		sort.Strings(names)
		for _, n := range names {
			files = append(files, managed(filepath.Join(dropIn, n)))
		}
	case !os.IsNotExist(err):
		// A managed-settings.d that exists but cannot be read is a present
		// admin document (managed-settings, "When an admin document counts
		// as present").
		files = append(files, platform.ClaudeSettingsFile{
			Scope: platform.MCPScopeManaged, ConfigPath: dropIn, ConfigDir: configDir,
			Status: platform.MCPSourceFailed, Reason: graph.Reason(graph.ReasonReadError, err.Error()),
		})
	}
	scan.Managed = append(scan.Managed, platform.ManagedSource{Kind: platform.ManagedFiles, Files: files})
	// 4. HKCU registry (user-writable; Windows only).
	if m.registry != nil {
		scan.Managed = append(scan.Managed, platform.ManagedSource{
			Kind: platform.ManagedHKCU, Files: []platform.ClaudeSettingsFile{m.readRegistry(ctx, HiveHKCU, configDir)},
		})
	}

	mcp := managed(filepath.Join(m.dir, "managed-mcp.json"))
	mcp = platform.ClaudeSettingsFile{Scope: mcp.Scope, ConfigPath: mcp.ConfigPath, ConfigDir: mcp.ConfigDir, Status: mcp.Status, Reason: mcp.Reason}
	scan.ManagedMCP = &mcp

	// The legacy path is not read by Claude Code: existence only, never opened.
	if _, err := readscope.Lstat(m.legacy); m.legacy != "" && err == nil {
		scan.LegacyManagedPath = m.legacy
	}
}

// readRegistry reads one hive's Settings value as a managed settings
// document, with path "registry:<hive>\SOFTWARE\Policies\ClaudeCode\Settings".
func (m *managedLocations) readRegistry(ctx context.Context, hive, configDir string) platform.ClaudeSettingsFile {
	f := platform.ClaudeSettingsFile{Scope: platform.MCPScopeManaged, ConfigPath: registryPath(hive), ConfigDir: configDir}
	value, exists, err := m.registry.PolicySettings(ctx, hive)
	switch {
	case err != nil:
		slog.Warn("claude settings: could not read registry", "path", f.ConfigPath, "err", err)
		f.Status, f.Reason = platform.MCPSourceFailed, graph.Reason(graph.ReasonReadError, err.Error())
		return f
	case !exists:
		f.Status = platform.MCPSourceMissing
		return f
	case len(value) > MaxConfigBytes:
		f.Status = platform.MCPSourceFailed
		f.Reason = graph.Reason(graph.ReasonSizeLimitExceeded, fmt.Sprintf("%d bytes > %d (invariant 6)", len(value), MaxConfigBytes))
		return f
	}
	f.Status = platform.MCPSourceRead
	return parseClaudeSettings(value, f)
}

// sameDir reports two folders are the same one, by their cleaned path
// (case-insensitively on Windows, where paths are).
func sameDir(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if filepath.Separator == '\\' {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// ReadClaudeSettings reads one Claude Code settings file. The outcome follows
// readMCPFile: missing, failed (read_error, parse_error,
// size_limit_exceeded; files over 2 MB are not opened) or read.
func ReadClaudeSettings(path, scope, scopePath, configDir string) platform.ClaudeSettingsFile {
	f := platform.ClaudeSettingsFile{Scope: scope, ScopePath: scopePath, ConfigPath: path, ConfigDir: configDir}
	raw, status, reason := readBounded(path)
	f.Status, f.Reason = status, reason
	if status != platform.MCPSourceRead {
		return f
	}
	return parseClaudeSettings(raw, f)
}

// parseClaudeSettings decodes a settings document into f.
func parseClaudeSettings(raw []byte, f platform.ClaudeSettingsFile) platform.ClaudeSettingsFile {
	if len(strings.TrimSpace(string(raw))) == 0 {
		return f
	}
	var s settingsFile
	conflicts, err := jsonkeys.Decode(raw, &s)
	if err != nil {
		slog.Warn("claude settings: could not parse", "path", f.ConfigPath, "err", err)
		f.Status = platform.MCPSourceFailed
		f.Reason = graph.Reason(graph.ReasonParseError, err.Error())
		return f
	}
	f.KeyConflicts = conflicts
	f.HasPolicyKey = hasPolicyKey(raw)
	if f.Scope == platform.MCPScopeUser || f.Scope == platform.MCPScopeManaged {
		f.OwnPluginEnabled = strings.TrimSpace(string(s.EnabledPlugins[ownPluginID])) == "true"
	}

	p := s.Permissions
	f.Permissions = platform.ClaudePermissions{
		Allow:                               p.Allow,
		Ask:                                 p.Ask,
		Deny:                                p.Deny,
		DefaultMode:                         p.DefaultMode,
		DisableBypassPermissionsMode:        p.DisableBypassPermissionsMode,
		AdditionalDirectories:               p.AdditionalDirectories,
		BlockReadsOutsideWorkingDirectories: p.BlockReadsOutsideWorkingDirectories,
	}
	sb := s.Sandbox
	f.Permissions.Sandbox = platform.ClaudeSandbox{
		AllowedDomains: sb.Network.AllowedDomains, DenyRead: sb.Filesystem.DenyRead,
		AllowRead: sb.Filesystem.AllowRead, AllowWrite: sb.Filesystem.AllowWrite,
	}
	if sb.AutoAllowBashIfSandboxed != nil {
		f.Permissions.Sandbox.AutoAllowBash, f.Permissions.Sandbox.AutoAllowBashSet = *sb.AutoAllowBashIfSandboxed, true
	}
	if sb.Network.StrictAllowlist != nil {
		f.Permissions.Sandbox.StrictAllowlist, f.Permissions.Sandbox.StrictAllowlistSet = *sb.Network.StrictAllowlist, true
	}
	for _, cf := range sb.Credentials.Files {
		f.Permissions.Sandbox.CredentialFiles = append(f.Permissions.Sandbox.CredentialFiles, cf.Path+":"+cf.Mode)
	}
	if sb.Enabled != nil {
		f.Permissions.Sandbox.Enabled, f.Permissions.Sandbox.EnabledSet = *sb.Enabled, true
	}
	if sb.FailIfUnavailable != nil {
		f.Permissions.Sandbox.FailIfUnavailable, f.Permissions.Sandbox.FailIfUnavailableSet = *sb.FailIfUnavailable, true
	}
	if sb.AllowUnsandboxedCommands != nil {
		f.Permissions.Sandbox.AllowUnsandboxedCommands, f.Permissions.Sandbox.AllowUnsandboxedCommandsSet = *sb.AllowUnsandboxedCommands, true
	}
	switch {
	case s.DisableAutoMode != "":
		f.Permissions.DisableAutoMode, f.Permissions.DisableAutoModePointer = s.DisableAutoMode, "/disableAutoMode"
	case p.DisableAutoMode != "":
		f.Permissions.DisableAutoMode, f.Permissions.DisableAutoModePointer = p.DisableAutoMode, "/permissions/disableAutoMode"
	}

	f.EnabledMcpjsonServers = s.EnabledMcpjsonServers
	f.DisabledMcpjsonServers = s.DisabledMcpjsonServers
	f.EnableAllProjectMcpServers = s.EnableAllProjectMcpServers
	f.Env = secretVars(s.Env, sortedKeys(s.Env))
	f.Executables = executablePointers(s)
	// BV-226 §4: RosmarOps's own SessionStart hook and status line, in user
	// or managed settings only, are listed apart and are not executables
	// like any other.
	f.HasStatusLine = s.StatusLine != nil && strings.TrimSpace(s.StatusLine.Command) != ""
	if f.Scope == platform.MCPScopeUser || f.Scope == platform.MCPScopeManaged {
		f.OwnHooks, f.Executables = ownHooks(s, f.Executables)
	}
	if f.Scope == platform.MCPScopeProject || f.Scope == platform.MCPScopeLocal {
		// BV-107: only project configuration can carry a hook that runs a
		// script of the repository it ships in.
		f.HookScripts = resolveHookScripts(s, f.ScopePath)
	}
	f.AllowManagedPermissionRulesOnly = s.AllowManagedPermissionRulesOnly
	f.ManagedSourcesBehavior = s.ManagedSourcesBehavior
	if f.Scope == platform.MCPScopeManaged {
		f.ChannelsEnabled, f.AllowedChannelPlugins = s.ChannelsEnabled, s.AllowedChannelPlugins
	}
	f.AutoMemoryEnabled, f.AutoMemoryDirectory = s.AutoMemoryEnabled, strings.TrimSpace(s.AutoMemoryDirectory)
	return f
}

// executablePointers lists the JSON Pointers of the commands a settings
// document makes Claude Code run: every "command" hook handler
// (/hooks/<event>/<group>/hooks/<handler>/command), statusLine.command and
// apiKeyHelper (https://code.claude.com/docs/en/settings-reference#hooks).
// Handlers of other types (prompt, agent, http, mcp_tool) run no command.
func executablePointers(s settingsFile) []string {
	var out []string
	events := make([]string, 0, len(s.Hooks))
	for e := range s.Hooks {
		events = append(events, e)
	}
	sort.Strings(events)
	for _, event := range events {
		for g, group := range s.Hooks[event] {
			for h, handler := range group.Hooks {
				if handler.Type == "command" && strings.TrimSpace(handler.Command) != "" {
					out = append(out, "/hooks/"+pointerEscape(event)+"/"+strconv.Itoa(g)+"/hooks/"+strconv.Itoa(h)+"/command")
				}
			}
		}
	}
	if s.StatusLine != nil && s.StatusLine.Type == "command" && strings.TrimSpace(s.StatusLine.Command) != "" {
		out = append(out, "/statusLine/command")
	}
	if strings.TrimSpace(s.APIKeyHelper) != "" {
		out = append(out, "/apiKeyHelper")
	}
	if strings.TrimSpace(s.CustomHeadersHelper) != "" {
		out = append(out, "/customHeadersHelper")
	}
	return out
}

// winVolume matches a Windows drive prefix (C:...): such a command token is
// absolute, not a path inside the project.
var winVolume = regexp.MustCompile(`^[A-Za-z]:`)

// resolveHookScripts finds, for a project settings document, the commands
// whose text names a regular file inside the project (BV-107, contract §2).
// It walks the same command handlers as executablePointers, in the same
// order, so the pointers match. The command text stays local to this call and
// is never kept. root is the project root (ScopePath); it is empty for a
// non-project file, where no candidate can resolve.
func resolveHookScripts(s settingsFile, root string) []platform.HookScript {
	if root == "" {
		return nil
	}
	var out []platform.HookScript
	add := func(pointer, command string) {
		// The first token that resolves to a regular file inside the project
		// wins: a command such as "node x.js || bun x.js" names one script.
		for _, tok := range splitCommand(expandProjectDir(command)) {
			if rel, size, ok := repoScriptCandidate(tok, root); ok {
				out = append(out, platform.HookScript{Pointer: pointer, Path: rel, Size: size})
				return
			}
		}
	}
	events := make([]string, 0, len(s.Hooks))
	for e := range s.Hooks {
		events = append(events, e)
	}
	sort.Strings(events)
	for _, event := range events {
		for g, group := range s.Hooks[event] {
			for h, handler := range group.Hooks {
				if handler.Type == "command" && strings.TrimSpace(handler.Command) != "" {
					add("/hooks/"+pointerEscape(event)+"/"+strconv.Itoa(g)+"/hooks/"+strconv.Itoa(h)+"/command", handler.Command)
				}
			}
		}
	}
	if s.StatusLine != nil && s.StatusLine.Type == "command" && strings.TrimSpace(s.StatusLine.Command) != "" {
		add("/statusLine/command", s.StatusLine.Command)
	}
	if strings.TrimSpace(s.APIKeyHelper) != "" {
		add("/apiKeyHelper", s.APIKeyHelper)
	}
	if strings.TrimSpace(s.CustomHeadersHelper) != "" {
		add("/customHeadersHelper", s.CustomHeadersHelper)
	}
	return out
}

// projectDirVars are the two ways a command writes Claude Code's variable
// for the project's root, the usual way to name a script of the project.
var projectDirVars = []string{"${CLAUDE_PROJECT_DIR}", "$CLAUDE_PROJECT_DIR"}

// expandProjectDir rewrites a path written from the project's root with
// $CLAUDE_PROJECT_DIR or ${CLAUDE_PROJECT_DIR} as the same path relative to
// that root, so the command names the file the way repoScriptCandidate
// checks it: "$CLAUDE_PROJECT_DIR"/.claude/hooks/x.sh becomes
// .claude/hooks/x.sh. The variable counts where a shell would expand it:
// bare or inside double quotes, never inside single quotes, and never as
// the start of a longer name. Whether the file exists is still checked
// afterwards.
func expandProjectDir(cmd string) string {
	if !strings.Contains(cmd, "CLAUDE_PROJECT_DIR") {
		return cmd
	}
	var out strings.Builder
	single, double := false, false
	for i := 0; i < len(cmd); {
		c := cmd[i]
		switch {
		case c == '\'' && !double:
			single = !single
		case c == '"' && !single:
			double = !double
		case c == '$' && !single:
			if n := projectDirVarLen(cmd[i:]); n > 0 {
				j := i + n
				// The quote that closes "$CLAUDE_PROJECT_DIR" before the path.
				if j < len(cmd) && cmd[j] == '"' && double {
					double = false
					j++
				}
				k := j
				for k < len(cmd) && (cmd[k] == '/' || cmd[k] == '\\') {
					k++
				}
				out.WriteByte(' ')
				if k == j {
					// The root itself, not a path under it: nothing to name.
					i = j
					continue
				}
				i = k
				continue
			}
		}
		out.WriteByte(c)
		i++
	}
	return out.String()
}

// projectDirVarLen is the length of the project variable s starts with, or
// 0 when s starts with none, or with a longer name such as
// $CLAUDE_PROJECT_DIRS.
func projectDirVarLen(s string) int {
	for _, v := range projectDirVars {
		if !strings.HasPrefix(s, v) {
			continue
		}
		if !strings.HasSuffix(v, "}") && len(s) > len(v) {
			if c := s[len(v)]; c == '_' || (c >= '0' && c <= '9') || (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') {
				return 0
			}
		}
		return len(v)
	}
	return 0
}

// splitCommand breaks a command into tokens: quotes are dropped and the shell
// operators ||, &&, ; and | become separators, as does whitespace (contract
// §2.1).
func splitCommand(cmd string) []string {
	return strings.Fields(strings.NewReplacer(
		`"`, " ", `'`, " ", "||", " ", "&&", " ", ";", " ", "|", " ",
	).Replace(cmd))
}

// repoScriptCandidate reports whether tok is a path, relative to the project
// root, of a regular file inside the project (contract §2.2), and returns its
// project-relative path (slash-separated) and size. It never opens the file
// and never follows a symlink (Lstat). A forced-exclusion directory anywhere
// in the path disqualifies it (invariant 5).
func repoScriptCandidate(tok, root string) (string, int64, bool) {
	tok = strings.TrimSpace(tok)
	if tok == "" || strings.HasPrefix(tok, "/") || strings.HasPrefix(tok, `\`) || winVolume.MatchString(tok) {
		return "", 0, false
	}
	clean := filepath.Clean(filepath.FromSlash(tok))
	if clean == "." || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return "", 0, false
	}
	for _, seg := range strings.Split(filepath.ToSlash(clean), "/") {
		if repos.IsForcedExclusion(seg) {
			return "", 0, false
		}
	}
	info, err := readscope.Lstat(filepath.Join(root, clean))
	if err != nil || !info.Mode().IsRegular() {
		return "", 0, false // missing, a directory, or a symlink
	}
	return filepath.ToSlash(clean), info.Size(), true
}

// hasPolicyKey reports whether a document sets a policy key: a key other
// than the control keys, to a value other than null. Values are inspected
// only for null and then dropped.
func hasPolicyKey(raw []byte) bool {
	var keys map[string]json.RawMessage
	if json.Unmarshal(raw, &keys) != nil {
		return false
	}
	for k, v := range keys {
		if !controlKeys[k] && strings.TrimSpace(string(v)) != "null" {
			return true
		}
	}
	return false
}

// readProjectTrust returns every project entry of ~/.claude.json with its
// hasTrustDialogAccepted value, sorted by path. A missing, oversize or
// unreadable file yields no entries.
func readProjectTrust(path string) []platform.ProjectTrust {
	raw, status, _ := readBounded(path)
	if status != platform.MCPSourceRead || len(strings.TrimSpace(string(raw))) == 0 {
		return nil
	}
	var cfg claudeJSONFile
	// The same file as the MCP source of ~/.claude.json, which reports its
	// key conflicts (B5).
	if _, err := jsonkeys.Decode(raw, &cfg); err != nil {
		return nil
	}
	trust := make([]platform.ProjectTrust, 0, len(cfg.Projects))
	for p, entry := range cfg.Projects {
		trust = append(trust, platform.ProjectTrust{Path: p, Accepted: entry.HasTrustDialogAccepted})
	}
	sort.Slice(trust, func(i, j int) bool { return trust[i].Path < trust[j].Path })
	return trust
}

// readBounded reads a file of at most MaxConfigBytes (invariant 6). It
// returns the content, or the missing/failed status with a coded reason.
func readBounded(path string) ([]byte, platform.MCPSourceStatus, string) {
	info, err := readscope.Stat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, platform.MCPSourceMissing, ""
		}
		slog.Warn("claude settings: could not read", "path", path, "err", err)
		return nil, platform.MCPSourceFailed, graph.Reason(graph.ReasonReadError, err.Error())
	}
	if info.Size() > MaxConfigBytes {
		slog.Warn("claude settings: over size limit, not opened", "path", path, "bytes", info.Size())
		return nil, platform.MCPSourceFailed, graph.Reason(graph.ReasonSizeLimitExceeded,
			fmt.Sprintf("%d bytes > %d (invariant 6)", info.Size(), MaxConfigBytes))
	}
	raw, err := readscope.ReadFile(path)
	if err != nil {
		slog.Warn("claude settings: could not read", "path", path, "err", err)
		return nil, platform.MCPSourceFailed, graph.Reason(graph.ReasonReadError, err.Error())
	}
	return raw, platform.MCPSourceRead, ""
}

// vscodeModeKey is the VS Code setting of the Claude Code extension's
// starting permission mode, read from user settings only
// (https://code.claude.com/docs/en/vs-code: "VS Code reads
// initialPermissionMode from your user settings and ignores workspace
// values").
const vscodeModeKey = "claudeCode.initialPermissionMode"

// vscodeEnvKey is the VS Code setting of the environment variables the
// Claude Code extension starts the session with, a list of {name, value}
// (decision 2026-10-25, cómo trabajan tus agentes, cálculo, T12).
const vscodeEnvKey = "claudeCode.environmentVariables"

// readVSCodeMode reads only claudeCode.initialPermissionMode and
// claudeCode.environmentVariables from VS Code's user settings.json
// (decision 2026-10-24, D7; T12); every other key is discarded, and the
// variables' values are kept as secrets. The file is decoded as JSONC
// (BV-140, CTO-16): VS Code's settings.json normally carries comments and
// trailing commas, so reading it as strict JSON sent the common case to
// coverage as parse_error. nil when the file does not exist.
func readVSCodeMode(path, configDir string) *platform.VSCodeModeSetting {
	raw, status, reason := readBounded(path)
	if status == platform.MCPSourceMissing {
		return nil
	}
	v := &platform.VSCodeModeSetting{Path: path, ConfigDir: configDir, Status: status, Reason: reason}
	if status != platform.MCPSourceRead {
		return v
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(jsonc.Strip(raw), &keys); err != nil {
		v.Status, v.Reason = platform.MCPSourceFailed, graph.Reason(graph.ReasonParseError, err.Error())
		return v
	}
	if m, ok := keys[vscodeModeKey]; ok {
		var mode string
		if json.Unmarshal(m, &mode) == nil {
			v.Mode = mode
		}
	}
	if e, ok := keys[vscodeEnvKey]; ok {
		var vars []struct {
			Name  string `json:"name"`
			Value string `json:"value"`
		}
		conflicts, err := jsonkeys.Decode(e, &vars)
		for _, c := range conflicts {
			v.KeyConflicts = append(v.KeyConflicts, "/"+pointerEscape(vscodeEnvKey)+c)
		}
		if err == nil {
			for _, ev := range vars {
				v.Env = append(v.Env, platform.EnvVar{Key: ev.Name, Value: secrets.NewSecretValue(ev.Value)})
			}
		}
	}
	return v
}
