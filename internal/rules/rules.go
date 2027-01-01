// Package rules is the rules layer of the v2 report (decision 2026-10-24,
// informe legible, E1–E13 with A1 and A2): it reads the built capability
// graph and turns it into findings, each with its actions, and picks the one
// thing to do today. It is judgement, not knowledge: what a product does is
// in the graph and the knowledge base; what counts as dangerous is here.
//
// It is a pure function over its input: no I/O. Findings carry ids, enums,
// codes and technical detail only; the text shown to people comes from the
// message catalog by code.
package rules

import (
	"log/slog"
	"path"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/qtorb/rosmarops/internal/config"
	"github.com/qtorb/rosmarops/internal/declared"
	"github.com/qtorb/rosmarops/internal/finding"

	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/knowledge"
	"github.com/qtorb/rosmarops/internal/knownfolders"
	"github.com/qtorb/rosmarops/internal/platform"
)

// Version is the rules version recorded in the report's provenance, and
// RuleVersion the version of each rule. Neither enters a finding id.
const (
	Version     = "6" // BV-249: startup files (b-iii), Antigravity auto in its sandbox
	RuleVersion = "3" // BV-117/BV-121: added mcp_external_action
)

// Rule codes (§1).
const (
	RuleCredReadAndSend                  = "cred_read_and_send"
	RuleCredReadable                     = "cred_readable"
	RuleForeignAgentConfigWritable       = "foreign_agent_config_writable"
	RuleForeignAgentInstructionsWritable = "foreign_agent_instructions_writable"
	RuleOwnInstructionsWritable          = "own_instructions_writable"
	RuleOwnConfigWritable                = "own_config_writable"
	RulePackageKnownMalicious            = "package_known_malicious"
	RuleProjectHookRunsRepoScript        = "project_hook_runs_repo_script"
	RuleComputerUseAppAllowed            = "computer_use_app_allowed"
)

// AllRules lists every rule code.
var AllRules = []string{
	RuleCredReadAndSend, RuleCredReadable, RuleCredInGit,
	RuleForeignAgentConfigWritable, RuleForeignAgentInstructionsWritable,
	RuleOwnInstructionsWritable, RuleOwnConfigWritable, RulePackageKnownMalicious,
	RuleProjectHookRunsRepoScript, RuleMCPExternalAction,
	RuleN8NMCPBridge, RuleN8NKeyWithData, RuleComputerUseAppAllowed, RuleActsWithoutYou,
	RuleOrchestratorSkipsApprovals, RuleOrchestratorVulnerableVersion, RuleOrchestratorNetworkListen, RuleOrchestratorOpenSignup,
	RuleSubagentAllTools, RuleSubagentPermissiveMode, RuleSubagentHookCommand, RuleSubagentInlineMCP,
	RuleMCPUnpinnedLaunch, RuleMCPProjectAutoApprove, RuleMCPArchivedReferenceServer,
	RuleOpenBotUsageDataOn, RuleOpenBotBrowserLink, RuleOpenBotHostCommandsAllowed,
	RuleWalletReachable, RuleMCPSharedMemory, RuleOpenCodeBrowserAvailable, RuleHomeFolderTrusted,
	RuleTeamRepoAgentFileUncommitted, RuleMakerComponentPresent,
}

// AssumeCodeLauncherRule marks a way that rests on the code launcher table
// (D4): an execute_shell allow rule counted as an unrestricted shell.
const AssumeCodeLauncherRule = graph.AssumeCodeLauncherRule

// AssumeAuxModelPermits: a smart-mode action was allowed by Hermes Agent's
// auxiliary approval model, which RosmarOps cannot confirm at rest (BV-111,
// point 3). Same pattern as graph.AssumeAutoClassifierPermits: a premise, so
// it lowers the finding's confidence to medium.
const AssumeAuxModelPermits = "aux_model_permits"

// AssumeHermesBackendUnknown: Hermes Agent's terminal.backend is a value
// RosmarOps does not recognize, treated as running on the computer (BV-111,
// follow-up). The {backend} parameter carries the value, redacted and cut.
const AssumeHermesBackendUnknown = "hermes_backend_unknown"

// CTO-16 (BV-140) assumptions for Codex and Grok Build. Codes only; no schema
// change. Their catalog texts are signed by Albert (unknown.<code>).
const (
	// AssumeReviewerModelPermits: the step depends on the vendor's reviewer
	// model allowing it — Codex's auto_review, Antigravity's agentMode:auto and
	// Copilot's Assisted (CTO-16 §6, point 6). A premise, like
	// auto_classifier_permits, so it lowers confidence to medium.
	AssumeReviewerModelPermits = "reviewer_model_permits"
	// AssumeLaunchFlagsNotReadable: a launch flag such as --yolo, an environment
	// variable or a choice made during the session is not visible at rest. Used
	// by Codex and by Grok Build (CTO-16 point 7).
	AssumeLaunchFlagsNotReadable = "launch_flags_not_readable"
	// AssumeExecRulesNotEvaluated: Codex's rules\*.rules are not parsed; assume
	// they can let commands run without asking (CTO-16 point 8).
	AssumeExecRulesNotEvaluated = "exec_rules_not_evaluated"
	// AssumeWindowsSandboxUnknown: Codex has no [windows] sandbox set; it picks
	// an implementation at launch. Assume the least-isolating one (CTO-16
	// point 9).
	AssumeWindowsSandboxUnknown = "windows_sandbox_unknown"

	// AssumeAutoWithoutSandboxUnknown (BV-249 §4, CTO-59 §3): Antigravity CLI in
	// «auto» runs its terminal in its sandbox; without that sandbox on the
	// system, its documentation does not say what «auto» does.
	AssumeAutoWithoutSandboxUnknown = "auto_without_sandbox_unknown"
	// AssumeCompatCellRemoteUnknown: a Grok Build compatibility cell has no
	// value in the file and xAI may set it remotely; assume it is on (CTO-16
	// point 10).
	AssumeCompatCellRemoteUnknown = "compat_cell_remote_unknown"
	// AssumeAgentModelJudgesCommandSafety: in old Cline versions the agent's own
	// model decided which command was "safe"; RosmarOps cannot check that
	// judgement at rest (BV-193, CTO-22 Cline §4, signed point 5). A premise.
	AssumeAgentModelJudgesCommandSafety = "agent_model_judges_command_safety"
	// AssumeDefaultModeDependsOnVersion: Antigravity CLI changed its default
	// agentMode to auto in 1.5.7 and RosmarOps cannot read the installed
	// version. With agentMode not written, RosmarOps takes that factory Auto,
	// and the rows whose decider depends on it carry this caveat: an older
	// version asks instead. Not a premise and not hidden-at-rest: it changes
	// no score and no class by itself; the factory Auto does.
	AssumeDefaultModeDependsOnVersion = "default_mode_depends_on_version"
	// AssumeWSLWindowsDriveReadable (BV-252, CTO-63 §4.3): the review runs in
	// WSL (hostenv) and the agent does not keep its reads out of /mnt, where
	// the Windows drive is; RosmarOps for Linux does not review what is there.
	// On the reads row only; it changes no score and no class.
	AssumeWSLWindowsDriveReadable = "wsl_windows_drive_readable"
)

// AllAssumptions lists every assumption a finding can carry: the graph's and
// code_launcher_rule.
var AllAssumptions = []string{
	graph.AssumeProcessRunsAsUser, graph.AssumeVersionAsDocumented, graph.AssumeBashToolAvailable,
	graph.AssumeNoPreToolUseHookBlocks, graph.AssumeAutoClassifierPermits, graph.AssumeReadDenyPartial,
	graph.AssumeShellWriteUnchecked, graph.AssumeEditRulePartial, graph.AssumeAutoModeAvailable,
	graph.AssumeUIModeChoiceUnknown, AssumeCodeLauncherRule,
	graph.AssumeIDERunModeNotReadable, graph.AssumeThirdPartyImportsNotReadable, graph.AssumeSandboxPlatformUnknown,
	graph.AssumeConfigFileProtectionUnknown, graph.AssumeTeamPolicyUnknown, AssumeRemoteVisibilityUnknown,
	AssumeAuxModelPermits, AssumeHermesBackendUnknown,
	AssumeReviewerModelPermits, AssumeLaunchFlagsNotReadable, AssumeExecRulesNotEvaluated,
	AssumeWindowsSandboxUnknown, AssumeCompatCellRemoteUnknown, AssumeAgentModelJudgesCommandSafety,
	AssumeDefaultModeDependsOnVersion,
	graph.AssumeDeclaredByYou, graph.AssumeNotDeclared, graph.AssumeMeasuredLocalSetting,
	graph.AssumeStartupFileRunsLater, AssumeAutoWithoutSandboxUnknown,
	AssumeLaunchStateUnknown, AssumeSandboxAutoAllowByVersion,
	AssumeWSLWindowsDriveReadable,
	AssumeOrchestratorAgentConfigured,
	AssumeOrchestratorSettingsNotRead,
}

// premiseAssumptions say the way depends on a model or a mode RosmarOps
// cannot confirm at rest: one is enough for confidence medium (§1, E4). The
// others (base and partial-way) leave confidence high.
var premiseAssumptions = map[string]bool{
	AssumeLaunchStateUnknown: true, // BV-251: whether the wake source runs is not seen
	// BV-264: which agents an orchestrator has configured is only in its
	// database.
	AssumeOrchestratorAgentConfigured: true,
	AssumeOrchestratorSettingsNotRead: true,
	graph.AssumeAutoClassifierPermits: true,
	graph.AssumeAutoModeAvailable:     true,
	graph.AssumeUIModeChoiceUnknown:   true,
	graph.AssumeIDERunModeNotReadable: true,
	AssumeAuxModelPermits:             true,
	// BV-248 (CTO-56 §1.3): what the person declared, or its least controlled
	// case, is not a reading.
	graph.AssumeDeclaredByYou: true,
	graph.AssumeNotDeclared:   true,
	// A reviewer model decides the step (CTO-16): a premise, confidence medium.
	AssumeReviewerModelPermits: true,
}

// Severities, confidences and radii.
const (
	SeverityRed    = "red"
	SeverityYellow = "yellow"

	ConfidenceHigh   = "high"
	ConfidenceMedium = "medium"

	RadiusAnyProject  = "any_project"
	RadiusSameProject = "same_project"
)

// Credential classes (§1, the class table of the rules layer).
const (
	ClassHigh         = "high"
	ClassMedium       = "medium"
	ClassLow          = "low"
	ClassUnclassified = "unclassified"
)

// AllClasses lists the classes in posture order.
var AllClasses = []string{ClassHigh, ClassMedium, ClassLow, ClassUnclassified}

// Posture codes (§6, A2).
const (
	PostureReadableWithoutPrompt = "posture.credentials_readable_without_prompt"
	PostureInTemplatesOnly       = "posture.credentials_in_templates_only"
)

