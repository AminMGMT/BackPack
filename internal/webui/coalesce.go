package webui

import "sync"

// coalescer shares work between requests that arrive together, without ever
// answering one with a result gathered before it arrived.
//
// The panel's pages, the Telegram bot and a second browser tab all poll the
// tunnel list, and each answer reads every config file and asks systemd and the
// socket table about every tunnel. When several ask at once the gathering is
// done once for all of them rather than once each.
//
// It is not a cache, and there is no lifetime to get wrong: a request that
// arrives while a gathering is running waits for the NEXT one, which starts
// after it arrived, so a tunnel started a moment ago is never reported as
// stopped. At most one gathering runs and one waits; any number of requests
// share the one that waits.
type coalescer[T any] struct {
	mu      sync.Mutex
	running bool
	next    *flight[T] // the gathering that has not started yet, shared by its waiters
}

type flight[T any] struct {
	done chan struct{}
	val  T
}

// do returns a value gathered after the call began.
func (c *coalescer[T]) do(gather func() T) T {
	c.mu.Lock()
	if !c.running {
		c.running = true
		c.mu.Unlock()
		v := gather()
		go c.handOver(gather) // the answer does not wait for the next gathering
		return v
	}
	if c.next == nil {
		c.next = &flight[T]{done: make(chan struct{})}
	}
	f := c.next
	c.mu.Unlock()
	<-f.done
	return f.val
}

// handOver runs the waiting gathering, if there is one, after the running one
// finished, so no request is left waiting on a gathering nobody will start.
func (c *coalescer[T]) handOver(gather func() T) {
	for {
		c.mu.Lock()
		f := c.next
		c.next = nil
		if f == nil {
			c.running = false
			c.mu.Unlock()
			return
		}
		c.mu.Unlock()
		f.val = gather()
		close(f.done)
	}
}
