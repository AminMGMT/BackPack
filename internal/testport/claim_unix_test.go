//go:build unix

package testport

import "testing"

// A port one holder has claimed is refused to the next, which is what another
// test binary's claim looks like: flock is per open file, not per process.
func TestAClaimedPortIsNotHandedOutAgain(t *testing.T) {
	p := Free(t)
	if claim(p) {
		t.Fatalf("port %d was claimed twice", p)
	}
	mu.Lock()
	next = p
	delete(issued, p) // as a binary that never had it would see it
	mu.Unlock()
	if q := Free(t); q == p {
		t.Fatalf("Free() handed out %d, which is claimed", q)
	}
}
