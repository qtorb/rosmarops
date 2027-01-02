// Package platform defines the abstract interface over OS-specific operations.
// Each supported OS provides an adapter in adapters/<os>/ that implements
// this interface. Scanners depend only on this interface, never on adapters,
// so the scan logic is testable without OS-specific I/O.
package platform

import (
	"context"
	"time"

	"github.com/qtorb/rosmarops/internal/scan/secrets"
)

// VSCodeExtension describes a VS Code extension as discovered at runtime.
// This is the live view; the persisted baseline is state.VSCodeExtension.
type VSCodeExtension struct {
	// ID is the publisher.extensionname identifier, lowercased.
	// Example: "ms-python.python", "eamodio.gitlens".
	ID string

	// Version as reported by extensions.json or the VS Code CLI.
	Version string

	// Enabled is best-effort. When the VS Code CLI is unavailable,
	// all extensions are reported as Enabled=true (conservative: safer
	// to report a disabled extension than to silently miss it).
	Enabled bool

	// InstalledAt is the install date extensions.json records
	// (metadata.installedTimestamp, milliseconds), zero when it has none
	// (decision 2026-10-26, agentes y MCP nuevos, A5).
	InstalledAt time.Time
}

// MCPScan is the result of reading all known MCP client config files.
type MCPScan struct {
	// Servers are the MCP servers read, from every source that was read.
	Servers []MCPServer

	// Sources lists every client config file considered, in discovery order,
	// including missing ones.
	Sources []MCPSource

	// Present lists the agents detected by the existence of their
	// configuration, without reading it (decision 2026-10-27, agentes
	// nuevos, N1): each one is an ai_client, detected and not evaluated.
	Present []AgentPresence
}

// AgentPresence is an agent found on disk by the existence of an entry of
// its configuration; nothing of it is read.
type AgentPresence struct {
	// Platform is the product code ("codex", "antigravity", "hermes",
	// "claude-desktop").
	Platform string

	// ConfigDir is the agent's configuration folder: its ai_client identity.
	ConfigDir string

	// Marker is the file or folder that showed it.
	Marker string
}

// MCPSourceStatus is the outcome of reading one MCP client config file.
type MCPSourceStatus string

const (
	// MCPSourceRead means the file was read and parsed. It may declare no
	// servers at all: the client is still present.
	MCPSourceRead MCPSourceStatus = "read"

	// MCPSourceMissing means the file does not exist.
	MCPSourceMissing MCPSourceStatus = "missing"

	// MCPSourceFailed means the file exists but could not be read or parsed.
	MCPSourceFailed MCPSourceStatus = "failed"
)

// MCPSource is one MCP client config file and what happened when reading it.
type MCPSource struct {
	// Platform is the client label, as in MCPServer.Client.
	Platform string

	// ConfigPath is the absolute path of the config file.
	ConfigPath string

	// ConfigDir is the configuration folder of the client product this file
	// belongs to: the identity of its ai_client node in the v2 graph (one node
	// per product and folder). Claude Code: CLAUDE_CONFIG_DIR, or ~/.claude;
	// Cursor: ~/.cursor; Cline: its settings folder. Set by the adapter.
	ConfigDir string

	// Status is the read outcome.
	Status MCPSourceStatus

	// Reason explains a failed read. Empty unless Status is MCPSourceFailed.
	Reason string

	// LoadsMCP reports whether the client actually loads the MCP servers
	// declared in this file. Set by the adapter when it defines each source;
	// the graph builder relies on it and never guesses from the file name.
	// False for Claude Code's settings.json and settings.local.json: Claude
	// Code loads MCP servers only from ~/.claude.json and <repo>/.mcp.json
	// (https://code.claude.com/docs/en/mcp,
	// https://code.claude.com/docs/en/settings). Such a file is still read
	// for the v1 scanner, but the v2 graph ignores it.
	LoadsMCP bool

	// KeyConflicts are the JSON Pointers of the keys of this file that match
	// a key RosmarOps reads only without regard to case (decision
	// 2026-10-27, blindaje, B5): neither the agent nor RosmarOps reads them,
	// and each one is a config_key_case_conflict finding.
	KeyConflicts []string
}

// MCPServer describes one entry under "mcpServers" in an AI agent's MCP config file.
// This is the live view; the persisted baseline is state.MCPServerBaseline.
type MCPServer struct {
	// Client identifies which agent config file this server was read from.
	// One of: "claude-code", "claude-code-project", "cline", "cursor",
	// "claude-desktop", "antigravity".
	Client string

	// Name is the key under "mcpServers" in the config JSON.
	Name string

	// Command is the binary or bare command name to invoke.
	Command string

	// Args are the positional arguments passed to Command.
	Args []string

	// EnvKeys are the sorted key names from the "env" object.
	// Values are NEVER stored — only key names, to prevent secrets from
	// appearing in state files or reports (invariant §3).
	EnvKeys []string

	// Env holds the "env" entries with their values, sorted by Key. Values are
	// secrets.SecretValue: every print or encoding is redacted, and only the
	// credential fingerprint calls Reveal. Env is never persisted; the v1
	// scanner and baseline use EnvKeys only.
	Env []EnvVar

	// Headers holds the "headers" entries of a remote server (type http,
	// streamable-http, sse or ws), with SecretValue values, sorted by Key. Nil
	// for stdio servers. Never persisted, like Env.
	Headers []EnvVar

	// ConfigPath is the absolute path of the config file this server was read from.
	ConfigPath string

	// Pointer is the JSON Pointer (RFC 6901) of the server entry inside
	// ConfigPath, e.g. "/mcpServers/github" or
	// "/projects/~1home~1me~1repo/mcpServers/github". Empty means
	// "/mcpServers/<Name>".
	Pointer string

	// LoadsMCP is the LoadsMCP of the source this server was read from.
	LoadsMCP bool

	// ConfigDir is the ConfigDir of the source this server was read from.
	ConfigDir string

	// Scope is where the client loads the server: MCPScopeUser,
	// MCPScopeLocal (one project, from ~/.claude.json) or MCPScopeProject
	// (a repository's .mcp.json). Set by the adapter.
	Scope string

	// ScopePath is the project path of a local-scope server or the
	// repository root of a project-scope server, as read. Empty for user scope.
	ScopePath string

	// EnvFile is the resolved path of a Cursor server's envFile: its entries
	// go to the credential files collector, received by the server
	// (decision 2026-10-25, Cursor, K10). Empty otherwise.
	EnvFile string

	// Transport is how the client reaches the server: "stdio", "http", "sse"
	// or "ws" (BV-91, D1). Empty when the adapter could not tell.
	Transport string

	// URL is the remote server's URL as read from the config ("url", or
	// Antigravity's "serverUrl"), in clear, for the graph to parse into a
	// canonical origin and a salted destination_ref (BV-91, D1/D2). Empty for a
	// stdio server. Like Env, it is never persisted; only the origin (scheme,
	// host and non-default port) and a salted hash reach the graph.
	URL string

	// CommandFileDigest is the SHA-256 (lowercase hex) of the local program a
	// stdio server runs — its command when that is a file path, else the first
	// argument that is a file path — when the file exists and is at most 2 MB
	// (BV-91, E3). "unreadable" when the file exists but could not be read or is
	// too big; empty when there is no such file. It feeds destination_ref so an
	// edit to the program is seen as a change of destination.
	CommandFileDigest string
}

// ClaudeSettingsScan is what ListClaudeSettings read: Claude Code's
// permission settings files and the workspace trust recorded in
// ~/.claude.json.
type ClaudeSettingsScan struct {
	// Files reports every settings file considered, read or not.
	Files []ClaudeSettingsFile

	// Trust holds, for every project entry of ~/.claude.json, its path as
	// written there and its hasTrustDialogAccepted value. Empty when the file
	// is missing or could not be read (its read outcome is reported by
	// ListMCPServers).
	Trust []ProjectTrust

	// Managed lists the managed settings sources considered, highest
	// priority first (https://code.claude.com/docs/en/managed-settings#how-claude-code-combines-managed-sources).
	// Empty on platforms where they do not exist.
	Managed []ManagedSource

	// ManagedMCP is managed-mcp.json in the managed settings directory: a
	// managed MCP server file, not a settings source. Status only.
	ManagedMCP *ClaudeSettingsFile

	// LegacyManagedPath is the legacy Windows managed settings path when a
	// file exists there. Claude Code no longer reads it; it is never opened.
	LegacyManagedPath string

	// VSCode is claudeCode.initialPermissionMode from VS Code's user
	// settings; nil when the file does not exist.
	VSCode *VSCodeModeSetting

	// OwnPlugin reports RosmarOps's own Claude Code plugin, recognised by all
	// six conditions of BV-253 §B.2 (CTO-66 §4.2): its SessionStart hook is
	// RosmarOps's session check. Only that recognition leaves the reader.
	OwnPlugin bool
}

// Managed settings source kinds, highest priority first.
const (
	ManagedRemote = "remote" // <config folder>/remote-settings.json, the cache of server-managed settings
	ManagedHKLM   = "hklm"   // HKLM\SOFTWARE\Policies\ClaudeCode, value Settings
	ManagedFiles  = "files"  // managed-settings.json, then managed-settings.d/*.json
	ManagedHKCU   = "hkcu"   // HKCU\SOFTWARE\Policies\ClaudeCode, value Settings (user-writable)
)

