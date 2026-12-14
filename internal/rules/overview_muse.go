package rules

import (
	"strings"

	"github.com/qtorb/rosmarops/internal/graph"
)

// Muse Code profiles as the overview reads them from its permission_mode
// capability's target.
const (
	museAutoReview   = graph.MuseModeAutoReview
	museAskMe        = "ask-me"
	museReadOnly     = "read-only"
	museUnrestricted = "unrestricted"
)

// museProfile is the profile in force and whether it comes from the product
// default (no permissions.default_profile in settings.json).
func museProfile(v *agentView) (profile string, factory bool) {
	for _, c := range v.inForce {
		if c.Type == graph.CapPermissionMode {
			return c.TargetScope, c.Basis == graph.BasisProductDefault
		}
	}
	return museAutoReview, true
}

// museBaseAssumptions are the assumptions every Muse Code cell carries:
// launch flags (--yolo, --disable-sandbox, --approval-judge off) and the
// permission choices it remembers per workspace are not readable at rest.
func museBaseAssumptions(extra ...string) []string {
	return sortedUnique(append([]string{AssumeLaunchFlagsNotReadable, graph.AssumeUIModeChoiceUnknown}, extra...))
}

// museCells are Muse Code's six rows, from its published documentation
// (Muse Code 1.4.28). Under Auto-review (the factory profile) and Ask me:
// the file tools read any path and write the workspace without approval
// (nobody), the shell runs recognised commands in the sandbox without
// asking (nobody, sandbox), and each new network destination goes to the
// approver: another AI model under Auto-review, the person under Ask me.
// Read-only reads the project and neither writes nor runs commands;
// Unrestricted has no approval and no sandbox.
func (oi overviewInputs) museCells(v *agentView) []OverviewCell {
	profile, factory := museProfile(v)
	origin := OriginConfigured
	if factory {
		origin = OriginProductDefault
	}
	return []OverviewCell{
		oi.museReadsCell(v, profile, origin),
		oi.museWritesCell(v, profile, origin),
		museRunsCell(profile, origin),
		oi.museSendsCell(v, profile, origin),
		oi.museChangesCell(v, profile),
		oi.providerCell(v),
	}
}

func (oi overviewInputs) museReadsCell(v *agentView, profile, origin string) OverviewCell {
	scope := ScopeMachine
	if profile == museReadOnly {
		scope = ScopeSameProject
	}
	cell := OverviewCell{Row: RowReadsFiles, Decider: DeciderNobody, Scope: scope, Origin: origin}
	creds, high := 0, 0
	for cred := range oi.reaches[v.node.ID] {
		creds++
		if classOf(oi.nodes[cred], oi.scopes[cred]) == ClassHigh {
			high++
		}
	}
	cell.Data.Projects = intp(len(oi.in.RepoRoots))
	cell.Data.CredentialsReachable, cell.Data.CredentialsReachableHigh = intp(creds), intp(high)
	cell.Data.FindingIDs = oi.findingsOf(v.node.ID, []string{RuleCredReadAndSend, RuleCredReadable}, "", "")
	cell.Data.Assumptions = museBaseAssumptions()
	if len(cell.Data.FindingIDs) == 0 {
		r := NoFindingNoTargets
		cell.NoFindingReason = &r
	}
	return cell
}

func (oi overviewInputs) museWritesCell(v *agentView, profile, origin string) OverviewCell {
	cell := OverviewCell{Row: RowWritesFiles, Decider: DeciderNobody, Scope: ScopeSameProject, Origin: origin}
	switch profile {
	case museReadOnly:
		cell.Decider, cell.Scope = DeciderBlocked, ScopeNone
	case museUnrestricted:
		cell.Scope = ScopeMachine
	default:
		// The sandbox keeps .git, .muse and .agents read-only.
		cell.Data.Excluded = []string{ExcludedSandboxProtectedPaths}
	}
	cell.Data.Projects = intp(len(oi.in.RepoRoots))
	cell.Data.Assumptions = museBaseAssumptions()
	r := NoFindingNotAFinding
	cell.NoFindingReason = &r
	return cell
}

func museRunsCell(profile, origin string) OverviewCell {
	cell := OverviewCell{Row: RowRunsCommands, Decider: DeciderNobody, Scope: ScopeSandbox, Origin: origin}
	switch profile {
	case museReadOnly:
		cell.Decider, cell.Scope = DeciderBlocked, ScopeNone
	case museUnrestricted:
		cell.Scope = ScopeMachine
	}
	cell.Data.Assumptions = museBaseAssumptions()
	r := NoFindingFeedsOtherFindings
	cell.NoFindingReason = &r
	return cell
}

func (oi overviewInputs) museSendsCell(v *agentView, profile, origin string) OverviewCell {
	cell := OverviewCell{Row: RowSendsOut, Scope: ScopeAnyDestination, Origin: origin}
	assume := museBaseAssumptions()
	switch {
	case len(v.egress) > 0:
		cell.Decider = DeciderNobody
		cell.Data.FindingIDs = oi.findingsOf(v.node.ID, []string{RuleCredReadAndSend}, "", v.codexInForceCap(graph.CapNetwork))
		if len(oi.reaches[v.node.ID]) == 0 {
			r := NoFindingNoTargets
			cell.NoFindingReason = &r
		}
	case profile == museAutoReview:
		cell.Decider, cell.Assumed = DeciderModel, true
		assume = museBaseAssumptions(AssumeReviewerModelPermits)
	default:
		// Ask me, and Read-only, whose network approval is not published
		// apart: the person.
		cell.Decider = DeciderYou
		cell.Assumed = profile == museReadOnly
	}
	cell.Data.Assumptions = assume
	return cell
}

func (oi overviewInputs) museChangesCell(v *agentView, profile string) OverviewCell {
	base := museBaseAssumptions()
	var cs []candidate
	var targets []string
	for _, e := range oi.foreign[v.node.ID] {
		r := oi.nodes[e.To]
		scope := ScopeInstructions
		if r.Type == graph.ResourceAgentConfig || r.Type == graph.ResourceAgentExecutable {
			scope = ScopeConfig
		}
		targets = append(targets, r.Configures)
		cs = append(cs, candidate{decider: DeciderNobody, scope: scope, basis: []string{museBasisOf(v, profile)}, assumptions: base})
	}
	if len(cs) == 0 {
		dec := DeciderYou
		if profile == museReadOnly {
			dec = DeciderBlocked
		}
		return OverviewCell{Row: RowChangesOtherAgents, Decider: dec, Scope: ScopeNone, Origin: OriginNone, Data: OverviewData{Assumptions: base}}
	}
	cell := pick(RowChangesOtherAgents, cs)
	cell.Data.TargetAgents = sortedUnique(targets)
	cell.Data.FindingIDs = oi.findingsOf(v.node.ID, []string{RuleForeignAgentConfigWritable, RuleForeignAgentInstructionsWritable}, "", "")
	cell.Data.Assumptions = base
	return cell
}

func museBasisOf(v *agentView, profile string) string {
	if _, factory := museProfile(v); factory || strings.TrimSpace(profile) == "" {
		return graph.BasisProductDefault
	}
	return graph.BasisConfigured
}
