# 0096. A failed source no longer freezes the comparison base

Date: 2026-12-30

Builds on [ADR 0025](0025-fixed-only-where-checked.md) (fixed only where the place was checked in full).

## Context

The findings memory compares each review with its base, `last_checked`. Until now `last_checked` moved only after a review whose graph was built and whose sources were all read. On one Windows computer a single source failed in every review: a repository's `.agents/skills` folder, because Hermes Agent's `config.yaml` has no `skills.trusted_project_dirs`. So the base stayed on a review from 12 November, made with rules version 4. Every review since then was compared with it, came out `rules_changed`, and nothing was ever counted as fixed. The space's «since the last check» was cut in every review.

Albert signed the change below on 30 December 2026.

## Decision

- **The base moves with failed sources.** A review becomes the next comparison's base when its graph was built and at least one source was read, even if others failed. When every source failed, the base stays where it was, as before.
- **What a failed source would have shown is not checked.** A finding that was open and is not in this review is `not_checked`, and stays open, when it depends on a source this review failed to read. It is never `resolved` or `no_longer_observed`. Each failed source is placed like this:
  - **in a repository** (the innermost root that holds it): that repository is not in this review's `repos_complete`, so its findings are not checked, as for a repository that timed out;
  - **otherwise, inside an agent's configuration folder** (the agent node's `config_path`): that agent's findings are not checked;
  - **otherwise:** RosmarOps cannot tell what it hides, so every finding that is gone is not checked.

  Everything else is compared as usual.
- **Hermes Agent's trusted project folders.** Hermes reads `skills.trusted_project_dirs` as a list. A string is one entry. Anything else, including the key being absent or empty, means no entry (`agent/skill_utils.py:425-431` and `663-672` at Hermes commit `7328fe24`). Its factory value is an empty list (`hermes_cli/config_defaults.py:1366-1368`). New default keys are not written into an existing `config.yaml` (`hermes_cli/config.py:1219`), so the key is usually absent. An absent or empty setting therefore now means «Hermes trusts no project, and loads no project skill». It is no longer a failed source. A `config.yaml` that cannot be read or parsed is still a failed source.
- **No schema change.** `not_checked` is already a verdict of the memory, of `report.v2` and of the space package. `findings-memory`, `report.v2` and `space-view.v1` are unchanged.

## Consequences

- On that computer, the first review with this version still comes out `rules_changed`, because its base is from 12 November. It becomes the new base, and the reviews after it compare again.
- A source that fails in every review now holds back only what it could hide. A source RosmarOps cannot place holds back every finding that is gone, but no longer the base.
- The score's comparison (`index-history.json`) is unchanged: it already compares with the previous review, whatever its coverage.
