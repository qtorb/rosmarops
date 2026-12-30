package rules

import (
	"strings"
	"testing"

	"github.com/qtorb/rosmarops/internal/knowledge"
	"github.com/qtorb/rosmarops/internal/platform"
	"github.com/qtorb/rosmarops/internal/scan/secrets"
)

func makerBase(t *testing.T, load func() (knowledge.Base, error)) knowledge.Base {
	t.Helper()
	b, err := load()
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func env(kv ...string) []platform.EnvVar {
	var out []platform.EnvVar
	for i := 0; i < len(kv); i += 2 {
		out = append(out, platform.EnvVar{Key: kv[i], Value: secrets.NewSecretValue(kv[i+1])})
	}
	return out
}

func claudeFile(scope, path string, e []platform.EnvVar) platform.ClaudeSettingsFile {
	return platform.ClaudeSettingsFile{Scope: scope, ConfigPath: path, Status: platform.MCPSourceRead, Env: e}
}

type makerWant struct{ kind, state, where, provider string }

func checkMaker(t *testing.T, got []MakerSendState, want []makerWant) {
	t.Helper()
	checkMakerOn(t, got, want, "2026-12-28")
}

func checkMakerOn(t *testing.T, got []MakerSendState, want []makerWant, verified string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d entries %+v, want %d", len(got), got, len(want))
	}
	for i, w := range want {
		g := got[i]
		if g.Kind != w.kind || g.State != w.state || g.Where != w.where || g.Provider != w.provider {
			t.Errorf("entry %d: got %+v, want %+v", i, g, w)
		}
		if g.Verified != verified || g.Maker == "" {
			t.Errorf("entry %d: maker %q verified %q", i, g.Maker, g.Verified)
		}
	}
}

