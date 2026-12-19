package manage

import (
	"context"
	"strings"
	"testing"
)

func TestAConnectionTestLeavesByTheChosenAddress(t *testing.T) {
	body := "[client]\nremote_addr = \"203.0.113.5:443\"\n"
	got := ctPinSource(body, "127.0.0.1")
	if !strings.Contains(got, "[client]\nlocal_addr = \"127.0.0.1\"\n") {
		t.Errorf("the source was not pinned:\n%s", got)
	}
	// A direct carrier's config has no [client] table and is left alone, and a
	// source already named is not doubled.
	if l3 := "[l3]\nmode = \"dial\"\n"; ctPinSource(l3, "127.0.0.1") != l3 {
		t.Error("a direct carrier's config was changed")
	}
	if ctPinSource(got, "127.0.0.2") != got {
		t.Error("a source already named was replaced")
	}
	if ctPinSource(body, "") != body {
		t.Error("no choice changed the config")
	}
	if connTestSource(WithConnTestSource(context.Background(), "127.0.0.1")) != "127.0.0.1" || connTestSource(context.Background()) != "" {
		t.Error("the choice does not travel with the context")
	}
}

func TestATestSourceMustBeThisServers(t *testing.T) {
	if err := checkTestSource(""); err != nil {
		t.Errorf("blank refused: %v", err)
	}
	if err := checkTestSource("127.0.0.1"); err != nil {
		t.Errorf("this machine's own address refused: %v", err)
	}
	for _, bad := range []string{"203.0.113.77", "not-an-ip"} {
		if checkTestSource(bad) == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
	t.Setenv(ConnTestSourceEnv, "203.0.113.77")
	if _, err := chooseTestSource(false); err == nil {
		t.Error("an environment source that is not on this server was accepted")
	}
	t.Setenv(ConnTestSourceEnv, "")
	if s, err := chooseTestSource(false); err != nil || s != "" {
		t.Errorf("nothing set and not interactive asked or chose: %q %v", s, err)
	}
}

func TestLinkApplyTakesASourceOfThisServer(t *testing.T) {
	link := ShareLink{V: 2, Kind: "reverse", From: "iran", Tr: "tcp", Tok: "t", Port: "443", Host: "203.0.113.5"}
	s, err := kharejFromLink(link, LinkApplyOptions{Source: "127.0.0.1", Name: "k1"})
	if err != nil || s.LocalAddr != "127.0.0.1" {
		t.Fatalf("source not applied: %q, %v", s.LocalAddr, err)
	}
	if _, err := kharejFromLink(link, LinkApplyOptions{Source: "203.0.113.77"}); err == nil {
		t.Error("a source that is not on this server was accepted")
	}
}
