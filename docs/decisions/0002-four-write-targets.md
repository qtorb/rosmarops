# 0002. Only five write targets

Date: 2026-05-21
Amended: 2026-10-30
Amended: 2026-11-14
Amended: 2026-11-18 (company mode)
Amended: 2026-11-19 (the default reports folder on Linux)
Amended: 2026-12-14 (the data folder of the home part)
Amended: 2026-12-16 (the Guard folder and the settings file a fix names, [ADR 0070](0070-fix-with-one-click.md))

## Context

RosmarOps runs with the person's own account and can read much of their home folder. If it could write anywhere, a bug or a hostile input could change agent settings, repositories or keys. The first rule allowed two targets: the state and the reports folder. On 2026-10-30 the kit key file was added for the connected space. On 2026-11-14 the configuration file was named explicitly, with limits on when it is written. On 2026-12-13 the owner signed the local network scan, which keeps what it finds in a folder of its own: `~/.rosmarops/home/`.

## Decision

RosmarOps writes only to:

1. `~/.rosmarops/state.json`.
2. The kit key file: `~/.rosmarops/kit.dpapi` on Windows (protected with DPAPI for the current user), or `~/.rosmarops/kit.key` on macOS and Linux (mode 0600 in a 0700 folder).
3. `~/.rosmarops/config.json`: created once at install if it does not exist, and rewritten only when the person changes which findings are dismissed or accepted. If the configuration in use is another file, `rosmarops findings` writes nothing and says so.
4. The configured reports directory (default `~/.rosmarops/reports/`; `~/RosmarOps/` on Linux), including its `data` subfolder. On Linux the default moved on 2026-11-19 because a browser installed as a snap cannot read a hidden folder; see [ADR 0019](0019-linux-reports-findings-hint-problem-fields.md).
5. The data folder of the home part: `~/.rosmarops/home/`. Today it holds only what the local network scan writes: the inventory, the names the person gives, and the confirmed networks.

No other file create, write, open-for-write or mkdir call is allowed. RosmarOps never writes, creates or changes the permissions of the company configuration, the administrator fingerprint list, or their folders (see [ADR 0018](0018-company-mode.md)); the company summary is written inside the reports folder. RosmarOps never creates scheduled tasks: the report gives the command, and the person runs it.

## Consequences

- RosmarOps never changes the person's files, settings, repositories, keys or agents. It reads; the report says what to change.
- `tests/trust/no_writes_out_of_scope_test.go` runs the program in a sandbox and fails on any write outside `~/.rosmarops/` and the reports folder in use. It also checks that a review does not write the configuration, and that dismissing a finding writes only `~/.rosmarops/config.json`.
- `tests/trust/kit_key_permissions_test.go` checks the kit key file modes. The code is in `internal/kit`.
- A new write target needs the owner's decision. The current wording is invariant 2 in [CLAUDE.md](../../CLAUDE.md).