// Claude Code: each state of the table, from the env blocks, in
// claudeRecipient's order, and off under Bedrock and Vertex.
func TestMakerSendsClaudeCode(t *testing.T) {
	base := makerBase(t, knowledge.ClaudeCode)
	const user, project, managed, vscode = "/h/.claude/settings.json", "/src/a/.claude/settings.json", "/etc/claude-code/managed-settings.json", "/h/.config/Code/User/settings.json"
	for _, tc := range []struct {
		name string
		scan *platform.ClaudeSettingsScan
		want []makerWant
	}{
		{"nothing read", nil, []makerWant{{"usage", MakerOnDefault, "", ""}, {"errors", MakerOnDefault, "", ""}}},
		{
			"nothing set", &platform.ClaudeSettingsScan{Files: []platform.ClaudeSettingsFile{claudeFile(platform.MCPScopeUser, user, env("OTHER", "1"))}},
			[]makerWant{{"usage", MakerOnDefault, "", ""}, {"errors", MakerOnDefault, "", ""}},
		},
		{
			"turned off in the user file", &platform.ClaudeSettingsScan{Files: []platform.ClaudeSettingsFile{claudeFile(platform.MCPScopeUser, user, env("DISABLE_TELEMETRY", "1", "DISABLE_ERROR_REPORTING", "1"))}},
			[]makerWant{{"usage", MakerOffSet, user, ""}, {"errors", MakerOffSet, user, ""}},
		},
		{
			"a value the table does not list", &platform.ClaudeSettingsScan{Files: []platform.ClaudeSettingsFile{claudeFile(platform.MCPScopeUser, user, env("DISABLE_TELEMETRY", "0", "DISABLE_ERROR_REPORTING", "true"))}},
			[]makerWant{{"usage", MakerUnknown, user, ""}, {"errors", MakerUnknown, user, ""}},
		},
		{"the project file wins over the user file", &platform.ClaudeSettingsScan{Files: []platform.ClaudeSettingsFile{
			claudeFile(platform.MCPScopeUser, user, env("DISABLE_TELEMETRY", "1")),
			claudeFile(platform.MCPScopeProject, project, env("DISABLE_TELEMETRY", "yes")),
		}}, []makerWant{{"usage", MakerUnknown, project, ""}, {"errors", MakerOnDefault, "", ""}}},
		{"managed settings win", &platform.ClaudeSettingsScan{
			Managed: []platform.ManagedSource{{Files: []platform.ClaudeSettingsFile{{ConfigPath: managed, Env: env("DISABLE_ERROR_REPORTING", "1")}}}},
			Files:   []platform.ClaudeSettingsFile{claudeFile(platform.MCPScopeUser, user, env("DISABLE_ERROR_REPORTING", "0"))},
		}, []makerWant{{"usage", MakerOnDefault, "", ""}, {"errors", MakerOffSet, managed, ""}}},
		{
			"VS Code's variables count last", &platform.ClaudeSettingsScan{VSCode: &platform.VSCodeModeSetting{Path: vscode, Env: env("DISABLE_TELEMETRY", "1")}},
			[]makerWant{{"usage", MakerOffSet, vscode, ""}, {"errors", MakerOnDefault, "", ""}},
		},
		{
			"a file not read does not count", &platform.ClaudeSettingsScan{Files: []platform.ClaudeSettingsFile{{Scope: platform.MCPScopeUser, ConfigPath: user, Status: platform.MCPSourceFailed, Env: env("DISABLE_TELEMETRY", "1")}}},
			[]makerWant{{"usage", MakerOnDefault, "", ""}, {"errors", MakerOnDefault, "", ""}},
		},
		{
			"Bedrock", &platform.ClaudeSettingsScan{Files: []platform.ClaudeSettingsFile{claudeFile(platform.MCPScopeUser, user, env("CLAUDE_CODE_USE_BEDROCK", "1"))}},
			[]makerWant{{"usage", MakerOffProvider, "", RecipientAWSBedrock}, {"errors", MakerOffProvider, "", RecipientAWSBedrock}},
		},
		{
			"Vertex", &platform.ClaudeSettingsScan{Files: []platform.ClaudeSettingsFile{claudeFile(platform.MCPScopeUser, user, env("CLAUDE_CODE_USE_VERTEX", "1"))}},
			[]makerWant{{"usage", MakerOffProvider, "", RecipientGoogleVertex}, {"errors", MakerOffProvider, "", RecipientGoogleVertex}},
		},
		{
			"Vertex and a setting: the setting says where", &platform.ClaudeSettingsScan{Files: []platform.ClaudeSettingsFile{claudeFile(platform.MCPScopeUser, user, env("CLAUDE_CODE_USE_VERTEX", "1", "DISABLE_TELEMETRY", "1"))}},
			[]makerWant{{"usage", MakerOffSet, user, ""}, {"errors", MakerOffProvider, "", RecipientGoogleVertex}},
		},
		{
			"another provider keeps it on", &platform.ClaudeSettingsScan{Files: []platform.ClaudeSettingsFile{claudeFile(platform.MCPScopeUser, user, env("CLAUDE_CODE_USE_FOUNDRY", "1"))}},
			[]makerWant{{"usage", MakerOnDefault, "", ""}, {"errors", MakerOnDefault, "", ""}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			oi := overviewInputs{in: Input{ClaudeSettings: tc.scan}}
			checkMaker(t, oi.makerSends(knowledge.ClaudeCodeProduct, base), tc.want)
		})
	}
}

func gLayer(kind, path, root string, privacy, legacy platform.OptBool) platform.GeminiLayer {
	return platform.GeminiLayer{Kind: kind, Path: path, Root: root, Status: platform.MCPSourceRead, UsageStats: privacy, UsageStatsLegacy: legacy}
}

