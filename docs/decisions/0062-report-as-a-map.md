# 0062. The report as a map

Date: 2026-12-13

## Context

The HTML report's first screen is a list: the result, the findings grouped by problem and their steps. A person with several agents has to read many rows to see which agent reaches which key or which other agent. The same review already knows the answer: the graph says what each agent can reach, and each finding names its agents and the element it is about. A picture of the computer, with the agents, the files and keys in each project and the services outside, shows it at a glance.

## Decision

Signed by Albert on 2026-12-13 (the brief «the report as a visual, clickable map with three levels, the computer's view»).

- **What is drawn.** The first screen of the HTML report opens on a map of this computer:
  - inside its screen, one window per project folder (and «Elsewhere on this computer») with the files and keys the findings are about: keys as diamonds, files as sheets, local MCP servers as small boxes;
  - in a bar at the bottom of the screen, the agents RosmarOps evaluated, as apps;
  - above the screen, outside it, the services the agents use (a remote MCP server, a service from the catalog, the internet; a home service such as Home Assistant as a house);
  - a line from each agent to what it reaches, coloured by its worst finding: thick red with a halo when the agent acts without asking you, amber when it is to review, thin dotted green when it is fine. A service the agent uses with no finding gets a green line when it asks you or can only read, amber otherwise; «sends data out» from «How your agents work» gets a line to the internet.
  - Above the map: the score, its band and class, and «Fix this first», the first three problems of the list.
- **Three levels.** Choosing an element shows what it can do and talks to (level 2); choosing a line or a finding shows its proof (file and line), what we don't know and how to fix it, the same fragments the list renders (level 3). The rest of the map dims and the selection is outlined. Breadcrumbs (Map › agent › finding) and the page's address (`#map/n/<element>`, `#map/l/<line>`, `#map/f/<finding>`) say where you are, so a finding can be linked.
- **The list stays.** A «Map / List» switch shows the list instead, unchanged. Without JavaScript the map is not shown and the page is the list. `report.ai.md`, the Markdown and the JSON do not change.
- **Built from what the review has.** The map is built in Go from the graph and the findings of this review (`internal/report/html_map.go`) and written into the page as JSON; the page's own script (`map.js`) only draws it in SVG. No schema changes: the graph nodes are kept in memory for the page and are not added to `report.v2.json`, so a report read back from its JSON has no map and shows the list.
- **No network, no dependency.** The SVG and the script are our own, inline in the page. The report has no Content Security Policy today and already runs its own inline scripts, so nothing about it changes.
- **No secret.** The map carries names, places and the escaped fragments the list already shows. The v2 report has no redacted preview of a key, only its file and line; the map shows the same. A trust test reviews `testdata/sample-home` with the real program and checks that no fake key, or its middle, is in the page, the map's data or its script.
- **Grouping (signed by Albert on 2026-12-13).** The map draws, worst first, at most 6 agents, 10 services outside, 4 folders and 8 elements per folder. What does not fit goes into one «+N more» in the last place, coloured by its worst element; its level 2 lists what it stands for. Folders past the fourth are drawn as one «N more folders». Lines to a «+N more» are merged into one, with the worst colour. The list always has every finding.
- **Texts.** In the catalog under `map.*`, in English and Spanish, signed by Albert on 2026-12-13.
- **A second view later.** The model names its view (`computer`); the script draws each view with its own function, so the home's view of RosmarOps Home can be added beside it.

## Consequences

- The first screen is the map; the list is one click away, and every finding of the map links to its row in the list.
- The map shows only what the findings and «How your agents work» already say: an agent with no finding and no service has no line.
- When the grouping hides elements, the map says how many and the list stays complete.
- The page is bigger: about 24 KB of CSS and script, plus the map's data (about 18 KB with one agent; it grows with the findings, since each carries its proof and fix).
