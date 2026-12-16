package manage

import "testing"

func TestTransportColumnFitsTheLongestName(t *testing.T) {
	short := []Tunnel{{Transport: "tcp"}, {Transport: "wsmux"}}
	if got := transportColumnWidth(short); got != 8 {
		t.Errorf("width = %d, want the usual 8", got)
	}
	withKernel := append(short, Tunnel{Transport: "kernel/fou-gre"}, Tunnel{Transport: "awg"})
	if got := transportColumnWidth(withKernel); got != len("kernel/fou-gre") {
		t.Errorf("width = %d, want %d so the columns after it stay in line", got, len("kernel/fou-gre"))
	}
	if got := transportColumnWidth(nil); got != 8 {
		t.Errorf("an empty list gave %d", got)
	}
}
