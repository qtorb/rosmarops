# 0067. Usage statistics on by default, after a notice

Date: 2026-12-15

Replaces, where they differ, [ADR 0014](0014-usage-statistics-asked-once.md) (asked once), [ADR 0033](0033-enter-is-not-yes-for-usage.md) (Enter is not yes) and [ADR 0034](0034-one-question-after-the-first-review.md) (one question after the first review). What they say about what is sent, when the step comes, the window's keys and that Enter alone is never an answer still holds.

## Context

Until now RosmarOps asked whether to send usage statistics, and they were off until the person said yes. Too few people answered for the numbers to say anything. Albert decided on 14-12 to have them on by default, after a notice, in version 0.24 (decision: vigil `docs/research/2026-12-14-telemetria-por-defecto-decision.md`). The program's network invariant changes with it (BA-131).

Of two designs, Albert signed the one where only «OK» sends (design B, 14-12): showing the notice is not enough.

## Decision

**An installation that never answered** (the state has no `usage`):

- Usage statistics are on by default: the notice says so and offers «OK» and «Turn off». Nothing is sent until the person chooses «OK».
- The notice comes where the question came: at the end of each review with someone present (a double click, the Microsoft Store icon, `rosmarops run` from a terminal), after the report, in the same order as before (ADR 0034), until the person chooses.
- **On Windows** it is the same window, with the notice's texts and two buttons:
  - «OK» records usage statistics on and closes the window. This review's summary is then sent.
  - «Turn off» records them off, as `rosmarops usage off` does. The notice does not come back.
  - Closing with the X or Esc, or leaving the window untouched for 10 minutes, is no answer: nothing is recorded or sent, and the notice comes back at the next review with someone present.
  - There is no thank-you any more: the window leaves out the paragraphs that have no text, and «OK» closes it at once.
- **On macOS and Linux**, or when the window cannot be shown, the notice is printed in the console, followed by a prompt: `ok` (any case) is «OK», `off` is «Turn off». Enter alone, or the input ending, is no answer, as in the window (ADR 0033: Enter is never yes). Anything else asks once more, then counts as no answer.
- **Only an answer is recorded**: `enabled` (true after «OK», false after «Turn off»), `decided_at`, a new install id and `text_version` 3 (`usage.TextVersion`). The state's format does not change.

**An installation that already answered** keeps its answer, whatever the text version: a «no» stays off and never sees the notice; a «yes» stays on and keeps sending.

The network layer is unchanged: `spacenet.UsageConsentFromState` lets a send through only when the state records `enabled` true, which only «OK», `rosmarops usage on` or an earlier «yes» write.

**`rosmarops usage on`** prints the notice and records them on; **`rosmarops usage off`** records them off. `rosmarops usage` and the report's line say:
- «on by default, but nothing is sent until you choose OK», for a state with no answer yet (`usage.state.pending`, new);
- otherwise «on», «off» or «this build never sends», as before.

The report has no line when the notice is about to be shown in that same review.

**Test computers.** Nothing changes for them: they never choose «OK». The journeys answer the console prompt `off` (and the earlier question no, for the previous version); on Windows the window answers itself as closed. Their end checks (usage statistics off, no package built) stay as they are.

**What does not change:**
- what is sent (`usage.v1`);
- that only a published version shows the notice or sends (ADR 0032);
- the team's channel `internal` (ADR 0024);
- that `session-check`, `statusline`, the Claude Code plugin and a scheduled review never show the notice and, without an answer, never send;
- that no test sends anything.

**The texts** are new, in English; the Spanish is Albert's:
- the notice's title (`usage.notice.title`), what is sent (`usage.notice.body`), and what is never sent with how to turn it off (`usage.notice.never`);
- the button «Turn off» (`usage.notice.turn_off`; «OK» is the existing `usage.window.ok`);
- the console prompt (`usage.notice.prompt`);
- the pending line (`usage.state.pending`).

The notice does not call the summary anonymous: it carries a random install id, so it says what it never includes instead.

The earlier question's texts stay in the catalog: the previous version in the update journeys still asks it.

## Consequences

- A new installation sends its first summary at the first review where the person chooses «OK».
- People who close the notice see it again at each review with someone present, until they choose.
- People who said no are not asked again; people who said yes are not shown the notice.
- A scheduled review on an installation with no answer sends nothing.
- The public texts that say RosmarOps sends nothing unless asked change on the release day (GTM-294): the website, the README, the privacy policy and the Store listing.
