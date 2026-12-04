// This Source Code Form is subject to the terms of the Mozilla Public
// License, v. 2.0. If a copy of the MPL was not distributed with this
// file, You can obtain one at https://mozilla.org/MPL/2.0/.
//
// The packed Sudoku byte layout and its stream encoder and decoder are
// ported from Xray-core's transport/internet/finalmask/sudoku (MPL-2.0),
// https://github.com/XTLS/Xray-core. Changes: one layout (ASCII), packed in
// both directions, and the wrapper below.

package core

import (
	"bufio"
	crand "crypto/rand"
	"errors"
	"io"
	"math/bits"
	"math/rand/v2"
	"net"
	"slices"
	"sync"
)

// Sudoku is an appearance, not a cipher: it rewrites every byte of a stream
// as printable ASCII, six bits to a character, with random spaces and
// punctuation between them. A classifier that flags traffic because it looks
// fully encrypted — the bytes uniformly random, most of them unprintable —
// sees text instead. It runs outside Stealth (encryption = "sudoku" is
// Sudoku(Stealth(data))), which is what keeps the stream secret.
//
// Each character of data is 0x40–0x7e, or '\n' standing for 0x7f; anything
// from 0x20 to 0x3e is padding, which the reader skips; and '?' (0x3f) ends a
// write whose bits did not fill the last character, so the reader drops the
// leftover bits. Four bytes of data take a little over five and a third on
// the wire.

const (
	sudokuMarker   = 0x3f // ends a write: drop the bits held over
	sudokuChunk    = 16 << 10
	sudokuPadMin   = 2 // percent of characters followed by padding, per connection
	sudokuPadMax   = 8
	sudokuReadSize = 32 << 10
)

// sudokuGroup is the character for a six-bit group.
func sudokuGroup(g byte) byte {
	b := 0x40 | (g & 0x3f)
	if b == 0x7f {
		return '\n' // no DEL on the wire
	}
	return b
}

// sudokuEncoder turns writes into characters. Not safe for concurrent use.
type sudokuEncoder struct {
	a         *sudokuAlphabet
	rng       *rand.Rand
	padChance int
	untilPad  int // characters before the next padding
}

func newSudokuEncoder() *sudokuEncoder { return newSudokuEncoderFor(sudokuText) }

func newSudokuEncoderFor(a *sudokuAlphabet) *sudokuEncoder {
	var seed [32]byte
	_, _ = crand.Read(seed[:])
	rng := rand.New(rand.NewChaCha8(seed))
	return &sudokuEncoder{a: a, rng: rng, padChance: sudokuPadMin + rng.IntN(sudokuPadMax-sudokuPadMin+1)}
}

// pad adds padding before about padChance percent of the characters. The gap
// to the next one is drawn once, not a draw per character: the random source
// is the encoder's cost, and a gap uniform on [0, 200/padChance) has the
// same mean.
func (e *sudokuEncoder) pad(out []byte) []byte {
	if e.untilPad > 0 {
		e.untilPad--
		return out
	}
	e.untilPad = e.rng.IntN(200 / e.padChance)
	return append(out, e.a.pad[e.rng.IntN(len(e.a.pad))])
}

// sudokuAlphabet is what the characters are: the one for each six-bit
// group, the padding, the marker, and what each byte on the wire is — a
// group (0–63), padding, the marker, or not this alphabet at all.
type sudokuAlphabet struct {
	chars  [64]byte
	pad    []byte
	marker byte
	kinds  [256]int8
}

func newSudokuAlphabet(chars [64]byte, pad []byte, marker byte) *sudokuAlphabet {
	a := &sudokuAlphabet{chars: chars, pad: pad, marker: marker}
	for b := range a.kinds {
		a.kinds[b] = sudokuIsBad
	}
	for _, b := range pad {
		a.kinds[b] = sudokuIsPad
	}
	a.kinds[marker] = sudokuIsMarker
	for g, b := range chars {
		a.kinds[b] = int8(g)
	}
	return a
}

// sudokuText is Sudoku's own: data in 0x40–0x7e with '\n' for 0x7f, padding
// 0x20–0x3e, '?' the marker.
var sudokuText = func() *sudokuAlphabet {
	var chars [64]byte
	for g := range chars {
		chars[g] = sudokuGroup(byte(g))
	}
	var pad []byte
	for b := byte(0x20); b < sudokuMarker; b++ {
		pad = append(pad, b)
	}
	return newSudokuAlphabet(chars, pad, sudokuMarker)
}()

// sudokuEntropy is the binary layout, Chameleon's "entropy" cover: every
// byte on the wire has at most three bits set, where random bytes average
// four, and most of them are not printable. A classifier that flags a stream
// as fully encrypted by its bits per byte, or lets it through for looking
// like text, does neither. The data characters are the low-weight bytes
// outside the text layout's alphabet, topped up from inside it; the rest of
// the low-weight bytes are the marker and the padding.
var sudokuEntropy = func() *sudokuAlphabet {
	var outside, inside []byte
	for b := range 256 {
		if bits.OnesCount8(uint8(b)) > 3 {
			continue
		}
		if sudokuText.kinds[b] == sudokuIsBad {
			outside = append(outside, byte(b))
		} else {
			inside = append(inside, byte(b))
		}
	}
	var chars [64]byte
	n := copy(chars[:], outside)
	n += copy(chars[n:], inside)
	rest := inside[n-len(outside):]
	return newSudokuAlphabet(chars, rest[1:], rest[0])
}()

