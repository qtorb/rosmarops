// Package knowledge holds the product knowledge base: documented behaviour of
// each supported agent product, dated and sourced per entry (decision
// 2026-10-23, Q2 and §3). It is knowledge, not judgement: it says what a
// product does by default, not whether that is dangerous.
//
// The base is embedded JSON, decoded strictly: an unknown field is an error.
package knowledge

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// Product labels of the bases (graph agent platform).
const (
	ClaudeCodeProduct = "claude-code"
	CursorProduct     = "cursor"
	HermesProduct     = "hermes"
	CodexProduct      = "codex"      // BV-140: OpenAI Codex (CLI and IDE extension)
	GrokBuildProduct  = "grok-build" // BV-140: xAI Grok Build (CLI)

	// GitHubCopilotProduct is the single product code for GitHub Copilot
	// (BV-140, decision 3): the ai_client, the VS Code extension and the
	// skills attribution all use it. The old "copilot" code is gone.
	GitHubCopilotProduct = "github-copilot"

	// AntigravityCLIProduct is Google Antigravity's CLI, scored (BV-140,
	// decision 2); the App and IDE stay detected under "antigravity".
	AntigravityCLIProduct = "antigravity-cli"

	// GeminiCLIProduct is Google's Gemini CLI, scored (BV-193, CTO-22
	// decision 2). It shares ~/.gemini with Antigravity but is a distinct
	// ai_client (its id carries the product).
	GeminiCLIProduct = "gemini-cli"

	// ClineProduct is the Cline VS Code extension, scored (BV-193, CTO-22
	// decision 2); the Cline CLI stays detected. Its ai_client is identified by
	// ~/.cline/data (decision 9).
	ClineProduct = "cline"

	// OpenCodeProduct and KiloCodeProduct are the OpenCode family, scored
	// (BV-276): Kilo Code is a fork of OpenCode's code with its
	// configuration model.
	OpenCodeProduct = "opencode"
	KiloCodeProduct = "kilo-code"

	// ClaudeDesktopProduct is Anthropic's Claude Desktop app, scored
	// (BV-277): what it may do on its own goes through MCP servers and
	// desktop extensions; its Code tab is Claude Code.
	ClaudeDesktopProduct = "claude-desktop"

	// GrokBotProduct is xAI's Grok Bot (BV-248, CTO-56 §2): its local
	// execution and its account settings are declared by the person.
	GrokBotProduct = "grok-bot"

	// MuseCodeProduct is Meta's Muse Code CLI, scored on macOS and Linux from
	// its published documentation; on Windows it is only detected, because
	// the documentation gives no Windows paths (see ForSystem).
	MuseCodeProduct = "muse-code"

	// StrixProduct is Strix, an AI agent that runs penetration tests from a
	// container; its settings and keys are in ~/.strix on every system.
	StrixProduct = "strix"

	// ShannonProduct is Keygraph's Shannon, an AI agent that runs
	// penetration tests from Docker; its keys are in ~/.shannon/config.toml.
	// It is read on macOS and Linux only: on Windows it runs inside WSL2.
	ShannonProduct = "shannon"

	// ArtexProduct is ARTEX, an AI agent that runs penetration tests from
	// Docker. It has no folder in the home folder: it is recognised by its
	// clone, a repository whose go.mod names its module.
	ArtexProduct = "artex"
)

// Version is the version of the embedded Claude Code base. It must equal the
// "version" field of claude-code.json (checked by tests) and is recorded as
// provenance.knowledge_version in the graph.
const Version = "2026-12-18"

// CursorVersion is the version of the embedded Cursor base (cursor.json).
const CursorVersion = "2026-12-23"

// HermesVersion is the version of the embedded Hermes base (hermes.json,
// BV-111).
const HermesVersion = "2026-12-23"

// CodexVersion is the version of the embedded Codex base (codex.json, BV-140).
const CodexVersion = "2026-12-23"

// GrokBuildVersion is the version of the embedded Grok Build base
// (grok-build.json, BV-140).
const GrokBuildVersion = "2026-12-23"

// GitHubCopilotVersion is the version of the embedded GitHub Copilot base
// (github-copilot.json, BV-140).
const GitHubCopilotVersion = "2026-12-23"

// AntigravityCLIVersion is the version of the embedded Antigravity CLI base
// (antigravity-cli.json, BV-140).
const AntigravityCLIVersion = "2026-12-23"

// GeminiCLIVersion is the version of the embedded Gemini CLI base
// (gemini-cli.json, BV-193). Not after ReviewedOn.
const GeminiCLIVersion = "2026-12-23"

// ClineVersion is the version of the embedded Cline base (cline.json, BV-193).
// Not after ReviewedOn.
const ClineVersion = "2026-12-23"

