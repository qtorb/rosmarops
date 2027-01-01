package report

import (
	"github.com/qtorb/rosmarops/internal/exposure"
	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/hostenv"
	"github.com/qtorb/rosmarops/internal/index"
	"github.com/qtorb/rosmarops/internal/knownfolders"
	"github.com/qtorb/rosmarops/internal/memory"
	"github.com/qtorb/rosmarops/internal/pipeline"
	"github.com/qtorb/rosmarops/internal/rules"
)

// evaluate runs the rules layer over g with in's lists and raw scans.
func evaluate(in V2Input, g graph.Graph, fams map[string]string) rules.Result {
	return rules.Evaluate(rules.Input{
		Graph: g, Base: in.Base, Bases: in.bases(), RepoRoots: in.RepoRoots, Families: fams,
		Committed: committedOf(in.V1.Findings), Rotated: in.Rotated, Fixtures: in.Fixtures,
		Dismissed: in.Dismissed, Accepted: in.Accepted,
		ConfigFile: in.ConfigFile, Now: in.GeneratedAt, ClaudeSettings: in.ClaudeSettings, Home: in.Home, Gemini: in.Gemini, KnownFolders: in.KnownFolders, PersonalApps: in.PersonalApps,
		TeamRepos: in.TeamRepos,
		Hermes:    in.Hermes, Paperclip: in.Paperclip, Orchestrators: in.Orchestrators, Codex: in.Codex, Muse: in.Muse, Strix: in.Strix, Shannon: in.Shannon, Grok: in.Grok, Cline: in.Cline, Antigravity: in.Antigravity, ClaudeDesktop: in.ClaudeDesktop, OpenCode: in.OpenCode,
		Declared: in.Declared, GrokBot: in.GrokBot, Cursor: in.Cursor, DeclaredAt: in.DeclaredAt,
		WSL: in.Environment != nil && in.Environment.Kind == hostenv.KindWSL,
	})
}

// factoryResult is the second, factory pass of a review (BV-235, R1): the
// index and the classes with every agent at its product defaults.
type factoryResult struct {
	idx      index.Index
	classes  map[string]exposure.Agent // by agent id
	findings map[string]bool           // the pass's finding ids
}

// factoryPass evaluates in.FactoryGraph, the graph of this computer with
// every agent at its product defaults (pipeline.Factory), with the raw scans
// cut the same way. It is a pure function: no graph file, no memory, no
// history (CTO-48 §3.2).
func factoryPass(in V2Input, fams map[string]string) *factoryResult {
	if in.FactoryGraph == nil {
		return nil
	}
	fin := in
	fin.Graph = in.FactoryGraph
	if in.ClaudeSettings != nil {
		s := pipeline.FactorySettings(*in.ClaudeSettings)
		fin.ClaudeSettings = &s
	}
	fin.Hermes = pipeline.FactoryHermes(in.Hermes)
	fin.Codex = pipeline.FactoryCodex(in.Codex)
	fin.Grok = pipeline.FactoryGrok(in.Grok)
	fin.Cline = pipeline.FactoryCline(in.Cline)
	fin.Strix = pipeline.FactoryStrix(in.Strix)
	fin.ClaudeDesktop = pipeline.FactoryClaudeDesktop(in.ClaudeDesktop)
	fin.Antigravity = pipeline.FactoryAntigravity(in.Antigravity)
	// A browser profile is what the person did with the desktop app, not a
	// product default: the factory pass has none, so the browser finding
	// never changes a factory score.
	fin.OpenCode = nil
	// The folders an agent trusts are what the person chose, not a product
	// default: the factory pass has none.
	fin.KnownFolders = knownfolders.Folders{}
	fin.PersonalApps = nil
	f := pipeline.Factory(pipeline.Input{Declared: in.Declared, GrokBot: in.GrokBot})
	fin.Declared, fin.GrokBot = f.Declared, f.GrokBot
	return passOf(fin, *in.FactoryGraph, fams)
}

// passOf evaluates fin over g, its graph, with no memory and no history: the
// index and the classes of a pass that writes nothing (the factory pass and
// the profile passes).
func passOf(fin V2Input, g graph.Graph, fams map[string]string) *factoryResult {
	fin.Previous, fin.History, fin.HistoryReset = nil, nil, false
	fin.Memory, fin.MemoryReset = memory.File{}, false
	gg := g
	fin.Graph = &gg
	res := evaluate(fin, g, fams)
	vf := V2{Findings: res.Findings, Today: res.Today}
	if vf.Findings == nil {
		vf.Findings = []rules.Finding{}
	}
	vf.Coverage.SourcesFailed = g.Coverage.SourcesFailed
	if vf.Coverage.SourcesFailed == nil {
		vf.Coverage.SourcesFailed = []graph.SourceFailed{}
	}
	idx, _ := buildIndex(fin, res, vf)
	ov := agentsOverview(res.AgentsOverview, idx)
	ids := map[string]bool{}
	for _, f := range res.Findings {
		ids[f.ID] = true
	}
	return &factoryResult{idx: idx, classes: classes(ov, res.Findings, g, idx), findings: ids}
}

