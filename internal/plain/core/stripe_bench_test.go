package core

import (
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/backpack/backpack/config"
	"github.com/sirupsen/logrus"
	"github.com/xtaci/smux"
)

// TestStripeOneDownload measures one download over one tunnel connection,
// plain or striped, between two network namespaces: run by hand, one side in
// each, with STRIPE_BENCH=iran or kharej, STRIPE_ADDR the Iran address,
// STRIPE_N the sockets (0 for one plain socket) and STRIPE_SECONDS how long.
func TestStripeOneDownload(t *testing.T) {
	role := os.Getenv("STRIPE_BENCH")
	if role == "" {
		t.Skip("run by hand between two namespaces")
	}
	n, _ := strconv.Atoi(os.Getenv("STRIPE_N"))
	if v := os.Getenv("STRIPE_LOWAT"); v != "" {
		stripeLowat, _ = strconv.Atoi(v)
	}
	secs, _ := strconv.Atoi(os.Getenv("STRIPE_SECONDS"))
	addr := os.Getenv("STRIPE_ADDR")
	speed := config.SpeedConfig{}
	if n > 0 {
		speed = config.SpeedConfig{Speed: config.SpeedStripe, StripeConns: n}
	}
	layer := NewLayer(config.EncryptionConfig{}, "bench-token").WithStripe(speed)
	logger := logrus.New()
	logger.SetOutput(io.Discard)
	if role == "iran" {
		raw, err := net.Listen("tcp", addr)
		if err != nil {
			t.Fatal(err)
		}
		ln := layer.Listener(raw, logger)
		c, err := ln.Accept()
		if err != nil {
			t.Fatal(err)
		}
		if k, _ := strconv.Atoi(os.Getenv("STRIPE_SMUX")); k > 0 {
			benchSmuxIran(t, c, k, secs)
			return
		}
		buf := make([]byte, 64<<10)
		deadline := time.Now().Add(time.Duration(secs) * time.Second)
		for time.Now().Before(deadline) {
			if _, err := c.Write(buf); err != nil {
				t.Fatal(err)
			}
		}
		c.Close()
		time.Sleep(time.Second)
		return
	}
	conns, err := layer.Pool(addr, func(a string) (net.Conn, error) { return net.Dial("tcp", a) })
	if err != nil {
		t.Fatal(err)
	}
	c := conns[0]
	if k, _ := strconv.Atoi(os.Getenv("STRIPE_SMUX")); k > 0 {
		benchSmuxKharej(t, c, n, k)
		return
	}
	buf := make([]byte, 64<<10)
	var total int64
	start := time.Now()
	var first time.Time
	for {
		k, err := c.Read(buf)
		if k > 0 && first.IsZero() {
			first = time.Now()
		}
		total += int64(k)
		if err != nil {
			break
		}
	}
	d := time.Since(first)
	fmt.Printf("STRIPE_N=%d: %d MB in %.1fs = %.1f Mbit/s (first byte after %v)\n", n, total>>20, d.Seconds(),
		float64(total)*8/d.Seconds()/1e6, first.Sub(start).Round(time.Millisecond))
}

// The engine's smux settings (tcpmux, Turbo).
func benchSmuxConfig() *smux.Config {
	return &smux.Config{Version: 1, KeepAliveInterval: 20 * time.Second, KeepAliveTimeout: 40 * time.Second,
		MaxFrameSize: 32768, MaxReceiveBuffer: 4 << 20, MaxStreamBuffer: 64 << 10}
}

// benchSmuxIran is the bench's Iran side under smux: k streams, each written
// to for secs, as tcpmux's server opens them.
func benchSmuxIran(t *testing.T, c net.Conn, k, secs int) {
	sess, err := smux.Client(c, benchSmuxConfig())
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(time.Duration(secs) * time.Second)
	done := make(chan struct{}, k)
	for range k {
		go func() {
			defer func() { done <- struct{}{} }()
			st, err := sess.OpenStream()
			if err != nil {
				return
			}
			buf := make([]byte, 16<<10) // the relay's reads
			for time.Now().Before(deadline) {
				if _, err := st.Write(buf); err != nil {
					return
				}
			}
			st.Close()
		}()
	}
	for range k {
		<-done
	}
	time.Sleep(time.Second)
	sess.Close()
}

func benchSmuxKharej(t *testing.T, c net.Conn, n, k int) {
	sess, err := smux.Server(c, benchSmuxConfig())
	if err != nil {
		t.Fatal(err)
	}
	var total atomic64
	var first time.Time
	start := time.Now()
	done := make(chan struct{}, k)
	for range k {
		st, err := sess.AcceptStream()
		if err != nil {
			t.Fatal(err)
		}
		if first.IsZero() {
			first = time.Now()
		}
		go func() {
			buf := make([]byte, 16<<10)
			for {
				r, err := st.Read(buf)
				total.add(int64(r))
				if err != nil {
					break
				}
			}
			done <- struct{}{}
		}()
	}
	for range k {
		<-done
	}
	d := time.Since(first)
	fmt.Printf("STRIPE_N=%d smux streams=%d: %d MB in %.1fs = %.1f Mbit/s (first stream after %v)\n", n, k, total.load()>>20, d.Seconds(),
		float64(total.load())*8/d.Seconds()/1e6, first.Sub(start).Round(time.Millisecond))
}

type atomic64 struct{ v atomic.Int64 }

func (a *atomic64) add(n int64) { a.v.Add(n) }
func (a *atomic64) load() int64 { return a.v.Load() }
