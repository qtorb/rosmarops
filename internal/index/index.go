// Package index is the Agent Posture Score (decision 2026-10-24, índice de
// postura agéntica, I1–I14 with adjustments 1 and 2): a score out of 100
// per evaluated agent, higher is better, inside the band of the agent's
// worst v2 finding. It reads the rules' findings; it adds no judgement of
// its own beyond the published weights.
package index

import (
	"math"
	"sort"

	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/rules"
)

// Version is index_version: it goes up when the weights, K, the bands or
// the coverage conditions change (I7). Version 2 adds cred_in_git
// (decision 2026-10-24, memoria, M8); version 3 counts the agent extensions
// as agents present, not evaluated (decision 2026-10-26, agentes y MCP
// nuevos, A3), with the weights of version 2. Version 4 adds
// mcp_external_action (AP-10, BV-117/BV-121). The weights of versions 1 to 3
// are kept for the double calculation of I7. Version 5 adds
// computer_use_app_allowed (BV-193). Version 6 adds the four subagent rules
// (BV-268, Albert 20-11), weight 0 before it. Version 7 adds
// mcp_unpinned_launch and mcp_project_autoapprove (BV-274, Albert 21-11),
// weight 0 before it. Version 8 adds wallet_reachable. Version 9 adds
// mcp_shared_memory (Albert, 8 Dec 2026), weight 0 before it.
const Version = 9

// K is the constant of the formula (I3).
const K = 80.0

// Bands (I1, I12): the band is the agent's traffic light.
const (
	BandExposed   = "exposed"   // a red finding: 0–49
	BandOpenGaps  = "open_gaps" // a yellow finding, no red: 50–79
	BandContained = "contained" // neither: 80–100
)

// AllBands lists the bands.
var AllBands = []string{BandExposed, BandOpenGaps, BandContained}

// Reasons a score is not available (I5).
const (
	ReasonCoverage           = "coverage"             // the graph or a source of the agent could not be read
	ReasonNotApplicable      = "not_applicable"       // no AI agent on the machine
	ReasonAgentsNotEvaluated = "agents_not_evaluated" // machine score: an agent present has no inference
	// ReasonRepositoryReview: a repository review gives no score or class. A
	// score measures a computer: its credentials, its projects and what the
	// person turned on. A repository alone has none of that.
	ReasonRepositoryReview = "repository_review"
)

// Comparison statuses (I7).
const (
	CompareNone               = "none"
	CompareDirect             = "direct"
	CompareNotComparableRules = "not_comparable_rules"
	CompareNotComparableScope = "not_comparable_scope"
)

// Index is the index object of report.v2.json (I8).
type Index struct {
	IndexVersion     int          `json:"index_version"`
	RulesVersion     string       `json:"rules_version"`
	KnowledgeVersion string       `json:"knowledge_version"`
	Agents           []AgentIndex `json:"agents"`
	Machine          MachineScore `json:"machine"`
	Scope            Scope        `json:"scope"`

	// HistoryReset: index-history.json did not validate and was set aside
	// with the suffix .invalid; a new one starts (I9).
	HistoryReset bool `json:"history_reset"`
}

// Score is a value, or the code of why there is none.
type Score struct {
	Value       *int   `json:"value"`
	Unavailable string `json:"unavailable,omitempty"`
	Band        string `json:"band,omitempty"`
}

// MachineScore is the machine score (I5): the worst agent's score, and (BV-235,
// R0′/R1) that same agent's class and factory score, and the agent with the
// worst class when it is another one. The report fills the class and factory
// fields; index.Compute only the score and AgentID.
type MachineScore struct {
	Score
	// AgentID is the agent that gives Value; empty without a value.
	AgentID string `json:"-"`

	Letter        *Class `json:"letter,omitempty"`
	FactoryValue  *int   `json:"factory_value,omitempty"`
	FactoryLetter *Class `json:"factory_letter,omitempty"`
	// WorstLetterAgentID is the agent with the worst class of the computer
	// when it is not the one that gives Value (BV-235 point 2); omitted
	// otherwise.
	WorstLetterAgentID string `json:"worst_letter_agent_id,omitempty"`
	// Profiles are the computer's score with each measured profile of
	// Claude Code (BV-236 §4); omitted without Claude Code.
	Profiles []MachineProfile `json:"profiles,omitempty"`
}