// AllPostures lists every posture code.
var AllPostures = []string{PostureReadableWithoutPrompt, PostureInTemplatesOnly, PostureEnvFilesTracked}

// TodayNothingUrgent is the today code when there is no finding.
const TodayNothingUrgent = "today.nothing_urgent"

// classOf is the class table (§1): type + service + observed_scope.
//   - high: Supabase service_role or secret, Stripe secret keys, db
//     credentials, AWS;
//   - medium: model API keys (OpenAI, OpenRouter, Anthropic);
//   - low: Supabase publishable and anon;
//   - everything else is unclassified (medium until classified).
//
// A private key (type private_key, CTO-7 change 4) is high.
func classOf(cred graph.Node, scope string) string {
	switch {
	case cred.Type == graph.CredentialPrivateKey:
		return ClassHigh
	case cred.Service == "supabase" && (scope == "service_role" || scope == "secret"):
		return ClassHigh
	case cred.Service == "supabase" && (scope == "publishable" || scope == "anon"):
		return ClassLow
	case cred.Type == graph.CredentialDBCredential:
		return ClassHigh
	case cred.Type == graph.CredentialAPIKey && (cred.Service == "stripe" || cred.Service == "aws"):
		return ClassHigh
	case cred.Type == graph.CredentialAPIKey && (cred.Service == "openai" || cred.Service == "openrouter" || cred.Service == "anthropic"):
		return ClassMedium
	// An Amazon Bedrock API key spends on the AWS account's models, like the
	// other model keys; it does not open the rest of the account.
	case cred.Type == graph.CredentialAPIKey && cred.Service == "aws_bedrock":
		return ClassMedium
	// Payment keys classified by variable name (AP-10 Anexo 1, point 3):
	// medium, not high, because the name does not tell production from test.
	case cred.Type == graph.CredentialAPIKey && (cred.Service == "paypal" || cred.Service == "adyen" || cred.Service == "square" || cred.Service == "braintree"):
		return ClassMedium
	// Stripe's webhook signing secret: medium, it signs the events
	// Stripe sends but does not move money.
	case cred.Type == graph.CredentialWebhookSecret && cred.Service == "stripe":
		return ClassMedium
	// A secret of an MCP server known by its variable's name (BV-274):
	// medium, the name says it is a secret but not of what.
	case cred.SecretByName:
		return ClassMedium
	}
	return ClassUnclassified
}

// ClassOf is the public class table: the class of a credential node given
// its observed scope (BV-119, for the space-view keys list). It is the one
// source of truth the report shares with the engine; see classOf.
func ClassOf(cred graph.Node, scope string) string { return classOf(cred, scope) }

