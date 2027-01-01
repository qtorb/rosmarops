package report

import (
	"crypto/sha256"
	"encoding/hex"
	"html"
	"strconv"
	"strings"

	"github.com/qtorb/rosmarops/internal/catalog"
	"github.com/qtorb/rosmarops/internal/index"
	"github.com/qtorb/rosmarops/internal/rules"
)

// One problem, one row, outside the HTML report too: the findings window and
// the space package group the findings by the same two rules the report's
// first screen uses (groupIssues), and name each problem with the title the
// report gives it. Grouping changes what is listed, never what is counted:
// the findings, their ids, the score and the class stay per finding.

// Problem is one problem as the findings window lists it: its key, the
// worst level of its findings, the report's title for it, and its findings
// in the report's order.
type Problem struct {
	Key      string
	Severity string // rules.SeverityRed or rules.SeverityYellow
	Title    string
	// CountText is «{n} findings», written as the report's first screen
	// writes it on a narrow page; empty for a problem of one finding.
	CountText string
	Findings  []string
}

// Problems groups cards, the findings window's own, into problems. The
// findings still open, the accepted ones and the dismissed ones are grouped
// apart, so a row never mixes findings the person left in different lists,
// and each row's title counts only its own findings. The rows come in the
// cards' order: open, accepted, dismissed.
func Problems(v V2, cat catalog.Catalog, home string, cards []FindingCard) []Problem {
	c := htmlCtx{v: v, cat: cat, home: home, score: map[string]*index.AgentIndex{}, rows: credRows(v)}
	byID := map[string]rules.Finding{}
	for _, f := range v.Findings {
		byID[f.ID] = f
	}
	for _, f := range v.Dismissed {
		byID[f.ID] = f
	}
	sets := map[string][]rules.Finding{}
	var order []string
	for _, card := range cards {
		f, ok := byID[card.ID]
		if !ok {
			continue
		}
		set := card.Group
		if set == CardGroupNew || set == CardGroupRest {
			set = "open"
		}
		if _, seen := sets[set]; !seen {
			order = append(order, set)
		}
		sets[set] = append(sets[set], f)
	}
	var out []Problem
	for _, set := range order {
		for _, is := range groupIssues(sets[set], v.credServices) {
			p := Problem{Key: set + "/" + is.key, Severity: issueSeverity(is), Title: c.issueTitleText(is)}
			for _, f := range is.findings {
				p.Findings = append(p.Findings, f.ID)
			}
			if n := len(p.Findings); n > 1 {
				p.CountText = strconv.Itoa(n) + " " + lowerFirst(cat.Text("html.r3.col.count", nil))
			}
			out = append(out, p)
		}
	}
	return out
}

// issueSeverity is the worst level of a problem's findings.
func issueSeverity(is issue) string {
	if is.red() {
		return rules.SeverityRed
	}
	return rules.SeverityYellow
}

// issueTitleText is a problem's title as the report's first screen writes
// it, as plain text.
func (c htmlCtx) issueTitleText(is issue) string {
	return html.UnescapeString(c.issueTitle(is))
}

// SVIssue is one problem of the space package: its key, its kind, the worst
// level of its findings, how many findings it has and the report's title for
// it in every language of the package.
type SVIssue struct {
	// ID is the problem's id outside the package: "p_" and the first 16
	// hexadecimal characters of the SHA-256 of its key, stable while the key
	// is. The Workspace's accept and dismiss links carry it.
	ID       string                 `json:"id,omitempty"`
	Key      string                 `json:"key"`
	Kind     string                 `json:"kind"`
	Severity string                 `json:"severity"`
	Count    int                    `json:"count"`
	Text     map[string]SVIssueText `json:"text"`
}

// SVIssueText is a problem's text in one language: its title, in the shape
// a finding's text has.
type SVIssueText struct {
	Title string `json:"title"`
}

// svIssueKey is a problem's key as the package carries it: the report's own
// (cfg:<agent>, svc:<service>, one:<finding>), but for a project. A
// project's key in the report is the address of the person's project at the
// service, which the package has never carried, so the package carries its
// fingerprint: the first 16 hexadecimal characters of its SHA-256.
func svIssueKey(is issue) string {
	if p, ok := strings.CutPrefix(is.key, "proj:"); ok {
		sum := sha256.Sum256([]byte(p))
		return "proj:" + hex.EncodeToString(sum[:8])
	}
	return is.key
}

