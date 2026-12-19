# Read your report as a map

The HTML report (`report.html`, and one page per language) opens on a map of your computer. It shows the same findings as the list, drawn as what reaches what. This page says how to read it and how it is made. The decision behind it is [ADR 0062](../decisions/0062-report-as-a-map.md).

## What you see

- **Above the map:** your score out of 100, its band and its class, and «Fix this first», the first three problems. Choosing one opens its finding on the map.
- **The screen:** one window per project folder, and «Elsewhere on this computer» for the rest (your agents' own settings, for example). In them, the files and keys the findings are about:
  - a diamond is a key (a credential, such as the Stripe key in an `.env`);
  - a sheet is a file (instructions, settings, a script);
  - a small box is an MCP server that runs on this computer.
  A small red number on an element counts its urgent findings.
- **The bar at the bottom of the screen:** your agents, as apps, with their two letters.
- **Above the screen, outside it:** the services your agents use: a remote MCP server or a service as a cloud, the internet, and a home service such as Home Assistant as a house.
- **The lines** go from an agent to what it reaches:
  - thick red with a halo: it acts without asking you;
  - amber: to review;
  - thin dotted green: fine (for example, it asks you before it uses that service).

## Three levels

1. **The map.** The panel beside it (below it on a phone) lists every finding, the most urgent first.
2. **An element.** Choose an agent, a file, a key or a service: the panel shows what it can do and what it talks to, and the rest of the map dims.
3. **A finding.** Choose a line or a finding: the panel shows the proof (the file and line where it was found), what we don't know, and how to fix it, with «Open it in the list» to see its row.

The breadcrumbs above the map (Map › agent › finding) take you back. The page's address follows what you chose (`#map/f/<finding>`), so you can keep or share a link to a finding on the same report.

You can do all of it with the keyboard: Tab goes through the elements and lines, Enter or Space chooses one.

## The list

«List» shows the report as a list, as before the map: the result, the problems ordered by urgency and their steps. If your browser runs no JavaScript, the page is the list. Nothing of the list is lost in the map: every finding of the map links to its row.

## When there is a lot

So the map stays readable, it draws at most 6 agents, 10 services outside, 4 folders and 8 elements in a folder, the worst first. The rest goes into a «+N more» element, coloured by its worst; choosing it lists what it stands for, by name. The list always has everything, and a finding of an agent folded into «+N more» still starts with that agent's name.

## How it is made

- `internal/report/html_map.go` builds the map in Go from this review's graph and findings: each finding's first agent, its first key, file, server or service, and the line between them with the finding's colour. It writes the model into the page as JSON (`#map-data`), with each finding's proof and fix rendered by the same code as the list.
- `internal/report/map_layout.go` works out, also in Go, which lines are drawn when an end is folded into «+N more», what stays lit when you choose something, and where everything goes. The page carries a layout for each of 13 widths and uses the one closest to the map's width on your screen, scaled to fit by at most 5 %. RosmarOps's own window gets the same map, placed for its width ([ADR 0071](../decisions/0071-one-map-for-the-report-and-the-window.md)).
- `internal/report/map.js` draws it in SVG in the page, and `map.css` styles it with the report's own colours, light and dark. Both are inline: the page loads nothing from the network. The script computes nothing of the map: it draws what the model says and handles your clicks and keys.
- The map shows no key's value. Like the list, it names only where a key is. `tests/trust/report_map_test.go` checks it on the `testdata/sample-home` computer.
- The map is drawn only with the graph of the review that made the page. A report rebuilt from its JSON shows the list.
- Its texts are in the catalog under `map.*`; see [how to change a text](change-a-text.md).

## Another view

The model names its view (`computer`), and `map.js` draws each view with its own function (`VIEWS`). «My home» is the second view, behind the «My computer / My home» tabs, with the same panel, levels and addresses: see [Read your home map](read-your-home-map.md).
