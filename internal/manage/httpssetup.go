package manage

import (
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"net"
	"os"
	"strings"

	"github.com/backpack/backpack/config"
	"github.com/backpack/backpack/internal/app"
	"github.com/backpack/backpack/internal/tui"
)

// The Naive and XHTTP parts of the wizard, made as easy as Vision's: a new
// Iran end asks only what it cannot know, and makes the rest — the helper
// is found or installed, the credentials or identity generated, and a
// private certificate made for the address the kharej dials. The setup link
// carries all of it, the certificate's public half included. A kharej typed
// by hand asks for the values the link would carry.

// managedHelperFor is the helper tool a managed carrier runs: the installed
// one, or the pinned one installed now. Its path is asked for only when
// neither works.
func managedHelperFor(tool, current string) (string, bool) {
	binary := helperFor(tool, current)
	for !executable(binary) {
		tui.Error("The " + helperName(tool) + " Helper Is Not Installed. Enter Its Path.")
		binary = strings.TrimSpace(tui.PromptDefault(helperName(tool)+" Binary", binary))
		tui.StopIfInputGone()
		if !executable(binary) && !tui.Confirm("Try Another Path", true) {
			return "", false
		}
	}
	return binary, true
}

// configureNaive is Naive's own part of the wizard.
func configureNaive(n *TunnelSpec, old TunnelSpec, public, host string) bool {
	tui.Title("Native")
	if n.Role == "client" {
		binary, ok := managedHelperFor("naive", old.NaiveClient.Binary)
		if !ok {
			return false
		}
		tui.Info("The Iran Setup Link Fills These In. Typed By Hand, They Must Match Iran.")
		x := old.NaiveClient
		x.Binary, x.Server = binary, public
		x.Username = tui.PromptDefault("Username (From Iran)", defaultString(x.Username, "backpack"))
		x.Password = managedSecret("Password (From Iran)", x.Password, "")
		x.CAFile = tui.PromptDefault("Certificate File (From Iran; Empty For A Public Certificate)", x.CAFile)
		n.NaiveClient = x
		return true
	}
	binary, ok := managedHelperFor("sing-box", old.NaiveServer.Binary)
	if !ok {
		return false
	}
	x := old.NaiveServer
	editing := x.Enabled()
	x.Binary, x.Listen = binary, public
	x.Username = defaultString(x.Username, "backpack")
	if x.Password == "" || editing && tui.Confirm("Change The Password", false) {
		x.Password = randomToken(32)
	}
	x.Certificate, x.Key, ok = managedCertificateFor(*n, host, x.Certificate, x.Key)
	if !ok {
		return false
	}
	n.NaiveServer = x
	tui.Success("Credentials Ready — The Setup Link Carries Them To The Kharej.")
	return true
}

// configureXHTTP is XHTTP's own part of the wizard.
func configureXHTTP(n *TunnelSpec, old TunnelSpec, public, host string) bool {
	tui.Title("XHTTP")
	if n.Role == "client" {
		binary, ok := managedHelperFor("xray", old.XrayClient.Binary)
		if !ok {
			return false
		}
		tui.Info("The Iran Setup Link Fills These In. Typed By Hand, They Must Match Iran.")
		x := old.XrayClient
		if config.XrayMode(x.Mode) != config.XrayModeXHTTP {
			x = config.XrayClientConfig{}
		}
		x.Mode, x.Server, x.Binary = config.XrayModeXHTTP, public, binary
		x.PublicKey, x.ShortID = "", ""
		x.UUID = tui.PromptDefault("UUID (From Iran)", x.UUID)
		x.ServerName = tui.PromptDefault("TLS Name (From Iran)", defaultString(x.ServerName, dnsHost(host)))
		x.Path = tui.PromptDefault("Path (From Iran)", x.Path)
		x.Host = tui.PromptDefault("HTTP Host (From Iran; Usually Empty)", x.Host)
		x.CAFile = tui.PromptDefault("Certificate File (From Iran; Empty For A Public Certificate)", x.CAFile)
		n.XrayClient = x
		return true
	}
	binary, ok := managedHelperFor("xray", old.XrayServer.Binary)
	if !ok {
		return false
	}
	x := old.XrayServer
	if config.XrayMode(x.Mode) != config.XrayModeXHTTP {
		x = config.XrayServerConfig{}
	}
	editing := x.Enabled()
	x.Mode, x.Listen, x.Binary = config.XrayModeXHTTP, public, binary
	x.Target, x.PrivateKey, x.ShortID = "", "", ""
	if x.UUID == "" || x.Path == "" || editing && tui.Confirm("Change The Identity (UUID, Path)", false) {
		id, err := managedUUID()
		if err != nil {
			tui.Error(err.Error())
			return false
		}
		x.UUID, x.Path = id, "/"+randomToken(24)
	}
	// XHTTP's TLS needs a name. It need not point anywhere: the kharej dials
	// the address and names this, and the certificate is made for it.
	if x.ServerName == "" {
		x.ServerName = dnsHost(host)
	}
	if x.ServerName == "" || editing {
		x.ServerName = strings.ToLower(strings.TrimSpace(tui.PromptDefault(
			"TLS Name (Any Domain; It Need Not Point Here)", defaultString(x.ServerName, suggestedTLSName()))))
	}
	x.Certificate, x.Key, ok = managedCertificateFor(*n, x.ServerName, x.Certificate, x.Key)
	if !ok {
		return false
	}
	n.XrayServer = x
	tui.Success("Identity Ready — The Setup Link Carries It To The Kharej.")
	return true
}