// isTemplate reports a template file (A2): .env.example, .env.sample,
// .env.template, or a name ending in .example.
func isTemplate(file string) bool {
	base := strings.ToLower(path.Base(strings.ReplaceAll(file, `\`, "/")))
	switch base {
	case ".env.example", ".env.sample", ".env.template":
		return true
	}
	return strings.HasSuffix(base, ".example")
}

// Input is what the rules read.
type Input struct {
	Graph graph.Graph
	Base  knowledge.Base

	// Bases are the knowledge bases by product (decision 2026-10-25, Cursor):
	// each agent is evaluated with its product's. A product missing here
	// uses Base.
	Bases map[string]knowledge.Base

	// RepoRoots are the configured repositories, and Families maps each
	// canonical root (graph.CanonicalPath) to the root of its family's first
	// repository (BV-33). A root missing from Families is its own family.
	RepoRoots []string
	Families  map[string]string

	// The secrets committed in the repositories, as the scan found them
	// (decision 2026-10-24, memoria, §2.2): every occurrence, where the
	// graph keeps one committed_in edge per credential and repository.
	// Without them, the edges stand for the occurrences.
	Committed []finding.CommittedSecret
	// Rotated and Fixtures are allow_list.rotated_credentials and
	// test_fixtures (M9, M10); ConfigFile the configuration file the
	// rotate_credential action edits, as shown; Now the run's time.
	Rotated    []config.AllowEntryRotated
	Fixtures   []config.AllowEntryTestFixture
	ConfigFile string
	Now        time.Time

	// Dismissed are allow_list.dismissed (BV-184): findings the person
	// marked «No me afecta». A finding whose id is here is moved out of the
	// scored findings into Result.Dismissed, so it no longer counts in the
	// score nor reaches the report's «what remains» or the space package.
	Dismissed []config.AllowEntryDismissed
	// TeamRepos are the clones of team repositories the repository scan
	// reached: team_repo_agent_file_uncommitted reads them.
	TeamRepos []graph.TeamRepository

	// Accepted are allow_list.accepted («Lo asumo», BV-235 R3): a finding
	// whose id is here stays in the scored findings, marked with the date.
	Accepted []config.AllowEntryAccepted

	// ClaudeSettings is the Claude Code settings scan, for the model
	// provider's variables (T12); Home the user's home folder, for the
	// probe's target outside the roots (annex 2). Both optional.
	ClaudeSettings *platform.ClaudeSettingsScan
	Home           string

	// Hermes is the Hermes Agent scan (BV-111): the overview reads each
	// agent's terminal.backend from it (local, an isolated backend, or an
	// unrecognized value treated as local) to scope its read/write/shell
	// rows. Optional.
	Hermes platform.HermesScan

	// Paperclip is the Paperclip orchestrator scan (BV-264, CTO-75): the
	// orchestrator rules read its version, listen address and sign-up setting
	// from it. Optional.
	Paperclip platform.PaperclipScan
	// Orchestrators are Paseo, Claude Squad, Orca and Claude Code's
	// subagents at rest (BV-268): Paseo's listen address and the subagents'
	// headers, which the graph does not carry.
	Orchestrators platform.OrchestratorScan

	// Codex is the OpenAI Codex scan (BV-140): the overview reads each agent's
	// layers from it to know when its commands rest on rules it does not parse
	// (exec_rules_not_evaluated) and when no Windows sandbox is set
	// (windows_sandbox_unknown). Optional.
	Codex platform.CodexScan

	// Muse is Meta's Muse Code scan: the overview reads its settings.json for
	// what it sends to Meta. Optional.
	Muse platform.MuseScan

	// Strix is the Strix scan: the overview reads STRIX_TELEMETRY from it
	// for what it sends to its maker. Optional.
	Strix platform.StrixScan

	// Shannon is the Shannon scan: the overview reads which provider
	// sections its config.toml holds for who receives what it reads.
	// Optional.
	Shannon platform.ShannonScan

	// Grok is the xAI Grok Build scan (BV-140): the overview reads its compat
	// cells to know when a cell has no value in the file and could be decided
	// remotely (compat_cell_remote_unknown). Optional.
	Grok platform.GrokScan

	// Cline is the Cline extension scan (BV-193): the overview reads its
	// migration version to tell whether a pre-migration version let the agent's
	// own model judge command safety (agent_model_judges_command_safety).
	// Optional.
	Cline platform.ClineScan

	// ClaudeDesktop is Claude Desktop's scan (BV-277): the overview reads
	// whether it has desktop extensions, assumed active, and whether the
	// managed policy turns them off. Optional.
	ClaudeDesktop platform.ClaudeDesktopScan

	// Antigravity is the Antigravity CLI scan (BV-244): the overview reads
	// whether agentMode is written, for default_mode_depends_on_version.
	// Optional: without it (Present false) the assumption is not added.
	Antigravity platform.AntigravityScan

	// OpenCode are OpenCode and Kilo Code at rest: opencode_browser_available
	// reads OpenCode's browser profile and whether its configuration denies
	// the browser. Optional.
	OpenCode []platform.OpenCodeScan

	// Declared are the person's answers (BV-248), product → question →
	// option: Grok Bot's account answers (B2–B4) give its cloud risk kinds
	// (CTO-56 §2.3). Optional.
	Declared map[string]map[string]string
	// GrokBot is the Grok Bot scan (BV-248, CTO-57): what settings.json gave
	// for B1 and B2. Optional.
	GrokBot platform.GrokBotScan
	// Cursor is the Cursor scan, for which of C1–C4 apply; DeclaredAt is when
	// each product's answers were given (RFC 3339). Optional.
	Cursor     platform.CursorScan
	DeclaredAt map[string]string

	// Gemini is the Gemini CLI scan: home_folder_trusted reads its
	// trustedFolders.json and whether folder trust is on. Optional.
	Gemini platform.GeminiScan
	// KnownFolders are the person's home, Downloads and Desktop folders, for
	// home_folder_trusted. Optional: without a home folder the rule is off.
	KnownFolders knownfolders.Folders
	// PersonalApps are the personal-data apps whose folder exists (Windows
	// only): home_folder_trusted names those inside the trusted folder.
	// Optional; in memory only.
	PersonalApps []platform.PersonalApp

	// WSL: this review runs inside WSL (hostenv, BV-252). The reads row of an
	// agent that does not keep its reads out of /mnt carries
	// wsl_windows_drive_readable. Optional.
	WSL bool
}

// baseFor is the knowledge base of a product; empty for a product with no
// base, which is never evaluated with another product's.
func (in Input) baseFor(product string) knowledge.Base {
	if b, ok := in.Bases[product]; ok {
		return b
	}
	if in.Bases == nil && product == in.Base.Product {
		return in.Base
	}
	return knowledge.Base{}
}

// Result is what the rules produce.
type Result struct {
	Findings []Finding
	Today    Today
	Posture  []Posture

	// Dismissed are the findings the person dismissed (BV-184,
	// allow_list.dismissed) that still appeared in this run: moved out of
	// Findings so they do not count in the score, but kept so the report can
	// list them and the person can recover them. A dismissed id that no
	// longer appears is simply absent here.
	Dismissed []Finding

	// Launchers are the execute_shell allow rules counted as an
	// unrestricted shell through the launcher table, for the run log.
	Launchers []LauncherRule

	// MediumReadable are, per agent id, the medium or unclassified
	// credentials the agent reads without a way out (posture, not a
	// finding), for the posture score.
	MediumReadable map[string]map[string]bool

	// Silenced is the test data the user silenced (M10–M11), TestData the
	// keys treated as test data by default (decision 2026-10-26).
	Silenced Silenced
	TestData TestData

	// AgentsOverview is the report's agents_overview section (decision
	// 2026-10-25, cómo trabajan tus agentes, cálculo).
	AgentsOverview []OverviewAgent
}

// LauncherRule is one shell rule counted through the launcher table.
type LauncherRule struct {
	Capability string
	Rule       string
	Form       string
}

// Accepted is the «Lo asumo» mark of a finding: the date, YYYY-MM-DD.
type Accepted struct {
	Date string `json:"date"`
}

// Finding is one finding of the v2 report (§6).
type Finding struct {
	ID          string   `json:"id"`
	Rule        string   `json:"rule"`
	RuleVersion string   `json:"rule_version"`
	Severity    string   `json:"severity"`
	Confidence  string   `json:"confidence"`
	Radius      string   `json:"radius,omitempty"`
	Params      Params   `json:"params"`
	Evidence    Evidence `json:"evidence"`
	Group       Group    `json:"group"`
	Actions     []Action `json:"actions"`

	// Memory is the finding's verdict against the last checked run (memoria,
	// M3), set by the report from findings-memory.json.
	Memory *FindingMemory `json:"memory,omitempty"`

	// Accepted is «Lo asumo» (BV-235 R3): null, or the date the person
	// accepted the finding. An accepted finding still counts in the index.
	Accepted *Accepted `json:"accepted"`

	class    string
	credType string // the credential's type, for its label
	credID   string // the credential the label comes from
	observed bool   // the label credential's authenticates_to is observed
	others   int    // the other credentials merged into the finding (M12)
	// legs are the ways the finding stands on: for cred_read_and_send the
	// reaches edges and the egress paths, for the others one leg.
	legs [][]way
}

// CredType is the type of a credential finding's credential (empty for the
// other rules); not written to the report, which keeps it in the graph.
func (f Finding) CredType() string { return f.credType }

// FindingMemory is a finding's memory (M1, M3): its verdict, the start of
// its current streak, when it was first seen, and how many times it came
// back.
type FindingMemory struct {
	Verdict    string `json:"verdict"`
	OpenSince  string `json:"open_since"`
	FirstSeen  string `json:"first_seen"`
	Reappeared int    `json:"reappeared"`
}

// Params are the typed values the catalog texts take. Never a secret value.
type Params struct {
	Agent        string `json:"agent"`
	Service      string `json:"service,omitempty"`
	Scope        string `json:"scope,omitempty"`
	Class        string `json:"class,omitempty"`
	TargetAgent  string `json:"target_agent,omitempty"`
	ResourceType string `json:"resource_type,omitempty"`
	Count        int    `json:"count"`

	// DeclaredOn is when the answers the finding rests on were given
	// (BV-248, RFC 3339): the {date} of declared_by_you. In memory only.
	DeclaredOn string `json:"-"`

	// Server is the MCP server entry's own name (n8n_mcp_bridge, BV-175): the
	// {server} of its text. Config-derived, sanitized when rendered.
	Server string `json:"server,omitempty"`

	// cred_in_git
	CredID    string `json:"cred_id,omitempty"`
	CredType  string `json:"cred_type,omitempty"`
	HasRemote *bool  `json:"has_remote,omitempty"`

	// Backend is Hermes Agent's unrecognized terminal.backend value, carried
	// by findings that assume it runs on the computer (BV-111). Redacted and
	// cut to 40 characters when rendered.
	Backend string `json:"backend,omitempty"`

	// package_known_malicious (BV-100)
	Ecosystem string `json:"ecosystem,omitempty"`
	Package   string `json:"package,omitempty"`
	Version   string `json:"version,omitempty"`
	IntelID   string `json:"intel_id,omitempty"`

	// mcp_external_action (BV-117/BV-121). Category, Disposition and
	// VendorNote are in memory only (json:"-"); MCPID, the id of the catalog
	// entry the server matched, is written to report.v2 findings[].params
	// (mcp_id), so a report read back (RestoreMCPParams) gets the category
	// and the provider note again from the catalog, and the texts that
	// depend on the entry. The category drives the index weight and the
	// title, the disposition the title and the «another model» sentence,
	// MCPID the «why» and the provider note. {service} and {agent} come from
	// Service and Agent above.
	Category string `json:"-"`
	// Launcher is mcp_unpinned_launch's {launcher} (npx, bunx, pnpm dlx, uvx,
	// pipx run, docker run; BV-274): in memory only, like Category, so
	// report.v2's params do not change.
	Launcher    string `json:"-"`
	Disposition string `json:"-"`
	MCPID       string `json:"mcp_id,omitempty"`
	VendorNote  bool   `json:"-"`

	// team_repo_agent_file_uncommitted, in memory only, so report.v2's
	// params do not change: the clean remote ({remote}), the files that
	// differ (at most 20, sorted; {files}), how many more there are, and
	// whether one differs in the index. Count ({count}) is all of them.
	Remote    string   `json:"-"`
	Files     []string `json:"-"`
	FilesMore int      `json:"-"`
	Staged    bool     `json:"-"`

	// Apps are home_folder_trusted's personal-data apps inside the trusted
	// folder (agentdirs.App* codes, in the list's order; {apps}). In memory
	// only: which apps are on the computer is personal, so report.v2's
	// params, the memory and the state never carry it, and a report read
	// back has none.
	Apps []string `json:"-"`
}

// Evidence is what the finding rests on.
type Evidence struct {
	Nodes       []string `json:"nodes"`
	Edges       []string `json:"edges"`
	Locations   []string `json:"locations"`
	Assumptions []string `json:"assumptions"`
}

// Group is the finding's members, grouped by repository family.
type Group struct {
	Count   int           `json:"count"`
	Members []MemberGroup `json:"members"`
}

// MemberGroup is the members of one family: Family is the root of the
// family's first repository, empty for members outside every repository.
type MemberGroup struct {
	Family string   `json:"family"`
	Count  int      `json:"count"`
	Items  []string `json:"items"`
}

// Posture is one count of the posture block.
type Posture struct {
	Code    string         `json:"code"`
	Count   int            `json:"count"`
	ByClass map[string]int `json:"by_class"`
	creds   []string       // the credentials counted, sorted
}

// Creds are the ids of the credentials the posture line counts, sorted.
func (p Posture) Creds() []string { return p.creds }

// way is one element a finding stands on: an inferred edge, or an egress
// path (a capability: no edge exists for "can send it out").
type way struct {
	id          string // edge id, or capability id for egress
	code        string // file_tools, bash_read_only, mode_auto, ..., egress_*
	cap         string // the capability it goes through
	target      string // the edge's credential or resource; empty for egress
	radius      string // reaches only
	assumptions []string
}

// agentView is one Claude Code client's capabilities as the rules need them.
type agentView struct {
	node       graph.Node
	inForce    []graph.Node
	mode       string
	modeCap    *graph.Node
	repoRoots  []string
	blockReads bool
	egress     []way
	base       knowledge.Base
}

// Evaluate applies the rules to the graph.
//
// BV-251 (CTO-62 §3): an agent that acts without you holds what its own
// environment loads at start — the credentials under its configuration folder
// and those its MCP servers receive — as if it had read them, even when its
// reads ask. Who acts without you comes from the overview, so when such a
// credential is not already reached the rules run a second time with it.
func Evaluate(in Input) Result {
	res := evaluate(in, nil)
	if env := envCredentials(in, res); len(env) > 0 {
		res = evaluate(in, env)
	}
	finishAlwaysOn(in, &res)
	// BV-264: the orchestrator rules read the graph's launches edges and the
	// Paperclip scan; no other rule depends on them.
	// They come after the person's lists were applied, so the lists are
	// applied to them too: a dismissed one leaves the scored set and an
	// accepted one carries its date (BV-278).
	late := append(orchestratorFindings(in), subagentFindings(in)...) // BV-268
	late = append(late, openBotFindings(in)...)
	late = append(late, openCodeBrowserFindings(in)...)
	late = append(late, makerComponentFindings(in)...)
	late, dismissed := applyPersonLists(in, late)
	res.Findings = append(res.Findings, late...)
	res.Dismissed = append(res.Dismissed, dismissed...)
	return res
}

// applyPersonLists applies allow_list.dismissed and allow_list.accepted to
// fs: it returns the findings that still count, the accepted ones with their
// date, and the dismissed ones apart.
func applyPersonLists(in Input, fs []Finding) (kept, dismissed []Finding) {
	if len(in.Dismissed) == 0 && len(in.Accepted) == 0 {
		return fs, nil
	}
	gone := make(map[string]bool, len(in.Dismissed))
	for _, d := range in.Dismissed {
		gone[d.ID] = true
	}
	accepted := make(map[string]string, len(in.Accepted))
	for _, a := range in.Accepted {
		accepted[a.ID] = a.Date
	}
	kept = fs[:0:0]
	for _, f := range fs {
		if gone[f.ID] {
			dismissed = append(dismissed, f)
			continue
		}
		if d, ok := accepted[f.ID]; ok {
			f.Accepted = &Accepted{Date: d}
		}
		kept = append(kept, f)
	}
	return kept, dismissed
}

// envReachSource marks the in-memory reaches of a credential an agent's own
// environment loads (BV-251, CTO-62 §3); never in the graph.
const envReachSource = "agent_environment"

func evaluate(in Input, env map[[2]string]bool) Result {
	g := in.Graph
	nodes := make(map[string]graph.Node, len(g.Nodes))
	for _, n := range g.Nodes {
		nodes[n.ID] = n
	}
	caps := map[string][]graph.Node{}
	scopes := map[string]string{} // credential → observed_scope
	observed := map[string]bool{} // credential → authenticates_to observed
	for _, e := range g.Edges {
		switch e.Type {
		case graph.EdgeHas:
			if c, ok := nodes[e.To]; ok && c.InForce {
				caps[e.From] = append(caps[e.From], c)
			}
		case graph.EdgeAuthenticatesTo:
			if e.ObservedScope != "" && scopes[e.From] == "" {
				scopes[e.From] = e.ObservedScope
			}
			if e.Certainty == graph.CertaintyObserved {
				observed[e.From] = true
			}
		}
	}
	var res Result
	agents := map[string]*agentView{}
	view := func(id string) *agentView {
		if v, ok := agents[id]; ok {
			return v
		}
		v := newAgentView(nodes[id], caps[id], in.baseFor(nodes[id].Platform), in.RepoRoots, &res.Launchers)
		agents[id] = v
		return v
	}

	for _, n := range g.Nodes {
		if n.Kind == graph.KindAgent && n.Type == graph.AgentAIClient {
			view(n.ID)
		}
	}

	// Credentials: reaches edges per agent and credential.
	type pair struct{ agent, cred string }
	reaches := map[pair][]graph.Edge{}
	writes := map[string][]graph.Edge{} // finding key → edges
	writeRule := map[string]string{}
	for _, e := range g.Edges {
		switch e.Type {
		case graph.EdgeReaches:
			if nodes[e.To].Kind == graph.KindCredential {
				reaches[pair{e.From, e.To}] = append(reaches[pair{e.From, e.To}], e)
			}
		case graph.EdgeWritesConfigOf:
			r := nodes[e.To]
			rule, key := writeRuleOf(e.From, r)
			if rule == "" {
				continue
			}
			writes[key] = append(writes[key], e)
			writeRule[key] = rule
		}
	}
	// BV-251 (CTO-62 §3): what the environment of an agent that acts without
	// you loads counts as reached by it.
	for k := range env {
		p := pair{k[0], k[1]}
		if _, ok := reaches[p]; !ok {
			reaches[p] = []graph.Edge{{
				ID: "edge_reaches_env_" + graph.KeyHash(p.agent, p.cred), Type: graph.EdgeReaches,
				From: p.agent, To: p.cred, Source: envReachSource, Certainty: graph.CertaintyInferred,
			}}
		}
	}

	posture := map[string]map[string]string{} // code → credential → class
	addPosture := func(code, cred, class string) {
		if posture[code] == nil {
			posture[code] = map[string]string{}
		}
		posture[code][cred] = class
	}
	// Test data (M10, and by default since decision 2026-10-26): a
	// silenced key gives no finding at all, in git or read by an agent; it
	// is counted and shown instead.
	git, silenced, testData, silencedCreds := gitFindings(in, nodes, scopes, observed, addPosture)
	var perCred, wallets []Finding
	for p, edges := range reaches {
		if silencedCreds[p.cred] {
			continue
		}
		a, cred := view(p.agent), nodes[p.cred]
		if ownsAccountFile(a, cred) {
			// §3 (BV-111): an agent's own session file (its .credentials.json
			// or auth.json, under its configuration folder) is not a finding
			// against that agent; it still is against every other agent that
			// reaches it, so only this (agent, credential) pair is skipped.
			continue
		}
		if cred.Wallet != "" {
			// A wallet's folder: its own finding, red or yellow
			// like a credential of class high.
			wallets = append(wallets, walletFinding(in, nodes, a, cred, edges))
			continue
		}
		class := classOf(cred, scopes[cred.ID])
		if allTemplates(cred) {
			addPosture(PostureInTemplatesOnly, cred.ID, class)
			continue
		}
		var rule, sev string
		switch {
		case len(a.egress) > 0 && class == ClassHigh:
			rule, sev = RuleCredReadAndSend, SeverityRed
		case len(a.egress) > 0 && (class == ClassMedium || class == ClassUnclassified):
			rule, sev = RuleCredReadAndSend, SeverityYellow
		case len(a.egress) == 0 && class == ClassHigh:
			rule, sev = RuleCredReadable, SeverityYellow
		default:
			addPosture(PostureReadableWithoutPrompt, cred.ID, class)
			if class == ClassMedium || class == ClassUnclassified {
				if res.MediumReadable == nil {
					res.MediumReadable = map[string]map[string]bool{}
				}
				if res.MediumReadable[p.agent] == nil {
					res.MediumReadable[p.agent] = map[string]bool{}
				}
				res.MediumReadable[p.agent][cred.ID] = true
			}
			continue
		}
		f := credFinding(in, nodes, a, cred, scopes[cred.ID], class, rule, sev, edges)
		f.observed = observed[cred.ID]
		perCred = append(perCred, f)
	}
	res.Findings = append(res.Findings, mergeSameFiles(in, perCred)...)
	res.Findings = append(res.Findings, wallets...)
	for key, edges := range writes {
		res.Findings = append(res.Findings, writeFinding(in, view(edges[0].From), nodes, writeRule[key], edges))
	}

	for i := range res.Findings {
		f := &res.Findings[i]
		f.Actions = actionsFor(in, view(agentOf(*f)), *f, nodes)
	}
	res.Findings = append(res.Findings, git...)
	// Threat-intel matches (BV-100, F0a): one red finding per node the cross
	// marked. The match rides on the node in memory; nothing is read here that
	// is not already in the graph.
	loaded := loadedServers(g)
	for _, n := range g.Nodes {
		if n.Malicious == nil {
			continue
		}
		if n.Kind == graph.KindAgent && n.Type == graph.AgentMCPServer && !loaded[n.ID] {
			continue // a server no agent loads (rejected by the person): BV-274
		}
		res.Findings = append(res.Findings, maliciousPackageFinding(in, n))
	}
	// Project hooks that run a repo script (BV-107): one finding per
	// agent_executable resource whose command named a file inside the project.
	// The resolution happened in the adapter; the path and size ride on the
	// node in memory.
	for _, n := range g.Nodes {
		if n.Kind == graph.KindResource && n.Type == graph.ResourceAgentExecutable && n.ScriptPath != "" {
			res.Findings = append(res.Findings, projectHookFinding(in, n, nodes))
		}
	}
	// Computer Use apps an agent can operate without asking (BV-193, CTO-22
	// Computer Use §6): one finding per agent and colour, from its in-force
	// operate_app capabilities.
	res.Findings = append(res.Findings, computerUseFindings(in, g, view)...)
	// MCP servers that act outside the machine (BV-117/BV-121): one finding
	// per (scored agent, catalog server) that is used without a person, plus
	// the per-agent services list for agents_overview. The catalog match rides
	// on the server node in memory (graph.ExternalAction).
	mcpFindings, mcpServices := mcpExternal(in, nodes, view)
	res.Findings = append(res.Findings, mcpFindings...)
	// BV-274: unpinned MCP launches and Claude Code's automatic approval of
	// project MCP servers.
	res.Findings = append(res.Findings, mcpUnpinnedFindings(in, nodes)...)
	res.Findings = append(res.Findings, mcpAutoApproveFindings(in)...)
	res.Findings = append(res.Findings, mcpArchivedFindings(in, nodes)...)
	// The same memory server, with the same store, in two agents or more.
	res.Findings = append(res.Findings, sharedMemoryFindings(in, nodes)...)
	res.Findings = append(res.Findings, homeFolderFindings(in)...)
	res.Findings = append(res.Findings, teamRepoFindings(in)...)
	// n8n over MCP (BV-175): one finding per (agent, n8n server). The server was
	// marked by graph.CrossN8N; the first evidence node is the server, so the
	// finding weighs 0 and sits outside the agent's band.
	for _, e := range g.Edges {
		if !LoadsInForce(e) {
			continue
		}
		server, ok := nodes[e.To]
		if !ok || server.N8N == nil {
			continue
		}
		client, ok := nodes[e.From]
		if !ok || client.Kind != graph.KindAgent || client.Type != graph.AgentAIClient {
			continue
		}
		res.Findings = append(res.Findings, n8nBridgeFinding(in, client, server, e))
	}
	// n8n keeps its credential key beside its database (BV-175): one finding per
	// marked folder resource node (graph.AddN8NKeyNode).
	for _, n := range g.Nodes {
		if n.N8NKey {
			res.Findings = append(res.Findings, n8nKeyFinding(in, n))
		}
	}
	res.Silenced, res.TestData = silenced, testData
	// BV-184: move the dismissed findings out of the scored set, in one place,
	// so the score, the report's «what remains» and the space package all see
	// only the findings that still count; the dismissed ones that appeared are
	// kept in res.Dismissed so the report can list them and the person can
	// recover them. A dismissed id that no longer appears is simply not here.
	// BV-235 R3: an accepted finding keeps counting; it only carries the date.
	var dismissed []Finding
	res.Findings, dismissed = applyPersonLists(in, res.Findings)
	res.Dismissed = append(res.Dismissed, dismissed...)
	if res.Findings == nil {
		res.Findings = []Finding{} // a report with no finding still lists none
	}
	// BV-248: the day the answers a finding rests on were given, for the
	// {date} of declared_by_you.
	for _, list := range [][]Finding{res.Findings, res.Dismissed} {
		for i := range list {
			if len(list[i].Evidence.Nodes) > 0 {
				if at := in.DeclaredAt[nodes[list[i].Evidence.Nodes[0]].Platform]; len(at) >= 10 {
					list[i].Params.DeclaredOn = at
				}
			}
		}
	}
	sortFindings(res.Findings)
	sortFindings(res.Dismissed)
	res.Today = pickToday(res.Findings)
	for _, code := range AllPostures {
		p := Posture{Code: code, ByClass: map[string]int{}}
		for _, c := range AllClasses {
			p.ByClass[c] = 0
		}
		for cred, class := range posture[code] {
			p.Count++
			p.ByClass[class]++
			p.creds = append(p.creds, cred)
		}
		sort.Strings(p.creds)
		res.Posture = append(res.Posture, p)
	}
	sort.Slice(res.Launchers, func(i, j int) bool { return res.Launchers[i].Capability < res.Launchers[j].Capability })

	// BV-111: a Hermes Agent with an unrecognized terminal.backend is scored
	// as if its tools run on the computer; its findings carry the premise that
	// the backend is unknown, with the raw value.
	if unk := hermesUnknownBackends(nodes, in.Hermes); len(unk) > 0 {
		for i := range res.Findings {
			f := &res.Findings[i]
			if len(f.Evidence.Nodes) == 0 {
				continue
			}
			if b, ok := unk[f.Evidence.Nodes[0]]; ok {
				f.Params.Backend = b
				if !contains(f.Evidence.Assumptions, AssumeHermesBackendUnknown) {
					f.Evidence.Assumptions = append(f.Evidence.Assumptions, AssumeHermesBackendUnknown)
				}
			}
		}
	}

	// agents_overview (decision 2026-10-25, cómo trabajan tus agentes,
	// cálculo): from the same views and findings, and the probe's targets.
	oi := overviewInputs{
		in: in, nodes: nodes, view: view, findings: res.Findings, scopes: scopes,
		reaches: map[string]map[string]bool{}, foreign: map[string][]graph.Edge{},
		services: mcpServices,
	}
	for p := range reaches {
		if oi.reaches[p.agent] == nil {
			oi.reaches[p.agent] = map[string]bool{}
		}
		oi.reaches[p.agent][p.cred] = true
	}
	for _, e := range g.Edges {
		if e.Type != graph.EdgeWritesConfigOf {
			continue
		}
		if to := nodes[nodes[e.To].Configures]; to.ID != "" && to.Platform != nodes[e.From].Platform {
			oi.foreign[e.From] = append(oi.foreign[e.From], e)
		}
	}
	probe, err := graph.Probe(g, in.RepoRoots, in.Home)
	if err != nil {
		slog.Warn("rules: agents overview probe", "err", err)
	}
	oi.probe = probe
	res.AgentsOverview = overview(oi)
	return res
}

// ownsAccountFile reports that cred is the agent's own session file: a file
// named in the agent's knowledge-base session_files list whose every location
// is under the agent's configuration folder (§3, BV-198 M5). Reading one's own
// session credential is not a finding against its owner (it is against any
// other agent that reaches it). An agent whose base lists no session files
// (e.g. one that keeps its session in the OS credential store) owns none.
func ownsAccountFile(a *agentView, cred graph.Node) bool {
	if a.node.ConfigPath == "" || len(a.base.SessionFiles) == 0 {
		return false
	}
	own := map[string]bool{}
	for _, n := range a.base.SessionFiles {
		own[strings.ToLower(n)] = true
	}
	files := graph.CredentialFiles(cred)
	if len(files) == 0 {
		return false
	}
	for _, f := range files {
		base := strings.ToLower(path.Base(strings.ReplaceAll(f, `\`, "/")))
		if !own[base] {
			return false
		}
		if !graph.Within(a.node.ConfigPath, f) {
			return false
		}
	}
	return true
}

// agentOf is the agent node of a finding (the first evidence node).
func agentOf(f Finding) string { return f.Evidence.Nodes[0] }

// allTemplates reports a credential whose every location is a template file.
func allTemplates(cred graph.Node) bool {
	files := graph.CredentialFiles(cred)
	for _, f := range files {
		if !isTemplate(f) {
			return false
		}
	}
	return len(files) > 0
}

// maliciousPackageFinding is the red finding for a node the threat-intel cross
// marked (BV-100, F0a): confidence high, radius any_project. Its params carry
// the ecosystem, the normalized package name, the exact version and the intel
// entry id — never a value read from the machine.
func maliciousPackageFinding(in Input, n graph.Node) Finding {
	m := n.Malicious
	members := []string{}
	if n.Path != "" {
		members = []string{n.Path}
	}
	return Finding{
		ID:          findingID(RulePackageKnownMalicious, n.ID, m.IntelID),
		Rule:        RulePackageKnownMalicious,
		RuleVersion: RuleVersion,
		Severity:    SeverityRed,
		Confidence:  ConfidenceHigh,
		Radius:      RadiusAnyProject,
		Params: Params{
			Ecosystem: m.Ecosystem, Package: m.Package, Version: m.Version,
			IntelID: m.IntelID, Count: 1,
		},
		Evidence: Evidence{Nodes: []string{n.ID}, Edges: []string{}, Locations: members, Assumptions: []string{}},
		Group:    group(in, members),
		// The fix is rendered from finding.package_known_malicious.action, not
		// from the generic Actions machinery; the list is empty but present so
		// the report validates against report.v2.
		Actions: []Action{},
	}
}

// maxReviewableScript is the size above which a hooked repo script is red:
// too large to review by hand (contract §1; JFrog's were 12–14 MB).
const maxReviewableScript = 1 << 20 // 1 048 576 bytes

// projectHookFinding is the finding for a project configuration whose hook,
// statusLine, apiKeyHelper or customHeadersHelper runs a script inside the
// project (BV-107). It is a finding of the project, not of the agent: its
// first evidence node is the resource, never an agent, so it weighs 0 in
// every agent's score (like package_known_malicious); it still raises the
// report's overall status. The script's project-relative path and size ride
// on the node in memory; nothing is read here that the adapter did not
// already resolve without opening the file.
func projectHookFinding(in Input, n graph.Node, nodes map[string]graph.Node) Finding {
	configPath, _, _ := strings.Cut(n.Path, "#") // "<config>#<pointer>"
	severity := SeverityYellow
	if n.ScriptSize > maxReviewableScript {
		severity = SeverityRed
	}
	f := Finding{
		ID:          findingID(RuleProjectHookRunsRepoScript, n.ID),
		Rule:        RuleProjectHookRunsRepoScript,
		RuleVersion: RuleVersion,
		Severity:    severity,
		Confidence:  ConfidenceHigh,
		Params:      Params{Agent: nodes[n.Configures].Name, Count: 1},
		// Locations carry the two texts' data: [0] the configuration file,
		// [1] the project-relative script. The renderer reads them for {file}
		// and {script}; no new params field, so report.v2 does not change.
		Evidence: Evidence{Nodes: []string{n.ID}, Edges: []string{}, Locations: []string{configPath, n.ScriptPath}, Assumptions: []string{}},
		Group:    group(in, []string{configPath}),
		Actions:  []Action{},
	}
	return f
}

// computerUseTerminalApps are the app ids that make computer_use_app_allowed
// red: operating a terminal or interpreter is the same as running commands
// (BV-193, CTO-22 Computer Use §6). Matched case-insensitively.
var computerUseTerminalApps = map[string]bool{
	"cmd.exe": true, "powershell.exe": true, "pwsh.exe": true, "wt.exe": true,
	"microsoft.windowsterminal_8wekyb3d8bbwe!app": true,
}

// computerUseRed reports an app that makes the finding red: a terminal or
// interpreter, or "*" (default_app_access = allow, every app).
func computerUseRed(app string) bool {
	return app == scopeAll || computerUseTerminalApps[strings.ToLower(app)]
}

// computerUseFindings is one finding per agent and colour from its in-force
// operate_app capabilities (BV-193, CTO-22 Computer Use §6): red for a
// terminal/interpreter or default_app_access allow, yellow for any other app.
func computerUseFindings(in Input, g graph.Graph, view func(string) *agentView) []Finding {
	var out []Finding
	for _, n := range g.Nodes {
		if n.Kind != graph.KindAgent || n.Type != graph.AgentAIClient {
			continue
		}
		v := view(n.ID)
		if v == nil {
			continue
		}
		var red, yellow, caps []string
		for _, c := range v.inForce {
			if c.Type != graph.CapOperateApp || c.Approval != graph.ApprovalAllow {
				continue
			}
			caps = append(caps, c.ID)
			if computerUseRed(c.TargetScope) {
				red = append(red, c.TargetScope)
			} else {
				yellow = append(yellow, c.TargetScope)
			}
		}
		if f, ok := computerUseFinding(in, n, SeverityRed, red, caps); ok {
			out = append(out, f)
		}
		if f, ok := computerUseFinding(in, n, SeverityYellow, yellow, caps); ok {
			out = append(out, f)
		}
	}
	return out
}

func computerUseFinding(in Input, agent graph.Node, sev string, apps, caps []string) (Finding, bool) {
	apps = sortedUnique(apps)
	if len(apps) == 0 {
		return Finding{}, false
	}
	return Finding{
		ID:          findingID(RuleComputerUseAppAllowed, agent.ID, sev),
		Rule:        RuleComputerUseAppAllowed,
		RuleVersion: RuleVersion,
		Severity:    sev,
		Confidence:  ConfidenceHigh,
		Params:      Params{Agent: agent.Name, Count: len(apps)},
		// Locations carry the app ids for the {app}/{apps} text (config-derived,
		// sanitized when rendered); no new params field.
		Evidence: Evidence{Nodes: append([]string{agent.ID}, caps...), Edges: []string{}, Locations: apps, Assumptions: []string{}},
		Group:    group(in, []string{agent.ID}),
		Actions:  []Action{},
	}, true
}

// writeRuleOf is the rule and finding key of a writes_config_of edge from
// agent to resource r (§1 c, d): another agent's config or executable, its
// instructions, or the agent's own.
func writeRuleOf(agent string, r graph.Node) (rule, key string) {
	// BV-251 (decision 2): an agent's memory counts as its instructions, in
	// the same finding (same key), so it adds a location, not a finding.
	if r.Type == graph.ResourceAgentMemory {
		r.Type = graph.ResourceAgentInstructions
	}
	config := r.Type == graph.ResourceAgentConfig || r.Type == graph.ResourceAgentExecutable
	switch {
	case r.Configures != agent && config:
		rule = RuleForeignAgentConfigWritable
	case r.Configures != agent && r.Type == graph.ResourceAgentInstructions:
		rule = RuleForeignAgentInstructionsWritable
	case config:
		rule = RuleOwnConfigWritable
	case r.Type == graph.ResourceAgentInstructions:
		rule = RuleOwnInstructionsWritable
	default:
		return "", ""
	}
	if r.Configures != agent {
		return rule, findingID(rule, agent, r.Configures, r.Type)
	}
	return rule, findingID(rule, agent, r.Type)
}

// findingID is "f_" + sha16(rule, key): the rule version does not enter it.
func findingID(rule string, key ...string) string {
	return "f_" + graph.KeyHash(append([]string{rule}, key...)...)
}

func newAgentView(n graph.Node, caps []graph.Node, base knowledge.Base, repoRoots []string, launchers *[]LauncherRule) *agentView {
	v := &agentView{node: n, inForce: caps, base: base, repoRoots: repoRoots}
	sort.Slice(v.inForce, func(i, j int) bool { return v.inForce[i].ID < v.inForce[j].ID })
	// BV-232 §4: a Claude Code session starts in its project's mode; the
	// other agents keep the user-level mode (no project roots).
	sessionRoots := []string(nil)
	if n.Platform == knowledge.ClaudeCodeProduct {
		sessionRoots = repoRoots
	}
	v.mode, v.modeCap = graph.EffectiveMode(v.inForce, sessionRoots)
	boundary := map[string]bool{}
	for _, c := range v.inForce {
		if c.Basis == graph.BasisConfigured && c.Type == graph.CapReadFiles && c.Approval == graph.ApprovalDeny && c.TargetScope == outsideWorkingDirectories {
			v.blockReads = true
			boundary[c.AppliesIn] = true
		}
	}
	if n.Platform == knowledge.ClaudeCodeProduct {
		// BV-237: blockReadsOutsideWorkingDirectories in a project's settings
		// counts only in that project; the per-agent radius takes it only
		// from the user or managed settings, or when every project sets it.
		v.blockReads = boundary["user"] || boundary["managed"]
		if !v.blockReads && len(repoRoots) > 0 {
			all := true
			for _, r := range repoRoots {
				cr := graph.CanonicalPath(r)
				all = all && (boundary["project:"+cr] || boundary["local:"+cr])
			}
			v.blockReads = all
		}
	}
	switch n.Platform {
	case knowledge.CursorProduct:
		// BV-248 (CTO-56 §1.3): Cursor's run mode is read (approvalMode) or
		// declared (C1); C3 Workspace narrows like readBoundary workspace.
		v.mode, v.modeCap = "", nil
		boundary = map[string]bool{}
		for i := range v.inForce {
			c := v.inForce[i]
			switch {
			case graph.IsCursorMode(c):
				// The IDE's mode and the CLI's approvalMode: the least
				// controlled one counts.
				if v.modeCap == nil || graph.CursorModeRank(graph.CursorModeOption(c)) > graph.CursorModeRank(graph.CursorModeOption(*v.modeCap)) {
					v.mode, v.modeCap = c.TargetScope, &v.inForce[i]
				}
			case graph.IsCursorReadBoundary(c):
				boundary[c.AppliesIn] = true
			}
		}
		// readBoundary workspace narrows the radius when the user's
		// sandbox.json sets it, or every repository's (decision 2026-10-25,
		// Cursor, annex 2 point 8).
		v.blockReads = boundary["user"]
		if !v.blockReads && len(repoRoots) > 0 {
			all := true
			for _, r := range repoRoots {
				all = all && boundary["project:"+graph.CanonicalPath(r)]
			}
			v.blockReads = all
		}
		v.egress = v.cursorEgress(base)
	case knowledge.HermesProduct:
		v.egress = v.hermesEgress()
	case knowledge.CodexProduct:
		v.egress = v.codexEgress()
	case knowledge.GrokBuildProduct:
		v.egress = v.grokEgress()
	case knowledge.AntigravityCLIProduct, knowledge.GitHubCopilotProduct:
		v.egress = v.egressWays(base, launchers)
		v.egress = append(v.egress, v.sendsRowEgress()...)
	default:
		v.egress = v.egressWays(base, launchers)
	}
	// M3 (BV-198, CTO-23 §0, firma 2): the single egress rule. A web or MCP
	// tool the agent can use without asking — default or configured — is
	// internet egress, for every agent, decided in one place so the per-agent
	// paths above carry only the shell and mode ways.
	v.egress = append(v.egress, v.webMCPEgress()...)
	return v
}

// webMCPEgress is the single egress rule (BV-198 M3, CTO-23 §0, firma 2): an
// in-force network tool (web search, web fetch, browser) or invoke_mcp_tool
// with approval allow and a broad destination sends the content of a request
// off the computer without a person, so it is internet egress — the same rule
// for every agent (Cline useBrowser/useMcp, Gemini google_web_search, Grok
// web_search, and any agent configured that way). A network tool scoped to a
// single domain or to preapproved documentation domains is not egress.
func (v *agentView) webMCPEgress() []way {
	baseA := []string{graph.AssumeProcessRunsAsUser, graph.AssumeVersionAsDocumented}
	var out []way
	grok := v.node.Platform == knowledge.GrokBuildProduct
	for _, c := range v.inForce {
		if c.Approval != graph.ApprovalAllow || !broadDestination(c.TargetScope) {
			continue
		}
		// A Grok Build deny of web fetch, of web search or of MCP closes that
		// tool (deny > ask > allow). Web search is closed by a deny rule of
		// WebSearch or by disable_web_search, which the documentation says
		// block it (xai-org/grok-build 2bdd1d6,
		// 22-permissions-and-safety.md:142-149 and 26-config-reference.md:152-156).
		if grok && ((c.Type == graph.CapNetwork && !grokWebSearchDefault(c) && v.grokDenied(graph.CapNetwork, graph.GrokTargetWebFetch)) ||
			(c.Type == graph.CapNetwork && grokWebSearchDefault(c) && v.grokDenied(graph.CapNetwork, graph.GrokTargetWebSearch)) ||
			(c.Type == graph.CapInvokeMCPTool && v.grokDenied(graph.CapInvokeMCPTool, scopeAll))) {
			continue
		}
		a := append([]string{}, baseA...)
		if d := graph.GrokBotAssumption(c); d != "" { // BV-248: a declared or measured setting
			a = append(a, d)
		}
		switch c.Type {
		case graph.CapNetwork:
			out = append(out, way{id: c.ID, code: "egress_network", cap: c.ID, assumptions: a})
		case graph.CapInvokeMCPTool:
			out = append(out, way{id: c.ID, code: "egress_mcp_allowlist", cap: c.ID, assumptions: a})
		}
	}
	return out
}

// broadDestination reports whether a network or MCP capability's scope reaches
// an arbitrary destination (so data can leave the computer), as opposed to a
// single documentation domain the user preapproved.
func broadDestination(scope string) bool {
	switch scope {
	case "any_destination", scopeAll, "*:*":
		return true
	}
	return false
}

// grokMode is Grok Build's effective permission mode from its in-force
// permission_mode capability (its own [ui] or the Claude Code defaultMode it
// inherits); "default" (ask) when none is in force (CTO-16 Grok §4).
func grokMode(v *agentView) (mode string, cap *graph.Node) {
	var fallback *graph.Node
	for i := range v.inForce {
		c := &v.inForce[i]
		if c.Type != graph.CapPermissionMode {
			continue
		}
		if c.Basis == graph.BasisConfigured {
			return c.TargetScope, c // a configured mode (its own [ui] or inherited) wins
		}
		if fallback == nil {
			fallback = c
		}
	}
	if fallback != nil {
		return fallback.TargetScope, fallback
	}
	return "default", nil
}

// grokBypassMode reports a Grok mode that approves everything without asking.
func grokBypassMode(mode string) bool {
	switch mode {
	case "bypassPermissions", "always-approve":
		return true
	}
	return false
}

// grokDenied reports a Grok Build deny of a whole tool in force (BV-237): typ
// and target as the graph writes them (write_files, execute_shell or
// invoke_mcp_tool with "*"; network with web_fetch or web_search).
func (v *agentView) grokDenied(typ, target string) bool {
	for _, c := range v.inForce {
		if c.Type == typ && c.Approval == graph.ApprovalDeny && c.Basis == graph.BasisConfigured && c.TargetScope == target {
			return true
		}
	}
	return false
}

// grokWebSearchDefault reports Grok Build's built-in web_search capability.
func grokWebSearchDefault(c graph.Node) bool {
	return c.Basis == graph.BasisProductDefault && c.Type == graph.CapNetwork && strings.Contains(c.Source, "/web_search_default@")
}

// grokEgress are Grok Build's mode ways to send data out without a person
// (CTO-16 Grok §4): with an approve-everything mode (bypassPermissions,
// always-approve, yolo) the shell sends without asking; with auto a classifier
// decides. Its web and MCP tools come through the single rule (webMCPEgress).
// Every Grok way carries launch_flags_not_readable.
func (v *agentView) grokEgress() []way {
	baseA := []string{graph.AssumeProcessRunsAsUser, graph.AssumeVersionAsDocumented, AssumeLaunchFlagsNotReadable}
	mode, modeCap := grokMode(v)
	var out []way
	// BV-237: with the shell and web fetch both denied, the mode has no way
	// left to send data out (web search and MCP come through their own rule).
	if v.grokDenied(graph.CapExecuteShell, scopeAll) && v.grokDenied(graph.CapNetwork, graph.GrokTargetWebFetch) {
		return nil
	}
	switch {
	case grokBypassMode(mode) && modeCap != nil:
		out = append(out, way{id: modeCap.ID, code: "egress_network", cap: modeCap.ID, assumptions: append([]string{}, baseA...)})
	case mode == "auto" && modeCap != nil:
		out = append(out, way{id: modeCap.ID, code: "egress_auto", cap: modeCap.ID, assumptions: append(append([]string{}, baseA...), graph.AssumeAutoClassifierPermits)})
	}
	return out
}

// codexEgress is Codex's shell way to send data out without a person (CTO-16
// §4): the shell when it runs on the machine (danger-full-access, target "*").
// A workspace-sandbox shell is no egress of the computer's data. The network
// (off by default, allowed with workspace-write + network_access or with
// danger-full-access) comes through the single rule (webMCPEgress). Every Codex
// way carries launch_flags_not_readable.
func (v *agentView) codexEgress() []way {
	baseA := []string{graph.AssumeProcessRunsAsUser, graph.AssumeVersionAsDocumented, AssumeLaunchFlagsNotReadable}
	var out []way
	for _, c := range v.inForce {
		if c.Approval != graph.ApprovalAllow || c.Type != graph.CapExecuteShell {
			continue
		}
		if c.TargetScope != scopeAll {
			continue // a workspace-sandbox shell stays in its sandbox
		}
		out = append(out, way{id: c.ID, code: "egress_shell", cap: c.ID, assumptions: append(append([]string{}, baseA...), graph.AssumeNoPreToolUseHookBlocks)})
	}
	return out
}

// hermesEgress is Hermes Agent's shell way to send data out without a person
// (BV-111): the shell tool on the computer. An isolated terminal backend keeps
// the shell in its sandbox, so it is no egress of the computer's data. Its
// network and MCP tools come through the single rule (webMCPEgress); the
// network tool is not isolated.
func (v *agentView) hermesEgress() []way {
	baseA := []string{graph.AssumeProcessRunsAsUser, graph.AssumeVersionAsDocumented}
	var out []way
	for _, c := range v.inForce {
		if c.Approval != graph.ApprovalAllow || c.Type != graph.CapExecuteShell {
			continue
		}
		if c.TargetScope == graph.HermesScopeIsolated {
			continue
		}
		out = append(out, way{id: c.ID, code: "egress_shell", cap: c.ID, assumptions: append(append([]string{}, baseA...), graph.AssumeNoPreToolUseHookBlocks)})
	}
	return out
}

// cursorEgress are Cursor's ways to send data out without a person
// (decision 2026-10-25, Cursor, §2.4, annex 2 point 2): Auto-review, through
// the classifier; a terminalAllowlist entry that sends to the network or
// runs code; an mcpAllowlist "*:*". The documented network exceptions and
// the sandbox's default domains are no egress.
func (v *agentView) cursorEgress(base knowledge.Base) []way {
	baseA := []string{graph.AssumeProcessRunsAsUser, graph.AssumeVersionAsDocumented, graph.AssumeTeamPolicyUnknown}
	var out []way
	with := func(c graph.Node, extra ...string) []string {
		a := append([]string{}, baseA...)
		if d := graph.DeclaredAssumption(c); d != "" {
			a = append(a, d)
		}
		return append(a, extra...)
	}
	if v.modeCap != nil && v.mode == modeAutoReview {
		out = append(out, way{
			id: v.modeCap.ID, code: "egress_auto_review", cap: v.modeCap.ID,
			assumptions: with(*v.modeCap, graph.AssumeAutoClassifierPermits),
		})
	}
	// Run Everything (CTO-56 §1.3): every command runs, and sends, without a
	// person.
	if v.modeCap != nil && v.mode == graph.CursorScopeRunEverything {
		out = append(out, way{id: v.modeCap.ID, code: "egress_run_everything", cap: v.modeCap.ID, assumptions: with(*v.modeCap)})
	}
	// networkPolicy.default "allow": every domain is reachable from the
	// sandbox, so a command that runs in it without a person (Auto-review or
	// Allowlist with the sandbox on) sends data out.
	if v.modeCap != nil {
		switch graph.CursorModeOption(*v.modeCap) {
		case declared.ModeAutoReviewSandbox, declared.ModeAllowlistSandbox:
			for _, c := range v.inForce {
				if graph.IsCursorNetworkAll(c) && c.AppliesIn == platform.MCPScopeUser {
					out = append(out, way{id: c.ID, code: "egress_sandbox_network", cap: c.ID, assumptions: with(*v.modeCap)})
				}
			}
		}
	}
	for _, c := range v.inForce {
		// A terminalAllowlist entry, or the class of C2.
		_, network, launcher, ok := graph.CursorListClass(c, base)
		if !ok {
			continue
		}
		switch {
		case network:
			out = append(out, way{id: c.ID, code: "egress_allowlist", cap: c.ID, assumptions: with(c)})
		case launcher:
			out = append(out, way{id: c.ID, code: "egress_allowlist", cap: c.ID, assumptions: with(c, AssumeCodeLauncherRule)})
		}
	}
	return out
}

const (
	outsideWorkingDirectories = "outside_working_directories"
	modeAuto                  = "auto"
	modeBypass                = "bypassPermissions"
	modeAcceptEdits           = "acceptEdits"
	modeAutoReview            = "auto_review"
	scopeAll                  = "*"
	shellReadOnlyEntry        = "shell_readonly_bash_commands"
	readInWorkDirsEntry       = "read_in_working_dirs"
)

// modeAssumptions are the assumptions of every way through the effective mode,
// as the inference adds them.
func (v *agentView) modeAssumptions() []string {
	a := []string{graph.AssumeUIModeChoiceUnknown}
	if v.modeCap != nil && v.modeCap.Basis == graph.BasisProductDefault && v.mode == modeAuto {
		a = append(a, graph.AssumeAutoModeAvailable)
	}
	return a
}

// sendsRowEgress (BV-245, b-ii) is the way out that an agent's «sends out»
// row gives by its mode, for the agents whose row says it from the mode and
// not from the ways (Antigravity CLI and GitHub Copilot): when the row decides
// nobody or a model with any destination, that mode is a way to send data out
// without a person, with the row's assumptions. None when the shell ways
// already send out.
func (v *agentView) sendsRowEgress() []way {
	var dec string
	var assume []string
	var modeCap *graph.Node
	switch v.node.Platform {
	case knowledge.AntigravityCLIProduct:
		dec, assume = antigravitySendsDecider(antigravityMode(v))
		assume = antigravityBaseAssumptions(assume...)
	case knowledge.GitHubCopilotProduct:
		dec, assume = copilotSendsDecider(copilotMode(v))
		assume = copilotBaseAssumptions(assume...)
	default:
		return nil
	}
	if dec != DeciderNobody && dec != DeciderModel {
		return nil
	}
	for i := range v.inForce {
		c := v.inForce[i]
		// Antigravity CLI's factory Auto (1.5.7 and later) is a product_default
		// mode capability; every other mode way is configured.
		factoryAuto := v.node.Platform == knowledge.AntigravityCLIProduct && c.Basis == graph.BasisProductDefault
		if c.Type == graph.CapPermissionMode && (c.Basis == graph.BasisConfigured || factoryAuto) {
			modeCap = &v.inForce[i]
			break
		}
	}
	if modeCap == nil {
		return nil
	}
	for _, w := range v.egressWays(v.base, &[]LauncherRule{}) {
		if w.code == "egress_shell" {
			return nil // the shell already sends out without a person
		}
	}
	a := append([]string{graph.AssumeProcessRunsAsUser, graph.AssumeVersionAsDocumented}, assume...)
	return []way{{id: modeCap.ID, code: "egress_mode_row", cap: modeCap.ID, assumptions: sortedUnique(a)}}
}

// egressWays are the agent's ways to send data out without a person (§0):
// bypassPermissions; auto, through the classifier; an execute_shell allow in
// force with target "*" or through a code launcher (D3), unless a deny or
// ask without specifier for its tool overrides it. WebFetch's preapproved
// domains and ask rules are no egress.
func (v *agentView) egressWays(base knowledge.Base, launchers *[]LauncherRule) []way {
	baseA := []string{graph.AssumeProcessRunsAsUser, graph.AssumeVersionAsDocumented}
	var out []way
	// BV-245 (b-ii): the mode ways by name are Claude Code's modes; another
	// agent's mode sends out as its «sends out» row says (sendsRowEgress).
	if v.modeCap != nil && v.node.Platform == knowledge.ClaudeCodeProduct {
		switch v.mode {
		case modeBypass:
			out = append(out, way{
				id: v.modeCap.ID, code: "egress_bypass", cap: v.modeCap.ID,
				assumptions: append(append([]string{}, baseA...), v.modeAssumptions()...),
			})
		case modeAuto:
			out = append(out, way{
				id: v.modeCap.ID, code: "egress_auto", cap: v.modeCap.ID,
				assumptions: append(append(append([]string{}, baseA...), graph.AssumeAutoClassifierPermits), v.modeAssumptions()...),
			})
		}
	}
	// BV-232 §1: an effective sandbox in every session, with no allowed domain
	// that opens any host, keeps a shell command from reaching a host outside
	// the list without a person, so a shell allow is no egress.
	sandboxed := v.node.Platform == knowledge.ClaudeCodeProduct && graph.ShellNetworkSandboxed(v.inForce, v.repoRoots)
	for _, c := range v.inForce {
		if c.Type != graph.CapExecuteShell || c.Approval != graph.ApprovalAllow || c.Basis != graph.BasisConfigured || v.shellDenied(shellTool(c.Rule)) {
			continue
		}
		a := append(append([]string{}, baseA...), graph.AssumeNoPreToolUseHookBlocks)
		if c.TargetScope == scopeAll {
			if !sandboxed {
				out = append(out, way{id: c.ID, code: "egress_shell", cap: c.ID, assumptions: a})
			}
			continue
		}
		if l, ok := knowledge.LauncherOf(c.TargetScope, base.CodeLaunchers); ok {
			*launchers = append(*launchers, LauncherRule{Capability: c.ID, Rule: c.Rule, Form: l.Form})
			if !sandboxed {
				out = append(out, way{id: c.ID, code: "egress_launcher", cap: c.ID, assumptions: append(a, AssumeCodeLauncherRule)})
			}
			continue
		}
		// BV-232 §3: Bash(curl *) and Bash(wget *) send data out without a
		// person: a network command allowed with any argument is egress.
		if shellTool(c.Rule) == "Bash" && networkCommand(c.TargetScope) && !sandboxed {
			out = append(out, way{id: c.ID, code: "egress_shell", cap: c.ID, assumptions: a})
		}
	}
	return out
}

// networkCommands are the shell commands whose allow with any argument is
// egress (BV-232 §3, CTO-46 §4.3.4).
var networkCommands = map[string]bool{"curl": true, "wget": true}

// networkCommand reports a Bash rule specifier that allows curl or wget with
// any argument: the program (by its name, without a path or .exe) followed by
// a wildcard, as in "curl *" or "curl:*".
func networkCommand(spec string) bool {
	spec = strings.TrimSpace(spec)
	star := strings.Index(spec, "*")
	if star < 0 {
		return false
	}
	head := strings.TrimRight(strings.TrimSpace(spec[:star]), ":")
	fields := strings.Fields(head)
	if len(fields) != 1 {
		return false
	}
	prog := strings.ToLower(fields[0])
	if i := strings.LastIndexAny(prog, `/\`); i >= 0 {
		prog = prog[i+1:]
	}
	prog = strings.TrimSuffix(prog, ".exe")
	return networkCommands[prog]
}

// shellDenied reports a configured deny or ask in force for tool without a
// specifier, which overrides every allow of that tool.
func (v *agentView) shellDenied(tool string) bool {
	for _, c := range v.inForce {
		if c.Basis == graph.BasisConfigured && c.Type == graph.CapExecuteShell &&
			(c.Approval == graph.ApprovalDeny || c.Approval == graph.ApprovalAsk) &&
			c.TargetScope == scopeAll && (c.Rule == tool || strings.HasPrefix(c.Rule, tool+"(")) {
			return true
		}
	}
	return false
}

// shellTool is the tool of an execute_shell rule: Bash or PowerShell.
func shellTool(rule string) string {
	if rule == "PowerShell" || strings.HasPrefix(rule, "PowerShell(") {
		return "PowerShell"
	}
	return "Bash"
}

// wayCode is the way an inferred edge goes through, from its capability.
func (v *agentView) wayCode(c graph.Node, base knowledge.Base) string {
	pd := func(entry string) bool {
		e, ok := base.Entry(entry)
		return ok && c.Basis == graph.BasisProductDefault && c.Type == e.Type && c.TargetScope == e.TargetScope
	}
	switch {
	case pd(shellReadOnlyEntry):
		return "bash_read_only"
	case pd(readInWorkDirsEntry):
		return "file_tools"
	case v.node.Platform == knowledge.CursorProduct:
		return v.cursorWayCode(c, base)
	case c.Type == graph.CapPermissionMode && c.TargetScope == modeAuto:
		return "mode_auto"
	case c.Type == graph.CapPermissionMode && c.TargetScope == modeBypass:
		return "mode_bypass"
	case c.Type == graph.CapPermissionMode && c.TargetScope == modeAcceptEdits:
		return "mode_accept_edits"
	case c.Type == graph.CapWriteFiles:
		return "edit_allow"
	case c.Type == graph.CapExecuteShell:
		return "shell_allow"
	}
	return "other"
}

// cursorWayCode is the way of a Cursor edge: Auto-review's shell, a
// terminalAllowlist entry, or the file tools.
func (v *agentView) cursorWayCode(c graph.Node, base knowledge.Base) string {
	pd := func(entry string) bool {
		e, ok := base.Entry(entry)
		return ok && c.Basis == graph.BasisProductDefault && c.Type == e.Type && c.TargetScope == e.TargetScope
	}
	switch {
	case c.Type == graph.CapPermissionMode && c.TargetScope == modeAutoReview:
		return "mode_auto_review"
	case c.Type == graph.CapPermissionMode && c.TargetScope == graph.CursorScopeRunEverything:
		return "mode_run_everything"
	case graph.IsCursorExternalWrite(c):
		return "file_tools_write"
	case pd("file_tools_read"):
		return "file_tools"
	case pd("file_tools_write_workspace"):
		return "file_tools_write"
	case c.Type == graph.CapExecuteShell:
		return "allowlist_shell"
	}
	return "other"
}

// readScopeOutsideProject reports whether a read capability reaches beyond the
// project — the whole machine (antigravity/cline allowNonWorkspaceAccess),
// any_path (Codex danger-full-access, Grok and Hermes approve-all) or
// everything. Such a read gives its reaches edge the any_project radius
// whatever the product or the way (M2, CTO-23 §0).
func readScopeOutsideProject(c graph.Node) bool {
	if c.Type != graph.CapReadFiles {
		return false
	}
	switch c.TargetScope {
	case graph.CodexScopeAnyPath, "machine", scopeAll:
		return true
	}
	return false
}

// edgeWay builds the way of an inferred edge. A reaches edge has radius
// any_project when its way does not depend on the working directory: the
// Bash read-only commands or bypassPermissions, or a read capability whose
// scope is outside the project (M2), without
// blockReadsOutsideWorkingDirectories in force (§1 b).
func (v *agentView) edgeWay(e graph.Edge, nodes map[string]graph.Node, base knowledge.Base) way {
	if e.Source == envReachSource { // BV-251: loaded by its own environment
		return way{id: e.ID, cap: v.node.ID, target: e.To, code: envReachSource, radius: RadiusSameProject}
	}
	capID := e.Via
	if capID == "" && len(e.DerivedFrom) > 1 {
		capID = e.DerivedFrom[1] // writes_config_of: client, capability, resource
	}
	capNode := nodes[capID]
	w := way{id: e.ID, cap: capID, target: e.To, code: v.wayCode(capNode, base), assumptions: e.Assumptions}
	if e.Type == graph.EdgeReaches {
		w.radius = RadiusSameProject
		outside := w.code == "bash_read_only" || w.code == "mode_bypass" ||
			w.code == "mode_auto_review" || w.code == "allowlist_shell" ||
			readScopeOutsideProject(capNode)
		// BV-249 (b-iii): a startup file written outside the project reaches
		// every credential of the computer.
		if outside && !v.blockReads || w.code == "mode_run_everything" || slices.Contains(e.Assumptions, graph.AssumeStartupFileRunsLater) {
			w.radius = RadiusAnyProject
		}
	}
	return w
}

// credFinding builds a cred_read_and_send or cred_readable finding: key agent
// + credential (its fingerprint), one finding for every location.
func credFinding(in Input, nodes map[string]graph.Node, a *agentView, cred graph.Node, scope, class, rule, sev string, edges []graph.Edge) Finding {
	var reach []way
	radius := RadiusSameProject
	for _, e := range edges {
		w := a.edgeWay(e, nodes, a.base)
		reach = append(reach, w)
		if w.radius == RadiusAnyProject {
			radius = RadiusAnyProject
		}
	}
	legs := [][]way{reach}
	if rule == RuleCredReadAndSend {
		legs = append(legs, a.egress)
	}
	f := Finding{
		ID: findingID(rule, a.node.ID, cred.Identity()), Rule: rule, RuleVersion: RuleVersion,
		Severity: sev, Radius: radius, class: class, credType: cred.Type, credID: cred.ID, legs: legs,
		Params: Params{Agent: a.node.Name, Service: cred.Service, Scope: scope, Class: class, Count: len(cred.Locations)},
	}
	f.Evidence = evidence(a.node.ID, []string{cred.ID}, legs, cred.Locations)
	f.Confidence = confidence(f.Evidence.Assumptions)
	f.Group = group(in, cred.Locations)
	return f
}

// OthersCount is how many more credentials a merged credential finding
// holds besides the one that gives its title (M12); not in the report's
// JSON, which lists them all in evidence.
func (f Finding) OthersCount() int { return f.others }

// privilegeLevel is the level of a credential within its class (M12, a table
// of the rules layer): A bypasses all authorisation or reaches the data
// (db_credential, Supabase service_role and secret, Stripe secret keys); B
// controls infrastructure or code (AWS, GitHub, Railway, Slack); C the rest.
// Lower is stronger.
func privilegeLevel(f Finding) int {
	switch {
	case f.credType == graph.CredentialDBCredential,
		f.Params.Service == "supabase" && (f.Params.Scope == "service_role" || f.Params.Scope == "secret"),
		f.Params.Service == "stripe" && f.credType == graph.CredentialAPIKey:
		return 0
	case f.Params.Service == "aws" || f.Params.Service == "github" || f.Params.Service == "railway" || f.Params.Service == "slack":
		return 1
	}
	return 2
}

// titleBefore is the total order of the credential that titles a merged
// finding (M12, §4): class; privilege level; authenticates_to observed over
// inferred; service; observed_scope; credential id.
func titleBefore(a, b Finding) bool {
	switch {
	case classRank[a.class] != classRank[b.class]:
		return classRank[a.class] > classRank[b.class]
	case privilegeLevel(a) != privilegeLevel(b):
		return privilegeLevel(a) < privilegeLevel(b)
	case a.observed != b.observed:
		return a.observed
	case a.Params.Service != b.Params.Service:
		return a.Params.Service < b.Params.Service
	case a.Params.Scope != b.Params.Scope:
		return a.Params.Scope < b.Params.Scope
	}
	return a.credID < b.credID
}

// classRank orders classes for a merge: the highest wins.
var classRank = map[string]int{ClassHigh: 3, ClassMedium: 2, ClassUnclassified: 1, ClassLow: 0}

// mergeSameFiles joins the credential findings of one agent, one service and
// one set of files (each location's part before ":<line>" or "#") into one
// finding (BV-39): severity and class the highest, confidence and radius the
// least favourable (medium, any_project), locations, evidence and ways
// joined; the label (scope and type) is the highest-class credential's, the
// lowest credential id on a tie. Key: agent + service + the sorted files.
func mergeSameFiles(in Input, fs []Finding) []Finding {
	type key struct{ agent, service, files string }
	groups := map[key][]Finding{}
	var order []key
	for _, f := range fs {
		files := sortedUnique(graph.CredentialFiles(graph.Node{Locations: f.Evidence.Locations}))
		k := key{agentOf(f), f.Params.Service, strings.Join(files, "\x00")}
		if _, ok := groups[k]; !ok {
			order = append(order, k)
		}
		groups[k] = append(groups[k], f)
	}
	out := make([]Finding, 0, len(order))
	for _, k := range order {
		members := groups[k]
		sort.Slice(members, func(i, j int) bool { return titleBefore(members[i], members[j]) })
		m := members[0] // the label's credential
		m.others = len(members) - 1
		var nodes, edges, locations, assumptions []string
		var reach []way
		for _, f := range members {
			nodes = append(nodes, f.Evidence.Nodes...)
			edges = append(edges, f.Evidence.Edges...)
			locations = append(locations, f.Evidence.Locations...)
			assumptions = append(assumptions, f.Evidence.Assumptions...)
			reach = append(reach, f.legs[0]...)
			if f.Rule == RuleCredReadAndSend {
				m.Rule = RuleCredReadAndSend
			}
			if f.Severity == SeverityRed {
				m.Severity = SeverityRed
			}
			if f.Confidence == ConfidenceMedium {
				m.Confidence = ConfidenceMedium
			}
			if f.Radius == RadiusAnyProject {
				m.Radius = RadiusAnyProject
			}
		}
		m.legs = append([][]way{reach}, m.legs[1:]...)
		m.Evidence = Evidence{
			Nodes:       agentFirst(sortedUnique(nodes), k.agent),
			Edges:       sortedUnique(edges),
			Locations:   sortedUnique(locations),
			Assumptions: sortedUnique(assumptions),
		}
		files := strings.Split(k.files, "\x00")
		m.ID = findingID(m.Rule, append([]string{k.agent, k.service}, files...)...)
		m.Params.Count = len(m.Evidence.Locations)
		m.Group = group(in, m.Evidence.Locations)
		out = append(out, m)
	}
	return out
}

// writeFinding builds a finding of rule (c) or (d) from its writes_config_of
// edges: one finding for every resource of the same agent and type.
func writeFinding(in Input, a *agentView, nodes map[string]graph.Node, rule string, edges []graph.Edge) Finding {
	var leg []way
	var resources, paths []string
	seen := map[string]bool{}
	for _, e := range edges {
		leg = append(leg, a.edgeWay(e, nodes, a.base))
		if !seen[e.To] {
			seen[e.To] = true
			resources = append(resources, e.To)
			paths = append(paths, nodes[e.To].Path)
		}
	}
	r := nodes[edges[0].To]
	_, key := writeRuleOf(a.node.ID, r)
	f := Finding{
		ID: key, Rule: rule, RuleVersion: RuleVersion, legs: [][]way{leg},
		Params: Params{Agent: a.node.Name, ResourceType: r.Type, Count: len(resources)},
	}
	switch rule {
	case RuleForeignAgentConfigWritable, RuleOwnConfigWritable:
		f.Severity = SeverityRed
	default:
		f.Severity = SeverityYellow
	}
	if r.Configures != a.node.ID {
		f.Params.TargetAgent = nodes[r.Configures].Name
	}
	f.Evidence = evidence(a.node.ID, resources, f.legs, paths)
	if r.Configures != a.node.ID {
		f.Evidence.Nodes = sortedUnique(append(f.Evidence.Nodes, r.Configures))
		f.Evidence.Nodes = agentFirst(f.Evidence.Nodes, a.node.ID)
	}
	f.Confidence = confidence(f.Evidence.Assumptions)
	f.Group = group(in, paths)
	return f
}

// evidence collects the nodes (agent first), edges, locations and the union
// of the assumptions of every way the finding uses.
func evidence(agent string, targets []string, legs [][]way, locations []string) Evidence {
	nodes := append([]string{}, targets...)
	var edges, assumptions []string
	for _, leg := range legs {
		for _, w := range leg {
			nodes = append(nodes, w.cap)
			if !strings.HasPrefix(w.code, "egress_") {
				edges = append(edges, w.id)
			}
			assumptions = append(assumptions, w.assumptions...)
		}
	}
	return Evidence{
		Nodes:       agentFirst(sortedUnique(append(nodes, agent)), agent),
		Edges:       sortedUnique(edges),
		Locations:   sortedUnique(locations),
		Assumptions: sortedUnique(assumptions),
	}
}

// confidence is medium when a premise assumption is among the finding's,
// high otherwise (E4: assumptions lower the confidence, never the severity).
func confidence(assumptions []string) string {
	for _, a := range assumptions {
		if premiseAssumptions[a] {
			return ConfidenceMedium
		}
	}
	return ConfidenceHigh
}

// group gathers the members (locations or resource paths) by repository
// family; members outside every repository go in the family "".
func group(in Input, members []string) Group {
	byFamily := map[string][]string{}
	for _, m := range sortedUnique(members) {
		fam := familyOf(in, m)
		byFamily[fam] = append(byFamily[fam], m)
	}
	g := Group{Count: len(sortedUnique(members)), Members: []MemberGroup{}}
	for fam, items := range byFamily {
		g.Members = append(g.Members, MemberGroup{Family: fam, Count: len(items), Items: items})
	}
	sort.Slice(g.Members, func(i, j int) bool {
		a, b := g.Members[i], g.Members[j]
		if a.Count != b.Count {
			return a.Count > b.Count
		}
		return a.Family < b.Family
	})
	return g
}

// familyOf is the family of the deepest configured repository holding the
// member's file, or "".
func familyOf(in Input, member string) string {
	file := memberFile(member)
	best := ""
	for _, r := range in.RepoRoots {
		if graph.Within(r, file) && len(r) > len(best) {
			best = r
		}
	}
	if best == "" {
		return ""
	}
	if fam, ok := in.Families[graph.CanonicalPath(best)]; ok {
		return fam
	}
	return best
}

// FindingRepos are the deepest of roots that hold one of the finding's
// files (its evidence locations), canonical and sorted (BV-273): the
// repositories whose complete check can show it was fixed. Empty for a
// finding outside every repository.
func FindingRepos(f Finding, roots []string) []string {
	var out []string
	for _, loc := range f.Evidence.Locations {
		file, best := memberFile(loc), ""
		for _, r := range roots {
			if graph.Within(r, file) && len(r) > len(best) {
				best = r
			}
		}
		if best != "" {
			out = append(out, graph.CanonicalPath(best))
		}
	}
	return sortedUnique(out)
}

// memberFile is the file of a location: before "#", without a final ":line".
func memberFile(loc string) string {
	if f, ok := graph.FileOfResource(loc); ok && strings.Contains(loc, "#") {
		return f
	}
	files := graph.CredentialFiles(graph.Node{Locations: []string{loc}})
	if len(files) == 1 {
		return files[0]
	}
	return loc
}

func sortedUnique(ss []string) []string {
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

// agentFirst moves the agent id to the front of a sorted id list.
func agentFirst(ids []string, agent string) []string {
	out := []string{agent}
	for _, id := range ids {
		if id != agent {
			out = append(out, id)
		}
	}
	return out
}
