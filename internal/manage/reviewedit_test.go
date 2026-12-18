package manage

import (
	"strings"
	"testing"

	"github.com/backpack/backpack/internal/manage/tunnelspec"
)

func reviewSpec() TunnelSpec {
	return TunnelSpec{Name: "t1", Role: "client", Transport: "tcp",
		RemoteAddr: "198.51.100.4:4443", Token: "very-secret-token-0123456789", LogLevel: "info"}
}

// What the panel lists is the edit's own steps run on the spec and diffed, the
// way the menu diffs the file it is about to write. Only the changed setting
// appears, and never the token.
func TestReviewListsOnlyWhatTheEditChanges(t *testing.T) {
	before := reviewSpec()
	after, err := TunnelEdit{ServerAddr: "203.0.113.9"}.applyTo(before)
	if err != nil {
		t.Fatal(err)
	}
	changes, err := tunnelspec.Changes([]byte(before.Render()), []byte(after.Render()))
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, c := range changes {
		if c.Field == "client.remote_addr" && c.Before == "198.51.100.4:4443" && c.After == "203.0.113.9:4443" {
			found = true
		}
		if strings.Contains(c.Field+c.Before+c.After, "very-secret") {
			t.Errorf("a credential reached the review: %+v", c)
		}
	}
	if !found {
		t.Errorf("the address change is not listed: %+v", changes)
	}
	if len(changes) != 1 {
		t.Errorf("more than the one change was listed: %+v", changes)
	}
}

func TestAnEditThatChangesNothingIsRefusedAsSuch(t *testing.T) {
	if _, err := (TunnelEdit{}).applyTo(reviewSpec()); err == nil || !strings.Contains(err.Error(), "nothing to change") {
		t.Errorf("err = %v", err)
	}
}

func TestReviewOfAMissingTunnelFails(t *testing.T) {
	if _, err := ReviewTunnelEdit("no-such-tunnel", TunnelEdit{ServerAddr: "203.0.113.9"}); err == nil {
		t.Error("a missing tunnel was reviewed")
	}
	if _, err := ReviewDirectEdit("no-such-tunnel", DirectEdit{}); err == nil {
		t.Error("a missing direct tunnel was reviewed")
	}
}
