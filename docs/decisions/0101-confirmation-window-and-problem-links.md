# 0101. One place to decide: the Workspace, a confirmation window and problem links

Date: 2026-12-31

Extends [0077](0077-fix-link-opens-the-window.md) (the fix link opens the window), [0081](0081-one-problem-one-row.md) (one problem, one row) and [0094](0094-start-window.md) (start window).

## Context

A person with a Workspace saw the same findings in three places: the Workspace, the HTML report that opened on its own after each review, and the findings window («What do you do with these notices?»). Each place counted them differently. The start window counted red findings; the Workspace counted problems. Deciding on a notice meant opening the big window and finding it again.

Albert signed the direction, the card and the texts on 31 December 2026.

## Decision

- **The Workspace is where you decide.** A link opens a small confirmation window on one notice or one problem. The window shows:
  - the notice with its colour;
  - what will happen;
  - the file that changes and what it adds;
  - the action, with «Not now» under it.
  Opening it writes nothing. Only the confirmation writes, and only that change. The buttons are off while it writes. «Undo» puts the change back. «Check it now» opens the start window, reviewing.
- **Links.**
  - `rosmarops://fix/<finding id>` now opens the confirmation window, not the findings window. It offers «Fix it», «Reduce it» or, for a key saved in git, «I have changed it».
  - The new `rosmarops://accept/<problem id>` and `rosmarops://dismiss/<problem id>` carry only the problem id (`p_` and 16 hexadecimal digits). The program accepts only that exact form and looks the id up among the latest report's problems. Accepting covers every pending notice of the problem; dismissing covers its accepted ones too.
  - All of them are registered only in the MSIX manifest.
- **Accept and dismiss build on `config.json` as it is now**, not on the review, so a decision made after the review is kept. They write through the findings window's own save, which also re-points the integrity reference.
- **The package** (`space-view.v1`) gains four optional fields so that the Workspace can offer this:
  - `findings[].fix_kind`: `removes`, `reduces`, `applied` or `none`.
  - `findings[].target_agent_id`.
  - `findings[].service`.
  - `issues[].id`.
  Accepted findings carry their problem's `issue` by the same rule as the others, so they do not count as new problems. Dismissed findings stay out of the package.
- **Counting.** The start window and the report's header count problems as the Workspace does (`report.Tally`), red and amber apart, under the score and its band.
- **Fewer surfaces.**
  - With a Workspace, the findings window is not shown: `rosmarops findings` uses the console list.
  - The report no longer opens on its own after a review from the start window; it opens from its button.
  - The start window offers «Scan my network».
- **The texts say «Workspace»** where they said «space», as signed. Keys and addresses do not change.

## The report's bar opens the Workspace

Albert signed this on 31 December 2026, and only this. It widens the exception of the report's outside links (the signed exception for the «Your space» button).

- The exact address `https://app.rosmarops.com/space` may appear in the report's HTML at most twice:
  - once inside the «Your Workspace» section;
  - once in the bar's button (`<header class="bar">`), only on the page of a computer connected to a Workspace.
- On a connected computer's page, the bar's button says «Open my Workspace» and opens that address in the same tab.
- Without a Workspace, the bar's button still leads to the section at the end, with its new name.
- The section stays as it was, with «Workspace» and its button, so the report loses no content.
- `tests/trust/no_external_in_html_test.go` checks this exact rule, including on a connected page. `TestSpaceLinksRule` shows that the following still fail:
  - any other outside address;
  - any other app.rosmarops.com address;
  - a third appearance;
  - the address in the bar of a page that is not connected.

## Deploy order

The app refuses a package with a property its schema does not know. The app must accept the four fields before a RosmarOps that sends them is released. The release how-to has a check for that, and the trust tests `TestAppSpaceViewContract` and `TestTeamRepositoryAppContract` fail until the vendored copy of the app's schema has the fields.

## Consequences

- Nothing new is written, and no new socket is opened. The confirmation writes the same files as «Fix it» and the findings window: the agent's settings file through Guard, or `~/.rosmarops/config.json`.
- Nothing from the Workspace reaches the program over the network. A link carries only an id, and what changes is worked out from the computer's own latest report.
- The report's table still joins some problems while the page is drawn (14 rows where the Workspace has 22 red and 20 amber); its counts now follow the Workspace.
