# 0103. ARTEX, an agent recognised by its clone

Date: 2027-01-01

Extends [0092](0092-strix-and-shannon.md) (Strix and Shannon, two penetration-testing agents).

## Context

ARTEX (`Autumn-27/ARTEX`, Apache-2.0) is an AI agent that runs penetration tests from Docker: a panel with a web console, a PostgreSQL database, and one worker container per task. The original repository is no longer public. It was read in the fork `BaaRai/ARTEX` at commit `9ec6a655f6d9b90887e429a800475e20e8e02730` (31 December 2026), and its agent engine in `Autumn-27/norma` at `96a7088`. Nothing was cloned, installed or run (vigil `docs/research/2026-12-31-lectura-CTO-121.md`, `2027-01-01-lectura-BV-451-artex.md` and `2027-01-01-lectura-CTO-123-artex.md`). Albert signed the scope on 31 December 2026 and the decisions below on 1 January 2027.

Unlike every other agent RosmarOps scores, ARTEX keeps nothing in the home folder. Its settings are the `.env` of the repository it was cloned into, and the rest (its tasks, their targets, the model profiles, whether a task accepts its own approval requests) lives in its database.

## Decision

1. **Recognised by its clone.** A repository of the review is a clone of ARTEX when the `module` line of the `go.mod` at its root is exactly `github.com/Autumn-27/artex`; a fork keeps that line. RosmarOps reads that one file, bounded, and never follows a symbolic link. Each clone is one agent, whose configuration folder is the clone's root. An install that only uses Docker, with no cloned repository, is not seen.

2. **What is read of the clone's `.env`**, by `credfiles.EnvSettings`, which returns the names of the keys that have a value and the values of the variables it is asked for, and nothing else:
   - which of `ANTHROPIC_API_KEY`, `OPENAI_API_KEY`, `ARTEX_LLM_API_KEY`, `POSTGRES_PASSWORD`, `ARTEX_SECRET_KEY` and `ARTEX_RUNNER_TOKEN` have a value. The value is never kept;
   - `ARTEX_SANDBOX`, read as ARTEX reads it: lower-cased and trimmed, empty or absent is `required`, `off` is off, and any other value is one ARTEX refuses to start with (`sandbox/types.go:451-462`), which RosmarOps treats as `required`;
   - `ARTEX_UNTRUSTED_BOUNDARY`: `0`, `false`, `off` and `no` turn off the mark ARTEX puts around tool output; anything else leaves it on (`agent/untrusted_boundary.go:18-23`);
   - `ARTEX_BIND_ADDR`: only its class, which is this computer (loopback), every interface, or another address. The address is dropped in the reader and is in no scan, graph, report or state;
   - `ARTEX_WORKER_EXTRA_BINDS` and `ARTEX_WORKER_EXTRA_BIND_ROOTS`: only whether either has a value, never which folders.

   The credential files collector keeps reading that `.env` like any repository's, so a key whose value has a known shape is also found there by its value. RosmarOps never opens the clone's `keys/`, `data/` or `skills/` folders, its `config.json` or its compose file as part of reading ARTEX.

3. **Capabilities, from `artex.json`.**

   | Setting | Capability | Approval | Scope | Basis |
   |---|---|---|---|---|
   | always | `permission_mode` | `allow` | `bypass_permissions` | product default (`agent/worker.go:957`) |
   | `ARTEX_UNTRUSTED_BOUNDARY` off | `permission_mode` | `allow` | `bypass_permissions_untrusted_boundary_off` | configured |
   | sandbox required | `execute_shell` | `allow` | `sandbox` | product default (`sandbox/types.go:451-462`) |
   | sandbox required | `network` | `allow` | `approved_scope` | product default (`CHANGELOG.md:492`) |
   | sandbox required, extra folders set | `read_files` | `unknown` | `extra_folders` | configured |
   | `ARTEX_SANDBOX` off | `execute_shell` | `allow` | `no_sandbox` | configured |
   | `ARTEX_SANDBOX` off | `read_files`, `write_files` | `allow` | `workspace` (the clone) | configured |
   | `ARTEX_SANDBOX` off | `network` | `allow` | `any_destination` | configured |

   A configured capability's rule is the variable and how ARTEX reads it (`ARTEX_SANDBOX: off`), never an address or a folder. The graph schema does not change.

4. **What the report says.**
   - **As it comes** (sandbox required, no extra folders): nobody decides what it runs and sends, because every agent of ARTEX runs in `bypassPermissions`. But a task runs in a worker container that sees only its own task folder: it reads and writes no file of the computer, its commands stay in the sandbox, and it sends only within the scope the operator approved. No credential is within its reach and it has no finding.
   - **With `ARTEX_SANDBOX` off**: its commands run where its clone is, so it reads and writes its clone and reaches any destination. The keys in its own `.env` are within its reach, with the findings every agent gets for that (`cred_read_and_send`), and so are the other agents' files in the clone (`foreign_agent_instructions_writable`). Its knowledge base lists no `session_files`: ARTEX's own keys count against ARTEX here, because a task of it attacks targets with them within reach. Its own `.env` is not counted as written, since the panel container does not mount it. Where the commands run depends on how ARTEX was started, which is not visible at rest, so the row shows the less controlled case, the computer.
   - **With extra folders set**: what a task reads is «not evaluated», never clean, because RosmarOps does not know the folders. No credential is said to be reached.
   - **With the console beyond this computer** (`ARTEX_BIND_ADDR` not loopback): an `inbound_channel` of platform `api_server` that wakes the agent, whose path is `<.env>#/ARTEX_BIND_ADDR`. The existing `acts_without_you` rule applies. As for every agent something can wake, the existing rule also counts the credentials in its configuration folder as loaded by its environment.
   - Who receives what it reads is «not readable»: the model profiles are in its database.

5. **Score and class.** No new rule, no change of `index.Version`. On the reference computer:

   | Scenario | Score | Class |
   |---|---|---|
   | As it comes (sandbox required, boundary on, console on this computer, no extra folders) | 100 | B |
   | Extra folders set | 100 | B |
   | Console beyond this computer, boundary off | 74 | B |
   | `ARTEX_SANDBOX` off and console on every interface | 71 | D |

   The factory score, 100, and class B are pinned in `r2Cases` and `TestBV235R2ClassesUnchanged`. The factory pass (`pipeline.FactoryArtex`) puts the four settings back and keeps the keys. ARTEX sends nothing to its maker, so it has no `maker_sends` entry.

6. **One credential per key.** Each key of the `.env` with a value is a credential node identified by its path (`<.env>#/<KEY>`, `identified_by: path`), except a key the credential files collector already made a credential of by its value in that same file: `graph.FromArtex` takes the collector's scan and skips those names.

## Not checked, and said so

The report's assumptions text for ARTEX (`html.assume.artex`, signed) says what is not checked: what lives in ARTEX's PostgreSQL database, an install that only uses Docker without a cloned repository, and variables set only in a terminal. Also not modelled, and never shown as clean: the program run alone outside Docker with the sandbox off, its proxy on port 8788, its goals agent, and the browser extension «ARTEX Traffic Capture».

## Consequences

- `ARTEX_UNTRUSTED_BOUNDARY` off is recorded in the graph as the permission mode's rule. It changes no row and no score: there is no rule for it.
- Extra folders do not lower the score, since no rule reads a capability whose approval is unknown. The row says «not evaluated».
- Another agent that writes the clone's `.env` gets `foreign_agent_config_writable` against ARTEX, as for any agent's settings file.
- `rules.loopbackHost` moved to `platform.LoopbackHost`, so the reader and the rules share one definition of «this computer».
