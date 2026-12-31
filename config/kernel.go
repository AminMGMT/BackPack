package config

// KernelConfig selects a standard Linux IP tunnel: fou-gre, gue-ipip, ipip or
// sit. These are the kernel's own devices, set up with iproute2, so they work
// with any standard endpoint. They are not encrypted and do not use the Noise
// wire of [l3].
type KernelConfig struct {
	// Method is fou-gre, xgre, gue-ipip, ipip or sit.
	Method string `toml:"method"`
	// Role is iran or kharej. It is independent of which end connects.
	Role string `toml:"role"`
	// LocalAddr is this endpoint's IPv4 underlay address.
	LocalAddr string `toml:"local_addr"`
	// RemoteAddr is the peer's IPv4 underlay address.
	RemoteAddr string `toml:"remote_addr"`
	// LocalIP is this endpoint's tunnel address with its prefix length.
	LocalIP string `toml:"local_ip"`
	// PeerIP is the peer's tunnel address, without a prefix.
	PeerIP string `toml:"peer_ip"`
	// Interface names the tunnel device; empty derives a name from the token.
	Interface string `toml:"interface"`
	// Token is a random shared value of at least 24 characters. It derives the
	// interface name and the GRE key; it does not encrypt anything.
	Token string `toml:"token"`
	// Port is the UDP port for fou-gre and gue-ipip; zero means 5555.
	Port int `toml:"port"`
	// MTU is the tunnel interface MTU; zero means 1380, or 1472 for xgre.
	MTU int `toml:"mtu"`
	// ID is the shared GRE key for fou-gre and xgre; zero derives one from
	// Token. xgre takes the full 32-bit range so it can join an existing peer.
	ID uint32 `toml:"id"`
	// GREIgnoreDF overrides xgre's local DF policy. Unset means true on Iran
	// and false on Kharej; a peer link recomputes its own end's default.
	GREIgnoreDF *bool `toml:"gre_ignore_df" json:",omitempty"`
	// Ports lists the Iran-side forwarded ports.
	Ports []string `toml:"ports"`
	// AcceptUDP enables UDP alongside TCP on forwarded ports.
	AcceptUDP bool `toml:"accept_udp"`
	// ProxyProtocol prefixes each forwarded TCP connection with a PROXY
	// protocol v2 header, so the service behind the tunnel sees the user's real
	// address rather than the tunnel's. The service must be configured to expect it.
	ProxyProtocol bool `toml:"proxy_protocol"`
	// MaxConnections caps simultaneous forwarded connections; zero is unlimited.
	MaxConnections int `toml:"max_connections"`
	// BandwidthMbps caps forwarded traffic in Mbit/s; zero is unlimited.
	BandwidthMbps int `toml:"bandwidth_mbps"`
}

// Enabled reports whether a [kernel] table is present.
func (c KernelConfig) Enabled() bool { return c.Method != "" }