// OpenCodeVersion and KiloCodeVersion are the versions of opencode.json and
// kilo-code.json (BV-276), read at OpenCode v2.6.7 and Kilo Code v7.11.2.
const (
	OpenCodeVersion = "2026-12-23"
	KiloCodeVersion = "2026-12-23"
)

// ClaudeDesktopVersion is the version of claude-desktop.json (BV-277), read
// at Claude Desktop v19.56994.1.
const ClaudeDesktopVersion = "2026-12-23"

// GrokBotVersion is the version of the embedded Grok Bot base (grok-bot.json,
// BV-248): the day it was last checked against its changelog and its
// documentation; one entry is marked not verified there (the value a newly
// connected tool starts with).
const GrokBotVersion = "2026-12-23"

// MuseCodeVersion is the version of muse-code.json, read at Muse Code 1.5.5
// on the day its documentation was read.
const MuseCodeVersion = "2026-12-29"

// StrixVersion is the version of strix.json, read at usestrix/strix 0477eb6.
const StrixVersion = "2026-12-29"

// ShannonVersion is the version of shannon.json, read at KeygraphHQ/shannon
// 3bee258.
const ShannonVersion = "2026-12-29"

// ArtexVersion is the version of artex.json, read at BaaRai/ARTEX 9ec6a65,
// the fork that can be read: the original is no longer public.
const ArtexVersion = "2026-12-31"

// ReviewedOn (YYYY-MM-DD) is the date of the last weekly review of the
// knowledge base against the Observatory (BV-148): every Tuesday the new
// Observatory findings move into these bases and a version goes out. The
// report shows this date and, when the running program is more than 14 days
// older than it, warns that the program may be out of date (compared offline
// against the run's own local date). It is not before any embedded base's
// Version (checked by tests).
const ReviewedOn = "2026-12-31"

// Composite is the knowledge_version recorded in the graph's and the
// report's provenance: every embedded base as product@version, sorted by
// product and joined with ";" (decision 2026-10-25, cómo trabajan tus
// agentes, cálculo, T9). A change in any base changes it.
// The parts are sorted by product (claude-code < cursor < hermes), as
// CompositeOf sorts them.
// The parts are sorted by product (claude-code < codex < cursor <
// github-copilot < grok-build < hermes), as CompositeOf sorts them.
const Composite = AntigravityCLIProduct + "@" + AntigravityCLIVersion + ";" + ArtexProduct + "@" + ArtexVersion + ";" + ClaudeCodeProduct + "@" + Version + ";" + ClaudeDesktopProduct + "@" + ClaudeDesktopVersion + ";" + ClineProduct + "@" + ClineVersion + ";" + CodexProduct + "@" + CodexVersion + ";" + CursorProduct + "@" + CursorVersion + ";" + GeminiCLIProduct + "@" + GeminiCLIVersion + ";" + GitHubCopilotProduct + "@" + GitHubCopilotVersion + ";" + GrokBotProduct + "@" + GrokBotVersion + ";" + GrokBuildProduct + "@" + GrokBuildVersion + ";" + HermesProduct + "@" + HermesVersion + ";" + KiloCodeProduct + "@" + KiloCodeVersion + ";" + MuseCodeProduct + "@" + MuseCodeVersion + ";" + OpenCodeProduct + "@" + OpenCodeVersion + ";" + ShannonProduct + "@" + ShannonVersion + ";" + StrixProduct + "@" + StrixVersion

// CompositeOf is the composite knowledge_version of bases.
func CompositeOf(bases map[string]Base) string {
	parts := make([]string, 0, len(bases))
	for _, b := range bases {
		parts = append(parts, b.Product+"@"+b.Version)
	}
	sort.Strings(parts)
	return strings.Join(parts, ";")
}

//go:embed claude-code.json
var claudeCodeJSON []byte

//go:embed cursor.json
var cursorJSON []byte

//go:embed hermes.json
var hermesJSON []byte

//go:embed codex.json
var codexJSON []byte

//go:embed grok-build.json
var grokBuildJSON []byte

//go:embed github-copilot.json
var gitHubCopilotJSON []byte

//go:embed muse-code.json
var museCodeJSON []byte

//go:embed strix.json
var strixJSON []byte

//go:embed shannon.json
var shannonJSON []byte

//go:embed artex.json
var artexJSON []byte

//go:embed antigravity-cli.json
var antigravityCLIJSON []byte

//go:embed gemini-cli.json
var geminiCLIJSON []byte

//go:embed cline.json
var clineJSON []byte

//go:embed grok-bot.json
var grokBotJSON []byte

//go:embed claude-desktop.json
var claudeDesktopJSON []byte

//go:embed opencode.json
var openCodeJSON []byte

//go:embed kilo-code.json
var kiloCodeJSON []byte

