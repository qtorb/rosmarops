# 0078. One rise for one fix, and no «0-minute limit»

Date: 2026-12-21

Extended by [0099](0099-one-score-on-every-surface.md): one function, `report.ShownScore`, gives that score to every surface, the start window included.

## Context

The owner signed the program's part of the UX review of the space (UXR-7) on 21 December 2026.

Two of its findings come from what the program puts in the space package:

- **One fix, three rises.** `top_action` carried the score of the agent today's action belongs to: «Cline, from 9 to 10». The space shows the computer's score, which is the lowest of its agents' (7 in the review), so one card read «from 7 to 10». The action card's line (`report.step2.lines`) also said «Cline's score rises from 9 to 10».
- **«0-minute limit».** A report built without a known time limit said «48 projects checked · 0-minute limit». A report read back from disk has no limit, and neither does a test report.

## Decision

- **The rise is the computer's.** `top_action.score_from` and `score_to` are now the computer's score now and once today's action is applied.
  - The computer's score is `index.machine`, the lowest of its agents'.
  - After the action, each agent the action touches takes its projection and the others keep their score. The computer takes the lowest again.
  - When the computer has no score because an agent was not evaluated, the figures are those of the lowest-scored evaluated agent. That is the score the report's first screen shows then.
  - `score_to` equals `score_from` when the action does not move that score.
- **One line in the action card.** `step2.lines` carries the same rise with the computer's figures (`html.today.projection`, «your score»), and only when the score rises. It never names an agent's own rise.
- **No «0-minute limit».** When no limit is known, the projects line is «{projects} projects checked» (`html.meta.projects.nolimit.*`), without the limit. Both texts were signed by the owner on 21 December 2026, in English and Spanish: «1 project checked» / «1 proyecto revisado» and «{projects} projects checked» / «{projects} proyectos revisados».

The schema does not change: `top_action` keeps its three fields.

## Consequences

- The space, the card and the report agree on one figure for one fix.
- `TodayFigures` is the one function that computes it. `TestTodayFiguresAreTheComputers` checks the case from the review, where the computer stays at 7. `TestFullMachinePipeline` checks `top_action` against the index itself.
- In the space, a `top_action` with `score_to` equal to `score_from` means the fix does not move the computer's score, and the space draws no rise.
- `report.step1.counts` is unchanged and gets no new text. It counts the report's rows: the findings of one key and one rule across several agents are one row. So it is not the number of findings. The space leaves that line out where it draws the map.
