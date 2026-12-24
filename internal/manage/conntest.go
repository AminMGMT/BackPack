package manage

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"math"
	"math/big"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/backpack/backpack/config"
	"github.com/backpack/backpack/internal/helpers"
	"github.com/backpack/backpack/internal/spooftest"
	"github.com/backpack/backpack/internal/tunnel/kernel"
	"github.com/backpack/backpack/internal/tunnel/l3"
	"github.com/backpack/backpack/internal/tunnel/naive"
	"github.com/backpack/backpack/internal/utils/network"
	"github.com/sirupsen/logrus"
	"golang.org/x/net/proxy"
)

// Connection Test: which transports survive the path between two servers.
//
// Reported from the field: a reverse tunnel between one Iran server and one
// kharej came up and fell over every seventeen seconds. Nothing in either
// configuration was wrong. The path let every new flow carry three to five
// packets and then dropped it — TCP, UDP, TLS and plain HTTP alike — and the
// only way to find that out was a round of hand-written Python on both
// machines. Which transport, if any, survives a given pair of servers is a
// property of the route, not of the program, and the only honest way to know
// is to run each one across it.
//
// So this runs them. The Iran side starts a real engine for every transport,
// on free ports, with throwaway configs, and prints a link. The kharej, given
// the link, builds its own end of each one the way `link apply` builds a real
// tunnel and starts them too. Then the Iran side pushes traffic through every
// tunnel — an echo a second for a minute, and a bulk transfer at the end — and
// reports which carried it all, which dropped, and which never came up. Both
// sides print the table, and nothing is left behind: no unit, no config under
// /etc/backpack, no rule once the engines have stopped.
//
// The Iran side is the judge because it is where users arrive: every tunnel,
// reverse or direct, is used from there. The kharej hears the verdict through
// a small coordinator on the Iran server — one short exchange per question, so
// a path that cuts flows after a few packets still carries it — which is also
// how the Iran side learns the kharej's address for the direct tunnels, whose
// Iran end dials out.

// connTestKind marks a test link. A setup link is "reverse" or "direct".
const connTestKind = "test"

// Which transports a test covers: every one the wizards offer. Spoof joins
// the direct ones when the operator names a source to forge (see
// ConnTestOptions.SpoofSrc); pck, on either side, and the reverse xdi
// (xDiRvs) need root on both servers.
var (
	connTestReverse = []string{"tcp", "tcpmux", "stealth", "pck", "ws", "wss", "wsmux", "wssmux", "kcp", "quic", "udp", "xdi", "naive", "xhttp", "vision", "sudoku", "ledger", "tide", "chameleon", ctStripe}
	// The direct tunnel's carriers, all raw since v2.0.0 took udp and quic
	// out, and kernel GRE — over IPv4 or IPv6, whichever the two servers
	// reach each other on. Spoof joins them as above.
	connTestDirect = []string{"pck", "xdi", ctXdiFEC, "sni", "gre"}
)

// ctXdiFEC is xdi with error correction, tested beside plain xdi: on a path
// that loses packets the two can be an order of magnitude apart, and which
// way the path goes is what the test is for. Only the test names it; the
// tunnel it stands for is an xdi one with FEC on (see ctDirectCarrier).
const ctXdiFEC = "xdi+fec"

// ctStripe is tcpmux with stripe on, tested beside plain tcpmux: on a path
// that throttles each flow or loses packets the two can be far apart, and
// which way the path goes is what the test is for. Only the test names it.
const ctStripe = "tcpmux+stripe"

// ctTestName is the name the test gives the tunnel a link sets up: its
// transport, or ctStripe for tcpmux with stripe on.
func ctTestName(l ShareLink) string {
	if l.Tr == "tcpmux" && l.Speed == config.SpeedStripe {
		return ctStripe
	}
	return l.Tr
}

// ctDirectCarrier is the carrier a direct test case builds.
func ctDirectCarrier(tr string) string {
	if tr == ctXdiFEC {
		return l3.CarrierXdi
	}
	return tr
}

// connTestNeedsRoot is a reverse transport that builds its own packets: pck,
// and xdi on its raw ICMP socket.
func connTestNeedsRoot(tr string) bool { return tr == "pck" || tr == "xdi" }

// Variables rather than constants so a test can run the whole thing in
// seconds.
var (
	// connTestJoinWait is how long the Iran side waits for the kharej.
	connTestJoinWait = 15 * time.Minute
	// connTestConnectWait is how long a tunnel has to carry its first echo.
	connTestConnectWait = 60 * time.Second
	// connTestSoak is how many one-second echoes a tunnel must carry. Long
	// enough for a path that cuts flows after a few seconds to show it.
	connTestSoak = 60
	// connTestSlack is how long past its schedule the kharej keeps waiting
	// for the verdict before it stops on its own.
	connTestSlack    = 5 * time.Minute
	connTestStopWait = 8 * time.Second
	// connTestSilentWait is how long the kharej goes on with no answer at all
	// from the Iran side before it takes the test to be over. Long, because a
	// path full of speed test loses questions; far short of the link's own
	// deadline, which is well over an hour.
	connTestSilentWait = 5 * time.Minute
	// ctEchoTimeout is how long one echo may take to come back.
	ctEchoTimeout = 4 * time.Second
)

// connTestBinary is the engine to run; a variable so a test can point it at a
// built binary rather than at the test itself.
var connTestBinary = os.Executable

var errConnTestStopped = errors.New("the Iran server stopped this connection test")

// Use the same pinned helper binaries as the setup wizard. Absence is a
// skipped test, rather than evidence that the network blocked a protocol.
var connTestHelperBinary = func(tool string) (string, error) {
	path := managedHelperPath(tool)
	if executable(path) {
		return path, nil
	}
	installed, err := connTestInstallHelper(tool)
	if err != nil {
		return "", fmt.Errorf("the %s helper is not installed, and this server could not install it: %v", helperName(tool), err)
	}
	return installed, nil
}

// connTestInstallHelper installs tool, giving GitHub connTestHelperWait.
var connTestInstallHelper = func(tool string) (string, error) {
	var via []helpers.Source
	for _, s := range sources(connTestHelperWait) {
		via = append(via, helpers.Source{Name: s.name, Client: s.client})
	}
	return helpers.Install(tool, via, nil)
}

// ConnTestLink is everything the kharej needs to build its end of every
// tunnel under test, and to find the Iran side's coordinator.
type ConnTestLink struct {
	V     int    `json:"v"`
	Kind  string `json:"k"` // always connTestKind
	ID    string `json:"id"`
	Host  string `json:"h"`  // the Iran server's address
	Coord int    `json:"c"`  // the coordinator's port, TCP and UDP
	Tok   string `json:"t"`  // the coordinator's secret
	TCP   int    `json:"te"` // kharej: the TCP echo reverse tunnels forward to
	UDP   int    `json:"ue"` // kharej: the UDP echo the udp transport forwards to
	L3    int    `json:"le"` // kharej: the TCP echo on each direct tunnel's address
	Until int64  `json:"u"`  // unix seconds: the kharej stops by then whatever happens
	// Preset is the performance preset every tunnel under test was built
	// with, for the kharej's report; each case carries it too.
	Preset string `json:"pr,omitempty"`
	// New peers may choose a direct listener port on the machine that binds it.
	// An older peer keeps the port picked on Iran, as before.
	DirectPorts bool `json:"dp,omitempty"`
	// The spoofing check: the forged source, and the UDP port each side's
	// receiver counts probes on. Empty SpoofSrc is no check.
	SpoofSrc string `json:"ss,omitempty"`
	SpoofK   int    `json:"sk,omitempty"` // the kharej's receiver
	SpoofI   int    `json:"si,omitempty"` // the Iran server's receiver
	SpoofN   int    `json:"sn,omitempty"` // probes each way
	// Cases are the setup links of the tunnels under test, exactly as the
	// wizard would print them, so the kharej builds each one by the path a
	// real tunnel takes.
	Cases []ShareLink `json:"x"`
}

// The link the operator copies is only where the Iran side's coordinator is
// and the test's secret: backpack://t. and some twenty-seven characters. The
// rest — every tunnel's settings — the kharej asks the coordinator for (see
// ctConfig), and every tunnel's token is derived from the secret rather than
// carried, which is what keeps that answer inside one packet: a path that cuts
// a flow after a few packets still carries it.
//
// The body is base64url of: version (1), port (2, big endian), secret (12),
// then the host — 4 bytes for an IPv4 address, or the name as text.
const (
	connTestScheme   = shareScheme + "t."
	connTestSecret   = 12
	connTestLinkVer  = 1
	connTestFixedLen = 1 + 2 + connTestSecret
)

// Short is the link to copy.
func (l ConnTestLink) Short() string {
	secret, _ := base64.RawURLEncoding.DecodeString(l.Tok)
	b := []byte{connTestLinkVer, byte(l.Coord >> 8), byte(l.Coord)}
	b = append(b, secret...)
	if ip := net.ParseIP(l.Host).To4(); ip != nil {
		b = append(b, ip...)
	} else {
		host := l.Host
		// V1 reserves a four-byte tail for compact IPv4. Expand short IPv6
		// literals such as ::10 so old readers cannot mistake them for IPv4.
		if ip, err := netip.ParseAddr(host); err == nil && len(host) == 4 {
			host = ip.StringExpanded()
		}
		b = append(b, host...)
	}
	return connTestScheme + base64.RawURLEncoding.EncodeToString(b)
}

// connTestAddr is what a copied link says: where to ask, and the secret.
type connTestAddr struct {
	Host   string
	Coord  int
	Tok    string
	Routes []connTestAddr `json:"-"`
	Error  string         `json:"error,omitempty"`
}

// parseConnTestLink reads a copied test link, wherever it sits in what was
// pasted.
func parseConnTestLink(s string) (connTestAddr, error) {
	s = FindSetupLink(s)
	if !strings.HasPrefix(s, connTestScheme) {
		return connTestAddr{}, fmt.Errorf("that is not a Backpack connection-test link — it begins with %s", connTestScheme)
	}
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(s, connTestScheme))
	if err != nil || len(b) <= connTestFixedLen || (b[0] != connTestLinkVer && b[0] != 2) {
		return connTestAddr{}, fmt.Errorf("the test link is damaged or cut short — copy all of it again")
	}
	if b[0] == 2 {
		return ctParseSuiteLink(b[1:])
	}
	a := connTestAddr{
		Coord: int(b[1])<<8 | int(b[2]),
		Tok:   base64.RawURLEncoding.EncodeToString(b[3:connTestFixedLen]),
	}
	host := b[connTestFixedLen:]
	if len(host) == 4 {
		a.Host = net.IP(host).String()
	} else {
		a.Host = string(host)
		if ip := net.ParseIP(a.Host); ip != nil {
			a.Host = ip.String()
		}
	}
	if a.Coord == 0 || a.Host == "" {
		return connTestAddr{}, fmt.Errorf("the test link is damaged or cut short — copy all of it again")
	}
	return a, nil
}

// IsConnTestLink reports whether s holds a connection-test link rather than a
// setup link.
func IsConnTestLink(s string) bool {
	_, err := parseConnTestLink(s)
	return err == nil
}

// ctNewSecret is a test's secret, as the link and the coordinator carry it.
func ctNewSecret() string {
	b := make([]byte, connTestSecret)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

// ctCaseToken is one tunnel's token, derived from the test's secret so that
// neither the link nor the coordinator's answer has to carry it.
func ctCaseToken(secret, kind, tr string) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte("backpack-conntest/" + kind + "/" + tr))
	if kind == "awg" {
		// AmneziaWG's preshared key is exactly 32 bytes, base64.
		return base64.StdEncoding.EncodeToString(m.Sum(nil))
	}
	return hex.EncodeToString(m.Sum(nil))[:32]
}

// ctConfig is the coordinator's answer to "config": the whole test, less the
// tokens the kharej derives for itself.
func ctConfig(l ConnTestLink) string {
	l.V, l.Kind = 1, connTestKind
	l.Cases = append([]ShareLink(nil), l.Cases...)
	for i := range l.Cases {
		l.Cases[i].Tok = ""
	}
	raw, _ := json.Marshal(l)
	return gzipB64(raw)
}

// fetchConnTestLink asks the Iran side's coordinator for the test a copied
// link names, and fills in each tunnel's token.
func fetchConnTestLink(ctx context.Context, a connTestAddr) (ConnTestLink, error) {
	var out ConnTestLink
	for {
		reply, err := ctAskContext(ctx, a.Host, a.Coord, "config "+a.Tok)
		if err == nil && reply == "stopped" {
			return out, errConnTestStopped
		}
		if err == nil && strings.HasPrefix(reply, "config ") {
			raw, err := unGzipB64(strings.TrimPrefix(reply, "config "))
			if err != nil || json.Unmarshal(raw, &out) != nil || out.Kind != connTestKind {
				return out, fmt.Errorf("the test settings from the Iran server arrived damaged — try again")
			}
			out.Host, out.Coord, out.Tok = a.Host, a.Coord, a.Tok
			for i := range out.Cases {
				out.Cases[i].Tok = ctCaseToken(a.Tok, out.Cases[i].Kind, ctTestName(out.Cases[i]))
			}
			return out, nil
		}
		if ctx.Err() != nil {
			return out, ctCoordinatorFailure(a.Host, a.Coord)
		}
		ctSleep(ctx, 3*time.Second)
	}
}

