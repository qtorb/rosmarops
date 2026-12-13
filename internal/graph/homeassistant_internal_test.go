package graph

import (
	"reflect"
	"testing"

	"github.com/qtorb/rosmarops/internal/platform"
	"github.com/qtorb/rosmarops/internal/scan/secrets"
)

// A Home Assistant address is told by its host or its port, never its path.
func TestIsHomeAssistantAddress(t *testing.T) {
	for v, want := range map[string]bool{
		"http://homeassistant.local:8123":            true,
		"https://homeassistant.local/api/mcp":        true,
		"https://abcdef0123.ui.nabu.casa":            true,
		"http://192.168.1.20:8123":                   true,
		"https://ha.example.com:8123/":               true,
		"https://example.com/api/mcp":                false,
		"http://localhost:3000":                      false,
		"homeassistant.local:8123":                   false, // no scheme
		"ftp://homeassistant.local":                  false,
		"https://nabu.casa.example.com":              false,
		"https://evil.ui.nabu.casa.attacker.example": false,
	} {
		if got := IsHomeAssistantAddress(v); got != want {
			t.Errorf("%q: %v, want %v", v, got, want)
		}
	}
}

// Values read from the same server entry, settings env block or .env file
// share their source; env and headers of one server meet.
func TestCredentialSource(t *testing.T) {
	for loc, want := range map[string]string{
		"/h/.claude.json#/mcpServers/ha/env/HA_TOKEN":            "/h/.claude.json#/mcpServers/ha",
		"/h/.claude.json#/mcpServers/ha/headers/Authorization":   "/h/.claude.json#/mcpServers/ha",
		"/h/.claude.json#/projects/~1p/mcpServers/ha/env/HA_URL": "/h/.claude.json#/projects/~1p/mcpServers/ha",
		"/h/.claude/settings.json#/env/HA_TOKEN":                 "/h/.claude/settings.json#",
		"/h/repo/.env:12":                                        "/h/repo/.env",
		"C:/Users/a/repo/.env:3":                                 "C:/Users/a/repo/.env",
		"/h/x.json#/token":                                       "/h/x.json#",
	} {
		if got := credentialSource(loc); got != want {
			t.Errorf("%q: %q, want %q", loc, got, want)
		}
	}
}

// The variable names a server's token comes from: the adapter's, the
// references in headers, and in env entries named like a secret; never a
// value.
func TestTokenVarNames(t *testing.T) {
	v := func(k, val string) platform.EnvVar {
		return platform.EnvVar{Key: k, Value: secrets.NewSecretValue(val)}
	}
	srv := platform.MCPServer{
		TokenEnvVars: []string{"CODEX_HA"},
		Headers:      []platform.EnvVar{v("Authorization", "Bearer ${HA_TOKEN}"), v("X-Other", "${env:CURSOR_HA}")},
		Env:          []platform.EnvVar{v("HA_API_KEY", "${HA_KEY}"), v("HA_URL", "${HA_URL_VAR}"), v("HA_TOKEN", "eyJabc")},
	}
	want := []string{"CODEX_HA", "CURSOR_HA", "HA_KEY", "HA_TOKEN"}
	if got := tokenVarNames(srv); !reflect.DeepEqual(got, want) {
		t.Errorf("%v, want %v", got, want)
	}
	if got := tokenVarNames(platform.MCPServer{}); len(got) != 0 {
		t.Errorf("empty server: %v", got)
	}
}
