# Transports

The optional managed Native wrapper (HTTP/2) runs with the existing TCP Reverse
engine, configured using `[server.naive]` and `[client.naive]`. Install its pinned
official helpers with `BP_HELPERS=naive bash install.sh` on Linux glibc amd64 or
arm64; the installer prints their versioned absolute paths. Certificate/key
renewal remains external, and valid file replacements reload the tunnel without
a TOML edit. Invalid or incomplete replacements keep the current generation.
The terminal's Reverse setup and Edit → Transport menus offer an HTTPS family
with Native, XHTTP and Vision (up to v2.0.0 called Naive / HTTP2, XHTTP / TLS
and REALITY / Vision). See [HTTPS setup](#https-setup) for what the wizard
asks; these remain outside automatic transport selection.
Each side owns its helper under the tunnel context; TCP forwarding
and one endpoint are currently supported.

`BP_HELPERS=xray` installs the pinned official Xray helper in a versioned
directory; `BP_HELPERS=naive,xray` installs both sets. Existing helper directories
are retained. No helper is started by the installer. Xray transport settings
require a Backpack build that implements the managed Xray wrapper.

### Helpers without the installer

`BP_HELPERS` is optional. Backpack installs the same pinned helpers itself
the first time something needs one: Xray for Vision and XHTTP, sing-box on
the Iran end and NaiveProxy on the kharej end for Native. That happens in the
wizard, the panel, when a setup link is applied, in the Connection Test, and
when a tunnel starts and finds its helper missing from its usual place. A
helper path of your own is never replaced.

It downloads the release from GitHub, directly or through a tunnel relay, and
refuses it unless it matches the checksum pinned in Backpack and in
`install.sh`. A server that cannot reach GitHub takes the same archive copied
into `/root/BackPack` or `/root`:

| Helper | amd64 | arm64 |
|---|---|---|
| Xray `v26.3.27` | `Xray-linux-64.zip` | `Xray-linux-arm64-v8a.zip` |
| sing-box `v1.14.2` | `sing-box-1.14.2-linux-amd64.tar.gz` | `sing-box-1.14.2-linux-arm64.tar.gz` |
| NaiveProxy `v154.0.8037.49-5` | `naiveproxy-v154.0.8037.49-5-linux-x64.tar.xz` | `naiveproxy-v154.0.8037.49-5-linux-arm64.tar.xz` |

NaiveProxy needs glibc and `xz` (xz-utils) to unpack.

## Managed HTTPS carriers

Use a build containing these changes on both machines. From its source checkout,
`BP_BUILD_FROM_SOURCE=1 BP_HELPERS=naive,xray bash install.sh` builds that checkout
and installs the pinned helpers. Without the source flag the installer prefers
the latest published BackPack release, which may predate these carriers.

These optional Linux helpers carry the existing **TCP reverse engine**. Keep
`transport = "tcp"` and use the same literal loopback `server.bind_addr` and
`client.remote_addr` on both machines. The Iran helper's public listener must
use a different port. The outside client initiates the encrypted connection
toward Iran. Only TCP forwarding with one endpoint is supported; UDP forwarding,
transport/address fallbacks, other outbound proxies, Direct and L3 are refused.
Choose one helper per tunnel. The terminal wizard configures it, and Edit →
HTTPS Settings changes the public endpoint, internal port and credentials in
one restart. Ordinary edits preserve it. Iran exports a Setup Link carrying
the peer credentials, public endpoint and private-certificate trust for
Kharej; server private keys and binary paths remain local. Use the terminal
or `backpack link apply` with matching updated builds. The web wizard does
not collect managed-helper credentials.

Set up Iran first, then choose the same HTTPS protocol on Kharej. The internal
reverse port, security token and helper account must match; the Setup Link
copies them. Existing PEM files
can be used for Native and XHTTP. The private-certificate option generates a
certificate for the chosen hostname or IP; its public PEM travels in the
Setup Link. For manual setup, copy only the public PEM to Kharej and enter
that file as the CA file. Vision generates its identity on Iran and copies the matching public settings
in the Setup Link. Its wizard tests suggested TLS 1.3/H2 cover endpoints and
fills SNI automatically; custom endpoints remain editable and are tested
before saving. See [the Vision setup guide](vision-setup.md). UDP forwarding, proxy
and routing bindings, address and transport fallbacks are excluded from this
wizard because these wrappers cannot carry them. The helper binaries must be
installed on both machines; the wizard suggests their pinned installer paths.

The engine owns each helper, stores generated configuration with owner-only
permissions, restarts a crashed process, and removes its process group and
temporary directory when the generation ends. Local listener readiness is
distinct from tunnel health: verify traffic through a forwarded entry port.
Runtime startup failures also retry with a cancellable one-second backoff;
invalid generated configuration is rejected before launching the supervisor.
Existing flows can fail during a crash or reload; new flows recover after the
reverse control connection and pool reconnect. Start with a modest pool and
measure memory/CPU and verified throughput before increasing it: each reverse
pool connection adds work in the helper as well as the TCP engine.

Both engines must run the same managed-carrier build. Managed connections now
carry bounded data records and an explicit EOF marker inside the encrypted
helper stream, because a physical TCP half-close can make a proxy helper close
the response direction as well. The adapter preserves delayed backend replies
and closes the physical stream once both directions finish or the generation
is cancelled. Ordinary TCP connections keep their existing wire format. The
record header adds four bytes per at-most-64KiB chunk; vectored TCP writes avoid
a separate header syscall. There is no automatic fallback to older unframed
managed peers. Deploy the matching build to both sides together.

### HTTPS Connection Test

Connection Test uses free temporary public ports, private certificates and a
synthetic hostname for XHTTP; Native connects by IP. Kharej also probes public TCP
and verified TLS/HTTP2 on a **separate connection** (TCP only for Vision).
The final table shows these checks alongside the actual test port. They never
count as tunnel success: authentication, all stability echoes and verified
download/upload still have to pass through the real helper. A successful TLS
probe followed by DOWN means ordinary TLS was reachable but the helper did not
carry traffic; it does not establish whether filtering, fingerprint differences
or an application error caused that failure. A failed synthetic test cannot
predict every deployment using a real site, certificate, port or CDN.

Without an owned domain, Vision can connect to an IP using a verified cover
hostname, and private IP certificates can be shared for Native. Neither
guarantees that a filtered route will carry sustained data. Do not disable
certificate verification or select an unverified SNI as a purported fix.

### HTTPS setup

On Iran, the wizard asks what every reverse tunnel asks (address, tunnel
port, forwarded ports, name), then only what each carrier cannot know:

- **Native:** the certificate. **Private Certificate** (the default) is made
  here for the address the kharej dials, and the setup link takes its public
  half to the kharej; **Existing Certificate And Key** takes PEM files, such
  as Let's Encrypt.
- **XHTTP:** the certificate as for Native. XHTTP's TLS needs a name, so an
  Iran server reached by IP is offered one (any domain; it need not point
  anywhere, the certificate is made for it).
- **Vision:** the cover site; see [Vision setup](vision-setup.md).

Then each asks for the **encryption** run inside it (below). The rest is
made for you: the helper is found or installed, a free local port picked, and
the token, password, UUID, path or keys generated. **Edit** offers to change
the password or identity, keeps the current certificate unless you choose
another, and is the place to change the encryption. On the kharej, the setup
link fills everything in; set up by hand, the wizard asks for the values the
link would carry.

**Encryption inside the HTTPS carriers.** Native, XHTTP and Vision can carry
`stealth` or `stealth+` (see [encryption](encryption.md)) inside them, set at
setup or under **Edit → Encryption**; the setup link takes it to the kharej.
Both ends then encrypt end to end, so the helpers relay only ciphertext, and
`stealth+` also hides the record sizes and timing that a TLS-in-TLS check
reads. `scrap`, `shadow` and `splash` are refused: the carriers already look
like TLS.

### Native

Backpack installs these itself when missing ([above](#helpers-without-the-installer)), or install them with `BP_HELPERS=naive bash install.sh`. The pinned versions are
NaiveProxy `v154.0.8037.49-5` and sing-box `v1.14.2`. On amd64, for example:

```toml
# Iran; the ordinary [server] table still owns token, ports and pool tuning.
[server]
bind_addr = "127.0.0.1:3080"
transport = "tcp"
token = "REPLACE-WITH-A-RANDOM-SHARED-TOKEN"
ports = ["8080=127.0.0.1:8081"]
accept_udp = false
[server.naive]
binary = "/usr/local/lib/backpack/helpers/sing-box/v1.14.2-amd64/sing-box"
listen = "0.0.0.0:443"
username = "REPLACE-WITH-A-PRIVATE-USERNAME"
password = "REPLACE-WITH-A-RANDOM-PASSWORD"
certificate = "/etc/letsencrypt/live/tunnel.example.com/fullchain.pem"
key = "/etc/letsencrypt/live/tunnel.example.com/privkey.pem"
```

```toml
# Outside; 8081 is the local backend named by the Iran forwarding rule above.
[client]
remote_addr = "127.0.0.1:3080"
transport = "tcp"
token = "REPLACE-WITH-A-RANDOM-SHARED-TOKEN"
[client.naive]
binary = "/usr/local/lib/backpack/helpers/naive/v154.0.8037.49-5-amd64/naive"
server = "tunnel.example.com:443"
username = "REPLACE-WITH-A-PRIVATE-USERNAME"
password = "REPLACE-WITH-A-RANDOM-PASSWORD"
# ca_file = "/absolute/path/to/private-ca.pem"  # only for your own CA
```

Use a valid certificate for the outer hostname. This sing-box inbound does not
include a complete website frontend or an active-probe camouflage guarantee.

`connections` (outside side, optional) is how many HTTP/2 connections the Native
client spreads the tunnel over; unset is 4, `1` is a single connection. One
HTTP/2 connection carries at most one flow-control window per round trip: on a
70 ms path the tunnel moved 22 Mbit/s one way with one connection and 467 with
four (1056 the other way). On a lossy path each connection is also its own TCP
congestion window. The cost is that several connections to one host are
something an observer can count; NaiveProxy names the option
`insecure-concurrency` for that reason.

### XHTTP

Backpack installs Xray itself when missing, or install it with `BP_HELPERS=xray bash install.sh`; the tested contract uses official
Xray `v26.3.27`. Keep the ordinary reverse tables from the example above and
replace the Native tables with these, using a fresh UUID (`xray uuid`) and a
random private path shared by both helpers:

The wrapper fixes XHTTP to HTTP/2 `stream-up`, with a streaming upload and a
separate download request. The pinned helper's `auto`/`packet-up` path has a
reproduced buffer-ownership race that can report a short write after accepting
the data. Streaming bypasses that path and its per-POST batching delay. Any
frontend must forward streaming request bodies without buffering; CDN and Iran
route compatibility must be tested on the intended deployment.

```toml
[server.xray]
binary = "/usr/local/lib/backpack/helpers/xray/v26.3.27-amd64/xray"
listen = "0.0.0.0:443"
mode = "xhttp"
uuid = "REPLACE-WITH-A-CANONICAL-UUID"
server_name = "tunnel.example.com"
path = "/REPLACE-WITH-A-RANDOM-PRIVATE-PATH"
certificate = "/etc/letsencrypt/live/tunnel.example.com/fullchain.pem"
key = "/etc/letsencrypt/live/tunnel.example.com/privkey.pem"
```

```toml
[client.xray]
binary = "/usr/local/lib/backpack/helpers/xray/v26.3.27-amd64/xray"
server = "tunnel.example.com:443"
mode = "xhttp"
uuid = "REPLACE-WITH-A-CANONICAL-UUID"
server_name = "tunnel.example.com"
path = "/REPLACE-WITH-A-RANDOM-PRIVATE-PATH"
# ca_file = "/absolute/path/to/private-ca.pem"
```

Each pooled reverse connection gets an HTTP/2 connection of its own (Xray's
`xmux` with `maxConcurrency` 1), so the reverse pool size is the connection
count; sharing one connection held the slower direction to about 560 Mbit/s on
a 70 ms path where separate ones carried about 790.

TLS verification remains enabled and HTTP/2 is selected. Optional `host` sets
the HTTP host and must match on both sides; empty uses `server_name`. A CDN must
support the selected XHTTP requests, response streaming, timeouts and origin
TLS configuration. CDN deployment is route/provider dependent and has not been
validated by the local integration tests. This first wrapper does not expose
H3, split download settings, raw JSON overrides, or a website frontend.

### Vision

Vision is Xray's REALITY security with the XTLS Vision flow: anyone who looks
at the tunnel port sees the TLS handshake of a real cover site, and no
certificate or domain of your own is needed. For the wizard, see
[Setting up Vision](vision-setup.md).

**Encryption inside Vision** works as for the other HTTPS carriers; see
[HTTPS setup](#https-setup).

Use `mode = "vision"` on both sides (a config from before the rename says
`"reality"`, which still reads as Vision), the same UUID and a fresh 16-character
hexadecimal `short_id`. Generate an X25519 pair with the installed `xray x25519`;
put its private key only on Iran and its corresponding public value on the
outside client (the pinned CLI names that value `Password`). Both are unpadded
base64url strings encoding 32 bytes.

In `[server.xray]`, replace `path`, `certificate`, and `key` with `private_key`,
`short_id`, and an explicit `target = "cover.example.com:443"`. In `[client.xray]`,
replace `path` with `public_key` and the same `short_id`. Set `server_name` on
both sides to the DNS name accepted by the cover endpoint's certificate. Choose
a reachable TLS 1.3 endpoint with HTTP/2 that you control; it must differ from
the helper and reverse listeners. There is no `ca_file` or HTTP `host` in this
mode. The generated VLESS account uses Vision and the client uses the Chrome
fingerprint. Vision uses a direct outer connection and is not a CDN transport.

The Xray SOCKS listener permits only the reverse target, and authenticated Iran
traffic can reach only that target. The Vision unauthenticated cover behavior
uses the explicitly configured cover endpoint. None of these carriers promises
availability on every filtered network; validate your own Iran/outside route.

All three carry the reverse engine over TCP, so on a path that loses packets
their speed is TCP's: with CUBIC at 1% loss and 70 ms each connection holds
about 2 Mbit/s, whatever the helper. More connections (Native's `connections`,
the reverse pool size) multiply it, and BBR — what **Optimize** sets on both
servers — is the larger lever there.

For XHTTP and Native, certificate renewal is external. Valid changes to the
certificate/key files or a configured CA file reload the tunnel without a TOML
edit. Identical file rewrites do not restart it; missing files, invalid pairs,
and expired certificates keep the running generation.
Native server and Xray configurations embed validated TLS material so a helper
cannot reread those files after validation or install a rejected renewal.
Protect both TOML files and the helper binaries from untrusted writes. The
installer verifies pinned
archive hashes and never replaces an existing version directory.

Backpack carries every tunnel over one transport, chosen when you create the
tunnel and changeable later from **Edit → Change transport**. They all move the
same traffic between the two engines — they differ only in what they put on the
wire, and therefore in how fast, how reliable, and how hard to detect they are.

Not sure which to pick? Run **Manage → Link Test** on the kharej server; it
measures your route and recommends one. See
[Choosing a transport](choosing-a-transport.md).

**Twelve of them.** IP Spoofing used to be a thirteenth and is not any more —
it is a carrier of the [direct tunnel](l3-direct-tunnel.md) now, for the reason
given at the bottom of this page.

| Transport | Family | Encrypted handshake | PROXY protocol | Needs | Setup guide |
|-----------|--------|:--:|:--:|-------|---|
| TCP | TCP | proof only¹ | ✅ | — | [→](../tutorial/tcp.md) |
| TCP Mux | TCP | proof only¹ | ✅ | — | [→](../tutorial/tcp-mux.md) |
| **TCP + Stealth** | TCP | ✅ (Noise) | ✅ | — | [→](../tutorial/tcp-stealth.md) |
| **TCP + PCK** | TCP | ✅ (token key) | ✅ | Linux, root | [→](../tutorial/tcp-pck.md) |
| UDP | UDP | proof only¹ | — | UDP open | [→](../tutorial/udp.md) |
| **UDP + KCP + FEC** | UDP | ✅ (token key) | ✅ | UDP open | [→](../tutorial/udp-kcp-fec.md) |
| UDP + QUIC | UDP | ✅ (TLS 1.3, session-bound) | ✅ | UDP open | [→](../tutorial/udp-quic.md) |
| WS | WebSocket | proof only¹ | — | — | [→](../tutorial/websocket.md) |
| WS Mux | WebSocket | proof only¹ | ✅ | — | [→](../tutorial/websocket.md) |
| WSS | WebSocket | ✅ (TLS) | — | certificate | [→](../tutorial/websocket-tls.md) |
| WSS Mux | WebSocket | ✅ (TLS) | ✅ | certificate | [→](../tutorial/websocket-tls.md) |
| **xDiRvs** (xDi, ICMP) | ICMP / ICMPv6 | ✅ (token key) | ✅ | Linux, root, ICMP open | [→](../tutorial/xdi-icmp.md) |

"Encrypted handshake" means the tunnel's own credential is protected on the
wire. ¹ TCP, TCP Mux, WS and WS Mux run the plain engine, whose handshake
carries the token as it is and whose traffic is not encrypted. Set an
[encryption](encryption.md) on them (`stealth`, `stealth+`, or `scrap` on TCP
and TCP Mux) to keep both off the wire. UDP proves the token with a challenge
and response and does not encrypt. TCP + Stealth, QUIC and the token-keyed
transports (UDP + KCP + FEC, TCP + PCK, xDi) encrypt; WSS and WSS Mux carry the
token inside TLS.

**Mixed versions.** An updated end still makes a tunnel with a v2.0.0 end on
TCP, TCP Mux, WS and WS Mux: it notices the older one and runs v2.0.0's engine
for that tunnel, with v2.0.0's handshake
([ADR 0006](adr/0006-plain-transports-prove-both-ends.md)), until the other end
is updated too; then both move to the plain engine on their own. Update one end
at a time — see [Updates](updates.md).

QUIC binds the credential to its TLS session, as WSS does. The client does
not verify the server's certificate — the tunnel trusts its token — so it does
not send the token either: it proves it holds it with an HMAC over keying
material exported from the TLS session, and the server answers with a proof of
its own. Something that terminates the TLS on the path holds a different
session with each end, so neither proof means anything to it and neither
reveals the token. **Upgrade the Iran server first**: a new server still takes
an older client's plain token, but a new client never sends one, so an older
server refuses it (the client's log says so).

Every transport can carry **UDP on its forwarded ports** — it is a per-tunnel
setting, off by default, and independent of the transport. See
[Forwarded UDP](forwarded-udp.md).

---


Connection Test checks each automatic Vision cover with the pinned Xray
Chrome/Vision helper pair and an authenticated echo before selecting it. A
successful ordinary TLS 1.3/H2 connection alone is insufficient: Xray's pinned
REALITY parser can reject a cover's handshake records. Failed candidates are
skipped in order; when none work, the skipped row includes each candidate's
failure instead of treating it as an Iran/Kharej route failure. Each candidate
has an eight-second startup/handshake budget and temporary helpers are stopped.
The automatic order is Microsoft, Bing, then Apple as a last fallback. The
startup screen separates a locally verified cover from the two-server verdict,
and shows skipped helpers with their reasons. Probe banners and generic Xray
deployment warnings go to a private `vision-cover.log` in the temporary test
directory; a failed cover shows that path while the test is open. Apple and
temporary-port caveats are shown once in the menu instead of repeated helper
output. These files are removed when the test closes.


## TCP family

### TCP
A plain, reliable TCP stream. The simplest transport and a fine default on a
clean link. Fast, low overhead, no encryption of its own — anything sensitive
inside it should already be encrypted (VPN or TLS traffic usually is).

### TCP Mux
The same TCP stream, but many logical connections are **multiplexed** over a
small pool of real connections (via smux). This cuts the cost of opening a fresh
connection per request and behaves well when a service makes many short-lived
connections. Supports the PROXY protocol.

### TCP + Stealth
A TCP tunnel wrapped in a **Noise (NNpsk0) record layer**. On the wire it is two
short bursts that look like random bytes, followed by an encrypted stream that
looks the same — **no TLS ClientHello, no recognisable protocol, nothing for
deep packet inspection to fingerprint**.

The pre-shared key is derived from the tunnel token, so the transport needs no
key of its own. Because that key is mixed in from the first message, a peer
without the token cannot even complete the handshake: the server replies with
nothing, so a port scan finds a dead port rather than a service. Reach for it
where filtering is heavy and you want the connection itself to be unremarkable.
Costs a little more CPU than plain TCP for the encryption.

### TCP + PCK
A TCP transport that **does not use the kernel's TCP stack**. It builds its own
segments and reads the replies straight off the network device, upstream of
connection tracking and of every netfilter chain — so the machinery that would
normally reset, throttle or drop a long-lived TCP flow has nothing to act on.

Nothing is forged: the addresses and ports are real and the replies route
normally. What does not exist is the connection — no handshake, no socket, no
kernel state — while the segments themselves carry the timestamps, sequence
numbers and window a real one would. KCP underneath supplies the reliability the
absent stack would have.

Reach for it when a plain TCP tunnel connects and then dies, stalls or is
throttled for no reason the logs can explain. Linux only, needs root, and both
ends must be on it. See [TCP + PCK](tcp-pck.md).

---

## UDP family

### UDP
Raw datagrams, for forwarding UDP-based services — and only those: the exposed
ports listen on UDP and nothing else, so a TCP service is not carried at all.
No reliability layer — packets that are lost stay lost, which is correct for
protocols that expect that.

### UDP + KCP + FEC
A **low-latency gaming tunnel**: a reliable, ordered protocol built on top of
UDP, with **always-on forward error correction**. For every batch of data
packets it sends a few parity packets, so the receiver repairs lost packets
**instantly** instead of waiting a full round trip for a retransmit. Every
preset runs the same latency-first ARQ (NoDelay, a 10 ms tick, immediate ACKs,
KCP's own congestion window off) with the window kept near the
bandwidth-delay product so queueing — and therefore ping — stays bounded. This
is the transport for a route that loses packets where TCP keeps backing off, and
for real-time traffic like games where a stall hurts more than a little
overhead. Datagrams are encrypted with a key derived from the tunnel token.

> KCP runs over UDP. **If your provider filters or throttles UDP, it will not
> help** — use a TCP-based transport instead. Test before committing to it.

[Tunnel Metrics](tunnel-metrics.md) shows KCP's retransmits, lost/duplicated
segments and how many packets FEC repaired — the numbers that tell you whether
KCP is earning its overhead on your route.

### UDP + QUIC
The tunnel inside QUIC streams: its own TLS 1.3, its own stream multiplexing,
congestion control and loss recovery, so every byte is encrypted and there is
nothing to hand-tune.

**Offered, not recommended.** QUIC was built here once, tested on a real Iran
route, and dropped because it never completed a handshake there while KCP on the
same link ran at full speed. That finding still stands, which is why the Link
Test's advisor recommends KCP for a lossy link and names QUIC only as the other
thing to try. Test it on your own route before committing to it.

---

## ICMP family

Not a flavour of TCP or UDP but a different idea about how to move bytes at
all. Linux-only, and needs root.

### xDiRvs (reverse xDi)
`transport = "xdi"`. On the menu it is **xDiRvs**, to tell it from the **xDi**
carrier of the [direct tunnel](l3-direct-tunnel.md), which rides the same ICMP
framing.

The KCP transport with its packets inside **ICMP echo requests and replies**
instead of UDP datagrams. Everything above the packet layer — reliability, error
correction, encryption — is identical.

For the one network where UDP and TCP are filtered but ICMP is not, because ping
is how such a network proves itself reachable. ICMP has no ports, so a raw ICMP
socket receives every ping the host sees; each tunnel derives a **session tag**
from its token, and a packet without this tunnel's tag is dropped without a
second look — which is how several xDi tunnels share one host, and stay clear of
stray pings and the kernel's own replies. Within a tunnel, each session — the
control channel and every pooled connection — takes an **echo identifier** of
its own, which is what stands in for the port ICMP does not have.

Slower than everything else and heavy on ICMP rate limits. A last resort, not a
default.

### IP Spoofing

Not here: IP Spoofing is not a reverse transport. Moved. The forged-source carrier is part of the **direct tunnel** now, not a
reverse transport: `transport = "spoof"` is refused at startup and the wizard
offers it under **Direct** instead. Everything it does is unchanged — the same
profiles, the same forged sources, the same evasion knobs — and it is documented
in **[IP Spoofing](ip-spoofing.md)** and **[the direct tunnel](l3-direct-tunnel.md)**.

A reverse tunnel could not use it: its pooled sessions all arrive at one address,
because a forged packet carries nothing to tell them apart by, so they collapsed
onto a single session and closed one another. A direct tunnel has one session.

## WebSocket family

These frame the tunnel as ordinary web traffic, which is useful where only
HTTP/HTTPS gets through, or where you want to sit behind a CDN.

### WS / WS Mux
Plain (unencrypted) WebSocket. `WS Mux` adds multiplexing over a connection pool
and supports the PROXY protocol. Because the transport itself is not encrypted,
the token travels in the clear — fine behind TLS termination you control, but
prefer WSS, or set an [encryption](encryption.md), on an untrusted path.

### WSS / WSS Mux
WebSocket over **TLS**. `WSS Mux` adds multiplexing (and the PROXY protocol).

- **The token** travels in the upgrade's `Authorization` header, inside TLS.
  The certificate is not verified (the tunnel trusts its token, and the cert is
  often self-signed), so something that terminates the TLS on the path could
  read it. With an [encryption](encryption.md) set, the header carries a value
  derived from the token instead, and the traffic is encrypted inside the TLS
  as well.
- **A request without the token** — a browser, a scanner — is answered
  `401 unauthorized`. The nginx decoy page was v2.0.0's WSS engine
  ([Decoy site](camouflage.md)); for a port that answers like a web server,
  use TCP or TCP Mux with `encryption = "scrap"`.
- **Splash** (`splash = true`) pads the first records so their sizes do not
  give the tunnel's handshake away. See [Encryption → Splash](encryption.md#splash).

**Certificate:** at setup you can get a **Let's Encrypt** certificate
(renewed automatically, needs a domain pointing at the server) or use a
self-signed one. This is asked during tunnel creation, and can be changed later
from **Edit → Certificate**.

> **CDN note:** to sit behind a CDN, the tunnel must be WSS/WSS Mux on a
> CDN-proxied port (443, 8443, 2053, …). Setup warns you if you point a raw
> transport at a CDN, or at a domain whose AAAA record would send the tunnel
> over IPv6.

---

<div dir="rtl">

## Experimental family

New shapes, under **Setup → Reverse → Experimental**. Both servers need the
same build, and the wire may change between versions; the Connection Test
includes them.

### Sudoku

Stealth (Noise) with the whole stream written as printable ASCII: six bits to
a character in `@`–`~`, with random spaces and punctuation between them. A
classifier that flags traffic because it looks fully encrypted — uniformly
random bytes, mostly unprintable — sees text. It is tcpmux with
`encryption = "sudoku"` on both servers; the setup link carries it, and the
menus, panel and cards name it Sudoku. The wire carries about 1.4 bytes per
byte, so on a link that is full it gives about 70% of tcpmux's speed. The
codec runs at about 400 MB/s a core each way; with both servers and the path
on one machine it measured 1255 ↓ / 1028 ↑ Mbit/s against tcpmux's 1848 /
1866.

The layout is ported from Xray-core's `finalmask/sudoku` (MPL-2.0), packed in
both directions.

### Ledger

The kharej looks like a log agent (Fluent Bit, Vector) shipping logs to a
collector on the Iran server. Each connection is HTTP/1.1 POSTs of NDJSON to
a path such as `/api/v1/logs/bulk`, chunked, one log line after another; a
POST ends after a random 1–8 MB and the next follows on the same keep-alive
connection, and the collector answers each with a chunked 200 of its own
lines. A steady, heavy upload from the side that connects is what a log
shipper does, and in a reverse tunnel that is the heavy direction.

Stealth runs inside: the bytes are the `msg` of the lines, written in a
Sudoku alphabet that needs no escaping in JSON, so every line is valid JSON
with text in it. Each request proves the token in `Authorization: Bearer`
(a nonce and an HMAC over it and the minute, accepted once); without it the
port answers as an ingest API does: `404` or `401` in JSON, `400` for what is
not HTTP. The wizard suggests port 8080. It is tcpmux with
`encryption = "ledger"` on both servers.

Plain HTTP can be read along the way: test it on the route before relying on
it.

### Tide

Ledger with the two directions on different connections. A Tide group is
four log-shipper connections that carry only kharej → Iran (Ledger's POSTs)
and one more that carries Iran → kharej for all four: a configuration watch,
one long `POST` to a path such as `/api/v1/config/watch` whose streamed
answer is JSON lines with the bytes in `value`, each tagged with the
connection it belongs to. So no connection carries much both ways — a log
shipper only uploads, a watcher only downloads — and each looks like the
thing it pretends to be. Every connection is its own Stealth session.

Each of the four is one pooled tcpmux connection, with its own bytes in order
on its own socket: a lost packet holds up only that connection, as on tcpmux.
One group fills four places in the pool. The control channel is one Ledger
connection. Without the token the port answers as Ledger's does. It is tcpmux
with `encryption = "tide"` on both servers; the wizard suggests port 8080.

With both servers and a 70 ms path on one machine it measured 2036 ↓ /
1980 ↑ Mbit/s, against Ledger's 1943 / 1135 and tcpmux's 2282 / 1865.

### Chameleon

A different cover for every connection, so no single signature fits the
tunnel. The covers are Sudoku's text, Sudoku's entropy layout (binary bytes
with at most three bits set, where random bytes average four), Ledger's log
uploads, and Stealth+. The kharej picks one at random for each new
connection, never the same one twice running.

Each cover can listen on a port of its own. The wizard puts Ledger on the
tunnel port (8080 by default) and suggests free ports for the other three,
such as 2083, 2087 and 8443. Several covers can also share one port: Iran
tells them apart by their first bytes, which every cover sends before it
waits for an answer. Nothing announces the choice, and the two ends need no
shared schedule.

Iran gives each pooled connection a lifetime of 2–30 minutes. When it is up,
the connection stops taking new streams, the kharej is asked for a
replacement (under another cover), and the old connection closes once its
streams have ended. No stream is cut, so a stream that lasts longer keeps its
connection open longer. The control channel stays on the tunnel port with
one cover.

In the config it is tcpmux with `encryption = "chameleon"` and a list such as
`chameleon = ["ledger", "sudoku:2083", "entropy:2087", "stealth+:8443"]` on
both servers. Leave the list out to put every cover on the tunnel port. The
setup link carries the list, so open the extra ports on Iran's firewall too.

With both servers and a 70 ms path on one machine, all covers on one port, it
measured 2502 ↓ / 1400 ↑ Mbit/s, against tcpmux's 2359 / 2097 and Ledger's
1995 / 1112 in the same run.

## Speed

TCP and TCP Mux can carry each tunnel connection over several sockets at
once, for routes that throttle each connection or lose packets:
[Speed: Stripe](speed.md).

## خلاصهٔ فارسی

هر تونل روی **یک ترنسپورت** حمل می‌شود که موقع ساخت انتخاب می‌شود و بعداً از
`Edit → Change transport` قابل تعویض است (روی هر دو طرف). همه یک ترافیک را
جابه‌جا می‌کنند؛ تفاوتشان در چیزی است که روی سیم دیده می‌شود.

**خانوادهٔ TCP:** *TCP* ساده و سریع (نقطهٔ شروع)؛ *TCP Mux* برای سرویس‌هایی با
اتصال‌های کوتاه و زیاد؛ *TCP + Stealth* رمزنگاری Noise بدون هیچ fingerprint —
بهترین گزینه برای فیلترینگ سنگین؛ *TCP + PCK* که اصلاً از استک TCP کرنل استفاده
نمی‌کند و برای وقتی است که تونل TCP وصل می‌شود و بعد بی‌دلیل می‌میرد.

**خانوادهٔ UDP:** *UDP* خام (بدون قابلیت اطمینان)؛ *UDP + KCP + FEC* تونل
کم‌تأخیر بازی با تصحیح خطای همیشه‌روشن؛ *UDP + QUIC* که فقط «در دسترس» است و
پیشنهاد نمی‌شود چون روی مسیر واقعی ایران handshake را کامل نمی‌کرد.

**خانوادهٔ WebSocket:** شبیه ترافیک وب معمولی و سازگار با CDN. *WSS* توکن را
داخل TLS می‌فرستد؛ با [Encryption](encryption.md) (Stealth یا Stealth+) به‌جای
توکن مقداری مشتق‌شده از آن می‌رود و ترافیک داخل TLS هم رمز می‌شود.

**خانوادهٔ ICMP:** *xDiRvs* (در فایل `transport = "xdi"`) که تونل معکوس را
داخل پینگ می‌برد، برای شبکه‌ای که TCP و UDP را می‌بندد ولی ICMP را نه؛ روی IPv4
و IPv6 (ICMPv6)؛ لینوکس + root می‌خواهد. *IP Spoofing* که مبدأ پکت‌ها را جعل می‌کند فقط در تونل مستقیم
(Direct) است.

روی **همهٔ** ترنسپورت‌ها می‌شود UDP پورت‌های forward شده را هم عبور داد — یک
تنظیم جدا و پیش‌فرض خاموش است: [Forwarded UDP](forwarded-udp.md).

</div>

---
[← Back to the docs index](README.md) · [Setup walkthroughs →](../tutorial/README.md)

---

*Last verified against Backpack v2.0.0.*
