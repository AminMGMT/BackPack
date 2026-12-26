package config

// TransportType defines the type of transport.
type TransportType string

const (
	TCP    TransportType = "tcp"
	TCPMUX TransportType = "tcpmux"
	WS     TransportType = "ws"
	WSS    TransportType = "wss"
	WSMUX  TransportType = "wsmux"
	WSSMUX TransportType = "wssmux"
	UDP    TransportType = "udp"
	KCP    TransportType = "kcp"
	// QUIC carries the tunnel inside QUIC streams over UDP. Like KCP it survives
	// paths where a long-lived TCP flow stalls, but it brings its own TLS 1.3,
	// stream multiplexing, congestion control and loss recovery — so there is
	// nothing to hand-tune and every byte is encrypted. The certificate is a
	// throwaway self-signed one; the tunnel token is the shared secret.
	QUIC TransportType = "quic"
	// STEALTH is a TCP tunnel wrapped in a Noise (NNpsk0) record layer. It has
	// no TLS fingerprint and no recognisable handshake — on the wire it is
	// indistinguishable from random — so deep packet inspection has nothing to
	// match. The pre-shared key is derived from the tunnel token.
	STEALTH TransportType = "stealth"
	// XDI carries the KCP transport inside ICMP echo instead of UDP —
	// experimental. It is for the network that filters UDP and TCP but not
	// ICMP, where the tunnel rides in ping packets. Linux only, and needs a raw
	// socket. Everything above the packet layer is identical to KCP.
	XDI TransportType = "xdi"
	// SPOOF carries the KCP transport inside raw IPv4 packets whose source
	// address is forged — experimental "IP Spoofing". It is for a path that
	// filters on the real flow's source, or that only lets a particular address
	// pair through: the datagrams route to the real peer as normal, but on the
	// wire they appear to come from spoof_src_ip. Like xdi it is KCP over a
	// hand-built raw socket, so encryption, error correction and the whole
	// tunnel stack sit on top unchanged. Linux only, needs a raw socket, and
	// only works where the upstream network does not drop forged-source packets
	// (no BCP38 egress filtering) — which must be proven on the real route.
	SPOOF TransportType = "spoof"
	// PCK carries the KCP transport inside TCP segments this process builds and
	// reads through a packet socket, instead of through the kernel's TCP stack.
	// It is a TCP transport in everything the wire can see — real source
	// address, real ports, a header with the options and numbering a Linux
	// stack produces — but no socket, no handshake and no connection state
	// exist on either host, so nothing in netfilter or connection tracking is
	// in a position to interfere with it. That is the point: on a path where a
	// kernel TCP flow is reset, throttled or dropped, this one is not visible
	// to the machinery doing it. KCP above supplies the reliability the absent
	// stack would have. Linux only, and needs root or CAP_NET_RAW.
	PCK TransportType = "pck"
)

// KCPConfig holds the tuning of the KCP transport: a reliable, retransmitting
// protocol carried inside UDP datagrams. Every field is filled from the chosen
// performance preset, so a config never has to be edited by hand.
type KCPConfig struct {
	// MTU is the largest KCP packet, in bytes. Below the path MTU minus the
	// carrier's overhead, or every packet fragments.
	MTU int `toml:"kcp_mtu"`
	// Interval is the ARQ tick in milliseconds. Lower reacts to loss faster and
	// costs processor time.
	Interval int `toml:"kcp_interval"`
	// Resend is how many duplicate acknowledgements trigger a fast retransmit.
	Resend int `toml:"kcp_resend"`
	// NoDelay set to 1 enables KCP's low-latency ARQ mode.
	NoDelay int `toml:"kcp_nodelay"`
	// NoCongestion set to 1 disables KCP's own congestion window. Faster on a
	// link you control, unfair on one you share.
	NoCongestion int `toml:"kcp_nocongestion"`
	// SndWnd is the send window in packets.
	SndWnd int `toml:"kcp_sndwnd"`
	// RcvWnd is the receive window in packets.
	RcvWnd int `toml:"kcp_rcvwnd"`
	// AckNoDelay acknowledges immediately rather than batching.
	AckNoDelay bool `toml:"kcp_acknodelay"`
	// DataShards/ParityShards enable forward error correction: for every
	// DataShards packets, ParityShards extra packets are sent so that many
	// losses are repaired instantly instead of waiting for a retransmit.
	DataShards int `toml:"kcp_datashards"`
	// ParityShards is how many parity packets accompany each group of
	// kcp_datashards. 0 turns error correction off.
	ParityShards int `toml:"kcp_parityshards"`
}

