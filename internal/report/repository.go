package report

import (
	"path/filepath"
	"regexp"
	"strings"

	"github.com/qtorb/rosmarops/internal/finding"
	"github.com/qtorb/rosmarops/internal/graph"
	"github.com/qtorb/rosmarops/internal/index"
	"github.com/qtorb/rosmarops/internal/rules"
)

// Codes a repository review writes in its report.
const (
	// IntegrityCheckedByCaller: RosmarOps did not compare its binary with an
	// earlier run, since a repository review keeps no state.
	IntegrityCheckedByCaller = "checked_by_caller"
	// AssumedFolderTrusted: the folder was read as a trusted one.
	AssumedFolderTrusted = "folder_trusted"
	// ReasonLinkOutsideFolder: a symbolic link in the repository whose target
	// is outside it; it was not opened.
	ReasonLinkOutsideFolder = "link_outside_folder"
)

// BuildRepositoryV2 is the report of a repository review (`rosmarops repo`):
// BuildV2's report of the folder's graph, with what makes sense only for a
// computer taken out.
//
//   - Only the findings that stand on a file of the repository stay. A
//     finding that rests only on how the agent's product behaves out of the
//     box says nothing about this repository.
//   - No score and no class, for any agent or for the whole: each carries the
//     reason code repository_review instead.
//   - The report says it is a repository review, that the caller checked the
//     binary, and that the folder was read as trusted.
//   - Each link that leads outside the folder is a source not read.
//
// root is the reviewed folder; linksOutside are those links.
func BuildRepositoryV2(in V2Input, root string, linksOutside []string) V2 {
	v, _ := BuildV2(in)
	v.Mode, v.Integrity, v.Assumed = graph.ModeRepository, IntegrityCheckedByCaller, []string{AssumedFolderTrusted}

	kept := []rules.Finding{}
	for _, f := range v.Findings {
		if locatedIn(f, root) {
			kept = append(kept, f)
		}
	}
	v.Findings, v.Dismissed = kept, nil
	v.Today = rules.TodayOf(kept)

	for _, p := range linksOutside {
		v.Coverage.SourcesFailed = append(v.Coverage.SourcesFailed, graph.SourceFailed{Path: p, Reason: ReasonLinkOutsideFolder})
	}

	byAgent := map[string][2]int{}
	for _, f := range kept {
		if rules.IsMachineFinding(f) {
			continue
		}
		for _, id := range rules.FindingAgentIDs(f) {
			c := byAgent[id]
			switch f.Severity {
			case rules.SeverityRed:
				c[0]++
			case rules.SeverityYellow:
				c[1]++
			}
			byAgent[id] = c
		}
	}
	notApplicable := index.ReasonNotApplicable
	for i := range v.Index.Agents {
		a := &v.Index.Agents[i]
		*a = index.AgentIndex{
			Agent: a.Agent, AgentID: a.AgentID,
			Score:  index.Score{Unavailable: index.ReasonRepositoryReview},
			Red:    byAgent[a.AgentID][0],
			Yellow: byAgent[a.AgentID][1],

			Weights: []index.Weight{}, Groups: []index.Group{},
			Comparison: index.Comparison{Status: index.CompareNone},
			Letter:     index.NoClass(),
			Factory:    index.Factory{Letter: index.NoClass(), Unavailable: &notApplicable},
		}
	}
	v.Index.Machine = index.MachineScore{Score: index.Score{Unavailable: index.ReasonRepositoryReview}}

	// Fail-secure, as in every review: a source not read is at least yellow.
	v.Status = string(maxStatus(finding.Status(v.Legacy.Status), reduceV2(kept, v.Coverage.SourcesFailed)))
	return v
}

// lineSuffix is the ":<line>" a location ends with when it names a line.
var lineSuffix = regexp.MustCompile(`:[0-9]+$`)

// locatedIn reports that one of the finding's evidence locations is a file
// in root or below it. A location is a file, optionally followed by
// "#<pointer>" or ":<line>"; a knowledge-base entry or a registry value is
// not a file of the repository.
func locatedIn(f rules.Finding, root string) bool {
	for _, loc := range f.Evidence.Locations {
		file, _, _ := strings.Cut(loc, "#")
		file = lineSuffix.ReplaceAllString(file, "")
		if !filepath.IsAbs(file) {
			continue
		}
		if graph.Within(root, file) {
			return true
		}
	}
	return false
}
