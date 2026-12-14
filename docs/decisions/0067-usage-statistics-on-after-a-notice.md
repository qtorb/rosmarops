# 0067. Usage statistics on by default, after a notice

Date: 2026-12-15

Replaces, where they differ, [ADR 0014](0014-usage-statistics-asked-once.md) (asked once), [ADR 0033](0033-enter-is-not-yes-for-usage.md) (Enter is not yes) and [ADR 0034](0034-one-question-after-the-first-review.md) (one question after the first review). What they say about what is sent, when the step comes and the window's keys still holds.

## Context

Until now RosmarOps asked whether to send usage statistics, and they were off until the person said yes. Too few people answered for the numbers to say anything. Albert decided on 14-12 to have them on by default, after a notice, in version 0.24 (decision: vigil `docs/research/2026-12-14-telemetria-por-defecto-decision.md`). The program's network invariant changes with it (BA-131): usage statistics are sent only after the notice about them was shown once, and only while the person has not turned them off, both recorded in the state.

## Decision

**An installation that never answered** (the state has no `usage`):

- Usage statistics are on, but nothing is sent until the notice has been shown once.
- The notice comes where the question came: at the first review with someone present (a double click, the Microsoft Store icon, `rosmarops run` from a terminal), after the report, in the same order as before (ADR 0034).
- **On Windows** it is the same window, with the notice's texts and two buttons:
  - «OK» closes it. Usage statistics stay on.
  - «Turn off» turns them off, as `rosmarops usage off` does.
  - Closing with the X or Esc counts as having seen the notice, so they stay on.
  - A window nobody touches for 10 minutes is closed and not counted: nothing is recorded or sent, and the notice comes back at the next review with someone present.
  - There is no thank-you any more: the window leaves out the paragraphs that have no text, and «OK» closes it at once.
- **On macOS and Linux**, or when the window cannot be shown, the notice is printed in the console. It ends with the command that turns them off (`rosmarops usage off`). There is no question.
- **Once shown**, the state records `notice_shown_at` (new, optional, in `state.v2`'s `usage`), `enabled` (true, or false after «Turn off»), a new install id and `text_version` 3 (`usage.TextVersion`). This review's summary is then sent, as with a «yes» before.

**An installation that already answered** keeps its answer, whatever the text version:

- A «no» stays off and never sees the notice.
- A «yes» stays on and keeps sending. The earlier question showed the same list before asking, so it counts as the notice. The network layer accepts it: `spacenet.UsageConsentFromState` lets a send through only when `enabled` is true and either `notice_shown_at` is recorded or the answer was to the question (text 1 or 2).

**`rosmarops usage on`** prints the notice and records it as shown; **`rosmarops usage off`** keeps when it was shown. `rosmarops usage` and the report's line say:
- «on, nothing sent until the notice», for a state with no answer yet (`usage.state.pending`, new);
- otherwise «on», «off» or «this build never sends», as before.

The report has no line when the notice is about to be shown in that same review.

**Test computers.** The journeys and the realistic end-to-end run run published versions, whose notice would turn usage statistics on. Both set `ROSMAROPS_USAGE_NOTICE_OFF=1`, which makes the notice count as «Turn off», so their test computers stay off and their end checks are unchanged. The switch can only turn usage statistics off. A trust test checks that both set it.

**What does not change:**
- what is sent (`usage.v1`);
- that only a published version shows the notice or sends (ADR 0032);
- the team's channel `internal` (ADR 0024);
- that `session-check`, `statusline`, the Claude Code plugin and a scheduled review never show the notice and, without it, never send;
- that no test sends anything.

**The texts** are new, in English; the Spanish is Albert's:
- the notice's title (`usage.notice.title`), what is sent (`usage.notice.body`), and what is never sent with how to turn it off (`usage.notice.never`);
- the button «Turn off» (`usage.notice.turn_off`; «OK» is the existing `usage.window.ok`);
- the pending line (`usage.state.pending`).

The notice does not call the summary anonymous: it carries a random install id, so it says what it never includes instead.

The earlier question's texts stay in the catalog: the previous version in the update journeys still asks it.

## Consequences

- A new installation sends its first summary at its first review with someone present, right after the notice.
- People who said no are not asked again; people who said yes are not shown the notice.
- A scheduled review on an installation that never had a review with someone present sends nothing.
- The public texts that say RosmarOps sends nothing unless asked change on the release day (GTM-294): the website, the README, the privacy policy and the Store listing.