// Base is one product's knowledge base.
type Base struct {
	Product string  `json:"product"`
	Version string  `json:"version"`
	Entries []Entry `json:"entries"`

	// Mitigations are the documented settings that cut a way (decision
	// 2026-10-24, informe legible, E5).
	Mitigations []Mitigation `json:"mitigations"`

	// CodeLaunchers are the command forms that run code given in the rule
	// (decision 2026-10-24, informe legible, §4, E8). Cursor reuses Claude
	// Code's signed table (decision 2026-10-25, Cursor, §1.1).
	CodeLaunchers []CodeLauncher `json:"code_launchers"`

	// MakerComponents are parts of an agent's installed app, put there by its
	// maker, that the report names by the version installed: which versions
	// carry each, per system. Only Claude Desktop has one. Optional.
	MakerComponents []MakerComponent `json:"maker_components,omitempty"`

	// ReadCommands and NetworkCommands are RosmarOps's closed lists of
	// commands that read files and that send to the network, matched by
	// prefix in Cursor's terminalAllowlist (decision 2026-10-25, Cursor,
	// annex 2 point 2).
	ReadCommands    []CommandClass `json:"read_commands,omitempty"`
	NetworkCommands []CommandClass `json:"network_commands,omitempty"`

	// SessionFiles are the base names of this agent's own session/account
	// files under its configuration folder (BV-198 M5, CTO-23 §0): reading one
	// of them is not a finding against the agent that owns it, but still is
	// against any other agent that reaches it. Replaces the fixed list that
	// ownsAccountFile used before. Empty for an agent with no on-disk session
	// file (it keeps its session in the OS credential store, or has none).
	SessionFiles []string `json:"session_files,omitempty"`

	// SettingsCommands are the documented settings keys whose value is a
	// command the agent runs on its own (Claude Code's
	// customHeadersHelper). They are knowledge only: the settings reader
	// lists those keys as executables of the file, and nothing here becomes
	// a capability of the graph. Each one cites the vendor's note and the
	// day it was read.
	SettingsCommands []SettingsCommand `json:"settings_commands,omitempty"`

	// MakerSends are what the agent sends to the company that makes it
	// (usage statistics, error reports, code and conversations for
	// training), in the order the report lists
	// them. They are knowledge only: the report adds one line per entry to
	// the agent's «model provider» cell, and nothing here scores, becomes a
	// finding or reaches the graph. An agent without them gets no line.
	MakerSends []MakerSend `json:"maker_sends,omitempty"`
}

// Kinds of MakerSend, a closed list: each has its text in the catalog.
const (
	MakerSendUsage    = "usage"
	MakerSendErrors   = "errors"
	MakerSendTraining = "training"
)

// Defaults of MakerSend: on as the agent comes, or not fixed by the
// documentation (the agent decides).
const (
	MakerDefaultOn    = "on"
	MakerDefaultUnset = "unset"
)

// MakerSend is one thing an agent sends to its maker, as its documentation
// says: whether it is on as the agent comes, and the setting and value that
// turn it off.
type MakerSend struct {
	Kind  string `json:"kind"`
	Maker string `json:"maker"`

	Default string `json:"default"`

	// Setting is the key that turns it off, as the settings file writes it
	// (an env block variable for Claude Code, a dotted key for the others);
	// Legacy an older name of the same key that the agent still reads; Off
	// the value that turns it off, or the values when the agent accepts
	// several (a JSON string or a list of strings). OffAnyCase compares them
	// without case, for an agent that reads the value that way; otherwise
	// the comparison is exact.
	Setting    string    `json:"setting"`
	Legacy     string    `json:"legacy,omitempty"`
	Off        OffValues `json:"off"`
	OffAnyCase bool      `json:"off_any_case,omitempty"`

	// ProviderOff are the model recipients under which it is off as the
	// agent comes (the rules layer's recipient codes).
	ProviderOff []string `json:"provider_off,omitempty"`

	SourceURL string `json:"source_url"`
	// Verified is the day the source was read, YYYY-MM-DD: the report shows
	// the latest of an agent's entries.
	Verified string `json:"verified"`
}

// OffValues are the values that turn a MakerSend off: one, written as a
// JSON string, or several, written as a list of strings.
type OffValues []string

// UnmarshalJSON reads a string or a list of strings.
func (o *OffValues) UnmarshalJSON(raw []byte) error {
	var one string
	if err := json.Unmarshal(raw, &one); err == nil {
		*o = OffValues{one}
		return nil
	}
	var many []string
	if err := json.Unmarshal(raw, &many); err != nil {
		return fmt.Errorf("off: a string or a list of strings: %w", err)
	}
	*o = many
	return nil
}

// String is the values joined by "|", for messages and tests.
func (o OffValues) String() string { return strings.Join(o, "|") }

