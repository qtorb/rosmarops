package localscan

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"sort"
	"strings"
	"sync"
	"time"
)

// maxDescriptions bounds the UPnP descriptions read in one scan: one per
// device address, never more than this many.
const maxDescriptions = 64

// Source says how a device was seen.
type Source string

const (
	FromNeighbours Source = "neighbours"
	FromMDNS       Source = "mdns"
	FromSSDP       Source = "ssdp"
)

// Device is one device of the network, as it was seen.
type Device struct {
	Address      netip.Addr
	MAC          string
	Manufacturer string
	Names        []string
	Services     []string
	Model        string
	Sources      []Source
}

// Inventory is the result of one scan.
type Inventory struct {
	Network  Network
	Devices  []Device
	Sends    int
	Started  time.Time
	Finished time.Time
	// Incomplete: the scan stopped at its time limit before it finished.
	Incomplete bool
	// NotRead lists the methods (MethodMDNS, MethodSSDP) that were not used
	// on this network because their question could not be kept on it.
	NotRead []string
}

// The methods that send a multicast question, as NotRead names them.
const (
	MethodMDNS = "mdns"
	MethodSSDP = "ssdp"
)

// openMulticast opens the socket of one multicast question; tests replace it
// to see what the scan does when the outgoing interface cannot be fixed.
var openMulticast = listenMulticast

// refreshNeighbours reads the neighbour table again after the answers, which
// often adds the devices that answered. Reading it sends nothing.
var refreshNeighbours = func(n Network) []Neighbour {
	m, nb, err := Current()
	if err != nil || m.ID() != n.ID() {
		return nil
	}
	return nb
}

// Scan asks the devices of the network what they are called: one mDNS query
// and one SSDP search, from sockets bound to this computer's own address on
// that network with a port the system picks, and then one GET for each
// announced UPnP description inside the network. It never listens on a
// wildcard address or a fixed port, sends at most MaxSendsPerSecond and
// stops at MaxDuration. The caller has already had the person's yes for
// this network.
func Scan(ctx context.Context, n Network, neighbours []Neighbour) (Inventory, error) {
	if !n.Address.Is4() || !n.Prefix.IsValid() || n.GatewayMAC == "" || !n.Contains(n.Gateway) {
		return Inventory{}, ErrNoNetwork
	}
	ctx, cancel := context.WithTimeout(ctx, MaxDuration)
	defer cancel()
	p := newPacer()
	inv := Inventory{Network: n, Started: time.Now().UTC()}
	seen := newDevices(n)
	for _, nb := range neighbours {
		seen.add(nb.Addr, nb.MAC, FromNeighbours)
	}

	// A question whose outgoing interface cannot be fixed to this network is
	// not asked at all: the method is skipped and the inventory says so,
	// rather than letting the system pick another adapter for it.
	mdnsConn, err := openMulticast(ctx, n.Address)
	if err != nil {
		slog.Warn("localscan: mDNS not used on this network", "err", err)
		inv.NotRead = append(inv.NotRead, MethodMDNS)
	} else {
		defer mdnsConn.Close()
	}
	ssdpConn, err := openMulticast(ctx, n.Address)
	if err != nil {
		slog.Warn("localscan: SSDP not used on this network", "err", err)
		inv.NotRead = append(inv.NotRead, MethodSSDP)
	} else {
		defer ssdpConn.Close()
	}

	var idb [2]byte
	_, _ = rand.Read(idb[:])
	locations := map[netip.Addr]string{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	deadline := time.Now().Add(listenFor)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	if mdnsConn != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			receive(mdnsConn, deadline, n, func(from netip.Addr, msg []byte) {
				a, err := parseMDNS(msg)
				if err != nil {
					return
				}
				mu.Lock()
				defer mu.Unlock()
				d := seen.add(from, "", FromMDNS)
				d.addNames(a.names...)
				d.addServices(a.services...)
				if d.Model == "" {
					d.Model = clean(a.model)
				}
			})
		}()
	}
	if ssdpConn != nil {
		wg.Add(1)
		go func() {
			defer wg.Done()
			receive(ssdpConn, deadline, n, func(from netip.Addr, msg []byte) {
				a, ok := parseSSDP(msg)
				if !ok {
					return
				}
				mu.Lock()
				defer mu.Unlock()
				d := seen.add(from, "", FromSSDP)
				d.addServices(a.service)
				if _, have := locations[from]; !have && a.location != "" {
					if t, err := upnpTarget(n, a.location); err == nil && t.Addr() == from {
						locations[from] = a.location
					}
				}
			})
		}()
	}

	var sendErr error
	if mdnsConn != nil {
		sendErr = send(ctx, p, mdnsConn, mdnsGroup, mdnsQuery(binary.BigEndian.Uint16(idb[:])))
	}
	if sendErr == nil && ssdpConn != nil {
		sendErr = send(ctx, p, ssdpConn, ssdpGroup, ssdpSearch)
	}
	if sendErr != nil {
		for _, c := range []*net.UDPConn{mdnsConn, ssdpConn} {
			if c != nil {
				_ = c.SetReadDeadline(time.Now())
			}
		}
	}
	wg.Wait()
	if sendErr != nil && !errors.Is(sendErr, context.DeadlineExceeded) {
		inv.Sends = p.sends()
		return inv, fmt.Errorf("localscan: send: %w", sendErr)
	}

	addrs := make([]netip.Addr, 0, len(locations))
	for a := range locations {
		addrs = append(addrs, a)
	}
	sort.Slice(addrs, func(i, j int) bool { return addrs[i].Less(addrs[j]) })
	if len(addrs) > maxDescriptions {
		addrs = addrs[:maxDescriptions]
	}
	c := upnpClient(n, p)
	for _, a := range addrs {
		if ctx.Err() != nil {
			break
		}
		dev, err := readUPnP(ctx, c, n, locations[a])
		if err != nil {
			continue
		}
		d := seen.add(a, "", FromSSDP)
		d.addNames(dev.FriendlyName)
		if m := strings.TrimSpace(dev.ModelName + " " + dev.ModelNumber); m != "" {
			d.Model = clean(m)
		}
		if d.Manufacturer == "" {
			d.Manufacturer = dev.Manufacturer
		}
	}

	for _, nb := range refreshNeighbours(n) {
		if _, ok := seen.m[nb.Addr]; ok {
			seen.add(nb.Addr, nb.MAC, FromNeighbours)
		}
	}
	inv.Incomplete = ctx.Err() != nil
	inv.Devices = seen.list()
	inv.Sends = p.sends()
	inv.Finished = time.Now().UTC()
	return inv, nil
}

