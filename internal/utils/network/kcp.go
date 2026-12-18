package network

import (
	"context"
	crand "crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"

	"github.com/xtaci/kcp-go/v5"
	"golang.org/x/crypto/pbkdf2"
)

// noopCloser is what the plain-UDP path returns for its carrier closer: there,
// kcp-go opened the socket and closes it itself, so the caller has nothing of
// its own to close. Returning a real closer either way lets the caller close it
// unconditionally without knowing which carrier it got.
type noopCloser struct{}

func (noopCloser) Close() error { return nil }

// ownedKCPSession wraps a PacketConn we built (spoof, xdi or pck) in a KCP
// session that OWNS the socket, so closing the session closes the socket.
//
// This is the whole of the "address already in use" bug. kcp-go's NewConn2
// deliberately does not take ownership of a caller-provided conn — it expects
// the caller to close it — and nothing did. So on every restart, when a new
// control channel arrived and the tunnel rebuilt itself, the previous run's raw
// receive socket stayed bound to its port; two seconds later the new run tried
// to bind the same port and the listener died with a fatal bind error. The
// plain UDP transport never hit it because it dials through DialWithOptions,
// which opens and owns the socket itself.
//
// NewConn4 is NewConn2 with the ownConn flag exposed. Set true, session.Close()
// closes our socket, which is what every close path in the client already does.
func ownedKCPSession(raddr net.Addr, block kcp.BlockCrypt, dataShards, parityShards int, conn net.PacketConn) (*kcp.UDPSession, error) {
	var convid uint32
	if err := binary.Read(crand.Reader, binary.LittleEndian, &convid); err != nil {
		conn.Close()
		return nil, err
	}
	return kcp.NewConn4(convid, raddr, block, dataShards, parityShards, true, conn)
}

// KCPSettings carries the tuning of a KCP session from the config all the way
// down to the socket. Both the server and the client side fill it from the
// same preset, so the two ends of a tunnel always agree.
type KCPSettings struct {
	MTU          int
	Interval     int
	Resend       int
	NoDelay      int
	NoCongestion int
	SndWnd       int
	RcvWnd       int
	AckNoDelay   bool
	// DataShards/ParityShards configure forward error correction. Both ends
	// MUST use the same values — the parity layer sits below KCP itself, so a
	// mismatch means the peers cannot decode each other's packets at all.
	DataShards   int
	ParityShards int
	// SO_RCVBUF/SO_SNDBUF size the underlying UDP socket. On a high-latency
	// link these matter more than for TCP, because a KCP sender can have a full
	// window in flight with no kernel-side congestion control to pace it.
	SO_RCVBUF int
	SO_SNDBUF int
	// UseICMP carries the KCP session inside ICMP echo instead of UDP — the xdi
	// transport. Everything above the packet layer is identical, so the only
	// thing this changes is which kind of socket the datagrams ride in. See
	// icmpconn_linux.go.
	UseICMP bool
	// Outbound binds client carrier sockets to a chosen local address, device
	// or routing mark. It is intentionally ignored by server listeners.
	Outbound *Outbound
	// Pck, when set, carries the KCP session inside TCP segments this process
	// builds and reads through a packet socket — the "TCP + PCK" transport.
	// Again only the packet layer differs. Unlike Spoof it forges no address:
	// the source is this machine's real one, so the server learns each client
	// from the wire exactly as a UDP socket would. See pckconn_linux.go.
	Pck *PcapCarrier
	// Path, when set, puts the sessions under the send-side control
	// (PathControl): a window that follows the path's queue, a paced output, a
	// retransmission timer that waits for a queued segment, and fast
	// retransmission of a lost fast retransmit. The reverse kcp, xdi and pck
	// transports set it; nil leaves the session exactly as the preset tunes it.
	// Set by EnablePathControl.
	Path *PathControl
	// Logf, when set, receives the startup notes: the effective MTU and FEC
	// on both ends, and — for the pck carrier — the egress it discovered and
	// whether the kernel-RST guard installed. It exists because a KCP tunnel that
	// never connects is otherwise silent: FEC is not negotiated, so a shard
	// mismatch between the two ends drops every packet with nothing in the log,
	// and the pck carrier's interface/next-hop/guard decisions were computed and
	// then thrown away. Nil disables the notes. It is only ever called at
	// startup, never on the data path.
	Logf func(format string, args ...any)
}