// Has reports whether v is one of the values, exactly.
func (o OffValues) Has(v string) bool {
	for _, x := range o {
		if x == v {
			return true
		}
	}
	return false
}

// TurnsOff reports whether the value v, as read from the settings file,
// turns it off: one of the off values, exactly or, with OffAnyCase, without
// case and surrounding spaces.
func (m MakerSend) TurnsOff(v string) bool {
	if !m.OffAnyCase {
		return m.Off.Has(v)
	}
	v = strings.TrimSpace(v)
	for _, x := range m.Off {
		if strings.EqualFold(x, v) {
			return true
		}
	}
	return false
}

func checkMakerSends(ms []MakerSend) error {
	seen := map[string]bool{}
	for i, m := range ms {
		if m.Kind != MakerSendUsage && m.Kind != MakerSendErrors && m.Kind != MakerSendTraining {
			return fmt.Errorf("maker send %d: kind %q", i, m.Kind)
		}
		if m.Default != MakerDefaultOn && m.Default != MakerDefaultUnset {
			return fmt.Errorf("maker send %s: default %q", m.Kind, m.Default)
		}
		if m.Maker == "" || m.Setting == "" || len(m.Off) == 0 || m.Off.Has("") || !strings.HasPrefix(m.SourceURL, "https://") || !isoDate.MatchString(m.Verified) {
			return fmt.Errorf("maker send %s: needs a maker, a setting, an off value, an https source and a YYYY-MM-DD date", m.Kind)
		}
		for _, r := range m.ProviderOff {
			if r == "" {
				return fmt.Errorf("maker send %s: empty provider", m.Kind)
			}
		}
		if seen[m.Kind] {
			return fmt.Errorf("duplicate maker send %q", m.Kind)
		}
		seen[m.Kind] = true
	}
	return nil
}

// SettingsCommand is one settings key whose value is a command the agent
// runs.
type SettingsCommand struct {
	// Key is the settings key as the file writes it.
	Key       string `json:"key"`
	SourceURL string `json:"source_url"`
	Verified  string `json:"verified"`
}

// CommandClass is one command of a closed list: its name, lowercase, without
// ".exe".
type CommandClass struct {
	Program   string `json:"program"`
	SourceURL string `json:"source_url"`
	Verified  string `json:"verified"`
}

// Mitigation is one documented action and the ways it cuts. Ways are the
// codes of the rules layer: file_tools, bash_read_only, mode_auto,
// mode_bypass, mode_accept_edits, edit_allow, shell_allow, egress_auto,
// egress_bypass and any_reach.
type Mitigation struct {
	ID string `json:"id"`

	// Setting is the settings key it changes in the user settings file
	// ("permissions.ask" for a rule), or "credential_file" for an action on
	// the credential's own files.
	Setting string `json:"setting"`

	// RuleTool is the tool of the rule added to an ask list (Read, Edit).
	RuleTool string `json:"rule_tool,omitempty"`

	// File is the settings file the action changes, from "~/", when it is
	// not the agent's user settings file (Cursor's ~/.cursor/sandbox.json).
	File string `json:"file,omitempty"`

	// Value is the JSON literal the setting takes, for a plain setting.
	Value string `json:"value,omitempty"`

	// Completeness is full, partial, radius_only, or by_cuts (full when
	// it cuts a whole leg of the finding, partial otherwise).
	Completeness string `json:"completeness"`

	// Cuts are the ways it removes; Narrows the ways it restricts without
	// removing them.
	Cuts    []string `json:"cuts"`
	Narrows []string `json:"narrows"`

	// Magnitude is how large the change is: ask 1, deny 2, a one-line user
	// setting 2, a mode change 3, removing from disk 3.
	Magnitude int `json:"magnitude"`

	SourceURL string `json:"source_url"`
	Verified  string `json:"verified"`
}

// CodeLauncher is one command form that runs code given in its arguments.
type CodeLauncher struct {
	// Family is second_shell, inline_code, npx, git or env_launcher.
	Family string `json:"family"`

	// Program is the command name, lowercase, without ".exe".
	Program string `json:"program"`

	// Form is the documented form, for reading only.
	Form string `json:"form"`

	// Options are the options that take the code or command (second_shell,
	// inline_code); Package the npx package (npx; none for "npx *");
	// Subcommand the subcommand of an env_launcher.
	Options    []string `json:"options,omitempty"`
	Package    string   `json:"package,omitempty"`
	Subcommand string   `json:"subcommand,omitempty"`

	SourceURL string `json:"source_url"`
	Verified  string `json:"verified"`
}

