package trust_test

import (
	"html"
	"strings"
	"testing"
	"time"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/finding"
	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/pipeline"
	"github.com/qtorb/rosmarops/internal/platform"
	"github.com/qtorb/rosmarops/internal/report"
	"github.com/qtorb/rosmarops/internal/rules"
	"github.com/qtorb/rosmarops/internal/scan/secrets"
)

// fakeBedrockKey is a made-up Amazon Bedrock API key. A short-term key carries
// a signed request, so its value holds "&": the test makes sure the whole
// value is taken, and that only its first and last four characters are shown.
var fakeBedrockKey = "ABSK" + "madeUpBedrockKey" + strings.Repeat("B", 12) + "&Version=1"

// An Amazon Bedrock key in a project's .env is a model key of the service
// aws_bedrock: a finding on it, «Your Amazon Bedrock key» in the HTML report
// with the model keys' impact, and never its value.
func TestBV353BedrockKeyInEnv(t *testing.T) {
	user := platform.ClaudeSettingsFile{Scope: platform.MCPScopeUser, ConfigPath: fcClaudeDir + "/settings.json", ConfigDir: fcClaudeDir, Status: platform.MCPSourceRead}
	settings := r2Settings(user)
	g := r2Assemble(t, pipeline.Input{
		Settings:     settings,
		CredFiles:    platform.CredentialFileScan{Entries: []platform.CredentialEntry{{Path: fcRepo + "/.env", Line: 1, Key: "AWS_BEARER_TOKEN_BEDROCK", Value: secrets.NewSecretValue(fakeBedrockKey)}}},
		Instructions: platform.InstructionScan{Files: r2Instr("claude-code", fcClaudeDir)},
	})
	for _, n := range g.Nodes {
		if n.Kind == graph.KindCredential && n.Service == "aws_bedrock" {
			if n.Type != graph.CredentialAPIKey {
				t.Errorf("type %q, want api_key", n.Type)
			}
			if c := rules.ClassOf(n, ""); c != rules.ClassMedium {
				t.Errorf("class %q, want medium like the other model keys", c)
			}
		}
	}
	v := r2BuildV2(t, &g, &settings, nil)
	found := false
	for _, f := range v.Findings {
		if f.Params.Service == "aws_bedrock" && (f.Rule == rules.RuleCredReadable || f.Rule == rules.RuleCredReadAndSend) {
			found = true
		}
	}
	if !found {
		t.Fatal("no finding of the Amazon Bedrock key")
	}
	for lang, want := range map[string][2]string{
		"es": {"Tu clave de Amazon Bedrock", "Con ella alguien puede gastar a tu cuenta."},
		"en": {"Your Amazon Bedrock key", "With it anyone can spend on your account."},
	} {
		cat, err := catalog.Load(lang)
		if err != nil {
			t.Fatal(err)
		}
		if cat.Text("html.cred.aws_bedrock.name", nil) != want[0] || cat.Text("html.cred.model_api.impact", nil) != want[1] {
			t.Fatalf("%s: catalog texts %q %q", lang, cat.Text("html.cred.aws_bedrock.name", nil), cat.Text("html.cred.model_api.impact", nil))
		}
		page := report.RenderHTML(v, cat, fcHome, time.UTC)
		for _, s := range want {
			if !strings.Contains(page, html.EscapeString(s)) {
				t.Errorf("%s: the page lacks %q", lang, s)
			}
		}
		if strings.Contains(page, html.EscapeString(cat.Text("html.cred.generic.impact", nil))) {
			t.Errorf("%s: the Bedrock key still shows the generic impact", lang)
		}
		for _, part := range []string{fakeBedrockKey, html.EscapeString(fakeBedrockKey), "madeUpBedrockKey"} {
			if strings.Contains(page, part) {
				t.Errorf("%s: the page holds the key", lang)
			}
		}
	}
}

// An Amazon Bedrock key committed to git is a cred_in_git finding of the
// service aws_bedrock.
func TestBV353BedrockKeyInGit(t *testing.T) {
	user := platform.ClaudeSettingsFile{Scope: platform.MCPScopeUser, ConfigPath: fcClaudeDir + "/settings.json", ConfigDir: fcClaudeDir, Status: platform.MCPSourceRead}
	settings := r2Settings(user)
	cs := []finding.CommittedSecret{{
		PatternID: "aws_bedrock_key_by_name",
		Ref:       graph.Identifier(fcSalt)("aws_bedrock_key_by_name", fakeBedrockKey, ""),
		Repo:      fcRepo, Presence: finding.PresenceTracked,
		File: "deploy/.env", Line: 2,
		Commit: "0123456789abcdef0123456789abcdef01234567", HasRemote: true,
	}}
	g := r2Assemble(t, pipeline.Input{
		Settings:     settings,
		Repos:        graph.Repos{Findings: []finding.Finding{{ID: "secret:bedrock", Category: "secret_tracked", Committed: cs}}},
		Instructions: platform.InstructionScan{Files: r2Instr("claude-code", fcClaudeDir)},
	})
	v := r2BuildV2(t, &g, &settings, nil)
	found := false
	for _, f := range v.Findings {
		if f.Rule == rules.RuleCredInGit && f.Params.Service == "aws_bedrock" {
			found = true
		}
	}
	if !found {
		t.Fatal("no cred_in_git finding of the Amazon Bedrock key")
	}
}

// The pattern needs the exact variable name and takes the whole value, "&"
// included, without the name: that value is what is fingerprinted and
// shown, as its first four, « ... » and its last four.
func TestBV353BedrockPattern(t *testing.T) {
	patterns := secrets.BuiltinPatterns()
	match := func(s string) []string {
		var out []string
		identify := func(patternID, secret, _ string) secrets.Ref {
			if patternID == "aws_bedrock_key_by_name" {
				out = append(out, secret)
			}
			return secrets.Ref{Fingerprint: "fp"}
		}
		secrets.MatchRefs([]byte(s), patterns, nil, identify)
		return out
	}
	for _, s := range []string{
		"AWS_BEARER_TOKEN_BEDROCK=" + fakeBedrockKey,
		"export AWS_BEARER_TOKEN_BEDROCK=\"" + fakeBedrockKey + "\"",
		"aws_bearer_token_bedrock: '" + fakeBedrockKey + "'",
	} {
		m := match(s)
		if len(m) != 1 || m[0] != fakeBedrockKey {
			t.Errorf("%q: %q, want the whole key once", s, m)
			continue
		}
		if p := secrets.Redact(m[0]); p != "ABSK ... on=1" {
			t.Errorf("%q: preview %q, want «ABSK ... on=1»", s, p)
		}
	}
	for _, s := range []string{
		"AWS_BEARER_TOKEN=" + fakeBedrockKey,              // another variable
		"MY_AWS_BEARER_TOKEN_BEDROCK_X=" + fakeBedrockKey, // inside a longer name
		"AWS_BEARER_TOKEN_BEDROCK=short",                  // too short to be a key
	} {
		if m := match(s); len(m) != 0 {
			t.Errorf("%q is not a Bedrock key: %q", s, m)
		}
	}
	// A key in a .env read by name is classified the same way.
	id, secret, ok := secrets.ClassifyEnv("AWS_BEARER_TOKEN_BEDROCK", secrets.NewSecretValue(fakeBedrockKey), patterns)
	if !ok || id != "aws_bedrock_key_by_name" || secret != fakeBedrockKey {
		t.Errorf("ClassifyEnv: %q ok=%v, whole value %v", id, ok, secret == fakeBedrockKey)
	}
}