// ManagedSource is one managed settings source. Files holds its documents in
// merge order: one for remote, HKLM and HKCU; for ManagedFiles,
// managed-settings.json first, then every managed-settings.d/*.json in
// alphabetical order.
type ManagedSource struct {
	Kind  string
	Files []ClaudeSettingsFile
}

// ClaudeSettingsFile is one Claude Code settings file: user
// (<config folder>/settings.json), project (<repo>/.claude/settings.json) or
// local (<repo>/.claude/settings.local.json).
// RosmarOps's own Claude Code hooks (BV-226 §4).
const (
	OwnHookSessionCheck = "session-check"
	OwnHookStatusline   = "statusline"
)

type ClaudeSettingsFile struct {
	// Scope is MCPScopeUser, MCPScopeProject or MCPScopeLocal: the settings
	// layer, as Claude Code names it (https://code.claude.com/docs/en/settings).
	Scope string

	// ScopePath is the repository root of a project or local file; empty for
	// user.
	ScopePath string

	// ConfigPath is the path of the settings file.
	ConfigPath string

	// ConfigDir is Claude Code's configuration folder (see MCPSource.ConfigDir).
	ConfigDir string

	// Status is the read outcome; Reason explains a failed read.
	Status MCPSourceStatus
	Reason string

	// Permissions holds the permission keys read.
	Permissions ClaudePermissions

	// HomeLocalOnly marks ~/.claude/settings.local.json read while the home
	// folder is not one of the projects (BV-232 §5): Claude Code applies it
	// only to sessions started in the home folder itself, so it is a known
	// configuration file whose rules count in no project.
	HomeLocalOnly bool

	// .mcp.json approvals (https://code.claude.com/docs/en/settings-reference#enabledmcpjsonservers).
	// EnableAllProjectMcpServers is nil when the key is unset.
	EnabledMcpjsonServers      []string
	DisabledMcpjsonServers     []string
	EnableAllProjectMcpServers *bool

	// Env holds the env block, values as SecretValue (redacted on any print
	// or encoding), sorted by Key. Never persisted.
	Env []EnvVar

	// Executables are the JSON Pointers of the commands this file makes
	// Claude Code run: every hooks command, statusLine.command,
	// apiKeyHelper and customHeadersHelper. The command text itself is never
	// kept.
	Executables []string

	// OwnHooks, for a user or managed settings file only (BV-226 §4), are
	// RosmarOps's own Claude Code hooks found in it: OwnHookSessionCheck and
	// OwnHookStatusline, each only when all five conditions of CTO-44 §4d
	// hold. Their pointers are not in Executables.
	OwnHooks []string

	// OwnPluginEnabled, for a user or managed settings file only (BV-253
	// §B.2, condition 1): its enabledPlugins has "rosmarops@rosmarops": true.
	OwnPluginEnabled bool

	// HasStatusLine reports that the file sets a statusLine command, ours or
	// not (BV-226 §5: the report offers RosmarOps's only when there is none).
	HasStatusLine bool

	// HookScripts, for a project settings file only (BV-107), are the
	// commands whose text named a regular file inside the project: the
	// command's JSON Pointer, the file's project-relative path and its size
	// in bytes. Resolved while the command text is in memory; the text itself
	// is never kept (it may hold secrets).
	HookScripts []HookScript

	// Managed-only keys (https://code.claude.com/docs/en/settings-reference).
	AllowManagedPermissionRulesOnly bool
	ManagedSourcesBehavior          string

	// ChannelsEnabled and AllowedChannelPlugins are the managed settings'
	// channel policy (BV-251, CTO-53 §1.2): managed files only; nil when
	// absent.
	ChannelsEnabled       *bool
	AllowedChannelPlugins []string

	// AutoMemoryEnabled and AutoMemoryDirectory are the auto memory keys
	// (code.claude.com/docs/en/memory), read in every scope: nil and empty
	// when absent.
	AutoMemoryEnabled   *bool
	AutoMemoryDirectory string

	// HasPolicyKey reports that the document sets a policy key: any key other
	// than managedSourcesBehavior and wslInheritsWindowsSettings, to a value
	// other than null (managed-settings, "When an admin document counts as
	// present").
	HasPolicyKey bool

	// KeyConflicts are the JSON Pointers of the keys of this file that match
	// a key RosmarOps reads only without regard to case (decision
	// 2026-10-27, blindaje, B5): neither the agent nor RosmarOps reads them,
	// and each one is a config_key_case_conflict finding.
	KeyConflicts []string
}

// HookScript is one project command that runs a file inside the project
// (BV-107): the command's JSON Pointer, the file's project-relative path and
// its size in bytes. The command text is never kept.
type HookScript struct {
	Pointer string
	Path    string
	Size    int64
}

// ClaudePermissions is the subset of a Claude Code settings file that grants
// or restricts what the agent can do
// (https://code.claude.com/docs/en/settings-reference).
type ClaudePermissions struct {
	Allow []string
	Ask   []string
	Deny  []string

	DefaultMode                         string
	DisableBypassPermissionsMode        string
	AdditionalDirectories               []string
	BlockReadsOutsideWorkingDirectories bool

	// DisableAutoMode is read at the root or under permissions; the root wins
	// when both are set. DisableAutoModePointer is the JSON Pointer it was
	// read from ("/disableAutoMode" or "/permissions/disableAutoMode").
	DisableAutoMode        string
	DisableAutoModePointer string

	// Sandbox holds the sandbox keys of this file (BV-232 §1,
	// https://code.claude.com/docs/en/settings-reference#sandbox-settings).
	Sandbox ClaudeSandbox
}

// ClaudeSandbox is the sandbox object of one Claude Code settings file, read at
// rest: whether each boolean key is set and its value, and the two lists the
// engine models. The sandbox runs only on macOS, Linux and WSL2; on native
// Windows Claude Code runs commands unsandboxed (sandboxing).
type ClaudeSandbox struct {
	// Enabled is sandbox.enabled; EnabledSet reports the key is present.
	Enabled, EnabledSet bool
	// FailIfUnavailable is sandbox.failIfUnavailable: without it, a sandbox
	// that cannot start leaves commands unsandboxed.
	FailIfUnavailable, FailIfUnavailableSet bool
	// AllowUnsandboxedCommands is sandbox.allowUnsandboxedCommands (true by
	// default): false closes the unsandboxed retry.
	AllowUnsandboxedCommands, AllowUnsandboxedCommandsSet bool
	// AutoAllowBash is sandbox.autoAllowBashIfSandboxed (true by default):
	// sandboxed commands run without asking (BV-249 §3.1, CTO-59 §1).
	AutoAllowBash, AutoAllowBashSet bool
	// AllowedDomains is sandbox.network.allowedDomains; DenyRead is
	// sandbox.filesystem.denyRead. Both merge across the settings files.
	AllowedDomains []string
	DenyRead       []string
	// AllowRead and AllowWrite are sandbox.filesystem.allowRead and
	// allowWrite (BV-249 §3.1): allowRead re-opens a path under denyRead
	// ("." is the project in a project's settings), allowWrite adds where a
	// sandboxed command writes besides the project.
	AllowRead, AllowWrite []string
	// StrictAllowlist is sandbox.network.strictAllowlist and CredentialFiles
	// sandbox.credentials.files as "<path>:<mode>" (BV-273): read only to
	// recognise the «Sandboxed development» template in use.
	StrictAllowlist, StrictAllowlistSet bool
	CredentialFiles                     []string
}

// InstructionScan lists the instruction files agents load (decision
// 2026-10-23, Q7) that exist on disk. Only their existence is checked: no
// file is opened, so no content is ever read.
type InstructionScan struct {
	Files  []InstructionFile
	Failed []InstructionFailure
}

// InstructionFile is one existing instruction file and the agent that loads
// it, identified as its ai_client is: product and configuration folder.
type InstructionFile struct {
	Product   string // "claude-code", "cursor", "codex", "antigravity", "hermes", "cline" or "github-copilot"
	ConfigDir string
	Path      string

	// Shared marks a file several agents load (AGENTS.md): it is listed once
	// per agent, and each agent gets its own resource.
	Shared bool
}

// SkillScan lists the files of the agent skills on disk (decision
// 2026-10-28, skills y herramientas de agentes, K1): every <skill>/SKILL.md
// as an instruction file and every file under <skill>/scripts/ as an
// executable, one entry per agent that loads the folder, all Shared. Only
// their existence is checked: no skill file is opened (Hermes Agent's
// config.yaml is read for its trusted project roots, BV-99b).
type SkillScan struct {
	Instructions []InstructionFile
	Executables  []InstructionFile
	Failed       []InstructionFailure
}

// InstructionFailure is an instruction file or folder whose existence could
// not be established, or that is over the size limit (invariant 6). Reason is
// "<code>: <detail>" with a coverage reason code.
type InstructionFailure struct {
	Product   string
	ConfigDir string
	Path      string
	Reason    string
}

// CredentialFileScan is what the credential files collector read (decision
// 2026-10-24, D1): every entry that may hold a secret, with its file and
// line. Values are SecretValue: redacted on any print or encoding, never
// persisted.
type CredentialFileScan struct {
	Entries []CredentialEntry

	// Read are the files read.
	Read []string

	// Failed are files that exist but were not read, and repositories over
	// the file-count limit. Reason is "<code>: <detail>".
	Failed []CredentialFailure

	// KeyConflicts are the keys of the JSON credential files read with
	// exact keys (Codex's .credentials.json, Hermes Agent's auth.json) that
	// match a key RosmarOps reads only without regard to case (decision
	// 2026-10-27, blindaje, B5): not read, and each one a
	// config_key_case_conflict finding.
	KeyConflicts []KeyConflict
}