// WithDefaults returns a copy with any unset field filled in, so a config
// written by an older version — or by hand — can never produce a KCP session
// with a zero window or a zero tick interval.
func (k KCPConfig) WithDefaults() KCPConfig {
	// Settled before the MTU, because whether FEC is on decides what the MTU
	// default should be.
	//
	// Parity without data shards is meaningless to the encoder, so treat a
	// half-configured pair as FEC disabled rather than failing to start.
	if k.DataShards <= 0 || k.ParityShards <= 0 {
		k.DataShards, k.ParityShards = 0, 0
	}
	if k.MTU <= 0 {
		// A FEC session gets the smaller figure. kcp-go pads every shard in a
		// group out to the largest packet in it, so its parity packets are
		// always full size: a path shorter than 1500 that a plain session
		// slips its small packets through will drop every one of them. Without
		// FEC the larger value costs nothing and is worth the payload.
		//
		// This is the fallback for a config that never named the key — one
		// written by hand, or by a version that predated it. A config with
		// kcp_mtu in it keeps whatever it says; see applyKCPPreset for what a
		// freshly generated one gets.
		if k.DataShards > 0 {
			k.MTU = 1250
		} else {
			k.MTU = 1350
		}
	}
	if k.Interval <= 0 {
		k.Interval = 20
	}
	if k.Resend < 0 {
		k.Resend = 2
	}
	if k.SndWnd <= 0 {
		k.SndWnd = 1024
	}
	if k.RcvWnd <= 0 {
		k.RcvWnd = 1024
	}
	return k
}

// SpoofConfig holds the IP-spoofing carrier's settings, embedded in L3Config so
// the spoof_* keys sit at the top level of the [l3] table. It only takes effect
// when carrier = "spoof"; every field is ignored otherwise.
//
// It used to be embedded in [server] and [client] as well, when spoofing was a
// reverse transport. It is not any more — see checkSpoof in cmd/defaults.go for
// why a reverse tunnel over this carrier could never work — and [l3] is the
// only table these keys are read from.
//
// The carrier forges the source address of the raw packets it sends. Routing
// still uses the real peer — the server's bind address, the client's remote
// address — so the packet actually arrives; only the source in the on-wire
// header is replaced with SpoofSrcIP. The two ends must agree on the profile
// and, where it matters, on the spoofed addresses.
// Relay mode — a bare datagram relay to a local UDP socket rather than a
// tunnel — was a shape of the reverse spoof transport and went with it. The
// direct tunnel carries a whole private network, which is what the relay was
// reached for: an inner transport that brings its own reliability (WireGuard,
// most often) is routed over the tunnel rather than piped through it. Kept as a
// note because "where did spoof_pipe go" is a question the removal invites, and
// the file that answered it had nothing else left in it.
type SpoofConfig struct {
	// SpoofProfile is the L4 shim wrapped around each datagram, which decides
	// what the packet looks like to inspection: "udp" (default), "icmp" (looks
	// like ping) or "tcp" (looks like a TCP flow; the receiving side auto-manages
	// an iptables rule to drop the kernel's RSTs). It sets BOTH directions unless
	// SpoofUplink/SpoofDownlink override them.
	SpoofProfile string `toml:"spoof_profile"`
	// SpoofUplink and SpoofDownlink set the profile per direction, for a path
	// whose filtering is not symmetric — e.g. ICMP survives client→server while
	// UDP survives server→client. Uplink is client→server, downlink is
	// server→client; both ends must set the same pair. Empty falls back to
	// SpoofProfile, which is the symmetric case.
	SpoofUplink string `toml:"spoof_uplink"`
	// SpoofDownlink is the same for the listening side. For a symmetric tunnel
	// the two are equal.
	SpoofDownlink string `toml:"spoof_downlink"`
	// SpoofSrcIP is the forged source address stamped on every outgoing packet.
	// Empty leaves the host's real source in place, which spoofs nothing.
	SpoofSrcIP string `toml:"spoof_src_ip"`
	// SpoofSrcPool is an optional list of forged sources to rotate through: each
	// time the carrier (re)connects it picks one, so the tunnel is not pinned to
	// a single address a firewall might rate-limit or block. SpoofSrcIP, if set,
	// is always a member. Empty means use SpoofSrcIP alone.
	SpoofSrcPool []string `toml:"spoof_src_pool"`
	// SpoofPeerIP is the peer's REAL IPv4 address — where the forged packets are
	// actually routed. On the server it is REQUIRED: because the client forges
	// its source, the server cannot learn where to send replies from the packets
	// themselves and must be told the client's real address. On the client it is
	// optional and defaults to the host of RemoteAddr.
	SpoofPeerIP string `toml:"spoof_peer_ip"`
	// SpoofInterface pins the raw socket to a named egress device (e.g. "eth0"),
	// for a multi-homed host where the forged source would otherwise pick the
	// wrong link. Empty lets the kernel route by the real destination.
	SpoofInterface string `toml:"spoof_interface"`
	// SpoofXDPInterface, when set to a NIC name (e.g. "eth0"), attaches an XDP/eBPF
	// program to that device to receive the tunnel's forged-source packets in the
	// kernel fast path, before the normal socket stack — higher throughput and
	// lower CPU under load than the default raw-socket receive. Pure Go (no clang
	// or libbpf), opt-in, and best-effort: if the kernel is too old or the attach
	// or verifier fails, the carrier logs it and silently falls back to the
	// ordinary raw/UDP receive, so a working tunnel is never lost to it. Empty
	// disables it. Linux only; needs CAP_BPF/CAP_NET_ADMIN in addition to the
	// carrier's CAP_NET_RAW.
	SpoofXDPInterface string `toml:"spoof_xdp_interface"`
	// SpoofSockBuf sizes the send and receive socket buffers (SO_SNDBUF /
	// SO_RCVBUF) of the raw and UDP sockets the carrier owns, in bytes. A large
	// buffer is what lets the forged-source flow reach real bandwidth: under a
	// burst the kernel parks packets here instead of dropping them before the
	// read loop drains them, which is exactly what throttled the throughput
	// before. 0 uses the carrier default (4 MiB), matching the reference
	// spoof-tunnel; raise it on a fat, high-latency path.
	SpoofSockBuf int `toml:"spoof_sockbuf"`
	// SpoofPeerSrcIP pins the forged source the peer stamps on its packets, so
	// anything arriving with a different source is dropped before the encryption
	// ever looks at it. Empty accepts any source and leaves the demux to the port
	// and the encryption, which is safe but noisier. Set it to the peer's
	// spoof_src_ip for a tighter, cheaper receive path.
	SpoofPeerSrcIP string `toml:"spoof_peer_src_ip"`
	// SpoofICMPReply makes an icmp/icmpv6 tunnel look like a real ping exchange:
	// the client sends Echo Requests and the server answers with Echo Replies,
	// instead of both ends sending Requests. Purely cosmetic camouflage; both
	// ends must set it the same. Ignored by the udp/tcp profiles.
	SpoofICMPReply bool `toml:"spoof_icmp_reply"`
	// SpoofMTU is the largest IP packet the carrier emits before it fragments in
	// userspace; a datagram whose headers push it over this is split into IP
	// fragments the peer's kernel reassembles. 0 uses 1500. Lower it on a path
	// with a smaller MTU so oversize packets fragment cleanly rather than being
	// dropped.
	SpoofMTU int `toml:"spoof_mtu"`

	// The DPI-evasion knobs below are optional obfuscation ported from the
	// reference spooftunnel. The header cosmetics (ttl/dscp/source-port) need no
	// agreement between the two ends because the receiver ignores those fields;
	// the wire-changing ones (padding, fake TLS) must be set the same on both.

	// SpoofTTLJitter varies the IP TTL per packet across a pool of realistic OS
	// defaults {64,128,255} instead of a fixed 64, to blur TTL-based fingerprints.
	SpoofTTLJitter bool `toml:"spoof_ttl_jitter"`
	// SpoofRandomDSCP varies the IP DSCP/ToS byte per packet across plausible
	// values instead of leaving it 0.
	SpoofRandomDSCP bool `toml:"spoof_random_dscp"`
	// SpoofShufflePort randomises the L4 SOURCE port per packet (udp/tcp) within
	// [SpoofPortMin,SpoofPortMax], so the flow does not sit on one source port.
	// The destination port stays fixed, so the receiver's demux is unaffected.
	SpoofShufflePort bool `toml:"spoof_shuffle_port"`
	// SpoofPortMin and SpoofPortMax bound the port range the shim's cosmetic
	// port is drawn from when shuffling is on. 0 uses the default range.
	SpoofPortMin int `toml:"spoof_port_min"`
	// SpoofPortMax is the upper bound; see SpoofPortMin.
	SpoofPortMax int `toml:"spoof_port_max"`
	// SpoofPadding appends 1..SpoofPaddingMax random bytes to every payload
	// (self-describing, so the receiver strips them), defeating size fingerprints.
	// Both ends must set it the same.
	SpoofPadding bool `toml:"spoof_padding"`
	// SpoofPaddingMax is the most random bytes appended to a datagram when
	// padding is on. 0 uses the default.
	SpoofPaddingMax int `toml:"spoof_padding_max"`
	// SpoofFakeTLS prepends a fake TLS 1.2 record header to each TCP segment, so a
	// middlebox reads it as TLS. TCP profile only; both ends must agree.
	SpoofFakeTLS bool `toml:"spoof_fake_tls"`
}

