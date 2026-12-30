package platform

// ShannonScan is Keygraph's Shannon at rest, read only, on macOS and Linux.
// Its ai_client exists when Present (~/.shannon/config.toml). ConfigDir is
// ~/.shannon. Its workspaces, configs/ folder, the .shannon folder of a
// repository it analysed and its plugin are never opened; on Windows nothing
// is read (it runs only inside WSL2).
type ShannonScan struct {
	ConfigDir string
	Present   bool

	// Config is config.toml.
	Config ShannonConfig
}

// ShannonConfig is what RosmarOps reads of config.toml: the section and key
// names that hold a credential, never a value.
type ShannonConfig struct {
	Path   string
	Status MCPSourceStatus
	Reason string

	// Mode and Owner are the file's, as for StrixConfig.
	Mode, Owner string

	// Keys are the credential keys present, as "section.key", from
	// ShannonCredentialKeys, in that order.
	Keys []string
}

// ShannonCredentialKeys are the keys of config.toml that hold a credential
// (apps/cli/src/config/writer.ts:10-17, KeygraphHQ/shannon at 3bee258), as
// "section.key", in the order the graph lists them.
var ShannonCredentialKeys = []string{
	"anthropic.api_key", "anthropic.oauth_token", "openai.api_key", "xai.api_key",
	"bedrock.token", "provider.api_key",
}
