package platform

// StrixCredentialKeys are the keys of the env block of Strix's
// cli-config.json that hold a credential (Strix's documentation,
// docs/advanced/configuration.mdx, usestrix/strix at 0477eb6), in the order
// the graph lists them. STRIX_MODEL_CONNECTIONS is a map with one key per
// model, counted as one credential. Only whether a key is there is read,
// never its value.
var StrixCredentialKeys = []string{
	"LLM_API_KEY", "STRIX_MODEL_CONNECTIONS", "PERPLEXITY_API_KEY", "EXA_API_KEY",
	"POSTMAN_API_KEY", "DEDUPE_LLM_API_KEY", "ACTION_APPROVAL_API_KEY", "TRACELOOP_API_KEY",
}

// StrixScan is Strix at rest, read only. Its ai_client exists when Present
// (its program ~/.strix/bin/strix). ConfigDir is ~/.strix on every system.
// Its MCP servers file (mcp-servers.json) and its runs (strix_runs/) are
// never opened.
type StrixScan struct {
	ConfigDir string
	Present   bool

	// Config is cli-config.json, the settings Strix saves.
	Config StrixConfig

	// PlatformAuth is platform-auth.json (Set: its api_token key is there)
	// and SubscriptionAuth subscription-auth.json (only its existence).
	PlatformAuth     StrixFile
	SubscriptionAuth StrixFile
}

// StrixConfig is what RosmarOps reads of cli-config.json: which credential
// keys its env block holds (names only) and the two settings that decide how
// it acts and what it sends to its maker.
type StrixConfig struct {
	Path   string
	Status MCPSourceStatus
	Reason string

	// Mode and Owner are the file's (Mode empty where the system has no Unix
	// permissions; Owner current_user, other_user or unknown).
	Mode, Owner string

	// Keys are the StrixCredentialKeys the env block sets to a value, in
	// that order. The values are never kept.
	Keys []string

	// Approvals is STRIX_ACTION_APPROVALS read as Strix reads a true/false
	// value: true for 1, true, yes, on, t or y in any case (or JSON true),
	// false for their opposites, other for anything else.
	Approvals OptBool

	// Telemetry is STRIX_TELEMETRY as written (a JSON string, or the text of
	// a JSON boolean or number), compared with the knowledge base's off
	// values and never shown; TelemetrySet whether the key is there.
	Telemetry    string
	TelemetrySet bool
}

// StrixFile is one of Strix's account files: whether it exists, whether it
// holds its credential, and its mode and owner. It is never kept open.
type StrixFile struct {
	Path        string
	Exists, Set bool
	Mode, Owner string
	Status      MCPSourceStatus
	Reason      string
}
