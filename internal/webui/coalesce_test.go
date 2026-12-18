package webui

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Requests that arrive together share a gathering, and none is ever answered
// with a result gathered before it arrived.
func TestRequestsArrivingTogetherShareGatherings(t *testing.T) {
	var c coalescer[int]
	var calls atomic.Int32
	release := make(chan struct{})
	gather := func() int {
		n := int(calls.Add(1))
		if n == 1 {
			<-release
		}
		return n
	}

	first := make(chan int)
	go func() { first <- c.do(gather) }()
	for calls.Load() == 0 {
		time.Sleep(time.Millisecond)
	}

	// Twenty more arrive while the first gathering is running.
	var wg sync.WaitGroup
	got := make([]int, 20)
	for i := range got {
		wg.Add(1)
		go func() { defer wg.Done(); got[i] = c.do(gather) }()
	}
	time.Sleep(50 * time.Millisecond)
	close(release)
	wg.Wait()

	if v := <-first; v != 1 {
		t.Errorf("the first request got gathering %d", v)
	}
	for i, v := range got {
		if v != 2 {
			t.Errorf("request %d got gathering %d: it arrived during gathering 1, so it must get one that started after", i, v)
		}
	}
	if n := calls.Load(); n != 2 {
		t.Errorf("%d gatherings for 21 requests, want 2", n)
	}
}

func TestACoalescerRunsAgainForTheNextRequestAndNeverStalls(t *testing.T) {
	var c coalescer[int]
	n := 0
	for i := 1; i <= 5; i++ {
		if v := c.do(func() int { n++; return n }); v != i {
			t.Fatalf("call %d got %d", i, v)
		}
		time.Sleep(5 * time.Millisecond)
	}
}
