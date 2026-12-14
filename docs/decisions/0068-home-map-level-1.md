# 0068. The home map, level 1

Date: 2026-12-14

## Context

The HTML report is a map of the computer ([ADR 0062](0062-report-as-a-map.md)). Since [ADR 0064](0064-local-network-scan-only-when-asked.md), `rosmarops network scan` keeps the devices of the person's home network in `~/.rosmarops/home/`. The design of RosmarOps Home says the same map has a second view, the home, at each of its three levels. At level 1 only the computer is involved: it knows which devices answered the scan, what they announced and their makers, and nothing about who each one talks to or where it is in the house.

## Decision

Asked by the owner on 2026-12-14 (BV-384). The points that the home design leaves open were taken with the simplest option, listed below so the owner can change them.

**What the view shows:**

- Tabs «My computer / My home» over the same map, panel, breadcrumbs and addresses. `#map/home` is the house; home elements have ids that start with `home-`.
- A house in section with one floor: no rooms, because the computer does not know where a device is. The router comes first, then the devices grouped by type: computers and phones, TVs and video, speakers, printers, home automation, other. *Open point: the types and their order.*
- The type is a guess, said as one: «Probably a printer». It comes from the words the device calls itself by and its model, then the services it announces; the router is the gateway. The card says which sign decided it and lists every sign.
- Each device shows its name, the maker from its hardware address, and «new» when it was first seen after the scan before (`previous_scan`, as [the home folder's format](../home-folder.md) defines it). *Open point: what each device shows at level 1.*
- No line leaves the house. Above the roof, a cloud with a question mark says «Who each device talks to needs your home's DNS». *Open point: the wording.*
- When there is no scan of a network the person confirmed, «My home» explains what it is and gives the command that turns it on.

**Warnings (level 3):** two, amber, shown and never counted in any score: «A new device on your network» and «A device we can't identify» (no name, service, model or maker, and no name from the person). Each has its proof, what we don't know and what to do. There is no button to block a device: that needs the home's DNS. *Open point: which warnings.*

**Names:** `rosmarops network name <device> <name> [--room <room>]` writes `~/.rosmarops/home/names.json`, the file the home folder's format reserved for it, keyed by the device's hardware address (or its address without one). It is the fifth write target of invariant 2, which names «names the person gives». The report shows the command on each device's card, ready to copy; the page itself writes nothing. *Open point: a command rather than a form in the page; the page cannot write files.*

**Where the devices go:** `cmd_run` reads the home folder into `V2.Home`, which is never marshalled. The devices reach only the HTML pages, which stay in the reports folder on this computer, and their list. They are not in `report.v2.json`, the Markdown report, the AI export, the results package for the space, the usage statistics or the problem reports. This is narrower than what invariant 1 allows (the results package could carry them): sending them anywhere waits for its own decision. The report reads the files; it never scans.

**Proof:** `tests/trust/home_map_local_test.go` runs the real program on a test computer whose home folder holds marked devices: the marks must be in both HTML pages and in nothing else under `~/.rosmarops` or the reports folder, nor in the console.

## Consequences

- The home folder now has a reader besides the scan: its format is fixed by `TestFormatIsStable` and `TestNamesFormat`, and documented in [docs/home-folder.md](../home-folder.md).
- The type guess will be wrong for some devices; the card shows its reasons, and naming the device puts the person's word first. The guess does not change the warnings.
- A device the scan did not hear is not on the map. The view says what it shows and when the scan was.
- Levels 2 and 3 of RosmarOps Home (the home's DNS) will add lines and the block button to the same view.
