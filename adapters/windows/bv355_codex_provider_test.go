package windows

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/platform"
)

// Codex's provider keys are read; the addresses are compared and never kept.
func TestBV355ReadCodexProvider(t *testing.T) {
	const gw = "https://gateway.example.internal/v1"
	dir := t.TempDir()
	p := filepath.Join(dir, "config.toml")
	body := "model_provider = \"MyGW\"\nopenai_base_url = \"" + gw + "\"\n\n[model_providers.mygw]\nname = \"gw\"\nbase_url = \"" + gw + "\"\n"
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	l := readCodexLayer(p, platform.CodexLayerUser, "", dir)
	if l.ModelProvider != "mygw" || !l.OpenAIBaseURLSet || !l.OpenAIBaseURLCustom || !l.ProviderBaseURL["mygw"] {
		t.Errorf("layer %+v", l)
	}
	out, err := json.Marshal(l)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), "gateway.example.internal") {
		t.Errorf("the address was kept: %s", out)
	}

	if err := os.WriteFile(p, []byte("openai_base_url = \"https://api.openai.com/v1/\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if l := readCodexLayer(p, platform.CodexLayerUser, "", dir); !l.OpenAIBaseURLSet || l.OpenAIBaseURLCustom {
		t.Errorf("OpenAI's own address read as a gateway: %+v", l)
	}
}