// KeyConflict is one such key: its file and its JSON Pointer.
type KeyConflict struct {
	Path, Pointer string
}

// CredentialEntry is one key and value read from a credential file.
type CredentialEntry struct {
	Path  string
	Line  int
	Key   string
	Value secrets.SecretValue

	// Pointer, for a value read from a JSON file, is its JSON Pointer
	// (RFC 6901); the location is then "<Path>#<Pointer>" instead of
	// "<Path>:<Line>".
	Pointer string

	// Kind, when set, is the credential kind the file's format states for
	// the key (BV-36): the value is a credential of that kind whatever its
	// text. Empty: the value is classified by the secret patterns.
	Kind string
}

// OptBool is a true/false setting as a file writes it: absent (""), true,
// false, or any other value (OptOther), which the reader keeps only as that.
type OptBool string

const (
	OptAbsent OptBool = ""
	OptTrue   OptBool = "true"
	OptFalse  OptBool = "false"
	OptOther  OptBool = "other"
)

// CredentialFailure is a credential source not read.
type CredentialFailure struct {
	Path   string
	Reason string
}

// VSCodeModeSetting is the claudeCode.initialPermissionMode key of VS Code's
// user settings.json (decision 2026-10-24, D7). Mode is empty when the key
// is not set; Status and Reason are the read outcome of the file. Env is
// its claudeCode.environmentVariables, values kept as secrets (decision
// 2026-10-25, cómo trabajan tus agentes, cálculo, T12).
type VSCodeModeSetting struct {
	Path      string
	ConfigDir string // Claude Code's configuration folder (its client)
	Mode      string
	Env       []EnvVar
	Status    MCPSourceStatus
	Reason    string

	// KeyConflicts are the JSON Pointers of the keys of this file that match
	// a key RosmarOps reads only without regard to case (decision
	// 2026-10-27, blindaje, B5): neither the agent nor RosmarOps reads them,
	// and each one is a config_key_case_conflict finding.
	KeyConflicts []string
}

// ProjectTrust is the workspace trust Claude Code recorded for one project
// entry of ~/.claude.json.
type ProjectTrust struct {
	Path     string
	Accepted bool
}

// MCP server scopes (https://code.claude.com/docs/en/mcp). The same names
// are the Claude Code settings layers user, project and local; managed
// settings are the layer MCPScopeManaged.
const (
	MCPScopeManaged = "managed"
	MCPScopeUser    = "user"
	MCPScopeLocal   = "local"
	MCPScopeProject = "project"
)

// EnvVar is one entry of an MCP server's "env" object.
type EnvVar struct {
	Key   string
	Value secrets.SecretValue
}

// ShellProfile describes one PowerShell $PROFILE scope with its content hash.
// Scopes that have no profile file on disk have an empty SHA256 — this is not
// an error; it means the user has not created a profile for that scope.
type ShellProfile struct {
	// Scope is the PowerShell profile scope name.
	// One of: "CurrentUserCurrentHost", "CurrentUserAllHosts",
	//         "AllUsersCurrentHost", "AllUsersAllHosts".
	Scope string

	// Path is the absolute path to the profile file for this scope.
	// The file may not exist on disk.
	Path string

	// SHA256 is the lowercase hex SHA-256 of the file content.
	// Empty string ("") means the file does not exist.
	SHA256 string
}

// ScheduledTask describes one Windows Task Scheduler entry.
type ScheduledTask struct {
	// Name is the task name as displayed in Task Scheduler (not the full path).
	// Example: "GoogleUpdateTaskMachineCore"
	Name string

	// Path is the task folder path, including trailing backslash.
	// Example: "\Google\Update\"
	Path string

	// SHA256 is the lowercase hex SHA-256 of the canonical task definition:
	// SHA-256( name + "\x00" + path + "\x00" + triggerTypes + "\x00" + actions ).
	SHA256 string

	// HasLogonTrigger is true if any of the task's triggers fires at user logon
	// (MSFT_TaskLogonTrigger). These are the highest-risk persistence triggers.
	HasLogonTrigger bool

	// Date is the task registration date (UTC). Zero value means unknown.
	Date time.Time

	// RosmarOps is the detail of a task with an action whose executable is
	// named rosmarops.exe (decision 2026-10-26, integridad y revisión
	// semanal, J5); nil for any other task.
	RosmarOps *RosmarOpsTask
}

// RosmarOpsTask is what is read of a task that runs rosmarops.exe (J5): its
// number of actions; of its first rosmarops.exe action, the executable as
// registered and normalized (environment variables expanded, without
// quotes), the arguments and the working directory; its principal; and its
// triggers.
type RosmarOpsTask struct {
	Actions          int
	Execute          string // as registered
	ExecuteExpanded  string // variables expanded, quotes removed
	Arguments        string
	WorkingDirectory string
	UserID           string
	// GroupID is the principal's group when the task runs for every member of
	// a group (e.g. "S-1-5-32-545" or "Users") rather than for one user; empty
	// for a user principal. A company deployment registers the weekly review
	// this way for everyone on the computer.
	GroupID   string
	LogonType string // e.g. "Interactive"
	RunLevel  string // "Limited" or "Highest"
	// ExecutionTimeLimit is the task's settings time limit as registered, an
	// ISO-8601 duration (e.g. "PT25M", "PT1H"); "PT0S" or empty means no limit
	// (BV-212). Used to spot an own weekly task whose limit is shorter than the
	// review can need.
	ExecutionTimeLimit string
	Triggers           []TaskTrigger
}

// TaskTrigger is one trigger: its CIM class (MSFT_TaskWeeklyTrigger, …),
// DaysOfWeek (Sunday = 1 … Saturday = 64, weekly triggers) and
// StartBoundary as registered (its time of day is the run's time).
type TaskTrigger struct {
	Class      string
	DaysOfWeek int
	Start      string
}

// DefenderExclusion describes one Windows Defender exclusion entry.
type DefenderExclusion struct {
	// Kind is one of "path", "process", or "extension".
	Kind string

	// Value is the excluded path, executable name, or file extension.
	Value string
}

