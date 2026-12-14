# 0067. Usage statistics: a clearer question, the same consent

Date: 2026-12-15

Amends [ADR 0014](0014-usage-statistics-asked-once.md) (asked once): a new wording of the question no longer asks again someone who already answered. Everything else in ADRs 0014, 0032, 0033 and 0034 still holds.

## Context

Too few people answer the usage statistics question for the numbers to say anything. On 14-12 Albert first decided to have them on by default after a notice, in 0.24. Before release that was checked against the law (vigil `docs/research/2026-12-14-estadisticas-consentimiento-triangulacion.md`, three independent readings and the advisor's), and all four agree:

- usage statistics need the person's consent before anything is sent: art. 5.3 of the ePrivacy Directive and art. 22.2 of the Spanish LSSI, confirmed by the EDPB Guidelines 2/2023; they are not strictly necessary for the program to work;
- on by default after a notice is not consent: silence is not consent (recital 32 of the GDPR);
- asking is valid if both answers weigh the same, nothing is sent before the answer, closing the question counts as no answer, withdrawing is as easy as agreeing, the answer is recorded as proof, and the block sits on the send path itself.

So usage statistics stay off until the person says yes. What changes is the question, so that more people understand it and answer.

## Decision

**The question** («Help us improve RosmarOps», text 3, `usage.TextVersion`) is for installations that never answered. Its texts are literal from the signed source:
- title `usage.question.title`, body `usage.question.body` (what is sent, what never is, that it is kept 400 days on servers in the EU, and the privacy policy's address);
- two answers, `usage.question.allow` («Allow statistics») and `usage.question.deny` («Don't send statistics»).

The body never calls the statistics anonymous: they carry a random installation id, which is a pseudonym.

**On Windows**, the window shows the title and the body (the earlier text's other paragraphs are left out and take no room). The two buttons have the same size (the wider of the two), the same style (white, a 1 px border, ink text), the same font and the same cursor, and neither has the focus when the window opens, so Enter and the space bar do nothing. «Allow statistics» shows the existing thank-you; «Don't send statistics» closes the window.

**On macOS and Linux**, or when the window cannot be shown, the console prints the title, the body and how to turn them off, then asks with the existing prompt (`y` or `s` is yes, `n` is no, Enter alone is no answer; ADR 0033).

**No answer** (the X, Esc, the window left for 10 minutes, Enter alone in the console) records nothing and sends nothing; the question comes back at the next review with someone present, as before.

**An answer already given** (text 1 or 2, yes or no) stands: it is not asked again.

**The proof of consent** is the state's `usage`: the answer (`enabled`), the date (`decided_at`) and the version of the text (`text_version`). `rosmarops usage off` keeps them, with the answer turned to no.

**The block on the send path.** `spacenet.SendUsage`, the only function that sends usage statistics, reads the state again before it opens a connection, whoever calls it, and refuses without a «yes» there with its date and text version (`spacenet.UsageAllowed`). A test calls it directly without a «yes» and checks that no connection is made.

**Withdrawing** is `rosmarops usage off`, as before; the report's usage line says how.

**What does not change:** what is sent (`usage.v1`); that only a published version asks or sends (ADR 0032); the team's channel `internal` (ADR 0024); that `session-check`, `statusline`, the Claude Code plugin and a scheduled review never ask and, until the person answers, never send; that no test sends anything; the public promises that nothing leaves the computer without the person's permission.

**The texts** are new in English; the Spanish is Albert's.

## Consequences

- People who never answered see a shorter question with two equal answers.
- People who answered keep their answer; no one is asked again because of the new wording.
- On 14-01 Albert reviews how many people say yes and how to raise it; turning them on by default is not planned.
