package core

import "time"

// A path that stops carrying packets without closing anything leaves a control
// channel reading for ever: only TCP keepalive would end it, long after users
// gave up. The server heartbeats, so silence means something — but how often it
// does is its own setting, which the kharej is not told. BeatWatch learns it
// from the heartbeats that arrive.

// silenceFloor is the shortest silence that ends a control channel, whatever
// the heartbeat.
const silenceFloor = 60 * time.Second

// BeatWatch belongs to the one goroutine that reads a control channel.
type BeatWatch struct {
	last  time.Time
	worst time.Duration
}

// Deadline takes the signal just read and returns when the next read gives up:
// after three of the longest gaps seen between heartbeats. It is the zero time,
// no deadline, until two heartbeats have shown what the gap is.
func (w *BeatWatch) Deadline(signal byte, now time.Time) time.Time {
	if signal == SG_HB {
		if !w.last.IsZero() {
			w.worst = max(w.worst, now.Sub(w.last))
		}
		w.last = now
	}
	if w.worst == 0 {
		return time.Time{}
	}
	return now.Add(max(3*w.worst, silenceFloor))
}
