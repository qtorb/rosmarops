// Package secrets implements the built-in secret pattern registry.
//
// Design: Match is a pure function that takes the pattern slice as a parameter.
// Built-in patterns are returned by BuiltinPatterns(); user-defined patterns are
// compiled by the caller (see NewPattern) and appended before calling Match.
// This keeps the package free of any config/state imports and makes unit testing
// trivial — no filesystem access ever occurs here.
package secrets

import (
	"bytes"
	"regexp"
	"strings"
	"time"
)

// Pattern is a compiled secret-detection pattern.
type Pattern struct {
	ID   string // short identifier, e.g. "anthropic_api_key"
	Type string // human-readable type surfaced in findings, e.g. "Anthropic API key"
	re   *regexp.Regexp
	pre  prefilter // necessary literal; empty for user patterns
	// shape, when set, is a further condition every match meets, checked
	// after the literal: content that fails it cannot match either
	// (BV-311). It lets a pattern whose only literal is very common
	// (discord_bot_token's ".") skip almost every file;
	// TestShapesAreNecessary proves each one.
	shape func(content []byte) bool
	// valid, when set, is a check every match's secret (its span, as
	// ClassifyEnv and MatchRefs take it) must pass to count: the
	// checksum of a WIF key or of a recovery phrase. A match that fails it
	// is not a secret.
	valid func(secret string) bool
}

// accepts reports whether secret, the span of a match of p, counts.
func (p Pattern) accepts(secret string) bool {
	return p.valid == nil || p.valid(secret)
}

// admits reports whether content may match p: it has p's literal and shape.
func (p Pattern) admits(content []byte) bool {
	return p.pre.admits(content) && (p.shape == nil || p.shape(content))
}

// prefilter is a literal every match of a pattern contains (fold: in any
// ASCII case; a fold literal holds only letters whose case folding is ASCII
// only, so no match escapes it). Content without it cannot match, so the regex is skipped.
// TestBuiltinPrefiltersAreNecessary proves, from each regex's syntax tree,
// that the literal is necessary.
type prefilter struct {
	lit  string
	fold bool
}

// admits reports whether content may match: it contains the literal.
func (p prefilter) admits(content []byte) bool {
	switch {
	case p.lit == "":
		return true
	case !p.fold:
		return bytes.Contains(content, []byte(p.lit))
	default:
		return containsFoldASCII(content, p.lit)
	}
}

// containsFoldASCII reports whether content contains lit, ASCII letters in
// either case. lit is ASCII. It looks for the literal around each place of
// its rarest letter (anchorOf), in either case, so a common first letter
// ("a" of "Authorization") does not make it test nearly every byte. Linear
// in len(content): the next position of each case of the anchor is searched
// again only once passed.
func containsFoldASCII(content []byte, lit string) bool {
	if lit == "" {
		return true
	}
	n := len(content)
	at := anchorOf(lit)
	lo, up := lower(lit[at]), upper(lit[at])
	nextLo, nextUp := -1, -1
	next := func(c byte, pos, from int) int {
		if pos >= from {
			return pos
		}
		if k := bytes.IndexByte(content[from:], c); k >= 0 {
			return from + k
		}
		return n
	}
	// i is the first place the anchor may be at: the literal starts at
	// i-at, so i >= at, and ends by n.
	for i := at; i+len(lit)-at <= n; {
		nextLo = next(lo, nextLo, i)
		pos := nextLo
		if lo != up {
			nextUp = next(up, nextUp, i)
			pos = min(pos, nextUp)
		}
		start := pos - at
		if start+len(lit) > n {
			return false
		}
		if bytes.EqualFold(content[start:start+len(lit)], []byte(lit)) {
			return true
		}
		i = pos + 1
	}
	return false
}

// letterRarity orders the letters from the least to the most frequent in
// source code and text, roughly; anything that is not a letter counts as
// rarer than any letter. It only chooses where containsFoldASCII looks: the
// answer is the same with any order.
const letterRarity = "zqjxkvbwyfgpmhucdlsnrotiae"

