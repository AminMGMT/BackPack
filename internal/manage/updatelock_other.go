//go:build !unix

package manage

// Backpack is released for Linux only.
func lockUpdates(string) (func(), error) { return func() {}, nil }
