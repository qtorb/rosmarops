package platform

// The orchestrators of CTO-76 that BV-268 reads at rest: Paseo, Claude
// Squad and Orca, plus Claude Code's subagents. Every reader keeps only the
// fields a rule or the graph uses; values that may be secrets (Paseo's
// launchEnv and API keys, Claude Squad's diffs) are never kept.

// OrchestratorScan is what ListOrchestrators read.
type OrchestratorScan struct {
	Subagents   []ClaudeSubagent
	Paseo       *PaseoScan
	ClaudeSquad *ClaudeSquadScan
	Orca        *OrcaScan
	OpenBot     *OpenBotScan
	Sleepytoken *SleepytokenScan
	Sources     []MCPSource
}

// SleepytokenScan is sleepytoken's folder (SLEEPYTOKEN_HOME, else
// ~/.sleepytoken) and, of its config.toml, only the [agents.<name>] tables
// of the agents it knows: whether each is turned off and how its own
// command, if it writes one, changes the factory one. The command itself is
// not kept, nor anything else in the file ([sources], notify_url, [stops]),
// which is skipped without being parsed.
type SleepytokenScan struct {
	Dir, ConfigPath string
	ConfigStatus    MCPSourceStatus
	Reason          string
	Agents          []SleepytokenAgent
}

// SleepytokenAgent is one [agents.<name>] table of a built-in agent.
// Override is the approval override of its own command ("" when it writes
// none, so the factory one runs).
type SleepytokenAgent struct {
	Name     string
	Disabled bool
	Override string
}

// PaseoScan is PASEO_HOME, or ~/.paseo.
type PaseoScan struct {
	Home, ConfigPath string
	ConfigStatus     MCPSourceStatus
	Reason           string
	// Listen is config.json's daemon.listen, empty when absent (the default
	// 127.0.0.1:6767 applies).
	Listen string
	// APIKeys are the JSON pointers of config.json's apiKey fields that hold
	// a value. Only the pointer: the value is never kept. ConfigMode and
	// ConfigOwner are config.json's permission bits and owner (as
	// PaperclipFile's).
	APIKeys                 []string
	ConfigMode, ConfigOwner string
	// Agents are agents/<project>/<id>.json; Schedules schedules/<id>.json.
	Agents    []PaseoAgent
	Schedules []PaseoSchedule
	// Projects are the rootPath of projects/projects.json.
	Projects []string
}

// PaseoAgent is one stored agent: its provider (claude, codex…), its
// effective mode (lastModeId, else config.modeId: agent-manager.ts:241 at
// v0.16.2) and its working folder.
type PaseoAgent struct {
	Path, Provider, Mode, Cwd string
	Archived                  bool
	Status                    MCPSourceStatus
	Reason                    string
}

// PaseoSchedule is one schedule: whether it is active and, when it starts a
// new agent, that agent's provider and mode.
type PaseoSchedule struct {
	Path, ScheduleStatus, Provider, Mode string
	Status                               MCPSourceStatus
	Reason                               string
}

// ClaudeSquadScan is ~/.claude-squad (config/config.go:21-26: the home
// folder only, no variable).
type ClaudeSquadScan struct {
	Dir, ConfigPath string
	ConfigStatus    MCPSourceStatus
	Reason          string
	// From config.json: auto_yes, default_program and the profiles' programs.
	AutoYes        bool
	DefaultProgram string
	Profiles       []string
	// From state.json, of each instance only its program and auto_yes.
	StatePath  string
	Instances  []ClaudeSquadInstance
	StateError string
	// DaemonPID is true when daemon.pid exists: the auto-yes daemon was
	// launched when the interface closed (daemon/daemon.go:120-121); it may
	// be left over if the daemon died.
	DaemonPID     bool
	DaemonPIDPath string
}

// ClaudeSquadInstance is one session of state.json.
type ClaudeSquadInstance struct {
	Program string
	AutoYes bool
}

// OrcaScan is Orca's presence (its userData folder or ~/.orca) and the
// hooks it installed in other agents' configuration.
type OrcaScan struct {
	UserData, Home string
	Hooks          []OrcaHook
}

// OpenBotScan is OpenBot Desktop at rest: its configuration folder (the
// Tauri app_config_dir, ai.copilotkit.openbot.desktop) and the manifest of
// its browser extension's native host. Only three things are kept: whether
// usage data is shared, how many folders a Bot may run commands in without
// asking again, and the browsers its native host is registered for. Its
// vault (<root>/.secrets), its .env, its token files and its engine's disk
// are never opened; the commands themselves are not kept.
type OpenBotScan struct {
	ConfigDir string
	// UsageDataPath is usage-data.json. UsageDataShared is what OpenBot
	// does with it: shared unless the file says {"share": false}; a missing
	// or unreadable file shares (usage_data.rs:13-35 at 5e5bf0b).
	UsageDataPath   string
	UsageDataShared bool
	UsageDataStatus MCPSourceStatus
	// HostCommandsPath is host-command-approvals.json; HostCommandFolders the
	// number of its entries, each a Bot and a folder where read-only
	// commands run without asking again (host_access.rs:349-414). A file
	// that cannot be read counts as empty, as OpenBot does.
	HostCommandsPath   string
	HostCommandFolders int
	HostCommandsStatus MCPSourceStatus
	// Browsers are the browsers its native host
	// ai.copilotkit.openbot.recorder is registered for, sorted.
	Browsers []OpenBotBrowser
}

// OpenBotBrowser is one browser OpenBot's native host is registered for,
// with the manifest that shows it.
type OpenBotBrowser struct {
	Browser, ManifestPath string
}

// Browsers OpenBot registers its native host for (recorder_install.rs:217).
const (
	BrowserChrome   = "Google Chrome"
	BrowserEdge     = "Microsoft Edge"
	BrowserChromium = "Chromium"
)

// OrcaHook is an agent configuration file that holds a hook command of
// Orca's (its ~/.orca/agent-hooks/ scripts).
type OrcaHook struct {
	Agent, ConfigPath string
}
