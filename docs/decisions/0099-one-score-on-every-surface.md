# 0099. One score on every surface

Date: 2026-12-31

Extends [0078](0078-one-rise-for-one-fix.md) (one rise for one fix) and [0094](0094-start-window.md) (the start window).

## Context

The computer's score, `index.machine`, exists only when every agent present is evaluated, and it is the lowest of them ([ADR 0010](0010-posture-score.md)). An agent present is not evaluated when RosmarOps has no knowledge base for its product yet. ADR 0078 already says what is shown then: the score of the lowest-scored evaluated agent, the score the report's first screen shows.

Four surfaces applied that exception, each in its own code: the report's first screen, statusline, the space view's «today» figures and the space itself. The start window read only `index.machine`. On one Windows computer two agents present had no knowledge base and ten were evaluated. The report showed «7 /100», and the start window showed «No score: none of the agents found can be evaluated yet».

Albert signed the change below on 31 December 2026.

## Decision

- **One function.** `report.ShownScore` is the computer's score as every surface shows it. It returns `index.machine` when the computer has a score. When it has none and at least one agent is evaluated, it returns the lowest-scored evaluated agent's score, class and factory score, the lowest by score, ties by name. With no evaluated agent it returns `index.machine` as it is, with its reason.
- **The surfaces that use it.** These are the report's first screen (`sheetScore`), statusline, the space view's «today» figures (`TodayFigures`) and the start window.
- **The start window** shows the same score as the report. It shows «No score: {reason}» only when no agent is evaluated.
- **No text is new or changed.**
- **Unchanged.** `index.machine` in `report.v2.json` still follows ADR 0010. The usage statistics (usage.v1) still send `index.machine`, as their signed list says.

## Consequences

- The start window and the report agree on every computer.
- A surface added later takes the score from `ShownScore` and does not compute its own.
- `TestShownScore` compares `ShownScore` with the first screen's score as it was computed before, in the cases that existed. `TestStartWindowScoreIsTheReportScore` covers the window: the lowest evaluated agent when one agent is not evaluated, and «No score» when no agent is evaluated.
