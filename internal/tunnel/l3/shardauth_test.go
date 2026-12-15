package l3

import (
	"bytes"
	"net"
	"testing"
	"time"
)

func udpPair(t *testing.T) (*net.UDPConn, *net.UDPConn) {
	t.Helper()
	listen := func() *net.UDPConn {
		c, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { c.Close() })
		return c
	}
	return listen(), listen()
}

// plainCarrier is a UDP socket as a carrier, with no batching.
type plainCarrier struct{ *net.UDPConn }

func (plainCarrier) Overhead() int       { return 28 }
func (plainCarrier) CarrierName() string { return "test" }

func TestShardAuthPassesOnlyTheOtherEndsFrames(t *testing.T) {
	a, b := udpPair(t)
	dial := newShardAuth(plainCarrier{a}, "token", true)
	listen := newShardAuth(plainCarrier{b}, "token", false)
	stranger := newShardAuth(plainCarrier{a}, "another token", true)
	back := newShardAuth(plainCarrier{a}, "token", false) // the listener's own key

	read := func() []byte {
		_ = listen.SetReadDeadline(time.Now().Add(2 * time.Second))
		buf := make([]byte, 2048)
		n, _, err := listen.ReadFrom(buf)
		if err != nil {
			t.Fatal(err)
		}
		return buf[:n]
	}
	to := b.LocalAddr()
	// Unsigned, signed with another token, and signed the wrong way round all
	// come first; only the real frame behind them is read.
	if _, err := a.WriteTo([]byte("forged"), to); err != nil {
		t.Fatal(err)
	}
	for _, c := range []DatagramCarrier{stranger, back, dial} {
		if _, err := c.WriteTo([]byte("hello "+c.CarrierName()), to); err != nil {
			t.Fatal(err)
		}
	}
	if got := read(); !bytes.Equal(got, []byte("hello test+auth")) {
		t.Fatalf("read %q", got)
	}
	if extra := dial.Overhead() - 28; extra != shardTagLen {
		t.Fatalf("overhead grew by %d", extra)
	}
}

// Under it, the FEC layer works as it did.
func TestFECOverShardAuth(t *testing.T) {
	a, b := udpPair(t)
	cfg := FECConfig{Data: 4, Parity: 2, Auth: true}
	tx, err := newFECCarrier(newShardAuth(plainCarrier{a}, "token", true), cfg)
	if err != nil {
		t.Fatal(err)
	}
	rx, err := newFECCarrier(newShardAuth(plainCarrier{b}, "token", false), cfg)
	if err != nil {
		t.Fatal(err)
	}
	_ = rx.SetReadDeadline(time.Now().Add(3 * time.Second))
	for i := range 8 {
		want := bytes.Repeat([]byte{byte(i + 1)}, 200+i)
		if _, err := tx.WriteTo(want, b.LocalAddr()); err != nil {
			t.Fatal(err)
		}
		buf := make([]byte, 2048)
		n, _, err := rx.ReadFrom(buf)
		if err != nil || !bytes.Equal(buf[:n], want) {
			t.Fatalf("datagram %d: %d bytes, %v", i, n, err)
		}
	}
}

func TestFECAuthNeedsFEC(t *testing.T) {
	if err := (FECConfig{Auth: true}).Validate(); err == nil {
		t.Fatal("fec_auth without fec_data and fec_parity was accepted")
	}
}