// PckConfig holds the packet-level TCP carrier's settings. Every field is
// optional: the transport works out its own egress from the route to the peer,
// and the defaults are what an ordinary data-carrying connection looks like.
// They exist to correct a wrong guess on an unusual host, not to be filled in.
type PckConfig struct {
	// PckInterface pins the carrier to a named egress device. Empty — the
	// normal case — lets the route to the peer choose, which is right on every
	// host with one uplink and on most with several.
	PckInterface string `toml:"pck_interface"`
	// PckGatewayMAC is the next hop's hardware address, used when frames are
	// injected at the link layer. Empty means read it from the kernel's
	// neighbour table, which is where it already is. Set it only where that
	// lookup is wrong — some virtualised networks answer ARP with an address
	// the hypervisor then rewrites.
	PckGatewayMAC string `toml:"pck_gateway_mac"`
	// PckFlags is the cycle of TCP flag combinations stamped on outgoing
	// segments, one per packet, spelled as in tcpdump: ["PA"] is push+ack, the
	// flags bulk data carries and the default. A longer cycle varies the
	// pattern for a path that matches on it. Both ends may differ — each side
	// only decides what it sends.
	PckFlags []string `toml:"pck_flags"`
}

// ServerConfig represents the configuration for the server.
type ServerConfig struct {
	// Native ([server.naive]) optionally wraps the loopback TCP reverse listener in HTTP/2 with a tunnel-owned sing-box helper; experimental and disabled when empty.
	Naive NaiveServerConfig `toml:"naive"`
	// Xray optionally wraps the loopback reverse TCP listener in XHTTP or Vision using a tunnel-owned official helper.
	Xray XrayServerConfig `toml:"xray"`
	// BindAddr is the address and port this server listens on for the
	// control channel — "0.0.0.0:443" for every interface, or one address to pin
	// it to a single local IP. The client's remote_addr must name the same port.
	BindAddr string `toml:"bind_addr"`
	// Transport is the carrier this tunnel uses. Both ends must name the same
	// one; see docs/transports.md for what each is for.
	Transport TransportType `toml:"transport"`
	// FallbackTransports are additional carriers this tunnel may fall back to
	// when the configured one stops getting through. Both ends carry the same
	// list and rotate through it — see internal/tunnel/chain for how they meet
	// without negotiating — so a filtered carrier is recovered from without an
	// operator. Empty (the default) means one transport, exactly as before.
	FallbackTransports []TransportType `toml:"fallback_transports"`
	// FallbackDwell is how many seconds the server holds one candidate before
	// trying the next. 0 uses DefaultFallbackDwell.
	FallbackDwell int `toml:"fallback_dwell"`
	// Token is the shared secret. Both ends must hold exactly the same one, and
	// a mismatch is refused without saying so — a peer without the token learns
	// nothing, not even that something is listening.
	Token string `toml:"token"`
	// Nodelay disables Nagle's algorithm on the tunnel's sockets. Off unless
	// set; every preset sets it. It trades a little bandwidth for latency, which
	// is what an interactive session wants and what a bulk transfer does not notice.
	Nodelay bool `toml:"nodelay"`
	// Keepalive is how often, in seconds, an idle connection is probed. It also
	// decides how long a dead peer takes to notice — too low tears down a tunnel
	// that is merely slow, which on a bad path is the difference between a
	// working tunnel and one that flaps.
	Keepalive int `toml:"keepalive_period"`
	// ChannelSize is how many connections may queue between the accept loop and
	// the handlers before new ones are dropped. A larger queue absorbs a burst;
	// it does not make the tunnel faster.
	ChannelSize int `toml:"channel_size"`
	// LogLevel is one of trace, debug, info, warn, error or fatal. info is the
	// default; trace on a busy tunnel writes a line per connection.
	LogLevel string `toml:"log_level"`
	// LogFormat is "" for human-readable output or "json" for machine parsing.
	LogFormat string `toml:"log_format"` // "" (text) or "json"
	// Ports are the forwarded ports this server exposes, as "443",
	// "8080=127.0.0.1:80", "443-450" or "10.0.0.5:443". See docs/port-mappings.md
	// for every form.
	Ports []string `toml:"ports"`
	// PPROF exposes Go's profiling endpoint on 127.0.0.1:6060. Off by default and
	// loopback-only: its heap dump contains this tunnel's token.
	PPROF bool `toml:"pprof"`
	// MuxSession is how many multiplexed sessions the tunnel keeps open. Only the
	// mux transports read it; a preset fills it in.
	MuxSession int `toml:"mux_session"`
	// MuxVersion is the smux protocol version. On tcpmux, wsmux and wssmux both
	// ends must name the same one; elsewhere it is negotiated and the lower wins.
	MuxVersion int `toml:"mux_version"`
	// MaxFrameSize caps one smux frame, in bytes. Filled from a preset.
	MaxFrameSize int `toml:"mux_framesize"`
	// MaxReceiveBuffer is the per-session receive window, in bytes. Filled from a
	// preset.
	MaxReceiveBuffer int `toml:"mux_recievebuffer"`
	// MaxStreamBuffer is the per-stream receive window, in bytes. Filled from a
	// preset.
	MaxStreamBuffer int `toml:"mux_streambuffer"`
	// Sniffer records per-port traffic for the monitor page. Off by default: it
	// costs a write per connection and the page is reachable over SSH only.
	Sniffer bool `toml:"sniffer"`
	// WebPort is the port the per-tunnel monitor page listens on. 0 turns it off.
	WebPort int `toml:"web_port"`
	// WebBind is the address the sniffer/monitor page listens on. It has no
	// authentication of any kind and reports the host's CPU, memory, disk and
	// network along with the tunnel's status and per-port traffic, so it
	// defaults to 127.0.0.1 and is reached over an SSH tunnel:
	//   ssh -L 2060:127.0.0.1:2060 root@server
	// Set it to 0.0.0.0 to serve it on every interface as it used to be, or
	// to one address to serve it on a private network only.
	WebBind string `toml:"web_bind"`
	// SnifferLog is where the per-port traffic record is written.
	SnifferLog string `toml:"sniffer_log"`
	// TLSCertFile is a certificate to present, for the transports that terminate
	// TLS. Empty generates a self-signed one.
	TLSCertFile string `toml:"tls_cert"`
	// TLSKeyFile is the private key for tls_cert.
	TLSKeyFile string `toml:"tls_key"`
	// ACMEDomain switches wss/wssmux to a Let's Encrypt certificate for this
	// domain instead of the generated self-signed one. The domain must resolve
	// to this server. Empty keeps the self-signed certificate.
	ACMEDomain string `toml:"acme_domain"`
	// ACMEEmail is where Let's Encrypt sends expiry warnings. Optional.
	ACMEEmail string `toml:"acme_email"`
	// SimpleAuth authorises a wss tunnel by the raw token instead of a proof
	// bound to the TLS session. It exists for one deployment the binding
	// otherwise makes impossible: a TLS-terminating reverse proxy — typically
	// NGINX — in front of the tunnel, which holds a different TLS session from
	// the client so a bound proof can never match. It is off by default because
	// it hands the token to whoever terminates the TLS; turn it on only when a
	// trusted proxy is doing so, and set it on both ends. On the plain engine
	// an end without peer_auth sends the token anyway, which such a proxy
	// passes on; a strict end binds its proof like v2.0.0 and needs this set
	// behind one, on both ends, though the token is still not sent.
	SimpleAuth bool `toml:"simple_auth"`
	// PeerAuth is "required" to refuse a peer on the handshake before v2.0.0
	// on the plain transports (tcp, tcpmux, ws, wsmux, udp). That handshake
	// sends the token as it is and lets anything on the path pose as the other
	// end. Empty still accepts such a peer, so a tunnel keeps working while
	// its two servers are upgraded one after the other, until the other end
	// has once proved itself the new way; from then on the old handshake is
	// refused anyway (remembered beside this file). Setup Links from v2.0.0
	// write "required". On tcp, tcpmux, ws, wss, wsmux and wssmux, "required"
	// (or a peer seen to prove itself) makes this end use a handshake where
	// the token never crosses the wire and every destination is sealed; an end
	// that is neither keeps the plain engine's wire, which sends the token.
	PeerAuth string `toml:"peer_auth"`
	// PeerPinPath is where the engine remembers that the other end has proved
	// itself; set from the config file's path at start, never from the file.
	PeerPinPath string `toml:"-"`
	// Heartbeat is how often, in seconds, the server sends a liveness byte down
	// the control channel. It is how a client notices a server that has gone
	// away without closing the socket. The control channel beats at least every
	// 10 seconds whatever is set here, so a client can give up on a crashed
	// server in about 30 rather than waiting out its keepalive. The first beats on
	// a new control channel come faster, starting a tenth of a second in, so this
	// holds from the first moments of a connection too: 15 seconds until the
	// steady rhythm is learnt.
	Heartbeat int `toml:"heartbeat"`
	// MuxCon is how many concurrent streams one multiplexed session may carry
	// before the next connection waits.
	MuxCon int `toml:"mux_con"`
	// AcceptUDP turns UDP forwarding on for the exposed ports. It is off unless
	// set: a forwarded port carries TCP only until the operator asks for UDP as
	// well. The pointer distinguishes "not set" (off) from an explicit
	// accept_udp = true, so a config with no line does not forward UDP.
	AcceptUDP *bool `toml:"accept_udp"`
	// PortProtocol is what the forwarded ports carry: "tcp", "udp" or "both".
	// Empty falls back to accept_udp (true = both, otherwise tcp), which is
	// how every file written before this key reads. See ForwardsUDP and
	// ForwardsTCP.
	PortProtocol string `toml:"port_protocol"`
	// SkipOptz stops the engine applying its own socket and sysctl tuning at
	// start. For a machine whose tuning is managed elsewhere.
	SkipOptz bool `toml:"skip_optz"`
	// MSS clamps the TCP maximum segment size on the tunnel's connections. Set it
	// when the path cannot carry full-sized packets: that failure looks like a
	// tunnel that connects and then stalls on the first real transfer. See
	// docs/mss-clamp.md.
	MSS int `toml:"mss"`
	// SO_RCVBUF is the socket receive buffer in bytes. 0 leaves the kernel's
	// default, which is right unless a measurement says otherwise.
	SO_RCVBUF int `toml:"so_rcvbuf"`
	// SO_SNDBUF is the socket send buffer in bytes. 0 leaves the kernel's default.
	SO_SNDBUF int `toml:"so_sndbuf"`
	// SOPinTCP restores the old behaviour of pinning SO_RCVBUF/SO_SNDBUF on
	// TCP sockets. Off by default: pinning them stops the kernel auto-tuning
	// the window, which costs a large multiple of the throughput on a fast
	// uplink. The datagram transports set their own buffers regardless.
	SOPinTCP bool `toml:"so_pin_tcp"`
	// ZeroCopy lets the kernel move the bytes of forwarded connections
	// directly between the two sockets, without them passing through this
	// process. It is faster and it is the least proven path here, so it is off
	// by default and turned on per tunnel.
	//
	// Purely local: nothing about it reaches the wire, so the two ends need not
	// agree and it is safe to enable on one side first. It applies only to the
	// plain `tcp` transport on Linux, and only when the tunnel has no bandwidth
	// limit — anything else quietly keeps the buffered path.
	ZeroCopy bool `toml:"zero_copy"`

	// ProxyProtocol prefixes each forwarded connection with a PROXY protocol
	// header, so the service behind the tunnel sees the user's real address
	// rather than the tunnel's. The service has to be configured to expect it.
	ProxyProtocol bool `toml:"proxy_protocol"`
	// MaxConnections caps simultaneous forwarded connections (0 = unlimited).
	MaxConnections int `toml:"max_connections"`
	// BandwidthMbps caps total tunnel throughput in Mbit/s (0 = unlimited).
	BandwidthMbps int `toml:"bandwidth_mbps"`
	// Preset records which performance profile the tuning values came from —
	// balance, turbo or aggressive. A label: the engine reads the values, never
	// this. Set by hand only if you want the menu to stop offering to change them.
	Preset string `toml:"preset"`
	// Embedded so the kcp_* keys sit at the top level of the [server] table
	// alongside every other tuning key.
	KCPConfig
	// Embedded so the pck_* keys sit at the top level too. Only used when
	// transport = "pck".
	PckConfig
	// Embedded so encryption, splash and chameleon sit at the top level too.
	// Used by the stream transports only.
	EncryptionConfig
	// Embedded so speed and stripe_conns sit at the top level too. Used by
	// tcp and tcpmux only.
	SpeedConfig
}