// managedCertificateFor is the certificate a Naive or XHTTP Iran end
// serves. The private one is made here for name and needs nothing typed:
// the setup link hands its public half to the kharej.
func managedCertificateFor(s TunnelSpec, name, cert, key string) (string, string, bool) {
	var opts []tui.Option
	keep := cert != "" && key != "" && fileExists(cert) && fileExists(key)
	if keep {
		opts = append(opts, tui.Option{Title: "Keep The Current Certificate", Desc: cert})
	}
	opts = append(opts,
		tui.Option{Title: "Private Certificate (Recommended)", Desc: "made here; the setup link takes it to the kharej"},
		tui.Option{Title: "Existing Certificate And Key", Desc: "PEM files, such as Let's Encrypt"},
	)
	choice := tui.ChooseOpt("Certificate", opts)
	if choice < 0 {
		return "", "", false
	}
	if !keep {
		choice++
	}
	switch choice {
	case 0:
		return cert, key, true
	case 1:
		if name == "" {
			tui.Error("This server's address is unknown, so no certificate can name it.")
			return "", "", false
		}
		c, k, err := privateCertFor(s.Name+"-https", name)
		if err != nil {
			tui.Error("Could Not Make The Certificate: " + err.Error())
			return "", "", false
		}
		return c, k, true
	case 2:
		cert = tui.PromptDefault("Certificate File (fullchain.pem)", cert)
		key = tui.PromptDefault("Private Key File (privkey.pem)", key)
		return cert, key, true
	}
	return "", "", false
}

// privateCertFor is the private certificate stored as name, made again
// when the one there does not name host.
func privateCertFor(name, host string) (string, string, error) {
	cert, key, err := EnsureSelfSignedCert(name, host)
	if err != nil || certNames(cert, host) {
		return cert, key, err
	}
	os.Remove(cert)
	os.Remove(key)
	return EnsureSelfSignedCert(name, host)
}

func certNames(path, host string) bool {
	raw, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	block, _ := pem.Decode(raw)
	if block == nil {
		return false
	}
	leaf, err := x509.ParseCertificate(block.Bytes)
	return err == nil && leaf.VerifyHostname(host) == nil
}

// dnsHost is host when it is a name, "" for an IP.
func dnsHost(host string) string {
	if host == "" || net.ParseIP(host) != nil {
		return ""
	}
	return strings.ToLower(host)
}

// suggestedTLSName is a name for a server that has only an IP.
func suggestedTLSName() string {
	const letters = "abcdefghijklmnopqrstuvwxyz"
	b := make([]byte, 8)
	rand.Read(b)
	for i := range b {
		b[i] = letters[int(b[i])%len(letters)]
	}
	return "cdn-" + string(b) + ".com"
}

// managedCertLabel says which certificate an Iran end serves.
func managedCertLabel(cert string) string {
	if strings.HasPrefix(cert, app.ConfigDir) {
		return "Private (the setup link carries it)"
	}
	return cert
}