// svIssues are the package's problems, in the report's order, and each
// finding's problem by finding id. As in the report, only the findings the
// person has not accepted are in a problem of issues[]; an accepted
// finding still names the problem it belongs to.
func svIssues(v V2, ctxs map[string]htmlCtx) ([]SVIssue, map[string]string) {
	out := []SVIssue{}
	pending, of := issueKeys(v)
	for _, is := range pending {
		si := SVIssue{ID: IssueID(svIssueKey(is)), Key: svIssueKey(is), Kind: is.kind, Severity: issueSeverity(is), Count: len(is.findings), Text: map[string]SVIssueText{}}
		for lang, lc := range ctxs {
			si.Text[lang] = SVIssueText{Title: clipRunes(lc.issueTitleText(is), svMax200)}
		}
		out = append(out, si)
	}
	return out, of
}

// issueKeys are the problems of the findings still pending, in the report's
// order, and the problem key of every finding of the review by finding id.
// A finding the person accepted keeps its problem: the same grouping, over
// every finding, gives its key, so accepting one finding of a problem does
// not make a problem of its own. The pending findings' keys are the ones of
// the pending problems, so those do not change.
func issueKeys(v V2) ([]issue, map[string]string) {
	var pendingFs, all []rules.Finding
	for _, f := range v.Findings {
		if f.Accepted == nil {
			pendingFs = append(pendingFs, f)
		}
		all = append(all, f)
	}
	of := map[string]string{}
	pending := groupIssues(pendingFs, v.credServices)
	for _, is := range pending {
		for _, f := range is.findings {
			of[f.ID] = svIssueKey(is)
		}
	}
	for _, is := range groupIssues(all, v.credServices) {
		for _, f := range is.findings {
			if f.Accepted != nil {
				of[f.ID] = svIssueKey(is)
			}
		}
	}
	return pending, of
}

// ProblemTally is how many problems are in red and how many in amber: the
// problems of issues[] in the space package, each counted once with the
// level of its worst finding. The findings the person accepted are in no
// problem of the tally, and dismissed findings are not in the review. The
// start window, the report's header and the Workspace count with it, so
// the three give the same figures.
type ProblemTally struct {
	Red, Yellow int
}

// Tally counts the problems of review v. v needs its graph's credential
// services (LoadMapGraph, or a review just built) so that keys of one
// service are one problem, as in the package.
func Tally(v V2) ProblemTally {
	var t ProblemTally
	pending, _ := issueKeys(v)
	for _, is := range pending {
		if is.red() {
			t.Red++
		} else {
			t.Yellow++
		}
	}
	return t
}

// IssueInfo is one problem of a review, found by its id (issues[].id): the
// report's title for it, the level of its worst finding, and its findings,
// the pending ones and the accepted ones, in the review's order.
type IssueInfo struct {
	Title    string
	Severity string
	Pending  []string
	Accepted []string
}

// IssueByID is the problem of review v whose id is id. ok is false when no
// finding of the review is in that problem, so a link with any other id
// opens nothing. The title and the level are the pending problem's, as the
// package sends them; a problem with only accepted findings takes them from
// the same grouping over every finding.
func IssueByID(v V2, cat catalog.Catalog, home, id string) (IssueInfo, bool) {
	var out IssueInfo
	pending, of := issueKeys(v)
	for _, f := range v.Findings {
		if key, in := of[f.ID]; in && IssueID(key) == id {
			if f.Accepted == nil {
				out.Pending = append(out.Pending, f.ID)
			} else {
				out.Accepted = append(out.Accepted, f.ID)
			}
		}
	}
	if len(out.Pending)+len(out.Accepted) == 0 {
		return IssueInfo{}, false
	}
	c := htmlCtx{v: v, cat: cat, home: home, score: map[string]*index.AgentIndex{}, rows: credRows(v)}
	pick := func(list []issue) bool {
		for _, is := range list {
			if IssueID(svIssueKey(is)) == id {
				out.Title, out.Severity = c.issueTitleText(is), issueSeverity(is)
				return true
			}
		}
		return false
	}
	if !pick(pending) {
		pick(groupIssues(v.Findings, v.credServices))
	}
	return out, true
}

// IssueID is a problem's id from its key (issues[].key): "p_" and the first
// 16 hexadecimal characters of the key's SHA-256.
func IssueID(key string) string {
	sum := sha256.Sum256([]byte(key))
	return "p_" + hex.EncodeToString(sum[:8])
}

// ProblemIDs are the ids of review v's pending problems (issues[].id), in
// the package's order.
func ProblemIDs(v V2) []string {
	pending, _ := issueKeys(v)
	out := make([]string, 0, len(pending))
	for _, is := range pending {
		out = append(out, IssueID(svIssueKey(is)))
	}
	return out
}