// pckDiagnoser is implemented by the pck carrier alone, to surface in the
// startup log what it discovered about the egress path and whether the
// kernel-RST guard installed. The type assertion against it in KCPListen and
// KCPDial simply does nothing for every other carrier.
type pckDiagnoser interface{ PckDiag() string }

// pckLogger is the pck carrier's way to say what it does on its own after
// startup, such as reopening on a recreated interface.
type pckLogger interface{ SetLogf(func(string, ...any)) }

// logSettings emits the effective session parameters, so a mismatch between the
// two ends — which never negotiates and so fails silently — is visible in the
// log of each. Safe to call with a nil Logf.
//
// # Why the parameters and the advice are separate lines
//
// This used to be one line that ended "both ends MUST match MTU and FEC or the
// tunnel never connects", printed on every start of every KCP-family transport
// whether or not anything was wrong. Operators read it as an error report —
// it is the only line on a healthy startup that sounds like one — and went
// looking for a fault that was not there.
//
// Worse, half of it was untrue. MTU does not have to match: kcp-go's SetMtu
// only sizes the segments this end sends, and a receiver parses whatever
// arrives, so the two ends may run different values quite happily. What MTU has
// to do is fit the path. So the advice sent people to equalise a figure that was
// never the problem, and the real fault — an MTU larger than the path carries —
// survived the change they were told to make.
//
// FEC is the parameter that genuinely must match, and it is worth saying loudly
// because the failure is total and silent. So the parameters print plainly for
// everyone, and the advice prints only for the tunnels it applies to.
// saidOnce keeps the startup notes to one telling each.
//
// They describe the run, not the connection — every session of a run is dialled
// with the same settings — but they were emitted from the dial, and a KCP
// client dials a whole pool. So a reconnect printed the parameters and the
// FEC advice once per pooled session: fifteen identical blocks in the same
// second, on a tunnel that was already having trouble. The advice was written
// to be read; at that volume it is what buries the line that says why.
//
// Keyed by the text, so a genuinely different setting still says so.
var saidOnce = struct {
	sync.Mutex
	seen map[string]bool
}{seen: map[string]bool{}}

func sayOnce(logf func(string, ...any), format string, args ...any) {
	line := fmt.Sprintf(format, args...)
	saidOnce.Lock()
	first := !saidOnce.seen[line]
	saidOnce.seen[line] = true
	saidOnce.Unlock()
	if first {
		logf("%s", line)
	}
}

func (s KCPSettings) logSettings(role string) {
	if s.Logf == nil {
		return
	}
	fecOn := s.DataShards > 0 && s.ParityShards > 0
	fec := "off"
	if fecOn {
		fec = fmt.Sprintf("%d:%d", s.DataShards, s.ParityShards)
	}
	sayOnce(s.Logf, "KCP %s parameters: MTU=%d (effective %d) FEC=%s sndwnd=%d rcvwnd=%d",
		role, s.MTU, s.effectiveMTU(), fec, s.SndWnd, s.RcvWnd)

	if !fecOn {
		return
	}
	// Only the FEC tunnels get this, and only because both halves of it are
	// things an operator cannot discover any other way: the shard counts are
	// never negotiated, and the reason a FEC tunnel is the first to fail on a
	// short path is not visible from the outside.
	sayOnce(s.Logf, "KCP %s: FEC %s is not negotiated — kcp_datashards and kcp_parityshards have to be identical on the other end, or every packet is discarded with nothing further in the log. kcp_mtu does not have to match the other end; it has to fit the path. If this tunnel will not carry traffic, lower kcp_mtu before changing anything else: FEC pads every parity packet out to the largest in its group, so a path that quietly carries small packets can still lose all the full-size ones.",
		role, fec)
}