// The coordinator uses ordinary TCP/UDP sockets. Failure to reach it cannot
// establish whether ICMP or the raw carriers pass the same path.
func ctCoordinatorFailure(host string, port int) error {
	return fmt.Errorf("the Iran server's test coordinator (%s port %d, TCP/UDP) did not answer. "+
		"Check the address, control port and that the Iran test is still open. "+
		"Tunnel protocols have not been measured; ICMP/raw carriers may still work. "+
		"On an ICMP-only path, try a Direct xDi tunnel separately", host, port)
}

func gzipB64(raw []byte) string {
	var buf bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	_, _ = zw.Write(raw)
	_ = zw.Close()
	return base64.RawURLEncoding.EncodeToString(buf.Bytes())
}

func unGzipB64(s string) ([]byte, error) {
	gz, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(s))
	if err != nil {
		return nil, err
	}
	zr, err := gzip.NewReader(bytes.NewReader(gz))
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	return io.ReadAll(io.LimitReader(zr, 256<<10))
}

// ConnTestResult is one tunnel's verdict.
type ConnTestResult struct {
	Kind       string  `json:"k"` // "reverse" or "direct"
	Transport  string  `json:"t"`
	Status     string  `json:"s"` // ok, unstable, down, skipped
	Detail     string  `json:"d,omitempty"`
	Connect    float64 `json:"c,omitempty"` // seconds to the first echo
	OK         int     `json:"o"`           // echoes that came back
	Tried      int     `json:"n"`           // echoes sent
	RTTms      int     `json:"r,omitempty"`
	Mbps       float64 `json:"m,omitempty"`
	UploadMbps float64 `json:"upload_mbps,omitempty"`
	// PeakMbps and UploadPeakMbps are the most the tunnel carried over any
	// one second of the speed test, with up to sixty-four connections
	// loading it (ctSpeedStages): the maximum it can be got to move. Mbps and UploadMbps are the
	// sustained rate of the better stage.
	PeakMbps       float64 `json:"peak_mbps,omitempty"`
	UploadPeakMbps float64 `json:"upload_peak_mbps,omitempty"`
	// SpeedStreams is how many connections the download figure came from.
	SpeedStreams int    `json:"speed_streams,omitempty"`
	SpeedStable  bool   `json:"speed_stable,omitempty"`
	Phase        string `json:"phase,omitempty"`
	HTTPSProbe   string `json:"https_probe,omitempty"` // independent TCP/TLS preflight, never a tunnel verdict
	TestPort     int    `json:"test_port,omitempty"`
	// Total is how many echoes the test sends each tunnel.
	Total int `json:"z,omitempty"`
	// A gaming-mode row is judged on latency alone: no speed test ran, and the
	// figures a game feels are here. Older readers ignore them.
	Gaming   bool    `json:"g,omitempty"`
	JitterMs int     `json:"j,omitempty"`
	WorstMs  int     `json:"w,omitempty"`
	LossPct  float64 `json:"l,omitempty"`
}

// Result statuses.
const (
	ctTesting  = "testing" // still running
	ctOK       = "ok"
	ctUnstable = "unstable"
	ctDown     = "down"
	ctSkipped  = "skipped"
)

// ctNeedsV2Note is what a direct PCK or GRE row that never came up adds: both
// are new in v2.0.0 (PCK's wire changed then, GRE did not exist), and a kharej
// on an older release takes part in everything else, so these two rows are all
// that shows it. Nothing on the wire says which release the kharej runs.
func ctNeedsV2Note(kind, tr string) string {
	if kind != "direct" {
		return ""
	}
	switch tr {
	case "pck":
		return " — if the kharej runs a release before v2.0.0, update it: the PCK wire changed in v2.0.0"
	case "gre":
		return " — the path may drop IP protocol 47 (many do; then use xDi or PCK), or the kharej runs a " +
			"release before v2.0.0 and has to be updated: GRE is new in v2.0.0"
	}
	return ""
}

// connTestCase is one tunnel under test, as the Iran side holds it.
type connTestCase struct {
	kind, tr string
	name     string
	udp      bool   // the forwarded traffic is UDP (the udp transport)
	entry    int    // reverse: where on this server the tunnel's users arrive
	peerIP   string // direct: the kharej's tunnel address, where its echo listens
	l3       l3Spec // direct: this side's spec, finished once the kharej's address is known
	link     ShareLink
	skip     string
	// ready: the Iran engine is already running. native builds its config once
	// the kharej's address is known (see conntestnative.go).
	ready      bool
	native     func(kharej string) (string, error)
	gaming     bool            // judged on latency; see ConnTestOptions.Gaming
	httpsProbe string          // frozen from the authenticated coordinator before measurements start
	rtts       []time.Duration // every echo's round trip, for the recommendation
}

// ConnTestIran is a test the Iran side is running.
type ConnTestIran struct {
	// only is ConnTestOptions.Only as a set; nil tests every transport.
	only map[string]bool

	dir          string
	link         ConnTestLink
	cases        []*connTestCase
	coord        *ctCoordinator
	mu           sync.Mutex
	engines      []*ctEngine
	root         bool
	best         ConnTestBest
	visionTarget string
	visionLog    string

	// Managed cases waiting for a helper the kharej is to send; see
	// conntesthelpers.go.
	pendMu  sync.Mutex
	pending map[string][]pendingManaged
	pendWhy map[string]string

	// helperFailed is why a helper could not be installed here, by tool.
	helperFailed map[string]error
}

// ConnTestOptions are what the Iran operator answers.
type ConnTestOptions struct {
	// A suite reserves ports across paths while child listeners are starting.
	ports map[int]bool
	// ... and shares what it learnt about installing helpers.
	helperFailed map[string]error
	Context      context.Context // optional cancellation, including startup
	Host         string          // this server's address, as the kharej dials it
	SNIDomain    string          // what the sni carrier announces
	// VisionTarget is an explicit reachable TLS 1.3/H2 hostname:port used
	// for the Vision cover handshake. Empty selects a verified endpoint automatically.
	VisionTarget string
	// Direct includes the direct tunnels. They need root on both servers.
	Direct bool
	// Preset is balance, turbo or aggressive; empty is turbo, the wizards'
	// default.
	Preset string
	// SpoofSrc is the forged source the IP Spoofing Tester sends from, both
	// ways between the two servers (see ctSpoofProbe). Empty leaves it out.
	SpoofSrc string
	// Gaming runs the test for latency, not for throughput: each tunnel is
	// echoed ten times a second for thirty seconds instead of once a second for
	// a minute, no speed test runs, and the verdict ranks transports by round
	// trip, jitter and loss — what a game feels — rather than by Mbps. The
	// kharej needs no change.
	Gaming bool
	// Only names the transports to test, as the rows call them (see
	// ConnTestTransports); every other one is left out of the test, not shown
	// as skipped. Empty tests them all. Direct ones are tested only with
	// Direct on, and the spoofing check is chosen by SpoofSrc, not by this.
	Only []string

	// skipNative leaves out the AmneziaWG and kernel cases, for fixtures that
	// exercise the other carriers on a machine that cannot run them.
	skipNative bool
}

// ConnTestSpoofSource is the forged source a Connection Test probes with.
const ConnTestSpoofSource = "10.10.10.10"

// The two directions the spoofing check runs, as its rows name them.
const (
	ctSpoofToKharej = "iran-kharej"
	ctSpoofToIran   = "kharej-iran"
)

// ConnTestChoice is one transport a test can be limited to.
type ConnTestChoice struct {
	// ID is what ConnTestOptions.Only takes: "reverse/tcp", "direct/pck". The
	// bare transport ("pck") is accepted too and stands for every kind that
	// has it — pck and xdi are both a reverse transport and a direct carrier.
	ID     string
	Kind   string
	Name   string // as the board names the row
	Direct bool
}

// ConnTestTransports lists what a test can be limited to: every reverse
// transport, and with direct set the direct carriers, AmneziaWG and the kernel
// tunnels.
func ConnTestTransports(direct bool) []ConnTestChoice {
	var out []ConnTestChoice
	add := func(kind, tr string) {
		out = append(out, ConnTestChoice{ID: kind + "/" + tr, Kind: kind, Name: ctNameOf(kind, tr), Direct: kind == "direct"})
	}
	for _, tr := range connTestReverse {
		add("reverse", tr)
	}
	if direct {
		for _, tr := range connTestDirect {
			add("direct", tr)
		}
		add("direct", "awg")
		for _, m := range kernel.Methods() {
			add("direct", ctKernelCaseName(m.Name))
		}
	}
	return out
}

// ctOnlySet turns the names a test was limited to into a set of "kind/tr" and
// bare "tr" entries, refusing a name that is not a transport a test has. A typo
// that quietly tested nothing would look like a path that carries nothing.
func ctOnlySet(names []string, direct bool) (map[string]bool, error) {
	if len(names) == 0 {
		return nil, nil
	}
	known, bare := map[string]bool{}, map[string]bool{}
	var listed []string
	for _, c := range ConnTestTransports(true) {
		known[c.ID] = true
		bare[strings.TrimPrefix(c.ID, c.Kind+"/")] = true
		listed = append(listed, c.ID)
	}
	set := map[string]bool{}
	for _, n := range names {
		n = strings.ToLower(strings.TrimSpace(n))
		if n == "" {
			continue
		}
		if !known[n] && !bare[n] {
			return nil, fmt.Errorf("%q is not a transport the connection test has — the choices are: %s", n, strings.Join(listed, ", "))
		}
		set[n] = true
	}
	if len(set) == 0 {
		return nil, nil
	}
	if !direct {
		reverse := false
		for _, c := range ConnTestTransports(false) {
			reverse = reverse || set[c.ID] || set[strings.TrimPrefix(c.ID, "reverse/")]
		}
		if !reverse {
			return nil, fmt.Errorf("only direct transports were chosen, and direct tests are off for this run (they need root on both servers)")
		}
	}
	return set, nil
}

// wants reports whether a transport is part of this test.
func (s *ConnTestIran) wants(kind, tr string) bool {
	return s.only == nil || s.only[kind+"/"+tr] || s.only[tr]
}

