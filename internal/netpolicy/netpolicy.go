// Package netpolicy classifies where a request comes from. Only the TCP peer
// address is used: X-Forwarded-For and similar headers are never trusted.
package netpolicy

import (
	"context"
	"net"
	"net/http"
	"net/netip"
)

// Origin is the kind of network a client connects from.
type Origin string

const (
	Loopback  Origin = "loopback"  // this computer
	LAN       Origin = "lan"       // home network
	Tailscale Origin = "tailscale" // the owner's Tailscale network
	Public    Origin = "public"    // the internet
)

var (
	tailscaleV4 = netip.MustParsePrefix("100.64.0.0/10")
	tailscaleV6 = netip.MustParsePrefix("fd7a:115c:a1e0::/48")
)

// Classify returns the origin of a request from the "host:port" remote
// address, and the local one it came in on. Anything that cannot be parsed
// is treated as Public.
//
// Tailscale's addresses are also the ones internet providers use behind
// carrier-grade NAT, so one counts as Tailscale only when it came in on
// this computer's own Tailscale address.
func Classify(remoteAddr, localAddr string) Origin {
	ap, err := netip.ParseAddrPort(remoteAddr)
	if err != nil {
		return Public
	}
	ip := ap.Addr().Unmap()
	switch {
	case ip.IsLoopback():
		return Loopback
	case tailscale(ip):
		if local, err := netip.ParseAddrPort(localAddr); err == nil && tailscale(local.Addr().Unmap()) {
			return Tailscale
		}
		return Public
	case ip.IsPrivate(), ip.IsLinkLocalUnicast():
		return LAN
	default:
		return Public
	}
}

func tailscale(ip netip.Addr) bool { return tailscaleV4.Contains(ip) || tailscaleV6.Contains(ip) }

// LocalAddr is the address of this computer that a request came in on, from
// its context; "" when unknown.
func LocalAddr(ctx context.Context) string {
	if a, ok := ctx.Value(http.LocalAddrContextKey).(net.Addr); ok {
		return a.String()
	}
	return ""
}

// AddressKey is what wrong passwords are counted by for a client at ip: the
// address, or for IPv6 its /64, what one home or server gets.
func AddressKey(ip string) string {
	a, err := netip.ParseAddr(ip)
	if err != nil || a.Unmap().Is4() {
		return ip
	}
	p, _ := a.Prefix(64)
	return p.String()
}

// AllowsAdmin reports whether the admin area may be opened from this origin.
func (o Origin) AllowsAdmin() bool { return o != Public }

// HomeAddress is this computer's address on the home network: the one its
// way to the internet leaves from, else the first private IPv4 address of
// its interfaces; "" when it has none.
func HomeAddress() string {
	// Dialling UDP sends nothing; it only picks the route.
	if c, err := net.Dial("udp", "192.0.2.1:9"); err == nil {
		ap, err := netip.ParseAddrPort(c.LocalAddr().String())
		c.Close()
		if err == nil && ap.Addr().Unmap().Is4() && ap.Addr().Unmap().IsPrivate() {
			return ap.Addr().Unmap().String()
		}
	}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return ""
	}
	for _, a := range addrs {
		n, ok := a.(*net.IPNet)
		if !ok {
			continue
		}
		ip, ok := netip.AddrFromSlice(n.IP)
		if ok && ip.Unmap().Is4() && ip.Unmap().IsPrivate() {
			return ip.Unmap().String()
		}
	}
	return ""
}