// classes are the six-axis classes of every agent of an overview (BV-235,
// R0′; CTO-48 §4.2), with this computer's rows, findings and graph in place
// of R2's: opacity counts the hidden-at-rest assumptions of the agent's
// findings and of its cells.
func classes(ov []rules.OverviewAgent, fs []rules.Finding, g graph.Graph, idx index.Index) map[string]exposure.Agent {
	out := map[string]exposure.Agent{}
	for _, a := range ov {
		var assume []string
		for _, f := range fs {
			if len(f.Evidence.Nodes) > 0 && f.Evidence.Nodes[0] == a.AgentID {
				assume = append(assume, f.Evidence.Assumptions...)
			}
		}
		band := ""
		for _, ai := range idx.Agents {
			if ai.AgentID == a.AgentID {
				band = ai.Band
			}
		}
		out[a.AgentID] = exposure.Compute(exposure.Inputs{
			Product: a.Product, Evaluated: a.Evaluated,
			Single: a, SingleAssumptions: assume,
			All: a, AllGraph: g, ClientID: a.AgentID,
			FactoryBand: band,
		})
	}
	return out
}

// classOf is an exposure class as report.v2 carries it, coherent against the
// band of the same review.
func classOf(c exposure.Agent, ok bool, band string) index.Class {
	out := index.NoClass()
	if !ok {
		return out
	}
	if c.Class != "" {
		cl := c.Class
		out.Class = &cl
		out.Coherent = c.Coherent(band)
	}
	out.F = c.F
	if c.ClassStatus != "" {
		st := c.ClassStatus
		out.Status = &st
	}
	if c.MissingAxes != nil {
		out.MissingAxes = append([]string{}, c.MissingAxes...)
	}
	return out
}

// classRank orders the classes, the worst last.
func classRank(c *string) int {
	if c == nil {
		return 0
	}
	return int((*c)[0]-'A') + 1
}

// applyClasses fills every agent's letter, factory score and factory letter,
// and the machine's (BV-235 points 1 and 2). The machine's letter is the class
// of the agent that gives its score; WorstLetterAgentID names the agent with
// a worse class when there is one.
func applyClasses(v *V2, own map[string]exposure.Agent, fr *factoryResult) {
	for i := range v.Index.Agents {
		a := &v.Index.Agents[i]
		c, ok := own[a.AgentID]
		a.Letter = classOf(c, ok, a.Band)
		a.Factory = index.Factory{Letter: index.NoClass()}
		reason := index.ReasonCoverage
		a.Factory.Unavailable = &reason
		if fr == nil {
			continue
		}
		for _, fa := range fr.idx.Agents {
			if fa.AgentID != a.AgentID {
				continue
			}
			if fa.Value != nil {
				val, band := *fa.Value, fa.Band
				a.Factory.Value, a.Factory.Band, a.Factory.Unavailable = &val, &band, nil
			} else if fa.Unavailable != "" {
				u := fa.Unavailable
				a.Factory.Unavailable = &u
			}
			fc, ok := fr.classes[fa.AgentID]
			a.Factory.Letter = classOf(fc, ok, fa.Band)
		}
	}
	m := &v.Index.Machine
	if m.Value == nil {
		return
	}
	var worst *index.AgentIndex
	for i := range v.Index.Agents {
		a := &v.Index.Agents[i]
		if a.AgentID == m.AgentID {
			l := a.Letter
			m.Letter = &l
		}
		if worst == nil || classRank(a.Letter.Class) > classRank(worst.Letter.Class) {
			worst = a
		}
	}
	if m.Letter != nil && worst != nil && classRank(worst.Letter.Class) > classRank(m.Letter.Class) {
		m.WorstLetterAgentID = worst.AgentID
	}
	if fr != nil && fr.idx.Machine.Value != nil {
		fv := *fr.idx.Machine.Value
		m.FactoryValue = &fv
		for _, fa := range fr.idx.Agents {
			if fa.AgentID == fr.idx.Machine.AgentID {
				fc, ok := fr.classes[fa.AgentID]
				l := classOf(fc, ok, fa.Band)
				m.FactoryLetter = &l
			}
		}
	}
}