// ForwardsUDP reports whether the forwarded ports should carry UDP as well as
// TCP. It is off unless the operator turns it on.
//
// It was briefly the other way — on unless turned off — so that Xray and
// Shadowsocks UDP would work without a hidden switch. That default did more harm
// than the problem it solved: a browser's QUIC is UDP on port 443, so every web
// tunnel silently began carrying every QUIC flow, and on the connection-pooled
// transports (ws/wss and the mux family) those long-lived flows each hold a
// pooled connection for as long as the browser keeps them — which starves the
// TCP forwards sharing the pool. The visible symptom was a site half-loading
// (images stalled while audio played) that a restart fixed for a while. So the
// default is back to off: the tunnels that genuinely need UDP — a VPN, a game,
// an Xray inbound — turn it on, and a plain web or proxy tunnel is not made to
// carry traffic nobody asked it to.
func (s ServerConfig) ForwardsUDP() bool {
	switch s.PortProtocol {
	case PortsUDP, PortsBoth:
		return true
	case PortsTCP:
		return false
	}
	return s.AcceptUDP != nil && *s.AcceptUDP
}

// ForwardsTCP reports whether the forwarded ports listen for TCP: always,
// unless the tunnel was set up to carry UDP only.
func (s ServerConfig) ForwardsTCP() bool { return s.PortProtocol != PortsUDP }

