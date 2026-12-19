package diag

import (
	"testing"
	"time"
)

func setup(t *testing.T) {
	t.Helper()
	Dir = t.TempDir()
	mu.Lock()
	seen, lines, known = map[string]time.Time{}, 0, false
	mu.Unlock()
}

func TestFindingsComeBackNewestFirst(t *testing.T) {
	setup(t)
	base := time.Now()
	Record(Event{Time: base, Tunnel: "a", Kind: "down", Summary: "first"}, 0)
	Record(Event{Time: base.Add(time.Minute), Tunnel: "b", Kind: "up", Summary: "second"}, 0)
	got := Recent(10, "", time.Time{})
	if len(got) != 2 || got[0].Summary != "second" {
		t.Fatalf("got %+v", got)
	}
	if one := Recent(10, "a", time.Time{}); len(one) != 1 || one[0].Tunnel != "a" {
		t.Errorf("filter by tunnel = %+v", one)
	}
	if recent := Recent(10, "", base.Add(30*time.Second)); len(recent) != 1 {
		t.Errorf("since = %+v", recent)
	}
}

func TestAFlappingLinkIsOneFindingWithinTheCooldown(t *testing.T) {
	setup(t)
	base := time.Now()
	if !Record(Event{Time: base, Tunnel: "a", Kind: "down"}, 10*time.Minute) {
		t.Fatal("the first was refused")
	}
	if Record(Event{Time: base.Add(time.Minute), Tunnel: "a", Kind: "down"}, 10*time.Minute) {
		t.Error("a repeat inside the cooldown was written")
	}
	if !Record(Event{Time: base.Add(time.Minute), Tunnel: "b", Kind: "down"}, 10*time.Minute) {
		t.Error("another tunnel's was suppressed")
	}
	if !Record(Event{Time: base.Add(11 * time.Minute), Tunnel: "a", Kind: "down"}, 10*time.Minute) {
		t.Error("a repeat after the cooldown was refused")
	}
}

func TestTheFileIsTrimmedToTheNewest(t *testing.T) {
	setup(t)
	base := time.Now()
	for i := 0; i < trimAt+5; i++ {
		Record(Event{Time: base.Add(time.Duration(i) * time.Second), Kind: "k", Summary: "x"}, 0)
	}
	got := Recent(0, "", time.Time{})
	if len(got) > trimAt-1 || len(got) < keep {
		t.Fatalf("kept %d", len(got))
	}
	if got[0].Time.Before(base.Add(time.Duration(trimAt) * time.Second)) {
		t.Error("the newest was dropped")
	}
}

func TestClearForgetsEverything(t *testing.T) {
	setup(t)
	Record(Event{Kind: "k"}, time.Hour)
	if err := Clear(); err != nil {
		t.Fatal(err)
	}
	if len(Recent(0, "", time.Time{})) != 0 {
		t.Error("findings survived")
	}
	if !Record(Event{Kind: "k"}, time.Hour) {
		t.Error("the cooldown outlived the clear")
	}
}
