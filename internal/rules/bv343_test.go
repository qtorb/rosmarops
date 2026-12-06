package rules_test

import (
	"testing"

	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/rules"
)

// BV-343: Stripe's webhook secret is medium; wallet keys and phrases, private
// keys, are high; the payment keys by name stay medium.
func TestClassOf_PaymentsAndWallets(t *testing.T) {
	for _, c := range []struct {
		typ, service, want string
	}{
		{graph.CredentialWebhookSecret, "stripe", rules.ClassMedium},
		{graph.CredentialWebhookSecret, "slack", rules.ClassUnclassified},
		{graph.CredentialPrivateKey, graph.ServiceWallet, rules.ClassHigh},
		{graph.CredentialPrivateKey, graph.ServiceWalletRecoveryPhrase, rules.ClassHigh},
		{graph.CredentialAPIKey, "paypal", rules.ClassMedium},
		{graph.CredentialAPIKey, "stripe", rules.ClassHigh},
	} {
		n := graph.Node{Kind: graph.KindCredential, Type: c.typ, Service: c.service}
		if got := rules.ClassOf(n, ""); got != c.want {
			t.Errorf("%s/%s: %s, want %s", c.typ, c.service, got, c.want)
		}
	}
}
