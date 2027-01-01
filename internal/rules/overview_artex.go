package rules

import (
	"github.com/qtorb/rosmarops/internal/graph"
)

// artexMode reads ARTEX's in-force capabilities: off when its commands run
// outside the sandbox (ARTEX_SANDBOX off), extra when folders of the
// computer are set for its tasks and RosmarOps does not know which.
func artexMode(v *agentView) (off, extra bool) {
	for _, c := range v.inForce {
		switch {
		case c.Type == graph.CapExecuteShell && c.TargetScope == graph.ArtexScopeNoSandbox:
			off = true
		case c.Type == graph.CapReadFiles && c.TargetScope == graph.ArtexScopeExtraFolders:
			extra = true
		}
	}
	return off, extra
}

// artexCells are ARTEX's six rows. It never asks: every agent of it runs in
// bypassPermissions, so nobody decides what it runs and sends.
//
// As it comes, with the sandbox required, a task runs in a worker container
// that sees nothing of the computer: it reads and writes no file of it, its
// commands stay in the sandbox and it sends only within the scope the
// operator approved. With extra folders set for the tasks, what it reads is
// not evaluated: RosmarOps knows they are set and not which they are.
//
// With ARTEX_SANDBOX off its commands run outside the sandbox: it reads and
// writes its own clone, whose keys it can then send anywhere. Where those
// commands run depends on how ARTEX was started (its panel container, or
// the program alone), which is not visible at rest, so the row takes the
// less controlled case, the computer.
//
// Who receives what it reads is not read: the model profiles are in its
// database.
func (oi overviewInputs) artexCells(v *agentView) []OverviewCell {
	off, extra := artexMode(v)
	assume := []string{AssumeLaunchFlagsNotReadable}
	none := func(row, decider string) OverviewCell {
		return OverviewCell{Row: row, Decider: decider, Scope: ScopeNone, Origin: OriginProductDefault, Data: OverviewData{Assumptions: assume}}
	}
	if !off {
		reads := none(RowReadsFiles, DeciderBlocked)
		if extra {
			reads = notEvaluatedCell(RowReadsFiles)
		}
		runs := OverviewCell{Row: RowRunsCommands, Decider: DeciderNobody, Scope: ScopeSandbox, Origin: OriginProductDefault, Data: OverviewData{Assumptions: assume}}
		sends := OverviewCell{Row: RowSendsOut, Decider: DeciderNobody, Scope: ScopeListedDestinations, Origin: OriginProductDefault, Data: OverviewData{Assumptions: assume}}
		noTargets := NoFindingNoTargets
		sends.NoFindingReason = &noTargets
		return []OverviewCell{
			reads,
			none(RowWritesFiles, DeciderBlocked),
			runs,
			sends,
			{Row: RowChangesOtherAgents, Decider: DeciderNobody, Scope: ScopeNone, Origin: OriginNone, Data: OverviewData{Assumptions: assume}},
			oi.providerCell(v),
		}
	}

	reads := OverviewCell{Row: RowReadsFiles, Decider: DeciderNobody, Scope: ScopeSameProject, Origin: OriginConfigured}
	creds, high := 0, 0
	for cred := range oi.reaches[v.node.ID] {
		creds++
		if classOf(oi.nodes[cred], oi.scopes[cred]) == ClassHigh {
			high++
		}
	}
	// Its own clone is the one project it reads and writes.
	reads.Data.Projects = intp(1)
	reads.Data.CredentialsReachable, reads.Data.CredentialsReachableHigh = intp(creds), intp(high)
	reads.Data.FindingIDs = oi.findingsOf(v.node.ID, []string{RuleCredReadAndSend, RuleCredReadable}, "", "")
	reads.Data.Assumptions = assume
	if len(reads.Data.FindingIDs) == 0 {
		r := NoFindingNoTargets
		reads.NoFindingReason = &r
	}

	writes := OverviewCell{Row: RowWritesFiles, Decider: DeciderNobody, Scope: ScopeSameProject, Origin: OriginConfigured}
	writes.Data.Projects = intp(1)
	writes.Data.Assumptions = assume
	notFinding := NoFindingNotAFinding
	writes.NoFindingReason = &notFinding

	runs := OverviewCell{Row: RowRunsCommands, Decider: DeciderNobody, Scope: ScopeMachine, Origin: OriginConfigured, Data: OverviewData{Assumptions: assume}}

	sends := OverviewCell{Row: RowSendsOut, Decider: DeciderNobody, Scope: ScopeAnyDestination, Origin: OriginConfigured}
	sends.Data.Assumptions = assume
	sends.Data.FindingIDs = oi.findingsOf(v.node.ID, []string{RuleCredReadAndSend}, "", v.codexInForceCap(graph.CapNetwork))
	if len(sends.Data.FindingIDs) == 0 {
		r := NoFindingNoTargets
		sends.NoFindingReason = &r
	}

	return []OverviewCell{
		reads,
		writes,
		runs,
		sends,
		oi.strixChangesCell(v, DeciderNobody, OriginConfigured, assume),
		oi.providerCell(v),
	}
}
