// Package state loads and persists RosmarOps's internal state between runs.
// The state file is the baseline for drift detection. It is written atomically
// (temp-file + fsync + rename) to avoid corruption on crash or power loss.
// Hand-editing the state file is discouraged; use `rosmarops baseline` instead.
package state

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/qtorb/rosmarops/internal/schemaval"

	"github.com/qtorb/rosmarops/internal/schemas"
)

// State mirrors schemas/state.v2.json exactly.
type State struct {
	SchemaVersion int    `json:"schema_version"`
	EngineVersion string `json:"engine_version"`
	LastRun       string `json:"last_run"`
	LastRunStatus string `json:"last_run_status,omitempty"`

	// LocalSalt is the machine-local salt (hex). It keys credential
	// fingerprints and host_id and must never leave the device.
	LocalSalt string `json:"local_salt"`

	ConsecutiveGreen int `json:"consecutive_green"`

	// SpacePermission records that the person approved connecting this
	// computer to their online space (BV-137). It is the only thing the state
	// keeps about the space: the key and the send credential live in the kit
	// DPAPI blob, never here. No connection happens unless this is true.
	SpacePermission bool `json:"space_permission,omitempty"`

	// SendProblemsWithoutAsking records the «Send the next ones without asking»
	// checkbox (BV-210 §2): when true, the program sends the problem list
	// directly in A, B and C instead of asking. Off by default (signed Albert
	// 10-11 09:22); the person can untick it at any time. Optional in state.v2.
	SendProblemsWithoutAsking bool `json:"send_problems_without_asking,omitempty"`

	// ConnectOfferDeclinedAt is when the person last said «Not now» to the
	// connect offer at the end of a double-click review (BV-158 part 4, decision
	// A): a UTC RFC 3339 time. The offer is not shown again until 7 days after
	// it. Empty when never declined; cleared is fine. Optional in state.v2.
	ConnectOfferDeclinedAt string `json:"connect_offer_declined_at,omitempty"`

	// Declared are the person's answers about the settings RosmarOps cannot
	// read at rest (BV-248, CTO-56 §5.1), per product (cursor, grok-bot):
	// stable codes only. Optional in state.v2.
	Declared map[string]Declared `json:"declared,omitempty"`

	// Usage is the person's answer about usage statistics: nil until
	// they answer. Optional in state.v2.
	Usage *Usage `json:"usage,omitempty"`

	// UsageTeam marks this installation as the RosmarOps team's (BV-271): its
	// usage packages carry the channel "internal", so the team's own runs are
	// counted apart. It is kept apart from Usage so that marking an
	// installation never answers the usage question for the person. Optional
	// in state.v2.
	UsageTeam bool `json:"usage_team,omitempty"`

	// UI is what the person has already seen in RosmarOps's own windows:
	// nil until something is seen. Optional in state.v2.
	UI *UI `json:"ui,omitempty"`

	Integrity Integrity `json:"integrity"`
	Baselines Baselines `json:"baselines"`
}

// Declared is one product's answers (BV-248): question code → option code,
// when they were given and the knowledge base version they answer.
type Declared struct {
	Answers          map[string]string `json:"answers"`
	AnsweredAt       string            `json:"answered_at"`
	KnowledgeVersion string            `json:"knowledge_version"`
}

// Usage records the usage statistics answer: whether they are on,
// when the person answered (UTC RFC 3339), the version of the question's text
// they answered, and the random install id (UUID v4) sent with them.
type Usage struct {
	Enabled     bool   `json:"enabled"`
	DecidedAt   string `json:"decided_at"`
	TextVersion int    `json:"text_version"`
	InstallID   string `json:"install_id"`
}

// UI records what the person has seen once in RosmarOps's windows.
type UI struct {
	// MapIntroSeen: «How to read the map» was shown in the map window and
	// closed, so it does not open by itself again (the legend reopens it).
	MapIntroSeen bool `json:"map_intro_seen,omitempty"`
}

// Integrity holds hashes used for the self-integrity check on startup.
type Integrity struct {
	VigilBinarySHA256 string `json:"vigil_binary_sha256"`
	ConfigSHA256      string `json:"config_sha256"`
	// BinaryAcceptedVia is how the last binary change was accepted (F3,
	// BV-222): baseline, console, admin_list or store. Optional; absent in a
	// state from before it.
	BinaryAcceptedVia string `json:"binary_accepted_via,omitempty"`
	// ConfigSource is which configuration ConfigSHA256 fingerprints: "user"
	// (the person's config.json) or "company" (the administrator's
	// company.json, in use when the person has no config.json). Empty means
	// user, so a state from before it reads as it always did.
	ConfigSource string `json:"config_source,omitempty"`
}

