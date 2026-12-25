package client

import (
	"testing"
	"time"
)

func TestShrinkingThePoolNeverBlocks(t *testing.T) {
	g := &clientGen{controlFlow: make(chan struct{}, 2)}
	got := make(chan []bool, 1)
	go func() { got <- []bool{skipNextDial(g), skipNextDial(g), skipNextDial(g)} }()
	select {
	case v := <-got:
		if !v[0] || !v[1] || v[2] {
			t.Fatalf("got %v", v)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("blocked with every skip already pending")
	}
}
