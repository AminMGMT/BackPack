//go:build !linux

package core

// sampleRTT needs TCP_INFO, which is Linux's. Elsewhere the round trip stays
// unmeasured; Backpack is only released for Linux, and this is what lets the
// package build and be tested on a developer's machine.
func (b *stripeConn) sampleRTT() {}
