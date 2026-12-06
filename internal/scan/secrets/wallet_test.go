package secrets

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

// Made-up wallet keys (BV-343). None holds anything: the WIF keys encode
// the SHA-256 of a sentence, and the phrase was chosen from rare words of
// the list, its last word completing the checksum.
const (
	testWIF             = "L48ghPy8jDXkDZJwW2GyKbckCcfHkf2DsUEDLAT3A9TupWSVnX2v"
	testWIFUncompressed = "5KP8dnz8Bvb9tL6ss5NHqcwKQ2HNvPfLgXdyiVskzMVkgnjRtjt"
	testHexKey          = "4c0883a69102937d6231471b5dbb6204fe5129617082792ae468d01a3f362318"
	testSeed            = "walnut zebra oyster giraffe kangaroo lizard mushroom volcano trumpet cactus dolphin accuse"
	// The example phrase of BIP-39's test vectors: valid, and in many
	// sample repositories.
	specSeed = "abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about"
)

func TestBIP39ListIsTheOfficialOne(t *testing.T) {
	sum := sha256.Sum256([]byte(bip39English))
	if got := hex.EncodeToString(sum[:]); got != "2f5eed53a4727b4bf8880d8f3f199efc90e58503646d9ff8eff3a2ed3b24dbda" {
		t.Errorf("bip39_english.txt sha256 = %s", got)
	}
	if len(bip39Index) != 2048 {
		t.Errorf("%d words", len(bip39Index))
	}
}

func TestValidMnemonic(t *testing.T) {
	for _, c := range []struct {
		phrase string
		want   bool
	}{
		{testSeed, true},
		{strings.ToUpper(testSeed), true},
		{specSeed, true},
		// BIP-39 test vectors: 24 and 18 words.
		{"zoo zoo zoo zoo zoo zoo zoo zoo zoo zoo zoo zoo zoo zoo zoo zoo zoo zoo zoo zoo zoo zoo zoo vote", true},
		{"legal winner thank year wave sausage worth useful legal winner thank year wave sausage worth useful legal will", true},
		// Twelve words of the list whose checksum fails.
		{"walnut zebra oyster giraffe kangaroo lizard mushroom volcano trumpet cactus dolphin about", false},
		{"abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon", false},
		// Eleven or thirteen words; a word outside the list.
		{strings.Join(strings.Fields(testSeed)[:11], " "), false},
		{testSeed + " about", false},
		{"walnut zebra oyster giraffe kangaroo lizard mushroom volcano trumpet cactus dolphin rosmarops", false},
	} {
		if got := validMnemonic(c.phrase); got != c.want {
			t.Errorf("validMnemonic(%q) = %v", c.phrase, got)
		}
	}
}

func TestValidWIF(t *testing.T) {
	for _, c := range []struct {
		s    string
		want bool
	}{
		{testWIF, true},
		{testWIFUncompressed, true},
		// The last character changed: the checksum fails.
		{testWIF[:len(testWIF)-1] + "w", false},
		{testWIFUncompressed[:len(testWIFUncompressed)-1] + "u", false},
		{"5" + strings.Repeat("H", 50), false},
		{"L0" + testWIF[2:], false}, // 0 is not base58
	} {
		if got := validWIF(c.s); got != c.want {
			t.Errorf("validWIF(%q) = %v", c.s, got)
		}
	}
}

// matchIDs is the pattern ids that match content, in order.
func matchIDs(content string) []string {
	var ids []string
	for _, m := range Match([]byte(content), BuiltinPatterns()) {
		ids = append(ids, m.PatternID)
	}
	return ids
}

func hasID(ids []string, id string) bool {
	for _, x := range ids {
		if x == id {
			return true
		}
	}
	return false
}

