package manage

import (
	"os"
	"strings"
	"testing"
)

func TestConnTestTransportsAreTheNamesARowCarries(t *testing.T) {
	reverse := ConnTestTransports(false)
	all := ConnTestTransports(true)
	if len(all) <= len(reverse) {
		t.Fatalf("direct adds nothing: %d vs %d", len(all), len(reverse))
	}
	have := map[string]bool{}
	for _, c := range all {
		if have[c.ID] {
			t.Errorf("%s is listed twice", c.ID)
		}
		have[c.ID] = true
		if c.Name == "" {
			t.Errorf("%s has no name to show", c.ID)
		}
	}
	for _, want := range []string{"reverse/tcp", "reverse/wsmux", "reverse/kcp", "reverse/tcpmux+stripe",
		"reverse/pck", "direct/pck", "reverse/xdi", "direct/xdi", "direct/gre", "direct/awg"} {
		if !have[want] {
			t.Errorf("%s is not offered", want)
		}
	}
	for _, c := range reverse {
		if c.Direct {
			t.Errorf("%s is direct, in the list without direct", c.ID)
		}
	}
}

func TestOnlyAcceptsKnownNamesAndSaysWhichWereWrong(t *testing.T) {
	set, err := ctOnlySet([]string{" TCP ", "kcp", "", "kcp"}, false)
	if err != nil || len(set) != 2 || !set["tcp"] || !set["kcp"] {
		t.Fatalf("set=%v err=%v", set, err)
	}
	if set, err := ctOnlySet(nil, false); set != nil || err != nil {
		t.Fatalf("no names must mean every transport: %v %v", set, err)
	}
	if set, err := ctOnlySet([]string{" ", ""}, false); set != nil || err != nil {
		t.Fatalf("blank names must mean every transport: %v %v", set, err)
	}
	_, err = ctOnlySet([]string{"tcp", "kcpp"}, false)
	if err == nil || !strings.Contains(err.Error(), `"kcpp"`) || !strings.Contains(err.Error(), "reverse/wsmux") {
		t.Fatalf("a mistyped name must be named, with the choices: %v", err)
	}
}

// Choosing only direct transports while direct tests are off would run
// nothing and look like a path that carries nothing.
func TestOnlyDirectNamesWithDirectOffIsRefused(t *testing.T) {
	if _, err := ctOnlySet([]string{"direct/pck", "gre"}, false); err == nil {
		t.Fatal("a test of nothing was accepted")
	}
	if _, err := ctOnlySet([]string{"direct/pck", "gre"}, true); err != nil {
		t.Fatal(err)
	}
	// pck is also a reverse transport, so the bare name is a valid choice.
	if _, err := ctOnlySet([]string{"pck"}, false); err != nil {
		t.Fatalf("a name that is also a reverse transport was refused: %v", err)
	}
	if _, err := ctOnlySet([]string{"direct/pck", "tcp"}, false); err != nil {
		t.Fatalf("a reverse name beside a direct one is a valid choice: %v", err)
	}
}

func TestAConnTestRunsOnlyTheTransportsChosen(t *testing.T) {
	if testing.Short() {
		t.Skip("starts the Iran side's engines")
	}
	truth := "/bin/true"
	if _, err := os.Stat(truth); err != nil {
		truth = "/usr/bin/true" // macOS keeps it there
	}
	defer func(prev func() (string, error)) { connTestBinary = prev }(connTestBinary)
	connTestBinary = func() (string, error) { return truth, nil }
	previousHelper := connTestHelperBinary
	connTestHelperBinary = func(string) (string, error) { return truth, nil }
	defer func() { connTestHelperBinary = previousHelper }()

	s, _, err := StartConnTestIran(ConnTestOptions{Host: "127.0.0.1", Only: []string{"tcp", "kcp"}})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var got []string
	for _, c := range s.cases {
		got = append(got, c.kind+"/"+c.tr)
	}
	if strings.Join(got, ",") != "reverse/tcp,reverse/kcp" {
		t.Fatalf("the test holds %v, want only reverse/tcp and reverse/kcp", got)
	}
	if len(s.link.Cases) != 2 {
		t.Errorf("the kharej is sent %d tunnels, want 2", len(s.link.Cases))
	}
}

// A bare name that two kinds share picks both of them; a qualified one, one.
func TestOnlyAQualifiedNameKeepsTheOtherKindOut(t *testing.T) {
	both := &ConnTestIran{only: map[string]bool{"pck": true}}
	if !both.wants("reverse", "pck") || !both.wants("direct", "pck") || both.wants("reverse", "tcp") {
		t.Error("a bare pck must mean reverse and direct pck, and nothing else")
	}
	one := &ConnTestIran{only: map[string]bool{"direct/pck": true}}
	if one.wants("reverse", "pck") || !one.wants("direct", "pck") {
		t.Error("direct/pck must not pick the reverse transport")
	}
	all := &ConnTestIran{}
	if !all.wants("reverse", "tcp") || !all.wants("direct", "gre") {
		t.Error("no choice means every transport")
	}
}