// What a tunnel's forwarded ports carry (port_protocol).
const (
	PortsTCP  = "tcp"
	PortsUDP  = "udp"
	PortsBoth = "both"
)

// ValidPortProtocol reports whether v is a port_protocol value; empty is
// valid and means "decided by accept_udp".
func ValidPortProtocol(v string) bool {
	switch v {
	case "", PortsTCP, PortsUDP, PortsBoth:
		return true
	}
	return false
}

// ClientConfig represents the configuration for the client.
type ClientConfig struct {
	// Native ([client.naive]) optionally reaches the loopback reverse target through a tunnel-owned official Chromium Naive helper; experimental and disabled when empty.
	Naive NaiveClientConfig `toml:"naive"`
	// Xray optionally reaches the loopback reverse target through a restricted tunnel-owned XHTTP or Vision helper.
	Xray XrayClientConfig `toml:"xray"`
	// RemoteAddr is the server's address and port, as the client dials it. The
	// port must match the server's bind_addr.
	RemoteAddr string `toml:"remote_addr"`
	// FallbackAddrs are additional server addresses tried in order whenever the
	// primary cannot be reached (a filtered IP, a blocked port, a CDN edge).
	FallbackAddrs []string `toml:"fallback_addrs"`
	// Transport is the carrier this tunnel uses. Both ends must name the same
	// one; see docs/transports.md for what each is for.
	Transport TransportType `toml:"transport"`
	// FallbackTransports and FallbackDwell mirror the server's; see there.
	// They must match the server's list for the two ends to meet.
	FallbackTransports []TransportType `toml:"fallback_transports"`
	// FallbackDwell is how many seconds one transport candidate is held before
	// the next is tried. 0 uses DefaultFallbackDwell.
	FallbackDwell int `toml:"fallback_dwell"`
	// Token is the shared secret. Both ends must hold exactly the same one, and
	// a mismatch is refused without saying so — a peer without the token learns
	// nothing, not even that something is listening.
	Token string `toml:"token"`
	// ConnectionPool is how many spare connections the client keeps warm, so a
	// user's first request does not wait for a handshake. The pool grows past
	// this under load; see aggressive_pool.
	ConnectionPool int `toml:"connection_pool"`
	// RetryInterval is how many seconds to wait before dialling again after a
	// failed attempt.
	RetryInterval int `toml:"retry_interval"`
	// Nodelay disables Nagle's algorithm on the tunnel's sockets. Off unless
	// set; every preset sets it. It trades a little bandwidth for latency, which
	// is what an interactive session wants and a bulk transfer does not notice.
	Nodelay bool `toml:"nodelay"`
	// Keepalive is how often, in seconds, an idle connection is probed. It also
	// decides how long a dead peer takes to notice — too low tears down a tunnel
	// that is merely slow, which on a bad path is the difference between a
	// working tunnel and one that flaps.
	Keepalive int `toml:"keepalive_period"`
	// LogLevel is one of trace, debug, info, warn, error or fatal. info is the
	// default; trace on a busy tunnel writes a line per connection.
	LogLevel string `toml:"log_level"`
	// LogFormat is "" for human-readable output or "json" for machine parsing.
	LogFormat string `toml:"log_format"` // "" (text) or "json"
	// PPROF exposes Go's profiling endpoint on loopback. Off by default, and
	// loopback-only on purpose: its heap dump contains this tunnel's token.
	PPROF bool `toml:"pprof"`
	// MuxSession is how many multiplexed sessions the tunnel keeps open. Only the
	// mux transports read it; a preset fills it in.
	MuxSession int `toml:"mux_session"`
	// MuxVersion is the smux protocol version. On tcpmux, wsmux and wssmux both
	// ends must name the same one; elsewhere it is negotiated and the lower wins.
	MuxVersion int `toml:"mux_version"`
	// MaxFrameSize caps one smux frame, in bytes. Filled from a preset.
	MaxFrameSize int `toml:"mux_framesize"`
	// MaxReceiveBuffer is the per-session receive window, in bytes. Filled from a
	// preset. (The spelling is a typo that shipped; it cannot be corrected
	// without breaking every existing config.)
	MaxReceiveBuffer int `toml:"mux_recievebuffer"`
	// MaxStreamBuffer is the per-stream receive window, in bytes. Filled from a
	// preset.
	MaxStreamBuffer int `toml:"mux_streambuffer"`
	// Sniffer records per-port traffic for the monitor page. Off by default: it
	// costs a write per connection.
	Sniffer bool `toml:"sniffer"`
	// WebPort is the port the per-tunnel monitor page listens on. 0 turns it off.
	WebPort int `toml:"web_port"`
	// WebBind is the address the sniffer/monitor page listens on. It has no
	// authentication of any kind and reports the host's CPU, memory, disk and
	// network along with the tunnel's status and per-port traffic, so it
	// defaults to 127.0.0.1 and is reached over an SSH tunnel:
	//   ssh -L 2060:127.0.0.1:2060 root@server
	// Set it to 0.0.0.0 to serve it on every interface as it used to be, or
	// to one address to serve it on a private network only.
	WebBind string `toml:"web_bind"`
	// SnifferLog is where the per-port traffic record is written.
	SnifferLog string `toml:"sniffer_log"`
	// DialTimeout is how many seconds a single connection attempt may take. It is
	// also what a filtered address costs before the next one is tried — see
	// fallback_addrs.
	DialTimeout int `toml:"dial_timeout"`
	// AggressivePool lets the pool grow faster under load, at the cost of holding
	// more idle connections. Worth it on a path where a handshake is expensive.
	AggressivePool bool `toml:"aggressive_pool"`
	// EdgeIP dials a CDN edge address directly while still presenting the
	// configured hostname, for the websocket transports behind a CDN.
	EdgeIP string `toml:"edge_ip"`
	// SimpleAuth authorises a wss tunnel by the raw token instead of a proof
	// bound to the TLS session. It exists for one deployment the binding
	// otherwise makes impossible: a TLS-terminating reverse proxy — typically
	// NGINX — in front of the tunnel, which holds a different TLS session from
	// the client so a bound proof can never match. It is off by default because
	// it hands the token to whoever terminates the TLS; turn it on only when a
	// trusted proxy is doing so, and set it on both ends. On the plain engine
	// an end without peer_auth sends the token anyway, which such a proxy
	// passes on; a strict end binds its proof like v2.0.0 and needs this set
	// behind one, on both ends, though the token is still not sent.
	SimpleAuth bool `toml:"simple_auth"`
	// PeerAuth is "required" to refuse a peer on the handshake before v2.0.0
	// on the plain transports (tcp, tcpmux, ws, wsmux, udp). That handshake
	// sends the token as it is and lets anything on the path pose as the other
	// end. Empty still accepts such a peer, so a tunnel keeps working while
	// its two servers are upgraded one after the other, until the other end
	// has once proved itself the new way; from then on the old handshake is
	// refused anyway (remembered beside this file). Setup Links from v2.0.0
	// write "required". On tcp, tcpmux, ws, wss, wsmux and wssmux, "required"
	// (or a peer seen to prove itself) makes this end use a handshake where
	// the token never crosses the wire and every destination is sealed; an end
	// that is neither keeps the plain engine's wire, which sends the token.
	PeerAuth string `toml:"peer_auth"`
	// PeerPinPath is where the engine remembers that the other end has proved
	// itself; set from the config file's path at start, never from the file.
	PeerPinPath string `toml:"-"`
	// SkipOptz stops the engine applying its own socket and sysctl tuning at
	// start, for a machine whose tuning is managed elsewhere.
	SkipOptz bool `toml:"skip_optz"`
	// MSS clamps the TCP maximum segment size on the tunnel's connections. Set it
	// when the path cannot carry full-sized packets: that failure looks like a
	// tunnel that connects and then stalls on the first real transfer. See
	// docs/mss-clamp.md.
	MSS int `toml:"mss"`
	// SO_RCVBUF is the socket receive buffer in bytes. 0 leaves the kernel's
	// default, which is right unless a measurement says otherwise.
	SO_RCVBUF int `toml:"so_rcvbuf"`
	// SO_SNDBUF is the socket send buffer in bytes. 0 leaves the kernel's default.
	SO_SNDBUF int `toml:"so_sndbuf"`
	// Proxy routes the connection to the tunnel server through a local or
	// nearby proxy, for a client that cannot open an arbitrary outbound
	// connection itself. One URL: "socks5://127.0.0.1:1080" or
	// "http://user:pass@10.0.0.1:8080". Empty means dial the server directly.
	//
	// It applies only to the connections that reach the server. The dial to the
	// local backend never goes through it — that traffic does not leave the
	// machine, so sending it out and back would be both slower and wrong.
	Proxy string `toml:"proxy"`
	// LocalAddr binds the connections that reach the server to a chosen source
	// address, which on a machine with more than one uplink is what decides
	// which of them the tunnel leaves by. An address on its own is enough; the
	// port is the kernel's to pick. Needs no privilege.
	LocalAddr string `toml:"local_addr"`
	// Interface pins those connections to a named device, for when the source
	// address alone does not settle the route. Linux, and needs CAP_NET_RAW.
	Interface string `toml:"interface"`
	// SOMark stamps an fwmark on their packets, which is what `ip rule` matches
	// on — the way to put the tunnel on a routing table of its own without
	// changing routing for the rest of the machine. Linux, and needs
	// CAP_NET_ADMIN. Zero means none.
	SOMark int `toml:"so_mark"`
	// SOPinTCP restores the old behaviour of pinning SO_RCVBUF/SO_SNDBUF on
	// TCP sockets. Off by default: pinning them stops the kernel auto-tuning
	// the window, which costs a large multiple of the throughput on a fast
	// uplink. The datagram transports set their own buffers regardless.
	SOPinTCP bool `toml:"so_pin_tcp"`
	// ZeroCopy lets the kernel move the bytes of forwarded connections
	// directly between the two sockets, without them passing through this
	// process. It is faster and it is the least proven path here, so it is off
	// by default and turned on per tunnel.
	//
	// Purely local: nothing about it reaches the wire, so the two ends need not
	// agree and it is safe to enable on one side first. It applies only to the
	// plain `tcp` transport on Linux, and only when the tunnel has no bandwidth
	// limit — anything else quietly keeps the buffered path.
	ZeroCopy bool `toml:"zero_copy"`

	// Preset records which performance profile the tuning values came from —
	// balance, turbo or aggressive. A label: the engine reads the values, never
	// this.
	Preset string `toml:"preset"`
	// LoadBalance spreads the pool's data connections over every configured
	// address instead of putting them all on the live one. All the addresses
	// must reach the SAME server, since the control channel — and therefore
	// the tunnel's identity — lives on one of them.
	LoadBalance bool `toml:"load_balance"`
	// HealthFailover scores every configured address on a timer and keeps
	// traffic on the healthiest — the multi-exit gaming behaviour. It needs more
	// than one address to do anything, and it overrides LoadBalance, because
	// steering to one best exit is the opposite of spreading across all of them.
	HealthFailover bool `toml:"health_failover"`
	// Embedded so the kcp_* keys sit at the top level of the [client] table
	// alongside every other tuning key.
	KCPConfig
	// Embedded so the pck_* keys sit at the top level too. Only used when
	// transport = "pck".
	PckConfig
	// Embedded so encryption, splash and chameleon sit at the top level too.
	// Used by the stream transports only.
	EncryptionConfig
	// Embedded so speed and stripe_conns sit at the top level too. Used by
	// tcp and tcpmux only.
	SpeedConfig
}

