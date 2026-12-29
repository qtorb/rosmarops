package rules

import (
	"github.com/qtorb/rosmarops/internal/graph"
)

// strixApprovals reports whether Strix asks before it acts
// (STRIX_ACTION_APPROVALS true: its permission_mode capability asks) and
// whether that comes from its factory values.
func strixApprovals(v *agentView) (asks, factory bool) {
	for _, c := range v.inForce {
		if c.Type == graph.CapPermissionMode {
			return c.Approval == graph.ApprovalAsk, c.Basis == graph.BasisProductDefault
		}
	}
	return false, true
}

// strixCells are Strix's six rows, from its knowledge base: it reads and
// writes the folder it mounts and reaches any network destination, without
// asking as it comes and asking the person when STRIX_ACTION_APPROVALS is
// true. The commands it runs in its container are not modelled, so that row
// is not evaluated. Who receives what it reads (STRIX_LLM) is not read.
func (oi overviewInputs) strixCells(v *agentView) []OverviewCell {
	asks, factory := strixApprovals(v)
	origin, decider := OriginConfigured, DeciderNobody
	if factory {
		origin = OriginProductDefault
	}
	if asks {
		decider = DeciderYou
	}
	assume := []string{AssumeLaunchFlagsNotReadable}

	writes := OverviewCell{Row: RowWritesFiles, Decider: decider, Scope: ScopeSameProject, Origin: origin}
	writes.Data.Projects = intp(len(oi.in.RepoRoots))
	writes.Data.Assumptions = assume
	notFinding := NoFindingNotAFinding
	writes.NoFindingReason = &notFinding

	sends := OverviewCell{Row: RowSendsOut, Decider: decider, Scope: ScopeAnyDestination, Origin: origin}
	sends.Data.Assumptions = assume
	if !asks {
		sends.Data.FindingIDs = oi.findingsOf(v.node.ID, []string{RuleCredReadAndSend}, "", v.codexInForceCap(graph.CapNetwork))
	}
	if len(sends.Data.FindingIDs) == 0 {
		r := NoFindingNoTargets
		sends.NoFindingReason = &r
	}

	return []OverviewCell{
		oi.mountReadsCell(v, decider, origin),
		writes,
		notEvaluatedCell(RowRunsCommands),
		sends,
		oi.strixChangesCell(v, decider, origin, assume),
		oi.providerCell(v),
	}
}

// strixChangesCell: the other agents' files it writes in the folder it
// mounts, from its inferred writes_config_of edges.
func (oi overviewInputs) strixChangesCell(v *agentView, decider, origin string, assume []string) OverviewCell {
	var cs []candidate
	var targets []string
	basis := graph.BasisConfigured
	if origin == OriginProductDefault {
		basis = graph.BasisProductDefault
	}
	for _, e := range oi.foreign[v.node.ID] {
		r := oi.nodes[e.To]
		scope := ScopeInstructions
		if r.Type == graph.ResourceAgentConfig || r.Type == graph.ResourceAgentExecutable {
			scope = ScopeConfig
		}
		targets = append(targets, r.Configures)
		cs = append(cs, candidate{decider: decider, scope: scope, basis: []string{basis}, assumptions: assume})
	}
	if len(cs) == 0 {
		return OverviewCell{Row: RowChangesOtherAgents, Decider: decider, Scope: ScopeNone, Origin: OriginNone, Data: OverviewData{Assumptions: assume}}
	}
	cell := pick(RowChangesOtherAgents, cs)
	cell.Data.TargetAgents = sortedUnique(targets)
	cell.Data.FindingIDs = oi.findingsOf(v.node.ID, []string{RuleForeignAgentConfigWritable, RuleForeignAgentInstructionsWritable}, "", "")
	cell.Data.Assumptions = assume
	return cell
}

// mountReadsCell is the reads row of an agent that reads the folder it
// mounts: the credentials inside the repositories the review found.
func (oi overviewInputs) mountReadsCell(v *agentView, decider, origin string) OverviewCell {
	cell := OverviewCell{Row: RowReadsFiles, Decider: decider, Scope: ScopeSameProject, Origin: origin}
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
	cell.Data.Assumptions = []string{AssumeLaunchFlagsNotReadable}
	if len(cell.Data.FindingIDs) == 0 {
		r := NoFindingNoTargets
		cell.NoFindingReason = &r
	}
	return cell
}

// shannonCells are Shannon's rows, from its knowledge base: it reads the
// repository it mounts read-only, so it writes nothing there and changes no
// other agent, and reaches any network destination, without asking. The
// commands it runs in its container are not modelled, so that row is not
// evaluated. Who receives what it reads comes from the provider sections of
// its config.toml.
func (oi overviewInputs) shannonCells(v *agentView) []OverviewCell {
	assume := []string{AssumeLaunchFlagsNotReadable}
	writes := OverviewCell{Row: RowWritesFiles, Decider: DeciderBlocked, Scope: ScopeNone, Origin: OriginProductDefault}
	writes.Data.Assumptions = assume
	sends := OverviewCell{Row: RowSendsOut, Decider: DeciderNobody, Scope: ScopeAnyDestination, Origin: OriginProductDefault}
	sends.Data.Assumptions = assume
	sends.Data.FindingIDs = oi.findingsOf(v.node.ID, []string{RuleCredReadAndSend}, "", v.codexInForceCap(graph.CapNetwork))
	if len(sends.Data.FindingIDs) == 0 {
		r := NoFindingNoTargets
		sends.NoFindingReason = &r
	}
	return []OverviewCell{
		oi.mountReadsCell(v, DeciderNobody, OriginProductDefault),
		writes,
		notEvaluatedCell(RowRunsCommands),
		sends,
		{Row: RowChangesOtherAgents, Decider: DeciderNobody, Scope: ScopeNone, Origin: OriginNone, Data: OverviewData{Assumptions: assume}},
		oi.providerCell(v),
	}
}

// notEvaluatedCell is a row whose behaviour RosmarOps does not model for the
// agent.
func notEvaluatedCell(row string) OverviewCell {
	return OverviewCell{Row: row, Decider: DeciderNotEvaluated, Scope: ScopeNone, Origin: OriginNone}
}
