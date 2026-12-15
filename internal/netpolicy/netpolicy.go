// Package netpolicy classifies where a request comes from, by the TCP peer
// address. Headers such as X-Forwarded-For only ever make a request count
// as from farther away, never the other way.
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
//
// A program that passes requests on, here or on another computer at home
// or on the tailnet, connects for clients that may be anywhere: a request
// it passed on counts as from the internet, save Tailscale serve on this
// computer passing on a tailnet member's.
func Classify(remoteAddr, localAddr string, header http.Header) Origin {
	o := peer(remoteAddr, localAddr)
	switch {
	case o == Public || header == nil:
		return o
	case o == Loopback:
		return passedOn(header)
	case forwarded(header):
		return Public
	default:
		return o
	}
}

// peer is the origin of the TCP peer alone.
func peer(remoteAddr, localAddr string) Origin {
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

// forwardHeaders are what a program that passes requests on adds: a
// reverse proxy, cloudflared, Tailscale serve or Funnel. Cloudflare's own
// marks are among them: a site's rules can strip the visitor's address
// before cloudflared, but not Cdn-Loop.
var forwardHeaders = []string{"Forwarded", "X-Forwarded-For", "X-Forwarded-Host", "X-Real-Ip",
	"Cf-Connecting-Ip", "Cdn-Loop", "Cf-Ray", "Cf-Visitor", "Tailscale-Funnel-Request"}

func forwarded(header http.Header) bool {
	for _, k := range forwardHeaders {
		if len(header.Values(k)) > 0 {
			return true
		}
	}
	return false
}

// passedOn is the origin of a request from this computer: a program here
// that passes requests on connects from it too, for clients elsewhere.
// Tailscale serve marks a tailnet member's request with who they are, a
// header it removes from what clients send, and their Tailscale address;
// anything else passed on, Funnel included, counts as from the internet.
// Each header is taken only when sent once, so one a client added cannot
// stand beside the one serve did.
func passedOn(header http.Header) Origin {
	if one(header, "Tailscale-User-Login") != "" && len(header.Values("Tailscale-Funnel-Request")) == 0 &&
		len(header.Values("Forwarded")) == 0 && len(header.Values("X-Real-Ip")) == 0 && len(header.Values("Cf-Connecting-Ip")) == 0 {
		if a, err := netip.ParseAddr(one(header, "X-Forwarded-For")); err == nil && tailscale(a.Unmap()) {
			return Tailscale
		}
	}
	if forwarded(header) {
		return Public
	}
	return Loopback
}

// ClientIP is the address a request is counted by, as in lockouts: the
// TCP peer's, but for a request a program here or elsewhere at home passed
// on from the internet (cloudflared, Funnel), whose peer is that program
// for every client alike, the last X-Forwarded-For entry: the one that
// program, or Cloudflare before it, added. Headers a client sends itself
// (Cf-Connecting-Ip, earlier entries) are not taken: through Funnel they
// arrive as sent, and a fresh made-up address each try would slip any
// lock.
func ClientIP(remoteAddr, localAddr string, header http.Header) string {
	ip, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		ip = remoteAddr
	}
	if peer(remoteAddr, localAddr) == Public || Classify(remoteAddr, localAddr, header) != Public {
		return ip
	}
	if xff := header.Values("X-Forwarded-For"); len(xff) > 0 {
		hops := strings.Split(xff[len(xff)-1], ",")
		if a, err := netip.ParseAddr(strings.TrimSpace(hops[len(hops)-1])); err == nil {
			return a.Unmap().String()
		}
	}
	return ip
}

// one is the header k when it was sent exactly once, else "".
func one(header http.Header, k string) string {
	if v := header.Values(k); len(v) == 1 {
		return v[0]
	}
	return ""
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

// AddressKey is what wrong passwords and connections are counted by for a
// client at ip: the address, or for IPv6 its /56. A home or a rented server
// gets a /56 or more; counted by /64, one guesser would have hundreds of
// fresh starts.
func AddressKey(ip string) string {
	a, err := netip.ParseAddr(ip)
	if err != nil || a.Unmap().Is4() {
		return ip
	}
	p, _ := a.Prefix(56)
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
