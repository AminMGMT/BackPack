package l3

import (
	"crypto/hmac"
	"crypto/sha256"
	"hash"
	"net"
	"sync"
	"time"
)

// The error-correction framing sits outside the tunnel's encryption, so a
// forged shard can take the place of a real one in its group and spoil what
// the parity would have rebuilt. fec_auth puts a tag on every frame: this
// carrier sits under the FEC layer, signs what goes out and drops what does
// not carry the other end's tag.

const shardTagLen = 16

type shardAuth struct {
	below DatagramCarrier

	sendMu   sync.Mutex
	sendMAC  hash.Hash
	sendTag  [sha256.Size]byte
	sendBufs [][]byte

	recvMu  sync.Mutex
	recvMAC hash.Hash
	recvTag [sha256.Size]byte
	scratch []byte
}

// newShardAuth signs with a key per direction, so a frame cannot be sent back
// to whoever made it.
func newShardAuth(below DatagramCarrier, token string, dial bool) DatagramCarrier {
	toListener := sha256.Sum256([]byte("backpack l3 fec auth v1 dial\x00" + token))
	toDialer := sha256.Sum256([]byte("backpack l3 fec auth v1 listen\x00" + token))
	send, recv := toDialer, toListener
	if dial {
		send, recv = toListener, toDialer
	}
	a := &shardAuth{below: below, sendMAC: hmac.New(sha256.New, send[:]), recvMAC: hmac.New(sha256.New, recv[:])}
	if br, ok := below.(batchReader); ok {
		if bw, ok := below.(batchWriter); ok {
			return &shardAuthBatch{shardAuth: a, br: br, bw: bw}
		}
	}
	return a
}

// sign writes frame and its tag into dst. The caller holds sendMu.
func (a *shardAuth) sign(dst, frame []byte) []byte {
	a.sendMAC.Reset()
	a.sendMAC.Write(frame)
	tag := a.sendMAC.Sum(a.sendTag[:0])
	return append(append(dst[:0], frame...), tag[:shardTagLen]...)
}

// verify returns the frame inside signed, if the tag is the other end's.
func (a *shardAuth) verify(signed []byte) ([]byte, bool) {
	n := len(signed) - shardTagLen
	if n < 0 {
		return nil, false
	}
	a.recvMAC.Reset()
	a.recvMAC.Write(signed[:n])
	tag := a.recvMAC.Sum(a.recvTag[:0])
	return signed[:n], hmac.Equal(tag[:shardTagLen], signed[n:])
}

func (a *shardAuth) WriteTo(p []byte, addr net.Addr) (int, error) {
	a.sendMu.Lock()
	defer a.sendMu.Unlock()
	if len(a.sendBufs) == 0 {
		a.sendBufs = make([][]byte, 1)
	}
	a.sendBufs[0] = a.sign(a.sendBufs[0], p)
	n, err := a.below.WriteTo(a.sendBufs[0], addr)
	if err != nil {
		return 0, err
	}
	return min(n, len(p)), nil
}

func (a *shardAuth) ReadFrom(p []byte) (int, net.Addr, error) {
	a.recvMu.Lock()
	defer a.recvMu.Unlock()
	if need := len(p) + shardTagLen; cap(a.scratch) < need {
		a.scratch = make([]byte, need)
	}
	buf := a.scratch[:len(p)+shardTagLen]
	for {
		n, addr, err := a.below.ReadFrom(buf)
		if err != nil {
			return 0, nil, err
		}
		if frame, ok := a.verify(buf[:n]); ok {
			return copy(p, frame), addr, nil
		}
	}
}

func (a *shardAuth) Overhead() int                      { return a.below.Overhead() + shardTagLen }
func (a *shardAuth) CarrierName() string                { return a.below.CarrierName() + "+auth" }
func (a *shardAuth) Close() error                       { return a.below.Close() }
func (a *shardAuth) LocalAddr() net.Addr                { return a.below.LocalAddr() }
func (a *shardAuth) SetDeadline(t time.Time) error      { return a.below.SetDeadline(t) }
func (a *shardAuth) SetReadDeadline(t time.Time) error  { return a.below.SetReadDeadline(t) }
func (a *shardAuth) SetWriteDeadline(t time.Time) error { return a.below.SetWriteDeadline(t) }

// shardAuthBatch keeps the carrier's batched reads and writes.
type shardAuthBatch struct {
	*shardAuth
	br     batchReader
	bw     batchWriter
	rbufs  [][]byte
	rsizes []int
	rfroms []net.Addr
}

func (a *shardAuthBatch) WriteBatch(bufs [][]byte, to net.Addr) (int, error) {
	a.sendMu.Lock()
	defer a.sendMu.Unlock()
	for len(a.sendBufs) < len(bufs) {
		a.sendBufs = append(a.sendBufs, nil)
	}
	for i, frame := range bufs {
		a.sendBufs[i] = a.sign(a.sendBufs[i], frame)
	}
	return a.bw.WriteBatch(a.sendBufs[:len(bufs)], to)
}

func (a *shardAuthBatch) ReadBatch(bufs [][]byte, sizes []int, froms []net.Addr) (int, error) {
	a.recvMu.Lock()
	defer a.recvMu.Unlock()
	for len(a.rbufs) < len(bufs) {
		a.rbufs = append(a.rbufs, nil)
		a.rsizes = append(a.rsizes, 0)
		a.rfroms = append(a.rfroms, nil)
	}
	for i := range bufs {
		if need := len(bufs[i]) + shardTagLen; cap(a.rbufs[i]) < need {
			a.rbufs[i] = make([]byte, need)
		}
		a.rbufs[i] = a.rbufs[i][:len(bufs[i])+shardTagLen]
	}
	for {
		got, err := a.br.ReadBatch(a.rbufs[:len(bufs)], a.rsizes[:len(bufs)], a.rfroms[:len(bufs)])
		if err != nil {
			return 0, err
		}
		out := 0
		for i := range got {
			if frame, ok := a.verify(a.rbufs[i][:a.rsizes[i]]); ok {
				sizes[out], froms[out] = copy(bufs[out], frame), a.rfroms[i]
				out++
			}
		}
		if out > 0 {
			return out, nil
		}
	}
}
