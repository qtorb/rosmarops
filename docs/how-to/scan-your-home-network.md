# Scan your home network

`rosmarops network scan` lists the devices on the network your computer is on: what they call themselves, their maker and model, and which ones are new since the last scan. It runs only when you ask for it, by typing it or with the report's «Scan my network» button, and then press «Scan my network» (or answer yes in the console), and nothing it finds leaves your computer ([ADR 0064](../decisions/0064-local-network-scan-only-when-asked.md), [ADR 0087](../decisions/0087-scan-my-network-from-the-report.md)).

## Start it from the report

When the report has no scan yet, «My home» shows a «Scan my network» button. With RosmarOps from the Microsoft Store, it opens RosmarOps's «Scan my network» window on this computer; it does not scan until you press «Scan my network» there. The button only works for the latest report on this computer: an older report's button, or a link changed by hand (even only in capital letters), opens nothing and says the link is not one RosmarOps can open. Only one «Scan my network» window opens at a time. If the button opens nothing (winget, the zip, macOS or Linux), use the command under it. On macOS and Linux you can also paste the link after `rosmarops` in a terminal (`rosmarops rosmarops://network/scan/<code>`): it does exactly what `rosmarops network scan` does there, with the same questions in the console, and only with the latest report's code.

Once your home is on the map, «My home» ends with «Scan again»: the same button and command, to scan again from the report.

## Run it

```
rosmarops network scan
```

1. RosmarOps shows what it will do and asks. On Windows this is a window with two buttons, «Scan my network» and «Not now»; neither is chosen for you, so Enter does nothing until you pick one with Tab, and closing the window or pressing Esc is «Not now». On Windows every later step is in that same window too: the questions below have «Yes» and «No», and a message has «Close». On macOS and Linux, or if the window can't open, the same text is asked in the console: «Scan my network? RosmarOps will ask the devices on this network what they are called, using the same messages your computer already uses to find printers and TVs. It doesn't try passwords or ports, sends nothing outside this network, and stops within 2 minutes. On a work network, ask whoever runs it first. Windows or macOS may ask you to allow it.» In the console, type `y` and Enter to go on. Anything else scans nothing.
2. The first time on a network, it names the router and asks whether the network is yours, at home or one you run. Your answer is remembered for that network only, known by its router and the router's hardware address. Another router asks again.
3. If your computer looks like it belongs to an organisation (joined to a domain, managed with MDM, or with a company DNS suffix), it also asks whether you run the network or have permission from whoever does.
4. It asks the devices, for at most 2 minutes, and prints the list. On Windows the window first shows that it is scanning, with «Stop now»; if it cannot show that, it does not scan and it does not keep your «Yes», so the next time asks again; the same if the scan fails. Press Ctrl+C, or «Stop now» in the window, to stop sooner; what it found until then is kept. The console says whether you stopped it or it reached its 2-minute limit, and «My home» in the report says so too, until a scan finishes.
5. It draws «My home» in your latest report, in every language, and opens it on «My home». Nothing else in the report changes, and no new review runs. If there is no report yet, it says so: run RosmarOps to see your home on the map.

Windows may ask whether to let RosmarOps use the network. RosmarOps needs to receive the devices' answers; if you say no, the list shows only what the computer already knew.

## When it does not scan

- **Nobody to ask.** It never runs from the weekly review, from Claude Code or from the plugin, and there is no option to skip the question. On Windows the window counts as asking you, so typing the command where there is no console opens the window; with neither a window nor a console, nothing is scanned, and from the report's button nothing is shown either. A window that closes without an answer is «Not now».
- **A public network.** If Windows marks the network as public (a café, a hotel, an airport), it is not scanned. If it is your home network, mark it as private in Windows' network settings and try again.
- **No router hardware address.** If the system has no hardware address for the router, the network can't be identified, so it isn't scanned.
- **macOS.** Not available on this system yet.

## What the list shows

Each line has the device's address, the names it announced, its model or maker, and «router» or «new» where they apply. «private address» means the device hides its real hardware address (phones and laptops do), so its maker isn't known.

Devices that don't announce themselves may not appear. RosmarOps doesn't sweep addresses or knock on ports; it only hears devices that answer mDNS or SSDP, plus the ones the computer already has in its neighbour table.

## What is sent

- One mDNS query to 224.0.0.251 and one SSDP search to 239.255.255.250, from your computer's own address on that network. These are the messages your computer already uses to find printers and TVs, and they never cross the router. Each leaves only on that network's connection, never on a VPN or another adapter, even when Windows would route multicast there. If RosmarOps can't keep one of them on that connection, it doesn't send it, and the list says «We couldn't use mDNS on this network» (or SSDP): devices that only answer to that one may be missing.
- One request for the description of each device that announced one, only when its address is on the same network and private. No password, no redirect, 3 seconds and 64 KB at most.
- At most 5 of these per second.

## What is kept

Only on this computer, in `~/.rosmarops/home/`:

- `networks.json`: the networks you said are yours, and when.
- `devices.json`: for each network, each device's address, hardware address, maker, names, services and model, and when it was first and last seen.
- `names.json`: the names you give devices with `rosmarops network name`, and their rooms. The scan never writes it.

The next review draws these devices in the HTML report's «My home», a page that stays on this computer ([how to read it](read-your-home-map.md)). None of it goes into the report's JSON, the AI export, the results package, the usage statistics or the problem reports. To forget everything, delete the folder.

## Where it is in the code

- The command: `cmd/rosmarops/cmd_network.go`.
- The scan: `internal/localscan` (the only package besides `internal/spacenet` that opens a socket).
- What is kept: `internal/homestore`. The files are described in [The home folder](../home-folder.md).
- The proof: `tests/trust/localscan_scope_test.go`, `tests/trust/no_network_test.go` and, for the report's button, `tests/trust/scan_link_runtime_test.go`.
