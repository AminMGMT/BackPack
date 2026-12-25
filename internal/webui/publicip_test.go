package webui

import (
	"testing"
	"time"
)

// Manage and Settings read the address while the page waits, so they take what
// is already known and never go looking for it.
func TestTheKnownPublicAddressIsReadWithoutAsking(t *testing.T) {
	idMu.Lock()
	cur, at, busy := idCur, idRefreshed, idBusy
	// A round already in flight: nothing new is started by reading.
	idBusy = true
	idRefreshed = time.Now()
	idMu.Unlock()
	t.Cleanup(func() {
		idMu.Lock()
		idCur, idRefreshed, idBusy = cur, at, busy
		idMu.Unlock()
	})

	for have, want := range map[string]string{"": "", "-": "", "203.0.113.9": "203.0.113.9"} {
		idMu.Lock()
		idCur = identityInfo{ipv4: have}
		idMu.Unlock()
		if got := knownPublicIPv4(); got != want {
			t.Errorf("knownPublicIPv4 with %q known = %q, want %q", have, got, want)
		}
	}
}
