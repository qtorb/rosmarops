package localscan

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"reflect"
	"testing"
	"time"
)

// stubMulticast makes openMulticast refuse the methods in fail, in the order
// Scan opens them (mDNS first, then SSDP), and open a loopback socket that
// never reaches a network for the others.
func stubMulticast(t *testing.T, fail ...bool) {
	t.Helper()
	oldOpen, oldRefresh := openMulticast, refreshNeighbours
	t.Cleanup(func() { openMulticast, refreshNeighbours = oldOpen, oldRefresh })
	refreshNeighbours = func(Network) []Neighbour { return nil }
	call := 0
	openMulticast = func(context.Context, netip.Addr) (*net.UDPConn, error) {
		i := call
		call++
		if i < len(fail) && fail[i] {
			return nil, errors.New("cannot fix the outgoing interface")
		}
		return net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	}
}

func TestScanSkipsBothMethodsWhenTheInterfaceCannotBeFixed(t *testing.T) {
	stubMulticast(t, true, true)
	n := homeNet()
	nb := []Neighbour{{Addr: netip.MustParseAddr("192.168.1.20"), MAC: "aa:bb:cc:00:00:20"}}
	inv, err := Scan(context.Background(), n, nb)
	if err != nil {
		t.Fatalf("err = %v; the neighbour table must still be kept", err)
	}
	if want := []string{MethodMDNS, MethodSSDP}; !reflect.DeepEqual(inv.NotRead, want) {
		t.Fatalf("NotRead = %v, want %v", inv.NotRead, want)
	}
	if inv.Sends != 0 {
		t.Fatalf("Sends = %d, want 0", inv.Sends)
	}
	if len(inv.Devices) != 1 || inv.Devices[0].Address != nb[0].Addr {
		t.Fatalf("Devices = %+v", inv.Devices)
	}
}

func TestScanSkipsOnlyTheMethodThatCannotBeFixed(t *testing.T) {
	stubMulticast(t, true, false)
	// An expired context: the SSDP socket opens but nothing is sent.
	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()
	inv, err := Scan(ctx, homeNet(), nil)
	if err != nil {
		t.Fatalf("err = %v", err)
	}
	if want := []string{MethodMDNS}; !reflect.DeepEqual(inv.NotRead, want) {
		t.Fatalf("NotRead = %v, want %v", inv.NotRead, want)
	}
	if !inv.Incomplete || inv.Sends != 0 {
		t.Fatalf("Incomplete = %v, Sends = %d", inv.Incomplete, inv.Sends)
	}
}
