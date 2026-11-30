# 0046. Not checked on Linux, and clean installs measured on macOS and Linux

Date: 2026-11-30

## Context

Reading BV-321 (vigil `docs/research/2026-11-30-bv-321-macos-linux.md`) found two gaps:
- **No path checked against a real install.** No macOS or Linux path RosmarOps looks for had been checked against a real install.
- **Linux skipped checks without saying so.** It skipped four checks and the report never mentioned them:
  - scheduled tasks other than the weekly review;
  - antivirus exclusions;
  - shell startup files;
  - the Python cross-check.

  On macOS the report already lists what it does not check, under «Not checked on macOS yet». On Linux, `notChecked` returned nothing.

## Decision

Signed by Albert on 30-11 at 15:11 (macOS and Linux plan, step 1, block 279). The texts are from block 284; he signs them when it passes.

1. **Clean installs on macOS and Linux.**
   - `measure-clean-installs.yml` has a `measure-unix` job. It installs the five agents with an npm package for darwin and linux (Claude Code, Codex, Gemini CLI, OpenCode and Kilo Code) on macos-latest and ubuntu-24.04, each on its own clean runner, with no login and no launch.
   - It records the names of what each install adds.
   - The lists and their comparison with the paths RosmarOps looks for are in `docs/research/bv-323/`.
   - No path changes: none disagrees with a real install.
2. **The Linux report lists what Linux does not check yet**, in the same place as macOS's list (the analysis window, the Markdown, and the text for your AI), with these items:
   - **Title:** «Not checked on Linux yet» (`html.na.linux.title`).
   - **Intro:** «RosmarOps for Linux does not check these yet. They are not reported as clean.» (`html.na.linux.intro`).
   - **Items:**
     - «Scheduled tasks other than the weekly review (cron, systemd timers)» (`html.na.linux.scheduledtasks`);
     - «Antivirus exclusions» (`html.na.avexclusions`, the macOS key);
     - «Shell startup files (zsh, bash)» (`html.na.shellprofile`, the macOS key);
     - «Python packages on this computer, against the threat data» (`html.na.linux.python_cross`).
   - The four Linux keys also have a Spanish text. The two keys shared with macOS have none, so Spanish shows them in English, as on macOS.
   - The list on Linux holds only these four codes. The weekly review (the systemd timer) and the display language are checked on Linux, so they never show there.
   - `rosmarops run` now adds `scheduledtasks` on Linux. Before, it added nothing for scheduled tasks there.

## Consequences

- **No score change:** nothing changes in a score, a finding or a schema. The list is not a finding.
- **The macOS list** and its texts do not change.
- **The R2 fixture is still not created.** `internal/report/testdata/r2`, which the workflow names as the fixture its lists feed, still does not exist; creating it is outside this decision.
