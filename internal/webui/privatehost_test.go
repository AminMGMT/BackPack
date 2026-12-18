package webui

import "testing"

// #130: a panel opened over an address only the surrounding network uses put
// that address in the setup links. Those must be told from a public one.
func TestPrivateHostCoversWhatOnlyTheSurroundingNetworkCanReach(t *testing.T) {
	for _, h := range []string{"127.0.0.1", "10.0.0.5", "192.168.1.9", "169.254.1.1", "0.0.0.0", "localhost",
		"100.64.3.2", "11.76.0.1", "21.1.2.3", "::1", "fd00::1", ""} {
		if !privateHost(h) {
			t.Errorf("%q was taken for a public address", h)
		}
	}
	for _, h := range []string{"203.0.113.9", "85.10.11.51", "iran.example.com", "2a01:4f8::1"} {
		if privateHost(h) {
			t.Errorf("%q was taken for a private one", h)
		}
	}
}
