package webui

import (
	"testing"
	"time"

	"github.com/backpack/backpack/internal/tunhist"
)

func TestDayOfReadsTheLastDay(t *testing.T) {
	now := time.Date(2026, 3, 10, 12, 0, 0, 0, time.Local)
	h := &tunhist.History{}
	// A reading every five minutes for a day, carrying 1000 bytes each, with
	// one outage of an hour and one single missed reading.
	start := now.Add(-24 * time.Hour)
	total := uint64(0)
	for i := 1; i <= 288; i++ {
		total += 1000
		at := start.Add(time.Duration(i) * 5 * time.Minute)
		down := (i > 60 && i <= 72) || i == 200
		h.Recent = append(h.Recent, tunhist.Sample{T: at.Unix(), In: total, Up: !down})
	}

	d := dayOf(h, total+500, now)
	if d == nil {
		t.Fatal("a day of readings gave nothing")
	}
	if d.Drops != 2 {
		t.Errorf("drops = %d, want 2", d.Drops)
	}
	want := "uuuuuuuuuuddu"
	if got := d.Marks[:13]; got != want {
		t.Errorf("first marks = %q, want %q", got, want)
	}
	if d.Marks[33] != 'p' {
		t.Errorf("a half hour with one missed reading is %q, want p", d.Marks[33])
	}
	// Midnight was twelve hours ago: 144 readings since, and what has been
	// carried after the last of them.
	if d.Today != 144*1000+500 {
		t.Errorf("today = %d, want %d", d.Today, 144*1000+500)
	}
}

func TestDayOfSaysNothingItDoesNotKnow(t *testing.T) {
	now := time.Now()
	if d := dayOf(nil, 0, now); d != nil {
		t.Errorf("no history gave %+v", d)
	}
	one := &tunhist.History{Recent: []tunhist.Sample{{T: now.Unix(), In: 900, Up: true}}}
	d := dayOf(one, 100, now) // the counter was reset since
	if d.Today != 0 {
		t.Errorf("a counter that went backwards gave %d", d.Today)
	}
	if d.Marks[0] != '-' || d.Marks[47] != 'u' {
		t.Errorf("marks = %q, want unread half hours as -", d.Marks)
	}
}
