package kernel

import (
	"reflect"
	"strings"
	"testing"
)

func TestXGREUsesTheProfileOfAnExistingGREPeer(t *testing.T) {
	c := base("xgre")
	c.ID = 0xf1234567 // the whole 32-bit key
	p, err := Build(c)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"link", "add", p.Config.Interface, "type", "gre", "local", c.LocalAddr, "remote", c.RemoteAddr,
		"key", "4045620583", "ttl", "255", "tos", "inherit", "nopmtudisc", "ignore-df"}
	if !reflect.DeepEqual(p.Steps[0].Args, want) {
		t.Fatalf("steps[0] = %v\nwant     %v", p.Steps[0].Args, want)
	}
	if p.Config.MTU != 1472 || p.Config.GREIgnoreDF == nil || !*p.Config.GREIgnoreDF {
		t.Fatalf("Iran defaults changed: mtu %d", p.Config.MTU)
	}
	peer, err := Build(Peer(p.Config))
	if err != nil {
		t.Fatal(err)
	}
	if peer.Config.ID != c.ID || peer.Config.MTU != 1472 || *peer.Config.GREIgnoreDF {
		t.Fatal("the paired key or MTU changed, or the Iran DF policy leaked to the peer")
	}
	for _, a := range peer.Steps[0].Args {
		if a == "ignore-df" {
			t.Fatal("ignore-df leaked to the kharej")
		}
	}
}

func TestXGREKeepsAnExplicitDFChoice(t *testing.T) {
	c := base("xgre")
	off := false
	c.GREIgnoreDF = &off
	p, err := Build(c)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.Join(p.Steps[0].Args, " "), "ignore-df") {
		t.Fatal("an explicit gre_ignore_df = false was ignored")
	}
}

func TestOnlyXGRELoosensTheKeyRangeAndTakesTheDFSetting(t *testing.T) {
	c := base("fou-gre")
	c.ID = 0xf1234567
	if _, err := Resolve(c); err == nil {
		t.Fatal("fou-gre accepted a key past 24 bits")
	}
	c = base("fou-gre")
	on := true
	c.GREIgnoreDF = &on
	if _, err := Resolve(c); err == nil {
		t.Fatal("gre_ignore_df was silently ignored on a method that cannot use it")
	}
	c = base("xgre")
	c.Port = 5555
	if _, err := Resolve(c); err == nil {
		t.Fatal("xgre has no port")
	}
}
