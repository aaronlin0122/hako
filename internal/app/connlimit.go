package app

import (
	"net"
	"sync"

	"github.com/aaronlin0122/hako/internal/netpolicy"
)

// perAddressConns is how many connections one address on the internet may
// hold open on the public port: a home behind one address with a few
// browsers fits, and one client that opens connections and never reads
// cannot take the server's goroutines and sockets for itself.
const perAddressConns = 64

// addressLimit closes a connection from an address that already holds max.
type addressLimit struct {
	net.Listener
	max int

	mu   sync.Mutex
	open map[string]int
}

func limitPerAddress(l net.Listener, max int) net.Listener {
	return &addressLimit{Listener: l, max: max, open: map[string]int{}}
}

func (l *addressLimit) Accept() (net.Conn, error) {
	for {
		c, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		key := c.RemoteAddr().String()
		if host, _, err := net.SplitHostPort(key); err == nil {
			key = netpolicy.AddressKey(host)
		}
		l.mu.Lock()
		full := l.open[key] >= l.max
		if !full {
			l.open[key]++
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
