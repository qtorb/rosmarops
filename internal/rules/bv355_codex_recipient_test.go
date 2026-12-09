package rules

import (
	"testing"

	"github.com/qtorb/rosmarops/internal/platform"
)

// Where Codex sends what it reads, by layer and precedence: requirements.toml,
// then the profiles, then the user config.toml; a project layer never counts.
func TestCodexRecipient(t *testing.T) {
	read := func(kind string, l platform.CodexLayer) platform.CodexLayer {
		l.Kind, l.Status = kind, platform.MCPSourceRead
		return l
	}
	user := func(l platform.CodexLayer) platform.CodexLayer { return read(platform.CodexLayerUser, l) }
	cases := []struct {
		name   string
		layers []platform.CodexLayer
		want   string
		ok     bool
	}{
		{"nothing set", []platform.CodexLayer{user(platform.CodexLayer{})}, "", false},
		{"openai named", []platform.CodexLayer{user(platform.CodexLayer{ModelProvider: "openai"})}, RecipientOpenAIAPI, true},
		{"ollama", []platform.CodexLayer{user(platform.CodexLayer{ModelProvider: "ollama"})}, RecipientLocalServer, true},
		{"lmstudio", []platform.CodexLayer{user(platform.CodexLayer{ModelProvider: "lmstudio"})}, RecipientLocalServer, true},
		{"bedrock", []platform.CodexLayer{user(platform.CodexLayer{ModelProvider: "amazon-bedrock"})}, RecipientAWSBedrock, true},
		{"gcp", []platform.CodexLayer{user(platform.CodexLayer{ModelProvider: "gcp"})}, RecipientGoogleVertex, true},
		{"openai_base_url elsewhere", []platform.CodexLayer{user(platform.CodexLayer{OpenAIBaseURLSet: true, OpenAIBaseURLCustom: true})}, RecipientCustomGateway, true},
		{"openai_base_url to OpenAI", []platform.CodexLayer{user(platform.CodexLayer{OpenAIBaseURLSet: true})}, RecipientOpenAIAPI, true},
		{"own provider", []platform.CodexLayer{user(platform.CodexLayer{ModelProvider: "mygw", ProviderBaseURL: map[string]bool{"mygw": true}})}, RecipientCustomGateway, true},
		{"bedrock with its own base_url", []platform.CodexLayer{user(platform.CodexLayer{ModelProvider: "amazon-bedrock", ProviderBaseURL: map[string]bool{"amazon-bedrock": true}})}, RecipientCustomGateway, true},
		{"project ollama does not count", []platform.CodexLayer{
			user(platform.CodexLayer{}),
			read(platform.CodexLayerProject, platform.CodexLayer{ModelProvider: "ollama", Trusted: true}),
		}, "", false},
		{"project base_url does not count", []platform.CodexLayer{
			user(platform.CodexLayer{ModelProvider: "ollama"}),
			read(platform.CodexLayerProject, platform.CodexLayer{ModelProvider: "openai", OpenAIBaseURLSet: true, OpenAIBaseURLCustom: true, Trusted: true}),
		}, RecipientLocalServer, true},
		{"requirements win over user", []platform.CodexLayer{
			user(platform.CodexLayer{ModelProvider: "ollama"}),
			read(platform.CodexLayerRequirements, platform.CodexLayer{ModelProvider: "openai"}),
		}, RecipientOpenAIAPI, true},
		{"requirements base_url wins over user's", []platform.CodexLayer{
			user(platform.CodexLayer{OpenAIBaseURLSet: true}),
			read(platform.CodexLayerRequirements, platform.CodexLayer{OpenAIBaseURLSet: true, OpenAIBaseURLCustom: true}),
		}, RecipientCustomGateway, true},
		{"profile wins over user", []platform.CodexLayer{
			user(platform.CodexLayer{ModelProvider: "openai"}),
			read(platform.CodexLayerProfile, platform.CodexLayer{ModelProvider: "lmstudio"}),
		}, RecipientLocalServer, true},
		{"a layer not read does not count", []platform.CodexLayer{
			user(platform.CodexLayer{}),
			{Kind: platform.CodexLayerRequirements, Status: platform.MCPSourceFailed, ModelProvider: "ollama"},
		}, "", false},
	}
	for _, c := range cases {
		got, ok := codexRecipient(platform.CodexScan{Layers: c.layers})
		if got != c.want || ok != c.ok {
			t.Errorf("%s: got %q %v, want %q %v", c.name, got, ok, c.want, c.ok)
		}
	}
}