// StartConnTestIran starts the Iran end of every tunnel under test and the
// coordinator, and returns the link to give the kharej.
func StartConnTestIran(o ConnTestOptions) (*ConnTestIran, string, error) {
	ctx := o.Context
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	resolveCtx, cancelResolve := context.WithTimeout(ctx, connTestResolveWait)
	host, resolveErr := ctResolveHost(resolveCtx, o.Host, "")
	cancelResolve()
	if resolveErr != nil {
		return nil, "", resolveErr
	}
	if host == "" {
		return nil, "", fmt.Errorf("this server's address is needed: it is what the kharej dials")
	}
	dir, err := os.MkdirTemp("", "backpack-conntest-")
	if err != nil {
		return nil, "", err
	}
	s := &ConnTestIran{dir: dir, root: os.Geteuid() == 0, helperFailed: o.helperFailed}
	if s.helperFailed == nil {
		s.helperFailed = map[string]error{}
	}
	if s.only, err = ctOnlySet(o.Only, o.Direct); err != nil {
		os.RemoveAll(dir)
		return nil, "", err
	}
	fail := func(err error) (*ConnTestIran, string, error) {
		s.Close()
		return nil, "", err
	}

	preset := strings.ToLower(strings.TrimSpace(o.Preset))
	switch preset {
	case PresetBalance, PresetTurbo, PresetAggressive:
	default:
		preset = PresetTurbo
	}
	spoofSrc := strings.TrimSpace(o.SpoofSrc)
	if spoofSrc != "" {
		if ip := net.ParseIP(spoofSrc); ip == nil || ip.To4() == nil {
			return fail(fmt.Errorf("%q is not an IPv4 address to forge", spoofSrc))
		}
	}

	id := randomToken(8)
	used := o.ports
	if used == nil {
		used = map[int]bool{}
	}
	s.link = ConnTestLink{
		ID: id, Host: host, Tok: ctNewSecret(), Preset: preset,
		TCP: ctPickPort(used, false), UDP: ctPickPort(used, false), L3: ctPickPort(used, false),
		Until:       time.Now().Add(connTestJoinWait + connTestRunLimit() + connTestSlack).Unix(),
		DirectPorts: true,
	}
	s.link.Coord = ctPickPort(used, true)
	if s.link.TCP == 0 || s.link.UDP == 0 || s.link.L3 == 0 || s.link.Coord == 0 {
		return fail(errors.New("no free ports for the connection test"))
	}
	if s.coord, err = startCTCoordinator(s.link.Coord, s.link.Tok); err != nil {
		return fail(fmt.Errorf("could not open the test coordinator on port %d: %w", s.link.Coord, err))
	}

	for _, tr := range connTestReverse {
		if err := ctx.Err(); err != nil {
			return fail(err)
		}
		if !s.wants("reverse", tr) {
			continue
		}
		c := &connTestCase{kind: "reverse", tr: tr, name: "ct-" + id + "-" + strings.ReplaceAll(tr, "+", ""), udp: tr == "udp"}
		if managedTransport(tr) {
			s.startManagedCase(c, used, o)
			s.cases = append(s.cases, c)
			continue
		}
		// xDiRvs runs over ICMPv6 as well; pck builds IPv4 packets.
		if ctFamily(host) == "IPv6" && tr == "pck" {
			c.skip = ctNameOf("reverse", tr) + " uses raw IPv4 packets; IPv6 is not supported"
			s.cases = append(s.cases, c)
			continue
		}
		if connTestNeedsRoot(tr) && !s.root {
			c.skip = "needs root on both servers"
			s.cases = append(s.cases, c)
			continue
		}
		port := ctPickPort(used, true)
		c.entry = ctPickPort(used, true)
		if port == 0 || c.entry == 0 {
			return fail(fmt.Errorf("no free ports for the %s test", tr))
		}
		target := s.link.TCP
		if c.udp {
			target = s.link.UDP
		}
		spec := TunnelSpec{
			Role: "server", Transport: tr, Name: c.name,
			BindAddr: net.JoinHostPort(ctBindHost(host), strconv.Itoa(port)),
			Ports:    []string{fmt.Sprintf("127.0.0.1:%d=127.0.0.1:%d", c.entry, target)},
			Token:    ctCaseToken(s.link.Tok, "reverse", tr),
		}
		if _, _, ok := experimentalBase(tr); ok {
			_ = switchTransport(&spec, tr) // its engine transport and encryption
		}
		if tr == ctStripe {
			spec.Transport = "tcpmux"
			spec.SetSpeed(config.SpeedStripe)
		}
		ApplyPreset(&spec, preset)
		raw := pendingReverseLink(spec, host, linkExtras{})
		if c.link, err = DecodeShareLink(raw); err != nil {
			return fail(fmt.Errorf("building the %s test link: %w", tr, err))
		}
		c.link.Name = c.name
		e, err := startCTEngine(dir, c.name, ctQuiet(spec.Render()))
		if err != nil {
			return fail(err)
		}
		s.engines = append(s.engines, e)
		s.cases = append(s.cases, c)
	}

	if o.Direct {
		sni := strings.TrimSpace(o.SNIDomain)
		if sni == "" {
			sni = "www.speedtest.net"
		}
		for i, tr := range connTestDirect {
			if err := ctx.Err(); err != nil {
				return fail(err)
			}
			if !s.wants("direct", tr) {
				continue // i still numbers the block and the interface
			}
			carrier := ctDirectCarrier(tr)
			c := &connTestCase{kind: "direct", tr: tr, name: fmt.Sprintf("ct-%s-d%s", id, strings.ReplaceAll(tr, "+", ""))}
			if l3.KernelCarrier(carrier) {
				if !s.root {
					c.skip = "needs root on both servers"
					s.cases = append(s.cases, c)
					continue
				}
				if err := s.startGRECase(c, i, host, preset); err != nil {
					return fail(err)
				}
				s.cases = append(s.cases, c)
				continue
			}
			// xDi runs over ICMPv6 as well; the other raw carriers build
			// IPv4 packets.
			if ctFamily(host) == "IPv6" && carrier != "xdi" {
				c.skip = "this raw carrier uses IPv4 packets; IPv6 is not supported"
				s.cases = append(s.cases, c)
				continue
			}
			if !s.root {
				c.skip = "needs root on both servers"
				s.cases = append(s.cases, c)
				continue
			}
			block := ctFreeL3Block(i)
			c.peerIP = block + "2"
			c.l3 = l3Spec{
				Name: c.name, Side: sideIran, Carrier: carrier, Encap: "gre",
				// The kharej's address is not known until it joins; the link
				// carries only the port.
				Addr:  net.JoinHostPort("0.0.0.0", strconv.Itoa(ctPickPort(used, true))),
				Token: ctCaseToken(s.link.Tok, "direct", tr), Iface: fmt.Sprintf("bpt%d", i),
				LocalIP: block + "1/30", PeerIP: block + "2",
				// The wizard's defaults, the path MTU measured included: a
				// tunnel tested with other settings is not the one that
				// would be built.
				MTU: defaultL3MTU,
			}
			if carrier == l3.CarrierPck {
				// The preset is the engine's own: no queue and no socket
				// buffer of a TUN's.
				c.l3.Preset, c.l3.SockBuf, c.l3.TxQueueLen, c.l3.Qdisc = strings.ToLower(strings.TrimSpace(preset)), 0, 0, ""
			} else {
				findL3Preset(preset).apply(&c.l3)
			}
			if carrier == "sni" {
				c.l3.SNIDomain = sni
			}
			if tr == ctXdiFEC {
				// The scheme the wizard and the panel turn on.
				plan := defaultL3FEC()
				c.l3.FECData, c.l3.FECParity = plan.Data, plan.Parity
			}
			if carrier == l3.CarrierPck {
				// PCK is paqet's engine and has no TUN, so there is no tunnel
				// address to dial the kharej's echo on. The Iran side forwards
				// a port to it instead, like any real PCK tunnel does, and the
				// probes dial that.
				if c.entry = ctPickPort(used, false); c.entry == 0 {
					return fail(fmt.Errorf("no free ports for the %s test", carrier))
				}
				c.l3.Ports = []string{fmt.Sprintf("127.0.0.1:%d=127.0.0.1:%d", c.entry, s.link.L3)}
			}
			raw := pendingShareLink(c.l3, linkExtras{})
			if c.link, err = DecodeShareLink(raw); err != nil {
				return fail(fmt.Errorf("building the %s test link: %w", carrier, err))
			}
			c.link.Name, c.link.Tr = c.name, tr
			s.cases = append(s.cases, c)
		}
	}
	if o.Direct && !o.skipNative {
		k := len(connTestDirect) + 1
		if err := s.startAWGCase(ctx, id, used, k); err != nil {
			return fail(err)
		}
		if err := s.startKernelCases(ctx, id, used, k+1); err != nil {
			return fail(err)
		}
	}
	// IP spoofing, checked the way Manage → IP Spoofing Tester checks it: a
	// receiver on one server counts the probes that arrive from the forged
	// source, the other server sends them. Once each way.
	if spoofSrc != "" {
		if ctFamily(host) != "IPv6" {
			s.link.SpoofSrc, s.link.SpoofN = spoofSrc, connTestSoak
		}
		s.link.SpoofK = ctPickPort(used, false)
		s.link.SpoofI = ctPickPort(used, true)
		for _, dir := range []string{ctSpoofToKharej, ctSpoofToIran} {
			c := &connTestCase{kind: "spoof", tr: dir}
			if ctFamily(host) == "IPv6" {
				c.skip = "IP spoofing uses IPv4 packets; IPv6 is not supported"
			} else if !s.root {
				c.skip = "needs root on both servers"
			}
			s.cases = append(s.cases, c)
		}
	}

	for _, c := range s.cases {
		// The spoofing check counts probes; it has no round trip to rank.
		c.gaming = o.Gaming && c.kind != "spoof"
		if c.skip == "" && c.kind != "spoof" {
			s.link.Cases = append(s.link.Cases, c.link)
		}
	}

	if err := ctx.Err(); err != nil {
		return fail(err)
	}
	s.coord.setConfig(ctConfig(s.link))
	return s, s.link.Short(), nil
}

// ctCarrierSettings travels separately from the small configuration packet.
// Only public trust material is sent; credentials come from the test secret,
// and the certificate/private Vision keys stay in the temporary Iran config.
type ctCarrierSettings struct {
	TargetPort int    `json:"p"`
	ServerName string `json:"s,omitempty"`
	CA         string `json:"c,omitempty"`
	PublicKey  string `json:"k,omitempty"`
	ShortID    string `json:"i,omitempty"`
}

func ctUUID(token string) string {
	return token[:8] + "-" + token[8:12] + "-" + token[12:16] + "-" + token[16:20] + "-" + token[20:]
}

// ctCertificate creates a short-lived, private test identity with explicit
// SANs. The peer verifies it with this leaf as its trust anchor, never insecure
// TLS. Files are owned by this test directory and removed with it.
func ctCertificate(dir, name, host string) (cert, key, ca string, err error) {
	private, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return "", "", "", err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		return "", "", "", err
	}
	leaf := &x509.Certificate{SerialNumber: serial, NotBefore: time.Now().Add(-time.Minute),
		NotAfter: time.Now().Add(time.Hour), DNSNames: []string{"conntest.backpack.invalid"},
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	if ip := net.ParseIP(host); ip != nil {
		leaf.IPAddresses = []net.IP{ip}
	} else {
		leaf.DNSNames = append(leaf.DNSNames, host)
	}
	der, err := x509.CreateCertificate(rand.Reader, leaf, leaf, &private.PublicKey, private)
	if err != nil {
		return "", "", "", err
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(private)
	if err != nil {
		return "", "", "", err
	}
	ca = string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	cert, key = filepath.Join(dir, name+".crt"), filepath.Join(dir, name+".key")
	if err := os.WriteFile(cert, []byte(ca), 0600); err != nil {
		return "", "", "", err
	}
	if err := os.WriteFile(key, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}), 0600); err != nil {
		return "", "", "", err
	}
	return cert, key, ca, nil
}

// Probe from Iran: DNS, certificate trust, TLS version and ALPN can differ by route.
func ctProbeVisionCover(ctx context.Context, target string, roots *x509.CertPool) error {
	return probeVisionTLS(ctx, target, "", roots)
}

func probeVisionTLS(ctx context.Context, target, serverName string, roots *x509.CertPool) error {
	d := tls.Dialer{NetDialer: &net.Dialer{}, Config: &tls.Config{
		ServerName: serverName, MinVersion: tls.VersionTLS13, NextProtos: []string{"h2"}, RootCAs: roots,
		CurvePreferences: []tls.CurveID{tls.X25519},
	}}
	conn, err := d.DialContext(ctx, "tcp", target)
	if err != nil {
		return err
	}
	defer conn.Close()
	state := conn.(*tls.Conn).ConnectionState()
	if state.Version != tls.VersionTLS13 || state.NegotiatedProtocol != "h2" {
		return errors.New("cover endpoint does not support TLS 1.3 and HTTP/2")
	}
	return nil
}

// A normal TLS handshake can pass while the pinned Vision parser rejects the
// cover's ServerHello or certificate records. Authenticate through the actual
// Chrome/Vision helper pair before choosing a cover, so that case never gets
// reported as a blocked Iran/Kharej route merely because its cover is unusable.
func ctProbeVisionTransport(ctx context.Context, target, binary string) error {
	host, _, err := net.SplitHostPort(target)
	if err != nil {
		return err
	}
	return probeVisionTransport(ctx, target, host, binary)
}

