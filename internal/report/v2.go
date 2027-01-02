package report

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/qtorb/rosmarops/internal/schemaval"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/config"
	"github.com/qtorb/rosmarops/internal/declared"
	"github.com/qtorb/rosmarops/internal/finding"
	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/hostenv"
	"github.com/qtorb/rosmarops/internal/index"
	"github.com/qtorb/rosmarops/internal/knowledge"
	"github.com/qtorb/rosmarops/internal/knownfolders"
	"github.com/qtorb/rosmarops/internal/memory"
	"github.com/qtorb/rosmarops/internal/platform"
	"github.com/qtorb/rosmarops/internal/rules"
	"github.com/qtorb/rosmarops/internal/scan/scheduledtasks"
	"github.com/qtorb/rosmarops/internal/schemas"
)

// V2FileName is the v2 report written to the reports directory. Like the
// graph it reads, its name is fixed: each run replaces it.
const V2FileName = "report.v2.json"

// V2 mirrors schemas/v2/report.v2.schema.json (decision 2026-10-24, informe
// legible, §6, E9). It carries no prose: the Markdown takes its texts from
// the message catalog.
type V2 struct {
	SchemaVersion int    `json:"schema_version"`
	GeneratedAt   string `json:"generated_at"`
	// Mode, Integrity and Assumed are set only by a repository review
	// (`rosmarops repo`, see BuildRepositoryV2): what was reviewed is one
	// folder, the caller checked the binary, and the folder was read as
	// trusted.
	Mode       string          `json:"mode,omitempty"`
	Integrity  string          `json:"integrity,omitempty"`
	Assumed    []string        `json:"assumed,omitempty"`
	Provenance V2Provenance    `json:"provenance"`
	Status     string          `json:"status"`
	Today      rules.Today     `json:"today"`
	Index      index.Index     `json:"index"`
	Memory     memory.Root     `json:"memory"`
	Findings   []rules.Finding `json:"findings"`
	Posture    []rules.Posture `json:"posture"`
	// Dismissed are the findings the person marked «No me afecta» (BV-184,
	// allow_list.dismissed) that still appeared this run: moved out of
	// Findings so they do not count in the score, kept here (structured, no
	// prose) so the report lists them and `rosmarops findings` can recover
	// them. A dismissed id that no longer appears is simply absent.
	Dismissed []rules.Finding `json:"dismissed,omitempty"`
	// AgentsOverview is «how your agents work» (decision 2026-10-25, cómo
	// trabajan tus agentes, cálculo, T10): one element per detected agent.
	AgentsOverview []rules.OverviewAgent `json:"agents_overview"`
	// NotificationUnavailable is why a scheduled review's notification did
	// not show (decision 2026-10-26, integridad y revisión semanal, J7);
	// absent otherwise.
	NotificationUnavailable string     `json:"notification_unavailable,omitempty"`
	Coverage                V2Coverage `json:"coverage"`
	Legacy                  V2Legacy   `json:"legacy"`
	// Silenced is the test data the user silenced (M10–M11), always
	// shown; Signals the red technical-report categories (adjustment B).
	Silenced rules.Silenced `json:"silenced"`
	Signals  []Signal       `json:"signals"`
	// Environment is where this review ran (BV-249 §5): a container, WSL, a
	// virtual machine or Windows Sandbox, with the signal; absent otherwise.
	// Informative: no weight in any score.
	Environment *hostenv.Env `json:"environment,omitempty"`
	// Company is the company configuration of this review, when the computer
	// has one (trusted or not); absent otherwise.
	Company *Company `json:"company,omitempty"`
	// CompanyPath is company.json's path, for the «Your company» section; not
	// in the JSON. CompanyRead is the summary the company reads, shown there
	// as it is; nil when the company reads none.
	CompanyPath string          `json:"-"`
	CompanyRead *CompanySummary `json:"-"`
	// Home is the last scan of the person's own network, for the HTML
	// pages' «My home» only: never in the JSON or any output that leaves
	// this computer. nil when no network the person confirmed was scanned.
	Home *Home `json:"-"`
	// ScanCode is the code the empty «My home» button's link carries: the
	// first 16 hexadecimal digits of the SHA-256 of this review's
	// report.v2.json, so that only a link from the latest report opens the
	// «Scan my network» window. Not in the JSON; "" draws no button.
	ScanCode string `json:"-"`
	// TestData are the keys treated as test data by default (decision
	// 2026-10-26, ruido del informe, point 1): shown, not in the JSON.
	TestData rules.TestData `json:"-"`
	// NewAgents are the non-MCP agents new since the last checked run, by name
	// (v3 §13.3; A1). NewMCP are the new MCP servers and MCPChanged the servers
	// that now point somewhere else (BV-91, D3/D4), each with its agent and
	// destination.
	NewAgents      []string               `json:"-"`
	NewMCP         []MCPServerLine        `json:"-"`
	MCPChanged     []MCPServerLine        `json:"-"`
	repos          int                    // configured repositories
	limitMinutes   int                    // BV-155: the run's time limit, in minutes (rounded up)
	limitReached   bool                   // BV-155: the global time limit expired this run
	notReviewed    int                    // BV-155: projects left unreviewed when the limit expired
	nextMemory     memory.File            // findings-memory.json after this run
	memoryPrev     bool                   // an earlier findings-memory.json was read
	memoryLost     bool                   // B8: prior runs, but no memory to compare with
	resolved       []resolvedItem         // BV-273: the findings fixed since the last check
	teamRepos      []graph.TeamRepository // the team repositories' clones (space package)
	tplScans       tplScans               // BV-273: the settings the templates in use are read from
	historyMissing bool                   // B8: prior runs, but no index-history.json
	hidden         []HiddenEntry          // B9: what the configuration hid, by entry
	series         []int                  // the evaluated agent's comparable scores, oldest first
	seriesBy       map[string][]int       // every evaluated agent\'s, by name (v3 §10.4)
	// vscodeFirstRun is the first run of the extensions collector (A5).
	vscodeFirstRun *VSCodeFirstRun
	// agentNames are the graph's agent names by node id, for the target
	// agents of agents_overview (v3 §11.4).
	agentNames map[string]string
	// radiusProj are, per agent id and radius_only action id, the score
	// after that action (I6; v3 §15.3); repoRoots the configured roots, for
	// {projects} (v3 §15.2).
	radiusProj map[string]map[string]int

	// indexIn is the index's input, kept in memory to score a group of
	// findings fixed at once (index.WithoutSet); never written.
	indexIn *index.Input

	// templateFixes are the ids of today's findings that every Claude Code
	// template the report offers takes away (each template's pass, compared
	// with today's findings): what «Choose a template» fixes whichever the
	// person picks. In memory only.
	templateFixes map[string]bool

	// credServices are, per credential node, the external service it
	// authenticates to: the service and, when the credential names it, the
	// project's path (graph.v2 authenticates_to). The report groups the
	// findings of one service with them; in memory only.
	credServices map[string]credService
	repoRoots    []string
	// committed are the graph's committed_in edges by edge id, for the
	// «where» line of cred_in_git (BV-219): the commit and the path inside
	// the repository. Not in the JSON; empty when the report is read back.
	committed map[string]committedPlace
	// fleet are the graph's launches edges from an orchestrator, for the
	// «Your orchestrators» card (0.19). In memory only.
	fleet []fleetRow
	// mapNodes are the graph's nodes by id, for the report's map: what each
	// finding's evidence nodes are (an agent, a key, a file, a server). In
	// memory only; nil when the report is read back, and then there is no
	// map, unless LoadMapGraph reads the review's own graph back.
	mapNodes map[string]graph.Node
	// shellSources are, by edge id, the settings file of each edge that
	// rests on console commands the agent may run without asking
	// (shellSourcesOf). In memory only; nil when the report is read back
	// without its graph.
	shellSources map[string]string
	// mapServices are, for a graph read back from its file (which does not
	// keep a server's catalog match), the catalog services of its MCP
	// servers by node id (LoadMapGraph). nil for the review's own graph.
	mapServices map[string]mcpCatalogService
	// integrityNotChecked is V2Input's (v3 §17.5).
	integrityNotChecked bool
	// storeOld and storeNew are the versions of a Microsoft Store update the
	// integrity check accepted in this run (BV-222); empty otherwise.
	storeOld, storeNew string
	// adminOld and adminNew are the same for an update the administrator's
	// fingerprint list accepted.
	adminOld, adminNew string
	exePath            string
	weekly             scheduledtasks.Weekly
	weeklyNoSystemd    bool // BV-165: Linux has no user systemd; the weekly section says so
	// OS is the operating system of the run, from the v1 report's platform
	// ("windows", "macos", "linux"): the macOS preview's texts, paths and
	// sections (decision 2026-10-29, macOS vista previa).
	OS string `json:"-"`
	// InstallChannel is how this copy of the program was installed ("store",
	// "homebrew" or "other"), as the command worked it out for this run. It
	// is not part of the report: only the space package carries it.
	InstallChannel string `json:"-"`
	// engineVersion is the program's version, for the sheet's «Program»
	// (BV-236 §1); empty when the report is read back.
	engineVersion string
	// NotChecked are the checks that do not apply on this system yet, by
	// code (NotCheckedCodes), in that order: shown, not in the JSON
	// (decision 2026-10-29, macOS vista previa, point 3).
	NotChecked []string `json:"-"`
	// DesktopExtensions are Claude Desktop's desktop extension ids (BV-277),
	// listed with its assumptions: assumed active, their settings files are
	// never opened. Not in the JSON.
	DesktopExtensions []string `json:"-"`
	// SpaceConnected is true when this computer is connected to the online
	// space (BV-137): the «Your space» section is shown only then. Set by the
	// command before the HTML is rendered; not in the JSON.
	SpaceConnected bool `json:"-"`
	// SpaceSentDate is the local date this run's package was sent to the space,
	// or empty when it was not sent this run (CTO-15 PR5). Not in the JSON.
	SpaceSentDate string `json:"-"`
	// AgentHooks is what the report needs to offer RosmarOps inside Claude
	// Code and to list what it has installed there (BV-226 §4, §5). Never in
	// the JSON: it carries a path.
	AgentHooks AgentHooks `json:"-"`
	// SpaceRejected is true when this run's package was refused by the area
	// (400/403/409/413) and dropped, so the section says so instead of
	// "pending" (CTO-15 PR5). Not in the JSON.
	SpaceRejected bool `json:"-"`
	// ProblemsUnsent is how many local problem-notebook lines are still unsent
	// at report time (BV-210 §2 C): shown as a one-line note so the person
	// knows RosmarOps will ask next time. Set by the command; not in the JSON.
	ProblemsUnsent int `json:"-"`
	// ProblemsSentThisRun is how many problems the «send without asking»
	// checkbox sent this run (BV-210 §2): shown as a one-line note. Set by the
	// command; not in the JSON.
	ProblemsSentThisRun int `json:"-"`
	// ProblemsWillAsk is true when this run will still ask the person about the
	// unsent problems (Window A, after the report opens): the «unsent» note is
	// then suppressed so it does not say «we'll ask you next time» while the
	// program is about to ask now (BV-211d). Set by the command; not in the JSON.
	ProblemsWillAsk bool `json:"-"`

	// GrokBotNoRow: Grok Bot is detected or B0 has an answer, so the guided
	// «Do you use Grok Bot?» row is not shown (BV-248 decision 4, Albert 16-11
	// point 3): it shows only while B0 has no answer. In memory only.
	GrokBotNoRow bool `json:"-"`

	// SandboxBlockedProjects are the projects (~/… under the user folder)
	// where Claude Code's sandbox keeps the terminal out of the project itself
	// (BV-254, CTO-68 §4): «Projects checked» shows cc.P2.old in each. In
	// memory only: report.v2 does not change.
	SandboxBlockedProjects []string `json:"-"`

	// UsageState is the catalog key of the report's usage statistics line
	//: usage.state.on, usage.state.off, usage.state.undecided or, from a build that never sends, usage.state.dev_build; ""
	// shows no line. In memory only.
	UsageState string `json:"-"`
}