// Platform abstracts OS-specific read operations that RosmarOps requires.
// Methods are added milestone by milestone; stub adapters return nil, nil
// for unimplemented methods (no-op, not an error).
type Platform interface {
	// ListVSCodeExtensions returns all installed VS Code extensions,
	// both enabled and disabled. Returns nil, nil if VS Code is not
	// installed or the extensions directory does not exist.
	ListVSCodeExtensions(ctx context.Context) ([]VSCodeExtension, error)

	// ListMCPServers reads MCP server entries from all known AI agent config
	// files on this machine. repoRoots is used to locate per-project Claude
	// Code files: <repo>/.mcp.json, which Claude Code loads MCP servers from,
	// and .claude/settings.json and .claude/settings.local.json, which it does
	// not (https://code.claude.com/docs/en/mcp) — those are read for the v1
	// scanner only and carry LoadsMCP false.
	// The result also reports every config file considered and whether it was
	// read, missing or failed. If no agent config files exist, Servers is empty
	// and every source is reported as missing.
	ListMCPServers(ctx context.Context, repoRoots []string) (MCPScan, error)

	// ListClaudeSettings reads Claude Code's permission settings: the user
	// settings file in its configuration folder and, for every repo root,
	// .claude/settings.json and .claude/settings.local.json, plus the
	// workspace trust of each project entry of ~/.claude.json. Every file
	// considered is reported with its read outcome.
	ListClaudeSettings(ctx context.Context, repoRoots []string) (ClaudeSettingsScan, error)

	// ListAgentInstructions reports the instruction files Claude Code and
	// Cursor load, in their configuration folders and in every repo root,
	// that exist. Existence only: no file is opened.
	ListAgentInstructions(ctx context.Context, repoRoots []string) (InstructionScan, error)

	// ListSkills reports the agent skills (SKILL.md and scripts/) in the
	// user's and each repository's skills folders (decision 2026-10-28, K1).
	ListSkills(ctx context.Context, repoRoots []string) (SkillScan, error)

	// ListCursor reads Cursor's permission, sandbox, CLI and hooks files
	// (decision 2026-10-25, Cursor, K10). Every file considered is reported
	// with its read outcome.
	ListCursor(ctx context.Context, repoRoots []string) (CursorScan, error)

	// ListGrokBot reads Grok Bot at rest (BV-248, CTO-57): the existence of
	// its app folder, and only ~/.grokbot/settings.json's local tool
	// permission keys and each account's Auto-review on/off.
	ListGrokBot(ctx context.Context) (GrokBotScan, error)

	// ListAlwaysOn reads, at rest, what can wake an agent without the person
	// and the memory it writes (BV-251, CTO-62 §1, §4): Claude Code's channel
	// folders and their access.json counts, its scheduled tasks; Cline's
	// connector state files and its schedules folder; Hermes Agent's cron
	// jobs.json fields; and the memory folders' metadata, never their content.
	// Hermes Agent's gateway and approvers come with ListHermes.
	// claude is what ListClaudeSettings read: the auto memory keys of every
	// scope say where Claude Code's memory is and whether it is on.
	ListAlwaysOn(ctx context.Context, repoRoots []string, claude ClaudeSettingsScan) (AlwaysOnScan, error)

	// ListHermes reads Hermes Agent's config.yaml and every profile's
	// (decision 2026-10-27, agentes nuevos, N2a): its approval mode, its
	// protected instruction files and its MCP servers.
	ListHermes(ctx context.Context) (HermesScan, error)

	// ListPaperclip reads the Paperclip orchestrator at rest (CTO-75): every
	// instance's config.json, its cli/install.json, a Paperclip service unit,
	// the paperclipai versions in npm's cache, and the .paperclip.yaml
	// manifests at the root of repoRoots. Its database, data, secrets, .env,
	// run logs and MCP configs are never opened: of those, only whether they
	// exist, their permissions and their owner.
	ListPaperclip(ctx context.Context, repoRoots []string) (PaperclipScan, error)

	// ListOrchestrators reads, at rest, the orchestrators of CTO-76 (Paseo,
	// Claude Squad, Orca) and the headers of Claude Code's subagents in the
	// user's folder and in repoRoots (BV-268). Paseo's key files, Orca's
	// database and the files of ~/.orca are never opened; a subagent's body
	// is never read.
	ListOrchestrators(ctx context.Context, repoRoots []string) (OrchestratorScan, error)

	// ListClaudeDesktop reads what bears on Claude Desktop's score (BV-277):
	// the names of its desktop extensions and its managed policy. Its MCP
	// servers come from ListMCPServers; its databases and the extension
	// settings files are never opened.
	ListClaudeDesktop(ctx context.Context) (ClaudeDesktopScan, error)

	// ListOpenCode reads OpenCode and Kilo Code at rest (BV-276): their
	// user, project and managed configuration files (permission and mcp),
	// and Kilo Code's legacy MCP files. Their session database and
	// credential files are never opened.
	ListOpenCode(ctx context.Context, repoRoots []string) ([]OpenCodeScan, error)

	// ListMuse reads Meta's Muse Code at rest: its settings.json (profile,
	// web tools, MCP servers, whether hooks exist) and, per repository, the
	// existence of .muse/hooks.json and .mcp.json. Its sessions, its memory
	// and the Keychain are never opened. On Windows it only detects it.
	ListMuse(ctx context.Context, repoRoots []string) (MuseScan, error)

	// ListStrix reads Strix at rest: whether ~/.strix/bin/strix exists, the
	// env block of ~/.strix/cli-config.json (which credential keys it holds,
	// STRIX_ACTION_APPROVALS and STRIX_TELEMETRY), and whether its account
	// files hold a credential. No key value is kept; mcp-servers.json and
	// strix_runs/ are never opened.
	ListStrix(ctx context.Context) (StrixScan, error)

	// ListShannon reads Shannon at rest on macOS and Linux: the section and
	// key names of ~/.shannon/config.toml, never a value. Nothing on Windows.
	ListShannon(ctx context.Context) (ShannonScan, error)

	// ListArtex finds the clones of ARTEX among the repositories the review
	// found: go.mod's module line at each root, and of a clone's .env which
	// credential keys have a value, ARTEX_SANDBOX, ARTEX_UNTRUSTED_BOUNDARY,
	// the class of ARTEX_BIND_ADDR and whether extra folders are set. No
	// other file of a clone is opened.
	ListArtex(ctx context.Context, repoRoots []string) (ArtexScan, error)

	// ListCodex reads OpenAI Codex's TOML config layers (BV-140, CTO-16 §2):
	// the user config, the profiles, each repository's .codex/config.toml (in
	// force only when the user config trusts it) and the system requirements.
	ListCodex(ctx context.Context, repoRoots []string) (CodexScan, error)

	// ListGrok reads xAI Grok Build's TOML config layers (BV-140, CTO-16 Grok
	// §2): the user config, each repository's .grok/config.toml (in force only
	// when the folder is trusted), the managed config and the requirements,
	// plus trusted_folders.toml.
	ListGrok(ctx context.Context, repoRoots []string) (GrokScan, error)

	// ListCopilot reads GitHub Copilot's VS Code configuration (BV-140, CTO-16
	// Copilot §2): the user and profile settings.json, each repository's
	// .vscode/settings.json, the Software\Policies\Microsoft\VSCode registry
	// policy layer, the MCP files and the Copilot CLI credentials.
	ListCopilot(ctx context.Context, repoRoots []string) (CopilotScan, error)

	// ListAntigravity reads Google Antigravity's CLI configuration (BV-140,
	// CTO-16 Antigravity §4): ~/.gemini/antigravity-cli/settings.json, the
	// hooks, and the credential files by fingerprint. Its MCP servers come
	// through ListMCPServers (client antigravity-cli).
	ListAntigravity(ctx context.Context, repoRoots []string) (AntigravityScan, error)

	// ListGemini reads Google Gemini CLI's configuration (BV-193, CTO-22
	// Gemini §2): the system-defaults, user, project and system settings.json
	// layers, ~/.gemini/trustedFolders.json, and the per-layer mcpServers. Its
	// credentials by fingerprint come through credfiles.
	ListGemini(ctx context.Context, repoRoots []string) (GeminiScan, error)

	// ListCline reads the Cline VS Code extension's configuration (BV-193,
	// CTO-22 Cline §2): ~/.cline/data/globalState.json (the auto-approval
	// actions, the migration marker and hooksEnabled), the installed version,
	// and the repository hook files. Its MCP servers come through ListMCPServers
	// (client cline) and its credentials through credfiles.
	ListCline(ctx context.Context, repoRoots []string) (ClineScan, error)

	// ListShellProfiles returns SHA-256 hashes for all four PowerShell $PROFILE
	// scopes. Scopes without a profile file on disk have an empty SHA256.
	// Returns nil, nil if PowerShell is not available.
	ListShellProfiles(ctx context.Context) ([]ShellProfile, error)

	// ListScheduledTasks returns all Windows Task Scheduler tasks.
	// The caller filters by registration date; this method returns the full set.
	// Returns nil, nil if PowerShell / Task Scheduler is not available.
	ListScheduledTasks(ctx context.Context) ([]ScheduledTask, error)

	// ListDefenderExclusions returns the current Windows Defender exclusions
	// (path, process, extension) as reported by Get-MpPreference.
	// Returns nil, nil if Defender or PowerShell is not available.
	ListDefenderExclusions(ctx context.Context) ([]DefenderExclusion, error)

	// PythonSitePackages returns the site-packages directories to inspect for
	// installed Python packages (BV-100, F0a): the interpreters' and user site,
	// the Microsoft Store Python, pipx, uv tools, conda, and each repository's
	// .venv and venv. The collector lists these one level deep; it does not
	// recurse, so the forced exclusions are untouched. Non-existent paths may be
	// returned and are skipped by the collector. The layout is Windows-specific;
	// on systems where it does not apply (macOS) this returns ErrNotApplicable,
	// which is only logged — not a failure and not a coverage gap.
	PythonSitePackages(repoRoots []string) ([]string, error)
}

// CursorScan is what the Cursor collector read (decision 2026-10-25,
// Cursor, K10): Cursor's permission, sandbox, CLI and hooks files in its
// configuration folder, in every repo root and the enterprise hooks file.
// Its MCP files are read with the MCP sources.
type CursorScan struct {
	// ConfigDir is ~/.cursor; Exists reports that the folder exists: the
	// Cursor ai_client exists then (annex 2 point 6).
	ConfigDir string
	Exists    bool

	// Files are every file considered, with its read outcome.
	Files []CursorFile

	// WorkspaceTrusted are the repo roots with .cursor/.workspace-trusted:
	// only recorded, with no effect on the inference (K10).
	WorkspaceTrusted []string

	// TeamHooks are the files in ~/.cursor/managed/team_<id>/hooks/, the
	// hooks Cursor's desktop app syncs from a team's dashboard
	// (https://cursor.com/docs/hooks, read 22-11-2026). Only listed: their
	// content is never opened.
	TeamHooks []string

	// Declared are the person's answers about Cursor's settings that are not
	// readable at rest (BV-248, CTO-56 §1.2), question → option code, from
	// state.json; nil when none. Not read from disk by the reader: the run
	// sets them.
	Declared map[string]string
}

// Cursor file kinds.
const (
	CursorPermissions = "permissions"
	CursorSandbox     = "sandbox"
	CursorCLI         = "cli"
	CursorHooks       = "hooks"
)

// Cursor file scopes: the user's folder, a repository, or the enterprise
// hooks file.
const (
	CursorScopeUser       = "user"
	CursorScopeProject    = "project"
	CursorScopeEnterprise = "enterprise"
)

