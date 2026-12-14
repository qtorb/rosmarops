package localscan

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"sort"
	"strings"
)

// ErrUnsupported: this system has no way yet to read the neighbour table and
// the default route without sending anything.
var ErrUnsupported = errors.New("localscan: not available on this system yet")

// ErrNoNetwork: no IPv4 default route through an interface with an address,
// or the gateway's hardware address is not in the neighbour table, so the
// network cannot be identified.
var ErrNoNetwork = errors.New("localscan: the network cannot be identified")

// Network is the network the computer is on, as the system already knows it:
// the interface of the default route, this computer's address and subnet
// there, and the gateway with its hardware address. The gateway and its
// hardware address identify the network for the person's confirmation.
type Network struct {
	Interface  string
	Index      int
	Address    netip.Addr
	Prefix     netip.Prefix
	Gateway    netip.Addr
	GatewayMAC string
}

// ID is the network's identity for the confirmation: the gateway and its
// hardware address.
func (n Network) ID() string { return n.Gateway.String() + "|" + n.GatewayMAC }

// Contains reports an address in the network's subnet, other than the
// subnet's own network and broadcast addresses.
func (n Network) Contains(a netip.Addr) bool {
	a = a.Unmap()
	if !a.Is4() || !n.Prefix.Contains(a) || !a.IsPrivate() {
		return false
	}
	base := n.Prefix.Masked().Addr()
	if a == base {
		return false
	}
	return a != broadcast(n.Prefix)
}

func broadcast(p netip.Prefix) netip.Addr {
	b := p.Masked().Addr().As4()
	bits := p.Bits()
	for i := 0; i < 4; i++ {
		for j := 0; j < 8; j++ {
			if i*8+j >= bits {
				b[i] |= 1 << (7 - j)
			}
		}
	}
	return netip.AddrFrom4(b)
}

// Neighbour is one entry of the system's neighbour table: an address and
// its hardware address.
type Neighbour struct {
	Addr netip.Addr
	MAC  string
}

// route is the default route as a system reports it.
type route struct {
	iface   string
	index   int
	gateway netip.Addr
}

// neighbourEntry is a neighbour-table entry with the interface it is on.
type neighbourEntry struct {
	Neighbour
	iface string
	index int
}

// Current is the network the computer is on and the neighbours the system
// already knows on it. Nothing is sent: the default route and the neighbour
// table are read from the system, the interface's address from the
// standard library.
func Current() (Network, []Neighbour, error) {
	r, entries, err := readSystem()
	if err != nil {
		return Network{}, nil, err
	}
	ifc, err := findInterface(r)
	if err != nil {
		return Network{}, nil, fmt.Errorf("%w: %v", ErrNoNetwork, err)
	}
	addrs, err := ifc.Addrs()
	if err != nil {
		return Network{}, nil, fmt.Errorf("%w: %v", ErrNoNetwork, err)
	}
	return networkFrom(r, ifc.Name, ifc.Index, addrs, entries)
}

func findInterface(r route) (*net.Interface, error) {
	if r.iface != "" {
		return net.InterfaceByName(r.iface)
	}
	return net.InterfaceByIndex(r.index)
}

// networkFrom puts together the default route, the interface's addresses
// and the neighbour table: the IPv4 subnet the gateway is in, and the
// neighbours on that interface and subnet.
func networkFrom(r route, iface string, index int, addrs []net.Addr, entries []neighbourEntry) (Network, []Neighbour, error) {
	n := Network{Interface: iface, Index: index, Gateway: r.gateway}
	for _, a := range addrs {
		ipn, ok := a.(*net.IPNet)
		if !ok {
			continue
		}
		ip, ok := netip.AddrFromSlice(ipn.IP)
		if !ok || !ip.Unmap().Is4() {
			continue
		}
		ones, _ := ipn.Mask.Size()
		p := netip.PrefixFrom(ip.Unmap(), ones)
		if p.Contains(r.gateway) {
			n.Address, n.Prefix = ip.Unmap(), p.Masked()
			break
		}
	}
	if !n.Address.IsValid() {
		return Network{}, nil, fmt.Errorf("%w: no address of %s holds the gateway %s", ErrNoNetwork, iface, r.gateway)
	}
	var out []Neighbour
	seen := map[netip.Addr]bool{}
	for _, e := range entries {
		if (e.iface != "" && e.iface != iface) || (e.iface == "" && e.index != index) {
			continue
		}
		if e.Addr == r.gateway {
			n.GatewayMAC = e.MAC
		}
		if !n.Contains(e.Addr) || seen[e.Addr] {
			continue
		}
		seen[e.Addr] = true
		out = append(out, e.Neighbour)
	}
	if n.GatewayMAC == "" {
		return Network{}, nil, fmt.Errorf("%w: the gateway %s is not in the neighbour table", ErrNoNetwork, r.gateway)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Addr.Less(out[j].Addr) })
	return n, out, nil
}

// normMAC is a hardware address in lowercase, colon-separated; "" for an
// empty, all-zero or malformed one.
func normMAC(b []byte) string {
	if len(b) != 6 {
		return ""
	}
	zero := true
	parts := make([]string, 6)
	for i, c := range b {
		if c != 0 {
			zero = false
		}
		parts[i] = fmt.Sprintf("%02x", c)
	}
	if zero {
		return ""
	}
	return strings.Join(parts, ":")
}

func parseMAC(s string) string {
	hw, err := net.ParseMAC(s)
	if err != nil {
		return ""
	}
	return normMAC(hw)
}

// NetworkFor builds a Network from its parts written as text: this
// computer's address with its prefix length ("192.168.1.10/24"), the
// gateway and its hardware address. The command's tests use it to describe
// a network without importing the network packages themselves.
func NetworkFor(iface, addrWithPrefix, gateway, gatewayMAC string) (Network, error) {
	p, err := netip.ParsePrefix(addrWithPrefix)
	if err != nil {
		return Network{}, fmt.Errorf("%w: %v", ErrNoNetwork, err)
	}
	gw, err := netip.ParseAddr(gateway)
	if err != nil {
		return Network{}, fmt.Errorf("%w: %v", ErrNoNetwork, err)
	}
	n := Network{Interface: iface, Address: p.Addr(), Prefix: p, Gateway: gw, GatewayMAC: parseMAC(gatewayMAC)}
	if !n.Address.Is4() || n.GatewayMAC == "" || !n.Contains(gw) {
		return Network{}, ErrNoNetwork
	}
	return n, nil
}