// Entry is one documented default behaviour, expressed as a capability.
type Entry struct {
	ID          string `json:"id"`
	Type        string `json:"type"`
	Approval    string `json:"approval"`
	TargetScope string `json:"target_scope"`
	SourceURL   string `json:"source_url"`
	Verified    string `json:"verified"`

	// Paths and Exceptions are a documented path list, transcribed from
	// SourceURL (only the protected_paths entry has one). A trailing "/"
	// marks a folder, as the documentation writes ~/.claude/dev-mods/; a
	// name without it is a file. "~/.claude/" is Claude Code's configuration
	// folder. In Exceptions, "<id>" and "<project>" stand for one path
	// segment, and a final "*.md" for the Markdown files of that folder.
	// An entry with Paths is knowledge only: it is not a capability.
	Paths      []string `json:"paths,omitempty"`
	Exceptions []string `json:"exceptions,omitempty"`
}

// IsCapability reports whether the entry describes a product_default
// capability, as opposed to a path list.
func (e Entry) IsCapability() bool { return len(e.Paths) == 0 }

// Entry returns the entry with the given id.
func (b Base) Entry(id string) (Entry, bool) {
	for _, e := range b.Entries {
		if e.ID == id {
			return e, true
		}
	}
	return Entry{}, false
}

// ClaudeCode returns the embedded Claude Code knowledge base.
func ClaudeCode() (Base, error) {
	return decode(claudeCodeJSON)
}

// Cursor returns the embedded Cursor knowledge base, with Claude Code's
// code launcher table (decision 2026-10-25, Cursor, §1.1).
func Cursor() (Base, error) {
	b, err := decode(cursorJSON)
	if err != nil {
		return Base{}, err
	}
	if b.Version != CursorVersion {
		return Base{}, fmt.Errorf("knowledge base cursor: version %q, want %q", b.Version, CursorVersion)
	}
	cc, err := ClaudeCode()
	if err != nil {
		return Base{}, err
	}
	b.CodeLaunchers = cc.CodeLaunchers
	return b, nil
}

// Hermes returns the embedded Hermes Agent knowledge base (BV-111), with
// Claude Code's code launcher table (as Cursor reuses it).
func Hermes() (Base, error) {
	b, err := decode(hermesJSON)
	if err != nil {
		return Base{}, err
	}
	if b.Version != HermesVersion {
		return Base{}, fmt.Errorf("knowledge base hermes: version %q, want %q", b.Version, HermesVersion)
	}
	cc, err := ClaudeCode()
	if err != nil {
		return Base{}, err
	}
	b.CodeLaunchers = cc.CodeLaunchers
	return b, nil
}

// Codex returns the embedded Codex knowledge base (BV-140), with Claude Code's
// code launcher table (as Cursor and Hermes reuse it) so Codex's shell ways are
// read for the code launchers too.
func Codex() (Base, error) {
	b, err := decode(codexJSON)
	if err != nil {
		return Base{}, err
	}
	if b.Version != CodexVersion {
		return Base{}, fmt.Errorf("knowledge base codex: version %q, want %q", b.Version, CodexVersion)
	}
	cc, err := ClaudeCode()
	if err != nil {
		return Base{}, err
	}
	b.CodeLaunchers = cc.CodeLaunchers
	return b, nil
}

// GrokBuild returns the embedded Grok Build knowledge base (BV-140), with
// Claude Code's code launcher table (as Cursor, Hermes and Codex reuse it).
func GrokBuild() (Base, error) {
	b, err := decode(grokBuildJSON)
	if err != nil {
		return Base{}, err
	}
	if b.Version != GrokBuildVersion {
		return Base{}, fmt.Errorf("knowledge base grok-build: version %q, want %q", b.Version, GrokBuildVersion)
	}
	cc, err := ClaudeCode()
	if err != nil {
		return Base{}, err
	}
	b.CodeLaunchers = cc.CodeLaunchers
	return b, nil
}

// GitHubCopilot returns the embedded GitHub Copilot base (BV-140), with Claude
// Code's code launcher table (as Cursor, Hermes, Codex and Grok reuse it).
func GitHubCopilot() (Base, error) {
	b, err := decode(gitHubCopilotJSON)
	if err != nil {
		return Base{}, err
	}
	if b.Version != GitHubCopilotVersion {
		return Base{}, fmt.Errorf("knowledge base github-copilot: version %q, want %q", b.Version, GitHubCopilotVersion)
	}
	cc, err := ClaudeCode()
	if err != nil {
		return Base{}, err
	}
	b.CodeLaunchers = cc.CodeLaunchers
	return b, nil
}

// AntigravityCLI returns the embedded Antigravity CLI base (BV-140), with
// Claude Code's code launcher table (shared as the others do).
func AntigravityCLI() (Base, error) {
	b, err := decode(antigravityCLIJSON)
	if err != nil {
		return Base{}, err
	}
	if b.Version != AntigravityCLIVersion {
		return Base{}, fmt.Errorf("knowledge base antigravity-cli: version %q, want %q", b.Version, AntigravityCLIVersion)
	}
	cc, err := ClaudeCode()
	if err != nil {
		return Base{}, err
	}
	b.CodeLaunchers = cc.CodeLaunchers
	return b, nil
}

