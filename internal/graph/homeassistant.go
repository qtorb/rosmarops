package graph

import (
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/qtorb/rosmarops/internal/knowledge"
	"github.com/qtorb/rosmarops/internal/platform"
)

// A Home Assistant token an agent holds lets it talk to Home Assistant's API
// directly, without the MCP server or anything that watches it. These helpers
// find such a token from what RosmarOps already reads: the names of the
// variables a server's token comes from, and a JWT read next to a Home
// Assistant address. No value is kept: a variable is known by its name, a
// token by its fingerprint, and an address is only compared.

// HomeAssistantCatalogID is the catalog id of Home Assistant's MCP server.
const HomeAssistantCatalogID = "home_assistant"

// jwtPatternID is the secret pattern of a JWT: Home Assistant's access tokens
// are JWTs.
const jwtPatternID = "jwt_token"

// tokenRef matches a reference to an environment variable in a header or env
// value: ${NAME} (Claude Code, VS Code) or ${env:NAME} (Cursor), anywhere in
// the value, so "Bearer ${HA_TOKEN}" names HA_TOKEN.
var tokenRef = regexp.MustCompile(`\$\{(?:env:)?([A-Za-z_][A-Za-z0-9_]*)\}`)

// tokenVarNames are the names of the variables a server's token comes from:
// the ones its adapter read (Codex), and the references in its headers and in
// the env entries whose name says they hold a secret. Sorted, without repeats.
func tokenVarNames(srv platform.MCPServer) []string {
	seen := map[string]bool{}
	for _, n := range srv.TokenEnvVars {
		seen[n] = true
	}
	refs := func(v string) {
		for _, m := range tokenRef.FindAllStringSubmatch(v, -1) {
			seen[m[1]] = true
		}
	}
	for _, h := range srv.Headers {
		refs(h.Value.Reveal())
	}
	for _, e := range srv.Env {
		if secretName(e.Key) {
			refs(e.Value.Reveal())
		}
	}
	out := make([]string, 0, len(seen))
	for n := range seen {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// secretName reports a variable name with one of the words of a secret's
// name (TOKEN, KEY, SECRET, PASSWORD, PASSWD), in any case.
func secretName(key string) bool {
	name := strings.ToUpper(key)
	for _, w := range secretNameWords {
		if strings.Contains(name, w) {
			return true
		}
	}
	return false
}

// haAddress is how a Home Assistant address is told without a path: the
// hosts, host suffixes and ports of the catalog entry's URL signals.
type haAddress struct {
	hosts, suffixes, ports map[string]bool
}

var (
	haAddressOnce sync.Once
	haAddressSigs haAddress
)

// homeAssistantSignals reads, once, the host conditions of the catalog entry
// of Home Assistant's MCP server.
func homeAssistantSignals() haAddress {
	haAddressOnce.Do(func() {
		haAddressSigs = haAddress{hosts: map[string]bool{}, suffixes: map[string]bool{}, ports: map[string]bool{}}
		c, err := knowledge.LoadMCPCatalog()
		if err != nil {
			return // the catalog is embedded and checked by its own tests
		}
		for _, e := range c.Entries {
			if e.ID != HomeAssistantCatalogID {
				continue
			}
			for _, s := range e.URLSignals {
				for _, h := range s.Hosts {
					haAddressSigs.hosts[h] = true
				}
				for _, h := range s.HostSuffixes {
					haAddressSigs.suffixes[h] = true
				}
				for _, p := range s.Ports {
					haAddressSigs.ports[p] = true
				}
			}
		}
	})
	return haAddressSigs
}

// IsHomeAssistantAddress reports an http(s) address whose host is Home
// Assistant's own name (homeassistant.local), ends in its cloud's suffix
// (.ui.nabu.casa), or whose port is Home Assistant's (8123). The path does
// not matter: a setting names the base address of the instance.
func IsHomeAssistantAddress(v string) bool {
	u, ok := parseMCPURL(v)
	if !ok || (u.scheme != "http" && u.scheme != "https") {
		return false
	}
	sig := homeAssistantSignals()
	if sig.hosts[u.host] || sig.ports[u.port] {
		return true
	}
	for s := range sig.suffixes {
		if strings.HasSuffix(u.host, s) {
			return true
		}
	}
	return false
}

// credentialSource is the place a credential input was read from, so that
// values read from the same place can be compared: an MCP server's entry or a
// settings file's env block ("<file>#<pointer>" without the last key), or a
// .env file ("<file>" without ":<line>").
func credentialSource(location string) string {
	if i := strings.LastIndex(location, "#"); i >= 0 {
		frag := location[i+1:]
		if j := strings.LastIndex(frag, "/"); j >= 0 {
			// ".../env/KEY" or ".../headers/KEY": the server entry (or the
			// settings file), so env and headers of one server meet.
			frag = frag[:j]
			frag = strings.TrimSuffix(strings.TrimSuffix(frag, "/env"), "/headers")
		}
		return location[:i] + "#" + frag
	}
	if i := strings.LastIndex(location, ":"); i > 0 && strings.Trim(location[i+1:], "0123456789") == "" {
		return location[:i]
	}
	return location
}

// homeAssistantSources are the places, among the inputs, where a value is a
// Home Assistant address.
func homeAssistantSources(inputs []credentialInput) map[string]bool {
	out := map[string]bool{}
	for _, in := range inputs {
		if in.committed != nil {
			continue
		}
		if IsHomeAssistantAddress(strings.TrimSpace(in.Value.Reveal())) {
			out[credentialSource(in.location)] = true
		}
	}
	return out
}

// mergeSorted is the sorted union of two sorted lists.
func mergeSorted(a, b []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, l := range [][]string{a, b} {
		for _, v := range l {
			if !seen[v] {
				seen[v] = true
				out = append(out, v)
			}
		}
	}
	sort.Strings(out)
	return out
}
