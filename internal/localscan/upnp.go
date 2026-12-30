package localscan

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
)

// Errors of the UPnP description read. Each is a reason not to connect, or
// to stop reading, and each has its own test.
var (
	errUPnPURL      = errors.New("upnp description: not a plain http address")
	errUPnPOutside  = errors.New("upnp description: address outside this network")
	errUPnPRedirect = errors.New("upnp description: redirect refused")
	errUPnPTooLarge = errors.New("upnp description: larger than the limit")
)

// inNetwork is Network.Contains; the tests point it at a loopback server,
// the only address a test can serve a description from without a network.
var inNetwork = Network.Contains

// upnpDevice is what a UPnP description says about its device.
type upnpDevice struct {
	FriendlyName string `xml:"device>friendlyName"`
	Manufacturer string `xml:"device>manufacturer"`
	ModelName    string `xml:"device>modelName"`
	ModelNumber  string `xml:"device>modelNumber"`
}

// upnpTarget checks a LOCATION before anything is sent to it: plain http, no
// user name or password, an IP address written as such (a name would need a
// DNS lookup, which may leave the network), and an address inside this
// network. It returns the address to connect to.
func upnpTarget(n Network, location string) (netip.AddrPort, error) {
	u, err := url.Parse(location)
	if err != nil || u.Scheme != "http" || u.User != nil || u.Host == "" || u.Opaque != "" {
		return netip.AddrPort{}, errUPnPURL
	}
	host, port := u.Hostname(), u.Port()
	if port == "" {
		port = "80"
	}
	ap, err := netip.ParseAddrPort(net.JoinHostPort(host, port))
	if err != nil {
		return netip.AddrPort{}, errUPnPURL
	}
	if !inNetwork(n, ap.Addr().Unmap()) {
		return netip.AddrPort{}, errUPnPOutside
	}
	return netip.AddrPortFrom(ap.Addr().Unmap(), ap.Port()), nil
}

// upnpClient reads descriptions with no proxy, no redirects, no cookies, no
// kept connections and a 3-second limit; every connection is checked again
// against the network at dial time and counted as one send.
func upnpClient(n Network, p *pacer) *http.Client {
	dialer := &net.Dialer{
		Timeout:   UPnPTimeout,
		LocalAddr: &net.TCPAddr{IP: n.Address.AsSlice()},
	}
	tr := &http.Transport{
		Proxy: nil,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			ap, err := netip.ParseAddrPort(addr)
			if err != nil || network != "tcp" && network != "tcp4" {
				return nil, errUPnPURL
			}
			if !inNetwork(n, ap.Addr().Unmap()) {
				return nil, errUPnPOutside
			}
			// The connection is the send: it is timed once it has been made.
			var conn net.Conn
			err = p.send(ctx, func() error {
				var err error
				conn, err = dialer.DialContext(ctx, "tcp4", addr)
				return err
			})
			return conn, err
		},
		DisableKeepAlives:      true,
		DisableCompression:     true,
		MaxResponseHeaderBytes: 16 << 10,
		ResponseHeaderTimeout:  UPnPTimeout,
		ForceAttemptHTTP2:      false,
		TLSNextProto:           nil,
	}
	return &http.Client{
		Transport: tr,
		Timeout:   UPnPTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return errUPnPRedirect
		},
	}
}

// readUPnP makes the one GET for a device's description, without
// credentials, and reads at most UPnPMaxBytes of it.
func readUPnP(ctx context.Context, c *http.Client, n Network, location string) (upnpDevice, error) {
	target, err := upnpTarget(n, location)
	if err != nil {
		return upnpDevice{}, err
	}
	u, _ := url.Parse(location)
	u.Host = target.String()
	ctx, cancel := context.WithTimeout(ctx, UPnPTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return upnpDevice{}, fmt.Errorf("upnp description: %w", err)
	}
	req.Header.Set("User-Agent", "RosmarOps")
	resp, err := c.Do(req)
	if err != nil {
		if errors.Is(err, errUPnPRedirect) {
			return upnpDevice{}, errUPnPRedirect
		}
		if errors.Is(err, errUPnPOutside) {
			return upnpDevice{}, errUPnPOutside
		}
		return upnpDevice{}, fmt.Errorf("upnp description: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return upnpDevice{}, fmt.Errorf("upnp description: status %d", resp.StatusCode)
	}
	if resp.ContentLength > UPnPMaxBytes {
		return upnpDevice{}, errUPnPTooLarge
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, UPnPMaxBytes+1))
	if err != nil {
		return upnpDevice{}, fmt.Errorf("upnp description: %w", err)
	}
	if len(body) > UPnPMaxBytes {
		return upnpDevice{}, errUPnPTooLarge
	}
	var d upnpDevice
	if err := xml.Unmarshal(body, &d); err != nil {
		return upnpDevice{}, fmt.Errorf("upnp description: %w", err)
	}
	d.FriendlyName = clean(d.FriendlyName)
	d.Manufacturer = clean(d.Manufacturer)
	d.ModelName = clean(d.ModelName)
	d.ModelNumber = clean(d.ModelNumber)
	return d, nil
}

// clean keeps an announced text printable and short: it came from a device
// on the network and is shown in a console and stored.
func clean(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r < 0xa0) {
			return -1
		}
		return r
	}, s)
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > 80 {
		s = string(r[:80])
	}
	return s
}