// effectiveMTU returns the MTU KCP should use, which is smaller on the carriers
// whose framing eats into the packet: ICMP echo, or the pck header. Left as
// configured for plain UDP.
func (s KCPSettings) effectiveMTU() int {
	if s.UseICMP {
		return s.MTU - icmpMTUOverhead
	}
	if s.Pck != nil {
		// The IP and TCP headers plus the timestamp option. The Ethernet header
		// is outside the IP MTU and so is not counted.
		return s.MTU - pckOverhead
	}
	return s.MTU
}

// kcpCrypt derives the KCP block cipher from the tunnel token. KCP has no
// handshake of its own, so this both encrypts the datagrams and makes the
// tunnel unreadable to anyone who does not already know the token. The key is
// stretched with PBKDF2 so that even a short token yields a usable AES key.
func kcpCrypt(token string) (kcp.BlockCrypt, error) {
	// The derivation is a hundred thousand rounds by design, and it used to run
	// on every dial — the client dials a session for every connection it adds
	// to its pool, so each paid tens of milliseconds of CPU on exactly the path
	// that has to be quick when a tunnel is reconnecting. The key depends on
	// the token alone, so it is derived once per token.
	if key, ok := kcpKeys.Load(token); ok {
		return kcp.NewAESBlockCrypt(key.([]byte))
	}
	key := pbkdf2.Key([]byte(token), []byte("backpack-kcp-v1"), 100_000, 32, sha256.New)
	kcpKeys.Store(token, key)
	block, err := kcp.NewAESBlockCrypt(key)
	if err != nil {
		return nil, fmt.Errorf("kcp: failed to derive cipher: %w", err)
	}
	return block, nil
}

// kcpKeys caches the derived KCP key per token. A process runs one tunnel, so
// it holds one entry, or a few across a fallback chain.
var kcpKeys sync.Map

// ApplyKCPSettings pushes the tuning onto a live KCP session. It is called on
// every accepted and dialled session, on both sides.
func ApplyKCPSettings(session *kcp.UDPSession, s KCPSettings) {
	session.SetNoDelay(s.NoDelay, s.Interval, s.Resend, s.NoCongestion)
	session.SetWindowSize(s.SndWnd, s.RcvWnd)
	session.SetMtu(s.effectiveMTU())
	// Stream mode, which kcp-go leaves off by default.
	//
	// Off, every Write becomes its own segment (or run of segments) and the last
	// one is left part-empty however few bytes it holds — so a tunnel carrying
	// SMUX, whose frames are a header plus a payload of whatever size the
	// application happened to write, spends a share of every packet on padding it
	// did not need to send. On, a short write is appended to the segment already
	// queued until that segment is full, so the packets that go out are full ones.
	//
	// What rides on this session is a byte stream (SMUX over KCP), not datagrams,
	// so nothing above it can tell the difference — message boundaries were never
	// meaningful here. Measured on a loopback tunnel it is worth 5-7% on every
	// preset, and it costs no latency: SetWriteDelay(false) below still flushes
	// what is queued on the next tick rather than waiting for a segment to fill.
	session.SetStreamMode(true)
	// Write delay off means a small write goes out on the next tick instead of
	// waiting to be batched — the behaviour a tunnel wants.
	session.SetWriteDelay(false)
	session.SetACKNoDelay(s.AckNoDelay)
	// DSCP 46 (Expedited Forwarding) asks routers that honour it to treat the
	// tunnel as low-latency traffic. Networks that ignore it are unaffected.
	session.SetDSCP(46)
	if s.Path != nil {
		// A fast retransmission that is lost is sent again after about a round
		// trip, not after the timer and its back-off. The rest of the path
		// control is applied once the session is pooled (PooledKCP).
		session.SetFastRetransmitAgain(true)
	}
	if s.SO_RCVBUF > 0 {
		session.SetReadBuffer(s.SO_RCVBUF)
	}
	if s.SO_SNDBUF > 0 {
		session.SetWriteBuffer(s.SO_SNDBUF)
	}
}

