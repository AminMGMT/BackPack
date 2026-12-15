//go:build !unix

package testport

func claim(int) bool { return true }
