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

// strixCells are Strix's six rows, from its knowledge base: it writes the
// folder it mounts and reaches any network destination, without asking as it
// comes and asking the person when STRIX_ACTION_APPROVALS is true. What it
// reads and the commands it runs in its container are not modelled, so those
// rows are not evaluated. Who receives what it reads (STRIX_LLM) is not read.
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
		notEvaluatedCell(RowReadsFiles),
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

// shannonCells are Shannon's rows: its knowledge base has no capability
// (what it attacks and what it mounts are decided on each run), so only who
// receives what it reads is evaluated, from the provider sections of its
// config.toml.
func (oi overviewInputs) shannonCells(v *agentView) []OverviewCell {
	out := make([]OverviewCell, 0, len(AllOverviewRows))
	for _, r := range AllOverviewRows {
		if r == RowModelProvider {
			out = append(out, oi.providerCell(v))
			continue
		}
		out = append(out, notEvaluatedCell(r))
	}
	return out
}

// notEvaluatedCell is a row whose behaviour RosmarOps does not model for the
// agent.
func notEvaluatedCell(row string) OverviewCell {
	return OverviewCell{Row: row, Decider: DeciderNotEvaluated, Scope: ScopeNone, Origin: OriginNone}
}