func probeVisionTransport(ctx context.Context, target, host, binary string) error {
	_, _, err := net.SplitHostPort(target)
	if err != nil {
		return err
	}
	echo, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer echo.Close()
	stopEcho := context.AfterFunc(ctx, func() { echo.Close() })
	defer stopEcho()
	done := make(chan struct{})
	go func() {
		defer close(done)
		peer, err := echo.Accept()
		if err != nil {
			return
		}
		defer peer.Close()
		stop := context.AfterFunc(ctx, func() { peer.Close() })
		defer stop()
		_, _ = io.Copy(peer, peer)
	}()
	// Join the echo worker even when helper startup or authentication fails.
	defer func() { echo.Close(); <-done }()
	used := map[int]bool{}
	port := ctPickPort(used, false)
	if port == 0 {
		return errors.New("no free port for the Vision cover probe")
	}
	private, public, err := managedVisionKey("")
	if err != nil {
		return err
	}
	token := ctCaseToken(ctNewSecret(), "cover", "vision")
	server := config.ServerConfig{Transport: config.TCP, BindAddr: echo.Addr().String(),
		Xray: config.XrayServerConfig{Binary: binary, Mode: config.XrayModeVision, Listen: net.JoinHostPort("127.0.0.1", strconv.Itoa(port)),
			UUID: ctUUID(token), ServerName: host, PrivateKey: private, ShortID: token[:16], Target: target}}
	logger := logrus.New()
	logger.SetOutput(io.Discard)
	sh, err := naive.StartXrayServer(ctx, &server, logger)
	if err != nil {
		return fmt.Errorf("Vision cover server: %w", err)
	}
	defer sh.Close()
	client := config.ClientConfig{Transport: config.TCP, RemoteAddr: server.BindAddr,
		Xray: config.XrayClientConfig{Binary: binary, Mode: config.XrayModeVision, Server: server.Xray.Listen,
			UUID: server.Xray.UUID, ServerName: host, PublicKey: public, ShortID: server.Xray.ShortID}}
	ch, err := naive.StartXrayClient(ctx, &client, logger)
	if err != nil {
		return fmt.Errorf("Vision cover client: %w", err)
	}
	defer ch.Close()
	dialer, err := proxy.SOCKS5("tcp", strings.TrimPrefix(ch.ProxyURL(), "socks5://"), nil, &net.Dialer{})
	if err != nil {
		return err
	}
	conn, err := dialer.(proxy.ContextDialer).DialContext(ctx, "tcp", server.BindAddr)
	if err != nil {
		return fmt.Errorf("Vision cover authentication: %w", err)
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	payload := []byte(token)
	if n, err := conn.Write(payload); err != nil {
		return err
	} else if n != len(payload) {
		return io.ErrShortWrite
	}
	got := make([]byte, len(payload))
	if _, err := io.ReadFull(conn, got); err != nil {
		return fmt.Errorf("Vision cover did not carry authenticated data: %w", err)
	}
	if !bytes.Equal(got, payload) {
		return errors.New("Vision cover probe returned corrupt data")
	}
	return ctx.Err()
}

var connTestCoverWait = 8 * time.Second

// ctVisionCoverExtras are tried after the setup wizard's suggestions, so a
// server that reaches none of those still tests Vision. The list is tried in
// order and stops at the first that passes: they cost nothing otherwise.
var ctVisionCoverExtras = []string{"www.speedtest.net:443", "www.yahoo.com:443", "www.amazon.com:443", "www.cloudflare.com:443"}

func ctFindVisionCover(ctx context.Context, targets []string, probe func(context.Context, string) error) (string, error) {
	var failures []string
	for _, target := range targets {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		attempt, cancel := context.WithTimeout(ctx, connTestCoverWait)
		err := probe(attempt, target)
		if err == nil {
			err = attempt.Err()
		}
		cancel()
		if err == nil && ctx.Err() == nil {
			return target, nil
		}
		failures = append(failures, target+": "+fmt.Sprint(err))
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return "", fmt.Errorf("no usable Vision cover from Iran (%s)", strings.Join(failures, "; "))
}

func (s *ConnTestIran) startManagedCase(c *connTestCase, used map[int]bool, o ConnTestOptions) {
	tool := ctIranHelper(c.tr)
	finish := s.prepareManagedCase(c, used, o)
	if finish == nil {
		return
	}
	// Six transports run on xray. A server that cannot reach GitHub waited
	// out the download once for each of them, minutes before the link showed.
	binary, err := "", s.helperFailed[tool]
	if err == nil {
		if binary, err = connTestHelperBinary(tool); err != nil {
			if s.helperFailed == nil {
				s.helperFailed = map[string]error{}
			}
			s.helperFailed[tool] = err
		}
	}
	if err != nil {
		// An Iran server often cannot reach GitHub; the kharej can, and
		// hands the pinned release over before the test starts.
		s.awaitHelper(tool, err, c, finish)
		return
	}
	if why := finish(binary); why != "" {
		c.skip = why
	}
}

// ctIranHelper is the helper the Iran end of a managed case runs.
func ctIranHelper(tr string) string {
	if tr == "naive" {
		return "sing-box"
	}
	return "xray"
}

// prepareManagedCase does what a managed case needs no helper for — its
// ports, link and certificate — and returns what finishes it once the helper
// is there: the Vision cover, the helper's settings, and the engine. It
// returns nil, with c.skip set, when the case cannot run at all.
func (s *ConnTestIran) prepareManagedCase(c *connTestCase, used map[int]bool, o ConnTestOptions) func(binary string) string {
	port, targetPort := ctPickPort(used, false), ctPickPort(used, false)
	c.entry = ctPickPort(used, false)
	if port == 0 || targetPort == 0 || c.entry == 0 {
		c.skip = "no free ports for the managed test"
		return nil
	}
	token := ctCaseToken(s.link.Tok, c.kind, c.tr)
	spec := TunnelSpec{Role: "server", Transport: "tcp", Name: c.name, Token: token,
		BindAddr: net.JoinHostPort("127.0.0.1", strconv.Itoa(targetPort)),
		Ports:    []string{fmt.Sprintf("127.0.0.1:%d=127.0.0.1:%d", c.entry, s.link.TCP)}}
	ApplyPreset(&spec, s.link.Preset)
	// On the spec before its link is made, so the kharej gets it too.
	spec.SetEncryption(ctManagedEncryption)
	// Reuse the existing reverse link's paired engine tuning; helper settings
	// are exchanged only through the authenticated test coordinator.
	var err error
	c.link, err = DecodeShareLink(pendingReverseLink(spec, s.link.Host, linkExtras{}))
	if err != nil {
		c.skip = err.Error()
		return nil
	}
	c.link.Tr, c.link.Port, c.link.Name = c.tr, strconv.Itoa(port), c.name
	settings := ctCarrierSettings{TargetPort: targetPort, ServerName: "conntest.backpack.invalid"}
	public := net.JoinHostPort(ctBindHost(s.link.Host), strconv.Itoa(port))
	var cert, key string
	if c.tr != "vision" {
		cert, key, settings.CA, err = ctCertificate(s.dir, c.name, s.link.Host)
		if err != nil {
			c.skip = "creating the test certificate: " + err.Error()
			return nil
		}
	}
	return func(binary string) string {
		coverHost, coverTarget := "", strings.TrimSpace(o.VisionTarget)
		if c.tr == "vision" {
			var why string
			if coverHost, coverTarget, why = s.managedVisionCover(o, coverTarget, binary); why != "" {
				return why
			}
		}
		switch c.tr {
		case "naive":
			spec.NaiveServer = config.NaiveServerConfig{Binary: binary, Listen: public,
				Username: "backpack", Password: token, Certificate: cert, Key: key}
		case "xhttp":
			spec.XrayServer = config.XrayServerConfig{Binary: binary, Listen: public, Mode: c.tr,
				UUID: ctUUID(token), ServerName: settings.ServerName, Path: "/" + token,
				Certificate: cert, Key: key}
		case "vision":
			private, public2, err := managedVisionKey("")
			if err != nil {
				return err.Error()
			}
			settings.PublicKey = public2
			settings.ServerName, settings.ShortID = coverHost, token[:16]
			spec.XrayServer = config.XrayServerConfig{Binary: binary, Listen: public, Mode: c.tr,
				UUID: ctUUID(token), ServerName: coverHost, PrivateKey: private, ShortID: settings.ShortID,
				Target: coverTarget}
		}
		if err := validateManagedSpec(spec); err != nil {
			return "invalid helper settings: " + err.Error()
		}
		engine, err := startCTEngine(s.dir, c.name, ctQuiet(spec.Render()))
		if err != nil {
			return "could not start here: " + err.Error()
		}
		s.mu.Lock()
		s.engines = append(s.engines, engine)
		if c.tr == "vision" {
			s.visionTarget = coverTarget
		}
		s.mu.Unlock()
		body, _ := json.Marshal(settings)
		s.coord.mu.Lock()
		if s.coord.carriers == nil {
			s.coord.carriers = make(map[string]string)
		}
		s.coord.carriers[c.tr] = gzipB64(body)
		s.coord.mu.Unlock()
		return ""
	}
}

// managedVisionCover is the cover the Vision case borrows: the one named,
// or the first suggestion that passes from here through binary.
func (s *ConnTestIran) managedVisionCover(o ConnTestOptions, coverTarget, binary string) (host, target, why string) {
	if coverTarget == "" {
		ctx := o.Context
		if ctx == nil {
			ctx = context.Background()
		}
		// The temporary loopback helpers emit banners and generic deployment
		// warnings. Keep them out of the menu without discarding diagnostics.
		s.mu.Lock()
		s.visionLog = filepath.Join(s.dir, "vision-cover.log")
		log := s.visionLog
		s.mu.Unlock()
		output, openErr := os.OpenFile(log, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
		if openErr != nil {
			return "", "", "creating Vision probe diagnostics: " + openErr.Error()
		}
		defer output.Close()
		ctx = naive.WithHelperOutput(ctx, output)
		var err error
		coverTarget, err = ctFindVisionCover(ctx, append(append([]string(nil), visionCoverSuggestions...), ctVisionCoverExtras...),
			func(ctx context.Context, target string) error {
				fmt.Fprintf(output, "\nVision cover probe: %s\n", target)
				if err := ctProbeVisionCover(ctx, target, nil); err != nil {
					return err
				}
				return ctProbeVisionTransport(ctx, target, binary)
			})
		if err != nil {
			return "", "", err.Error()
		}
	}
	host, _, err := net.SplitHostPort(coverTarget)
	if err != nil || host == "" || net.ParseIP(host) != nil {
		return "", "", "set a Vision cover endpoint (reachable TLS 1.3/H2 hostname:port) on Iran"
	}
	return host, coverTarget, ""
}

// ctManagedEncryption is what the HTTPS test tunnels (Naive, XHTTP, Vision)
// run inside their helpers: none in the Connection Test itself, which
// measures the transport; a test sets stealth or stealth+ to carry traffic
// through them.
var ctManagedEncryption = config.EncNone

func ctManagedClient(ctx context.Context, link ConnTestLink, c ShareLink, dir string) (TunnelSpec, error) {
	tool := "xray"
	if c.Tr == "naive" {
		tool = "naive"
	}
	binary, err := connTestHelperBinary(tool)
	if err != nil {
		return TunnelSpec{}, err
	}
	reply, err := ctAskContext(ctx, link.Host, link.Coord, "carrier "+link.Tok+" "+c.Tr)
	if err != nil || !strings.HasPrefix(reply, "carrier ") {
		return TunnelSpec{}, fmt.Errorf("could not fetch %s helper settings: %v", c.Tr, err)
	}
	body, err := unGzipB64(strings.TrimPrefix(reply, "carrier "))
	var settings ctCarrierSettings
	if err != nil || json.Unmarshal(body, &settings) != nil || settings.TargetPort < 1 || settings.TargetPort > 65535 {
		return TunnelSpec{}, errors.New("invalid managed test settings")
	}
	// Use the same paired mapping as production Setup Links. Test trust is
	// written inside the disposable directory rather than the persistent store.
	paired := c
	paired.InnerPort = strconv.Itoa(settings.TargetPort)
	paired.HelperUser, paired.HelperPassword = "backpack", c.Tok
	paired.HelperUUID, paired.HelperSNI = ctUUID(c.Tok), settings.ServerName
	paired.HelperPublicKey, paired.HelperShortID = settings.PublicKey, settings.ShortID
	if c.Tr == "xhttp" {
		paired.HelperPath = "/" + c.Tok
	}
	spec := reverseClientFromLink(paired, link.Host)
	var ca string
	if c.Tr != "vision" {
		if settings.CA == "" {
			return TunnelSpec{}, errors.New("the managed TLS test has no trust certificate")
		}
		if _, err := managedLinkCertificates(settings.CA); err != nil {
			return TunnelSpec{}, err
		}
		ca = filepath.Join(dir, c.Tr+".crt")
		if err := os.WriteFile(ca, []byte(settings.CA), 0600); err != nil {
			return TunnelSpec{}, err
		}
	}
	if c.Tr == "naive" {
		spec.NaiveClient.Binary, spec.NaiveClient.CAFile = binary, ca
	} else {
		spec.XrayClient.Binary, spec.XrayClient.CAFile = binary, ca
	}
	return spec, validateManagedSpec(spec)
}

// Joined is closed once the kharej has checked in.
func (s *ConnTestIran) Joined() <-chan struct{} { return s.coord.joined }

// Kharej is the address the kharej checked in from.
func (s *ConnTestIran) Kharej() string { return s.coord.peerAddr() }

// Run tests every tunnel once the kharej has joined, and publishes the
// verdict for the kharej to fetch. progress is told about each tunnel as it
// comes up or fails; it may be nil.
//
// Every tunnel is reported once at the start, skipped ones included, and each
// running one again after every echo, so a screen can show the test as it
// goes. progress is called from several goroutines at once.
func (s *ConnTestIran) Run(ctx context.Context, progress func(int, ConnTestResult)) []ConnTestResult {
	s.settlePending()
	kharej := s.Kharej()
	s.coord.mu.Lock()
	for _, c := range s.cases {
		c.httpsProbe = s.coord.httpsProbes[c.tr]
		if c.skip == "" && s.coord.skipped[c.tr] {
			c.skip = "managed helper could not start on kharej; see its local diagnostic"
		}
		if c.skip == "" && s.coord.skipped[c.kind+"/"+c.tr] {
			c.skip = "test could not start on Kharej; see its local diagnostic"
		}
	}
	s.coord.mu.Unlock()
	for _, c := range s.cases {
		if c.kind != "direct" || c.skip != "" || c.ready {
			continue
		}
		if c.native != nil {
			body, err := c.native(kharej)
			if err == nil {
				var e *ctEngine
				if e, err = startCTEngine(s.dir, c.name, body); err == nil {
					s.mu.Lock()
					s.engines = append(s.engines, e)
					s.mu.Unlock()
				}
			}
			if err != nil {
				c.skip = "could not start here: " + err.Error()
			}
			continue
		}
		if l3.KernelCarrier(c.l3.Carrier) {
			// A GRE link names the kharej alone; there is no port to agree.
			c.l3.Addr = strings.Trim(kharej, "[]")
		} else {
			_, port, _ := net.SplitHostPort(c.l3.Addr)
			port = s.coord.directPort(c.tr, port)
			c.l3.Addr = net.JoinHostPort(kharej, port)
		}
		_, body, err := directBodyFromSpec(c.l3)
		if err == nil {
			var e *ctEngine
			if e, err = startCTEngine(s.dir, c.name, body); err == nil {
				s.mu.Lock()
				s.engines = append(s.engines, e)
				s.mu.Unlock()
			}
		}
		if err != nil {
			c.skip = "could not start here: " + err.Error()
		}
	}

	results := make([]ConnTestResult, len(s.cases))
	var mu sync.Mutex
	reportRow := func(i int, r ConnTestResult) {
		r = ctHTTPSResult(r, s.cases[i])
		mu.Lock()
		results[i] = r
		mu.Unlock()
		if progress != nil {
			progress(i, r)
		}
	}
	for i, c := range s.cases {
		results[i] = ConnTestResult{Kind: c.kind, Transport: c.tr, Status: ctTesting, Total: c.soak().n, Gaming: c.gaming}
		results[i] = ctHTTPSResult(results[i], c)
		if c.skip != "" {
			results[i].Status, results[i].Detail = ctSkipped, c.skip
		}
	}
	// The kharej sees the same rows, a question at a time.
	s.coord.setLive(func() []ConnTestResult {
		mu.Lock()
		defer mu.Unlock()
		return append([]ConnTestResult(nil), results...)
	})
	if progress != nil {
		for i, r := range results {
			progress(i, r)
		}
	}

	var wg sync.WaitGroup
	for i, c := range s.cases {
		if c.skip != "" {
			continue
		}
		wg.Add(1)
		go func(i int, c *connTestCase) {
			defer wg.Done()
			report := func(r ConnTestResult) {
				reportRow(i, r)
			}
			if c.kind == "spoof" {
				s.spoofProbe(ctx, c, kharej, report)
				return
			}
			ctProbe(ctx, c, s.link.L3, report)
		}(i, c)
	}
	wg.Wait()
	// Stability probes finish before any bandwidth test starts. Heavy traffic
	// must not change another tunnel's loss/RTT or share its speed measurement.
	speeds := map[int]ctSpeedResult{}
	queued := 0
	for _, r := range results {
		if r.Phase == "speed-queued" {
			queued++
		}
	}
	for i, c := range s.cases {
		r := results[i]
		if r.Phase != "speed-queued" {
			continue
		}
		if ctx.Err() != nil {
			r.Status, r.Detail, r.Phase = ctUnstable, "stopped before speed test", ""
			reportRow(i, r)
			continue
		}
		r.Phase, r.Detail = "speed", "measuring download and upload"
		reportRow(i, r)
		speed, err := ctSpeed(ctx, func() (net.Conn, error) { return ctDial(ctx, c, s.link.L3) })
		r.Phase, r.Detail = "", ""
		if err != nil {
			r.Status, r.Detail = ctUnstable, "carried every echo, but the speed test did not finish ("+ctShortErr(err)+")"
		} else {
			speeds[i] = speed
			ctPutSpeed(&r, speed)
			if queued > 1 {
				r.Phase = ctPhaseAgain
			}
		}
		reportRow(i, r)
	}
	// A second pass in the opposite order, each tunnel keeping its better
	// figures. One pass does not give every tunnel the same path: the first
	// has it fresh, the last runs after minutes of load, when a provider's
	// burst allowance or a shaper's patience may be spent. In reverse the
	// last goes first, so no figure rests on its place in the queue.
	//
	// Only the leaders are measured again. A second pass over twenty tunnels
	// took as long as the first and could only reorder rows far from winning.
	again := ctContenders(speeds)
	for i := range s.cases {
		if r := results[i]; r.Phase == ctPhaseAgain && !again[i] {
			r.Phase = ""
			reportRow(i, r)
		}
	}
	if len(again) > 0 {
		for i := len(s.cases) - 1; i >= 0; i-- {
			if !again[i] {
				continue
			}
			first := speeds[i]
			c, r := s.cases[i], results[i]
			if ctx.Err() != nil {
				r.Phase = ""
				reportRow(i, r)
				continue
			}
			r.Phase, r.Detail = ctPhaseSecond, "second pass, in reverse order"
			reportRow(i, r)
			ctPutSpeed(&r, ctSpeedAgain(ctx, func() (net.Conn, error) { return ctDial(ctx, c, s.link.L3) }, first))
			reportRow(i, r)
		}
	}

	// The kharej's path-MTU measurement, which it has usually sent long before.
	pmtu := 0
	select {
	case pmtu = <-s.coord.pmtu:
	case <-time.After(15 * time.Second):
	case <-ctx.Done():
	}
	s.ctExplain(results)
	s.best = ctComputeBest(results, s.cases, pmtu, s.dir)
	s.best.Host, s.best.Family = s.link.Host, ctFamily(s.link.Host)
	if s.best.Family == "IPv6" && s.best.MSS > 0 {
		s.best.MSS = pmtu - 60
	}
	s.coord.publish(results, s.best)
	return results
}

// A row's phases in the second speed pass: measured once and waiting for it,
// with the first pass's figures already in it, then being measured again.
const (
	ctPhaseAgain  = "speed-again"
	ctPhaseSecond = "speed-second"
)

// ctSpeedContenders is how many of the fastest rows are measured a second
// time.
const ctSpeedContenders = 5

// ctContenders picks the rows the second pass measures: the fastest few, and
// none when there is only one row, which has nothing to be compared with.
func ctContenders(speeds map[int]ctSpeedResult) map[int]bool {
	if len(speeds) < 2 {
		return nil
	}
	rows := make([]int, 0, len(speeds))
	for i := range speeds {
		rows = append(rows, i)
	}
	sort.Slice(rows, func(a, b int) bool {
		x, y := speeds[rows[a]].download, speeds[rows[b]].download
		return x > y || x == y && rows[a] < rows[b]
	})
	out := map[int]bool{}
	for _, i := range rows[:min(len(rows), ctSpeedContenders)] {
		out[i] = true
	}
	return out
}

// ctPutSpeed writes a passed speed test into its row.
func ctPutSpeed(r *ConnTestResult, speed ctSpeedResult) {
	r.Status, r.Mbps, r.UploadMbps, r.SpeedStable = ctOK, speed.download, speed.upload, speed.stable
	r.PeakMbps, r.UploadPeakMbps, r.SpeedStreams = speed.downloadPeak, speed.uploadPeak, speed.streams
	r.Phase, r.Detail = "", ""
	if !speed.stable {
		r.Detail = "speed varied during the sample; repeat to confirm"
	}
}

// Best is the recommendation the finished test came to.
func (s *ConnTestIran) Best() ConnTestBest { return s.best }

// spoofProbe is the IP Spoofing Tester, run in one direction with the one
// forged source, and judged the way the tester judges it: by how many of its
// probes arrived from that source. The Iran server sends and the kharej counts
// for one row, the other way round for the other; the kharej hands its count
// over through the coordinator.
func (s *ConnTestIran) spoofProbe(ctx context.Context, c *connTestCase, kharej string, report func(ConnTestResult)) {
	n := s.link.SpoofN
	r := ConnTestResult{Kind: c.kind, Transport: c.tr, Status: ctTesting, Total: n}
	report(r)
	forged := net.ParseIP(s.link.SpoofSrc)
	type count struct {
		arrived int
		err     error // nothing can be judged
		sendErr error // sending stopped part-way; what arrived still counts
	}
	finished := make(chan count, 1)
	start := time.Now()
	switch c.tr {
	case ctSpoofToKharej:
		go func() {
			// The kharej's receiver opens as it checks in; a moment's grace.
			ctSleep(ctx, 2*time.Second)
			// A send that fails part-way — a firewall on this server refusing
			// the rest — still leaves what went before it on the wire, so the
			// verdict is still what the kharej counted.
			sendErr := spooftest.RunSender(spooftest.SenderConfig{
				Context: ctx,
				Token:   s.link.Tok, TargetIP: net.ParseIP(kharej), DstPort: uint16(s.link.SpoofK),
				Attempts: n, Delay: time.Second, IPs: []net.IP{forged},
			})
			select {
			case got := <-s.coord.spoofArrived:
				if got == 0 && sendErr != nil {
					finished <- count{err: sendErr}
					return
				}
				finished <- count{arrived: got, sendErr: sendErr}
			case <-time.After(45 * time.Second):
				if sendErr == nil {
					sendErr = errors.New("the kharej never reported what arrived")
				}
				finished <- count{err: sendErr}
			case <-ctx.Done():
				finished <- count{err: ctx.Err()}
			}
		}()
	default: // ctSpoofToIran
		go func() {
			res, err := spooftest.RunReceiver(spooftest.ReceiverConfig{
				Context: ctx,
				Token:   s.link.Tok, Port: uint16(s.link.SpoofI), Attempts: n,
				Window: time.Duration(n)*time.Second + 20*time.Second,
			})
			finished <- count{arrived: ctArrivedFrom(res, forged), err: err}
		}()
	}

	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			r.Status, r.Detail = ctUnstable, "stopped before the spoofing test completed"
			if r.OK == 0 {
				r.Status = ctDown
			}
			report(r)
			return
		case got := <-finished:
			r.Tried, r.OK = n, got.arrived
			switch {
			case got.err != nil:
				r.Status, r.OK, r.Detail = ctDown, 0, got.err.Error()
			case got.arrived == 0:
				r.Status = ctDown
				r.Detail = "no probe from " + s.link.SpoofSrc + " arrived — a private source is often dropped " +
					"on the way; a public one may pass (Manage → IP Spoofing Tester)"
				if c.tr == ctSpoofToIran {
					if why := ctStrictRPFilter(); why != "" {
						r.Detail = why
					}
				}
			case float64(n-got.arrived)*100/float64(n) <= 20: // the tester's default pass mark
				r.Status = ctOK
			default:
				r.Status = ctUnstable
			}
			if got.err == nil && got.sendErr != nil {
				r.Detail = "sending stopped part-way: " + got.sendErr.Error()
			}
			report(r)
			return
		case <-tick.C:
			// Probes go out one a second from the moment the far side starts.
			if sent := int(time.Since(start) / time.Second); sent <= n {
				r.Tried = sent
				report(r)
			}
		}
	}
}

// ctArrivedFrom is how many distinct probes arrived from ip.
func ctArrivedFrom(results []spooftest.Result, ip net.IP) int {
	for _, r := range results {
		if r.IP.Equal(ip) {
			return r.Arrived
		}
	}
	return 0
}

// ctKharejSpoof is the kharej's half of the spoofing check: it counts the Iran
// server's probes and reports the count, and sends its own.
func ctKharejSpoof(ctx context.Context, link ConnTestLink, root bool) {
	n := link.SpoofN
	forged := net.ParseIP(link.SpoofSrc)
	go func() {
		res, err := spooftest.RunReceiver(spooftest.ReceiverConfig{
			Context: ctx,
			Token:   link.Tok, Port: uint16(link.SpoofK), Attempts: n,
			Window: time.Duration(n)*time.Second + 20*time.Second,
		})
		got := 0
		if err == nil {
			got = ctArrivedFrom(res, forged)
		}
		for i := 0; i < 8 && ctx.Err() == nil; i++ {
			if reply, err := ctAskContext(ctx, link.Host, link.Coord, fmt.Sprintf("spoof %s %d", link.Tok, got)); err == nil && reply == "ok" {
				return
			}
			ctSleep(ctx, 2*time.Second)
		}
	}()
	if root {
		go func() {
			ctSleep(ctx, 2*time.Second)
			_ = spooftest.RunSender(spooftest.SenderConfig{
				Context: ctx,
				Token:   link.Tok, TargetIP: net.ParseIP(ctIPv4Context(ctx, link.Host)), DstPort: uint16(link.SpoofI),
				Attempts: n, Delay: time.Second, IPs: []net.IP{forged},
			})
		}()
	}
}

// Fetched is closed once the kharej has collected the verdict.
func (s *ConnTestIran) Fetched() <-chan struct{} { return s.coord.fetched }

// Close stops every engine and the coordinator and removes the test's files.
func (s *ConnTestIran) Close() {
	if s == nil {
		return
	}
	s.mu.Lock()
	engines := s.engines
	s.engines = nil
	s.mu.Unlock()
	ctStopAll(engines)
	if s.coord != nil {
		s.coord.close()
	}
	os.RemoveAll(s.dir)
}

// ctProbe pushes traffic through one tunnel and judges it.
// report is told the tunnel's state whenever it changes: after every echo,
// and once more with the verdict, which is also returned.
// ctSoakPlan is how many echoes a tunnel must carry and how far apart they are.
type ctSoakPlan struct {
	n     int
	every time.Duration
}

// The ordinary test paces one echo a second; the gaming test samples ten times
// a second, because a stutter lasts a fraction of one.
//
// The ordinary plan is built when it is asked for, not once at start: its
// length is connTestSoak, a variable a test shortens, and a copy taken at
// start would ignore that.
func ctSteadySoak() ctSoakPlan { return ctSoakPlan{connTestSoak, time.Second} }

var ctGamingSoak = ctSoakPlan{300, 100 * time.Millisecond}

// ctGamingMaxLoss is the most loss, in percent, a gaming row can have and still
// be called good: one echo in a hundred.
const ctGamingMaxLoss = 1.0

func (c *connTestCase) soak() ctSoakPlan {
	if c.gaming {
		return ctGamingSoak
	}
	return ctSteadySoak()
}

func ctProbe(ctx context.Context, c *connTestCase, l3Echo int, report func(ConnTestResult)) ConnTestResult {
	plan := c.soak()
	r := ConnTestResult{Kind: c.kind, Transport: c.tr, Status: ctTesting, Total: plan.n, Gaming: c.gaming}
	say := func(string) {
		if report != nil {
			report(r)
		}
	}
	dial := func() (net.Conn, error) {
		return ctDial(ctx, c, l3Echo)
	}

	// Up: the first echo that comes back.
	start := time.Now()
	var conn net.Conn
	for conn == nil {
		if ctx.Err() != nil {
			r.Status, r.Detail = ctDown, "stopped"
			say("")
			return r
		}
		if time.Since(start) > connectWaitFor(c) {
			r.Status, r.Detail = ctDown, fmt.Sprintf("never carried traffic in %s", connectWaitFor(c))
			if c.tr == "spoof" {
				r.Detail += " — the forged source was dropped: by the provider on the way out, " +
					"or by a strict rp_filter on the kharej"
			}
			r.Detail += ctNeedsV2Note(c.kind, c.tr)
			say("never came up")
			return r
		}
		if cn, err := dial(); err == nil {
			stopClose := context.AfterFunc(ctx, func() { cn.Close() })
			echoErr := ctEcho(cn, c.udp)
			stopClose()
			if echoErr == nil {
				conn = cn
				break
			}
			cn.Close()
		}
		ctSleep(ctx, time.Second)
	}
	r.Connect = time.Since(start).Seconds()
	say(fmt.Sprintf("up after %.0fs", r.Connect))

	// Staying up: an echo a second over the same connection, and a new one
	// only when that one is lost — which is exactly what a user's connection
	// would see.
	var rtt time.Duration
	var firstLoss time.Duration
	soakStart := time.Now()
	// Every row waits for the slowest one before the speed tests start, and an
	// echo that never comes back costs ctEchoTimeout: sixty of them held the
	// whole test for four minutes, three hundred gaming ones for twenty. So a
	// tunnel gets the soak's own length again to wait on lost echoes, and then
	// no more — it cannot pass by then.
	var lost time.Duration
	patience := time.Duration(plan.n) * plan.every
	for i := 0; i < plan.n && lost < patience && ctx.Err() == nil; i++ {
		ctSleep(ctx, time.Until(soakStart.Add(time.Duration(i)*plan.every)))
		if ctx.Err() != nil {
			break
		}
		r.Tried++
		if conn == nil {
			dialStart := time.Now()
			cn, err := dial()
			if err != nil {
				lost += time.Since(dialStart)
				if firstLoss == 0 {
					firstLoss = time.Since(soakStart)
				}
				say("")
				continue
			}
			conn = cn
		}
		t0 := time.Now()
		active := conn
		stopClose := context.AfterFunc(ctx, func() { active.Close() })
		err := ctEcho(conn, c.udp)
		stopClose()
		if err != nil {
			conn.Close()
			conn = nil
			lost += time.Since(t0)
			if firstLoss == 0 {
				firstLoss = time.Since(soakStart)
			}
			say("")
			continue
		}
		r.OK++
		took := time.Since(t0)
		rtt += took
		c.rtts = append(c.rtts, took)
		say("")
	}
	if r.Tried == plan.n {
		ctSleep(ctx, time.Until(soakStart.Add(time.Duration(plan.n)*plan.every)))
	}
	if conn != nil {
		conn.Close()
	}
	if r.OK > 0 {
		r.RTTms = int((rtt / time.Duration(r.OK)).Milliseconds())
	}

	switch {
	case ctx.Err() != nil:
		r.Status, r.Detail = ctUnstable, "stopped before the test completed"
		if r.OK == 0 {
			r.Status = ctDown
		}
	case c.gaming && r.Tried == plan.n && r.OK > 0 && float64(plan.n-r.OK)/float64(plan.n)*100 <= ctGamingMaxLoss:
		// No speed test in this mode: a row that held, with at most one echo
		// in a hundred lost, is done.
		r.Status = ctOK
	case r.OK == plan.n && r.Tried == plan.n:
		if c.udp || c.gaming {
			r.Status = ctOK
		} else {
			r.Phase, r.Detail = "speed-queued", "stability passed; waiting for speed test"
		}
	case r.OK == 0:
		r.Status = ctDown
		r.Detail = fmt.Sprintf("came up, then carried nothing (lost after %.0fs)", firstLoss.Seconds())
	default:
		r.Status = ctUnstable
		if firstLoss > 0 {
			r.Detail = fmt.Sprintf("first loss after %.0fs", firstLoss.Seconds())
		}
	}
	if r.Tried < plan.n && ctx.Err() == nil {
		r.Detail = strings.TrimPrefix(r.Detail+fmt.Sprintf("; given up after %d of %d echoes", r.Tried, plan.n), "; ")
	}
	if c.gaming {
		q := ctQuality(r, c.rtts)
		r.JitterMs, r.WorstMs = int(q.Jitter.Milliseconds()), int(q.Max.Milliseconds())
		r.LossPct = math.Round(q.LossPercent()*10) / 10
	}
	say("done: " + r.Status)
	return r
}

func ctDial(ctx context.Context, c *connTestCase, l3Echo int) (net.Conn, error) {
	proto, addr := "tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(c.entry))
	if c.udp {
		proto = "udp"
	}
	d := &net.Dialer{Timeout: 3 * time.Second}
	if c.kind == "direct" && c.tr != l3.CarrierPck {
		addr = net.JoinHostPort(c.peerIP, strconv.Itoa(l3Echo))
		// Through a TUN the test's own TCP is what crosses the path, so it
		// asks for the congestion control every tunnel socket gets. On the
		// system default (cubic) a lossy long path held a direct tunnel to a
		// fraction of what the reverse ones, all BBR, were measured at.
		d.Control = network.CongestionControl
	}
	return d.DialContext(ctx, proto, addr)
}

// connectWaitFor is how long a tunnel is given to come up. The direct ones
// wait for the kharej to have built its interface as well.
func connectWaitFor(c *connTestCase) time.Duration {
	if c.kind == "direct" {
		return connTestConnectWait + 30*time.Second
	}
	return connTestConnectWait
}

// ctEcho sends a small random payload and requires it back unchanged.
func ctEcho(c net.Conn, udp bool) error {
	msg := make([]byte, 512)
	_, _ = rand.Read(msg)
	_ = c.SetDeadline(time.Now().Add(ctEchoTimeout))
	defer c.SetDeadline(time.Time{})
	if n, err := c.Write(msg); err != nil {
		return err
	} else if n != len(msg) {
		return io.ErrShortWrite
	}
	got := make([]byte, len(msg))
	if udp {
		n, err := c.Read(got)
		if err != nil {
			return err
		}
		got = got[:n]
	} else if _, err := io.ReadFull(c, got); err != nil {
		return err
	}
	if !bytes.Equal(got, msg) {
		return errors.New("the echo came back different")
	}
	return nil
}

func ctSleep(ctx context.Context, d time.Duration) {
	if d <= 0 {
		return
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}

// ctPickPort is a random port free on this server (for TCP, and for UDP as
// well when both is set) and not already given to another part of the test.
// The kharej's echo ports are picked here too; they are random, so a clash
// there is unlikely, and a tunnel that meets one reports it.
//
// It stays below the kernel's ephemeral range. The port is free only when
// checked and is bound later by an engine, and meanwhile every outgoing
// connection on the server draws its source port from that range: one could
// take the number first, and the tunnel listening there would never come up.
// See internal/testport for the same failure in the test suites.
func ctPickPort(used map[int]bool, both bool) int {
	for i := 0; i < 500; i++ {
		var b [2]byte
		_, _ = rand.Read(b[:])
		p := 20000 + (int(b[0])<<8|int(b[1]))%(ephemeralDefaultLow-20000)
		if used[p] {
			continue
		}
		l, err := net.Listen("tcp", fmt.Sprintf(":%d", p))
		if err != nil {
			continue
		}
		l.Close()
		if both {
			u, err := net.ListenPacket("udp", fmt.Sprintf(":%d", p))
			if err != nil {
				continue
			}
			u.Close()
		}
		used[p] = true
		return p
	}
	return 0
}

// ctFreeL3Block is a 10.10.N. block no tunnel on this server uses, from the
// top of the range the wizard counts up from, one per direct tunnel under
// test.
func ctFreeL3Block(i int) string {
	skip := i
	for n := 250; n > 0; n-- {
		block := fmt.Sprintf("10.10.%d.", n)
		if l3BlockOwner(block+"1") != "" {
			continue
		}
		if skip == 0 {
			return block
		}
		skip--
	}
	return fmt.Sprintf("10.10.%d.", 250-i)
}

// ctQuiet turns off the kernel tuning in a reverse config: it is for a
// tunnel that stays, and the tunnels here last two minutes.
func ctQuiet(body string) string {
	for _, table := range []string{"[server]\n", "[client]\n"} {
		body = strings.Replace(body, table, table+"skip_optz = true\n", 1)
	}
	return body
}

// ctEngine is one engine process under test.
type ctEngine struct {
	name string
	cmd  *exec.Cmd
	log  string
	done chan struct{}
}

func startCTEngine(dir, name, body string) (*ctEngine, error) {
	bin, err := connTestBinary()
	if err != nil {
		return nil, err
	}
	cfg := filepath.Join(dir, name+".toml")
	if err := os.WriteFile(cfg, []byte(body), 0o600); err != nil {
		return nil, err
	}
	logPath := filepath.Join(dir, name+".log")
	f, err := os.Create(logPath)
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(bin, "-c", cfg)
	cmd.Stdout, cmd.Stderr = f, f
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		f.Close()
		return nil, fmt.Errorf("starting the %s engine: %w", name, err)
	}
	e := &ctEngine{name: name, cmd: cmd, log: logPath, done: make(chan struct{})}
	go func() {
		_ = cmd.Wait()
		f.Close()
		close(e.done)
	}()
	return e, nil
}

// exited reports whether the engine has stopped on its own, and the last
// thing it said.
func (e *ctEngine) exited() (bool, string) {
	select {
	case <-e.done:
		return true, ctLastLine(e.log)
	default:
		return false, ""
	}
}

// ctStopAll stops engines the way systemd would — asked first, so each takes
// down its interface and firewall rules — and kills what is still there.
func ctStopAll(engines []*ctEngine) {
	for _, e := range engines {
		select {
		case <-e.done:
		default:
			_ = e.cmd.Process.Signal(syscall.SIGTERM)
		}
	}
	deadline := time.NewTimer(connTestStopWait)
	defer deadline.Stop()
	expired := false
	for _, e := range engines {
		if expired {
			select {
			case <-e.done:
				continue
			default:
				_ = syscall.Kill(-e.cmd.Process.Pid, syscall.SIGKILL)
				<-e.done
				continue
			}
		}
		select {
		case <-e.done:
		case <-deadline.C:
			expired = true
			_ = syscall.Kill(-e.cmd.Process.Pid, syscall.SIGKILL)
			<-e.done
		}
	}
}

func ctLastLine(path string) string {
	b, _ := os.ReadFile(path)
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if l := strings.TrimSpace(lines[i]); l != "" {
			return l
		}
	}
	return ""
}