// CursorFile is one Cursor file and what it says. Only the keys RosmarOps
// uses are kept; autoRun is prose and is not kept (K10).
type CursorFile struct {
	Path   string
	Kind   string
	Scope  string
	Root   string // the repo root of a project file
	Status MCPSourceStatus
	Reason string

	// permissions.json (https://cursor.com/docs/reference/permissions.md):
	// a key present replaces the IDE's list; present and empty is an empty
	// list.
	TerminalAllowlist    []string
	HasTerminalAllowlist bool
	MCPAllowlist         []string
	HasMCPAllowlist      bool
	// ApprovalMode is permissions.json's approvalMode when it is allowlist,
	// unrestricted or manual (CTO-56 §1.1); "" otherwise.
	ApprovalMode string

	// sandbox.json (https://cursor.com/docs/reference/sandbox.md).
	SandboxType              string
	ReadBoundary             string
	AdditionalReadwritePaths []string

	// NetworkDefault is sandbox.json's networkPolicy.default when it is
	// "allow" or "deny"; "" otherwise (https://cursor.com/docs/reference/sandbox.md,
	// read 22-11-2026: default "deny").
	NetworkDefault string

	// cli-config.json and cli.json
	// (https://cursor.com/docs/cli/reference/permissions.md).
	CLIAllow []string
	CLIDeny  []string

	// cli-config.json only, the user's file: the CLI's own settings
	// (https://cursor.com/docs/cli/reference/configuration.md, read
	// 22-11-2026; «Only permissions can be configured at the project level»).
	// CLIApprovalMode is approvalMode when it is allowlist, auto-review or
	// unrestricted; CLISandboxMode is sandbox.mode when it is enabled or
	// disabled (the values of --sandbox,
	// https://cursor.com/docs/cli/reference/parameters.md); "" otherwise.
	// CLINetworkAccess is sandbox.networkAccess as written: its values are
	// not documented, so it is recorded and never scored.
	CLIApprovalMode  string
	CLISandboxMode   string
	CLINetworkAccess string

	// KeyConflicts are the JSON Pointers of the keys of this file that match
	// a key RosmarOps reads only without regard to case (decision
	// 2026-10-27, blindaje, B5): neither the agent nor RosmarOps reads them,
	// and each one is a config_key_case_conflict finding.
	KeyConflicts []string
}

// PaperclipScan is what ListPaperclip read (CTO-75 §1). Sources are the
// files read or failed, for coverage. Base is the Paperclip home
// (PAPERCLIP_HOME or ~/.paperclip); empty when there is none.
type PaperclipScan struct {
	Base      string
	Instances []PaperclipInstance
	// Installed is cli/install.json's version, when Paperclip was installed
	// with its installer; InstallPath is that file.
	Installed   string
	InstallPath string
	// NPMCache are the paperclipai versions found in npm's cache (npx), each
	// with its package.json: versions found, not necessarily installed.
	NPMCache []PaperclipPackage
	// Service is a Paperclip systemd or launchd unit, when there is one.
	Service   *PaperclipService
	Manifests []PaperclipManifest
	Sources   []MCPSource
}

// PaperclipInstance is one instances/<id>/ folder.
type PaperclipInstance struct {
	ID, Dir, ConfigPath string
	ConfigStatus        MCPSourceStatus
	Reason              string
	// From config.json; empty when the key is absent (the product default
	// applies). SignUpDisabled and Telemetry are nil when absent.
	DeploymentMode, Exposure, Bind, Host, DatabaseMode string
	Port                                               int
	SignUpDisabled                                     *bool
	Telemetry                                          *bool
	// Whether llm.apiKey and database.connectionString hold a value. Only
	// that: the value is never kept, logged or hashed.
	LLMAPIKeySet, ConnectionStringSet bool
	// Files are the instance's protected files and folders, from their
	// metadata only (never opened).
	Files []PaperclipFile
}

// Roles of a PaperclipFile.
const (
	PaperclipMasterKey = "master_key" // secrets/master.key
	PaperclipEnv       = "env"        // .env (the agent JWT secret)
	PaperclipDB        = "db"         // db/ (its embedded Postgres)
	PaperclipData      = "data"       // data/ (backups)
	PaperclipRunLogs   = "run_logs"   // data/run-logs/
	PaperclipConfig    = "config"     // config.json, for its owner and mode
)

// PaperclipFile is a protected file or folder of an instance, seen with
// lstat: whether it exists, its permission bits and its owner.
type PaperclipFile struct {
	Role, Path string
	Exists     bool
	// Mode is the permission bits in octal ("0600"), empty where the system
	// has no Unix permissions; Owner is current_user, other_user or unknown.
	Mode, Owner string
}

// PaperclipPackage is a paperclipai package.json found in npm's cache.
type PaperclipPackage struct {
	Version, Path string
}

// PaperclipService is a Paperclip service unit and the PAPERCLIP_* variables
// it sets that change what config.json says (names from CTO-75 §1).
type PaperclipService struct {
	Path string
	Env  map[string]string
}

// PaperclipManifest is a .paperclip.yaml (schema paperclip/v1) at a
// repository's root: how many of its agents run an arbitrary command (type
// process, or no type, which Paperclip imports as process).
type PaperclipManifest struct {
	Path, Repo    string
	ProcessAgents int
	UntypedAgents int
}

// HermesScan is what ListHermes read (N2a, BV-97). Hermes stays detected and
// not evaluated: its MCP servers reach the graph as every agent's do; its
// approvals are read and logged, not in the graph yet (N2b).
type HermesScan struct {
	// Configs are <HERMES_HOME>\config.yaml and every
	// <HERMES_HOME>\profiles\<name>\config.yaml that exists.
	Configs []HermesConfig

	// Sources are the same files as MCP sources (Platform "hermes",
	// LoadsMCP true): a file that exists and was not read is a failed
	// source, so the run is at least yellow (blindaje, B6).
	Sources []MCPSource

	// Servers are the mcp_servers of the files read, as MCPServer (Client
	// "hermes").
	Servers []MCPServer
}

// HermesConfig is one config.yaml and its security keys.
type HermesConfig struct {
	Path      string
	ConfigDir string // the Hermes folder (or the profile's) it belongs to
	Status    MCPSourceStatus
	Reason    string

	// ApprovalMode is approvals.mode as Hermes reads it: "smart" (also when
	// absent — the default, NousResearch hermes config_defaults.py @ 8acb7f6),
	// "manual" (also true or an unknown string) or "off" (also the YAML 1.1
	// boolean false, «mode: off»). Empty when the file was not read.
	ApprovalMode string

	// ProtectedInstructionFiles is security.protected_instruction_files;
	// nil when absent or not a boolean.
	ProtectedInstructionFiles *bool

	// DisabledToolsets is agent.disabled_toolsets: the toolsets Hermes
	// removes after enabling the rest, such as "web" (web_search and
	// web_extract) or "browser" (NousResearch/hermes-agent v2026.9.24,
	// hermes_cli/config_defaults.py:259, toolsets.py:79 and :115-119,
	// model_tools.py:213-217). Empty by default.
	DisabledToolsets []string

	// TerminalBackend is terminal.backend lowercased (BV-111): "local" when
	// absent; "docker", "ssh", "modal", "daytona" or "vercel_sandbox" for an
	// isolated backend; any other value is an unrecognized plugin, treated as
	// local with a note. Empty when the file was not read.
	TerminalBackend string

	// BV-251 (CTO-53 §1.1, §3): gateway.platforms.<name>.enabled, by
	// platform name, sorted; only the name and enabled are read, never a
	// token, a key or a channel. GatewayUnread: the gateway section is
	// outside the YAML subset, so what it turns on is not known.
	GatewayPlatforms []HermesPlatform
	GatewayUnread    bool
	// Approvers is approvals.approvers: Set when present (absent is
	// Hermes's default ["*"], any admitted member); Anyone when it holds
	// "*"; Count the entries (never who).
	ApproversSet, ApproversAnyone bool
	ApproversCount                int
}

// HermesPlatform is one gateway.platforms entry: its name and whether
// config.yaml enables it (EnabledSet: the key is present).
type HermesPlatform struct {
	Name                string
	Enabled, EnabledSet bool
}

// CodexScan is what ListCodex read of OpenAI Codex's TOML config layers
// (BV-140, CTO-16 §2). Like CursorScan for Cursor, it only reports what each
// layer says; the graph builder and the overview cells resolve the posture.
type CodexScan struct {
	// ConfigDir is CODEX_HOME (or <home>/.codex); Exists reports the folder
	// exists, so the Codex ai_client exists (CTO-16 §1, as detection does).
	ConfigDir string
	Exists    bool

	// Layers are the config layers considered, each with its read outcome.
	Layers []CodexLayer
}

// Codex config layer kinds, in CTO-16 §2 precedence order after the CLI flags
// (which leave no trace at rest).
const (
	CodexLayerProject      = "project"      // <repo>/.codex/config.toml, only in force when trusted
	CodexLayerProfile      = "profile"      // CODEX_HOME/<name>.config.toml
	CodexLayerUser         = "user"         // CODEX_HOME/config.toml
	CodexLayerRequirements = "requirements" // %ProgramData%\OpenAI\Codex\requirements.toml or the HKLM RequirementsPath
)