// KCPListen opens a KCP listener on bindAddr. It yields reliable, ordered
// sessions carried inside UDP datagrams — or, when the settings ask for it,
// inside ICMP echo (xdi), forged raw IP (spoof) or hand-built TCP (pck).
//
// It returns the listener and a Closer for the underlying carrier socket. The
// two are separate because kcp-go does not own a socket handed to it through
// ServeConn: listener.Close() leaves the raw socket bound, so the caller must
// close the returned Closer as well or the next restart cannot bind the port.
// For the plain UDP path the Closer is a no-op — kcp owns that socket.
func KCPListen(bindAddr, token string, s KCPSettings) (*kcp.Listener, io.Closer, error) {
	block, err := kcpCrypt(token)
	if err != nil {
		return nil, nil, err
	}
	s.logSettings("server")

	// Over ICMP the socket is a raw ICMP one shared by every tunnel on the
	// host, not a UDP socket bound to bindAddr — the bind address's port is
	// meaningless here, and the session tag is what separates tunnels. KCP is
	// handed that socket and does not know the difference.
	if s.UseICMP {
		conn, err := newICMPServerConn(token, max(s.SO_RCVBUF, s.SO_SNDBUF), bindIsIPv6(bindAddr))
		if err != nil {
			return nil, nil, err
		}
		listener, err := kcp.ServeConn(block, s.DataShards, s.ParityShards, conn)
		if err != nil {
			conn.Close()
			return nil, nil, fmt.Errorf("xdi: failed to start the KCP listener: %w", err)
		}
		return listener, conn, nil
	}

	// The pck carrier is a PacketConn like the others, so KCP is handed it and
	// serves ordinary sessions over it. The bind address supplies the port the
	// tunnel's segments are addressed to; no socket is bound to it, because the
	// packets are read off the wire rather than delivered by the kernel.
	if s.Pck != nil {
		carrier := *s.Pck
		carrier.Token = token
		if carrier.Port == 0 {
			carrier.Port = portOf(bindAddr)
		}
		if carrier.Port == 0 {
			return nil, nil, fmt.Errorf("pck: the tunnel port could not be read from %q", bindAddr)
		}
		conn, err := newPckConn(true, carrier.Port, carrier)
		if err != nil {
			return nil, nil, err
		}
		if d, ok := conn.(pckDiagnoser); ok && s.Logf != nil {
			s.Logf("%s", d.PckDiag())
		}
		if l, ok := conn.(pckLogger); ok && s.Logf != nil {
			l.SetLogf(s.Logf)
		}
		listener, err := kcp.ServeConn(block, s.DataShards, s.ParityShards, conn)
		if err != nil {
			conn.Close()
			return nil, nil, fmt.Errorf("pck: failed to start the KCP listener: %w", err)
		}
		return listener, conn, nil
	}

	listener, err := kcp.ListenWithOptions(bindAddr, block, s.DataShards, s.ParityShards)
	if err != nil {
		return nil, nil, fmt.Errorf("kcp: failed to listen on %s: %w", bindAddr, err)
	}
	if s.SO_RCVBUF > 0 {
		_ = listener.SetReadBuffer(s.SO_RCVBUF)
	}
	if s.SO_SNDBUF > 0 {
		_ = listener.SetWriteBuffer(s.SO_SNDBUF)
	}
	// The tunnel carries its own token handshake, so KCP's own connection
	// filter only needs to reject packets that fail to decrypt.
	_ = listener.SetDSCP(46)
	return listener, noopCloser{}, nil
}

// KCPDial opens a KCP session to remoteAddr with the tuning applied, over UDP
// or — when the settings ask for it — over ICMP echo (the xdi transport).
func KCPDial(remoteAddr, token string, s KCPSettings) (*kcp.UDPSession, error) {
	return KCPDialContext(context.Background(), remoteAddr, token, s)
}