// anchorOf is the index in lit of its rarest byte (letterRarity).
func anchorOf(lit string) int {
	best, bestRank := 0, len(letterRarity)+1
	for i := 0; i < len(lit); i++ {
		r := strings.IndexByte(letterRarity, lower(lit[i]))
		if r < 0 {
			r = -1 // not a letter: rarer than any letter
		}
		if r < bestRank {
			best, bestRank = i, r
		}
	}
	return best
}

func lower(c byte) byte {
	if c >= 'A' && c <= 'Z' {
		return c + 'a' - 'A'
	}
	return c
}

func upper(c byte) byte {
	if c >= 'a' && c <= 'z' {
		return c - ('a' - 'A')
	}
	return c
}

// WithoutPrefilters returns copies of patterns with no prefilter and no
// shape: every regex is run on every content, as before BV-33. For
// equivalence tests.
func WithoutPrefilters(patterns []Pattern) []Pattern {
	out := make([]Pattern, len(patterns))
	for i, p := range patterns {
		p.pre, p.shape = prefilter{}, nil
		out[i] = p
	}
	return out
}

// builtinPrefilters holds, per built-in pattern, a literal every match
// contains (BV-33). A pattern without one is always run.
var builtinPrefilters = map[string]prefilter{
	"anthropic_api_key":              {"sk-ant-api03-", false},
	"openai_project_key":             {"sk-proj-", false},
	"openai_api_key":                 {"T3BlbkFJ", false},
	"openrouter_api_key":             {"sk-or-v1-", false},
	"google_api_key":                 {"AIza", false},
	"github_pat_fine_grained":        {"github_pat_", false},
	"github_pat_classic":             {"ghp_", false},
	"github_oauth_token":             {"gho_", false},
	"github_user_to_server_token":    {"ghu_", false},
	"npm_access_token":               {"npm_", false},
	"railway_api_token":              {"RAILWAY_TO", true}, // not "TOKEN": (?i)K also matches U+212A
	"aws_access_key_id":              {"AKIA", false},
	"aws_temp_access_key":            {"ASIA", false},
	"stripe_secret_key":              {"sk_live_", false},
	"stripe_restricted_key":          {"rk_live_", false},
	"slack_bot_token":                {"xoxb-", false},
	"slack_webhook_url":              {"hooks.slack.com/services/", false},
	"telegram_bot_token":             {":AA", false},
	"discord_bot_token":              {".", false}, // its only literal: the part separator
	"jwt_token":                      {"eyJ", false},
	"supabase_secret_key":            {"sb_secret_", false},
	"supabase_publishable_key":       {"sb_publishable_", false},
	"database_url_with_credentials":  {"databa", true}, // not "database": (?i)s also matches U+017F
	"authorization_bearer_hardcoded": {"Authorization", true},
	"private_key_pem":                {"-----BEGIN", false},
	"stripe_webhook_secret":          {"whsec_", false},
	// The payment names: a part of each name with no s or k, the
	// letters (?i) also matches outside ASCII (U+017F, U+212A).
	"paypal_key_by_name":      {"PAYPAL_", true},
	"adyen_key_by_name":       {"ADYEN_API_", true},
	"square_key_by_name":      {"QUARE_ACCE", true},
	"braintree_key_by_name":   {"BRAINTREE_", true},
	"aws_bedrock_key_by_name": {"_BEARER_TO", true},
}

// NewPattern constructs a Pattern from a pre-compiled regexp.
// Use this when compiling user-defined extra_secret_patterns from config.
func NewPattern(id, typ string, re *regexp.Regexp) Pattern {
	return Pattern{ID: id, Type: typ, re: re}
}

// SecretMatch records a single secret detected in scanned content.
// The full secret value is NEVER stored — only the redacted preview (invariant §3).
type SecretMatch struct {
	PatternID       string // Pattern.ID of the matching pattern
	Type            string // Pattern.Type
	RedactedPreview string // "XXXX ... XXXX" format (invariant §3)

	// Offset and Ref are set only by MatchRefs: the byte offset of the
	// match in the content, and what the identify function made of the
	// secret (its salted fingerprint), never the secret itself.
	Offset int
	Line   int
	Ref    *Ref

	// File is set by a caller that matched a commit's added lines: the file
	// the match is in.
	File string
}