// The coordinator: one question and one answer per connection, over TCP and
// over UDP, so that a path cutting flows after a few packets — or one that
// carries only one of the two — still lets the two sides talk.
//
//	config <token>  → config <c>  the test, for the kharej to build its end from
//	hello <token>   → ok          the kharej is in; its address is noted
//	result <token>  → wait | done <verdict>
type ctCoordinator struct {
	tok         string
	tcp         net.Listener
	udp         net.PacketConn
	mu          sync.Mutex
	peer        string
	verdict     string
	config      string            // the answer to "config"; see ctConfig
	carriers    map[string]string // public helper settings, fetched one small packet at a time
	httpsProbes map[string]string // bounded preflight codes; frozen when Kharej joins
	skipped     map[string]bool   // managed cases unavailable on kharej
	directPorts map[string]string // direct listener ports selected on Kharej
	live        func() []ConnTestResult
	// What Iran waits for from the kharej, and how it takes it; nil when
	// nothing waits. See conntesthelpers.go.
	helperNeeds func() []string
	helperPut   func(tool, archive string) error
	// kharejFirewall is what the kharej reported its firewall drops.
	kharejFirewall string
	joined         chan struct{}
	fetched        chan struct{}
	joinOne        sync.Once
	fetchOn        sync.Once
	sockets        ctEchoes
	slots          chan struct{}
	// spoofArrived is the kharej's count of the Iran server's forged probes.
	spoofArrived chan int
	spoofOnce    sync.Once
	// pmtu is the path MTU the kharej measured.
	pmtu     chan int
	pmtuOnce sync.Once

	// Installed before the suite link is exposed; immutable thereafter.
	routeUnavailable func(int) bool
	stopped          bool
}