// GeminiCLI returns the embedded Gemini CLI base (BV-193), with Claude Code's
// code launcher table (shared as the others do).
func GeminiCLI() (Base, error) {
	b, err := decode(geminiCLIJSON)
	if err != nil {
		return Base{}, err
	}
	if b.Version != GeminiCLIVersion {
		return Base{}, fmt.Errorf("knowledge base gemini-cli: version %q, want %q", b.Version, GeminiCLIVersion)
	}
	cc, err := ClaudeCode()
	if err != nil {
		return Base{}, err
	}
	b.CodeLaunchers = cc.CodeLaunchers
	return b, nil
}

// Cline returns the embedded Cline base (BV-193), with Claude Code's code
// launcher table (shared as the others do).
// GrokBot is the embedded Grok Bot base (BV-248).
func GrokBot() (Base, error) {
	b, err := decode(grokBotJSON)
	if err != nil {
		return Base{}, err
	}
	if b.Version != GrokBotVersion {
		return Base{}, fmt.Errorf("knowledge base grok-bot: version %q, want %q", b.Version, GrokBotVersion)
	}
	return b, nil
}

func Cline() (Base, error) {
	b, err := decode(clineJSON)
	if err != nil {
		return Base{}, err
	}
	if b.Version != ClineVersion {
		return Base{}, fmt.Errorf("knowledge base cline: version %q, want %q", b.Version, ClineVersion)
	}
	cc, err := ClaudeCode()
	if err != nil {
		return Base{}, err
	}
	b.CodeLaunchers = cc.CodeLaunchers
	return b, nil
}

// ClaudeDesktop returns the embedded Claude Desktop base (BV-277).
func ClaudeDesktop() (Base, error) { return familyBase(claudeDesktopJSON, ClaudeDesktopVersion) }

// OpenCode returns the embedded OpenCode base (BV-276).
func OpenCode() (Base, error) { return familyBase(openCodeJSON, OpenCodeVersion) }

// MuseCode returns the embedded Muse Code base.
func MuseCode() (Base, error) { return familyBase(museCodeJSON, MuseCodeVersion) }

// Strix returns the embedded Strix base.
func Strix() (Base, error) { return familyBase(strixJSON, StrixVersion) }

// Shannon returns the embedded Shannon base.
func Shannon() (Base, error) { return familyBase(shannonJSON, ShannonVersion) }

// Artex returns the embedded ARTEX base.
func Artex() (Base, error) { return familyBase(artexJSON, ArtexVersion) }

// ForSystem returns bases without the products that are only detected on
// goos: Muse Code publishes no Windows paths (settings, data, credentials),
// so on Windows it is shown as detected and not evaluated.
func ForSystem(bases map[string]Base, goos string) map[string]Base {
	if goos != "windows" {
		return bases
	}
	if _, ok := bases[MuseCodeProduct]; !ok {
		return bases
	}
	out := make(map[string]Base, len(bases))
	for k, v := range bases {
		if k != MuseCodeProduct {
			out[k] = v
		}
	}
	return out
}

// KiloCode returns the embedded Kilo Code base (BV-276).
func KiloCode() (Base, error) { return familyBase(kiloCodeJSON, KiloCodeVersion) }

// familyBase decodes a base (the OpenCode family, Claude Desktop), checks its version and shares
// Claude Code's code launcher table, as the other bases do.
func familyBase(raw []byte, version string) (Base, error) {
	b, err := decode(raw)
	if err != nil {
		return Base{}, err
	}
	if b.Version != version {
		return Base{}, fmt.Errorf("knowledge base %s: version %q, want %q", b.Product, b.Version, version)
	}
	cc, err := ClaudeCode()
	if err != nil {
		return Base{}, err
	}
	b.CodeLaunchers = cc.CodeLaunchers
	return b, nil
}

// All returns every embedded base, by product: an agent whose product has a
// base is evaluated. Codex joins the set with its graph builder, inference and
// overview cells (BV-140 pieces c and d); Grok Build, GitHub Copilot, Gemini
// CLI and Cline join the same way.
func All() (map[string]Base, error) {
	out := map[string]Base{}
	for _, load := range []func() (Base, error){ClaudeCode, Cursor, Hermes, Codex, GrokBuild, GitHubCopilot, AntigravityCLI, GeminiCLI, Cline, GrokBot, OpenCode, KiloCode, ClaudeDesktop, MuseCode, Strix, Shannon, Artex} {
		b, err := load()
		if err != nil {
			return nil, err
		}
		out[b.Product] = b
	}
	return out, nil
}

