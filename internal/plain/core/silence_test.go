package core

import (
	"testing"
	"time"
)

func TestBeatWatchLearnsTheHeartbeat(t *testing.T) {
	at := func(s int) time.Time { return time.Unix(1_000_000+int64(s), 0) }
	var w BeatWatch
	for _, step := range []struct {
		signal byte
		second int
		// allowed silence after this signal; 0 means no deadline yet
		silence time.Duration
	}{
		{SG_Chan, 0, 0},
		{SG_HB, 40, 0},
		{SG_HB, 80, 120 * time.Second},
		// Other signals extend the deadline without teaching a gap.
		{SG_Chan, 81, 120 * time.Second},
		// A heartbeat held up once stretches what is allowed; quick ones
		// after it do not shrink it back.
		{SG_HB, 130, 150 * time.Second},
		{SG_HB, 131, 150 * time.Second},
	} {
		got := w.Deadline(step.signal, at(step.second))
		var want time.Time
		if step.silence != 0 {
			want = at(step.second).Add(step.silence)
		}
		if !got.Equal(want) {
			t.Fatalf("at %ds: deadline %v, want %v", step.second, got, want)
		}
	}

	var fast BeatWatch
	fast.Deadline(SG_HB, at(0))
	if got := fast.Deadline(SG_HB, at(1)); !got.Equal(at(1).Add(silenceFloor)) {
		t.Fatalf("a one-second heartbeat must still allow %v, got %v", silenceFloor, got.Sub(at(1)))
	}
}
