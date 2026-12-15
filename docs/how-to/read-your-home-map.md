# Read your home map

The HTML report has two maps on the same page: «My computer» and «My home». «My home» shows the devices on your home network that your last network scan found. This page says how to read it, how to name a device, and how it is made. The decision behind it is [ADR 0068](../decisions/0068-home-map-level-1.md).

## Turn it on

«My home» is empty until you scan your network. In a console, on your home network, run:

```
rosmarops network scan
```

and answer its questions ([Scan your home network](scan-your-home-network.md)). Then run RosmarOps again and open «My home». The report never scans the network itself: it shows what the last scan saved, and says when that was.

## What you see

- **The house:** one floor. RosmarOps doesn't know which room each device is in, so the devices are grouped by type: the router first, then computers and phones, TVs and video, speakers, printers, home automation and other devices.
- **Each device:** its name, the halo of its worst warning (amber to review, green fine) and «new» if it appeared since the scan before. Its name is the one you gave it, or else the one it announces, its model, its maker or its address.
- **Methods not read:** if the last scan couldn't keep its mDNS or SSDP question on your network's connection (for example with a VPN that Windows would route it through), it didn't send it. The first level and the list then say «In the last scan we couldn't read with mDNS» (or SSDP): devices that only answer that one may be missing.
- **Above the roof:** a cloud with a question mark and the sentence «Who each device talks to needs your home's DNS». Your computer can't see where a device connects, so the map draws no line out of the house. That needs your home's DNS (such as AdGuard Home or Pi-hole), which a later level of RosmarOps Home will read.

## Three levels

1. **The house.** The panel lists what to review and every device by type.
2. **A device.** Choose one: what it probably is and why (what it announced, its maker from its hardware address), its address, since when it is on your network, the command that names it, and what we don't know (who it talks to, where it is, whether its software is up to date).
3. **A warning.** Choose one: its proof, what we don't know and what to do. There are two:
   - **A new device on your network:** it wasn't in the scan before. It stops being new at your next scan.
   - **A device we can't identify:** it announced no name, service or model, and its hardware address doesn't say its maker.

   Neither counts in your score. There is no button to block a device: blocking needs your home's DNS too.

The breadcrumbs and the page's address work as on «My computer»: `#map/home` is the house, `#map/n/home-d3` a device and `#map/f/home-d3-new` a warning. Everything works with the keyboard. «List» shows «Your home» at the end of the list, and so does a browser without JavaScript.

## Name a device

```
rosmarops network name f4:f5:d8:11:22:33 "Living room TV" --room "Living room"
```

Use the hardware address (or the address, for a device without one) that the device's card shows; the card has the command ready to copy. The name is at most 60 characters and the room at most 40. An empty name (`""`) forgets it. The name and the room stay on this computer, in `~/.rosmarops/home/names.json`, and show on the map at the next review.

## What stays on this computer

The devices are only in the HTML pages, which are written in your reports folder and open from your disk. They are not in `report.v2.json`, the AI export, the results package for your space, the usage statistics or the problem reports. `tests/trust/home_map_local_test.go` checks it with the real program.

## How it is made

- `cmd/rosmarops/cmd_run.go` reads `~/.rosmarops/home/` with `internal/homestore` (`reportHome`) and puts the latest scan of a network you confirmed in `V2.Home`, a field that is never written to JSON.
- `internal/report/home.go` decides each device's type: first from the words it calls itself by and its model (a Mac announces AirPlay but calls itself a MacBook), then from the services it announces (`_ipp._tcp` is a printer, `_googlecast._tcp` a TV). The router is the gateway.
- `internal/report/html_home.go` builds the view's model, with the warnings, and the list. `map.js` draws the house (`drawHome`), `map.css` styles it, light and dark. Past 12 devices of one type, the rest go into «+N more».
- The texts are in the catalog under `home.*`, `map.tab.*` and `network.name.*`; see [how to change a text](change-a-text.md).
- The command is `runNetworkName` in `cmd/rosmarops/cmd_network.go`. The file format is in [The home folder](../home-folder.md).