// KCPDialContext bounds endpoint DNS by the caller's setup context. Established
// sessions retain their normal lifetime after this function hands them off.
func KCPDialContext(ctx context.Context, remoteAddr, token string, s KCPSettings) (*kcp.UDPSession, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	// Resolve before opening raw carrier sockets. kcp-go's string dialer uses
	// a background resolver; pass it a numeric address to avoid a second lookup.
	var ipAddr *net.IPAddr
	var err error
	if s.UseICMP {
		ipAddr, err = hostToXdiAddrContext(ctx, remoteAddr)
	} else if s.Pck != nil {
		ipAddr, err = hostToIPAddrContext(ctx, remoteAddr)
	} else {
		var address *net.UDPAddr
		address, err = resolveKCPUDPAddr(ctx, remoteAddr)
		if err == nil {
			remoteAddr = address.String()
		}
	}
	if err != nil {
		return nil, fmt.Errorf("kcp: resolve endpoint: %w", err)
	}
	block, err := kcpCrypt(token)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	s.logSettings("client")

	var session *kcp.UDPSession
	if s.UseICMP {
		conn, err := newICMPClientConnWithOutbound(token, max(s.SO_RCVBUF, s.SO_SNDBUF), ipAddr.IP.To4() == nil, s.Outbound)
		if err != nil {
			return nil, err
		}
		// ICMP has no ports, so only the host of remoteAddr matters; the port
		// is dropped. NewConn2 takes the address KCP will send every packet to,
		// which is the server's IP.
		session, err = ownedKCPSession(ipAddr, block, s.DataShards, s.ParityShards, conn)
		if err != nil {
			conn.Close()
			return nil, fmt.Errorf("xdi: failed to open the KCP session: %w", err)
		}
	} else if s.Pck != nil {
		// The client addresses its segments to the server's real address and
		// the tunnel port, and sends from an ephemeral port of its own.
		carrier := *s.Pck
		carrier.Token = token
		carrier.PeerIP = ipAddr.IP.String()
		if carrier.Port == 0 {
			carrier.Port = portOf(remoteAddr)
		}
		if carrier.Port == 0 {
			return nil, fmt.Errorf("pck: the tunnel port could not be read from %q", remoteAddr)
		}
		conn, err := newPckConn(false, carrier.Port, carrier)
		if err != nil {
			return nil, err
		}
		if d, ok := conn.(pckDiagnoser); ok && s.Logf != nil {
			s.Logf("%s", d.PckDiag())
		}
		if l, ok := conn.(pckLogger); ok && s.Logf != nil {
			l.SetLogf(s.Logf)
		}
		session, err = ownedKCPSession(&net.UDPAddr{IP: ipAddr.IP, Port: int(carrier.Port)},
			block, s.DataShards, s.ParityShards, conn)
		if err != nil {
			conn.Close()
			return nil, fmt.Errorf("pck: failed to open the KCP session: %w", err)
		}
	} else {
		// kcp-go's convenience dialer owns its own UDP socket and therefore
		// cannot honour local_addr/interface. Give it a socket that we created
		// with the same outbound binding as the other carriers.
		udpConn, dialErr := ListenUDPContext(ctx, s.Outbound, ":0")
		if dialErr != nil {
			return nil, fmt.Errorf("kcp: failed to bind local UDP socket for %s: %w", remoteAddr, dialErr)
		}
		if s.SO_RCVBUF > 0 {
			_ = udpConn.SetReadBuffer(s.SO_RCVBUF)
		}
		if s.SO_SNDBUF > 0 {
			_ = udpConn.SetWriteBuffer(s.SO_SNDBUF)
		}
		remoteUDP, parseErr := net.ResolveUDPAddr("udp", remoteAddr)
		if parseErr != nil {
			udpConn.Close()
			return nil, parseErr
		}
		session, err = ownedKCPSession(remoteUDP, block, s.DataShards, s.ParityShards, udpConn)
		if err != nil {
			udpConn.Close()
			return nil, fmt.Errorf("kcp: failed to dial %s: %w", remoteAddr, err)
		}
	}

	ApplyKCPSettings(session, s)
	if err := ctx.Err(); err != nil {
		session.Close()
		return nil, err
	}
	return session, nil
}

