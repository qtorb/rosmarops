package memory

import "testing"

// A run where some sources failed is still the next comparison's base: the
// rules or knowledge of the old base no longer make every later run
// not comparable. What the failed sources would have shown is not checked:
// a finding of an agent whose source failed, of a repository holding one, or
// any finding when a failed source belongs to neither, is neither resolved
// nor no longer observed; the rest compares as usual.

func TestFailedSourceAdvancesTheBase(t *testing.T) {
	old := run("2026-11-12")
	old.RulesVersion = "4"
	base, _, _ := Update(File{}, old, []Finding{fnd("f_a")}, salt)

	// New rules, and one of Claude Code's sources failed: this run is
	// not comparable (the rules changed) but it becomes the base.
	r := run("2026-12-27")
	r.NotCheckedAgents = []string{"agent_client_x"}
	m, _, root := Update(base, r, []Finding{fnd("f_a")}, salt)
	if root.Reason != ReasonRulesChanged || m.LastChecked == nil || m.LastChecked.Date != "2026-12-27" || m.LastChecked.RulesVersion != "1" {
		t.Fatalf("the base did not advance: %+v %+v", root, m.LastChecked)
	}
	// The next run, same rules, same failure: comparable again.
	_, v, root := Update(m, r, []Finding{fnd("f_a")}, salt)
	if root.Reason != "" || v["f_a"].Verdict != VerdictStillObserved {
		t.Errorf("next run: %+v %+v", root, v)
	}
}

func TestFindingOfAFailedSourceIsNotFixed(t *testing.T) {
	other := fnd("f_other")
	other.Agent = "agent_client_y"
	first := run("2026-12-20")
	first.Present = []string{"agent_client_x", "agent_client_y"}
	base, _, _ := Update(File{}, first, []Finding{fnd("f_x"), other}, salt)

	// Both findings are gone; only agent x's source failed.
	r := run("2026-12-27")
	r.Present = []string{"agent_client_x", "agent_client_y"}
	r.NotCheckedAgents = []string{"agent_client_x"}
	m, _, root := Update(base, r, nil, salt)
	if root.Counts[VerdictNotChecked] != 1 || len(root.Resolved) != 1 || root.Resolved[0].Mid != ref(salt, "f_other") ||
		len(root.NoLongerObserved) != 0 || m.LastChecked.Date != "2026-12-27" {
		t.Fatalf("agent x not checked, agent y resolved: %+v %+v", root, m.LastChecked)
	}
	for _, e := range m.Entries {
		if e.Mid == ref(salt, "f_x") && (!e.Open || e.LastVerdict != VerdictNotChecked) {
			t.Errorf("f_x: %+v, want open and not checked", e)
		}
	}

	// A repository holding a failed source is left out of repos_complete:
	// its finding is not checked, the other repository's is resolved.
	rb, _, _ := Update(File{}, completeRun("2026-12-20", repoA, repoB),
		[]Finding{repoFnd("f_a", repoA), repoFnd("f_b", repoB)}, salt)
	_, _, root = Update(rb, completeRun("2026-12-27", repoA), nil, salt)
	if root.Counts[VerdictNotChecked] != 1 || len(root.Resolved) != 1 {
		t.Errorf("repository with a failed source: %+v", root)
	}

	// A failed source RosmarOps cannot place: nothing gone is fixed.
	r = run("2026-12-27")
	r.Present = []string{"agent_client_x", "agent_client_y"}
	r.NotCheckedAll = true
	m, _, root = Update(base, r, nil, salt)
	if root.Counts[VerdictNotChecked] != 2 || len(root.Resolved) != 0 || len(root.NoLongerObserved) != 0 || m.LastChecked.Date != "2026-12-27" {
		t.Errorf("unplaced failure: %+v %+v", root, m.LastChecked)
	}
	// Nor is an entry whose place is not known (it would be no longer
	// observed otherwise).
	legacy := base
	legacy.Entries = append([]Entry{}, base.Entries...)
	for i := range legacy.Entries {
		legacy.Entries[i].Repos = nil
	}
	_, _, root = Update(legacy, r, nil, salt)
	if root.Counts[VerdictNotChecked] != 2 || root.Counts[VerdictNoLongerObserved] != 0 {
		t.Errorf("entries without a place: %+v", root)
	}
}

func TestEveryFailedSourceKeepsTheBase(t *testing.T) {
	base, _, _ := Update(File{}, run("2026-12-20"), []Finding{fnd("f_a")}, salt)
	// Nothing read: the run is not complete, as before.
	r := run("2026-12-27")
	r.Complete = false
	r.NotCheckedAll = true
	m, _, root := Update(base, r, nil, salt)
	if m.LastChecked.Date != "2026-12-20" || root.Counts[VerdictNotChecked] != 1 || len(root.Resolved) != 0 {
		t.Errorf("every source failed: %+v %+v", root, m.LastChecked)
	}
}
