package report

import (
	"os"

	"github.com/qtorb/rosmarops/internal/guard"
	"github.com/qtorb/rosmarops/internal/rules"
)

// guardPlans reports whether «Fix it» makes finding f go away on this
// computer: a fix recipe that applies to the agent's own settings file in
// this home folder, not yet made, that removes the finding (guard.OfferFor),
// the same test «Fix it», `rosmarops fix` and the report use. A change that
// only lowers the exposure, or one already in the file, is not a fix. It
// only reads.
func guardPlans(f rules.Finding, home string) bool {
	if home == "" {
		return false
	}
	o, err := guard.OfferFor(f, home, os.Getenv)
	return err == nil && o.Kind == guard.OfferFix
}

// guardFixedResolved are the findings that went away since the last check
// after the person fixed them with RosmarOps: the fix log
// (~/.rosmarops/guard/log.jsonl, only read) has that finding's fix in the
// file its recipe writes, with no Undo after it. A fix that was undone does
// not count. Only whether the fix is there is read, never the value the log
// keeps. Findings about the computer itself have no recipe and never count.
func guardFixedResolved(v V2, home string) []rules.Finding {
	if home == "" {
		return nil
	}
	var out []rules.Finding
	for _, r := range v.resolved {
		f := r.Finding
		if f == nil || rules.IsMachineFinding(*f) {
			continue
		}
		plan, err := guard.PlanFor(*f, home, os.Getenv)
		if err != nil || !guard.HasFix(home, f.ID, plan.Path) {
			continue
		}
		out = append(out, *f)
	}
	return out
}
