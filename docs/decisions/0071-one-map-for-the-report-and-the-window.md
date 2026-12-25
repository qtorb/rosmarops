# 0071. One map for the report and the window

Date: 2026-12-16

## Context

The HTML report draws its first screen as a map ([ADR 0062](0062-report-as-a-map.md), [ADR 0068](0068-home-map-level-1.md)). Until now `internal/report` built the map's model (elements, lines, findings) and the page's own script, `map.js`, worked out the rest in the browser: which lines are drawn when an end is folded into «+N more», what stays lit when the person chooses something, and where every element, folder window and line goes for the width the map has on the screen.

RosmarOps's own window will draw the same map, with «Fix it» on what can be fixed (Guard, decided in its own pull request). Two computations of the same map, one in JavaScript and one for the window, would drift apart. The window also runs after the review, so it cannot use the graph the review kept in memory.

## Decision

Asked by the owner on 2026-12-16. The map is computed in one place, in Go, for the report's page and for the window. This phase draws nothing new in the window: the window receives the map and does not draw it yet.

**The computation (`internal/report/map_layout.go`).** Once the model is built, `finish` computes what `map.js` used to: the home's «+N more» for a type with more devices than the view draws, the element drawn for each element (itself or its «+N more»), the lines as drawn (merged when an end is a «+N more», coloured by the worst, red last), what each choice lights, and the geometry of both views (the computer and the home) for a given width. `map.js` reads all of it from `#map-data` and only draws it and handles the clicks, keys, breadcrumbs and `#map/...` addresses.

**The page's widths.** The page cannot ask the program for its exact width, so the model carries a layout for each of 13 widths: narrow 294, 323, 356, 363, 400, 440, 484 and 533; wide 560, 599, 651, 716 and 787. The page draws the one closest to the map's width on the same side of 560 points, the width under which the map is drawn narrow, and the browser scales it to fit. Between a 320 and a 1920 point window the map is 286 to 826 points wide, so the scale stays between 0.958 and 1.050. 356 and 599 are the map's width on a 390-point phone and on a screen 1040 points wide or more: there, which includes the CI's screenshots at 1280 and 390, the page is the same as before, pixel for pixel. 13 is the fewest layouts that keep the scale between 0.95 and 1.05 with 356 and 599 in the list. With them the map's data of the largest test map is about 130 KB.

**What the window reads.** `report.ReadV2` reads `report.v2.json` from the reports' data folder, as the findings window already does. `V2.LoadMapGraph` then reads `graph.v2.json` from the same folder with `graph.LoadGraph`, only when its SHA-256 is the one the review records in `provenance.graph_sha256`, and checks it again after reading. If the graph is missing, unreadable or another one, the window gets no map and the sentence «The map is not available for this check. Run RosmarOps again.», English only until its Spanish is signed. The home comes from `~/.rosmarops/home/` through `internal/homestore`, as `rosmarops run` reads it.

A graph read back from its file does not keep an MCP server's catalog match (`graph.Node.ExternalAction`, never written to the file). The map names such a server by the service its `mcp_external_action` finding names (`params.service`) and the category the agents' services list gives that finding. No schema changes.

**What the window receives.** `report.BuildWindowMap` builds the same model as the page with the same code and places it for the window's width. It goes to the window's script on its standard input, in the same base64 JSON line as the rest of the window's configuration: elements, lines as drawn with their colour, what each choice lights, the geometry for that width, each finding's colour and title, and the texts, already translated, as plain text. A finding is **fixable** when its main action is one of the five fix recipes (`ask_edit_rule`, `ask_read_rule`, `block_reads_outside`, `manual_default_mode`, `sandbox_read_boundary_workspace`); a line is fixable when a finding on it is. The model is never written to disk. The window's script opens no file and no connection.

**A fix that came with it.** A map with no folders, or no services outside, used to send `null` for them and the page's script stopped without drawing the map. They are now empty lists.

## Consequences

- At a width between two layouts the page's map is the same drawing a little larger or smaller, text included, by at most 5 %. Before, the script placed it for the exact width.
- `TestMapPageScale` checks the scale for every window from 320 to 1920 points in steps of 10, with the map widths measured in Chromium on the page's CSS. A change to the page's layout that changes those widths needs the table and, if the scale goes out of range, the list of widths updated.
- A catalog MCP server with no `mcp_external_action` finding (read-only, denied, or asked before use) and another finding on it is drawn in the window as a server, not as its service, because nothing in the files names its service. The page, which has the graph in memory, draws it as its service.
- The window's drawing, its size and its «Fix it» come with the window's own design; they use this model as it is.
- Since 0.26 the window and the report follow the single visual reference the owner signed on 2026-12-17: card borders and separators `#E3E0D8`, with `#D9D5CC` only inside the map's drawing; the keyboard focus 2 points `#2346B8`, dashed 4-3 on the map; a chosen line keeps its colour inside a solid blue contour, the red halo at 10; a «Fine» dot grey; secondary buttons with a `#8A867D` border on white; the small capitals 12 / 700 at 0.06 em; tags 24 high and fully round, 13 / 600; the report's muted grey `#4F4C46` and its command box padded 10 12. No text changes; the report's dark theme keeps its values.
