package graph_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/platform"
	"github.com/qtorb/rosmarops/internal/scan/secrets"
)

// Made-up values (BV-343).
const (
	bv343PayPal = "Pp-made-up-0123456789abcdef"
	bv343Whsec  = "whsec_MadeUpWebhookSecret0123456789ab"
	bv343WIF    = "L48ghPy8jDXkDZJwW2GyKbckCcfHkf2DsUEDLAT3A9TupWSVnX2v"
	bv343Hex    = "4c0883a69102937d6231471b5dbb6204fe5129617082792ae468d01a3f362318"
	bv343Seed   = "walnut zebra oyster giraffe kangaroo lizard mushroom volcano trumpet cactus dolphin accuse"
)

type bv343Want struct{ key, value, typ, service string }

var bv343Cases = []bv343Want{
	{"PAYPAL_CLIENT_SECRET", bv343PayPal, graph.CredentialAPIKey, "paypal"},
	{"STRIPE_WEBHOOK_SECRET", bv343Whsec, graph.CredentialWebhookSecret, "stripe"},
	{"BTC_WIF", bv343WIF, graph.CredentialPrivateKey, graph.ServiceWallet},
	{"PRIVATE_KEY", "0x" + bv343Hex, graph.CredentialPrivateKey, graph.ServiceWallet},
	{"MNEMONIC", bv343Seed, graph.CredentialPrivateKey, graph.ServiceWalletRecoveryPhrase},
}

func bv343Check(t *testing.T, where string, nodes []graph.Node) {
	t.Helper()
	got := map[string]bool{}
	for _, n := range nodes {
		if n.Kind == graph.KindCredential {
			got[n.Type+"/"+n.Service] = true
		}
	}
	for _, c := range bv343Cases {
		if !got[c.typ+"/"+c.service] {
			t.Errorf("%s: %s: no %s/%s credential (got %v)", where, c.key, c.typ, c.service, got)
		}
	}
	out, err := json.Marshal(nodes)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range bv343Cases {
		if strings.Contains(string(out), c.value) {
			t.Errorf("%s: %s value in the graph", where, c.key)
		}
	}
	for _, w := range strings.Fields(bv343Seed) {
		if strings.Contains(string(out), w) {
			t.Errorf("%s: phrase word %q in the graph", where, w)
		}
	}
}

// BV-343: in a project's .env, the six payment names keep their kind (they
// were only checked in agent configuration before the patterns existed),
// and whsec_ and wallet keys are credentials; in an MCP server's env, too.
func TestBV343_EnvAndMCPCredentials(t *testing.T) {
	var entries []platform.CredentialEntry
	var kv []string
	for i, c := range bv343Cases {
		entries = append(entries, platform.CredentialEntry{Path: "/home/u/proj/.env", Line: i + 1, Key: c.key, Value: secrets.NewSecretValue(c.value)})
		kv = append(kv, c.key, c.value)
	}
	creds := platform.CredentialFileScan{Entries: entries, Read: []string{"/home/u/proj/.env"}}
	f, _, err := graph.FromScans(platform.MCPScan{}, platform.ClaudeSettingsScan{}, creds, testSalt, scanTime)
	if err != nil {
		t.Fatal(err)
	}
	bv343Check(t, ".env", f.Nodes)

	servers := []platform.MCPServer{credServer("claude-code", globalPath, "wallet", env(kv...))}
	nodes, _ := credentials(t, servers, testSalt)
	bv343Check(t, "mcp", nodes)
}
