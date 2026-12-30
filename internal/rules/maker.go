package rules

import (
	"strings"

	"github.com/qtorb/rosmarops/internal/knowledge"
	"github.com/qtorb/rosmarops/internal/platform"
)

// States of a MakerSendState: on as the agent comes and nothing set; on, or
// off, set in a settings file; off because of the model provider; nothing
// set and the documentation fixes no default; or set to a value the
// knowledge base does not list.
const (
	MakerOnDefault   = "on_default"
	MakerOnSet       = "on_set"
	MakerOffSet      = "off_set"
	MakerOffProvider = "off_provider"
	MakerUnset       = "unset"
	MakerUnknown     = "unknown"
)

// MakerSendState is one thing the agent sends to its maker and its state.
// Where is the settings file that decides it (on_set, off_set, unknown);
// Provider the recipient code that turns it off (off_provider).
type MakerSendState struct {
	Kind     string
	Maker    string
	State    string
	Where    string
	Provider string
	Verified string
}

// makerSends reads the state of each entry of the base's maker_sends from the
// settings the review already read: Claude Code's env blocks, Gemini CLI's
// settings.json layers, Codex's user config.toml, Muse Code's settings.json, Strix's
// cli-config.json. A value is compared and
// never kept. An agent whose base has no entry, or whose reader is not here,
// gets none.
func (oi overviewInputs) makerSends(product string, base knowledge.Base) []MakerSendState {
	var out []MakerSendState
	for _, m := range base.MakerSends {
		st := MakerSendState{Kind: m.Kind, Maker: m.Maker, Verified: m.Verified}
		switch product {
		case knowledge.ClaudeCodeProduct:
			st.State, st.Where, st.Provider = claudeMakerState(oi.in.ClaudeSettings, m)
		case knowledge.GeminiCLIProduct:
			st.State, st.Where = geminiMakerState(oi.in.Gemini, m)
		case knowledge.CodexProduct:
			st.State, st.Where = codexMakerState(oi.in.Codex, m)
		case knowledge.MuseCodeProduct:
			var ok bool
			if st.State, st.Where, ok = museMakerState(oi.in.Muse, m); !ok {
				continue
			}
		case knowledge.StrixProduct:
			var ok bool
			if st.State, st.Where, ok = strixMakerState(oi.in.Strix, m); !ok {
				continue
			}
		default:
			continue
		}
		out = append(out, st)
	}
	return out
}

// claudeMakerState: the first env block, by claudeRecipient's precedence,
// that has the variable decides; its documented value turns it off and any
// other is unknown. With no variable set, a model from a provider the
// documentation names keeps it off; otherwise it is on as it comes.
func claudeMakerState(scan *platform.ClaudeSettingsScan, m knowledge.MakerSend) (state, where, provider string) {
	for _, l := range claudeEnvLayers(scan) {
		for _, ev := range l.env {
			if ev.Key != m.Setting {
				continue
			}
			if m.TurnsOff(ev.Value.Reveal()) {
				return MakerOffSet, l.path, ""
			}
			return MakerUnknown, l.path, ""
		}
	}
	if r, ok := claudeRecipient(scan); ok {
		for _, p := range m.ProviderOff {
			if p == r {
				return MakerOffProvider, "", r
			}
		}
	}
	return defaultMakerState(m), "", ""
}

