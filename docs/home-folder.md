# The home folder: `~/.rosmarops/home/`

This is what `rosmarops network scan` keeps about the network the computer is on. It stays on the computer: no JSON output, AI export, results package, usage statistics or problem report reads it. The HTML report's «My home» reads it to draw the devices, and it never scans the network itself.

Only `internal/homestore` reads or writes these files. The folder and its files can be read only by the person (`0700` and `0600` on macOS and Linux). Each file is written to a temporary file beside it and then renamed, so a reader never sees half a file.

Times are UTC, in RFC 3339 (`2026-12-14T10:00:00Z`).

## Versions

Both files carry `"version": 1`, and the reader refuses any other version.

- Adding an optional field keeps the version. Readers ignore fields they do not know.
- Removing or renaming a field, or changing what it means, raises the version.

`TestFormatIsStable` in `internal/homestore` fixes the keys below. If it fails, the format has changed.

## `networks.json`: the networks the person confirmed as theirs

```json
{
  "version": 1,
  "networks": [
    {
      "gateway": "192.168.1.1",
      "gateway_mac": "aa:bb:cc:00:00:01",
      "confirmed_at": "2026-12-13T10:00:00Z",
      "responsible_at": "2026-12-13T10:00:01Z"
    }
  ]
}
```

- A network is its gateway address and the gateway's hardware address. Its ID is `gateway|gateway_mac`. A different router, or the same address on a different router, is a different network, and the person is asked again.
- `confirmed_at`: when the person said the network is theirs.
- `responsible_at`: when the person said they run the network or have permission from whoever runs it. It is present only when the computer looks like an organisation's and the question was asked.

## `devices.json`: what each network's scans found

```json
{
  "version": 1,
  "inventory": [
    {
      "network": "192.168.1.1|aa:bb:cc:00:00:01",
      "last_scan": "2026-12-14T10:00:00Z",
      "previous_scan": "2026-12-13T10:00:00Z",
      "devices": [
        {
          "address": "192.168.1.40",
          "mac": "00:d0:ef:00:00:01",
          "manufacturer": "Maker",
          "names": ["TV"],
          "services": ["_airplay._tcp"],
          "model": "Model",
          "first_seen": "2026-12-13T10:00:00Z",
          "last_seen": "2026-12-14T10:00:00Z"
        }
      ]
    }
  ]
}
```

- There is one `inventory` entry per network. `network` is the ID from `networks.json`.
- `last_scan` is the latest scan. `previous_scan` is the scan before it, and is missing after the first scan.
- `not_read` lists the methods of the latest scan that were not used, `"mdns"` or `"ssdp"`, because their question could not be kept on this network's interface. It is missing when every method ran. «My home» says so for each one. Older files without it read as every method having run, so the format stays at version 1.
- `unfinished` says why the latest scan ended before it finished: `"stopped"` when the person stopped it (Ctrl+C, «Stop now» or closing the window), `"limit"` when it reached its 2-minute limit. The devices it found until then are kept all the same. It is missing when the scan finished, and a scan that finishes removes it. «My home» says so. Older files without it read as a scan that finished, so the format stays at version 1.
- Each device:
  - `address`: its IPv4 address in the latest scan where it appeared.
  - `mac`: its hardware address, from the neighbour table. It is missing when the table had none. A device is the same device across scans when its `mac` matches, or, without a `mac`, when its `address` matches.
  - `manufacturer`: the maker of the network card, from the embedded IEEE list.
  - `names` and `services`: what the device announced over mDNS and SSDP.
  - `model`: from its UPnP description.
  - Only `address`, `first_seen` and `last_seen` are always present.
- The router is the device whose `address` is the network's gateway.
- **New since the previous scan:** `first_seen` is later than `previous_scan`. On the first scan nothing is new, because there was nothing to compare with (`Inventory.NewSincePrevious`).
- The latest 512 devices of each network are kept, by `last_seen`.

## `names.json`: the names the person gives

```json
{
  "version": 1,
  "names": [
    {
      "network": "192.168.1.1|aa:bb:cc:00:00:01",
      "device": "f4:f5:d8:11:22:33",
      "name": "Living room TV",
      "room": "Living room",
      "named_at": "2026-12-14T11:00:00Z"
    }
  ]
}
```

- Only `rosmarops network name <device> <name> [--room <room>]` writes it, when the person types it. The scan never writes it.
- `network` is the network's ID. `device` is the device's `mac`, or its `address` when it has none: the same identity the scans use. Hardware addresses match in any letter case.
- `name` is at most 60 characters and `room` at most 40, each on one line. `room` is missing when the person gave none.
- An empty name forgets the device's entry.
- The home map shows the person's name before the names the device announces. `TestNamesFormat` in `internal/homestore` fixes the keys.