// send waits its turn and sends one message to a multicast group. The socket
// was opened by listenMulticast, so the message leaves only on the scanned
// network's interface and with a time to live of 1: it never crosses a router.
func send(ctx context.Context, p *pacer, c *net.UDPConn, group string, msg []byte) error {
	to, err := net.ResolveUDPAddr("udp4", group)
	if err != nil {
		return err
	}
	if err := p.wait(ctx); err != nil {
		return err
	}
	_, err = c.WriteToUDP(msg, to)
	return err
}

// receive reads answers on the socket that asked until the deadline and
// hands on only those from an address inside the network.
func receive(c *net.UDPConn, deadline time.Time, n Network, handle func(netip.Addr, []byte)) {
	_ = c.SetReadDeadline(deadline)
	buf := make([]byte, 9000)
	for {
		k, from, err := c.ReadFromUDPAddrPort(buf)
		if err != nil {
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() || errors.Is(err, net.ErrClosed) {
				return
			}
			continue
		}
		a := from.Addr().Unmap()
		if a == n.Address || !n.Contains(a) {
			continue
		}
		handle(a, append([]byte(nil), buf[:k]...))
	}
}

type devices struct {
	n Network
	m map[netip.Addr]*Device
}

func newDevices(n Network) *devices { return &devices{n: n, m: map[netip.Addr]*Device{}} }

func (s *devices) add(a netip.Addr, mac string, src Source) *Device {
	d, ok := s.m[a]
	if !ok {
		d = &Device{Address: a}
		s.m[a] = d
	}
	if mac = parseMAC(mac); mac != "" && d.MAC == "" {
		d.MAC = mac
		d.Manufacturer = Manufacturer(mac)
	}
	for _, x := range d.Sources {
		if x == src {
			return d
		}
	}
	d.Sources = append(d.Sources, src)
	return d
}

func (s *devices) list() []Device {
	out := make([]Device, 0, len(s.m))
	for a, d := range s.m {
		if a == s.n.Address {
			continue
		}
		sort.Strings(d.Names)
		sort.Strings(d.Services)
		out = append(out, *d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Address.Less(out[j].Address) })
	return out
}

func (d *Device) addNames(names ...string) { d.Names = addUnique(d.Names, names, 8) }

func (d *Device) addServices(s ...string) { d.Services = addUnique(d.Services, s, 16) }

func addUnique(list, more []string, max int) []string {
	for _, x := range more {
		x = clean(x)
		if x == "" || len(list) >= max {
			continue
		}
		dup := false
		for _, y := range list {
			if strings.EqualFold(x, y) {
				dup = true
				break
			}
		}
		if !dup {
			list = append(list, x)
		}
	}
	return list
}