// builtinSpecs is the authoritative list of built-in secret patterns.
// All regexes use RE2 syntax (Go regexp package). \b word boundaries are supported.
//
// Adding a new built-in pattern requires explicit owner approval per CLAUDE.md.
// Patterns are keyword-anchored where possible to reduce false-positive rate;
// high-entropy standalone tokens use structural anchors (prefix + length + suffix).
//
// Owner-approved 2026-05-22 (initial 4) + 2026-05-23 (expanded to full catalog).
// Patterns sourced from public token-format documentation.
var builtinSpecs = []struct {
	id, typ, expr string
}{
	// ---- AI providers -------------------------------------------------------
	{
		"anthropic_api_key",
		"Anthropic API key",
		`sk-ant-api03-[A-Za-z0-9_-]{93}-[A-Za-z0-9_-]{10,}AA`,
	},
	{
		"openai_project_key",
		"OpenAI project API key",
		`\bsk-proj-[A-Za-z0-9_-]{48,}\b`,
	},
	{
		// Classic OpenAI key: sk- + 20 alphanum + literal "T3BlbkFJ" (base64 of "OpenAI") + 20 alphanum.
		"openai_api_key",
		"OpenAI API key (classic)",
		`\bsk-[A-Za-z0-9]{20}T3BlbkFJ[A-Za-z0-9]{20}\b`,
	},
	{
		"openrouter_api_key",
		"OpenRouter API key",
		`\bsk-or-v1-[A-Za-z0-9]{64}\b`,
	},
	// Google API keys, used for the Gemini API among others. Shape from
	// Google's own example on https://docs.cloud.google.com/docs/authentication/api-keys
	// («API key components», read 2026-11-28): «The API key string is an
	// encrypted string, for example, AIzaSyDaGmWKa4JsXZ-HjGw7ISLn_3namBGewQe»:
	// "AIza" and 35 characters of [A-Za-z0-9_-], 39 in all. No closing \b: a
	// key may end in "-", and the match must be the key alone, because the
	// preview and the fingerprint are taken from it.
	{
		"google_api_key",
		"Google API key",
		`\bAIza[0-9A-Za-z_-]{35}`,
	},

	// ---- Source-control / VCS tokens ----------------------------------------
	{
		"github_pat_fine_grained",
		"GitHub fine-grained personal access token",
		`github_pat_[A-Za-z0-9_]{70,}`,
	},
	{
		"github_pat_classic",
		"GitHub classic personal access token",
		`\bghp_[A-Za-z0-9]{36}\b`,
	},
	// gho_ and ghu_ (BV-34): same body as ghp_, prefix changed. Source:
	// https://github.blog/security/behind-githubs-new-authentication-token-formats/
	// "gho for OAuth access tokens", "ghu for GitHub user-to-server tokens",
	// "all without changing the token length", "A 32 bit checksum in the
	// last 6 digits of each token".
	{
		"github_oauth_token",
		"GitHub OAuth access token",
		`\bgho_[A-Za-z0-9]{36}\b`,
	},
	{
		"github_user_to_server_token",
		"GitHub user-to-server token",
		`\bghu_[A-Za-z0-9]{36}\b`,
	},

	// ---- Package registries ------------------------------------------------
	// npm_ (BV-34). Source:
	// https://github.blog/security/announcing-npms-new-access-token-format
	// "access tokens now start with an identifiable prefix: npm", "the
	// delimiter following after is no longer a - but an underscore _",
	// "raising the entropy from 128 to 178", "The last six characters of the
	// tokens consist of CRC32 checksum, which is encoded in our Base62
	// implementation". Body: 178 bits / log2(62) ≈ 29.9 → 30 Base62
	// characters, plus 6 of checksum = 36. Consistent with the npm_ prefix of
	// the truncated example in npm 10.9.4's docs (npm-token.md).
	{
		"npm_access_token",
		"npm access token",
		`\bnpm_[A-Za-z0-9]{36}\b`,
	},

	// ---- Cloud / infrastructure tokens --------------------------------------
	{
		"railway_api_token",
		"Railway API token",
		`(?i)RAILWAY_TOKEN\s*[=:]\s*["']?[A-Za-z0-9_-]{40,}`,
	},
	{
		// AKIA = long-term IAM access key; ASIA = STS temporary key.
		"aws_access_key_id",
		"AWS access key ID",
		`\bAKIA[A-Z0-9]{16}\b`,
	},
	{
		"aws_temp_access_key",
		"AWS temporary access key ID (STS)",
		`\bASIA[A-Z0-9]{16}\b`,
	},

	// ---- Payment providers --------------------------------------------------
	{
		"stripe_secret_key",
		"Stripe secret key",
		`\bsk_live_[A-Za-z0-9]{24,}\b`,
	},
	{
		"stripe_restricted_key",
		"Stripe restricted key",
		`\brk_live_[A-Za-z0-9]{24,}\b`,
	},

	{
		// Stripe's webhook signing secret, whsec_ and its body
		// (docs.stripe.com/webhooks, «Verify webhook signatures»). Class
		// medium: it signs the events Stripe sends, it does not move money.
		"stripe_webhook_secret",
		"Stripe webhook secret",
		`\bwhsec_[A-Za-z0-9]{24,}\b`,
	},
	// Payment keys known by the variable's exact name (AP-10 Anexo 1, point
	// 3): these gateways publish no prefix. Until 0.23 the name was only
	// checked where a value sits under its variable (agent configuration,
	// .env files); as a pattern it is also found in files tracked by git and
	// in their history. The value is the secret, as graph.PaymentKeyByName
	// takes it; ${…} and other references do not match.
	{
		"paypal_key_by_name",
		"PayPal secret",
		`(?i)\b(?:PAYPAL_CLIENT_SECRET|PAYPAL_SECRET)\s*[=:]\s*["']?[A-Za-z0-9_+/=.-]{8,}`,
	},
	{
		"adyen_key_by_name",
		"Adyen API key",
		`(?i)\bADYEN_API_KEY\s*[=:]\s*["']?[A-Za-z0-9_+/=.-]{8,}`,
	},
	{
		"square_key_by_name",
		"Square access token",
		`(?i)\bSQUARE_ACCESS_TOKEN\s*[=:]\s*["']?[A-Za-z0-9_+/=.-]{8,}`,
	},
	{
		"braintree_key_by_name",
		"Braintree key",
		`(?i)\b(?:BRAINTREE_PRIVATE_KEY|BRAINTREE_ACCESS_TOKEN)\s*[=:]\s*["']?[A-Za-z0-9_+/=.$-]{8,}`,
	},
	{
		// An Amazon Bedrock API key, known by the variable the AWS SDKs read
		// it from. Its value can hold "&" (a short-term key carries a
		// signed request, ...&Version=1), so "&" is part of the value.
		"aws_bedrock_key_by_name",
		"Amazon Bedrock API key",
		`(?i)\bAWS_BEARER_TOKEN_BEDROCK\s*[=:]\s*["']?[A-Za-z0-9_+/=.&-]{8,}`,
	},

	// ---- Messaging / webhooks -----------------------------------------------
	{
		"slack_bot_token",
		"Slack bot token",
		`\bxoxb-[0-9]{8,12}-[0-9]{8,12}-[A-Za-z0-9]{24}\b`,
	},
	{
		"slack_webhook_url",
		"Slack incoming webhook URL",
		`hooks\.slack\.com/services/[A-Za-z0-9]+/[A-Za-z0-9]+/[A-Za-z0-9]+`,
	},
	{
		// BV-251 (CTO-53 §1.1 option C, signed 15-11): a Telegram bot token,
		// <bot id>:<35 characters starting with AA> (core.telegram.org/bots/api,
		// «Authorizing your bot»). Hermes Agent turns its Telegram platform on
		// from TELEGRAM_BOT_TOKEN in ~/.hermes/.env.
		"telegram_bot_token",
		"Telegram bot token",
		`\b[0-9]{8,10}:AA[A-Za-z0-9_-]{33}\b`,
	},
	{
		// BV-251 (CTO-53 §1.1 option C): a Discord bot token, three base64url
		// parts: the bot id, a timestamp and the HMAC.
		"discord_bot_token",
		"Discord bot token",
		`\b[MNO][A-Za-z0-9_-]{23,25}\.[A-Za-z0-9_-]{6}\.[A-Za-z0-9_-]{27,38}\b`,
	},

	// ---- JWT / Supabase ------------------------------------------------------
	{
		// JWT three-part base64url structure. Covers Supabase anon/service-role keys,
		// which are JWTs with the "eyJ" header prefix on every segment boundary.
		"jwt_token",
		"JWT token (includes Supabase anon/service-role keys)",
		`eyJ[A-Za-z0-9_-]{10,}\.eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}`,
	},
	{
		// Supabase opaque API keys (2025 format): prefix + 22 base64url chars +
		// "_" + 8 base64url checksum chars. Format per the official docs
		// (https://supabase.com/docs/guides/self-hosting/self-hosted-auth-keys,
		// "sb_secret_<22-char-random>_<8-char-checksum>", same format as the
		// platform) and Supabase's generator generateOpaqueKey in
		// https://github.com/supabase/supabase/blob/master/docker/utils/add-new-auth-keys.sh
		// (randomBytes(17).toString("base64url").slice(0, 22); checksum is
		// sha256(...).digest("base64url").slice(0, 8)).
		// Owner-approved 2026-10-22 (BV-14).
		"supabase_secret_key",
		"Supabase secret API key",
		`\bsb_secret_[A-Za-z0-9_-]{22}_[A-Za-z0-9_-]{8}`,
	},
	{
		// Supabase publishable API key: same format and sources as above.
		"supabase_publishable_key",
		"Supabase publishable API key",
		`\bsb_publishable_[A-Za-z0-9_-]{22}_[A-Za-z0-9_-]{8}`,
	},

	// ---- Database connection strings -----------------------------------------
	{
		// Matches DATABASE_URL= (or DATABASE_URL:) followed by a scheme://user:pass@...
		// Pattern ends at "@" — captures the credential segment without the host/db.
		"database_url_with_credentials",
		"Database URL with embedded credentials",
		`(?i)\bdatabase_url\s*[=:]\s*["']?(?:postgres(?:ql)?|mysql|mongodb(?:\+srv)?|redis|mariadb|cockroachdb)://[^:@\s]+:[^@\s]+@`,
	},

	// ---- HTTP authorization --------------------------------------------------
	{
		// Catches hardcoded Bearer tokens in source files, config, or shell scripts.
		"authorization_bearer_hardcoded",
		"Hardcoded Authorization Bearer token",
		`(?i)Authorization[\s:=]+["']?Bearer\s+[A-Za-z0-9_.-]{16,}`,
	},

	// ---- Private key material -----------------------------------------------
	{
		// Matches the PEM header line for any private key type.
		// The pattern intentionally stops at the closing dashes — it does not read
		// the base64 body — which is sufficient to flag the file for review.
		"private_key_pem",
		"PEM-encoded private key",
		`-----BEGIN\s+(?:RSA\s+|EC\s+|DSA\s+|OPENSSH\s+|ENCRYPTED\s+)?PRIVATE\s+KEY-----`,
	},

	// ---- Wallet keys -----------------------------------------------
	{
		// A Bitcoin private key in WIF: 51 characters from 5, or 52 from K or
		// L (bitcoin/bitcoin src/key_io.cpp). Counted only when its
		// base58check checksum holds (validWIF).
		"wallet_wif_key",
		"wallet private key",
		`\b[5KL][1-9A-HJ-NP-Za-km-z]{50,51}\b`,
	},
	{
		// 64 hex characters (with or without 0x) only under a variable named
		// PRIVATE_KEY, *_PRIVATE_KEY, WALLET_KEY, MNEMONIC, SEED_PHRASE or
		// SEED: without the name, that shape is any SHA-256.
		"wallet_hex_key_by_name",
		"wallet private key",
		`(?i)\b(?:[A-Za-z0-9_]*_PRIVATE_KEY|PRIVATE_KEY|WALLET_KEY|MNEMONIC|SEED_PHRASE|SEED)\s*[=:]\s*["']?(?:0x)?[0-9A-Fa-f]{64}\b`,
	},
	{
		// A BIP-39 recovery phrase only under a variable named MNEMONIC,
		// SEED_PHRASE or SEED: 12 to 24 words, counted only when they are
		// all in the English list and the checksum holds (validMnemonic).
		"wallet_recovery_phrase",
		"wallet recovery phrase",
		`(?i)\b(?:MNEMONIC|SEED_PHRASE|SEED)\s*[=:]\s*["']?[a-z]{3,8}(?:[ \t]+[a-z]{3,8}){11,23}`,
	},
}

