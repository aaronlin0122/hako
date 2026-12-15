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
	l := limitPerAddress(inner, 2)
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