func TestWalletPatterns(t *testing.T) {
	for _, c := range []struct {
		name, content, want string // want "" = no wallet pattern
	}{
		{"wif compressed", "key = " + testWIF + "\n", "wallet_wif_key"},
		{"wif uncompressed", testWIFUncompressed, "wallet_wif_key"},
		{"wif bad checksum", testWIF[:len(testWIF)-1] + "w", ""},
		{"hex private key", "PRIVATE_KEY=" + testHexKey, "wallet_hex_key_by_name"},
		{"hex 0x deployer", "DEPLOYER_PRIVATE_KEY=0x" + testHexKey, "wallet_hex_key_by_name"},
		{"hex wallet key", "WALLET_KEY: \"" + testHexKey + "\"", "wallet_hex_key_by_name"},
		{"hex seed", "SEED=" + testHexKey, "wallet_hex_key_by_name"},
		{"hex mnemonic lower", "mnemonic=" + testHexKey, "wallet_hex_key_by_name"},
		{"hex without a name", "sha256: " + testHexKey, ""},
		{"hex under another name", "COMMIT_HASH=" + testHexKey, ""},
		{"hex 63", "PRIVATE_KEY=" + testHexKey[:63], ""},
		{"seed mnemonic", "MNEMONIC=" + testSeed, "wallet_recovery_phrase"},
		{"seed phrase quoted", "SEED_PHRASE=\"" + testSeed + "\"", "wallet_recovery_phrase"},
		{"seed yaml", "seed: " + testSeed, "wallet_recovery_phrase"},
		{"spec phrase in a variable", "MNEMONIC=\"" + specSeed + "\"", "wallet_recovery_phrase"},
		{"seed bad checksum", "MNEMONIC=walnut zebra oyster giraffe kangaroo lizard mushroom volcano trumpet cactus dolphin about", ""},
		{"loose phrase", "Write down: " + testSeed, ""},
		{"spec phrase in a README", "# Example\n\nThe test phrase is " + specSeed + ".\n", ""},
		{"phrase under another name", "WORDS=" + testSeed, ""},
	} {
		ids := matchIDs(c.content)
		for _, id := range []string{"wallet_wif_key", "wallet_hex_key_by_name", "wallet_recovery_phrase"} {
			if got := hasID(ids, id); got != (id == c.want) {
				t.Errorf("%s: %s matched = %v (all: %v)", c.name, id, got, ids)
			}
		}
	}
}

// Invariant 3 (BV-343): a recovery phrase's preview has no letter of it,
// only its number of words; a WIF or hex key keeps the 4 + 4 preview.
func TestWalletPreviews(t *testing.T) {
	for _, content := range []string{"MNEMONIC=" + testSeed, "SEED_PHRASE=\"" + testSeed + "\"", "seed: " + testSeed} {
		ms := Match([]byte(content), BuiltinPatterns())
		if len(ms) == 0 {
			t.Fatalf("%q: no match", content)
		}
		for _, m := range ms {
			if m.RedactedPreview != "recovery phrase · 12 words" {
				t.Errorf("%q: preview %q", content, m.RedactedPreview)
			}
		}
	}
	if got := Redact(testSeed); got != "recovery phrase · 12 words" {
		t.Errorf("Redact(seed) = %q", got)
	}
	if got := RedactMatches("x MNEMONIC="+testSeed+" y", BuiltinPatterns()); got != "x recovery phrase · 12 words y" {
		t.Errorf("RedactMatches = %q", got)
	}
	if got := Redact(testWIF); got != "L48g ... VnX2v"[:4]+" ... "+testWIF[len(testWIF)-4:] {
		t.Errorf("Redact(wif) = %q", got)
	}
	// Ordinary words outside the list keep the usual preview.
	if got := Redact("the quick brown fox jumps over the lazy dog again and again ok"); strings.HasPrefix(got, "recovery") {
		t.Errorf("Redact(text) = %q", got)
	}
}

func TestClassifyEnvWallet(t *testing.T) {
	for _, c := range []struct{ key, value, id, secret string }{
		{"PRIVATE_KEY", "0x" + testHexKey, "wallet_hex_key_by_name", testHexKey},
		{"ARB_PRIVATE_KEY", testHexKey, "wallet_hex_key_by_name", testHexKey},
		{"MNEMONIC", testSeed, "wallet_recovery_phrase", testSeed},
		{"SEED_PHRASE", specSeed, "wallet_recovery_phrase", specSeed},
		{"BTC_KEY", testWIF, "wallet_wif_key", testWIF},
	} {
		id, secret, ok := ClassifyEnv(c.key, NewSecretValue(c.value), BuiltinPatterns())
		if !ok || id != c.id || secret != c.secret {
			t.Errorf("ClassifyEnv(%s) = %s %q %v", c.key, id, secret, ok)
		}
	}
	for _, c := range []struct{ key, value string }{
		{"BUILD_SHA", testHexKey},
		{"MNEMONIC", "walnut zebra oyster giraffe kangaroo lizard mushroom volcano trumpet cactus dolphin about"},
		{"WORDS", testSeed},
	} {
		if id, _, ok := ClassifyEnv(c.key, NewSecretValue(c.value), BuiltinPatterns()); ok {
			t.Errorf("ClassifyEnv(%s) = %s", c.key, id)
		}
	}
}