// builtinValidators are the checks some built-in patterns' matches must pass
// (Pattern.valid).
var builtinValidators = map[string]func(string) bool{
	"wallet_wif_key":         validWIF,
	"wallet_recovery_phrase": validMnemonic,
}

// cachedBuiltin is lazily compiled once on first call to BuiltinPatterns.
var cachedBuiltin []Pattern

// BuiltinPatterns returns a copy of the compiled built-in pattern slice.
// Safe to call from multiple goroutines; the underlying slice is read-only after init.
func BuiltinPatterns() []Pattern {
	if cachedBuiltin == nil {
		cachedBuiltin = compileSpecs(builtinSpecs)
	}
	out := make([]Pattern, len(cachedBuiltin))
	copy(out, cachedBuiltin)
	return out
}

func compileSpecs(specs []struct{ id, typ, expr string }) []Pattern {
	out := make([]Pattern, 0, len(specs))
	for _, s := range specs {
		out = append(out, Pattern{
			ID:    s.id,
			Type:  s.typ,
			re:    regexp.MustCompile(s.expr),
			pre:   builtinPrefilters[s.id],
			shape: builtinShapes[s.id],
			valid: builtinValidators[s.id],
		})
	}
	return out
}

// builtinShapes are the further necessary conditions of some built-in
// patterns (prefilter.shape).
var builtinShapes = map[string]func([]byte) bool{
	"discord_bot_token": discordShape,
	// Its literal Bearer, in any case (no letter of it folds outside ASCII).
	"authorization_bearer_hardcoded": func(c []byte) bool { return containsFoldASCII(c, "Bearer") },
	// Its literals _url, in any case (no letter of it folds outside ASCII;
	// "database" has an s, which also matches U+017F), and ://.
	"database_url_with_credentials": func(c []byte) bool {
		return bytes.Contains(c, []byte("://")) && containsFoldASCII(c, "_url")
	},
	// The wallet keys have no literal every match contains; their
	// shapes are what every match has: 51 base58 characters in a row, 64 hex
	// characters in a row, or the name MNEMONIC or SEED ("eed": the s of
	// "seed" also matches U+017F).
	"wallet_wif_key":         func(c []byte) bool { return runOf(c, 51, isBase58) },
	"wallet_hex_key_by_name": func(c []byte) bool { return runOf(c, 64, isHex) },
	"wallet_recovery_phrase": func(c []byte) bool {
		return containsFoldASCII(c, "mnemonic") || containsFoldASCII(c, "eed")
	},
}