// Class rules (BV-235, R0′).
const ClassRule = "weighted_v1"

// Class is an agent's class from the six axes (internal/exposure, R0′), as
// report.v2 carries it: class, F, status and missing axes are null or empty
// for an agent with no class; Coherent compares the class with the band of
// the same review (null without a class or a band).
type Class struct {
	Class       *string  `json:"class"`
	F           *float64 `json:"f"`
	Status      *string  `json:"status"`
	MissingAxes []string `json:"missing_axes"`
	Rule        string   `json:"rule"`
	Coherent    *bool    `json:"coherent"`
}

// NoClass is the class of an agent with none.
func NoClass() Class { return Class{MissingAxes: []string{}, Rule: ClassRule} }

// Factory is an agent's score on this computer with every agent at its
// product defaults (BV-235, R1).
type Factory struct {
	Value       *int    `json:"value"`
	Band        *string `json:"band"`
	Letter      Class   `json:"letter"`
	Unavailable *string `json:"unavailable"`
}

// Group is one group of an agent's findings (BV-235, R2) and the score
// without the whole group. Groups are not additive.
type Group struct {
	Group      string   `json:"group"`
	FindingIDs []string `json:"finding_ids"`
	Without    int      `json:"without"`
}

// Finding groups (report.v2 findingGroupKind): one per family of rules.
const (
	GroupKeys              = "keys"
	GroupAgentConfig       = "agent_config"
	GroupAgentInstructions = "agent_instructions"
	GroupExternalService   = "external_service"
	GroupRepository        = "repository"
	GroupComputerUse       = "computer_use"
	GroupN8N               = "n8n"
	GroupPackage           = "package"
	GroupAlwaysOn          = "always_on" // BV-251 (Albert 17-11): acts_without_you
)

// GroupOrder is the order of the groups in agent_index.groups.
var GroupOrder = []string{GroupKeys, GroupAgentConfig, GroupAgentInstructions, GroupExternalService, GroupRepository, GroupComputerUse, GroupN8N, GroupPackage, GroupAlwaysOn}

// GroupOf is the group of a rule; "" for a rule in none.
func GroupOf(rule string) string {
	switch rule {
	case rules.RuleCredReadAndSend, rules.RuleCredReadable, rules.RuleWalletReachable:
		return GroupKeys
	case rules.RuleForeignAgentConfigWritable, rules.RuleOwnConfigWritable:
		return GroupAgentConfig
	case rules.RuleForeignAgentInstructionsWritable, rules.RuleOwnInstructionsWritable, rules.RuleMCPSharedMemory:
		return GroupAgentInstructions
	case rules.RuleMCPExternalAction:
		return GroupExternalService
	case rules.RuleCredInGit, rules.RuleProjectHookRunsRepoScript:
		return GroupRepository
	case rules.RuleComputerUseAppAllowed:
		return GroupComputerUse
	case rules.RuleN8NMCPBridge, rules.RuleN8NKeyWithData:
		return GroupN8N
	case rules.RulePackageKnownMalicious:
		return GroupPackage
	case rules.RuleActsWithoutYou:
		return GroupAlwaysOn
	// BV-264: the orchestrator rules go in the existing groups (a new group
	// would change the report and space-view schemas): overriding an agent's
	// approvals is its configuration; a flawed version is a package; listening
	// beyond the computer and open sign-up let others give it orders.
	case rules.RuleOrchestratorSkipsApprovals:
		return GroupAgentConfig
	case rules.RuleOrchestratorVulnerableVersion:
		return GroupPackage
	case rules.RuleOrchestratorNetworkListen, rules.RuleOrchestratorOpenSignup:
		return GroupAlwaysOn
	// BV-268: a Claude Code subagent's header is Claude Code's configuration.
	case rules.RuleSubagentAllTools, rules.RuleSubagentPermissiveMode, rules.RuleSubagentHookCommand, rules.RuleSubagentInlineMCP:
		return GroupAgentConfig
	// BV-274: an MCP server whose code is not pinned is a package; approving
	// every project server is Claude Code's configuration.
	case rules.RuleMCPUnpinnedLaunch, rules.RuleMCPArchivedReferenceServer:
		return GroupPackage
	case rules.RuleMCPProjectAutoApprove:
		return GroupAgentConfig
	// OpenBot Desktop's settings: what it shares, what its browser
	// extension can reach and where its Bots run commands without asking.
	case rules.RuleOpenBotUsageDataOn, rules.RuleOpenBotBrowserLink, rules.RuleOpenBotHostCommandsAllowed:
		return GroupAgentConfig
	// OpenCode's browser is available to its agent unless its configuration
	// denies it.
	case rules.RuleOpenCodeBrowserAvailable, rules.RuleHomeFolderTrusted:
		return GroupAgentConfig
	// A team repository's agent files that differ from its last commit.
	case rules.RuleTeamRepoAgentFileUncommitted:
		return GroupAgentConfig
	// A part of its maker's that the installed version of an agent's app
	// carries, in the group of OpenBot's usage data.
	case rules.RuleMakerComponentPresent:
		return GroupAgentConfig
	}
	return ""
}

