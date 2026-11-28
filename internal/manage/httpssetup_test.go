package manage

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/backpack/backpack/config"
	"github.com/backpack/backpack/internal/app"
	"github.com/backpack/backpack/internal/tui"
)

// An XHTTP Iran end that has only an IP is offered a TLS name it can keep
// with Enter, and its private certificate is made for that name: nothing
// else is asked, and the setup link carries the certificate to the kharej.
func TestXHTTPOnAnIPGetsANameAndACertificateForIt(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("managed helpers require Linux")
	}
	if err := os.MkdirAll(filepath.Join(app.ConfigDir, "certs"), 0755); err != nil {
		t.Skipf("needs a writable %s: %v", app.ConfigDir, err)
	}
	binary, _, _ := managedWizardFixture(t)
	s := TunnelSpec{Name: "xhttp-ip-" + randomToken(8), Role: "server", Transport: "tcp", Token: "t",
		Ports: []string{"127.0.0.1:18080=127.0.0.1:8081"}}
	defer os.Remove(filepath.Join(app.ConfigDir, "certs", s.Name+"-https.crt"))
	defer os.Remove(filepath.Join(app.ConfigDir, "certs", s.Name+"-https.key"))
	restore := tui.SetInput(strings.NewReader(strings.Join([]string{binary, "", "1"}, "\n") + "\n"))
	var ok bool
	out := capture(t, func() { ok = configureXHTTP(&s, TunnelSpec{}, "0.0.0.0:443", "203.0.113.7") })
	restore()
	if !ok {
		t.Fatalf("the wizard refused:\n%s", out)
	}
	x := s.XrayServer
	if !strings.HasPrefix(x.ServerName, "cdn-") || !strings.HasSuffix(x.ServerName, ".com") {
		t.Fatalf("suggested TLS name %q", x.ServerName)
	}
	if !certNames(x.Certificate, x.ServerName) {
		t.Fatalf("the private certificate does not name %s", x.ServerName)
	}
	if len(x.UUID) != 36 || !strings.HasPrefix(x.Path, "/") || len(x.Path) < 10 {
		t.Fatalf("identity not generated: %+v", x)
	}
	if strings.Contains(out, "UUID") || strings.Contains(out, "XHTTP Path") || strings.Contains(out, "Path (") {
		t.Fatalf("a new Iran end asked for its identity:\n%s", out)
	}

	// The name changes on edit: the certificate is made again for it.
	old := s
	restore = tui.SetInput(strings.NewReader(strings.Join([]string{"n", "edge.example.org", "2"}, "\n") + "\n"))
	out = capture(t, func() { ok = configureXHTTP(&s, old, "0.0.0.0:443", "203.0.113.7") })
	restore()
	if !ok || s.XrayServer.ServerName != "edge.example.org" || !certNames(s.XrayServer.Certificate, "edge.example.org") {
		t.Fatalf("a renamed XHTTP end kept a certificate for its old name:\n%s", out)
	}
	if s.XrayServer.UUID != x.UUID || s.XrayServer.Path != x.Path {
		t.Fatal("editing changed the identity without being asked")
	}
}

// Editing a Naive Iran end keeps its password and certificate unless asked.
func TestEditingNaiveKeepsItsPasswordUnlessAsked(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("managed helpers require Linux")
	}
	binary, cert, key := managedWizardFixture(t)
	old := TunnelSpec{Name: "naive-edit", Role: "server", Transport: "tcp"}
	old.NaiveServer = config.NaiveServerConfig{Binary: binary, Listen: "0.0.0.0:443", Username: "backpack",
		Password: "the-old-password", Certificate: cert, Key: key}
	for _, tc := range []struct {
		answer string
		keeps  bool
	}{{"n", true}, {"y", false}} {
		s := old
		restore := tui.SetInput(strings.NewReader(tc.answer + "\n1\n"))
		var ok bool
		out := capture(t, func() { ok = configureNaive(&s, old, "0.0.0.0:8443", "203.0.113.7") })
		restore()
		if !ok {
			t.Fatalf("the wizard refused:\n%s", out)
		}
		if (s.NaiveServer.Password == "the-old-password") != tc.keeps || s.NaiveServer.Password == "" {
			t.Fatalf("answer %q: password %q", tc.answer, s.NaiveServer.Password)
		}
		if s.NaiveServer.Certificate != cert || s.NaiveServer.Listen != "0.0.0.0:8443" {
			t.Fatalf("answer %q: %+v", tc.answer, s.NaiveServer)
		}
	}
}

// Cancelling the certificate choice cancels; it does not keep a certificate.
func TestCancellingTheCertificateChoiceCancels(t *testing.T) {
	restore := tui.SetInput(strings.NewReader("0\n"))
	defer restore()
	var ok bool
	capture(t, func() { _, _, ok = managedCertificateFor(TunnelSpec{Name: "x"}, "localhost", "", "") })
	if ok {
		t.Fatal("a cancelled certificate choice went on")
	}
}