// Config represents the complete configuration, including both server and client settings.
type Config struct {
	// Server is the reverse tunnel's Iran end: it listens for the client and
	// exposes the forwarded ports. Present only in a configuration that asks for
	// one; the three engines are mutually exclusive.
	Server ServerConfig `toml:"server"`
	// Client is the reverse tunnel's kharej end: it dials the server and delivers
	// each connection to the service behind it.
	Client ClientConfig `toml:"client"`
	// L3 is a direct layer-3 tunnel, and is present only in a configuration
	// that asks for one. It shares nothing with Server and Client: a file
	// without an [l3] table leaves this zero, L3.Enabled() reads false, and
	// the reverse tunnel runs exactly as it always has. See config/l3.go.
	L3 L3Config `toml:"l3"`
	// Direct is the [direct] stream tunnel, removed in v2.0.0. It is read only
	// so that such a file is recognised and refused by name rather than read
	// as empty; see config/legacydirect.go.
	Direct LegacyDirectConfig `toml:"direct"`
	// Kernel is the exclusive [kernel] engine: a standard Linux IP tunnel
	// (fou-gre, xgre, gue-ipip, ipip or sit). See config/kernel.go.
	Kernel KernelConfig `toml:"kernel"`
	// AWG is the exclusive independent AmneziaWG engine, managed like other tunnels.
	AWG AWGConfig `toml:"awg"`
}