func startCTCoordinator(port int, tok string) (*ctCoordinator, error) {
	c := &ctCoordinator{tok: tok, joined: make(chan struct{}), fetched: make(chan struct{}), slots: make(chan struct{}, 128),
		spoofArrived: make(chan int, 1), pmtu: make(chan int, 1)}
	var err error
	if c.tcp, err = net.Listen("tcp", fmt.Sprintf(":%d", port)); err != nil {
		return nil, err
	}
	if c.udp, err = net.ListenPacket("udp", fmt.Sprintf(":%d", port)); err != nil {
		c.tcp.Close()
		return nil, err
	}
	go c.serveTCP()
	go c.serveUDP()
	return c, nil
}

func (c *ctCoordinator) serveTCP() {
	for {
		conn, err := c.tcp.Accept()
		if err != nil {
			return
		}
		select {
		case c.slots <- struct{}{}:
		default:
			conn.Close()
			continue
		}
		c.sockets.add(conn)
		go func() {
			defer func() { <-c.slots; c.sockets.remove(conn) }()
			defer conn.Close()
			_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
			br := bufio.NewReader(io.LimitReader(conn, 512))
			line, err := br.ReadString('\n')
			if err != nil {
				return
			}
			if strings.HasPrefix(line, "helper-put ") {
				// The archive follows the line: what the reader holds, then
				// the rest of the connection.
				rest := io.MultiReader(io.LimitReader(br, int64(br.Buffered())), conn)
				if reply := c.serveHelperPut(conn, line, rest); reply != "" {
					_, _ = conn.Write([]byte(reply + "\n"))
				}
				return
			}
			host, _, _ := net.SplitHostPort(conn.RemoteAddr().String())
			if reply := c.answer(line, host); reply != "" {
				n, err := conn.Write([]byte(reply + "\n"))
				if err == nil && n == len(reply)+1 && (strings.HasPrefix(reply, "done ") || reply == "stopped" && ctStopAcknowledged(line)) {
					// The peer reads to EOF. Publish Fetched only after its
					// full verdict has left this socket; a suite immediately
					// tears down this path before starting the next one.
					conn.Close()
					c.fetchOn.Do(func() { close(c.fetched) })
				}
			}
		}()
	}
}

