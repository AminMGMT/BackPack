package tunnelspec

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestChangesNameEverySettingAndHideCredentials(t *testing.T) {
	before := []byte("# note\n[server]\nbind_addr = \"0.0.0.0:443\"\ntoken = \"old-secret\"\nports = [\"80\"]\nchannel_size = 2048\n")
	after := []byte("[server]\nbind_addr = \"0.0.0.0:8443\"\ntoken = \"new-secret\"\nports = [\"80\"]\nproxy = \"socks5://u:pw@h:1\"\n")
	changes, err := Changes(before, after)
	if err != nil {
		t.Fatal(err)
	}
	got := fmt.Sprint(changes)
	for _, want := range []string{"server.bind_addr 0.0.0.0:443 0.0.0.0:8443", "server.token (hidden) (hidden)", "server.channel_size 2048 (not set)", "server.proxy (not set) (hidden)"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in %s", want, got)
		}
	}
	if len(changes) != 4 {
		t.Errorf("changes = %v", changes)
	}
	for _, secret := range []string{"old-secret", "new-secret", "pw@"} {
		if strings.Contains(got, secret) {
			t.Errorf("a credential is shown: %s", got)
		}
	}
}

func TestReviewedObeysTheAnswer(t *testing.T) {
	t.Cleanup(func() { Review = nil })
	a, b := []byte("x = 1\n"), []byte("x = 2\n")
	if err := Reviewed(a, b); err != nil {
		t.Fatalf("nothing asks outside the terminal: %v", err)
	}
	asked := 0
	Review = func([]Change) bool { asked++; return false }
	if err := Reviewed(a, b); !errors.Is(err, ErrEditCancelled) {
		t.Fatal(err)
	}
	if err := Reviewed(a, a); err != nil || asked != 1 {
		t.Fatalf("an edit that changes nothing is not asked about: %v, asked %d", err, asked)
	}
}