// NotCheckedCodes are the codes of NotChecked, in the order they are shown;
// each has its html.na.<code> text.
var NotCheckedCodes = []string{"scheduledtasks", "avexclusions", "shellprofile", "python_cross", "weekly", "display_language"}

// macOS reports a run on macOS.
func (v V2) macOS() bool { return v.OS == "macos" }

func (v V2) linux() bool { return v.OS == "linux" }

// osLinuxVariant are the keys that have a «.linux» text (BV-165). Only these
// get the «.linux» suffix on Linux; every other key keeps its base text.
var osLinuxVariant = map[string]bool{
	"ai.limits":         true,
	"html.assume.scope": true,
}

// osOtherVariant are the keys whose macOS and Linux text is key + ".other"
// (BV-219 B3): the text that names no Windows program.
var osOtherVariant = map[string]bool{
	"html.fix.manual.open": true,
}

// homePrefix is how the agent prompt names the user's folder: "~" on
// macOS (decision 2026-10-29, point 6) and on Linux (BV-219 B3),
// "%USERPROFILE%" elsewhere.
func (v V2) homePrefix() string {
	if v.macOS() || v.linux() {
		return "~"
	}
	return "%USERPROFILE%"
}

// osKey is key, or its macOS text (key + ".macos") on macOS (decision
// 2026-10-29, point 5); off Windows, the keys of osOtherVariant take their
// «.other» text instead (BV-219 B3).
func (v V2) osKey(key string) string {
	if (v.macOS() || v.linux()) && osOtherVariant[key] {
		return key + ".other"
	}
	if v.macOS() {
		return key + ".macos"
	}
	if v.linux() && osLinuxVariant[key] {
		return key + ".linux"
	}
	return key
}

// linuxNotChecked are the codes the Linux report lists: what Linux does not
// check yet. The weekly review and the display language are checked there.
var linuxNotChecked = map[string]bool{"scheduledtasks": true, "avexclusions": true, "shellprofile": true, "python_cross": true}

// linuxNAKeys are the parts of the «not checked» list with a Linux text of
// their own (html.na.linux.<part>); the others keep the macOS key.
var linuxNAKeys = map[string]bool{"title": true, "intro": true, "scheduledtasks": true, "python_cross": true}

// naKey is the catalog key of a part of the «not checked» list: its title,
// its intro or a code. On Linux, html.na.linux.<part> where Linux has its
// own text; elsewhere, and for the codes whose text holds on Linux,
// html.na.<part>.
func (v V2) naKey(part string) string {
	if v.linux() && linuxNAKeys[part] {
		return "html.na.linux." + part
	}
	return "html.na." + part
}

// notChecked keeps the known codes of in, once each, in NotCheckedCodes'
// order, on macOS and on Linux, whose texts they have; on Linux only the
// codes of linuxNotChecked.
func notChecked(os string, in []string) []string {
	if os != "macos" && os != "linux" {
		return nil
	}
	got := map[string]bool{}
	for _, c := range in {
		got[c] = true
	}
	var out []string
	for _, c := range NotCheckedCodes {
		if got[c] && (os == "macos" || linuxNotChecked[c]) {
			out = append(out, c)
		}
	}
	return out
}

// NextMemory is findings-memory.json after this run, to write.
func (v V2) NextMemory() memory.File { return v.nextMemory }

// VSCodeFirstRun is a first run of the VS Code extensions collector (A5):
// Recorded extensions taken as the starting point, Recent of them reported
// because they were installed in the last 7 days.
type VSCodeFirstRun struct {
	Recorded, Recent int
}

// V2Provenance is the graph's provenance, the SHA-256 of the graph.v2.json
// evaluated, and the rules version (graph and hash null when no graph was
// built).
type V2Provenance struct {
	Graph        *graph.Provenance `json:"graph"`
	GraphSHA256  *string           `json:"graph_sha256"`
	RulesVersion string            `json:"rules_version"`
	// IntelVersion and IntelPublishedAt are the embedded threat-data snapshot
	// used for the cross (BV-100); empty when no snapshot was loaded.
	IntelVersion     string `json:"intel_version,omitempty"`
	IntelPublishedAt string `json:"intel_published_at,omitempty"`
}

// V2Coverage summarises the graph's coverage and the run's scan errors.
type V2Coverage struct {
	GraphBuilt        bool                     `json:"graph_built"`
	SourcesRead       int                      `json:"sources_read"`
	SourcesFailed     []graph.SourceFailed     `json:"sources_failed"`
	AgentsUnsupported []graph.AgentUnsupported `json:"agents_unsupported"`
	ScanErrors        []string                 `json:"scan_errors"`
	// BinarySkipped is how many tracked files were not opened because they are
	// images, documents or other binary files (BV-186). Omitted when zero.
	BinarySkipped int `json:"binary_skipped,omitempty"`
	// Notes are informational coverage notes as stable catalog codes (BV-193
	// D3): the engine saw something it reports without it being a failure.
	// Omitted when empty.
	Notes []string `json:"notes,omitempty"`
	// Projects is this review's project search (CTO-38, G4); absent when the
	// report was not built by a review (tests, examples).
	Projects *ProjectsCoverage `json:"projects,omitempty"`
}