// CodexLayer is one Codex config layer and the subset of keys RosmarOps reads
// from it (CTO-16 §4, §6). Only keys that bear on the posture are kept; a Has*
// flag or a pointer tells absent from a zero value.
type CodexLayer struct {
	Kind   string
	Path   string
	Root   string // the repo root, for a project layer
	Status MCPSourceStatus
	Reason string

	// Analytics is [analytics].enabled as this layer writes it: whether
	// Codex sends usage statistics to OpenAI.
	Analytics OptBool

	// Trusted is whether the user config trusts this project root
	// ([projects."<root>"].trust_level = "trusted"); only for a project layer.
	// A project layer that is not trusted is read but not in force: its .codex
	// settings, hooks and rules do not load (CTO-16 §2).
	Trusted bool

	// TrustLevel is the raw [projects."<root>"].trust_level value: "trusted",
	// "untrusted", or "" when there is no entry. The asymmetry of CTO-16 §5:
	// with no entry the project's AGENTS.md still loads, but an explicit
	// "untrusted" stops it and makes commands ask (CTO-16 §4).
	TrustLevel string

	ApprovalPolicy     string // on-request | never | on-failure (alias); "" for a granular table or absent
	HasApprovalPolicy  bool
	ApprovalsReviewer  string // user | auto_review
	SandboxMode        string // read-only | workspace-write | danger-full-access
	DefaultPermissions string // :read-only | :workspace | :danger-full-access
	NetworkAccess      *bool  // [sandbox_workspace_write].network_access
	// WebSearch is web_search: disabled | cached (the default) | indexed |
	// live; "" absent (openai/codex rust-v0.174.0,
	// codex-rs/config/src/config_toml.rs:494-495,
	// codex-rs/protocol/src/config_types.rs:383-393).
	WebSearch string

	// ModelProvider is model_provider as written, lowercased; "" absent.
	// OpenAIBaseURLSet is set when the layer has openai_base_url, and
	// OpenAIBaseURLCustom when it points somewhere other than OpenAI's own API. ProviderBaseURL lists the model_providers ids that
	// set a base_url. The URLs are compared while reading and never kept: only
	// where the model is, not its address, reaches the report (openai/codex
	// 4e8df8d, codex-rs/config/src/config_toml.rs model_provider,
	// model_providers, openai_base_url).
	ModelProvider       string
	OpenAIBaseURLSet    bool
	OpenAIBaseURLCustom bool
	ProviderBaseURL     map[string]bool

	WindowsSandbox    string // [windows].sandbox: mxc | elevated | unelevated; "" absent
	HasWindowsSandbox bool

	// Projects is the user layer's [projects] trust map: repo path →
	// trust_level, used to gate the project layers.
	Projects map[string]string

	// IgnoreDefaultExcludes is shell_environment_policy.ignore_default_excludes
	// (reads_env, CTO-16 §3); nil when absent.
	IgnoreDefaultExcludes *bool

	// HasRulesFiles reports a .codex/rules/*.rules file beside this layer
	// (exec_rules_not_evaluated, CTO-16 §4).
	HasRulesFiles bool

	// MCP are the [mcp_servers] of this layer, with their secret env and
	// headers (CTO-16 §3, credentials by fingerprint only).
	MCP []CodexMCPServer

	// BearerTokens are model_providers.<id>.experimental_bearer_token values
	// (CTO-16 §3), secret, by fingerprint only.
	BearerTokens []EnvVar

	// ComputerUse is the [computer_use] section of this layer (BV-193, CTO-22
	// Computer Use); nil when absent. Legacy is set when it came from the old
	// $CODEX_HOME/computer-use/config.toml.
	ComputerUse *CodexComputerUse

	// CUFeatureDisabled (requirements: [features] computer_use=false or
	// allow_browser_and_computer_use=false) and CUPersistentApprovalDisabled
	// (requirements: allow_persistent_approval=false) are the admin requirement
	// toggles that turn Computer Use off or forbid "Always allow" (BV-193,
	// CTO-22 Computer Use §2). Only meaningful on the requirements layer.
	CUFeatureDisabled            bool
	CUPersistentApprovalDisabled bool
}

// CodexComputerUse is Codex/ChatGPT desktop's Computer Use configuration
// (BV-193, CTO-22 Computer Use): the apps allowed to be operated without asking.
type CodexComputerUse struct {
	// DefaultAppAccess is [computer_use].default_app_access ("allow" | "deny" | "").
	DefaultAppAccess string
	// Allowed are the app ids set to "allow": windows.aumids and macos.bundle_ids
	// keys, windows.exes binary_names, and the documented always_allowed_app_ids.
	Allowed []string
	// Legacy marks the old $CODEX_HOME/computer-use/config.toml source.
	Legacy bool
}

// CodexMCPServer is one [mcp_servers.<id>] of a Codex config layer.
type CodexMCPServer struct {
	ID      string
	Command string
	Args    []string
	// URL is a streamable HTTP server's url, in clear, never persisted: like
	// MCPServer.URL, only its origin and a salted hash reach the graph.
	URL        string
	EnvKeys    []string // names only
	Env        []EnvVar // values wrapped as SecretValue
	HeaderKeys []string // http_headers names only
	Headers    []EnvVar // http_headers values wrapped as SecretValue
	// Disabled is enabled = false in [mcp_servers.<id>]: Codex does not
	// start the server (BV-274).
	Disabled bool
}

// GrokScan is what ListGrok read of xAI Grok Build's config (BV-140, CTO-16
// Grok §2). Like CodexScan, it only reports what each layer says; the graph
// builder and the overview cells resolve the posture, including Grok's
// inheritance of Claude Code and Cursor configuration.
type GrokScan struct {
	// ConfigDir is GROK_HOME (or <home>/.grok); Exists reports the folder
	// exists with a config.toml or auth.json (CTO-16 Grok §6 detection signal).
	ConfigDir string
	Exists    bool

	// FolderTrustOff reports the folder-trust control is disabled (a §2
	// exception: GROK_FOLDER_TRUST=0, [folder_trust] enabled = false, or the
	// binary has no GROK_VERSION). When off, project layers load without a
	// trusted_folders entry.
	FolderTrustOff bool

	// Trusted are the repo roots the user trusts (trusted_folders.toml
	// [folders."<root>"].trusted = true), canonical.
	Trusted []string

	// Layers are the config layers considered, each with its read outcome,
	// lowest precedence first (docs.x.ai/build/enterprise, read 22-11-2026):
	// /etc/grok/managed_config.toml, GROK_HOME/managed_config.toml,
	// GROK_HOME/config.toml, GROK_HOME/requirements.toml,
	// /etc/grok/requirements.toml; then each repository's .grok/config.toml.
	// The /etc/grok files exist only on macOS and Linux.
	Layers []GrokLayer

	// Hooks are Grok Build's own hook files (docs.x.ai/build/features/hooks,
	// read 22-11-2026): GROK_HOME/hooks/*.json and each repository's
	// .grok/hooks/*.json. A project's hooks run only in a trusted folder.
	Hooks []GrokHookFile

	// Sandboxes are the sandbox.toml files (GROK_HOME/sandbox.toml and each
	// repository's .grok/sandbox.toml) with the profiles they define
	// (docs.x.ai/build/features/sandbox, read 22-11-2026).
	Sandboxes []GrokSandboxFile
}

// GrokHookFile is one Grok Build hooks file: only its path, scope and read
// outcome; its commands are never run or followed.
type GrokHookFile struct {
	Path    string
	Root    string // the repository, for a project file
	Status  MCPSourceStatus
	Reason  string
	Trusted bool // a project file's folder is trusted (always true for the user's)
}

// GrokSandboxFile is one sandbox.toml and its [profiles.<name>] tables.
type GrokSandboxFile struct {
	Path     string
	Root     string // the repository, for a project file
	Status   MCPSourceStatus
	Reason   string
	Profiles map[string]GrokSandboxProfile
}

// GrokSandboxProfile is one custom sandbox profile: the built-in profile it
// extends ("workspace" when absent), restrict_network when set, and its
// extra read-write and denied paths as written.
type GrokSandboxProfile struct {
	Extends         string
	RestrictNetwork *bool
	ReadWrite       []string
	Deny            []string
}

// Grok config layer kinds (CTO-16 Grok §2 precedence order, after the CLI
// flags which leave no trace at rest).
const (
	GrokLayerProject      = "project"      // <repo>/.grok/config.toml, only [mcp_servers]/[plugins]/[permission]/[mcp]
	GrokLayerUser         = "user"         // GROK_HOME/config.toml
	GrokLayerManaged      = "managed"      // GROK_HOME/ or /etc/grok/managed_config.toml
	GrokLayerRequirements = "requirements" // GROK_HOME/ or /etc/grok/requirements.toml
)

// GrokLayer is one Grok config layer and the subset of keys RosmarOps reads
// from it (CTO-16 Grok §2–§4). Only keys that bear on the posture are kept.
type GrokLayer struct {
	Kind   string
	Path   string
	Root   string // the repo root, for a project layer
	Status MCPSourceStatus
	Reason string

	// System reports a layer of /etc/grok (macOS and Linux), owned by the
	// system: only there does [ui] disable_bypass_permissions_mode count
	// (docs.x.ai/build/enterprise, read 22-11-2026).
	System bool

	// Trusted is whether the user trusts this project root (set by the reader
	// from trusted_folders.toml and the §2 exceptions); only for a project
	// layer. A project layer that is not trusted is read but not in force.
	Trusted bool

	// PermissionMode is [ui] permission_mode (default | ask | acceptEdits |
	// auto | dontAsk | bypassPermissions | always-approve); "" absent. Yolo is
	// [ui] yolo = true, equivalent to always-approve. Both only from the user
	// and managed layers (the project layer does not set [ui]).
	PermissionMode    string
	HasPermissionMode bool
	Yolo              bool

	// SandboxProfile is [sandbox] profile (off, workspace, devbox, read-only,
	// strict, or a custom name), from the user and managed layers only; ""
	// absent (BV-232 §1, docs.x.ai/build/features/sandbox).
	SandboxProfile string

	// Rules is [permission] rules, the verbose form (BV-237,
	// docs.x.ai/build/settings/reference): { action, tool, pattern? }, with
	// action allow | deny | ask and tool any | bash | edit | read | grep | mcp
	// | webfetch | websearch. Evaluated deny > ask > allow, like the compact
	// lists.
	Rules []GrokRule

	// Allow, Deny, Ask are the [permission] rules of this layer (merged across
	// layers by the graph; deny > ask > allow). A "*" is the wildcard.
	Allow []string
	Deny  []string
	Ask   []string

	// Compat are the [compat.<vendor>] cells set in this layer: "<vendor>.<surface>"
	// → enabled. ClaudeImported is [claude_compat] imported = true. Absent
	// cells are decided elsewhere (compat_cell_remote_unknown).
	Compat         map[string]bool
	ClaudeImported bool

	// DisableBypass is [ui] disable_bypass_permissions_mode = true (requirements
	// layer), which blocks always-approve (mode_not_allowed_in_scope).
	DisableBypass bool

	// DisableWebSearch is the top-level disable_web_search = true, which drops
	// the web_search tool. WebFetch is [features] web_fetch; nil when absent
	// (the tool is off by default). Both only from the user, managed and
	// requirements layers (xai-org/grok-build 2bdd1d6,
	// 26-config-reference.md:152-156 and :237).
	DisableWebSearch bool
	WebFetch         *bool

	// FolderTrustEnabled is [folder_trust] enabled; nil when absent. false turns
	// the folder-trust control off (a §2 exception).
	FolderTrustEnabled *bool

	// MCP are the [mcp_servers] of this layer, with their secret env and
	// headers (CTO-16 Grok §3, credentials by fingerprint only).
	MCP []GrokMCPServer

	// APIKeys are [model.<id>].api_key and [telemetry].events_api_key values
	// (CTO-16 Grok §3), secret, by fingerprint only, keyed by the model id or
	// "telemetry".
	APIKeys []EnvVar

	// SessionCreds are the plaintext credential files beside this layer
	// (auth.json, mcp_credentials.json), by fingerprint only (CTO-16 Grok §3).
	SessionCreds []EnvVar
}