// decode parses a base strictly: unknown fields and trailing data are errors,
// and every field of every entry must be non-empty.
func decode(raw []byte) (Base, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var b Base
	if err := dec.Decode(&b); err != nil {
		return Base{}, fmt.Errorf("decode knowledge base: %w", err)
	}
	if dec.More() {
		return Base{}, fmt.Errorf("decode knowledge base: trailing data")
	}
	if b.Product == "" || b.Version == "" {
		return Base{}, fmt.Errorf("knowledge base: product and version are required")
	}
	seen := map[string]bool{}
	for i, e := range b.Entries {
		if e.ID == "" || e.Type == "" || e.Approval == "" || e.TargetScope == "" || e.SourceURL == "" || e.Verified == "" {
			return Base{}, fmt.Errorf("knowledge base %s: entry %d has an empty field", b.Product, i)
		}
		if err := checkPaths(e); err != nil {
			return Base{}, fmt.Errorf("knowledge base %s: entry %s: %w", b.Product, e.ID, err)
		}
		if seen[e.ID] {
			return Base{}, fmt.Errorf("knowledge base %s: duplicate entry id %q", b.Product, e.ID)
		}
		seen[e.ID] = true
	}
	if err := checkMitigations(b.Mitigations); err != nil {
		return Base{}, fmt.Errorf("knowledge base %s: %w", b.Product, err)
	}
	if err := checkLaunchers(b.CodeLaunchers); err != nil {
		return Base{}, fmt.Errorf("knowledge base %s: %w", b.Product, err)
	}
	for _, list := range [][]CommandClass{b.ReadCommands, b.NetworkCommands} {
		if err := checkCommands(list); err != nil {
			return Base{}, fmt.Errorf("knowledge base %s: %w", b.Product, err)
		}
	}
	if err := checkSettingsCommands(b.SettingsCommands); err != nil {
		return Base{}, fmt.Errorf("knowledge base %s: %w", b.Product, err)
	}
	if err := checkMakerSends(b.MakerSends); err != nil {
		return Base{}, fmt.Errorf("knowledge base %s: %w", b.Product, err)
	}
	if err := checkMakerComponents(b.MakerComponents); err != nil {
		return Base{}, fmt.Errorf("knowledge base %s: %w", b.Product, err)
	}
	return b, nil
}

// SettingsCommand returns the settings command with the given key.
func (b Base) SettingsCommand(key string) (SettingsCommand, bool) {
	for _, c := range b.SettingsCommands {
		if c.Key == key {
			return c, true
		}
	}
	return SettingsCommand{}, false
}

func checkSettingsCommands(cs []SettingsCommand) error {
	seen := map[string]bool{}
	for i, c := range cs {
		if c.Key == "" || c.SourceURL == "" || c.Verified == "" || strings.ContainsAny(c.Key, " \t/") {
			return fmt.Errorf("settings command %d has an empty or invalid field", i)
		}
		if seen[c.Key] {
			return fmt.Errorf("duplicate settings command %q", c.Key)
		}
		seen[c.Key] = true
	}
	return nil
}

// Mitigation returns the mitigation with the given id.
func (b Base) Mitigation(id string) (Mitigation, bool) {
	for _, m := range b.Mitigations {
		if m.ID == id {
			return m, true
		}
	}
	return Mitigation{}, false
}

// mitigationWays are the way codes a mitigation may cut or narrow.
var mitigationWays = map[string]bool{
	"file_tools": true, "bash_read_only": true, "mode_auto": true, "mode_bypass": true,
	"mode_accept_edits": true, "edit_allow": true, "shell_allow": true,
	"egress_auto": true, "egress_bypass": true, "any_reach": true,
	"mode_auto_review": true,
}

func checkCommands(cs []CommandClass) error {
	seen := map[string]bool{}
	for i, c := range cs {
		if c.Program == "" || c.SourceURL == "" || c.Verified == "" || c.Program != strings.ToLower(c.Program) || strings.ContainsAny(c.Program, " \t") {
			return fmt.Errorf("command %d has an empty or invalid field", i)
		}
		if seen[c.Program] {
			return fmt.Errorf("duplicate command %q", c.Program)
		}
		seen[c.Program] = true
	}
	return nil
}