const (
	sudokuIsPad    = -1
	sudokuIsMarker = -2
	sudokuIsBad    = -3
)

// encode appends p as characters to out: three bytes to four characters,
// the last one or two bytes to two or three and the marker.
func (e *sudokuEncoder) encode(out, p []byte) []byte {
	out = slices.Grow(out, len(p)/3*4+8+len(p)*e.padChance/50)
	put := func(g uint32) {
		if e.untilPad > 0 {
			e.untilPad--
		} else {
			out = e.pad(out)
		}
		out = append(out, e.a.chars[g&0x3f])
	}
	i := 0
	for ; i+3 <= len(p); i += 3 {
		v := uint32(p[i])<<16 | uint32(p[i+1])<<8 | uint32(p[i+2])
		if e.untilPad >= 4 { // no padding among these four
			e.untilPad -= 4
			c := &e.a.chars
			out = append(out, c[v>>18&0x3f], c[v>>12&0x3f], c[v>>6&0x3f], c[v&0x3f])
			continue
		}
		put(v >> 18)
		put(v >> 12)
		put(v >> 6)
		put(v)
	}
	switch len(p) - i {
	case 1:
		v := uint32(p[i])
		put(v >> 2)
		put(v << 4)
		out = append(out, e.a.marker)
	case 2:
		v := uint32(p[i])<<8 | uint32(p[i+1])
		put(v >> 10)
		put(v >> 4)
		put(v << 2)
		out = append(out, e.a.marker)
	}
	return e.pad(out)
}

// sudokuDecoder turns characters back into bytes, across reads.
type sudokuDecoder struct {
	a        *sudokuAlphabet // nil is sudokuText
	bitBuf   uint32
	bitCount uint
}

var errSudokuByte = errors.New("sudoku: a byte that is neither data nor padding")

// decode appends what in carries to out.
func (d *sudokuDecoder) decode(out, in []byte) ([]byte, error) {
	out = slices.Grow(out, len(in)*3/4+1)
	a := d.a
	if a == nil {
		a = sudokuText
	}
	buf, n := d.bitBuf, d.bitCount
	for _, b := range in {
		switch k := a.kinds[b]; {
		case k >= 0:
			buf = buf<<6 | uint32(k)
			n += 6
			if n >= 8 {
				n -= 8
				out = append(out, byte(buf>>n))
				buf &= 1<<n - 1
			}
		case k == sudokuIsMarker:
			buf, n = 0, 0
		case k == sudokuIsBad:
			d.bitBuf, d.bitCount = buf, n
			return out, errSudokuByte
		}
	}
	d.bitBuf, d.bitCount = buf, n
	return out, nil
}

// sudokuConn is a connection whose bytes travel as Sudoku characters.
type sudokuConn struct {
	net.Conn

	rmu     sync.Mutex
	r       *bufio.Reader
	in      []byte
	pending []byte
	dec     sudokuDecoder

	wmu sync.Mutex
	enc *sudokuEncoder
	out []byte
}

func newSudokuConn(c net.Conn) *sudokuConn { return newSudokuConnWith(c, sudokuText) }

// newSudokuConnWith is a Sudoku connection in layout a.
func newSudokuConnWith(c net.Conn, a *sudokuAlphabet) *sudokuConn {
	return &sudokuConn{Conn: c, r: bufio.NewReaderSize(c, sudokuReadSize),
		in: make([]byte, sudokuReadSize), enc: newSudokuEncoderFor(a), dec: sudokuDecoder{a: a}}
}

func (s *sudokuConn) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	s.rmu.Lock()
	defer s.rmu.Unlock()
	for len(s.pending) == 0 {
		n, err := s.r.Read(s.in)
		if n > 0 {
			var derr error
			if s.pending, derr = s.dec.decode(s.pending[:0], s.in[:n]); derr != nil {
				return 0, derr
			}
		}
		if err != nil {
			if len(s.pending) > 0 {
				break
			}
			return 0, err
		}
	}
	n := copy(p, s.pending)
	s.pending = s.pending[:copy(s.pending, s.pending[n:])]
	return n, nil
}

func (s *sudokuConn) Write(p []byte) (int, error) {
	s.wmu.Lock()
	defer s.wmu.Unlock()
	written := 0
	for len(p) > 0 {
		chunk := p
		if len(chunk) > sudokuChunk {
			chunk = chunk[:sudokuChunk]
		}
		s.out = s.enc.encode(s.out[:0], chunk)
		if _, err := s.Conn.Write(s.out); err != nil {
			return written, err
		}
		written += len(chunk)
		p = p[len(chunk):]
	}
	return written, nil
}

// NetConn is the connection under the characters, for the socket options the
// engine sets (see Underlying).
func (s *sudokuConn) NetConn() net.Conn { return s.Conn }

// CloseWrite half-closes the connection under it, when that can.
func (s *sudokuConn) CloseWrite() error {
	if cw, ok := s.Conn.(interface{ CloseWrite() error }); ok {
		return cw.CloseWrite()
	}
	return errors.ErrUnsupported
}

var _ io.ReadWriter = (*sudokuConn)(nil)