// AgentIndex is the score of one evaluated agent.
type AgentIndex struct {
	Agent   string `json:"agent"` // product name
	AgentID string `json:"agent_id"`
	Score
	Red    int `json:"red"`
	Yellow int `json:"yellow"`

	// Weights are, per finding, its weight and the score without it (I4).
	Weights []Weight `json:"weights"`

	// Projection is the score once today's action is applied, from its
	// declared effect (I6): full removes the findings it cuts completely,
	// radius_only takes them to same_project, partial changes nothing.
	Projection *Projection `json:"projection,omitempty"`

	Comparison Comparison `json:"comparison"`

	// Letter is the agent's class from the six axes on this computer
	// (BV-235, R0′); Factory its score with every agent at its product
	// defaults (R1). The report fills both.
	Letter  Class   `json:"letter"`
	Factory Factory `json:"factory"`
	// Groups are, per group of its findings, the score without the whole
	// group (R2).
	Groups []Group `json:"groups"`
	// Profiles are the agent's score and class with each measured profile
	// (BV-236 §4): Claude Code's, Cursor's and Grok Bot's declared ones, and
	// Grok Build's P2 off Windows. The report fills them.
	Profiles []Profile `json:"profiles,omitempty"`
}

// Profile is a score and class with one measured profile (BV-236 §4): for
// Claude Code and Grok Build, its block added to the agent's settings, in
// memory; for Cursor and Grok Bot, its declared answers.
type Profile struct {
	Profile string `json:"profile"`
	// OS is the system it was measured on (BV-249 §6): windows, macos or
	// linux, since P2 depends on it.
	OS     string `json:"os"`
	Value  int    `json:"value"`
	Letter Class  `json:"letter"`
}

// MachineProfile is the computer's score with one profile of Claude Code
// (the lowest among the evaluated agents), the class of the agent that gives
// it, and that agent.
type MachineProfile struct {
	Profile
	AgentID string `json:"agent_id"`
}

// Weight is one finding's weight and the score without it.
type Weight struct {
	FindingID string  `json:"finding_id"`
	Weight    float64 `json:"weight"`
	Without   int     `json:"without"`
}

// Projection is the score after today's action.
type Projection struct {
	ActionID string `json:"action_id"`
	Value    int    `json:"value"`
}

// Comparison is how this score compares with the last run's (I7).
type Comparison struct {
	Status    string `json:"status"`
	Previous  *int   `json:"previous,omitempty"`
	PrevRepos int    `json:"prev_repos,omitempty"`
	NowRepos  int    `json:"now_repos,omitempty"`

	// MethodDelta, when index_version changed since the previous run, is
	// how much of the change comes from the method (I7): this score minus
	// this graph's score with the previous version's weights.
	MethodDelta      *int `json:"method_delta,omitempty"`
	PrevIndexVersion int  `json:"prev_index_version,omitempty"`
}

// Scope is what the score covers.
type Scope struct {
	Evaluated    []string `json:"evaluated"`
	NotEvaluated []string `json:"not_evaluated"`
	Repos        int      `json:"repos"`
}

// Agent is one AI agent of the graph (an ai_client).
type Agent struct {
	ID, Name, Product, ConfigDir string
}

