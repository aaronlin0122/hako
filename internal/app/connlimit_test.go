package app

import (
	"net"
	"testing"
	"time"
)

func TestLimitPerAddress(t *testing.T) {
	inner, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	l := limitPerAddress(inner, 2, 100)
	defer l.Close()
	// Loopback stands in for an address on the internet.
	l.(*addressLimit).fromInternet = func(net.Conn) bool { return true }
	accepted := make(chan net.Conn, 4)
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			accepted <- c
		}
	}()
	dial := func() net.Conn {
		c, err := net.Dial("tcp", inner.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	wait := func() net.Conn {
		select {
		case c := <-accepted:
			return c
		case <-time.After(time.Second):
			return nil
		}
	}
	a, b := dial(), dial()
	defer a.Close()
	defer b.Close()
	first, second := wait(), wait()
	if first == nil || second == nil {
		t.Fatal("the first two were not accepted")
	}
	third := dial()
	defer third.Close()
	if c := wait(); c != nil {
		t.Fatal("a third from the same address was accepted")
	}
	// The third was closed by the server.
	third.SetReadDeadline(time.Now().Add(time.Second))
	if _, err := third.Read(make([]byte, 1)); err == nil {
		t.Fatal("the third was left open")
	}
	first.Close()
	fourth := dial()
	defer fourth.Close()
	if c := wait(); c == nil {
		t.Fatal("not accepted after one closed")
	} else {
		c.Close()
	}
	second.Close()
}

// A tunnel at home connects for every visitor: it is held only to the total.
func TestLimitFromHome(t *testing.T) {
	inner, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	l := limitPerAddress(inner, 1, 3)
	defer l.Close()
	accepted := make(chan net.Conn, 4)
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			accepted <- c
		}
	}()
	for i := range 4 {
		c, err := net.Dial("tcp", inner.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		select {
		case got := <-accepted:
			defer got.Close()
			if i == 3 {
				t.Fatal("a fourth connection was accepted past the total")
			}
		case <-time.After(time.Second):
			if i < 3 {
				t.Fatalf("connection %d from home was not accepted", i+1)
			}
		}
	}
}

func TestLimitInAll(t *testing.T) {
	inner, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	l := limitPerAddress(inner, 2, 3)
	defer l.Close()
	accepted := make(chan net.Conn, 4)
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			accepted <- c
		}
	}()
	for i, from := range []string{"127.0.0.1", "127.0.0.2", "127.0.0.3", "127.0.0.4"} {
		d := net.Dialer{LocalAddr: &net.TCPAddr{IP: net.ParseIP(from)}}
		c, err := d.Dial("tcp", inner.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		select {
		case got := <-accepted:
			defer got.Close()
			if i == 3 {
				t.Fatal("a fourth connection was accepted past the total")
			}
		case <-time.After(time.Second):
			if i < 3 {
				t.Fatalf("connection %d from %s was not accepted", i+1, from)
			}
		}
	}
}
