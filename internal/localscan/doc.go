// Package localscan asks the devices on the person's own network what they
// are called, only when the person asks for it. Besides internal/spacenet it
// is the only package that opens sockets, and it does three things and no
// more:
//
//   - it reads the system's neighbour table, which sends nothing;
//   - it sends one mDNS query to 224.0.0.251 and one SSDP search to
//     239.255.255.250, from a socket bound to this computer's own address on
//     that network and a port the system picks, and reads the answers only on
//     that socket;
//   - it reads, with one GET without credentials, the UPnP description at the
//     address a device announced, only when that address is private and in
//     the same subnet, with no redirects, 3 seconds at most and 64 KB at most.
//
// It never listens on a wildcard address or on a fixed port, never scans
// ports, never sends NetBIOS, never sends credentials or tries passwords. It
// sends at most 5 times per second (an mDNS query, an SSDP search, or a
// connection for a UPnP description each count once) and stops after 120
// seconds. Whether the network is the person's, and whether to scan at all,
// is the caller's decision, taken before Scan is called.
package localscan