// ProjectsCoverage is coverage.projects (CTO-38 §4.3).
type ProjectsCoverage struct {
	Search      string               `json:"search"`
	Found       int                  `json:"found"`
	Scanned     int                  `json:"scanned"`
	Roots       []string             `json:"roots"`
	Items       []ProjectItem        `json:"items"`
	NotSearched []ProjectNotSearched `json:"not_searched"`
	New         int                  `json:"new"`
	Gone        int                  `json:"gone"`
}

// ProjectItem is one repository checked and where it came from.
type ProjectItem struct {
	Path   string `json:"path"`
	Source string `json:"source"`
}

// ProjectNotSearched is one reason the search did not look somewhere.
type ProjectNotSearched struct {
	Reason string   `json:"reason"`
	Count  int      `json:"count"`
	Paths  []string `json:"paths,omitempty"`
}

// TildePath is p as ~/… when it is under home (CTO-38 §4.3), else p.
func TildePath(p, home string) string {
	if home == "" {
		return p
	}
	h := strings.TrimRight(graph.CanonicalPath(home), "/")
	c := graph.CanonicalPath(p)
	switch {
	case c == h:
		return "~"
	case strings.HasPrefix(c, h+"/") && len(c) == len(p):
		return "~" + strings.ReplaceAll(p[len(h):], `\`, "/")
	}
	return p
}

// V2Legacy is the v1 findings, grouped (§3, E7).
type V2Legacy struct {
	Status string        `json:"status"`
	Counts LegacyCounts  `json:"counts"`
	Groups []LegacyGroup `json:"groups"`
}

// LegacyCounts are the v1 findings by severity.
type LegacyCounts struct {
	Red    int `json:"red"`
	Yellow int `json:"yellow"`
	Info   int `json:"info"`
}

// LegacyGroup is one row of v1 findings: same category, pattern or detail,
// and repository family. Severity is the highest of its members.
type LegacyGroup struct {
	Category   string   `json:"category"`
	Detail     string   `json:"detail"`
	Family     string   `json:"family"`
	Severity   string   `json:"severity"`
	Count      int      `json:"count"`
	Repos      []string `json:"repos"`
	FindingIDs []string `json:"finding_ids"`
	AlsoInV2   bool     `json:"also_in_v2,omitempty"`

	// members are what identifies each finding of the group, for the
	// Markdown (BV-39); report.v2.json keeps finding_ids and repos.
	members []string
}

// V2Input is what the v2 report is built from.
type V2Input struct {
	// Environment is hostenv.Detect's result (BV-249 §5); nil with no signal.
	Environment *hostenv.Env
	// HostOS is the system this review runs on (runtime.GOOS); on "windows"
	// the coverage notes carry coverage.windows.wsl_containers_not_read
	// (BV-252). Empty: no system-dependent note.
	HostOS string

	// Graph is the graph written this run, nil when none could be built;
	// GraphSHA256 the SHA-256 of its file.
	Graph       *graph.Graph
	GraphSHA256 string

	Base knowledge.Base
	// Bases are every knowledge base by product (decision 2026-10-25,
	// Cursor); empty means Base alone.
	Bases     map[string]knowledge.Base
	RepoRoots []string
	// ReposCompleted are the repositories whose check finished this run
	// (BV-273): only they can show that a finding was fixed.
	ReposCompleted []string
	// PreviousFindings are the previous run's findings (its report.v2.json,
	// read before this run writes its own), for the titles of the findings
	// fixed since (BV-273). Optional.
	PreviousFindings []rules.Finding
	// Projects is this review's project search (coverage.projects, G4).
	Projects *ProjectsCoverage

	// Families are the repository families of the run (BV-33), each a list
	// of roots; a root in none is its own family.
	Families [][]string

	V1          Report
	GeneratedAt time.Time

	// Previous is the last entry of index-history.json (nil on a first run
	// or after a reset); HistoryReset says the history was set aside.
	Previous     *index.Entry
	HistoryReset bool
	// History is every entry of index-history.json, for the evolution line
	// of the HTML (informe HTML v2, §5).
	History []index.Entry

	// Salt is the local salt (the memory's references); Memory the last
	// findings-memory.json, MemoryReset true when it was set aside.
	Salt        []byte
	Memory      memory.File
	MemoryReset bool

	// AllowHits are the warnings the configuration's allow_list hid in the
	// v1 scanners (decision 2026-10-27, blindaje, B9); the rotated
	// credentials' come from the rules layer.
	AllowHits []config.AllowHit

	// PriorRuns: RosmarOps ran before on this computer, by the state
	// (last_run) or by a report in the reports directory (report.html or
	// report-*.md). With no memory, or no history, to compare with, the
	// report says they were lost, never «first run» (decision 2026-10-27,
	// blindaje, B8).
	PriorRuns bool

	// Rotated and Fixtures are allow_list.rotated_credentials and
	// test_fixtures; ConfigFile the configuration file as the report shows
	// it (decision 2026-10-24, memoria, M9–M10).
	Rotated  []config.AllowEntryRotated
	Fixtures []config.AllowEntryTestFixture
	// Dismissed is allow_list.dismissed (BV-184): findings the person marked
	// «No me afecta», moved out of the scored findings.
	Dismissed []config.AllowEntryDismissed
	// Accepted is allow_list.accepted («Lo asumo», BV-235 R3): findings that
	// keep counting, marked with the date.
	Accepted   []config.AllowEntryAccepted
	ConfigFile string

	// FactoryGraph is the graph of this computer with every agent at its
	// product defaults (pipeline.Factory, BV-235 R1), built in memory and
	// never written; nil skips the factory pass.
	FactoryGraph *graph.Graph
	// Profiles are the measured profiles of Claude Code (BV-236 §4), each a
	// graph built in memory and never written; empty skips them.
	Profiles []ProfileInput

	// VSCodeFirstRun is set on the first run of the VS Code extensions
	// collector (decision 2026-10-26, agentes y MCP nuevos, A5).
	VSCodeFirstRun *VSCodeFirstRun

	// ClaudeSettings is the Claude Code settings scan the graph was built
	// from (the model provider row, T12); Home the user's home folder (the
	// probe of agents_overview, annex 2). Both optional.
	ClaudeSettings *platform.ClaudeSettingsScan
	Home           string

	// Gemini is the Gemini CLI scan the graph was built from, and
	// KnownFolders the person's home, Downloads and Desktop folders: what
	// home_folder_trusted compares the agents' trusted folders with. Both
	// optional.
	Gemini       platform.GeminiScan
	KnownFolders knownfolders.Folders
	// PersonalApps are the personal-data apps whose folder exists (Windows
	// only), for home_folder_trusted's list. In memory only. Optional.
	PersonalApps []platform.PersonalApp

	// TeamRepos are the clones of team repositories the repository scan
	// reached (team_repositories in config.json): what
	// team_repo_agent_file_uncommitted reads and the space package's
	// team_repositories. Optional.
	TeamRepos []graph.TeamRepository

	// Hermes is the Hermes Agent scan the graph was built from (BV-111): the
	// overview reads each agent's terminal.backend from it. Optional.
	Hermes platform.HermesScan

	// Paperclip is the Paperclip orchestrator scan (BV-264): its version,
	// listen address and sign-up setting are what four rules read. Optional.
	Paperclip platform.PaperclipScan
	// Orchestrators are Paseo, Claude Squad, Orca and Claude Code's
	// subagents at rest (BV-268).
	Orchestrators platform.OrchestratorScan

	// Codex is the OpenAI Codex scan the graph was built from (BV-140): the
	// overview reads each agent's layers for its assumptions. Optional.
	Codex platform.CodexScan

	// Muse is Meta's Muse Code scan the graph was built from: the overview
	// reads what it sends to Meta from it. Optional.
	Muse platform.MuseScan

	// Strix and Shannon are the scans their graph fragments were built from:
	// the overview reads what Strix sends to its maker and who receives
	// what Shannon reads. Optional.
	Strix   platform.StrixScan
	Shannon platform.ShannonScan

	// Grok is the xAI Grok Build scan the graph was built from (BV-140): the
	// overview reads its compat cells for the compat_cell_remote_unknown
	// assumption. Optional.
	Grok platform.GrokScan

	// Cline is the Cline extension scan (BV-193): the overview reads its
	// migration version for the agent_model_judges_command_safety assumption.
	// Optional.
	Cline platform.ClineScan

	// ClaudeDesktop is Claude Desktop's scan (BV-277): its desktop
	// extensions (listed with its assumptions) and managed policy.
	ClaudeDesktop platform.ClaudeDesktopScan

	// Antigravity is the Antigravity CLI scan (BV-244): whether agentMode is
	// written, for default_mode_depends_on_version. Optional.
	Antigravity platform.AntigravityScan
	// OpenCode are OpenCode and Kilo Code at rest, for
	// opencode_browser_available. Optional.
	OpenCode []platform.OpenCodeScan

	// Declared are the person's answers about the settings RosmarOps cannot
	// read at rest (BV-248, CTO-56), product → question → option, with when
	// they were given (DeclaredAt, product → RFC 3339): the report shows them,
	// and Grok Bot's account answers give its cloud risk kinds. Optional.
	Declared   map[string]map[string]string
	DeclaredAt map[string]string
	GrokBot    platform.GrokBotScan
	Cursor     platform.CursorScan

	// IntegrityNotChecked: the state could not be read, so this run checked
	// no integrity (decision 2026-10-26, integridad y revisión semanal, J1;
	// informe HTML v3 §17.5).
	IntegrityNotChecked bool
	// StoreUpdateOld and StoreUpdateNew are the versions of a Microsoft Store
	// update the integrity check accepted in this run (invariant 8, BV-222):
	// the report says so and, when the weekly review still runs another copy,
	// gives the command with the Store alias. Empty otherwise.
	StoreUpdateOld, StoreUpdateNew string
	// AdminListOld and AdminListNew are the versions of an update the
	// integrity check accepted in this run because the administrator's
	// fingerprint list holds the new binary; empty otherwise.
	AdminListOld, AdminListNew string
	// Company and CompanyPath are the company configuration of this review
	// and company.json's path; nil and empty without one.
	Company     *Company
	CompanyPath string

	// ExePath is the absolute path of the rosmarops.exe that made the report
	// and Weekly what the scheduled tasks say about its weekly review (J4,
	// J5; v3 §17.3). NotificationUnavailable is the reason a scheduled
	// review's notification will not show (J7), empty otherwise.
	ExePath string
	Weekly  scheduledtasks.Weekly
	// WeeklyNoSystemd marks a Linux host with no user systemd (BV-165): the
	// weekly section shows html.weekly.no_systemd instead of the pitch.
	WeeklyNoSystemd         bool
	NotificationUnavailable string

	// IntelVersion and IntelPublishedAt are the embedded threat-data snapshot
	// used for the cross (BV-100, F0a); empty when none was loaded. They stamp
	// the provenance and the report's foot line.
	IntelVersion     string
	IntelPublishedAt string

	// NotChecked are the checks that returned platform.ErrNotApplicable on
	// this system, by code (NotCheckedCodes); unknown codes are dropped
	// and the rest shown in NotCheckedCodes' order, on macOS only.
	NotChecked []string

	// LimitMinutes is the run's global time limit in minutes, rounded up
	// (BV-155), shown in the report. LimitReached is whether the limit expired
	// this run; ProjectsNotReviewed is how many projects it left unreviewed.
	LimitMinutes        int
	LimitReached        bool
	ProjectsNotReviewed int

	// BinarySkipped is how many tracked files the repository scan did not open
	// because they are images, documents or other binary files (BV-186).
	BinarySkipped int
}

// bases are the knowledge bases by product: Bases, or Base alone.
func (in V2Input) bases() map[string]knowledge.Base {
	if len(in.Bases) > 0 {
		return in.Bases
	}
	return map[string]knowledge.Base{in.Base.Product: in.Base}
}

// inference are the products with a knowledge base: an agent of one of
// them is evaluated (decision 2026-10-25, Cursor).
func inference(bases map[string]knowledge.Base) map[string]bool {
	out := map[string]bool{}
	for p := range bases {
		out[p] = true
	}
	return out
}

// BuildV2 builds the v2 report: the rules over the graph, the v1 findings
// grouped, and the status, the highest of v1 and v2 (fail-secure: no graph
// is at least yellow). It is a pure function.
func BuildV2(in V2Input) (V2, rules.Result) {
	fams := map[string]string{}
	for _, fam := range in.Families {
		for _, root := range fam {
			fams[graph.CanonicalPath(root)] = fam[0]
		}
	}
	v := V2{
		SchemaVersion: 2,
		GeneratedAt:   in.GeneratedAt.UTC().Format(time.RFC3339),
		Provenance:    V2Provenance{RulesVersion: rules.Version, IntelVersion: in.IntelVersion, IntelPublishedAt: in.IntelPublishedAt},
		Findings:      []rules.Finding{},
		Posture:       []rules.Posture{},
		repos:         len(in.RepoRoots),
		repoRoots:     in.RepoRoots,
		limitMinutes:  in.LimitMinutes,
		limitReached:  in.LimitReached,
		notReviewed:   in.ProjectsNotReviewed,

		integrityNotChecked: in.IntegrityNotChecked,
		storeOld:            in.StoreUpdateOld,
		storeNew:            in.StoreUpdateNew,
		adminOld:            in.AdminListOld,
		adminNew:            in.AdminListNew,
		Company:             in.Company,
		CompanyPath:         in.CompanyPath,
		exePath:             in.ExePath,
		weekly:              in.Weekly,
		weeklyNoSystemd:     in.WeeklyNoSystemd,
		OS:                  in.V1.Platform.OS,
		engineVersion:       in.V1.EngineVersion,
		NotChecked:          notChecked(in.V1.Platform.OS, in.NotChecked),
		DesktopExtensions:   desktopExtensions(in.ClaudeDesktop),

		NotificationUnavailable: in.NotificationUnavailable,
		Environment:             in.Environment,
	}
	v2Status := finding.StatusYellow // no graph: fail-secure
	var res rules.Result
	if in.Graph != nil {
		g := *in.Graph
		v.committed = committedPlaces(g)
		v.fleet = fleetOf(g)
		prov, sha := g.Provenance, in.GraphSHA256
		v.Provenance.Graph, v.Provenance.GraphSHA256 = &prov, &sha
		res = evaluate(in, g, fams)
		v.Silenced, v.TestData = res.Silenced, res.TestData
		v.agentNames = map[string]string{}
		v.mapNodes = make(map[string]graph.Node, len(g.Nodes))
		for _, n := range g.Nodes {
			if n.Kind == graph.KindAgent {
				v.agentNames[n.ID] = n.Name
			}
			v.mapNodes[n.ID] = n
		}
		v.Findings, v.Today, v.Posture = res.Findings, res.Today, res.Posture
		v.Dismissed = res.Dismissed // BV-184: kept out of the score, shown and recoverable
		if v.Findings == nil {
			v.Findings = []rules.Finding{}
		}
		v.Coverage = V2Coverage{
			GraphBuilt:        true,
			SourcesRead:       len(g.Coverage.SourcesRead),
			SourcesFailed:     g.Coverage.SourcesFailed,
			AgentsUnsupported: g.Coverage.AgentsUnsupported,
			Notes:             coverageNotes(g, in.HostOS),
		}
		v2Status = reduceV2(v.Findings, g.Coverage.SourcesFailed)
	} else {
		v.Today = rules.Today{Code: rules.TodayNothingUrgent}
	}
	if v.Coverage.SourcesFailed == nil {
		v.Coverage.SourcesFailed = []graph.SourceFailed{}
	}
	if v.Coverage.AgentsUnsupported == nil {
		v.Coverage.AgentsUnsupported = []graph.AgentUnsupported{}
	}
	v.Coverage.ScanErrors = scanErrorScopes(in.V1.Errors)
	v.Coverage.BinarySkipped = in.BinarySkipped
	v.Coverage.Projects = in.Projects
	v.hidden = hiddenEntries(append(append([]config.AllowHit{}, in.AllowHits...), res.Silenced.Rotated...))
	var ii index.Input
	v.Index, v.radiusProj, ii = buildIndexInput(in, res, v)
	v.indexIn = &ii
	v.credServices = credServicesOf(in.Graph)
	v.shellSources = shellSourcesOf(in.Graph)
	v.historyMissing = in.PriorRuns && !in.HistoryReset && len(in.History) == 0 // B8
	v.AgentsOverview = agentsOverview(res.AgentsOverview, v.Index)
	// BV-235: the classes from the six axes, and the factory pass (R0′, R1).
	if in.Graph != nil {
		applyClasses(&v, classes(v.AgentsOverview, v.Findings, *in.Graph, v.Index), factoryPass(in, fams))
		// BV-236 §4: the measured profiles of Claude Code, in memory.
		applyProfiles(&v, in, fams)
		v.SandboxBlockedProjects = sandboxBlockedProjects(*in.Graph, in.RepoRoots, in.Home)
	}
	// The technical report keeps the v1 categories of §2.1 that do not
	// pass to v2 and are not retired (M5): only they count in its status.
	tech := technicalFindings(in.V1.Findings)
	counts := LegacyCounts{}
	for _, f := range tech {
		switch f.Severity {
		case finding.SeverityRed:
			counts.Red++
		case finding.SeverityYellow:
			counts.Yellow++
		case finding.SeverityInfo:
			counts.Info++
		}
	}
	legacyStatus := string(finding.Reducer(tech, len(in.V1.Errors)))
	v.Legacy = V2Legacy{
		Status: legacyStatus,
		Counts: counts,
		Groups: groupLegacy(tech, fams, reportedFiles(v.Findings)),
	}
	v.Signals = signals(in.V1.Findings)
	v.vscodeFirstRun = in.VSCodeFirstRun
	if v.Silenced.Entries == nil {
		v.Silenced.Entries = []rules.SilencedEntry{}
	}
	setPostureCount(v.Posture, rules.PostureEnvFilesTracked, envFilesTracked(in.V1.Findings, committedOf(in.V1.Findings)))
	v.Status = string(maxStatus(finding.Status(legacyStatus), v2Status))
	// The memory names the run's report, which needs the status.
	applyMemory(&v, in)
	// The evolution follows the step 1 score: the evaluated agent with the
	// lowest score, ties by name (informe HTML v3 §3 point 6).
	v.series = []int{}
	var low *index.AgentIndex
	for i := range v.Index.Agents {
		a := &v.Index.Agents[i]
		if a.Value != nil && (low == nil || *a.Value < *low.Value || *a.Value == *low.Value && a.Agent < low.Agent) {
			low = a
		}
	}
	if low != nil {
		v.series = index.Series(in.History, index.EntryOf(v.Index, ""), low.Agent)
	}
	v.seriesBy = map[string][]int{}
	for _, a := range v.Index.Agents {
		v.seriesBy[a.Agent] = index.Series(in.History, index.EntryOf(v.Index, ""), a.Agent)
	}
	// BV-248: the guided Grok Bot row only while B0 has no answer and the app
	// is not detected.
	gb := in.Declared[declared.GrokBot][declared.B0Uses]
	v.GrokBotNoRow = in.GrokBot.Present || gb == declared.Yes || gb == declared.No
	return v, res
}

// agentsOverview is the rules' overview with every evaluated agent whose
// score is unavailable for coverage turned into not_evaluated coverage
// (decision 2026-10-25, cómo trabajan tus agentes, cálculo, §5). No graph:
// none.
func agentsOverview(ov []rules.OverviewAgent, idx index.Index) []rules.OverviewAgent {
	out := make([]rules.OverviewAgent, 0, len(ov))
	for _, a := range ov {
		for _, ai := range idx.Agents {
			if a.Evaluated && ai.AgentID == a.AgentID && ai.Unavailable == index.ReasonCoverage {
				r := rules.NotEvaluatedCoverage
				a.Evaluated, a.NotEvaluatedReason, a.Rows, a.Kinds = false, &r, rules.NotEvaluatedRows(), []rules.RiskKindCell{}
				a.MakerSends = nil
			}
		}
		out = append(out, a)
	}
	return out
}

// statusRank orders statuses; anything unknown counts as yellow
// (fail-secure).
// applyMemory sets each finding's verdict and the run's memory against the
// last checked run (memoria, M1–M4). The run is complete when the graph was
// built and no agent configuration source failed (decision 2026-10-26,
// agentes y MCP nuevos, A1): the base of the findings' verdicts and of the
// new agents and MCP servers.
func applyMemory(v *V2, in V2Input) {
	run := memory.Run{
		Date: in.GeneratedAt.Local().Format("2006-01-02"), Report: FilenameV2(in.V1, *v),
		RulesVersion: rules.Version, KnowledgeVersion: knowledge.CompositeOf(in.bases()),
		Agents: v.Index.Scope.Evaluated, Repos: len(in.RepoRoots),
		// A run is the next comparison's base when the graph was built and
		// something was read; a failed source only leaves unchecked what it
		// would have shown (failedSourcesScope below).
		Complete: in.Graph != nil && (len(v.Coverage.SourcesFailed) == 0 || v.Coverage.SourcesRead > 0),
	}
	run.MemoryLost = in.PriorRuns && in.Memory.Runs == 0
	if in.Graph != nil {
		run.Seen = seenAgents(*in.Graph)
		// BV-273: the agents still here, so a gone finding of an agent that
		// left is not resolved.
		for _, n := range in.Graph.Nodes {
			if n.Kind == graph.KindAgent {
				run.Present = append(run.Present, n.ID)
			}
		}
	}
	failedRepos := map[string]bool{}
	if in.Graph != nil {
		var repos []string
		run.NotCheckedAgents, repos, run.NotCheckedAll = failedSourcesScope(*in.Graph, v.Coverage.SourcesFailed, in.RepoRoots)
		for _, r := range repos {
			failedRepos[r] = true
		}
	}
	for _, r := range in.ReposCompleted {
		// A repository holding a failed source was not checked in full.
		if c := graph.CanonicalPath(r); !failedRepos[c] {
			run.ReposComplete = append(run.ReposComplete, c)
		}
	}
	// BV-184: the dismissed findings that appeared this run are still observed
	// (only hidden from the score), so the memory tracks them too; this keeps
	// their «open since» date and stops a recovered finding from looking new.
	cur := make([]memory.Finding, 0, len(v.Findings)+len(v.Dismissed))
	for _, f := range append(append([]rules.Finding{}, v.Findings...), v.Dismissed...) {
		// MemoryUntracked rules are not tracked in the findings memory (F0a,
		// BV-107b); they carry a not_comparable verdict instead (see the
		// verdict loop).
		if MemoryUntracked[f.Rule] {
			continue
		}
		mf := memory.Finding{ID: f.ID, Rule: f.Rule, Severity: f.Severity, Repos: rules.FindingRepos(f, in.RepoRoots)}
		machine := rules.IsMachineFinding(f) // no agent: the credential is the key
		for i, n := range f.Evidence.Nodes {
			switch {
			case i == 0 && !machine:
				mf.Agent = n
			case strings.HasPrefix(n, "cred_"):
				mf.Creds = append(mf.Creds, n)
			}
		}
		cur = append(cur, mf)
	}
	next, verdicts, root := memory.Update(in.Memory, run, cur, in.Salt)
	root.Reset = in.MemoryReset
	setVerdict := func(f *rules.Finding) {
		if m, ok := verdicts[f.ID]; ok {
			f.Memory = &m
			return
		}
		// A MemoryUntracked rule (F0a, BV-107b): a not_comparable verdict
		// satisfies report.v2's required memory object and renders no memory
		// badge, while nothing is persisted to the memory file.
		f.Memory = &rules.FindingMemory{
			Verdict: memory.VerdictNotComparable, OpenSince: run.Date,
			FirstSeen: run.Date, Reappeared: 0,
		}
	}
	for i := range v.Findings {
		setVerdict(&v.Findings[i])
	}
	for i := range v.Dismissed {
		setVerdict(&v.Dismissed[i])
	}
	v.Memory, v.nextMemory, v.memoryPrev = root, next, in.Memory.Runs > 0
	v.resolved = resolvedItems(root.Resolved, in.PreviousFindings, in.Salt)
	v.teamRepos = in.TeamRepos
	v.tplScans = tplScans{claude: in.ClaudeSettings, grok: in.Grok, cursor: in.Cursor}
	v.memoryLost = run.MemoryLost
	v.NewAgents = root.NewAgents // A1: from the memory, not from v1
	if in.Graph != nil {
		// BV-91 (D4): the new and changed MCP lines pair the memory's refs with
		// each server's agent and destination from the graph.
		v.NewMCP = mcpServerLines(*in.Graph, root.NewMCP, in.Home)
		v.MCPChanged = mcpServerLines(*in.Graph, root.MCPChanged, in.Home)
	}
}

// CoverageNoteClaudeDesktopTwoConfigs is the stable catalog code for the
// coverage note of BV-193 D3: Claude Desktop has two configuration files (the
// standard install and the Microsoft Store/MSIX install) with different MCP
// servers, and RosmarOps lists both without guessing which the app uses.
const CoverageNoteClaudeDesktopTwoConfigs = "coverage.claude_desktop_two_configs"

// CoverageNoteWSLContainersNotRead is the fixed coverage line of the Windows
// review (BV-252, CTO-63 §4.3): RosmarOps for Windows does not look inside WSL
// or containers. It reads nothing new.
const CoverageNoteWSLContainersNotRead = "coverage.windows.wsl_containers_not_read"

// coverageNotes derives the informational coverage notes from the graph
// (BV-193 D3) and the system: the Claude Desktop two-configurations note, and
// on Windows always the WSL and containers line (BV-252).
func coverageNotes(g graph.Graph, hostOS string) []string {
	var notes []string
	if claudeDesktopTwoConfigs(g) {
		notes = append(notes, CoverageNoteClaudeDesktopTwoConfigs)
	}
	if hostOS == "windows" {
		notes = append(notes, CoverageNoteWSLContainersNotRead)
	}
	return notes
}

// claudeDesktopTwoConfigs reports whether Claude Desktop loads MCP servers from
// two configuration files whose server sets differ (CTO-22 Claude Desktop §2,
// D3): the standard-install config and the Microsoft Store (MSIX) config. Each
// mcp_server node carries its own config file in ConfigPath, so the servers are
// grouped by file and compared by name; two files with the same servers are not
// a note.
func claudeDesktopTwoConfigs(g graph.Graph) bool {
	byFile := map[string]map[string]bool{}
	for _, n := range g.Nodes {
		if n.Kind != graph.KindAgent || n.Type != graph.AgentMCPServer || n.Platform != "claude-desktop" {
			continue
		}
		if byFile[n.ConfigPath] == nil {
			byFile[n.ConfigPath] = map[string]bool{}
		}
		byFile[n.ConfigPath][n.Name] = true
	}
	if len(byFile) < 2 {
		return false
	}
	// Two or more config files: a note unless every file lists the same servers.
	var first map[string]bool
	for _, set := range byFile {
		if first == nil {
			first = set
			continue
		}
		if !sameStringSet(first, set) {
			return true
		}
	}
	return false
}

func sameStringSet(a, b map[string]bool) bool {
	if len(a) != len(b) {
		return false
	}
	for k := range a {
		if !b[k] {
			return false
		}
	}
	return true
}

// MemoryUntracked are the rules the findings memory does not track: their
// findings are not written to findings-memory.json and get a not_comparable
// verdict each run. The memory schema's rule enum is not theirs, and adding
// them would be a memory-schema change.
//   - package_known_malicious (decision F0a, BV-100): always red, re-derived
//     each run from the embedded threat-data snapshot.
//   - project_hook_runs_repo_script (BV-107b): BV-107 added the rule without
//     a memory decision, and writing it failed the memory's schema
//     validation, so the run stopped before saving its state.
//   - mcp_external_action (BV-117/BV-121): a stable configuration finding
//     re-derived each run; tracking it would need a memory-schema change,
//     which BV-121 does not sign.
//
// Every rule is either in the memory schema's enum or here
// (TestMemoryCoversEveryRule).
var MemoryUntracked = map[string]bool{
	rules.RulePackageKnownMalicious:     true,
	rules.RuleProjectHookRunsRepoScript: true,
	rules.RuleMCPExternalAction:         true,
	// BV-175: n8n findings are re-derived each run from the configuration and
	// the n8n folder; they are not in the memory schema's rule enum, so adding
	// them to it would be a memory-schema change.
	rules.RuleN8NMCPBridge:   true,
	rules.RuleN8NKeyWithData: true,
	// wallet_reachable is re-derived each run from the wallet folders
	// that exist; it is not in the memory schema's rule enum.
	rules.RuleWalletReachable: true,
	// home_folder_trusted is re-derived each run from the agents' lists of
	// trusted folders; it is not in the memory schema's rule enum.
	rules.RuleHomeFolderTrusted: true,
	// team_repo_agent_file_uncommitted is re-derived each run from the team
	// repositories' files; it is not in the memory schema's rule enum.
	rules.RuleTeamRepoAgentFileUncommitted: true,
	// mcp_shared_memory is re-derived each run from the MCP servers the
	// agents load; it is not in the memory schema's rule enum.
	rules.RuleMCPSharedMemory: true,
	// BV-193: computer_use_app_allowed is re-derived each run from Codex's
	// computer-use config; it is not in the memory schema's rule enum, so
	// adding it there would be a memory-schema change (owner sign-off).
	rules.RuleComputerUseAppAllowed: true,
	// BV-251: acts_without_you is re-derived each run from the wake sources
	// and the overview; it is not in the memory schema's rule enum.
	rules.RuleActsWithoutYou: true,
	// BV-264: the orchestrator rules are re-derived each run from Paperclip's
	// files at rest; they are not in the memory schema's rule enum.
	rules.RuleOrchestratorSkipsApprovals:    true,
	rules.RuleOrchestratorVulnerableVersion: true,
	rules.RuleOrchestratorNetworkListen:     true,
	rules.RuleOrchestratorOpenSignup:        true,
	// BV-268: the subagent rules are re-derived each run from the headers;
	// they are not in the memory schema's rule enum.
	rules.RuleSubagentAllTools:       true,
	rules.RuleSubagentPermissiveMode: true,
	rules.RuleSubagentHookCommand:    true,
	rules.RuleSubagentInlineMCP:      true,
	// BV-274: the two MCP rules are re-derived each run from the servers and
	// the settings; they are not in the memory schema's rule enum.
	rules.RuleMCPUnpinnedLaunch:     true,
	rules.RuleMCPProjectAutoApprove: true,
	// mcp_archived_reference_server is re-derived each run from the servers.
	rules.RuleMCPArchivedReferenceServer: true,
	// OpenBot Desktop's rules are re-derived each run from its files.
	rules.RuleOpenBotUsageDataOn:         true,
	rules.RuleOpenBotBrowserLink:         true,
	rules.RuleOpenBotHostCommandsAllowed: true,
	// opencode_browser_available is re-derived each run from the profile.
	rules.RuleOpenCodeBrowserAvailable: true,
	// maker_component_present is re-derived each run from the version.
	rules.RuleMakerComponentPresent: true,
}

// buildIndex computes the Agent Posture Score of the run (I1–I9).
func buildIndex(in V2Input, res rules.Result, v V2) (index.Index, map[string]map[string]int) {
	idx, proj, _ := buildIndexInput(in, res, v)
	return idx, proj
}

// buildIndexInput is buildIndex that also returns the index's input, which
// the report keeps in memory to score a group of findings fixed at once.
func buildIndexInput(in V2Input, res rules.Result, v V2) (index.Index, map[string]map[string]int, index.Input) {
	ii := index.Input{
		GraphBuilt: in.Graph != nil, Inference: inference(in.bases()),
		Findings: v.Findings, Today: v.Today, MediumReadable: map[string]int{},
		SourcesFailed: v.Coverage.SourcesFailed, Repos: len(in.RepoRoots),
		RulesVersion: rules.Version, KnowledgeVersion: knowledge.CompositeOf(in.bases()), Previous: in.Previous,
	}
	if in.Graph != nil {
		for _, n := range in.Graph.Nodes {
			switch {
			case n.Kind == graph.KindAgent && n.Type == graph.AgentAIClient:
				ii.Agents = append(ii.Agents, index.Agent{ID: n.ID, Name: n.Name, Product: n.Platform, ConfigDir: n.ConfigPath})
			case n.Kind == graph.KindAgent && n.Type == graph.AgentExtension:
				// An agent extension is present, never evaluated (A3): the
				// machine score is then not available (I5).
				ii.Agents = append(ii.Agents, index.Agent{ID: n.ID, Name: n.Name, Product: n.Platform})
			}
		}
	}
	for agent, creds := range res.MediumReadable {
		ii.MediumReadable[agent] = len(creds)
	}
	idx := index.Compute(ii)
	if in.Graph == nil {
		// No graph: no agent is known; the score is unavailable, not "not
		// applicable" (fail-secure, I5).
		idx.Machine = index.MachineScore{Score: index.Score{Unavailable: index.ReasonCoverage}}
	}
	idx.HistoryReset = in.HistoryReset
	return idx, index.ActionProjections(ii), ii
}

func statusRank(s finding.Status) int {
	switch s {
	case finding.StatusRed:
		return 2
	case finding.StatusGreen:
		return 0
	}
	return 1
}

// HiddenEntry is one allow_list entry that hid warnings in this run (B9):
// its list, its identifier and note as written, and how many it hid.
type HiddenEntry struct {
	List, ID, Note string
	Count          int
}

// hiddenEntries groups hits by entry, sorted by list, id and note.
func hiddenEntries(hits []config.AllowHit) []HiddenEntry {
	n := map[config.AllowHit]int{}
	for _, h := range hits {
		n[h]++
	}
	out := make([]HiddenEntry, 0, len(n))
	for h, c := range n {
		out = append(out, HiddenEntry{List: h.List, ID: h.ID, Note: h.Note, Count: c})
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.List != b.List {
			return a.List < b.List
		}
		if a.ID != b.ID {
			return a.ID < b.ID
		}
		return a.Note < b.Note
	})
	return out
}

// HiddenCount is the number of warnings the configuration hid (B9).
func (v V2) HiddenCount() int {
	n := 0
	for _, e := range v.hidden {
		n += e.Count
	}
	return n
}

// reduceV2 is the v2 graph's status: the most severe finding's, and at
// least yellow when any source of the graph could not be read (decision
// 2026-10-27, blindaje, B6; invariant 4). Every source in sources_failed is
// an agent's: a configuration or instructions file, or a credential file
// an agent can reach; what was not read is never reported as clean.
func reduceV2(fs []rules.Finding, failed []graph.SourceFailed) finding.Status {
	s := finding.StatusGreen
	if len(failed) > 0 {
		s = finding.StatusYellow
	}
	for _, f := range fs {
		s = maxStatus(s, finding.Status(f.Severity))
	}
	return s
}

func maxStatus(a, b finding.Status) finding.Status {
	return []finding.Status{finding.StatusGreen, finding.StatusYellow, finding.StatusRed}[max(statusRank(a), statusRank(b))]
}

func scanErrorScopes(errs []finding.ScanError) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, e := range errs {
		if !seen[e.Scope] {
			seen[e.Scope] = true
			out = append(out, e.Scope)
		}
	}
	sort.Strings(out)
	return out
}

// reportedFiles are the files (canonical) of the credentials v2 findings
// report: each location's part before ":<line>" or "#".
func reportedFiles(fs []rules.Finding) map[string]bool {
	out := map[string]bool{}
	for _, f := range fs {
		if f.Rule != rules.RuleCredReadAndSend && f.Rule != rules.RuleCredReadable && f.Rule != rules.RuleCredInGit {
			continue
		}
		for _, file := range graph.CredentialFiles(graph.Node{Locations: f.Evidence.Locations}) {
			out[graph.CanonicalPath(file)] = true
		}
	}
	return out
}

// legacyFile is the file of a v1 finding: its evidence file, under its
// repository when the file is relative.
func legacyFile(f finding.Finding) string {
	file := f.Evidence.File
	if file == "" || f.Evidence.RepoPath == "" || strings.HasPrefix(file, "/") || strings.Contains(file, ":") {
		return file
	}
	return strings.TrimRight(f.Evidence.RepoPath, `/\`) + "/" + file
}

// legacyMember is what identifies a v1 finding, read from its evidence
// (BV-39): never a preview or a value.
//   - repository secrets: repository + file; history: repository + the
//     commit's first 12 characters;
//   - vscode_extension_new: the extension id;
//   - mcp_*: server (client);
//   - scheduled_task_*: Extra task_name;
//   - the rest, the most specific field: package.json and the script name
//     (lifecycle), the file (workflows, hooks), core.hooksPath (its
//     value), the repository (scan_timeout), kind and value (Defender
//     exclusions), the profile paths (shell profile), manager and
//     package@version (global packages), npmrc_path for a registry (the
//     registry URL can carry credentials), else the file or repository.
func legacyMember(f finding.Finding) string {
	e := f.Evidence
	in := func(file string) string {
		if file == "" {
			return e.RepoPath
		}
		return legacyFile(finding.Finding{Evidence: finding.Evidence{RepoPath: e.RepoPath, File: file}})
	}
	switch {
	case f.Category == "secret_tracked" || f.Category == "env_tracked":
		return in(e.File)
	case f.Category == "secret_in_history":
		commit := e.CommitSHA
		if len(commit) > 12 {
			commit = commit[:12]
		}
		return strings.TrimSpace(e.RepoPath + " @ " + commit)
	case f.Category == "vscode_extension_new":
		return e.ExtensionID
	case strings.HasPrefix(f.Category, "mcp_"):
		if e.MCPServer == "" {
			return ""
		}
		return e.MCPServer + " (" + e.MCPClient + ")"
	case strings.HasPrefix(f.Category, "scheduled_task_"):
		return extra(e, "task_name")
	case f.Category == "lifecycle_script_with_network":
		return in(e.File) + " " + extra(e, "script_name")
	case f.Category == "core_hookspath_redirected":
		return e.RepoPath + " core.hooksPath=" + extra(e, "core_hooks_path")
	case f.Category == "av_exclusion_new":
		return extra(e, "exclusion_kind") + " " + extra(e, "exclusion_value")
	case f.Category == "shell_profile_modified":
		var paths []string
		for _, k := range extraKeys(e) {
			if strings.HasPrefix(k, "profile_") && strings.HasSuffix(k, "_path") {
				paths = append(paths, extra(e, k))
			}
		}
		return strings.Join(paths, ", ")
	case f.Category == "global_package_new":
		return extra(e, "package_manager") + " " + extra(e, "package_name") + "@" + extra(e, "package_version")
	case f.Category == "config_key_case_conflict": // B5: the file and the key
		return in(e.File) + "#" + extra(e, "key")
	case f.Category == "npm_registry_non_standard":
		return extra(e, "npmrc_path")
	}
	return in(e.File)
}

// extra reads a string from a finding's Extra map.
func extra(e finding.Evidence, key string) string {
	switch m := e.Extra.(type) {
	case map[string]string:
		return m[key]
	case map[string]any:
		if s, ok := m[key].(string); ok {
			return s
		}
	}
	return ""
}

// extraKeys are the keys of a finding's Extra map, sorted.
func extraKeys(e finding.Evidence) []string {
	var keys []string
	switch m := e.Extra.(type) {
	case map[string]string:
		for k := range m {
			keys = append(keys, k)
		}
	case map[string]any:
		for k := range m {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	return keys
}

func uniqueSorted(ss []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, s := range ss {
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out
}

// groupLegacy groups v1 findings by (category, pattern or detail, family).
// A finding with no detail (outside the repository checks) is a group of
// its own; one outside every repository has family "". A group with a
// finding in a file of a credential v2 reports is also_in_v2 (dedup by
// file, BV-38).
func groupLegacy(fs []finding.Finding, fams map[string]string, v2Files map[string]bool) []LegacyGroup {
	type key struct{ category, detail, family string }
	groups := map[key]*LegacyGroup{}
	repos := map[key]map[string]bool{}
	for _, f := range fs {
		detail := f.GroupDetail
		if detail == "" {
			// A finding outside the repository checks: its readable
			// identifier, not its hashed id (BV-39).
			if detail = legacyMember(f); detail == "" {
				detail = f.ID
			}
		}
		family := ""
		if f.Evidence.RepoPath != "" {
			family = f.Evidence.RepoPath
			if fam, ok := fams[graph.CanonicalPath(f.Evidence.RepoPath)]; ok {
				family = fam
			}
		}
		k := key{f.Category, detail, family}
		g, ok := groups[k]
		if !ok {
			g = &LegacyGroup{Category: f.Category, Detail: detail, Family: family, Severity: string(f.Severity)}
			groups[k] = g
			repos[k] = map[string]bool{}
		}
		g.Count++
		g.FindingIDs = append(g.FindingIDs, f.ID)
		if file := legacyFile(f); file != "" && v2Files[graph.CanonicalPath(file)] {
			g.AlsoInV2 = true
		}
		if severityOrder(f.Severity) < severityOrder(finding.Severity(g.Severity)) {
			g.Severity = string(f.Severity)
		}
		if f.Evidence.RepoPath != "" {
			repos[k][f.Evidence.RepoPath] = true
		}
		if m := legacyMember(f); m != "" {
			g.members = append(g.members, m)
		}
	}
	out := make([]LegacyGroup, 0, len(groups))
	for k, g := range groups {
		g.Repos = []string{}
		for r := range repos[k] {
			g.Repos = append(g.Repos, r)
		}
		sort.Strings(g.Repos)
		sort.Strings(g.FindingIDs)
		g.members = uniqueSorted(g.members)
		out = append(out, *g)
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if sa, sb := severityOrder(finding.Severity(a.Severity)), severityOrder(finding.Severity(b.Severity)); sa != sb {
			return sa < sb
		}
		if a.Category != b.Category {
			return a.Category < b.Category
		}
		if a.Detail != b.Detail {
			return a.Detail < b.Detail
		}
		return a.Family < b.Family
	})
	return out
}

// RenderV2JSON serialises v and validates it against the embedded
// report.v2 schema: an invalid report is an error, never written.
func RenderV2JSON(v V2) ([]byte, error) {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("marshal report v2: %w", err)
	}
	schema, err := schemaval.Compile(schemas.ReportV2Schema)
	if err != nil {
		return nil, fmt.Errorf("compile report v2 schema: %w", err)
	}
	result, err := schema.Validate(data)
	if err != nil {
		return nil, fmt.Errorf("validate report v2: %w", err)
	}
	if !result.Valid() {
		msgs := ""
		for _, e := range result.Errors() {
			msgs += "\n  " + e.String()
		}
		return nil, fmt.Errorf("report v2 fails schema validation:%s", msgs)
	}
	return append(data, '\n'), nil
}

// V2Counts are the red and yellow findings of v2.
func V2Counts(v V2) (red, yellow int) {
	for _, f := range v.Findings {
		switch f.Severity {
		case rules.SeverityRed:
			red++
		case rules.SeverityYellow:
			yellow++
		}
	}
	return red, yellow
}

// FilenameV2 is Filename with the run's status (the highest of v1 and v2,
// fail-secure) and the red and yellow counts of v2 only (BV-39).
func FilenameV2(r Report, v V2) string {
	r.Header.Status = v.Status
	r.Header.Counts.Red, r.Header.Counts.Yellow = V2Counts(v)
	return Filename(r)
}

// ConsoleSummary is the run's two console lines, from the catalog
// (BV-39): the status and the v2 and legacy counts, then the report path.
func ConsoleSummary(v V2, cat catalog.Catalog, path string) string {
	red, yellow := RowCounts(v) // BV-55: rows, as the report shows them
	summary := cat.Text("console.summary", map[string]string{
		"status": cat.Text("report.status."+v.Status, nil),
		"red":    strconv.Itoa(red), "yellow": strconv.Itoa(yellow),
		"legacy_red": strconv.Itoa(v.Legacy.Counts.Red), "legacy_yellow": strconv.Itoa(v.Legacy.Counts.Yellow),
	})
	// BV-252: the Windows review's fixed WSL and containers line, in the
	// console too.
	for _, n := range v.Coverage.Notes {
		if n == CoverageNoteWSLContainersNotRead {
			summary += "\n" + cat.Text(n, nil)
		}
	}
	return summary + "\n" + cat.Text("console.report", map[string]string{"path": path}) + "\n"
}

// WriteV2 writes the run's report files to dir: the Markdown (the v2
// report, with v1 in its legacy section), the v1 JSON sidecar as before,
// and report.v2.json. The v2 JSON is validated before anything is written.
// The Markdown is the technical report: always English, whatever --lang
// (BV-45).
func WriteV2(r Report, v V2, loc *time.Location, dir string) (mdPath, jsonPath, v2Path string, err error) {
	cat, err := catalog.Load(catalog.DefaultLang)
	if err != nil {
		return "", "", "", fmt.Errorf("message catalog: %w", err)
	}
	v2JSON, err := RenderV2JSON(v)
	if err != nil {
		return "", "", "", err
	}
	v1JSON, err := RenderJSON(r)
	if err != nil {
		return "", "", "", err
	}
	// BV-203 point 5: report.json is NOT gated on report.v1 validation here.
	// report.v1 is the legacy, being-retired schema (CLAUDE.md); its findings
	// `category` enum is frozen and does not list the finding codes the v2-era
	// engine now emits (BV-140/BV-193/BV-198 agents), so a real v1 report never
	// validates against it. Gating the write would abort every real run, and
	// extending report.v1.json's enum is a schema change for Albert to sign.
	// So report.json validation is deferred: see the release note. The two
	// outputs the product still lives by are gated — the v2 report in
	// RenderV2JSON and the space view in RenderSpaceViewJSON — and what leaves
	// the machine (results.v1) is validated in internal/results.
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", "", "", fmt.Errorf("create report dir %s: %w", dir, err)
	}
	// BV-183: fixed names, overwritten each run, in the data directory the
	// caller passes (no longer the dated report-<date>__… names).
	mdPath = filepath.Join(dir, MarkdownFileName)
	jsonPath = filepath.Join(dir, JSONFileName)
	v2Path = filepath.Join(dir, V2FileName)
	if err := os.WriteFile(mdPath, []byte(RenderV2Markdown(v, cat, loc)), 0o600); err != nil {
		return "", "", "", fmt.Errorf("write markdown report: %w", err)
	}
	if err := os.WriteFile(jsonPath, v1JSON, 0o600); err != nil {
		return "", "", "", fmt.Errorf("write json sidecar: %w", err)
	}
	if err := os.WriteFile(v2Path, v2JSON, 0o600); err != nil {
		return "", "", "", fmt.Errorf("write report v2: %w", err)
	}
	return mdPath, jsonPath, v2Path, nil
}

// sandboxBlockedProjects are the projects where a Claude Code agent's sandbox
// cannot read the project itself (graph.SandboxBlocksOwnProject), as ~/… paths,
// each once, in repoRoots order.
func sandboxBlockedProjects(g graph.Graph, repoRoots []string, home string) []string {
	nodes := make(map[string]graph.Node, len(g.Nodes))
	for _, n := range g.Nodes {
		nodes[n.ID] = n
	}
	caps := map[string][]graph.Node{}
	for _, e := range g.Edges {
		if e.Type != graph.EdgeHas {
			continue
		}
		if a, c := nodes[e.From], nodes[e.To]; a.Kind == graph.KindAgent && a.Platform == knowledge.ClaudeCodeProduct && c.InForce {
			caps[e.From] = append(caps[e.From], c)
		}
	}
	blocked := map[string]bool{}
	for _, cs := range caps {
		for _, r := range graph.SandboxBlocksOwnProject(cs, repoRoots, home) {
			blocked[r] = true
		}
	}
	var out []string
	for _, r := range repoRoots {
		if blocked[r] {
			out = append(out, TildePath(r, home))
			delete(blocked, r)
		}
	}
	return out
}

// desktopExtensions are the extension ids the report lists for Claude
// Desktop (BV-277): none when its managed policy turns extensions off.
func desktopExtensions(s platform.ClaudeDesktopScan) []string {
	if !s.Present || (s.Managed.Extensions != nil && !*s.Managed.Extensions) {
		return nil
	}
	return s.Extensions
}

// failedSourcesScope is what this run's failed sources leave unchecked: the
// repositories they are in (canonical paths, the innermost root that holds
// each), else the agents whose configuration folder holds them (graph ids).
// all is true when a failed source is in neither, so nothing that this run
// did not see can be called fixed.
func failedSourcesScope(g graph.Graph, failed []graph.SourceFailed, roots []string) (agents, repos []string, all bool) {
	seenAgent, seenRepo := map[string]bool{}, map[string]bool{}
	for _, sf := range failed {
		best := ""
		for _, r := range roots {
			if graph.Within(r, sf.Path) && len(r) > len(best) {
				best = r
			}
		}
		if best != "" {
			if c := graph.CanonicalPath(best); !seenRepo[c] {
				seenRepo[c] = true
				repos = append(repos, c)
			}
			continue
		}
		owned := false
		for _, n := range g.Nodes {
			if n.Kind != graph.KindAgent || n.ConfigPath == "" {
				continue
			}
			if graph.CanonicalPath(n.ConfigPath) == graph.CanonicalPath(sf.Path) || graph.Within(n.ConfigPath, sf.Path) {
				owned = true
				if !seenAgent[n.ID] {
					seenAgent[n.ID] = true
					agents = append(agents, n.ID)
				}
			}
		}
		if !owned {
			all = true
		}
	}
	sort.Strings(agents)
	sort.Strings(repos)
	return agents, repos, all
}
