package platform

// Muse Code permission profiles (permissions.default_profile; its
// documentation, page permissions, «Permission profiles», Muse Code 1.5.5).
// An empty profile means the key is absent: the factory Auto-review applies.
const (
	MuseProfileAskMe        = ":ask-me"
	MuseProfileAutoReview   = ":auto-review"
	MuseProfileUnrestricted = ":unrestricted"
	MuseProfileReadOnly     = ":read-only"
)

// MuseScan is Meta's Muse Code at rest, read only. Its ai_client exists when
// Present. ConfigDir is its configuration folder (~/.config/muse or
// $XDG_CONFIG_HOME/muse). On Windows the agent is only detected
// (DetectedOnly): its documentation publishes no Windows paths, so nothing
// is read there.
type MuseScan struct {
	ConfigDir    string
	Present      bool
	DetectedOnly bool

	// Settings is settings.json; Status is MCPSourceMissing when the file
	// does not exist (the factory values apply), and MCPSourceFailed when it
	// is not valid for Muse Code (no "schema_version": 1).
	Settings MuseSettings

	// Servers are the MCP servers of settings.json, for the shared MCP
	// pipeline. Env and header values are SecretValues.
	Servers []MCPServer

	// Hooks are the project hook files (<repo>/.muse/hooks.json), an
	// agent_executable each. Only their existence is known.
	Hooks []MuseHook

	// ProjectMCP are the repositories' .mcp.json files, which Muse Code loads
	// in a trusted workspace (the same file Claude Code loads). Only their
	// existence is known: their format for Muse Code is not published.
	ProjectMCP []MuseHook
}

// MuseSettings is what RosmarOps reads of settings.json: the permission
// profile, the two web tool switches and whether a hooks block exists (the
// format of a hook entry is not published, so nothing in it is read).
type MuseSettings struct {
	Path   string
	Status MCPSourceStatus
	Reason string

	Profile        string // permissions.default_profile, "" when absent
	WebSearchOff   bool   // tools.web_search.mode: "off"
	WebFetchOff    bool   // tools.web_fetch.enabled: false
	HasHooks       bool   // a non-empty hooks block
	UnknownProfile bool   // a profile RosmarOps does not know

	// Telemetry is telemetry.enabled and Contributor contributor_mode_enabled,
	// the two settings that decide what it sends to Meta; compared with the
	// knowledge base's maker_sends, never shown.
	Telemetry   OptBool
	Contributor OptBool
}

// MuseHook is a file in a repository: its path and the repository root.
type MuseHook struct {
	Path string
	Root string
}
