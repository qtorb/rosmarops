# 0064. Local network scan, only when the person asks

Date: 2026-12-13

## Context

People who build with AI agents often run them on a home network shared with printers, TVs, cameras and other people's devices. RosmarOps maps what the agents on this computer can reach; it did not know what else was on the network around it. A list of the devices there, with which ones are new since last time, is the first piece of that picture.

Until now only `internal/spacenet` could open a socket, and only to `app.rosmarops.com`. Asking the devices of a network what they are called needs a second, narrower allowance. The owner signed it on 13-12-2026 (text F1 of the design `docs/research/2026-12-13-cto-88-rosmarops-home-diseno.md` in the internal repository, and its three addenda). The invariant itself is written in CLAUDE.md in the same release.

## Decision

Signed by Albert on 13-12-2026. Built in BV-385.

**What is sent, and only from `internal/localscan`:**

- The neighbour table and the default route are read from the system, which sends nothing: `/proc/net/arp` and `/proc/net/route` on Linux, `GetIpNetTable` and `GetIpForwardTable` on Windows.
- One mDNS query to 224.0.0.251:5353 (one message asking for the list of service types and 17 common ones), and one SSDP search to 239.255.255.250:1900. Each comes from a socket bound to this computer's own address on that network, with a port the system picks, and only that socket receives the answers. Each socket also sets its outgoing multicast interface to that same address and the multicast time to live to 1, so the question leaves on the scanned network's interface and never crosses a router. Binding the address is not enough on Windows, where the routing table picks the interface for multicast: with a VPN or a second adapter, the question could otherwise reach a network the person never confirmed. If either option cannot be set, that socket is closed and its question is not sent on that network: the scan goes on without that method, `devices.json` records it in `not_read`, and both the console and «My home» say that we couldn't use it. These two options are the only socket options the module sets, and `no_network_test.go` checks that.
- One `GET` without credentials for each UPnP description a device announced, at most 64. The address must be written as an IP address (a name would need a DNS lookup), be plain `http`, carry no user name, be in the same subnet and be private, and be the address of the device that announced it. The check runs again when the connection is opened. No proxy, no redirects, no cookies, no kept connections, 3 seconds at most, 64 KB at most.
- At most 5 sends per second (a send is one mDNS query, one SSDP search, or one connection for a description), and nothing after 120 seconds. Each send is timed once it has been made, not when it was let through, so a slow computer cannot put a sixth send into one second (30 December 2026: the first version timed it when it was let through, and the scope test saw six sends in 0.89 s under `strace` once).
- Never: a listening socket, a wildcard address, a fixed local port, a port probe, a sweep of addresses, NetBIOS, IPv6, a password.

**When:** only `rosmarops network scan`, typed by the person in a console (replaced by [ADR 0087](0087-scan-my-network-from-the-report.md): the scan can also start from the report's «Scan my network» link, which opens this same command and its window, and still scans only on «Scan my network»). It shows the signed text and asks. On Windows it asks in a window whose button «Scan my network» starts the scan, under the same text; «Not now», the X, Esc or ten minutes without an answer scan nothing, and no button is chosen by default. Where there is no window (macOS, Linux) or it cannot open, it asks in the console, and anything but yes scans nothing. Without a console it scans nothing. There is no flag to skip the question. Nothing else imports `internal/localscan`: not `run`, `session-check`, `statusline`, the weekly task or the plugin.

**Where:**

- The network is identified by its gateway and the gateway's hardware address. The first time on a network, the person is asked whether it is theirs; the answer is kept for that network only.
- A network Windows marks as public is never scanned. A profile that cannot be read counts as public.
- A computer that looks like an organisation's is asked one more question: whether the person runs the network or has permission. On Windows that means joined to a domain, a domain network profile, an MDM enrollment, or a primary DNS suffix that is not a home router's. On Linux it means SSSD, a Kerberos host key, or such a DNS search suffix.
- macOS: «not available on this system yet».

**What is kept:** only in `~/.rosmarops/home/`. `networks.json` holds the confirmed networks. `devices.json` holds each network's devices: address, hardware address, maker, announced names and services, UPnP model, and when each was first and last seen. Nothing leaves the computer. The inventory is not in the JSON report, the results package, the usage statistics or the problem reports.

**The maker table:** the IEEE MA-L listing, reduced by `tools/ouitable` and embedded (`internal/localscan/oui.txt.gz`). The IEEE does not assert copyright in the listing or restrict its distribution. The embedded copy is the one Debian and Ubuntu ship in `ieee-data` (2022). `tools/ouitable` refreshes it from an `oui.csv` downloaded by hand; the tool itself opens no connection.

**Trust tests:**

- `no_network_test.go` allows `internal/localscan` as well as `internal/spacenet`, and no other package. Only `cmd_network.go` may import it.
- `localscan_scope_test.go` runs the real binary in a network namespace with a reachable public address, under `strace`. It fails if anything goes outside the subnet or the two groups, if a socket listens or binds a fixed port or a wildcard, if a TCP connection goes anywhere but an announced same-subnet description, or if more than 5 sends fall in one second or the scan passes 120 s. It also fails if anything is sent without the person's yes, or anything is written outside `~/.rosmarops/home`. The namespace has a second adapter that holds the multicast route, like a company VPN: the test fails if a single packet leaves on it during the scan or the two sockets do not set their interface, and a control packet sent afterwards from a socket that sets nothing must leave on it, which shows the check can see a leak. CI runs it and does not let it skip.

## Consequences

- RosmarOps now has two ways to the network. Both are proven by trust tests.
- The list depends on what devices announce, and many don't. The output says so: «Devices that don't announce themselves may not appear.» No sweep will be added without a new decision.
- Windows Defender Firewall or another firewall may ask whether to let RosmarOps receive on the network. Antivirus products may also look at a program that sends multicast. Each release is checked with Defender and at least two other antivirus products ([how-to](../how-to/check-antivirus.md)).
- The owner decided on 14-12-2026 that Windows asks with a window and a «Scan my network» button, as the invariant says, with the console as the fallback. The window's title and body are the signed text split at its first question mark, so the window and the console always say the same.
