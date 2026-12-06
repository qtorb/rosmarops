package repos_test

import (
	"context"
	"os/exec"
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/finding"
	"github.com/qtorb/rosmarops/internal/scan/repos"
	"github.com/qtorb/rosmarops/internal/scan/secrets"
)

// BV-343: the payment keys known by their variable's name, Stripe's webhook
// secret and wallet keys are found in files tracked by git and in the
// history, with their secret (the value, without the name) as identify sees
// it. A Stripe test key, a hash under no wallet name and a loose phrase are
// not.
func TestScanAllRepos_PaymentsAndWallets(t *testing.T) {
	const (
		paypal = "Pp-made-up-0123456789abcdef"
		whsec  = "whsec_MadeUpWebhookSecret0123456789ab"
		wif    = "L48ghPy8jDXkDZJwW2GyKbckCcfHkf2DsUEDLAT3A9TupWSVnX2v"
		hexKey = "4c0883a69102937d6231471b5dbb6204fe5129617082792ae468d01a3f362318"
		seed   = "walnut zebra oyster giraffe kangaroo lizard mushroom volcano trumpet cactus dolphin accuse"
		square = "Sq-made-up-history-0123456789"
	)
	root := initGitRepo(t)
	writeFile(t, root, "deploy/settings.env", strings.Join([]string{
		"PAYPAL_CLIENT_SECRET=" + paypal,
		"STRIPE_WEBHOOK=" + whsec,
		"STRIPE_TEST=sk_test_MadeUpTestKey0123456789abcdef",
		"BTC=" + wif,
		"DEPLOYER_PRIVATE_KEY=0x" + hexKey,
		"BUILD_SHA=" + strings.Repeat("ab", 32),
		"MNEMONIC=\"" + seed + "\"",
		"",
	}, "\n"))
	writeFile(t, root, "README.md", "Write the phrase down: "+seed+"\n")
	writeFile(t, root, "old.yml", "square_access_token: "+square+"\n")
	gitCommit(t, root, "one", "deploy/settings.env", "README.md", "old.yml")
	cmd := exec.Command("git", "rm", "-q", "old.yml")
	cmd.Dir = root
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git rm: %v\n%s", err, out)
	}
	gitCommit(t, root, "two")

	type key struct{ pattern, secret string }
	seen := map[key]bool{}
	cfg := repos.ScanConfig{
		Patterns: secrets.BuiltinPatterns(),
		Identify: func(patternID, secret, _ string) secrets.Ref {
			seen[key{patternID, secret}] = true
			return secrets.Ref{Fingerprint: "fp:" + patternID}
		},
	}
	fs, _, _ := repos.ScanAllRepos(context.Background(), []string{root}, nil, cfg)
	for _, want := range []key{
		{"paypal_key_by_name", paypal},
		{"stripe_webhook_secret", whsec},
		{"wallet_wif_key", wif},
		{"wallet_hex_key_by_name", hexKey},
		{"wallet_recovery_phrase", seed},
		{"square_key_by_name", square},
	} {
		if !seen[want] {
			t.Errorf("not identified: %s", want.pattern)
		}
	}
	for k := range seen {
		if strings.HasPrefix(k.secret, "sk_test_") || k.secret == strings.Repeat("ab", 32) {
			t.Errorf("identified %s %q", k.pattern, k.secret)
		}
	}
	history := false
	for _, f := range fs {
		for _, c := range f.Committed {
			if c.File == "README.md" {
				t.Errorf("README.md carried: %+v", c)
			}
			if c.File == "old.yml" && c.Presence == finding.PresenceHistoryOnly {
				history = true
			}
			if strings.Contains(c.Ref.Fingerprint, seed) {
				t.Error("phrase in a ref")
			}
		}
	}
	if !history {
		t.Error("square key in the history not carried")
	}
}