func (c *ctCoordinator) serveUDP() {
	buf := make([]byte, 2048) // a path-MTU probe is up to a full frame
	for {
		n, from, err := c.udp.ReadFrom(buf)
		if err != nil {
			return
		}
		host, _, _ := net.SplitHostPort(from.String())
		line := string(buf[:n])
		if reply := c.answer(line, host); reply != "" {
			n, err := c.udp.WriteTo([]byte(reply+"\n"), from)
			if err == nil && n == len(reply)+1 && (strings.HasPrefix(reply, "done ") || reply == "stopped" && ctStopAcknowledged(line)) {
				c.fetchOn.Do(func() { close(c.fetched) })
			}
		}
	}
}

// Only the worker's lifecycle requests observe cancellation and return from
// the run. A background PMTU probe ignores other replies; counting it as a
// shutdown acknowledgement would close the coordinator before the worker hears.
func ctStopAcknowledged(line string) bool {
	f := strings.Fields(line)
	return len(f) >= 2 && (f[0] == "config" || f[0] == "hello" || f[0] == "result")
}

// answer is the coordinator's whole protocol. An empty answer is silence: a
// request without the token gets nothing, not even a refusal.
//
//	spoof <token> <n>  → ok      the kharej counted n forged probes
//	pmtu <token> <n> <pad> → pm <n>  a path-MTU probe of n bytes
//	pmtu <token> <n>   → ok      the path MTU the kharej measured
func (c *ctCoordinator) answer(line, from string) string {
	f := strings.Fields(line)
	if len(f) < 2 || !c.tokenOK(f[1]) {
		return ""
	}
	c.mu.Lock()
	stopped := c.stopped
	c.mu.Unlock()
	if stopped {
		return "stopped"
	}
	// A path-MTU probe: its padding is the point, and the answer is small.
	if f[0] == "pmtu" && len(f) == 4 {
		return "pm " + f[2]
	}
	if len(f) > 3 {
		return ""
	}
	if f[0] == "unavailable" && len(f) == 3 {
		c.mu.Lock()
		unavailable := c.routeUnavailable
		c.mu.Unlock()
		i, err := strconv.Atoi(f[2])
		if err == nil && unavailable != nil && unavailable(i) {
			return "ok"
		}
		return ""
	}
	if f[0] == "https-probe" && len(f) == 3 {
		tr, probe, ok := strings.Cut(f[2], ":")
		if !ok || !ctValidHTTPSProbe(tr, probe) {
			return ""
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.peer != "" {
			return "" // late/replayed reports must not alter a running measurement
		}
		if c.httpsProbes == nil {
			c.httpsProbes = make(map[string]string)
		}
		c.httpsProbes[tr] = probe
		return "ok"
	}
	if f[0] == "port" && len(f) == 3 {
		tr, port, ok := strings.Cut(f[2], ":")
		n, err := strconv.Atoi(port)
		if !ok || err != nil || n < 1 || n > 65535 || !ctPortCarrier(tr) {
			return ""
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		// Once the peer has checked in, an old/replayed request must not move
		// the endpoint underneath the running measurement.
		if c.peer != "" && c.directPorts[tr] != port {
			return ""
		}
		if c.directPorts == nil {
			c.directPorts = make(map[string]string)
		}
		c.directPorts[tr] = port
		return "ok"
	}
	if f[0] == "skip" && len(f) == 3 && ctSkippableCase(f[2]) {
		c.mu.Lock()
		if c.skipped == nil {
			c.skipped = make(map[string]bool)
		}
		c.skipped[f[2]] = true
		c.mu.Unlock()
		return "ok"
	}
	if f[0] == "kharej-firewall" && len(f) == 3 {
		// What the kharej's own firewall would drop, for Iran's failed rows.
		if raw, err := base64.RawURLEncoding.DecodeString(f[2]); err == nil && len(raw) <= 400 {
			c.mu.Lock()
			c.kharejFirewall = string(raw)
			c.mu.Unlock()
		}
		return "ok"
	}
	if f[0] == "carrier" && len(f) == 3 {
		c.mu.Lock()
		body := c.carriers[f[2]]
		c.mu.Unlock()
		if body != "" {
			return "carrier " + body
		}
		return ""
	}
	if f[0] == "pmtu" {
		n, err := strconv.Atoi(f[len(f)-1])
		if len(f) != 3 || err != nil || n < 0 {
			return ""
		}
		c.pmtuOnce.Do(func() { c.pmtu <- n })
		return "ok"
	}
	if f[0] == "spoof" {
		n, err := strconv.Atoi(f[len(f)-1])
		if len(f) != 3 || err != nil || n < 0 {
			return ""
		}
		// Asked again when an answer was lost; the first count is the count.
		c.spoofOnce.Do(func() { c.spoofArrived <- n })
		return "ok"
	}
	if len(f) != 2 {
		return ""
	}
	switch f[0] {
	case "helpers":
		c.mu.Lock()
		needs := c.helperNeeds
		c.mu.Unlock()
		if needs == nil {
			return "helpers"
		}
		return strings.TrimSpace("helpers " + strings.Join(needs(), " "))
	case "config":
		c.mu.Lock()
		cfg := c.config
		c.mu.Unlock()
		if cfg == "" {
			return ""
		}
		return "config " + cfg
	case "hello":
		c.mu.Lock()
		if c.peer == "" {
			c.peer = strings.TrimPrefix(from, "::ffff:")
		}
		c.mu.Unlock()
		c.joinOne.Do(func() { close(c.joined) })
		return "ok"
	case "result":
		c.mu.Lock()
		v, live := c.verdict, c.live
		c.mu.Unlock()
		if v == "" {
			if live == nil {
				return "wait"
			}
			raw, _ := json.Marshal(live())
			return "live " + gzipB64(raw)
		}
		return "done " + v
	}
	return ""
}

func (c *ctCoordinator) tokenOK(tok string) bool {
	return subtle.ConstantTimeCompare([]byte(tok), []byte(c.tok)) == 1
}

func (c *ctCoordinator) peerAddr() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.peer
}

func (c *ctCoordinator) directPort(tr, fallback string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if port := c.directPorts[tr]; port != "" {
		return port
	}
	return fallback
}

// ctPortCarrier is a direct carrier the kharej binds a port for, which it
// checks is free before Iran is told to dial it. xdi and spoof have no port.
func ctPortCarrier(tr string) bool {
	return tr == "pck" || tr == "sni"
}

func ctSkippableCase(value string) bool {
	if managedTransport(value) {
		return true
	} // old managed-helper command
	kind, tr, ok := strings.Cut(value, "/")
	if !ok {
		return false
	}
	if kind == "direct" && ctIsNativeTransport(tr) {
		return true
	}
	var cases []string
	switch kind {
	case "direct":
		cases = connTestDirect
	case "reverse":
		cases = connTestReverse
	default:
		return false
	}
	for _, candidate := range cases {
		if tr == candidate {
			return true
		}
	}
	return false
}

// Check both protocols on the receiving machine. Iran's random port can be
// occupied by a completely unrelated service on Kharej, especially one with
// many UDP sockets. This check changes only the temporary test's endpoint.
func ctKharejDirectPort(ctx context.Context, link ConnTestLink, tr string, used map[int]bool) (string, error) {
	port := ctPickPort(used, true)
	if port == 0 {
		return "", errors.New("no free local listener port")
	}
	line := fmt.Sprintf("port %s %s:%d", link.Tok, tr, port)
	for attempt := 0; attempt < 3 && ctx.Err() == nil; attempt++ {
		if reply, err := ctAskContext(ctx, link.Host, link.Coord, line); err == nil && reply == "ok" {
			return strconv.Itoa(port), nil
		}
		ctSleep(ctx, time.Second)
	}
	return "", errors.New("could not announce the free Kharej listener port to Iran")
}

// setConfig sets what the kharej is told the test is.
func (c *ctCoordinator) setConfig(cfg string) {
	c.mu.Lock()
	c.config = cfg
	c.mu.Unlock()
}

// setLive hands the coordinator the running test's rows, for the kharej's
// screen.
func (c *ctCoordinator) setLive(rows func() []ConnTestResult) {
	c.mu.Lock()
	c.live = rows
	c.mu.Unlock()
}

// ctVerdict is what the kharej fetches when the test is over.
type ctVerdict struct {
	Results []ConnTestResult `json:"r"`
	Best    ConnTestBest     `json:"b"`
}

func (c *ctCoordinator) publish(results []ConnTestResult, best ConnTestBest) {
	raw, _ := json.Marshal(ctVerdict{Results: results, Best: best})
	c.mu.Lock()
	c.verdict = gzipB64(raw)
	c.mu.Unlock()
}

func (c *ctCoordinator) close() {
	c.tcp.Close()
	c.udp.Close()
	c.sockets.close()
}

// ctAskContext puts one question to the coordinator over TCP and then UDP,
// stopping the dial and any pending reply when the test is cancelled.
func ctAskContext(ctx context.Context, host string, port int, line string) (string, error) {
	addr := net.JoinHostPort(host, strconv.Itoa(port))
	var last error
	for _, network := range []string{"tcp", "udp"} {
		conn, err := (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, network, addr)
		if err != nil {
			last = err
			continue
		}
		_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
		stopClose := context.AfterFunc(ctx, func() { conn.Close() })
		_, err = conn.Write([]byte(line + "\n"))
		if err == nil {
			// The rows of a whole test run past 8 KB once their details are
			// long; cut there, the verdict arrived damaged.
			var reply []byte
			if network == "udp" {
				buf := make([]byte, 64<<10)
				var n int
				n, err = conn.Read(buf)
				reply = buf[:n]
			} else {
				reply, err = io.ReadAll(io.LimitReader(conn, 1<<20))
			}
			if err == nil && len(reply) > 0 {
				stopClose()
				conn.Close()
				return strings.TrimSpace(string(reply)), nil
			}
		}
		stopClose()
		conn.Close()
		last = err
	}
	if last == nil {
		last = errors.New("no answer")
	}
	return "", last
}

// RunConnTestKharej is the kharej's side of a test: it builds its end of
// every tunnel in the link, checks in with the Iran side, waits for the
// verdict and prints it to out. live, when set, is handed the Iran side's rows
// every couple of seconds while the test runs. Everything it started is
// stopped before it returns.
func RunConnTestKharej(ctx context.Context, raw string, out io.Writer, live func([]ConnTestResult)) ([]ConnTestResult, ConnTestBest, error) {
	addr, err := parseConnTestLink(raw)
	if err != nil {
		return nil, ConnTestBest{}, err
	}
	if len(addr.Routes) > 0 {
		paths, err := runConnTestSuiteKharej(ctx, addr.Routes, out, nil)
		var rows []ConnTestResult
		for _, p := range paths {
			rows = append(rows, p.Rows...)
		}
		return rows, ConnTestSuiteBest(paths), err
	}
	fmt.Fprintf(out, "Fetching the test from %s...\n", addr.Host)
	fetchCtx, cancelFetch := context.WithTimeout(ctx, 3*time.Minute)
	link, err := fetchConnTestLink(fetchCtx, addr)
	cancelFetch()
	if err != nil {
		return nil, ConnTestBest{}, err
	}
	return runConnTestKharejLink(ctx, link, out, live)
}

func runConnTestKharejLink(ctx context.Context, link ConnTestLink, out io.Writer, live func([]ConnTestResult)) ([]ConnTestResult, ConnTestBest, error) {
	until := time.Unix(link.Until, 0)
	if time.Now().After(until) {
		return nil, ConnTestBest{}, fmt.Errorf("this test link has expired — start a new test on the Iran server")
	}
	ctx, cancel := context.WithDeadline(ctx, until)
	defer cancel()
	root := os.Geteuid() == 0

	dir, err := os.MkdirTemp("", "backpack-conntest-")
	if err != nil {
		return nil, ConnTestBest{}, err
	}
	defer os.RemoveAll(dir)

	// The far ends of the tunnels: what the Iran side's echoes land on.
	echoes, err := ctStartEchoes(ctx, link)
	if err != nil {
		return nil, ConnTestBest{}, err
	}
	defer echoes.close()

	// Before the managed ends start: Iran may be waiting for a helper only
	// this side can fetch.
	ctSendHelpers(ctx, link, dir, out)
	// A firewall here is the other half of why a carrier fails: Iran can see
	// its own, and is told about this one, for its rows.
	if note := ctFirewallNote(); note != "" {
		fmt.Fprintf(out, "Note: %s\n", note)
		_, _ = ctAskContext(ctx, link.Host, link.Coord,
			"kharej-firewall "+link.Tok+" "+base64.RawURLEncoding.EncodeToString([]byte(note)))
	}

	var engines []*ctEngine
	defer func() { ctStopAll(engines) }()
	local := map[string]string{}  // kind/transport → why this side could not run it
	caseOf := map[string]string{} // engine name → kind/transport
	usedDirectPorts := map[int]bool{link.TCP: true, link.UDP: true, link.L3: true}
	for i, c := range link.Cases {
		name := c.Name
		key := c.Kind + "/" + ctTestName(c)
		if ctNativeKind(c.Kind) {
			// Iran's row for these is a direct one.
			key = "direct/" + ctNativeRow(c)
		}
		caseOf[name] = key
		var body string
		switch c.Kind {
		case "awg":
			if !root {
				local[key] = "needs root"
				continue
			}
			peer, err := ctAWGKharej(ctx, link, c, name)
			if err != nil {
				local[key] = err.Error()
				continue
			}
			if body, err = awgBody(peer); err != nil {
				local[key] = err.Error()
				continue
			}
			echoes.l3(ctx, hostOf(peer.Address), link.L3)
		case "kernel":
			if !root {
				local[key] = "needs root"
				continue
			}
			kc, err := ctKernelKharej(link, c, name)
			if err != nil {
				local[key] = err.Error()
				continue
			}
			if body, err = kernelBody(kc); err != nil {
				local[key] = err.Error()
				continue
			}
			echoes.l3(ctx, hostOf(kc.LocalIP), link.L3)
		case "reverse":
			if connTestNeedsRoot(c.Tr) && !root {
				local[c.Kind+"/"+ctTestName(c)] = "needs root"
				continue
			}
			var spec TunnelSpec
			var err error
			if managedTransport(c.Tr) {
				spec, err = ctManagedClient(ctx, link, c, dir)
			} else {
				spec, err = kharejFromLink(c, LinkApplyOptions{Host: link.Host})
			}
			if err != nil {
				local[c.Kind+"/"+ctTestName(c)] = err.Error()
				if managedTransport(c.Tr) {
					_, _ = ctAskContext(ctx, link.Host, link.Coord, "skip "+link.Tok+" "+c.Tr)
				}
				continue
			}
			if managedTransport(c.Tr) {
				probe := ctProbeHTTPS(ctx, spec)
				// Advisory only: the real helper still starts and must carry all
				// echoes and speed traffic. Older coordinators ignore this command.
				_, _ = ctAskContext(ctx, link.Host, link.Coord, "https-probe "+link.Tok+" "+c.Tr+":"+probe)
			}
			spec.Name = name
			body = ctQuiet(spec.Render())
		case "direct":
			if !root {
				local[c.Kind+"/"+ctTestName(c)] = "needs root"
				continue
			}
			// The tunnel the case stands for: xdi+fec is an xdi link with FEC
			// in it. Everything else keys on the case's own name.
			built := c
			built.Tr = ctDirectCarrier(c.Tr)
			form := MirrorForPeer(built)
			form.Name = name
			if l3.KernelCarrier(c.Tr) && form.ServerAddr == "" {
				// The kharej's GRE link names the Iran server, which is the
				// coordinator this side already reaches.
				form.ServerAddr = link.Host
			}
			if link.DirectPorts && ctPortCarrier(c.Tr) {
				port, err := ctKharejDirectPort(ctx, link, c.Tr, usedDirectPorts)
				if err != nil {
					local[c.Kind+"/"+ctTestName(c)] = err.Error()
					continue
				}
				form.TunnelPort = port
			}
			spec, err := form.ToNewDirectTunnel().spec()
			if err != nil {
				local[c.Kind+"/"+ctTestName(c)] = err.Error()
				continue
			}
			spec.Name, spec.Iface = name, fmt.Sprintf("bpt%d", i)
			if ctFamily(link.Host) == "IPv6" && !l3.KernelCarrier(spec.Carrier) {
				spec.Addr = net.JoinHostPort("::", addrPort(spec.Addr))
			}
			if _, body, err = directBodyFromSpec(spec); err != nil {
				local[c.Kind+"/"+ctTestName(c)] = err.Error()
				continue
			}
			echoIP := strings.SplitN(spec.LocalIP, "/", 2)[0]
			if spec.Carrier == l3.CarrierPck {
				// No TUN address: the Iran side's forwarded port reaches the
				// echo on this server's loopback.
				echoIP = "127.0.0.1"
			}
			echoes.l3(ctx, echoIP, link.L3)
		}
		e, err := startCTEngine(dir, name, ctPinSource(body, connTestSource(ctx)))
		if err != nil {
			local[key] = err.Error()
			if managedTransport(c.Tr) {
				_, _ = ctAskContext(ctx, link.Host, link.Coord, "skip "+link.Tok+" "+c.Tr)
			}
			continue
		}
		engines = append(engines, e)
	}
	fmt.Fprintf(out, "Started %d test tunnels to %s (preset %s). Checking in with the Iran server...\n",
		len(engines), link.Host, link.Preset)
	// Setup failures belong in skipped rows on both machines. Older Iran
	// versions understand only the managed-helper skip command.
	if link.DirectPorts {
		for key := range local {
			if ctSkippableCase(key) {
				_, _ = ctAskContext(ctx, link.Host, link.Coord, "skip "+link.Tok+" "+key)
			}
		}
	}

	// Checking in: every few seconds until the Iran side hears it.
	heard := time.Now()
	for {
		reply, err := ctAskContext(ctx, link.Host, link.Coord, "hello "+link.Tok)
		if err == nil {
			heard = time.Now()
		} else if time.Since(heard) > connTestSilentWait {
			return nil, ConnTestBest{}, ctCoordinatorFailure(link.Host, link.Coord)
		}
		if err == nil && reply == "stopped" {
			return nil, ConnTestBest{}, errConnTestStopped
		}
		if err == nil && reply == "ok" {
			break
		}
		if ctx.Err() != nil {
			return nil, ConnTestBest{}, ctCoordinatorFailure(link.Host, link.Coord)
		}
		ctSleep(ctx, 3*time.Second)
	}
	if link.SpoofSrc != "" {
		if why := ctStrictRPFilter(); why != "" {
			local["spoof/"+ctSpoofToKharej] = why
			fmt.Fprintf(out, "  IP spoofing: %s\n", why)
		}
		if !root {
			local["spoof/"+ctSpoofToIran] = "sending forged probes needs root here"
		}
		ctKharejSpoof(ctx, link, root)
	}
	go ctKharejPMTU(ctx, link)
	fmt.Fprintln(out, fmt.Sprintf("The Iran server has started the test: a minute of stability checks, then download/upload for each healthy tunnel, 4 up to 64 connections (about 25–60 seconds each), and the %d fastest once more.", ctSpeedContenders))

	// The verdict, and the rows as they fill until it comes.
	heard = time.Now()
	for {
		ctSleep(ctx, 2*time.Second)
		// Checked here, not only after the last reply: an Iran server that
		// keeps answering "live" would otherwise hold a cancelled run forever.
		if ctx.Err() != nil {
			return nil, ConnTestBest{}, fmt.Errorf("the verdict never arrived from the Iran server — read it there")
		}
		for _, e := range engines {
			// Kept for the verdict rather than printed: a line written here
			// would land in the middle of the live table.
			if gone, why := e.exited(); gone && local[caseOf[e.name]] == "" {
				local[caseOf[e.name]] = "the engine here stopped: " + why
			}
		}
		reply, err := ctAskContext(ctx, link.Host, link.Coord, "result "+link.Tok)
		if err == nil {
			heard = time.Now()
		} else if time.Since(heard) > connTestSilentWait {
			return nil, ConnTestBest{}, fmt.Errorf("the Iran server has not answered for %s: the test there was stopped, or the path to it was cut", connTestSilentWait)
		}
		if err == nil && reply == "stopped" {
			return nil, ConnTestBest{}, errConnTestStopped
		}
		if err == nil && strings.HasPrefix(reply, "live ") && live != nil {
			if raw, err := unGzipB64(strings.TrimPrefix(reply, "live ")); err == nil {
				var rows []ConnTestResult
				if json.Unmarshal(raw, &rows) == nil {
					live(rows)
				}
			}
			continue
		}
		if err == nil && strings.HasPrefix(reply, "done ") {
			raw, err := unGzipB64(strings.TrimPrefix(reply, "done "))
			if err != nil {
				return nil, ConnTestBest{}, fmt.Errorf("the verdict arrived damaged — read it on the Iran server")
			}
			var v ctVerdict
			if err := json.Unmarshal(raw, &v); err != nil {
				return nil, ConnTestBest{}, fmt.Errorf("the verdict arrived damaged — read it on the Iran server")
			}
			for i, r := range v.Results {
				if why := local[r.Kind+"/"+r.Transport]; why != "" && r.Status != ctOK {
					v.Results[i].Detail = strings.TrimPrefix(v.Results[i].Detail+"; kharej: "+why, "; ")
				}
			}
			return v.Results, v.Best, nil
		}
		if ctx.Err() != nil {
			return nil, ConnTestBest{}, fmt.Errorf("the verdict never arrived from the Iran server — read it there")
		}
	}
}

// ctEchoes are the kharej's echo servers.
type ctEchoes struct {
	mu      sync.Mutex
	closers []io.Closer
	closed  bool
}

func ctStartEchoes(ctx context.Context, link ConnTestLink) (*ctEchoes, error) {
	e := &ctEchoes{}
	tl, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(link.TCP)))
	if err != nil {
		return nil, fmt.Errorf("port %d is taken on this server — start a new test on the Iran server: %w", link.TCP, err)
	}
	e.add(tl)
	go ctServeTCPEcho(tl, e)
	ul, err := net.ListenPacket("udp", net.JoinHostPort("127.0.0.1", strconv.Itoa(link.UDP)))
	if err != nil {
		e.close()
		return nil, fmt.Errorf("port %d is taken on this server — start a new test on the Iran server: %w", link.UDP, err)
	}
	e.add(ul)
	go ctServeUDPEcho(ul)
	return e, nil
}

