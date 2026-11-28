package webui

import "testing"

// The lowest RTT of the sockets ss lists, or -1 for none.
func TestTheBestRTTOfTheHeldConnections(t *testing.T) {
	out := "ESTAB 0 0 203.0.113.5:40534 198.51.100.9:443\n\t cubic rtt:61.2/3.1 ato:40\n" +
		"ESTAB 0 0 203.0.113.5:40960 198.51.100.9:443\n\t cubic rtt:52.4/1.0 ato:40\n"
	if got := bestRTT(out); got != 52 {
		t.Fatalf("best RTT %d, want 52", got)
	}
	if bestRTT("") != -1 {
		t.Fatal("no sockets gave an RTT")
	}
}