// Input is what the score is computed from.
type Input struct {
	GraphBuilt bool
	Agents     []Agent

	// Inference are the products the knowledge base has inference for.
	Inference map[string]bool

	Findings []rules.Finding
	Today    rules.Today

	// MediumReadable counts, per agent id, the medium credentials read with
	// no way out (posture).
	MediumReadable map[string]int

	SourcesFailed []graph.SourceFailed
	Repos         int

	RulesVersion, KnowledgeVersion string

	// Previous is the last history entry, nil for a first run.
	Previous *Entry
}

// weightOf is a finding's weight (I2): by rule and credential class, ×1.5
// for radius any_project on the credential rules. Confidence and group
// size do not change it.
func weightOf(f rules.Finding) float64 { return weightIn(Version, f) }

// weightIn is a finding's weight in an index version: version 1 has no
// cred_in_git (weight 0); versions 2 and 3 weigh it 20 when red, ×1.5 with
// a remote in some member, and 8 when yellow. Version 3 changes no weight.
// Version 4 adds mcp_external_action, weight 0 before it (AP-10, «Gravedad y
// peso»): money 20 red / 6 asking; infrastructure and database 15; every
// other class 8; ×1.5 when it reaches every project (radius any_project).
func weightIn(version int, f rules.Finding) float64 {
	// Version 7 adds the two MCP rules (BV-274, Albert 21-11): an unpinned
	// launch 6, ×1.5 when the server loads in every project (radius
	// any_project, as mcp_external_action); the automatic approval of project
	// servers 8. Weight 0 before it.
	// An archived reference server weighs as an unpinned launch, with the
	// same radius rule: it replaces that finding for the same server, so the
	// index stays at version 7.
	switch f.Rule {
	// Version 8 adds wallet_reachable (Albert, 6 Dec 2026): as a credential
	// of class high, 20 when the agent can also send data out without a
	// person (red), 8 when it can only read (yellow). Weight 0 before it.
	// Version 9 adds mcp_shared_memory (Albert, 8 Dec 2026): yellow, 6, as
	// foreign_agent_instructions_writable, since what one agent saves there
	// the others read as context. Weight 0 before it.
	case rules.RuleMCPSharedMemory:
		if version < 9 {
			return 0
		}
		return 6
	case rules.RuleWalletReachable:
		if version < 8 {
			return 0
		}
		if f.Severity == rules.SeverityRed {
			return 20
		}
		return 8
	case rules.RuleMCPUnpinnedLaunch, rules.RuleMCPArchivedReferenceServer:
		if version < 7 {
			return 0
		}
		if f.Radius == rules.RadiusAnyProject {
			return 9
		}
		return 6
	case rules.RuleMCPProjectAutoApprove:
		if version < 7 {
			return 0
		}
		return 8
	}
	// Version 6 adds the subagent rules (BV-268, Albert 20-11): a permissive
	// mode 15, a hook command or inline MCP servers 10, every tool 0 (shown,
	// not counted); weight 0 before it.
	switch f.Rule {
	case rules.RuleSubagentPermissiveMode, rules.RuleSubagentHookCommand, rules.RuleSubagentInlineMCP, rules.RuleSubagentAllTools:
		if version < 6 {
			return 0
		}
		switch f.Rule {
		case rules.RuleSubagentPermissiveMode:
			return 15
		case rules.RuleSubagentAllTools:
			return 0
		}
		return 10
	}
	// Version 5 adds computer_use_app_allowed (BV-193, CTO-22 Computer Use §6):
	// 15 for a terminal/interpreter app or default_app_access allow (red), 6 for
	// any other app (yellow); weight 0 before it.
	if f.Rule == rules.RuleComputerUseAppAllowed {
		if version < 5 {
			return 0
		}
		if f.Severity == rules.SeverityRed {
			return 15
		}
		return 6
	}
	// BV-251 (CTO-62 §2.1, option A): acts_without_you weighs by who can wake
	// the agent. Its findings exist from this release on, so no earlier
	// report has one to re-weigh: the index version does not change.
	if f.Rule == rules.RuleActsWithoutYou {
		return rules.WakeWeight(f)
	}
	if f.Rule == rules.RuleMCPExternalAction {
		if version < 4 {
			return 0
		}
		var w float64
		switch f.Params.Category {
		case rules.CategoryMoney:
			if f.Severity == rules.SeverityRed {
				w = 20
			} else {
				w = 6
			}
		case rules.CategoryInfrastructure, rules.CategoryDatabase:
			w = 15
		default:
			w = 8
		}
		if f.Radius == rules.RadiusAnyProject {
			w *= 1.5
		}
		return w
	}
	if f.Rule == rules.RuleCredInGit {
		if version < 2 {
			return 0
		}
		if f.Severity != rules.SeverityRed {
			return 8
		}
		if f.Params.HasRemote != nil && *f.Params.HasRemote {
			return 30
		}
		return 20
	}
	var w float64
	switch f.Rule {
	case rules.RuleCredReadAndSend:
		w = 8 // medium (and unclassified, which counts as medium)
		if f.Params.Class == rules.ClassHigh {
			w = 20
		}
	case rules.RuleCredReadable:
		w = 8
	case rules.RuleForeignAgentConfigWritable, rules.RuleOwnConfigWritable:
		w = 15
	case rules.RuleForeignAgentInstructionsWritable:
		w = 6
	case rules.RuleOwnInstructionsWritable:
		w = 4
	}
	if (f.Rule == rules.RuleCredReadAndSend || f.Rule == rules.RuleCredReadable) && f.Radius == rules.RadiusAnyProject {
		w *= 1.5
	}
	return w
}