// GrokMCPServer is one [mcp_servers.<id>] of a Grok config layer.
// GrokRule is one [permission] rules entry of Grok Build (BV-237).
type GrokRule struct {
	Action  string // allow | deny | ask
	Tool    string // any | bash | edit | read | grep | mcp | webfetch | websearch
	Pattern string // "" when the rule has none
}

type GrokMCPServer struct {
	ID      string
	Command string
	Args    []string
	// URL is a remote server's url, in clear, never persisted: like
	// MCPServer.URL, only its origin and a salted hash reach the graph.
	URL        string
	EnvKeys    []string // names only
	Env        []EnvVar // values wrapped as SecretValue
	HeaderKeys []string // headers names only
	Headers    []EnvVar // headers values wrapped as SecretValue
}

// Copilot layer kinds (BV-140, CTO-16 Copilot §2): the VS Code settings layers
// in precedence order, user < profile < project < managed (policy, registry).
const (
	CopilotLayerUser    = "user"
	CopilotLayerProfile = "profile"
	CopilotLayerProject = "project"
	CopilotLayerManaged = "managed"
)

// CopilotScan is GitHub Copilot's at-rest configuration in VS Code (BV-140,
// CTO-16 Copilot §2–§5), read only. The ai_client exists when Present; the VS
// Code extension stays as evidence of presence (knowledge.AgentExtensions).
type CopilotScan struct {
	// ConfigDir is the VS Code user folder (%APPDATA%\Code\User); it is the
	// Copilot ai_client's identity. Present reports Copilot is on the machine.
	ConfigDir string
	Present   bool

	// Layers are the settings layers considered, each with its read outcome,
	// in precedence order (user < profile < project < managed policy).
	Layers []CopilotLayer

	// MCP are the MCP configuration files read: the VS Code `servers` format
	// (user-profile mcp.json and <repo>\.vscode\mcp.json) and the portable
	// Copilot `mcpServers` format (~/.copilot/mcp-config.json). Credentials by
	// fingerprint only (CTO-16 Copilot §3).
	MCP []CopilotMCPSource

	// Creds are plaintext credentials beside Copilot CLI / harness
	// (~/.copilot/config.json), by fingerprint only (CTO-16 Copilot §3).
	Creds []EnvVar
}

// CopilotLayer is one VS Code settings layer, with the chat.* keys that bear on
// posture (CTO-16 Copilot §4). A nil pointer means the key is absent in this
// layer; the graph merges the layers by precedence.
type CopilotLayer struct {
	Kind   string // CopilotLayerUser | Profile | Project | Managed
	Path   string // settings.json path, or "registry:<hive>\<key>" for the policy layer
	Root   string // repo root, for a project layer
	Status MCPSourceStatus
	Reason string

	// GlobalAutoApprove is chat.tools.global.autoApprove (or the policy
	// ChatToolsAutoApprove): auto-approve all tools ("Allow all"). Honored at
	// user/managed scope (CTO-16 Copilot §4: "auto-approve tools across all
	// workspaces"); a project layer that sets it is not in force.
	GlobalAutoApprove *bool

	// TerminalEnableAutoApprove is chat.tools.terminal.enableAutoApprove and
	// TerminalIgnoreDefaults is chat.tools.terminal.ignoreDefaultAutoApproveRules.
	// TerminalAutoApproveAll reports a catch-all true entry in
	// chat.tools.terminal.autoApprove (e.g. "/.*/": true), which auto-approves
	// every command (CTO-16 Copilot §7 case 3).
	TerminalEnableAutoApprove *bool
	TerminalIgnoreDefaults    *bool
	TerminalAutoApproveAll    *bool

	// URLAutoApprove are the URL patterns of chat.tools.urls.autoApprove whose
	// request is approved without asking (true, or approveRequest true), in
	// file order. A pattern fetches the matching URLs without a prompt
	// (microsoft/vscode-docs 106008e, docs/agents/run/approvals.md:280-290).
	URLAutoApprove []string

	// EditsProtect reports chat.tools.edits.autoApprove set to a non-empty map:
	// some workspace files then require approval before edits (CTO-16 Copilot
	// §4; the default {} protects nothing, so edits apply without asking).
	EditsProtect *bool

	// AgentEnabled is chat.agent.enabled (or the policy ChatAgentMode): false
	// turns agent mode off.
	AgentEnabled *bool

	// PermissionsDefault is chat.permissions.default: "default" (Manual),
	// "autoApprove" (Allow all) or "autopilot"; "" absent. Approvals and Mode
	// are the policy ChatDefaultConfiguration's "approvals"
	// (manual/assisted/allowAll) and "mode" (interactive/plan/autopilot); ""
	// absent (CTO-16 Copilot §2, §4).
	PermissionsDefault string
	Approvals          string
	Mode               string

	// DisableAIFeatures is chat.disableAIFeatures: true disables the Copilot
	// extension (VS Code docs). When a read layer sets it true, the
	// globalStorage folder left by earlier use is not a present-and-active
	// signal (CTO-30 B5). nil when absent.
	DisableAIFeatures *bool
}

// CopilotMCPSource is one MCP configuration file Copilot reads (CTO-16 Copilot
// §2): the VS Code `servers` format or the portable `mcpServers` format.
type CopilotMCPSource struct {
	Path    string
	Root    string // repo root for a project file; "" for a user file
	Format  string // "servers" (VS Code) | "mcpServers" (portable Copilot)
	Status  MCPSourceStatus
	Reason  string
	Servers []CopilotMCPServer
}

// CopilotMCPServer is one MCP server of a Copilot MCP file, with its secret env
// and headers by fingerprint only (CTO-16 Copilot §3).
type CopilotMCPServer struct {
	ID         string
	Command    string
	Args       []string
	URL        string   // remote server url (VS Code `servers`) — in clear for the graph to parse
	EnvKeys    []string // names only
	Env        []EnvVar // values wrapped as SecretValue
	HeaderKeys []string // headers names only
	Headers    []EnvVar // headers values wrapped as SecretValue
}

// AntigravityScan is Google Antigravity's CLI at-rest configuration (BV-140,
// CTO-16 Antigravity §4), read only. Its MCP servers come through the shared
// MCP pipeline (client antigravity-cli); this scan carries its settings.json,
// its hooks and its credentials by fingerprint. The ai_client exists when
// Present. ConfigDir is ~/.gemini (shared with the App and IDE).
type AntigravityScan struct {
	ConfigDir string
	Present   bool
	Settings  AntigravitySettings
	Hooks     []AntigravityHook
	Creds     []EnvVar
}

// AntigravitySettings is the CLI's ~/.gemini/antigravity-cli/settings.json
// (CTO-16 Antigravity §4). Empty strings mean the key is absent (the default
// applies). Allow/Ask/Deny are the permissions rules, each "action(target)".
type AntigravitySettings struct {
	Path                    string
	Status                  MCPSourceStatus
	Reason                  string
	ToolPermission          string // request-review | proceed-in-sandbox | strict | always-proceed
	AgentMode               string // default | accept-edits | auto | plan
	ArtifactReviewPolicy    string // asks-for-review | agent-decides | always-proceed
	AllowNonWorkspaceAccess bool
	Allow                   []string
	Ask                     []string
	Deny                    []string
}

// AntigravityHook is one PreToolUse/other hook (CTO-16 Antigravity §4): an
// agent_executable resource. Root is the repo root for a project hook, "" for
// a user hook.
type AntigravityHook struct {
	Path string
	Root string
}

// Gemini CLI settings layer kinds (BV-193, CTO-22 Gemini §2), in precedence
// order (the last wins): the program defaults, system-defaults.json, the user
// file, the project file, and the system file.
const (
	GeminiLayerSystemDefaults = "system-defaults"
	GeminiLayerUser           = "user"
	GeminiLayerProject        = "project"
	GeminiLayerSystem         = "system"
)