// Baselines holds the last-known state of every audited surface.
type Baselines struct {
	VSCodeExtensions     []VSCodeExtension   `json:"vscode_extensions,omitempty"`
	VSCodeSettingsSHA256 string              `json:"vscode_settings_sha256,omitempty"`
	MCPServers           []MCPServerBaseline `json:"mcp_servers,omitempty"`
	Repos                []RepoBaseline      `json:"repos,omitempty"`
	ShellProfileSHA256   string              `json:"shell_profile_sha256,omitempty"`
	AVExclusions         []AVExclusion       `json:"av_exclusions,omitempty"`
	GlobalPackages       []GlobalPackage     `json:"global_packages,omitempty"`
	ScheduledTasks       []ScheduledTaskBase `json:"scheduled_tasks,omitempty"`
	NpmrcSHA256          string              `json:"npmrc_sha256,omitempty"`
}

// VSCodeExtension is a baselined VS Code extension entry.
type VSCodeExtension struct {
	ID        string `json:"id"`
	Version   string `json:"version"`
	FirstSeen string `json:"first_seen,omitempty"`
}

// MCPServerBaseline is a baselined MCP server entry across any AI coding agent.
type MCPServerBaseline struct {
	Client        string `json:"client"`
	Name          string `json:"name"`
	CommandSHA256 string `json:"command_sha256"`
	FirstSeen     string `json:"first_seen,omitempty"`

	// DestinationRef is the server's destination_ref (the v2 graph's,
	// BV-91) when its allow_list entry was accepted (decision 2026-10-27,
	// blindaje, B9): the entry applies only while the server points there.
	DestinationRef string `json:"destination_ref,omitempty"`
}

// RepoBaseline holds per-repo baselined artifacts.
type RepoBaseline struct {
	Path              string         `json:"path"`
	PackageSetsSHA256 string         `json:"package_sets_sha256,omitempty"`
	WorkflowFiles     []WorkflowFile `json:"workflow_files,omitempty"`
	Hooks             []HookBaseline `json:"hooks,omitempty"`
	CoreHooksPath     string         `json:"core_hooks_path,omitempty"`
}

// WorkflowFile is a baselined GitHub Actions workflow file.
type WorkflowFile struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

// HookBaseline is a baselined git hook.
type HookBaseline struct {
	Name   string `json:"name"`
	SHA256 string `json:"sha256"`
}

// AVExclusion is a baselined Windows Defender exclusion.
type AVExclusion struct {
	Kind  string `json:"kind"`
	Value string `json:"value"`
}

// GlobalPackage is a baselined globally-installed package.
type GlobalPackage struct {
	Manager string `json:"manager"`
	Name    string `json:"name"`
	Version string `json:"version"`
}

// ScheduledTaskBase is a baselined OS scheduled task.
type ScheduledTaskBase struct {
	Name   string `json:"name"`
	SHA256 string `json:"sha256"`
}

// StatePath returns the canonical path for the state file.
func StatePath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home dir: %w", err)
	}
	return filepath.Join(home, ".rosmarops", "state.json"), nil
}

// SchemaVersion is the state schema version RosmarOps writes. Version 1 files are
// still read and migrated in memory (see LoadState).
const SchemaVersion = 2

// compiledV1 and compiledV2 are the parsed state schemas, initialized once on
// first use.
var compiledV1, compiledV2 *schemaval.Schema

func getSchema(version int) (*schemaval.Schema, error) {
	cache, raw := &compiledV2, schemas.StateV2Schema
	if version == 1 {
		cache, raw = &compiledV1, schemas.StateSchema
	}
	if *cache != nil {
		return *cache, nil
	}
	s, err := schemaval.Compile(raw)
	if err != nil {
		return nil, fmt.Errorf("compile state v%d schema: %w", version, err)
	}
	*cache = s
	return s, nil
}

// zeroSHA256 is a placeholder hash (64 hex zeros) used before `rosmarops baseline`
// has been run. It satisfies the schema's pattern constraint while signalling
// "no baseline established yet" to runtime logic.
const zeroSHA256 = "0000000000000000000000000000000000000000000000000000000000000000"

// saltBytes is the length of the machine-local salt.
const saltBytes = 32

// NewSalt returns a fresh machine-local salt: 32 random bytes from
// crypto/rand, hex-encoded (64 lowercase characters).
func NewSalt() (string, error) {
	b := make([]byte, saltBytes)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generate local salt: %w", err)
	}
	return hex.EncodeToString(b), nil
}