// postureWeight is the weight of one medium credential readable with no
// way out (I2). Low credentials and templates weigh 0.
const postureWeight = 2

// item is one weighed element: a finding's severity and weight.
type item struct {
	id       string
	severity string
	weight   float64
}

// score is the formula (I3): the band of the worst finding, and inside it
// ⌊span × K / (K + P)⌋ above the band's floor. A yellow finding of weight 0
// is not counted for the band.
func score(items []item, posture float64) (int, string) {
	p, red, yellow := posture, false, false
	for _, it := range items {
		p += it.weight
		red = red || it.severity == rules.SeverityRed
		// A yellow finding of weight 0 is shown, not counted: it does not
		// mark the band either, so an agent with nothing else stays
		// contained. A red one always marks it.
		yellow = yellow || (it.severity == rules.SeverityYellow && it.weight > 0)
	}
	f := K / (K + p)
	switch {
	case red:
		return int(math.Floor(49 * f)), BandExposed
	case yellow:
		return 50 + int(math.Floor(29*f)), BandOpenGaps
	}
	return 80 + int(math.Floor(20*f)), BandContained
}

// Compute computes the index (I1–I8).
func Compute(in Input) Index {
	idx := Index{
		IndexVersion: Version, RulesVersion: in.RulesVersion, KnowledgeVersion: in.KnowledgeVersion,
		Agents: []AgentIndex{},
		Scope:  Scope{Evaluated: []string{}, NotEvaluated: []string{}, Repos: in.Repos},
	}
	byAgent, machine := groupFindings(in.Findings)
	agents := append([]Agent{}, in.Agents...)
	sort.SliceStable(agents, func(i, j int) bool { return agents[i].Name < agents[j].Name })
	// Detected, not evaluated: one per product code, an ai_client and an
	// extension of one product joined (A3).
	pending := map[string]bool{}
	for _, a := range agents {
		if !in.Inference[a.Product] {
			if !pending[a.Product] {
				pending[a.Product] = true
				idx.Scope.NotEvaluated = append(idx.Scope.NotEvaluated, a.Name)
			}
			continue
		}
		idx.Scope.Evaluated = append(idx.Scope.Evaluated, a.Name)
		idx.Agents = append(idx.Agents, agentIndex(in, a, append(append([]rules.Finding{}, byAgent[a.ID]...), machine...)))
	}
	idx.Scope.Evaluated, idx.Scope.NotEvaluated = uniq(idx.Scope.Evaluated), uniq(idx.Scope.NotEvaluated)

	// The machine score (I5): only when every agent present has a score;
	// the worst of them. No agent: not applicable, never 100.
	switch {
	case len(agents) == 0:
		idx.Machine.Unavailable = ReasonNotApplicable
	case len(idx.Scope.NotEvaluated) > 0:
		idx.Machine.Unavailable = ReasonAgentsNotEvaluated
	default:
		for _, a := range idx.Agents {
			if a.Value == nil {
				idx.Machine = MachineScore{Score: Score{Unavailable: ReasonCoverage}}
				break
			}
			if idx.Machine.Value == nil || *a.Value < *idx.Machine.Value {
				v := *a.Value
				idx.Machine = MachineScore{Score: Score{Value: &v, Band: a.Band}, AgentID: a.AgentID}
			}
		}
	}
	return idx
}