func resolveKCPUDPAddr(ctx context.Context, address string) (*net.UDPAddr, error) {
	host, service, err := net.SplitHostPort(address)
	if err != nil {
		return nil, err
	}
	port, err := net.DefaultResolver.LookupPort(ctx, "udp", service)
	if err != nil {
		return nil, err
	}
	if host == "" {
		return &net.UDPAddr{Port: port}, nil
	}
	addresses, err := net.DefaultResolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, err
	}
	if len(addresses) == 0 {
		return nil, &net.AddrError{Err: "no suitable address found", Addr: address}
	}
	chosen := addresses[0]
	want6 := strings.HasPrefix(address, "[")
	for _, candidate := range addresses {
		if (candidate.IP.To4() == nil) == want6 {
			chosen = candidate
			break
		}
	}
	return &net.UDPAddr{IP: chosen.IP, Port: port, Zone: chosen.Zone}, nil
}

// hostToIPAddr turns a "host" or "host:port" string into the *net.IPAddr the
// ICMP socket dials, resolving a name if need be. The port, if any, is dropped:
// ICMP does not have one.
func hostToIPAddr(remoteAddr string) (*net.IPAddr, error) {
	return hostToIPAddrContext(context.Background(), remoteAddr)
}

func hostToIPAddrContext(ctx context.Context, remoteAddr string) (*net.IPAddr, error) {
	host := remoteAddr
	if h, _, err := net.SplitHostPort(remoteAddr); err == nil {
		host = h
	}
	if host == "" {
		return &net.IPAddr{}, nil
	}
	addresses, err := net.DefaultResolver.LookupIP(ctx, "ip4", host)
	if err != nil {
		return nil, err
	}
	for _, ip := range addresses {
		if ip.To4() != nil {
			return &net.IPAddr{IP: ip}, nil
		}
	}
	return nil, &net.AddrError{Err: "no suitable IPv4 address found", Addr: remoteAddr}
}

// hostToXdiAddrContext is hostToIPAddrContext for the xdi carrier, which runs
// over ICMPv6 as well as ICMP: an IPv6 address is taken as it is, and a name
// gives its IPv4 address, or its IPv6 one when it has no IPv4 address.
func hostToXdiAddrContext(ctx context.Context, remoteAddr string) (*net.IPAddr, error) {
	host := remoteAddr
	if h, _, err := net.SplitHostPort(remoteAddr); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if host == "" {
		return &net.IPAddr{}, nil
	}
	if ip := net.ParseIP(host); ip != nil {
		return &net.IPAddr{IP: ip}, nil
	}
	addresses, err := net.DefaultResolver.LookupIP(ctx, "ip", host)
	if err != nil {
		return nil, err
	}
	for _, ip := range addresses {
		if ip.To4() != nil {
			return &net.IPAddr{IP: ip}, nil
		}
	}
	for _, ip := range addresses {
		return &net.IPAddr{IP: ip}, nil
	}
	return nil, &net.AddrError{Err: "no address found", Addr: remoteAddr}
}

// bindIsIPv6 reports whether a bind address names an IPv6 one — "[::]:443" or
// "[2001:db8::1]:443" — which is what puts an xdi server on ICMPv6. Anything
// else, an empty host included, is IPv4.
func bindIsIPv6(addr string) bool {
	host := addr
	if h, _, err := net.SplitHostPort(addr); err == nil {
		host = h
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return ip != nil && ip.To4() == nil
}

// portOf returns the port of a "host:port" address, or 0 when there is none.
// The pck carrier uses it to take the tunnel port straight from the address the
// operator configured, so a capture shows the port they expect.
func portOf(addr string) uint16 {
	_, p, err := net.SplitHostPort(addr)
	if err != nil {
		return 0
	}
	n, err := strconv.Atoi(p)
	if err != nil || n < 1 || n > 65535 {
		return 0
	}
	return uint16(n)
}
