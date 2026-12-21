# 0077. «Fix it» in the HTML report is a link that opens RosmarOps

Date: 2026-12-21

## Context

The owner signed «Arregla-ho» on 21 December 2026: a finding can be fixed from the report with two presses, one in the browser and one in RosmarOps's own window on the computer. The second press cannot be removed: it is what keeps a web page, or the server, from changing anyone's agent settings.

Until now the HTML report only showed the command `rosmarops fix <id>` under a finding Guard fixes with one click ([ADR 0070](0070-fix-with-one-click.md)). A page on disk cannot run the program by itself.

The program side (a handler for `rosmarops://` links, the window it opens, and a company switch to turn fixes off) is separate work. The report's button is built first, on Guard's own test, and is merged after that work.

## Decision

- Under the fix box of a finding that `guard.PlanFor` accepts for this home folder, in the list view and in the map's level 3, the report shows, in this order:
  - a «Fix it» button (`guard.fix.button`);
  - the line `guard.html.opens`;
  - the command line, as «If the button doesn't open RosmarOps, run: rosmarops fix {id}» (`guard.html.console.button`).

  In the list these come first in the fix box. The instructions to copy for the agent and «by hand» follow, as the second choice. Where there is no button, the command keeps its earlier text (`guard.html.console`).
- The button is a plain `<a href>` to `rosmarops://fix/<finding id>`. It works without JavaScript. It carries only the finding's id, never a change, a path or a value. `report.FixURL` builds it only for an id of the report's own form (`f_` and 16 lowercase hex digits); the map's script checks the same form. Anything else gets no button.
- A finding Guard cannot fix gets no button. Without a home folder, Guard plans nothing, so there is no button either.
- The report writes nothing and sends nothing. What the link opens is RosmarOps's own window on this computer, which looks the finding up in its own last report and shows the exact change before the person applies it.
- `guard.html.opens` and `guard.html.console.button` are signed in English and Spanish. «Fix it» uses the signed `guard.fix.button`.
- The company switch (`"fixes": false`) is left for later. It is not in the company configuration yet.

## Consequences

- On a computer where nothing handles `rosmarops://` links, the button does nothing, or the browser says it cannot open it. The command under it still works.
- No schema, finding code, write path or network use changes. The Guard recipes and log do not change.
- `TestFixButtonInList`, `TestFixButtonNeedsAPlan`, `TestFixButtonInMap` and `TestFixURL` check it. The golden page shows the button, the line and the command.
