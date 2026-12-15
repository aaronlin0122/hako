// Package netpolicy classifies where a request comes from, by the TCP peer
// address. Headers such as X-Forwarded-For only ever make a request from
// this computer count as from farther away, never the other way.
package netpolicy

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"strings"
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
// address, the local one it came in on, and its headers (nil for none).
// Anything that cannot be parsed is treated as Public.
//
// Tailscale's addresses are also the ones internet providers use behind
// carrier-grade NAT, so one counts as Tailscale only when it came in on
// this computer's own Tailscale address.
func Classify(remoteAddr, localAddr string, header func(string) string) Origin {
	ap, err := netip.ParseAddrPort(remoteAddr)
	if err != nil {
		return Public
	}
	ip := ap.Addr().Unmap()
	switch {
	case ip.IsLoopback():
		if header != nil {
			return passedOn(header)
		}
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

// forwardHeaders are what a program that passes requests on adds: a
// reverse proxy, cloudflared, Tailscale serve or Funnel.
var forwardHeaders = []string{"Forwarded", "X-Forwarded-For", "X-Forwarded-Host", "X-Real-Ip", "Cf-Connecting-Ip", "Tailscale-Funnel-Request"}

// passedOn is the origin of a request from this computer: a program here
// that passes requests on connects from it too, for clients elsewhere.
// Tailscale serve marks a tailnet member's request with who they are, a
// header it removes from what clients send, and their Tailscale address;
// anything else passed on, Funnel included, counts as from the internet.
func passedOn(header func(string) string) Origin {
	if header("Tailscale-User-Login") != "" && header("Tailscale-Funnel-Request") == "" {
		if a, err := netip.ParseAddr(header("X-Forwarded-For")); err == nil && tailscale(a.Unmap()) &&
			header("Forwarded") == "" && header("X-Real-Ip") == "" && header("Cf-Connecting-Ip") == "" {
			return Tailscale
		}
	}
	for _, k := range forwardHeaders {
		if header(k) != "" {
			return Public
		}
	}
	return Loopback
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

// homeSuffixes end the names that only a home network, a computer itself
// or Tailscale gives out: no one outside can make one point somewhere.
var homeSuffixes = []string{".localhost", ".local", ".lan", ".home", ".home.arpa", ".internal", ".ts.net"}

// HomeHost reports whether host (a request's Host, with or without a port)
// is a name for this computer that only someone at home or on Tailscale
// uses: an address, localhost, a computer's name with no dots, or a name
// under one of homeSuffixes. A page on the internet can only get a browser
// to send its own name, which is none of these.
func HomeHost(host string) bool {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.TrimSuffix(strings.ToLower(strings.Trim(host, "[]")), ".")
	if host == "" {
		return false
	}
	if _, err := netip.ParseAddr(host); err == nil {
		return true
	}
	if host == "localhost" || !strings.Contains(host, ".") {
		return true
	}
	for _, suffix := range homeSuffixes {
		if strings.HasSuffix(host, suffix) {
			return true
		}
	}
	return false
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