// l3 starts an echo on a direct tunnel's own address, once its interface is
// up to bind it.
func (e *ctEchoes) l3(ctx context.Context, ip string, port int) {
	go func() {
		for ctx.Err() == nil {
			// The download's sender: BBR as on the Iran side (see ctDial).
			lc := net.ListenConfig{Control: network.CongestionControl}
			l, err := lc.Listen(ctx, "tcp", net.JoinHostPort(ip, strconv.Itoa(port)))
			if err == nil {
				e.add(l)
				ctServeTCPEcho(l, e)
				return
			}
			ctSleep(ctx, time.Second)
		}
	}()
}

func (e *ctEchoes) add(c io.Closer) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		c.Close()
		return
	}
	e.closers = append(e.closers, c)
}

func (e *ctEchoes) remove(c io.Closer) {
	e.mu.Lock()
	defer e.mu.Unlock()
	for i, current := range e.closers {
		if current == c {
			e.closers = append(e.closers[:i], e.closers[i+1:]...)
			return
		}
	}
}

func (e *ctEchoes) close() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.closed = true
	for _, c := range e.closers {
		c.Close()
	}
	e.closers = nil
}

func ctServeTCPEcho(l net.Listener, owners ...*ctEchoes) {
	for {
		c, err := l.Accept()
		if err != nil {
			return
		}
		for _, owner := range owners {
			owner.add(c)
		}
		go func() {
			defer c.Close()
			defer func() {
				for _, owner := range owners {
					owner.remove(c)
				}
			}()
			ctServeSpeedOrEcho(c)
		}()
	}
}

func ctServeUDPEcho(l net.PacketConn) {
	buf := make([]byte, 65535)
	for {
		n, from, err := l.ReadFrom(buf)
		if err != nil {
			return
		}
		_, _ = l.WriteTo(buf[:n], from)
	}
}

// ctIPv4 is host as an IPv4 address, resolving a name; empty when there is none.
func ctIPv4(host string) string {
	return ctIPv4Context(context.Background(), host)
}

func ctIPv4Context(ctx context.Context, host string) string {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if ctx.Err() != nil {
		return ""
	}
	if ip := net.ParseIP(host); ip != nil {
		if ip.To4() != nil {
			return ip.String()
		}
		return ""
	}
	ips, _ := net.DefaultResolver.LookupIP(ctx, "ip4", host)
	for _, ip := range ips {
		if ip.To4() != nil {
			return ip.String()
		}
	}
	return ""
}

// ctStrictRPFilter says why this server would drop the spoof carrier's
// packets on arrival, when a strict reverse-path filter would: a forged
// source fails the check and the kernel discards it before the carrier sees
// it. Empty when the filter is loose or off.
func ctStrictRPFilter() string {
	b, err := os.ReadFile("/proc/sys/net/ipv4/conf/all/rp_filter")
	if err != nil || strings.TrimSpace(string(b)) != "1" {
		return ""
	}
	return "rp_filter is strict (1) on this server, which drops forged sources on arrival — " +
		"run: sysctl -w net.ipv4.conf.all.rp_filter=2 (and on the receiving interface), then test again"
}

// ctShortErr is an error without the addresses a net error repeats.
func ctShortErr(err error) string {
	msg := err.Error()
	if i := strings.LastIndex(msg, ": "); i >= 0 && strings.Contains(msg[:i], "->") {
		head, _, _ := strings.Cut(msg, ": ")
		return head + ": " + msg[i+2:]
	}
	return msg
}