func checkMitigations(ms []Mitigation) error {
	seen := map[string]bool{}
	for i, m := range ms {
		if m.ID == "" || m.Setting == "" || m.SourceURL == "" || m.Verified == "" || m.Magnitude <= 0 {
			return fmt.Errorf("mitigation %d has an empty field", i)
		}
		if seen[m.ID] {
			return fmt.Errorf("duplicate mitigation id %q", m.ID)
		}
		seen[m.ID] = true
		switch m.Completeness {
		case "full", "partial", "radius_only", "by_cuts":
		default:
			return fmt.Errorf("mitigation %s: completeness %q", m.ID, m.Completeness)
		}
		if (m.Setting == "permissions.ask") != (m.RuleTool != "") {
			return fmt.Errorf("mitigation %s: rule_tool goes with permissions.ask only", m.ID)
		}
		if m.File != "" && !strings.HasPrefix(m.File, "~/") {
			return fmt.Errorf("mitigation %s: file %q is not under ~/", m.ID, m.File)
		}
		if m.Value != "" && !json.Valid([]byte(m.Value)) {
			return fmt.Errorf("mitigation %s: value %q is not JSON", m.ID, m.Value)
		}
		for _, w := range append(append([]string{}, m.Cuts...), m.Narrows...) {
			if !mitigationWays[w] {
				return fmt.Errorf("mitigation %s: unknown way %q", m.ID, w)
			}
		}
	}
	return nil
}

func checkLaunchers(ls []CodeLauncher) error {
	for i, l := range ls {
		if l.Program == "" || l.Form == "" || l.SourceURL == "" || l.Verified == "" || l.Program != strings.ToLower(l.Program) {
			return fmt.Errorf("code launcher %d has an empty or invalid field", i)
		}
		var ok bool
		switch l.Family {
		case "second_shell", "inline_code":
			ok = len(l.Options) > 0 && l.Package == "" && l.Subcommand == ""
		case "npx":
			ok = len(l.Options) == 0 && l.Subcommand == ""
		case "git":
			ok = len(l.Options) == 0 && l.Package == "" && l.Subcommand == ""
		case "env_launcher":
			ok = len(l.Options) == 0 && l.Package == "" && l.Subcommand != ""
		}
		if !ok {
			return fmt.Errorf("code launcher %s: fields do not fit family %q", l.Form, l.Family)
		}
	}
	return nil
}

// checkPaths validates the path list of an entry: no empty, padded or
// duplicate path, and exceptions only alongside paths.
func checkPaths(e Entry) error {
	if len(e.Exceptions) > 0 && len(e.Paths) == 0 {
		return fmt.Errorf("exceptions without paths")
	}
	seen := map[string]bool{}
	for _, p := range append(append([]string{}, e.Paths...), e.Exceptions...) {
		if p == "" || strings.TrimSpace(p) != p || strings.Contains(p, `\`) {
			return fmt.Errorf("invalid path %q", p)
		}
		if seen[p] {
			return fmt.Errorf("duplicate path %q", p)
		}
		seen[p] = true
	}
	return nil
}

// AgentExtensions are the VS Code extensions the knowledge base marks as AI
// agents (decision 2026-10-24, memoria, §2.1 and §5 reading 4), by
// extension id (lowercase), with their product name: a new one is a new
// agent in the report's memory; every other new extension stays in the
// technical report.
//
// Each has a stable product code (decision 2026-10-26, agentes y MCP
// nuevos, A3): «detected, not evaluated yet» joins an ai_client and an
// extension of one product by it.
var AgentExtensions = map[string]AgentExtension{
	"saoudrizwan.claude-dev": {Name: "Cline", Product: "cline"},
	"continue.continue":      {Name: "Continue", Product: "continue"},
	"github.copilot":         {Name: "GitHub Copilot", Product: GitHubCopilotProduct},
	"github.copilot-chat":    {Name: "GitHub Copilot", Product: GitHubCopilotProduct},
}

// AgentExtension is an agent extension's name for the reports and product
// code.
type AgentExtension struct {
	Name    string
	Product string
}

//go:embed startup-files.json
var startupFilesJSON []byte

// StartupFile is a file (or, ending in "/", a folder) that the system runs
// later — when a terminal opens or the person signs in — outside any agent's
// control (BV-249, CTO-59 §4.3), with its source.
type StartupFile struct {
	OS        string `json:"os"` // linux, darwin, windows (runtime.GOOS)
	Path      string `json:"path"`
	SourceURL string `json:"source_url"`
	Verified  string `json:"verified"`
}

// StartupFiles are the startup files of goos, decoded strictly.
func StartupFiles(goos string) ([]StartupFile, error) {
	var doc struct {
		Version string        `json:"version"`
		Files   []StartupFile `json:"files"`
	}
	dec := json.NewDecoder(bytes.NewReader(startupFilesJSON))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("decode startup files: %w", err)
	}
	var out []StartupFile
	for _, f := range doc.Files {
		if f.Path == "" || f.SourceURL == "" || f.Verified == "" {
			return nil, fmt.Errorf("startup files: entry with an empty field")
		}
		if f.OS == goos {
			out = append(out, f)
		}
	}
	return out, nil
}