// GeminiScan is Google Gemini CLI's at-rest configuration (BV-193, CTO-22
// Gemini §2–§4), read only. It shares ~/.gemini with Antigravity but is a
// distinct ai_client. The MCP servers it carries go through the shared MCP
// pipeline (client gemini-cli); its credentials by fingerprint come through the
// credential pipeline (credfiles). The ai_client exists when Present.
type GeminiScan struct {
	ConfigDir string // ~/.gemini
	Present   bool

	// Layers are the settings files considered, in precedence order; the system
	// file wins, then the project file, then the user file, then
	// system-defaults (settings.ts:273-288).
	Layers []GeminiLayer

	// TrustedFolders is ~/.gemini/trustedFolders.json: path → TRUST_FOLDER |
	// TRUST_PARENT | DO_NOT_TRUST (trust.ts). FolderTrustEnabled is
	// security.folderTrust.enabled, true by default in the code
	// (settingsSchema.ts); when it is off, every folder is trusted.
	TrustedFolders       map[string]string
	TrustedFoldersStatus MCPSourceStatus
	FolderTrustEnabled   bool
}

// GeminiLayer is one settings.json layer (JSONC), with the keys that bear on
// posture (CTO-22 Gemini §4). Empty values mean the key is absent in this
// layer.
type GeminiLayer struct {
	Kind   string // GeminiLayer* constant
	Path   string
	Root   string // repo root, for a project layer
	Status MCPSourceStatus
	Reason string

	// UsageStats is privacy.usageStatisticsEnabled and UsageStatsLegacy the
	// older root usageStatisticsEnabled, as this layer writes them: whether
	// Gemini CLI sends usage statistics to Google.
	UsageStats       OptBool
	UsageStatsLegacy OptBool

	// SecurePermError marks a system-scope file that failed Gemini's
	// isFileAndDirectorySecureSync check (CTO-22 Gemini §2): the file is
	// ignored with a warning, so BV treats the layer as not applied and shows
	// it in coverage. Only the Windows reader can set it.
	SecurePermError bool

	// DefaultApprovalMode is general.defaultApprovalMode ("", "auto_edit",
	// "plan" or "yolo"; yolo in the file is ignored, CTO-22 Gemini §4).
	DefaultApprovalMode string
	// ToolsAllowed is tools.allowed (e.g. "run_shell_command",
	// "run_shell_command(git)"); DisableYoloMode is security.disableYoloMode.
	ToolsAllowed    []string
	DisableYoloMode bool
	// ToolsExclude is tools.exclude, the built-in tools removed (merged across
	// layers); ToolsCore is tools.core, the allowlist of built-in tools, with
	// HasToolsCore true when the layer sets it (an empty list keeps none).
	// google-gemini/gemini-cli 47337ee, settingsSchema.ts:1687-1697 and
	// :1727-1736.
	ToolsExclude []string
	ToolsCore    []string
	HasToolsCore bool
	// FolderTrust is security.folderTrust.enabled when this layer sets it; nil
	// when absent. The scan's FolderTrustEnabled is resolved from the layers.
	FolderTrust *bool
	// ContextFileNames is context.fileName (one name or a list); "" absent.
	ContextFileNames []string
	// MCP are this layer's mcpServers, with their per-server trust and secrets
	// by fingerprint (CTO-22 Gemini §3).
	MCP []GeminiMCPServer
}

// ClineScan is the Cline VS Code extension's at-rest configuration (BV-193,
// CTO-22 Cline §2–§5), read only. Its MCP servers come through the shared MCP
// pipeline (client cline); its credentials by fingerprint through credfiles.
// The ai_client exists when Present. ConfigDir is ~/.cline/data (decision 9).
type ClineScan struct {
	ConfigDir string
	Present   bool

	// GlobalStateStatus is the read outcome of ~/.cline/data/globalState.json.
	GlobalStateStatus MCPSourceStatus

	// HasAutoApproval reports that autoApprovalSettings is present; its actions
	// then override the product defaults. When absent, a fresh install's
	// defaults apply (read/edit/browser/mcp without asking, commands asking).
	HasAutoApproval                                               bool
	ReadFiles, EditFiles, ExecuteSafeCommands, UseBrowser, UseMcp bool

	// MigrationVersion is __vscodeMigrationVersion (0 when absent). Below 3,
	// executeSafeCommands=true means the agent's own model judged command
	// safety (assumption agent_model_judges_command_safety, CTO-22 Cline §4).
	MigrationVersion int
	// Yolo reports a legacy yoloModeToggled / autoApproveAllToggled true (an
	// approve-everything install, CTO-22 Cline §4).
	Yolo bool
	// YoloKey is the exact globalState.json key that set Yolo ("yoloModeToggled"
	// or "autoApproveAllToggled"), so a configured capability can cite it in its
	// rule without any secret; "" when Yolo is false (BV-202).
	YoloKey string
	// HooksEnabled is hooksEnabled (true by default, CTO-22 Cline §5).
	HooksEnabled bool
	// Version is the installed extension version (from the extension folder
	// name), "" when unknown.
	Version string
	// Hooks are the repository hook files Cline runs as processes (CTO-22 Cline
	// §5): project_hook_runs_repo_script targets.
	Hooks []ClineHook
}

// ClineHook is one repository hook file Cline runs (CTO-22 Cline §5).
type ClineHook struct {
	Path string
	Root string
	Size int64
}

// GeminiMCPServer is one mcpServers entry of a Gemini layer (CTO-22 Gemini §4).
// Trust is the per-server trust:true (that server runs without asking). Env and
// Headers are by fingerprint only (CTO-22 Gemini §3).
type GeminiMCPServer struct {
	ID         string
	Command    string
	Args       []string
	URL        string // remote endpoint (httpUrl/url), in clear for the graph to parse
	Trust      bool
	EnvKeys    []string
	Env        []EnvVar
	HeaderKeys []string
	Headers    []EnvVar
}

// GrokBotScan is what ListGrokBot read (BV-248, CTO-57). Only codes leave the
// reader: never an account name, a machine id or any text of the file.
type GrokBotScan struct {
	// Present: %LOCALAPPDATA%\Programs\Grok Bot exists (nothing in it is
	// opened).
	Present bool

	// Settings is ~/.grokbot/settings.json and its read outcome.
	SettingsPath string
	Status       MCPSourceStatus
	Reason       string

	// LocalPermissions are the values of every localToolPermissionByMachineId
	// entry, localToolPermission and localToolPermissionCeiling found, at the
	// root and in each accountScopes.<account>: "always", "ask" or "never".
	LocalPermissions []string

	// AutoReview: Accounts counts the accounts read; AutoReviewOff reports one
	// whose accountScopes.<account>.autoReviewInstructions.isEnabled is false
	// (absent counts as true, the app's default).
	Accounts      int
	AutoReviewOff bool
}

// AlwaysOnScan is what ListAlwaysOn read (BV-251, CTO-62 §1, §4). Only names,
// counts, sizes and codes leave the reader: never a message, a prompt, a
// script, a user identifier, a token or any content of a memory file.
type AlwaysOnScan struct {
	Channels  []InboundChannel
	Schedules []AgentSchedule
	Memory    []AgentMemory
	// Failed are the files considered that exist and could not be read.
	Failed []SourceFailure
}

// Inbound channel statuses and origins (graph.v2 inbound_channel).
const (
	ChannelConfigured         = "configured"
	ChannelEnabledInConfig    = "enabled_in_config"
	ChannelLaunchFlagRequired = "launch_flag_required"
	ChannelUnknown            = "unknown"

	ChannelOriginConfig  = "config"
	ChannelOriginEnvName = "env_name"

	ApproversAnyoneAdmitted = "anyone_admitted"
	ApproversListed         = "listed"
	ApproversHostOnly       = "host_only"
	ApproversUnknown        = "unknown"
)

// InboundChannel is one source that can give an agent orders from outside
// (CTO-53 §1, §3): a chat platform, an API server or webhooks.
type InboundChannel struct {
	Product   string // agentdirs product code of the agent it wakes
	ConfigDir string // that agent's configuration folder
	Path      string // the folder or file where it was seen
	Platform  string // telegram, discord, slack, api_server, webhook…
	Status    string
	Origin    string
	// LaunchFlag is the flag that turns it on, when Status is
	// launch_flag_required (Claude Code: --channels).
	LaunchFlag string
	// Approvers is who can give orders through it; AllowAll and
	// AllowlistCount when known (a count, never who).
	Approvers      string
	AllowAll       *bool
	AllowlistCount *int
}

// AgentSchedule is an agent's own scheduled tasks (CTO-53 §2). Tasks and
// Active are nil when the tasks exist but are not read (Cline's
// schedules.db, signed: not read).
type AgentSchedule struct {
	Product      string
	ConfigDir    string
	Path         string
	Tasks        *int
	Active       *int
	Destinations []string
}

// AgentMemory is a memory folder or file an agent writes and loads (CTO-62
// §4, BV-251 decision 2): its path, how many files and their total size, from
// their metadata only. RosmarOps never opens them.
type AgentMemory struct {
	Product      string
	ConfigDir    string
	Path         string
	Files        int
	Bytes        int64
	InRepository bool
	// AutoMemoryOff, for Claude Code, is autoMemoryEnabled false in the
	// settings that apply to this memory.
	AutoMemoryOff bool
}

// SourceFailure is a file that exists and could not be read.
type SourceFailure struct {
	Path   string
	Reason string
}