// WithoutSet is the score of every evaluated agent, and of the computer,
// with a set of findings fixed at once: the same formula as today, over the
// findings that are not in ids (the report's «If you fix this» for a group of
// findings). The scores are of that one set: two sets' gains do not add up.
// machine is nil when the computer has no score.
func WithoutSet(in Input, ids map[string]bool) (agents map[string]int, machine *int) {
	rest := in
	rest.Findings = nil
	for _, f := range in.Findings {
		if !ids[f.ID] {
			rest.Findings = append(rest.Findings, f)
		}
	}
	rest.Previous = nil
	idx := Compute(rest)
	agents = map[string]int{}
	for _, a := range idx.Agents {
		if a.Value != nil {
			agents[a.AgentID] = *a.Value
		}
	}
	return agents, idx.Machine.Value
}

// covered reports the coverage conditions of §2 for agent a, per agent
// (BV-101, decision 3; LECTURA-103 §2): the graph was built and no source of
// THIS agent (a source inside its configuration folder) failed to be read. A
// source failing elsewhere — another agent's, or a global step — no longer voids
// this agent's score or note; it still raises the run to at least yellow (B6)
// via the status reducer and is still listed in «What we could not read», both
// independent of this function.
func covered(in Input, a Agent) bool {
	if !in.GraphBuilt {
		return false
	}
	if a.ConfigDir == "" {
		return true
	}
	for _, f := range in.SourcesFailed {
		if graph.Within(a.ConfigDir, f.Path) {
			return false
		}
	}
	return true
}

func agentIndex(in Input, a Agent, fs []rules.Finding) AgentIndex {
	ai := AgentIndex{
		Agent: a.Name, AgentID: a.ID, Weights: []Weight{}, Groups: []Group{},
		Letter: NoClass(), Factory: Factory{Letter: NoClass()},
	}
	for _, f := range fs {
		switch f.Severity {
		case rules.SeverityRed:
			ai.Red++
		case rules.SeverityYellow:
			ai.Yellow++
		}
	}
	if !covered(in, a) {
		ai.Unavailable = ReasonCoverage
		ai.Comparison = Comparison{Status: CompareNone}
		return ai
	}
	posture := float64(postureWeight * in.MediumReadable[a.ID])
	items := make([]item, len(fs))
	for i, f := range fs {
		items[i] = item{f.ID, f.Severity, weightOf(f)}
	}
	v, band := score(items, posture)
	ai.Value, ai.Band = &v, band
	for i, f := range fs {
		rest := append(append([]item{}, items[:i]...), items[i+1:]...)
		without, _ := score(rest, posture)
		ai.Weights = append(ai.Weights, Weight{FindingID: f.ID, Weight: items[i].weight, Without: without})
	}
	// R2: the score without each whole group, in GroupOrder.
	for _, grp := range GroupOrder {
		var ids []string
		var rest []item
		for i, f := range fs {
			if GroupOf(f.Rule) == grp {
				ids = append(ids, f.ID)
				continue
			}
			rest = append(rest, items[i])
		}
		if len(ids) == 0 {
			continue
		}
		without, _ := score(rest, posture)
		ai.Groups = append(ai.Groups, Group{Group: grp, FindingIDs: ids, Without: without})
	}
	if p, ok := project(fs, in.Today, posture); ok {
		ai.Projection = &p
	}
	ai.Comparison = compare(in, ai)
	if prev := in.Previous; prev != nil && prev.IndexVersion != Version && ai.Comparison.Status == CompareDirect {
		// I7: the score of this graph with the previous method too; the
		// difference is the method's, not the machine's.
		old := make([]item, len(fs))
		for i, f := range fs {
			old[i] = item{f.ID, f.Severity, weightIn(prev.IndexVersion, f)}
		}
		then, _ := score(old, posture)
		d := v - then
		ai.Comparison.MethodDelta = &d
		ai.Comparison.PrevIndexVersion = prev.IndexVersion
	}
	return ai
}

