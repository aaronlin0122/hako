package app

import (
	"net"
	"sync"

	"github.com/aaronlin0122/hako/internal/netpolicy"
)

// perAddressConns is how many connections one address on the internet may
// hold open on the public port: a home behind one address with a few
// browsers fits, and one client that opens connections and never reads
// cannot take the server's goroutines and sockets for itself. A tunnel at
// home (cloudflared) connects for every visitor alike, so connections from
// home count only toward publicConns.
const perAddressConns = 64

// publicConns is how many connections the public port holds open in all:
// an IPv6 client can hold many addresses, a /48 hundreds of /56s.
const publicConns = 1024

// addressLimit closes a connection from an address on the internet that
// already holds max, and any while total are open.
type addressLimit struct {
	net.Listener
	max, total int
	// fromInternet reports whether a connection counts toward its
	// address's max.
	fromInternet func(net.Conn) bool

	mu   sync.Mutex
	open map[string]int
	all  int
}

func limitPerAddress(l net.Listener, max, total int) net.Listener {
	return &addressLimit{Listener: l, max: max, total: total, open: map[string]int{}, fromInternet: func(c net.Conn) bool {
		return netpolicy.Classify(c.RemoteAddr().String(), c.LocalAddr().String(), nil) == netpolicy.Public
	}}
}

func (l *addressLimit) Accept() (net.Conn, error) {
	for {
		c, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		// "" for a connection from home, which counts only in all.
		var key string
		if l.fromInternet(c) {
			key = c.RemoteAddr().String()
			if host, _, err := net.SplitHostPort(key); err == nil {
				key = netpolicy.AddressKey(host)
			}
		}
		l.mu.Lock()
		full := (key != "" && l.open[key] >= l.max) || l.all >= l.total
		if !full {
			if key != "" {
				l.open[key]++
			}
			l.all++
		}
		l.mu.Unlock()
		if full {
			c.Close()
			continue
		}
		return &limitedConn{Conn: c, release: func() { l.release(key) }}, nil
	}
}

func (l *addressLimit) release(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.all--
	if key == "" {
		return
	}
	if l.open[key]--; l.open[key] <= 0 {
		delete(l.open, key)
	}
}

type limitedConn struct {
	net.Conn
	once    sync.Once
	release func()
}

func (c *limitedConn) Close() error {
	err := c.Conn.Close()
	c.once.Do(c.release)
	return err
}