// runOf reports whether content has n or more consecutive bytes for which in
// is true.
func runOf(content []byte, n int, in func(byte) bool) bool {
	run := 0
	for _, c := range content {
		if !in(c) {
			run = 0
			continue
		}
		if run++; run >= n {
			return true
		}
	}
	return false
}

func isBase58(c byte) bool { return c < 128 && strings.IndexByte(base58Alphabet, c) >= 0 }

func isHex(c byte) bool { return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F' }

// isB64URL reports a byte of [A-Za-z0-9_-], the alphabet of the parts of a
// Discord bot token.
func isB64URL(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-'
}

// discordShape reports whether content has the shape every match of
// discord_bot_token has around its first dot: at least 24 characters of
// [A-Za-z0-9_-] right before it ([MNO] and 23 to 25 more), then exactly 6
// of them, a second dot, and at least 27 of them. A file without it cannot
// match, so the regex is not run on it.
func discordShape(content []byte) bool {
	n := len(content)
	for i := 0; i < n; {
		k := bytes.IndexByte(content[i:], '.')
		if k < 0 {
			return false
		}
		dot := i + k
		i = dot + 1
		// The second dot, 7 bytes on, with 6 of the alphabet between.
		if dot+8+27 > n || content[dot+7] != '.' {
			continue
		}
		six := true
		for j := dot + 1; j < dot+7; j++ {
			if !isB64URL(content[j]) {
				six = false
				break
			}
		}
		if !six || dot < 24 {
			continue
		}
		before := true
		for j := dot - 24; j < dot; j++ {
			if !isB64URL(content[j]) {
				before = false
				break
			}
		}
		if !before {
			continue
		}
		after := true
		for j := dot + 8; j < dot+8+27; j++ {
			if !isB64URL(content[j]) {
				after = false
				break
			}
		}
		if after {
			return true
		}
	}
	return false
}

// Match scans content for every pattern in patterns and returns all matches.
// Call with append(BuiltinPatterns(), extraPatterns...) to include user patterns.
//
// Each matched token is immediately redacted — the raw value is never stored.
// One SecretMatch is returned per occurrence; the same token can match multiple patterns.
func Match(content []byte, patterns []Pattern) []SecretMatch {
	return MatchTimed(content, patterns, nil)
}

// MatchTimed is Match that also adds to perPattern the time each pattern
// took (prefilter and regex), keyed by pattern ID, when perPattern is not
// nil. For the run log (BV-35).
func MatchTimed(content []byte, patterns []Pattern, perPattern map[string]time.Duration) []SecretMatch {
	return matchAll(content, patterns, perPattern, nil)
}

func matchAll(content []byte, patterns []Pattern, perPattern map[string]time.Duration, identify Identify) []SecretMatch {
	var results []SecretMatch
	for _, p := range patterns {
		var start time.Time
		if perPattern != nil {
			start = time.Now()
		}
		if !p.admits(content) {
			if perPattern != nil {
				perPattern[p.ID] += time.Since(start)
			}
			continue // no match is possible without the literal
		}
		found := p.re.FindAllIndex(content, -1)
		if perPattern != nil {
			perPattern[p.ID] += time.Since(start)
		}
		for _, loc := range found {
			secret := contentSpan(p.ID, content, loc[0], loc[1])
			if !p.accepts(secret) {
				continue // a WIF key or a phrase whose checksum fails
			}
			m := SecretMatch{
				PatternID:       p.ID,
				Type:            p.Type,
				RedactedPreview: Redact(string(content[loc[0]:loc[1]])),
			}
			if identify != nil {
				m.Offset = loc[0]
				m.Line = 1 + bytes.Count(content[:loc[0]], []byte("\n"))
				if secret != "" {
					host := ""
					if p.ID == "database_url_with_credentials" {
						host = DBHostAfter(string(content), loc[1])
					}
					r := identify(p.ID, secret, host)
					m.Ref = &r
				}
			}
			results = append(results, m)
		}
	}
	return results
}

// Classify returns the first pattern, in the order of patterns, that matches
// anywhere in value, together with the matched text. Call it with
// BuiltinPatterns() to use the built-in order.
//
// The returned matched string is the secret in clear: it must never be
// logged or persisted. Use it only to compute a fingerprint.
func Classify(value string, patterns []Pattern) (patternID, matched string, ok bool) {
	for _, p := range patterns {
		for _, loc := range p.re.FindAllStringIndex(value, -1) {
			if m := value[loc[0]:loc[1]]; p.accepts(contentSpan(p.ID, []byte(value), loc[0], loc[1])) {
				return p.ID, m, true
			}
		}
	}
	return "", "", false
}

// RedactMatches returns s with every match of patterns replaced by its
// Redact preview, applied pattern by pattern in order. Use it to keep text
// that may embed a secret, such as a permission rule; the secret itself never
// survives.
func RedactMatches(s string, patterns []Pattern) string {
	for _, p := range patterns {
		s = p.re.ReplaceAllStringFunc(s, func(m string) string {
			if !p.accepts(contentSpan(p.ID, []byte(m), 0, len(m))) {
				return m
			}
			return Redact(m)
		})
	}
	return s
}

// Redact returns a privacy-safe preview: first 4 chars + " ... " + last 4 chars.
// If the value is shorter than 8 characters it is fully masked as "****".
// A wallet recovery phrase (twelve or more words of the BIP-39 English list,
// after a variable's name if there is one) shows no character at all, only
// its number of words (SeedPreview): four letters are enough to know a word
// of that list.
//
// This implements invariant §3: the full secret value must never appear in
// any report, log, or state file. Tested in patterns_test.go.
func Redact(value string) string {
	if n, ok := seedWords(value); ok {
		return SeedPreview(n)
	}
	if len(value) < 8 {
		return "****"
	}
	return value[:4] + " ... " + value[len(value)-4:]
}