// groupFindings are the findings by agent id and those with no agent, which
// weigh in every agent's score.
func groupFindings(fs []rules.Finding) (map[string][]rules.Finding, []rules.Finding) {
	byAgent := map[string][]rules.Finding{}
	var machine []rules.Finding
	for _, f := range fs {
		switch {
		case rules.IsMachineFinding(f):
			machine = append(machine, f)
		case len(f.Evidence.Nodes) > 0:
			// A shared memory weighs on every agent that shares it.
			for _, a := range rules.FindingAgentIDs(f) {
				byAgent[a] = append(byAgent[a], f)
			}
		}
	}
	return byAgent, machine
}

// ActionProjections are, per evaluated agent with a score, the score after
// each radius_only action of its findings, computed as today's projection
// (I6, project): the line of each row whose action only narrows the reach
// (informe HTML v3 §15.3). Not part of the index.
func ActionProjections(in Input) map[string]map[string]int {
	out := map[string]map[string]int{}
	byAgent, machine := groupFindings(in.Findings)
	for _, a := range in.Agents {
		if !in.Inference[a.Product] || !covered(in, a) {
			continue
		}
		fs := append(append([]rules.Finding{}, byAgent[a.ID]...), machine...)
		posture := float64(postureWeight * in.MediumReadable[a.ID])
		for _, f := range fs {
			for _, act := range f.Actions {
				if act.Completeness != rules.CompletenessRadiusOnly {
					continue
				}
				if p, ok := project(fs, rules.Today{ActionID: act.ID}, posture); ok {
					if out[a.ID] == nil {
						out[a.ID] = map[string]int{}
					}
					out[a.ID][act.ID] = p.Value
				}
			}
		}
	}
	return out
}

// project applies today's action to the agent's findings (I6, §3): a
// finding where the action is full disappears; radius_only takes it to
// same_project; partial leaves it.
func project(fs []rules.Finding, today rules.Today, posture float64) (Projection, bool) {
	if today.ActionID == "" {
		return Projection{}, false
	}
	var items []item
	touched := false
	for _, f := range fs {
		g := f
		for _, act := range f.Actions {
			if act.ID != today.ActionID {
				continue
			}
			touched = true
			switch act.Completeness {
			case rules.CompletenessFull:
				g.Rule = "" // removed
			case rules.CompletenessRadiusOnly:
				g.Radius = rules.RadiusSameProject
			}
		}
		if g.Rule != "" {
			items = append(items, item{g.ID, g.Severity, weightOf(g)})
		}
	}
	if !touched {
		return Projection{}, false
	}
	v, _ := score(items, posture)
	return Projection{ActionID: today.ActionID, Value: v}, true
}

// compare is the comparison with the last run (I7): direct with the same
// versions and scope; not comparable when the rules or the knowledge base
// changed, or the scope changed (the evaluated agents, or more than 10%
// fewer repositories). A previous entry of an earlier index version is
// compared directly, with the method's share apart (MethodDelta); one of a
// later version is not comparable.
func compare(in Input, ai AgentIndex) Comparison {
	prev := in.Previous
	if prev == nil {
		return Comparison{Status: CompareNone}
	}
	var pa *EntryAgent
	for i := range prev.Agents {
		if prev.Agents[i].Agent == ai.Agent {
			pa = &prev.Agents[i]
		}
	}
	if pa == nil || pa.Value == nil || ai.Value == nil {
		return Comparison{Status: CompareNone}
	}
	switch {
	case prev.IndexVersion > Version || prev.RulesVersion != in.RulesVersion || prev.KnowledgeVersion != in.KnowledgeVersion:
		return Comparison{Status: CompareNotComparableRules, Previous: pa.Value}
	case !sameStrings(prev.Scope.Agents, evaluatedNames(in)) || float64(in.Repos) < 0.9*float64(prev.Scope.Repos):
		return Comparison{Status: CompareNotComparableScope, Previous: pa.Value, PrevRepos: prev.Scope.Repos, NowRepos: in.Repos}
	}
	return Comparison{Status: CompareDirect, Previous: pa.Value}
}

func evaluatedNames(in Input) []string {
	var out []string
	for _, a := range in.Agents {
		if in.Inference[a.Product] {
			out = append(out, a.Name)
		}
	}
	return uniq(out)
}

func sameStrings(a, b []string) bool {
	a, b = uniq(a), uniq(b)
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func uniq(ss []string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, s := range ss {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out
}
