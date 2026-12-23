# 0081. One problem, one row: in the findings window and in the space package

Date: 2026-12-23

## Context

The HTML report's first screen lists problems, not findings: the findings one change fixes are one row ([ADR 0020](0020-report-in-three-blocks.md)). The findings window still showed one row per finding, and the space package sent the findings loose. On a computer with nine agents that is dozens of rows for the same problem: 94 findings in the test computer, 16 problems.

The owner signed on 23 December 2026 that the window and the space group as the report does, and that passing the brief signs the change to `space-view.v1`.

Separately, a study of public repositories found that the rule for a project hook that runs a script of the repository missed the usual way of writing the script's path: from Claude Code's variable for the project's root. 14 repositories matched the rule; 53 would with that form.

## Decision

**The same two rules everywhere.** `groupIssues` (`internal/report/issues.go`) groups the findings: the credential findings of one service (of one project, when the credential names it) are one problem; the findings of one agent that can change other agents' settings or instructions are one problem; every other finding is a problem of its own. The HTML report goes on to join some of these rows (two or more agents that can change others; three or more agents with the same problem of their own; problems with the same title). The window and the package do not: they use the four keys below.

**The space package.** `space-view.v1` gains two optional fields:

- `issues[]`, at the root, in the report's order: `key`, `kind` (`config`, `cred` or `one`), `severity` (the worst of its findings), `count` (its findings) and `text.<language>.title`, the title the HTML report writes for that problem, as plain text. Always written, `[]` when there is none.
- `findings[].issue`: the key of the finding's problem.

The keys are the report's own: `cfg:<agent>` (the agent's id in the graph, which names no path), `svc:<service>`, `one:<finding id>`. A project's key in the report is the address of the person's project at the service, which the package has never carried: the package carries `proj:` and the first 16 hexadecimal characters of the address's SHA-256.

As in the report, a finding the person accepted («Lo asumo») is in no problem: it has no `issue`, and the titles count only the findings still open («within reach of 7 agents»).

No new text: the titles are the report's, from the catalog, in the package's languages.

**The findings window.** The list has one row per problem, with the report's title and, when it has several findings, how many («7 findings», written as the report's first screen writes it on a narrow page). Opening the row shows the problem's findings, each of which opens as before. «Lo asumo» and «Descartar» on the problem mark all its findings; inside a finding they mark that one. A problem of one finding is that finding's row, unchanged. The findings still open, the accepted ones and the dismissed ones are grouped apart, so a row never mixes them. Choosing a problem lights its findings on the map; the map's drawing does not change. The lists of an agent, a file or a line still show their findings one by one.

**What is counted does not change.** The score, the class, the tally at the foot of the window, `report.v2`, the Markdown report and the usage statistics count findings, as before. `allow_list` still records findings.

**Hooks.** Before checking whether a hook command names a file inside the project, `$CLAUDE_PROJECT_DIR` and `${CLAUDE_PROJECT_DIR}` followed by a path are read as that path from the project's root, where a shell would expand them: bare or inside double quotes, not inside single quotes, and not as the start of a longer name. The file must still exist inside the project, be a regular file, and be outside the folders that are always skipped; the command's text is still not kept.

## Consequences

- `space-view.v1` is closed (`additionalProperties: false`), in the program and in the space. A space that does not know `issues` and `issue` refuses the whole package. The app must accept both fields, and be deployed, before a version of the program that writes them is released.
- The config title ends with a colon («Cline can change the settings of other agents:»), because in the report the list of those agents follows it. The package carries the title as the report writes it.
- More repositories get `project_hook_runs_repo_script`. On a computer already reviewed, a hook written with the variable shows as a new finding at the next review, and can lower that agent's score.
- No invariant changes: nothing new is read, written or sent outside the encrypted results package.