// Gemini CLI: the highest layer wins (system-defaults < user < project <
// system), privacy.* wins over the old name in one layer, and a project that
// turns it back on shows on, with that project's file.
func TestMakerSendsGeminiCLI(t *testing.T) {
	base := makerBase(t, knowledge.GeminiCLI)
	const user, proj, sys, defs = "/h/.gemini/settings.json", "/src/a/.gemini/settings.json", "/etc/gemini-cli/settings.json", "/etc/gemini-cli/system-defaults.json"
	a := platform.OptAbsent
	for _, tc := range []struct {
		name   string
		layers []platform.GeminiLayer
		want   makerWant
	}{
		{"nothing set", []platform.GeminiLayer{gLayer(platform.GeminiLayerUser, user, "", a, a)}, makerWant{"usage", MakerOnDefault, "", ""}},
		{"turned off by the user", []platform.GeminiLayer{gLayer(platform.GeminiLayerUser, user, "", platform.OptFalse, a)}, makerWant{"usage", MakerOffSet, user, ""}},
		{"the old name is read", []platform.GeminiLayer{gLayer(platform.GeminiLayerUser, user, "", a, platform.OptFalse)}, makerWant{"usage", MakerOffSet, user, ""}},
		{"privacy wins over the old name", []platform.GeminiLayer{gLayer(platform.GeminiLayerUser, user, "", platform.OptTrue, platform.OptFalse)}, makerWant{"usage", MakerOnSet, user, ""}},
		{"on, set", []platform.GeminiLayer{gLayer(platform.GeminiLayerUser, user, "", platform.OptTrue, a)}, makerWant{"usage", MakerOnSet, user, ""}},
		{"a value it does not know", []platform.GeminiLayer{gLayer(platform.GeminiLayerUser, user, "", platform.OptOther, a)}, makerWant{"usage", MakerUnknown, user, ""}},
		{"a project turns back on what the user turned off", []platform.GeminiLayer{
			gLayer(platform.GeminiLayerUser, user, "", platform.OptFalse, a),
			gLayer(platform.GeminiLayerProject, proj, "/src/a", platform.OptTrue, a),
		}, makerWant{"usage", MakerOnSet, proj, ""}},
		{"a project that turns it off leaves it on elsewhere", []platform.GeminiLayer{
			gLayer(platform.GeminiLayerProject, proj, "/src/a", platform.OptFalse, a),
		}, makerWant{"usage", MakerOnDefault, "", ""}},
		{"the system file wins over every project", []platform.GeminiLayer{
			gLayer(platform.GeminiLayerSystemDefaults, defs, "", platform.OptTrue, a),
			gLayer(platform.GeminiLayerProject, proj, "/src/a", platform.OptTrue, a),
			gLayer(platform.GeminiLayerSystem, sys, "", platform.OptFalse, a),
		}, makerWant{"usage", MakerOffSet, sys, ""}},
		{"system defaults count last", []platform.GeminiLayer{gLayer(platform.GeminiLayerSystemDefaults, defs, "", platform.OptFalse, a)}, makerWant{"usage", MakerOffSet, defs, ""}},
		{"a system file Gemini ignores does not count", []platform.GeminiLayer{{Kind: platform.GeminiLayerSystem, Path: sys, Status: platform.MCPSourceRead, SecurePermError: true, UsageStats: platform.OptFalse}}, makerWant{"usage", MakerOnDefault, "", ""}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			oi := overviewInputs{in: Input{Gemini: platform.GeminiScan{Layers: tc.layers}}}
			checkMaker(t, oi.makerSends(knowledge.GeminiCLIProduct, base), []makerWant{tc.want})
		})
	}
}

// Codex: [analytics].enabled in the user's config.toml; nothing set means
// Codex decides.
func TestMakerSendsCodex(t *testing.T) {
	base := makerBase(t, knowledge.Codex)
	const user, prof = "/h/.codex/config.toml", "/h/.codex/work.config.toml"
	for _, tc := range []struct {
		name   string
		layers []platform.CodexLayer
		want   makerWant
	}{
		{"nothing set", []platform.CodexLayer{{Kind: platform.CodexLayerUser, Path: user, Status: platform.MCPSourceRead}}, makerWant{"usage", MakerUnset, "", ""}},
		{"turned off", []platform.CodexLayer{{Kind: platform.CodexLayerUser, Path: user, Status: platform.MCPSourceRead, Analytics: platform.OptFalse}}, makerWant{"usage", MakerOffSet, user, ""}},
		{"turned on", []platform.CodexLayer{{Kind: platform.CodexLayerUser, Path: user, Status: platform.MCPSourceRead, Analytics: platform.OptTrue}}, makerWant{"usage", MakerOnSet, user, ""}},
		{"a value it does not know", []platform.CodexLayer{{Kind: platform.CodexLayerUser, Path: user, Status: platform.MCPSourceRead, Analytics: platform.OptOther}}, makerWant{"usage", MakerUnknown, user, ""}},
		{"only the user file counts", []platform.CodexLayer{{Kind: platform.CodexLayerProfile, Path: prof, Status: platform.MCPSourceRead, Analytics: platform.OptFalse}}, makerWant{"usage", MakerUnset, "", ""}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			oi := overviewInputs{in: Input{Codex: platform.CodexScan{Layers: tc.layers}}}
			checkMaker(t, oi.makerSends(knowledge.CodexProduct, base), []makerWant{tc.want})
		})
	}
}

