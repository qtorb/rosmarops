# 0090. A fixed change in the space package says which finding was fixed

Date: 2026-12-28

## Context

The space package (`space-view.v1`) has a `changes` list against the previous run. A `new` change carries the new finding's `finding_id`. A `fixed` change carried `finding_id: null`, so the space could say that something was fixed but not which finding it was, and its history could not tell «Fixed» apart from «No longer shown».

The program already knows it. The HTML report's «Since the last check» pairs each finding the memory counts as fixed with the previous run's `report.v2.json` (`resolvedItems` in `internal/report/resolved.go`) to show its title.

## Decision

- Each `fixed` change carries the `finding_id` of the fixed finding, as the previous report had it. That is the id the previous package carried for that finding. It comes from the same pairing as «Since the last check» (`svChanges` in `internal/report/spaceview.go`).
- It stays `null` when that pairing has no finding:
  - there is no readable previous report;
  - the previous report does not list the finding. This happens when the finding stayed open through a run that could not read everything, which counts it as not checked rather than fixed, and so is left out of that run's report.
- The change's text (`space.change_fixed`) does not change. The reason a finding is not comparable is not added.
- `schema_version` stays `space-view.v1`: `finding_id` was already a string or `null` in every change.

## Consequences

- The id travels only inside the encrypted package the person already sends to their own space. `report.v2.json`, the usage statistics and the problem reports do not get it.
- A space written for `null` there keeps working: the field's type does not change.