// geminiMakerState: Gemini CLI merges its layers, the highest winning
// (system-defaults < user < project < system), and in one layer
// privacy.usageStatisticsEnabled wins over the older root name. A project's
// file counts only inside that project, so each project and the folders
// outside any project are a separate place; the cell shows the place where
// it sends the most (on, then unknown, then off).
func geminiMakerState(scan platform.GeminiScan, m knowledge.MakerSend) (state, where string) {
	byKind := func(kind string) []platform.GeminiLayer {
		var out []platform.GeminiLayer
		for _, l := range scan.Layers {
			if l.Kind == kind && l.Status == platform.MCPSourceRead && !l.SecurePermError {
				out = append(out, l)
			}
		}
		return out
	}
	system, user, defaults := byKind(platform.GeminiLayerSystem), byKind(platform.GeminiLayerUser), byKind(platform.GeminiLayerSystemDefaults)
	places := [][]platform.GeminiLayer{concat(system, user, defaults)}
	for _, p := range byKind(platform.GeminiLayerProject) {
		places = append(places, concat(system, []platform.GeminiLayer{p}, user, defaults))
	}
	best, bestWhere, rank := "", "", -1
	for _, layers := range places {
		s, w := defaultMakerState(m), ""
		for _, l := range layers {
			v := l.UsageStats
			if v == platform.OptAbsent {
				v = l.UsageStatsLegacy
			}
			if v != platform.OptAbsent {
				s, w = optMakerState(v, m), l.Path
				break
			}
		}
		if r := makerRank[s]; r > rank {
			best, bestWhere, rank = s, w, r
		}
	}
	return best, bestWhere
}

// codexMakerState: [analytics].enabled in the user's config.toml.
func codexMakerState(scan platform.CodexScan, m knowledge.MakerSend) (state, where string) {
	for _, l := range scan.Layers {
		if l.Kind == platform.CodexLayerUser && l.Status == platform.MCPSourceRead && l.Analytics != platform.OptAbsent {
			return optMakerState(l.Analytics, m), l.Path
		}
	}
	return defaultMakerState(m), ""
}

// museMakerState: telemetry.enabled or contributor_mode_enabled in Muse
// Code's settings.json, the only file read for it (never an environment
// variable or a start option). On Windows Muse Code is only detected, so it
// gets no line (ok false).
func museMakerState(scan platform.MuseScan, m knowledge.MakerSend) (state, where string, ok bool) {
	if scan.DetectedOnly || !scan.Present {
		return "", "", false
	}
	s := scan.Settings
	if s.Status == platform.MCPSourceRead {
		v := s.Telemetry
		if m.Kind == knowledge.MakerSendTraining {
			v = s.Contributor
		}
		if v != platform.OptAbsent {
			return optMakerState(v, m), s.Path, true
		}
	}
	return defaultMakerState(m), "", true
}

// strixMakerState: STRIX_TELEMETRY in the env block of Strix's
// cli-config.json, the only place read for it (a variable set in the
// terminal is not readable at rest). One of the off values, without case,
// turns it off; a value Strix reads as true turns it on; anything else is
// unknown.
func strixMakerState(scan platform.StrixScan, m knowledge.MakerSend) (state, where string, ok bool) {
	if !scan.Present {
		return "", "", false
	}
	c := scan.Config
	if c.Status == platform.MCPSourceRead && c.TelemetrySet {
		switch {
		case m.TurnsOff(c.Telemetry):
			return MakerOffSet, c.Path, true
		case strixTrue(c.Telemetry):
			return MakerOnSet, c.Path, true
		}
		return MakerUnknown, c.Path, true
	}
	return defaultMakerState(m), "", true
}

// strixTrue reports a value Strix's settings read as true.
func strixTrue(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on", "t", "y":
		return true
	}
	return false
}

// optMakerState is a true/false setting's state: the documented off value
// turns it off, its opposite turns it on, anything else is unknown.
func optMakerState(v platform.OptBool, m knowledge.MakerSend) string {
	switch {
	case m.TurnsOff(string(v)):
		return MakerOffSet
	case v == platform.OptTrue && m.Off.Has(string(platform.OptFalse)):
		return MakerOnSet
	}
	return MakerUnknown
}

func defaultMakerState(m knowledge.MakerSend) string {
	if m.Default == knowledge.MakerDefaultOn {
		return MakerOnDefault
	}
	return MakerUnset
}

// makerRank orders the states by how much they send, for geminiMakerState.
var makerRank = map[string]int{MakerOffSet: 0, MakerUnknown: 1, MakerUnset: 2, MakerOnDefault: 3, MakerOnSet: 3}

func concat(lists ...[]platform.GeminiLayer) []platform.GeminiLayer {
	var out []platform.GeminiLayer
	for _, l := range lists {
		out = append(out, l...)
	}
	return out
}