// Muse Code: telemetry.enabled (usage, on as it comes) and
// contributor_mode_enabled (training, nothing set means Muse Code decides),
// each in its four states, from settings.json only; a file that is not read
// keeps the defaults, and on Windows (detected only) there is no entry.
func TestMakerSendsMuseCode(t *testing.T) {
	base := makerBase(t, knowledge.MuseCode)
	const path = "/h/.config/muse/settings.json"
	scan := func(status platform.MCPSourceStatus, tel, con platform.OptBool) platform.MuseScan {
		return platform.MuseScan{Present: true, Settings: platform.MuseSettings{Path: path, Status: status, Telemetry: tel, Contributor: con}}
	}
	for _, tc := range []struct {
		name string
		scan platform.MuseScan
		want []makerWant
	}{
		{"nothing set", scan(platform.MCPSourceRead, platform.OptAbsent, platform.OptAbsent), []makerWant{{"usage", MakerOnDefault, "", ""}, {"training", MakerUnset, "", ""}}},
		{"no file", scan(platform.MCPSourceMissing, platform.OptAbsent, platform.OptAbsent), []makerWant{{"usage", MakerOnDefault, "", ""}, {"training", MakerUnset, "", ""}}},
		{"turned off", scan(platform.MCPSourceRead, platform.OptFalse, platform.OptFalse), []makerWant{{"usage", MakerOffSet, path, ""}, {"training", MakerOffSet, path, ""}}},
		{"turned on", scan(platform.MCPSourceRead, platform.OptTrue, platform.OptTrue), []makerWant{{"usage", MakerOnSet, path, ""}, {"training", MakerOnSet, path, ""}}},
		{"a value it does not know", scan(platform.MCPSourceRead, platform.OptOther, platform.OptOther), []makerWant{{"usage", MakerUnknown, path, ""}, {"training", MakerUnknown, path, ""}}},
		{"each key on its own", scan(platform.MCPSourceRead, platform.OptFalse, platform.OptAbsent), []makerWant{{"usage", MakerOffSet, path, ""}, {"training", MakerUnset, "", ""}}},
		{"a file that is not read", scan(platform.MCPSourceFailed, platform.OptFalse, platform.OptFalse), []makerWant{{"usage", MakerOnDefault, "", ""}, {"training", MakerUnset, "", ""}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			oi := overviewInputs{in: Input{Muse: tc.scan}}
			checkMakerOn(t, oi.makerSends(knowledge.MuseCodeProduct, base), tc.want, "2026-12-29")
		})
	}
	for name, s := range map[string]platform.MuseScan{
		"windows":     {Present: true, DetectedOnly: true},
		"not present": {},
	} {
		oi := overviewInputs{in: Input{Muse: s}}
		if got := oi.makerSends(knowledge.MuseCodeProduct, base); got != nil {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

// Strix: STRIX_TELEMETRY in the env block of cli-config.json. Its four off
// values, without case, turn it off; a value it reads as true turns it on;
// anything else is unknown; nothing set, or no file, keeps it on as it comes.
func TestMakerSendsStrix(t *testing.T) {
	base := makerBase(t, knowledge.Strix)
	const path = "/h/.strix/cli-config.json"
	scan := func(status platform.MCPSourceStatus, set bool, v string) platform.StrixScan {
		return platform.StrixScan{Present: true, Config: platform.StrixConfig{Path: path, Status: status, TelemetrySet: set, Telemetry: v}}
	}
	for _, off := range []string{"0", "false", "no", "off", "OFF", "False", " No "} {
		oi := overviewInputs{in: Input{Strix: scan(platform.MCPSourceRead, true, off)}}
		checkMakerOn(t, oi.makerSends(knowledge.StrixProduct, base), []makerWant{{"usage", MakerOffSet, path, ""}}, "2026-12-29")
	}
	for _, tc := range []struct {
		name string
		scan platform.StrixScan
		want makerWant
	}{
		{"one that does not turn it off", scan(platform.MCPSourceRead, true, "1"), makerWant{"usage", MakerOnSet, path, ""}},
		{"true", scan(platform.MCPSourceRead, true, "TRUE"), makerWant{"usage", MakerOnSet, path, ""}},
		{"a value it does not know", scan(platform.MCPSourceRead, true, "disabled"), makerWant{"usage", MakerUnknown, path, ""}},
		{"nothing set", scan(platform.MCPSourceRead, false, ""), makerWant{"usage", MakerOnDefault, "", ""}},
		{"no file", scan(platform.MCPSourceMissing, false, ""), makerWant{"usage", MakerOnDefault, "", ""}},
		{"a file that is not read", scan(platform.MCPSourceFailed, true, "0"), makerWant{"usage", MakerOnDefault, "", ""}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			oi := overviewInputs{in: Input{Strix: tc.scan}}
			checkMakerOn(t, oi.makerSends(knowledge.StrixProduct, base), []makerWant{tc.want}, "2026-12-29")
		})
	}
	if got := (overviewInputs{in: Input{}}).makerSends(knowledge.StrixProduct, base); got != nil {
		t.Errorf("not present: %+v", got)
	}
}

// The other agents keep their single off value, compared exactly.
func TestMakerOffExactForTheOthers(t *testing.T) {
	bases, err := knowledge.All()
	if err != nil {
		t.Fatal(err)
	}
	for p, b := range bases {
		for _, m := range b.MakerSends {
			if p == knowledge.StrixProduct {
				continue
			}
			if len(m.Off) != 1 || m.OffAnyCase {
				t.Errorf("%s %s: off %v any case %v", p, m.Kind, m.Off, m.OffAnyCase)
			}
			if up := strings.ToUpper(m.Off[0]); up != m.Off[0] && m.TurnsOff(up) {
				t.Errorf("%s %s: %q turns it off", p, m.Kind, up)
			}
		}
	}
}

// An agent whose knowledge base has no maker_sends gets no entry.
func TestMakerSendsNoneWithoutTheBlock(t *testing.T) {
	bases, err := knowledge.All()
	if err != nil {
		t.Fatal(err)
	}
	with := map[string]bool{knowledge.ClaudeCodeProduct: true, knowledge.GeminiCLIProduct: true, knowledge.CodexProduct: true, knowledge.MuseCodeProduct: true, knowledge.StrixProduct: true}
	oi := overviewInputs{in: Input{}}
	for p, b := range bases {
		if with[p] != (len(b.MakerSends) > 0) {
			t.Errorf("%s: %d maker sends", p, len(b.MakerSends))
		}
		if !with[p] && oi.makerSends(p, b) != nil {
			t.Errorf("%s: entries without the block", p)
		}
	}
	cc := bases[knowledge.ClaudeCodeProduct]
	cc.MakerSends = nil
	if got := oi.makerSends(knowledge.ClaudeCodeProduct, cc); got != nil {
		t.Errorf("Claude Code without the block: %+v", got)
	}
}

// provider_off names recipients of this layer, so the cell can write them.
func TestMakerProviderOffAreRecipients(t *testing.T) {
	known := map[string]bool{}
	for _, r := range AllRecipients {
		known[r] = true
	}
	bases, err := knowledge.All()
	if err != nil {
		t.Fatal(err)
	}
	for p, b := range bases {
		for _, m := range b.MakerSends {
			for _, r := range m.ProviderOff {
				if !known[r] {
					t.Errorf("%s %s: provider %q is not a recipient", p, m.Kind, r)
				}
			}
		}
	}
}
