package network

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

// noiseFrameReader reads a record layer's length-prefixed records and keeps
// its place across errors. A read deadline can expire with half a header or
// half a record already taken off the socket; dropping those bytes would make
// the next read take payload for a length and lose the stream, so the next
// call carries on where this one stopped.
type noiseFrameReader struct {
	header  [noiseLenPrefix]byte
	headerN int
	buf     []byte // the record, reused from one to the next
	bufN    int
}

// read returns the next record. It is valid until the following call.
func (f *noiseFrameReader) read(r io.Reader) ([]byte, error) {
	if f.headerN < noiseLenPrefix {
		n, err := io.ReadFull(r, f.header[f.headerN:])
		f.headerN += n
		if err != nil {
			return nil, midRecord(err, f.headerN)
		}
	}
	size := int(binary.BigEndian.Uint16(f.header[:]))
	if size == 0 {
		return nil, fmt.Errorf("noise: empty frame")
	}
	if cap(f.buf) < size {
		// bufN is zero here: the buffer only grows before a record's first byte.
		f.buf = make([]byte, size)
	}
	f.buf = f.buf[:size]
	n, err := io.ReadFull(r, f.buf[f.bufN:])
	f.bufN += n
	if err != nil {
		return nil, midRecord(err, f.bufN)
	}
	f.headerN, f.bufN = 0, 0
	return f.buf, nil
}

// midRecord reports an end of stream inside a record as unexpected.
func midRecord(err error, taken int) error {
	if taken > 0 && errors.Is(err, io.EOF) {
		return io.ErrUnexpectedEOF
	}
	return err
}