// Salt returns the decoded machine-local salt.
func (s State) Salt() ([]byte, error) {
	b, err := hex.DecodeString(s.LocalSalt)
	if err != nil || len(b) != saltBytes {
		return nil, fmt.Errorf("state local_salt is not %d hex-encoded bytes", saltBytes)
	}
	return b, nil
}

// DefaultState returns a minimal valid v2 State for a first-time init, with a
// fresh local salt. Integrity hashes are set to zeroSHA256 until
// `rosmarops baseline` populates them.
// NeverRun is the last_run of a state no run has updated yet.
const NeverRun = "0001-01-01T00:00:00Z"

// HasRun reports a state an earlier run already updated (decision
// 2026-10-26, integridad y revisión semanal, J1).
func (s State) HasRun() bool { return s.LastRun != "" && s.LastRun != NeverRun }

func DefaultState(engineVersion string) (State, error) {
	salt, err := NewSalt()
	if err != nil {
		return State{}, err
	}
	return State{
		SchemaVersion:    SchemaVersion,
		EngineVersion:    engineVersion,
		LastRun:          NeverRun,
		LocalSalt:        salt,
		ConsecutiveGreen: 0,
		Integrity: Integrity{
			VigilBinarySHA256: zeroSHA256,
			ConfigSHA256:      zeroSHA256,
		},
		Baselines: Baselines{},
	}, nil
}

// LoadState reads and validates the state file from path.
// Returns an error if the file is missing, malformed, or fails schema validation.
//
// A schema_version 1 file is validated against the v1 schema and migrated in
// memory to v2 by generating a local salt; it is written as v2 on the next
// SaveState. Any version other than 1 or 2 (e.g. state written by a newer
// RosmarOps) is a hard error.
func LoadState(path string) (State, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return State{}, fmt.Errorf("read state %s: %w", path, err)
	}

	var probe any
	if err := json.Unmarshal(raw, &probe); err != nil {
		return State{}, fmt.Errorf("parse state %s: %w", path, err)
	}

	version := 0
	if m, ok := probe.(map[string]any); ok {
		if v, ok := m["schema_version"].(float64); ok && v == float64(int(v)) {
			version = int(v)
		}
	}
	if version != 1 && version != SchemaVersion {
		return State{}, fmt.Errorf("state %s: unsupported schema_version (expected 1 or %d); run `rosmarops baseline` after upgrading", path, SchemaVersion)
	}

	if err := validate(raw, version); err != nil {
		return State{}, fmt.Errorf("state %s %w", path, err)
	}

	var st State
	if err := json.Unmarshal(raw, &st); err != nil {
		return State{}, fmt.Errorf("decode state %s: %w", path, err)
	}

	if version == 1 {
		salt, err := NewSalt()
		if err != nil {
			return State{}, fmt.Errorf("migrate state %s to v2: %w", path, err)
		}
		st.SchemaVersion = SchemaVersion
		st.LocalSalt = salt
	}

	return st, nil
}

// validate checks raw state JSON against the given schema version.
func validate(raw []byte, version int) error {
	schema, err := getSchema(version)
	if err != nil {
		return err
	}
	result, err := schema.Validate(raw)
	if err != nil {
		return fmt.Errorf("validate: %w", err)
	}
	if !result.Valid() {
		errs := result.Errors()
		msgs := make([]string, len(errs))
		for i, e := range errs {
			msgs[i] = e.String()
		}
		return fmt.Errorf("fails schema validation:\n  %s", joinLines(msgs))
	}
	return nil
}

// SaveState writes st to path atomically: temp file in the same directory,
// fsync, then rename. st must be a valid v2 state (as returned by LoadState or
// DefaultState); it is validated before anything is written. On any error the
// original file (if present) is untouched.
// Invariant: path must be under ~/.rosmarops/ — enforced by the caller.
func SaveState(path string, st State) error {
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal state: %w", err)
	}
	data = append(data, '\n')

	// Never write a state file that the next LoadState would reject.
	if err := validate(data, SchemaVersion); err != nil {
		return fmt.Errorf("state to save %w", err)
	}

	// The state's folder (~/.rosmarops) may not exist yet: on Linux the
	// reports no longer live inside it, so nothing else has created it.
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create state folder %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, ".state-*.json.tmp")
	if err != nil {
		return fmt.Errorf("create temp state file in %s: %w", dir, err)
	}
	tmpName := tmp.Name()

	// Best-effort cleanup on failure.
	success := false
	defer func() {
		if !success {
			_ = os.Remove(tmpName)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temp state file: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("fsync temp state file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temp state file: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("rename temp state to %s: %w", path, err)
	}

	success = true
	return nil
}

func joinLines(ss []string) string {
	out := ""
	for i, s := range ss {
		if i > 0 {
			out += "\n  "
		}
		out += s
	}
	return out
}
