package report

import (
	"strings"

	"github.com/qtorb/rosmarops/internal/knowledge"
	"github.com/qtorb/rosmarops/internal/rules"
)

// A finding that rests on what others published says where it comes from,
// on a line of its own after its step: only maker_component_present, whose
// list of versions comes from a public analysis and from RosmarOps's reading
// of the maker's installers. Only the HTML report shows it, with its
// «What it means» line.

// sourceText is the finding's sources line, "" when it has none.
func (c htmlCtx) sourceText(f rules.Finding) string {
	if !IsMakerComponentRule(f.Rule) {
		return ""
	}
	base, err := knowledge.ClaudeDesktop()
	if err != nil {
		return ""
	}
	for _, mc := range base.MakerComponents {
		if mc.ID != f.Params.Service {
			continue
		}
		// The sentence has two {date}s: the day the analysis was read
		// (verified), then the day the installers were read. One parameter
		// map would give both the same value, so each is filled in turn.
		t := c.cat.Text(sourceKey(f.Rule), nil)
		t = strings.Replace(t, "{date}", knowledgeDate(c.cat, mc.Verified), 1)
		t = strings.Replace(t, "{date}", knowledgeDate(c.cat, mc.InstallersRead), 1)
		// {reply_date} is the day of the maker's public reply, written as
		// the other two.
		return strings.Replace(t, "{reply_date}", knowledgeDate(c.cat, mc.MakerReply), 1)
	}
	return ""
}

// sourceKey is a rule's sources line.
func sourceKey(rule string) string { return "html.source." + rule }

// SourceKeys are the catalog codes of the sources lines.
var SourceKeys = []string{sourceKey(rules.RuleMakerComponentPresent)}
