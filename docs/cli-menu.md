# The CLI menu — complete reference

Every option in every menu, including the advanced ones. Open the menu as root:

```bash
sudo backpack
```

Each option carries a short gray description in the terminal; this page is the
long form. For *how to set a tunnel up*, use the
[tutorials](../tutorial/README.md) instead — this page is what each thing **is**.

---

## Main menu

The entries stand under three headings, and `0` leaves, as it goes back on every
other screen.

**Tunnels**

| # | Option | What it does |
|---|--------|--------------|
| 1 | **Setup Iran** | Create the **Iran-side** tunnel that exposes ports. Asks the direction first — reverse or direct. |
| 2 | **Setup Kharej** | Create the **kharej-side** tunnel that holds the real service. Asks the direction first. |
| 3 | **Manage** | Everything about existing tunnels, plus the diagnostics. [↓](#3--manage) |
| 4 | **Connection Test** | Runs every reverse transport and direct carrier between this server and another for real — started on the Iran server, joined on the kharej with the link it prints — and shows which ones carry traffic steadily, which drop, and which never come up, with round trip and speed. Nothing is installed; the test tunnels are gone when it ends. |

**Control**

| # | Option | What it does |
|---|--------|--------------|
| 5 | **Web Panel** | The monitoring dashboard — port, login, certificate. [↓](#5--web-panel) |
| 6 | **Telegram Bot** | Reports, alerts and control from Iran. [↓](#6--telegram-bot) |

**This Server**

| # | Option | What it does |
|---|--------|--------------|
| 7 | **Optimize** | Two entries. **Apply Network Optimizations** applies system-wide kernel/network tuning: BBR + fq, socket-buffer ceilings, file-descriptor limits; answer yes and it prints each change. **High-Concurrency Profile** turns on or off the opt-in profile that widens the source ports to `10240 65535` for a server carrying very many connections (every tunnel port stays reserved, no tunnel restarts) — the menu's side of `backpack tune high-concurrency` and `backpack tune restore`, and of the panel's *Server tuning* card. A reboot is recommended for the file-limit changes. It also keeps the kernel's own ephemeral port range (`32768 60999`) rather than widening it, and reserves the ports your tunnels listen on — see [what it does to ports](#optimize-and-your-service-ports) |
| 8 | **Update** | Verified update with automatic rollback. [↓](#8--update) |
| 9 | **Backup & Restore** | The whole configuration as one `.tar.gz`. [↓](#9--backup--restore) |
| 10 | **Uninstall** | Removes everything Backpack installed. |
| 0 | **Exit** | |

Connection Test includes **Native**, **XHTTP** and **Vision**.

**Gaming mode.** The menu's *Measure* question offers *Full Test* or *Gaming*.
Gaming is for someone who plays or calls over the tunnel: it echoes every
transport ten times a second for thirty seconds instead of once a second for a
minute, runs no speed test, and shows what a game feels — round trip, jitter
(`±3ms`), the worst echo and the share lost. A transport is good if it lost at
most one echo in a hundred. The best one is ranked by latency: the average round
trip, plus twice the jitter, plus ten milliseconds for every percent lost. The
whole run is about two minutes, and it combines with *Only Some*.

**Reading the screen.** While the test runs, the line over the table says which
part is going — the stability check, or the speed test and the tunnel it is on —
and for how long. Every healthy tunnel is speed tested once. Its row then shows
**MAX ↓** and **MAX ↑**, the best one second it carried each way, in Mb/s. The
verdict lists the steady tunnels fastest first (by average speed), each with its
maximum and average, and UDP tunnels with a dash: they are not speed tested. On
a short terminal the live table leaves some rows out and counts them on its last
line; the verdict always lists every one.

**Testing only some transports.** After the preset, the Iran side asks *All* or
*Only Some*. For *Only Some* it lists every transport by its id and takes a
comma-separated list: `tcp, wsmux, kcp`. A name that two kinds share (`pck`,
`xdi`) means both; `direct/pck` or `reverse/xdi` means one. Anything that is not
a transport is refused with the choices, and only direct names with direct tests
off (no root) is refused too, rather than running a test of nothing. A limited
test is a few minutes instead of most of an hour. Nothing changes on the kharej:
it builds what the Iran side started.
The pinned helpers are installed by the test itself when they are missing
(see [Helpers without the installer](transports.md#helpers-without-the-installer)).
An Iran server that cannot reach GitHub gets them from the kharej: it fetches
the pinned releases for Iran's architecture and hands them over, and Iran
installs them only if their checksums match. Only a helper neither side could
get is shown as **SKIPPED**, with the reason. Iran automatically selects a
reachable Vision cover endpoint after verifying its certificate, TLS 1.3 and
HTTP/2 support, trying more sites when the usual three fail; no cover
question is asked. If none is reachable, only Vision is skipped with its
reason. Native and XHTTP use a temporary certificate verified
by the peer; private keys remain on Iran and all temporary files are removed
when the test ends. Use matching Backpack builds on both sides. An **OK** row
requires every scheduled echo and the checked bulk transfer to complete;
interruption, corruption and setup failures cannot pass as steady traffic.

Managed HTTPS tunnels created on Iran also export a **Setup Link** for Kharej's
terminal or `backpack link apply`. It carries the public endpoint, internal
reverse port, matching helper credentials, and private certificate trust when
needed. Vision carries only its public key; server private keys and local
binary paths are never included. Both servers need the same updated build and
the optional helpers. Generate the link on Iran.

A red banner above the menu appears when a newer release exists. It reads a
cached answer, so a slow or blocked GitHub never delays the menu.

---

### Connection Test history

Tests run from the menu or the panel are kept under
`/etc/backpack/connection-tests` (the newest 100, measurements only: no links,
tokens or error text). **Connection Test → History** shows them, and so does:

```bash
backpack test history [--json]
backpack test compare [--json]   # each tunnel across the completed runs
```

## 1 & 2 — the setup wizards

The questions, in the order they are asked. `[Y/n]` marks the default.

### Setup Iran

Both setup entries ask **Reverse or Direct** before anything else. The table
below is the reverse flow; the direct flow is much shorter and is listed after
it.

Set up the **Iran server first**; its summary shows a setup link the kharej
server pastes.

| Prompt | Notes |
|---|---|
| **Select Transport Family** / **Select … Transport** | TCP / UDP / WebSocket / HTTPS / ICMP (**xDiRvs**), then the variant. [Transports](transports.md) |
| **Iran IP Or Domain (What Kharej Dials)** | this server's detected public IP is the default; the setup link carries it to kharej |
| **Backup Addresses For The Kharej** | optional — this server's other IPs, a domain, a CDN edge (`host` or `host:port`). The link carries them and the kharej fails over to them on its own |
| **Tunnel Port** | what the client dials. Refused if already in use for that protocol. `85.10.11.51:443` pins it to one address — see [Port mappings](port-mappings.md#binding-to-one-local-address) |
| **Listen On IPv6 As Well** `[y/N]` | only for a bare port; binds `::`, which accepts IPv4 too on a dual-stack host |
| **Forwarded Ports** | `443`, `443=127.0.0.1:2096`, `443=a:1\|b:2`, `10000-10009`, `85.11.12.13:443=127.0.0.1:2096`, comma separated. [Every form](port-mappings.md) |
| **Tunnel Name** | names the service (`backpack-<name>`) and the config file |
| **Security Token** | generated here — press Enter. The setup link carries it |
| **Carry UDP As Well As TCP On Those Ports** `[y/N]` | off by default. [Forwarded UDP](forwarded-udp.md) |
| **TLS Certificate** | wss/wssmux only — Self-Signed, Let's Encrypt, or Existing Files |
| **Simple Token Auth** `[y/N]` | wss/wssmux only — for a TLS-terminating proxy in front |
| **TCP Flag Pattern** / interface override | the reverse `pck` transport only. [TCP + PCK](tcp-pck.md) |
| **Send Real Client IP (PROXY Protocol)** `[y/N]` | where the transport can carry it. [Real client IP](real-client-ip.md) |
| **Strict Peer Authentication** (Edit) | Refuses a peer that does not prove itself on the handshake, so the token never crosses the wire. Offered on the transports that have the handshake (tcp, tcpmux, ws, wss, wsmux, wssmux, udp). The other end must be v2.0.0 or later or it is locked out; a setup link from v2.0.0 turns it on for both. The panel has the same switch. |
| **How Should The Tunnel Be Tuned?** | [Presets](performance-presets.md) |
| **Fine-Tune The Advanced Settings** `[y/N]` | [↓ the advanced settings](#the-advanced-settings-fine-tune) |
| **Restart This Tunnel On Both Servers Every N Hours (0 = Off)** | off by default — the tunnel recovers from a dropped path on its own. When set, both servers restart it at the same moment (a systemd timer in UTC; the link carries the schedule). Hours count from midnight UTC, so under a day the interval is rounded down to one that divides the day (1, 2, 3, 4, 6, 8, 12); 24 and over, to whole days |

Then one short summary — *Reverse TCP*, where it listens, the address kharej
dials, the forwarded ports and where each lands on kharej, the certificate,
tuning, config file — with two ways to build the kharej under it, and **Create
This Tunnel**:

- **Setup Link** — the `backpack://…` line, for a kharej that already runs
  Backpack: paste it under Setup Kharej → Setup Link (or run
  `backpack link apply '<link>'` there).
- **Install BackPack And Set Up This Tunnel** — one command, run as root on a
  kharej without Backpack: it installs Backpack, builds the tunnel from the
  link, starts it and says whether it connected. Nothing is asked.

Both are shown again under **Manage tunnels → the tunnel → Setup Link**. A
link can be pasted as it arrived — inside a message, in quotes, broken over two
lines. Applying the same link twice on one kharej is refused: a second tunnel
with the same token would take the connection from the first.

### Setup Iran / Setup Kharej → Direct

A direct tunnel is always a full IP tunnel wrapped in Backpack's own GRE — or,
on the **GRE** carrier, the kernel's own, unencrypted — so there is nothing to
choose about the shape or the framing, only how it travels.
[Direct tunnel](l3-direct-tunnel.md)

Set up the **Iran server first**; its summary shows a setup link the kharej
server pastes. The Iran questions, in order:

| Prompt | Notes |
|---|---|
| **How Should The Packets Travel?** | **xDi**, **PCK**, **IP Spoofing**, **SNI Spoofing**, **MASQUE**, **GRE**, in that order; both ends choose the same one. `udp` and `quic` were removed in v2.0.0. **PCK**, **MASQUE** and **GRE** have their own, shorter questions — see below. **MASQUE** is the one where Iran *listens* (it needs a domain and a certificate and key on that server) and the kharej dials; see [the MASQUE carrier](masque-carrier.md) |
| **Kharej IP Or Domain** | Iran dials out, so it needs no inbound port of its own |
| **Tunnel Port** `[9000]` | what kharej binds and Iran reaches |
| **Forwarded Ports (Blank For TUN)** | optional. Blank is a plain private network that routes what it is given. A port something here already listens on (the panel's `7777`) is refused |
| **Tunnel Name** | names the service and the config file |
| **Security Token** | generated here — press Enter. The setup link carries it to kharej |
| **Carry UDP As Well As TCP On Those Ports** `[y/N]` | only when ports were given |
| **Turn On Error Correction (FEC)** `[y/N]` | for a route that drops packets; about a third more traffic |
| **How Should The Tunnel Be Tuned?** | Turbo / Balance / Aggressive — the queue and the socket buffers. [Presets](performance-presets.md) |
| **Fine-Tune The Advanced Settings** `[y/N]` | tunnel addresses (a free `10.10.N.0/30` by default), starting MTU, interface name, GRE key, segment cap, caps |
| **Restart This Tunnel On Both Servers Every N Hours (0 = Off)** | as for reverse above |

Then one short summary — interface, where it dials, forwarded ports, tuning,
config file — with the **Setup Link** (`backpack://…`) and the one-line
**Install BackPack And Set Up This Tunnel** under it, as for reverse, and
**Create This Tunnel**. The link is shown again under **Manage tunnels → the
tunnel → Setup Link**.

On kharej: the same carrier, then **How Do You Want To Set Up This Side?** —
**Setup Link** (paste the line; asks only for a name) or **Manual** (tunnel
port, both tunnel addresses as Iran printed them, a name, and the Iran
server's token, which kharej never generates). A spoof kharej is also asked
for the Iran server's real IP.

**PCK** forwards ports over KCP and has **no TUN**, so it asks none of the questions
above about addresses, MTU, error correction or a token. See
[Direct PCK](direct-pck.md):

| Prompt | Notes |
|---|---|
| **Kharej IP Or Domain** | IPv4 only |
| **Tunnel Port** `[9000]` | what kharej's capture listens on and Iran reaches; nothing may listen on it |
| **Forwarded Ports** | required — PCK carries ports only. A port something here already listens on is refused |
| **Carry UDP As Well As TCP On Those Ports** `[y/N]` | |
| **Tunnel Name** | |
| **How Should The Tunnel Be Tuned?** | Turbo / Balance / Aggressive, each shown with what it sets in the engine: `2 sessions, fast2, 4096-packet windows, 8 MiB buffers, 8 MiB capture`. [Presets](performance-presets.md) |
| **Fine-Tune The Advanced Settings** `[y/N]` | sessions, KCP speed mode, send and receive window, packet size, cipher, caps — all optional, `0`/Enter keeps the preset's |
| **Restart This Tunnel On Both Servers Every N Hours (0 = Off)** | as above |

The token is generated and is the encryption key; the Setup Link carries it. On
kharej, **Setup Link** asks only for a name, and **Manual** asks the tunnel port,
a name, the Iran server's token and the preset. (Before: interface, both tunnel
addresses, MTU, error correction and a token question on every side.) The
kharej side dials only its own services by default — `127.0.0.1` and its own
addresses; for a target on another machine, set `pck_remote_targets = true`
in the kharej server's file.

**GRE** is the kernel's own GRE, and it is **not encrypted**: it travels as
bare IP protocol 47, and whatever crosses it is in the clear unless it is
encrypted itself. The wizard says so first, then asks less than the others —
there is no port, no token and no error correction:

| Prompt | Notes |
|---|---|
| **Kharej IP Or Domain** | an IPv4 address makes the tunnel `gre`, an IPv6 one `ip6gre` |
| **Forwarded Ports (Blank For TUN)** | as above |
| **Tunnel Name** `[gre-iran]` | the next free one is offered: `gre-iran-2`, … |
| **Carry UDP As Well As TCP On Those Ports** `[y/N]` | only when ports were given |
| **How Should The Tunnel Be Tuned?** | the interface's queue |
| **Fine-Tune The Advanced Settings** `[y/N]` | tunnel addresses, IPv4 or IPv6 between the servers (for a domain), this server's own GRE address (blank = the route's), MTU (0 = the interface's less GRE's own), Auto MTU, interface name, the GRE key, segment cap, caps |
| **Restart This Tunnel On Both Servers Every N Hours (0 = Off)** | as above |

The interface, the `10.10.N.0/30` and the **GRE key** are chosen for every GRE
tunnel, so several can share one server — to different kharej, or more than
one to the same — and the setup link carries the key and this server's address
to the kharej. On kharej, **Manual** asks the Iran server's address, the two
tunnel addresses and the GRE key from the Iran server. [GRE](l3-direct-tunnel.md#kernel-gre)

**IP Spoofing** and **SNI Spoofing** keep the classic wizard: no setup link,
both ends set up by hand, the **kharej** side suggests the token and the Iran
side pastes it (left blank, Iran generates one to carry over), and both are
asked the tunnel addresses. Their answers — which forged source a route
carries, which domain it lets through — are worked out on each machine.

The MTU is not a question worth agonising over: the tunnel measures the path
once it is up and corrects the interface itself.

### Setup Kharej

After the transport (the same one as Iran), **How Do You Want To Set Up This
Side?** — **Setup Link** (paste the line; only the name is asked) or
**Manual**:

| Prompt | Notes |
|---|---|
| **Iran IP Or Domain** | resolved and checked: a CDN in front of a raw transport, or an AAAA record that would send the tunnel over IPv6, is warned about |
| **Tunnel Port** | the same one Iran binds |
| **Tunnel Name** | |
| **Security Token (From The Iran Server)** | no default — paste Iran's |
| **Edge IP (Optional, For A CDN)** | WebSocket family only — connect to a CDN edge rather than the server address |
| **Simple Token Auth**, **TCP Flag Pattern** | as above, where the transport calls for them |
| **Optional Connection Settings** `[y/N]` | opens: **Proxy URL** (not on datagram transports), **Interface** / **Source Address** (multi-homed hosts only), **Backup Addresses**, then **Automatic Failover To The Healthiest Address** or **Load Balance Over All Addresses**. [Failover](failover-load-balancing.md) |
| **How Should The Tunnel Be Tuned?** | the same one as Iran |
| **Fine-Tune The Advanced Settings** `[y/N]` | |

---

## 3 — Manage

**Tunnels**

| Option | What it does |
|---|---|
| **Manage Tunnels** | Per-tunnel actions. [↓](#manage--manage-tunnels) |
| **Set Up From A Link** | Paste the other server’s setup link and this end is built from it. |
| **Restart All** | Restarts every tunnel at once and reports how many failed. |
| **Auto Refresh** | Restart every tunnel every N hours. `0` disables it. |

**Watch**

| Option | What it does |
|---|---|
| **Status** | A live table of every tunnel: role, transport, state, uptime, traffic. |
| **Tunnel Metrics** | Traffic and connections per transport and, on KCP, retransmits, loss and packets repaired by FEC. Totals survive restarts. [More](tunnel-metrics.md) |
| **Health Check** | Tests the server, the panel and every tunnel, and prints a **fix** under each problem it finds. Start here when something is wrong. [More](health-check.md) |
| **Ping All** | Latency and loss to the far end of every tunnel at once, one line a tunnel (a client measures the server it dials, a server the peer connected to; tunnels sharing a server are measured once). The panel's *Ping all* and the Telegram bot's *Ping all* show the same list. |
| **Exit Health** | Scores and ranks every server address of a tunnel by `rtt + 2·jitter + 20·loss%`, and offers to pin the healthiest as the primary. The manual companion to health failover. |

**Test**

| Option | What it does |
|---|---|
| **Link Test** | Measures the real route (latency, jitter, loss) and recommends a transport with matching timers. On a lossy link it names the exact FEC ratio and offers to apply it. [More](choosing-a-transport.md) |
| **IP Spoofing Tester** | Two-node test that finds which forged source IPs actually cross the path. [More](ip-spoofing.md#the-ip-spoofing-tester) |

**Tools**

| Option | What it does |
|---|---|
| **Built-in Proxy** | Makes this node its own SOCKS5/HTTP backend, so nothing separate has to be installed behind the tunnel. [↓](#manage--built-in-proxy) |
| **File Locations** | Where every config, service, log and backup lives. [More](server-layout.md) |

### Manage → Manage Tunnels

Pick a tunnel, then:

| Action | What it does |
|---|---|
| **Edit** | Everything about the tunnel's configuration. [↓](#manage--manage-tunnels--edit) |
| **Start / Stop / Restart** | The systemd service for that tunnel. |
| **Live Log** | Streams the journal. Ctrl+C returns. |
| **Delete** | Removes the tunnel permanently, after a confirm. |

### Manage → Manage Tunnels → Edit

The screen opens with a summary of the tunnel's current settings, then offers
only the entries that apply to its role and transport.

The entries stand under the same headings for every transport and on both sides.

#### On a server (Iran) tunnel

**Connection**

| Entry | What it does |
|---|---|
| **Tunnel Port** | The control port clients dial. Checked against what is already bound *on that protocol*. **Change the client to match**, or it cannot reconnect. |
| **Transport** | Switches the carrier, keeping name, token and ports. **Switch the other side too.** A TLS transport generates a self-signed certificate automatically if needed. |
| **Iran Address** / **Kharej Address** | What the setup link carries: the address the kharej dials, and the kharej’s own. |
| **Fallback Transports** | Tried in turn when the chosen transport is blocked. [More](transport-fallback.md) |

**Ports**

| Entry | What it does |
|---|---|
| **Forwarded Ports** | Enter the **full new list**, not an addition. |
| **Forwarded Ports Carry** | Carry UDP on the exposed ports too. Off by default. [More](forwarded-udp.md) |
| **Real Client IP** | PROXY protocol v2. **The service must be set to accept it first** or every connection breaks. [More](real-client-ip.md) |

**Security**

| Entry | What it does |
|---|---|
| **Encryption** | Encrypts what the transport carries. **Both ends must match.** [More](encryption.md) |
| **Strict Peer Authentication** | Refuse a peer that does not prove itself, so the token never crosses the wire. |
| **Certificate** | wss/wssmux only. Switch between self-signed and Let's Encrypt. [More](../tutorial/websocket-tls.md) |

**Performance**

| Entry | What it does |
|---|---|
| **Preset** | Rewrites **every** tuning value — buffers, pool size, mux windows, and on KCP the ARQ and FEC settings. Use the same preset on both ends. |
| **Speed** | Stripe spreads each connection over several sockets. **Both ends must match.** [More](speed.md) |
| **Limits** | Max simultaneous connections and Mbit/s for this tunnel as a whole; `0` = unlimited. Warns below 10 connections — one browser opens more. [More](limits.md) |
| **TCP MSS Clamp** | Non-datagram transports only. Leave at 0 unless Health Check reports a smaller path MTU — it prints the number. **Same value on both ends.** [More](mss-clamp.md) |
| **TCP Flags** | the reverse `pck` transport only. What this end's flag field says; each end decides its own, so they need not match. [More](tcp-pck.md) |

**History**

| Entry | What it does |
|---|---|
| **Undo A Change** | Restore an earlier configuration. |

#### On a direct tunnel

Its own screen, without the headings.

| Entry | What it does |
|---|---|
| **Preset** / **Fine-Tune** (a direct PCK tunnel) | direct `pck` only, in place of MTU, MSS clamp and the interface: the preset resets sessions, mode and windows; Fine-Tune sets them one by one and the cipher. A PCK tunnel is not edited into another carrier, or another into PCK. [More](direct-pck.md) |
| **IP Spoofing** | `spoof` only. The forged source, the profile, and everything else. [More](ip-spoofing.md) |
| **Show GRE Key** / **Kharej Address** / **Iran Address** | direct `gre` / `ip6gre` only, in place of the token and the carrier: the key both ends share, and the other server's address — an address of the other family moves the tunnel between `gre` and `ip6gre`, and the other end must follow. A GRE tunnel is not edited into another carrier, or another into GRE; set the new one up and delete the old |

#### On a client (kharej) tunnel

The same headings, with what this side decides:

| Entry | What it does |
|---|---|
| **Tunnel Port** | Must match the server side. |
| **Iran Address** | The Iran IP or domain. |
| **Transport** | Switches the carrier, keeping name, token and ports. **Switch the other side too.** A TLS transport generates a self-signed certificate automatically if needed. |
| **Fallback Transports** | As on the server. |
| **Backup Addresses** | The full new list; empty clears them. The client walks the list until one answers. [More](failover-load-balancing.md) |
| **Load Balancing** | Off: backups are spares, used one at a time. On: connections are spread over all of them at once. **Every address must reach the same server.** |
| **This Server’s Address** / **Interface** | Which address and network device it leaves by, when it has several. |
| **Encryption**, **Strict Peer Authentication** | As on the server. |
| **Preset** | Rewrites **every** tuning value — buffers, pool size, mux windows, and on KCP the ARQ and FEC settings. Use the same preset on both ends. |
| **Speed**, **TCP MSS Clamp**, **TCP Flags** | As on the server, where the transport applies. |
| **Undo A Change** | Restore an earlier configuration. |

Every edit is written and applied in one go, and **reverted automatically if the
tunnel does not come back up**.

### Manage → Built-in Proxy

This node serves its own SOCKS5 or HTTP proxy on a loopback port, so the tunnel
exit *is* the proxy — no xray, no panel, nothing separate to keep running. Then
forward a tunnel port to `127.0.0.1:<that port>`.

| Prompt | Notes |
|---|---|
| **Proxy type** | SOCKS5 (works for most apps, carries UDP too) or HTTP (for clients that only take an HTTP proxy) |
| **Port to listen on** | loopback only; you choose, nothing is assumed |
| **Require a username/password** | set one unless the forwarded port on the Iran server is closed to everyone but you. The proxy binds loopback here, but the tunnel forwards it to a public port there, and the tunnel token authenticates the two servers — not the people using the port. Without auth it is an open proxy for anyone who reaches that port. |

Whatever the answer, the proxy refuses to reach this server itself: loopback,
unspecified, link-local (the cloud metadata address among them) and multicast
destinations are refused after the name is resolved, for SOCKS5 CONNECT, SOCKS5
UDP and the HTTP proxy. Other private addresses stay reachable — reaching a LAN
behind the kharej is a common reason to run it.

---

## 5 — Web Panel

The web dashboard, recommended on the **Iran** server; it also adds and edits
tunnels (see [Web Panel](web-panel.md)). The header shows
the URL, the login code and the state.

| Option | Notes |
|---|---|
| **New Login Code** | Sign In — a new random 8-digit code |
| **Custom Password** | Sign In — replaces the login code with your own |
| **Two-Factor Sign-In** | Sign In — a code from an authenticator app as well as the password |
| **Panel Port** | Address — default 7777 |
| **Panel Path** | Address — the secret part of the URL |
| **Certificate** | Address — serve the panel over HTTPS |
| **Restart Panel** | Service — also starts it when stopped |
| **Stop Panel** | Service — disables the web UI. Monitoring, alerts and the watchdog keep running — they live in a separate service |

[More](web-panel.md)

---

## 6 — Telegram Bot

The header shows the report interval, relay status, alert summary and admin
count.

| Option | Notes |
|---|---|
| **Configure Bot** | token, admin id, and how the bot reaches Telegram (automatic through a tunnel peer, always a named tunnel, or direct) |
| **Alerts** | warn when CPU, memory or disk crosses a threshold, a tunnel goes down or comes back, or a new release appears — each with a recovery message. [More](alerts.md) |
| **Admins** | who else may use the bot, and who may only look |
| **Diagnose Relay** | names the exact hop that is broken when messages do not arrive |
| **Send Test Report** | verifies the whole chain |
| **Disable Reports** | stops the scheduled reports |

[More](telegram-bot.md)

---

## 8 — Update

| Option | Notes |
|---|---|
| **Check For Updates** | Downloads the release, **verifies it against the published SHA-256**, installs it, and rolls back automatically if a tunnel does not come back up. Anything that cannot be verified is refused rather than installed |
| **Install From A File** | For a server that cannot reach the release host: put the archive (and its `SHA256SUMS`) where the screen says, and it is installed the same way. |
| **Restore Points** | Go back to a previous version |
| **Release Channel** | stable only, or also test pre-releases |

[More](updates.md)

---

## 9 — Backup & Restore

A backup bundles **every tunnel, the web-panel password, Telegram settings, TLS
certificates and the auto-refresh schedule** into one portable `.tar.gz` under
`/root/BackPack/backups`.

| Option | Notes |
|---|---|
| **Create Backup** | Choose the directory; the file is timestamped. **Keep it private — it contains tokens and the panel password.** |
| **Restore Backup** | Pick one from the folder or enter a path. **Overwrites** existing tunnels and settings, after a confirm. The panel is restarted so a restored password takes effect. |
| **Off-Site Copy** | Sends a copy of each automatic backup to another machine. |
| **Test A Restore** | Opens a backup and checks it without changing anything. |
| **Show Fleet Key** / **Restore Fleet Key** | Only when managed servers have stored passwords: the key that unlocks them on another machine. |

[More](backup-restore.md)

---

## The advanced settings (Fine Tune)

Asked at the end of both setup wizards behind
**"Fine-Tune The Advanced Settings"** (default: no), and available
per-tunnel in the web panel's **Fine Tune** drawer.

**You do not need any of these.** The preset has already filled in every value,
and each prompt starts from the preset's answer — anything you leave alone keeps
it. Editing them marks the tunnel **Custom**, so a later preset change will not
silently overwrite your answers.

### Asked on both roles

| Setting | What it is |
|---|---|
| **TCP_NODELAY** | Sends small writes immediately instead of waiting to coalesce them. On = lower latency, slightly more packets. |
| **Keepalive period (seconds)** | How often the connection is probed for liveness. |
| **Heartbeat interval (seconds, 0 to disable)** | The tunnel's own liveness message. Too short wastes bandwidth on a slow link; too long delays noticing a dead peer. Link Test derives a value from your real round trip. |
| **Log level** | `info` (default), `debug`, `warn`, `error`. |
| **Write logs as JSON** | For a log collector or a script. The human-readable text format stays the default. |

### Server only

| Setting | What it is |
|---|---|
| **Channel size** | The queue between the accept loop and the forwarders. Bigger absorbs bursts at the cost of memory. |

> **Forward UDP** used to be asked here. It is now asked in the main server flow,
> right after the exposed ports — and changed afterwards from
> **Edit → Forwarded Ports Carry**.

### Client only

| Setting | What it is |
|---|---|
| **Connection pool size** | How many connections are kept ready to carry a forward, so a new one need not be dialled first. |
| **Aggressive pool** | Refills the pool harder — faster under bursty load, more idle connections. |

### Non-datagram transports

| Setting | What it is |
|---|---|
| **TCP MSS clamp (bytes, 0 = automatic)** | The largest TCP payload the tunnel puts in one packet. **Keep it at 0** unless Health Check reports the path cannot carry full-sized packets; it prints the number, and both ends need the same one. Deliberately not part of any preset. [More](mss-clamp.md) |

### Mux transports (tcpmux, wsmux, wssmux)

| Setting | What it is |
|---|---|
| **Mux connections/sessions** | How many real connections carry the multiplexed streams. |
| **Mux version** | smux protocol version, 1 or 2. |
| **Mux frame size** | The largest chunk written per frame. |
| **Mux receive buffer** | Per-session receive window — the ceiling on in-flight data for the session. |
| **Mux stream buffer** | Per-stream window, which is what stops one heavy stream consuming the session. |

### KCP transports (kcp, xdi, spoof, pck)

| Setting | What it is |
|---|---|
| **KCP MTU (bytes)** | Keep it **below the path MTU**. |
| **KCP interval (ms)** | The tick. Lower reacts faster and costs CPU; 10 ms on the gaming presets. |
| **KCP send window / receive window (packets)** | Packets in flight. With congestion control off the window **is** the queue — bigger is not better for ping. (On `pck` it is the *ceiling*: the engine moves its window below it by what it reads of the path's delay.) |
| **FEC data shards** | Packets per parity group. `0` disables error correction. |
| **FEC parity shards** | Losses repairable per group. |

The shard counts must match on both ends. [More](../tutorial/udp-kcp-fec.md)

### Plain `tcp` only

| Setting | What it is |
|---|---|
| **Zero-copy forwarding (experimental)** | Lets the kernel move bytes directly between the two sockets. The fastest path here and the least proven — try it on a spare tunnel first. Linux only, plain `tcp` only, and only when the tunnel has no bandwidth limit; anything else quietly keeps the buffered path. Purely local, so the two ends need not agree. |

---

## Optimize and your service ports

Optimize tunes the kernel for a machine carrying a lot of connections. One of
the things it deliberately does **not** do is widen the ephemeral port range,
and it is worth knowing why.

The ephemeral range is the set of ports the kernel hands out as the *source*
port of outgoing connections. On Linux it is `32768 60999` by default, and
Optimize leaves it there. Widening it — which this used to do, to `1024 65535` —
means every service port on the machine is inside the range something can be
given, and **a port held as the source of an outgoing connection cannot be bound
by the service that owns it**.

That failure is unusually hard to read, because the port is taken by a
connection rather than a listener:

```
$ ss -tlnp | grep 62050        # what everyone runs
                               # → nothing at all

$ ss -tnp | grep 62050         # what is actually there
ESTAB 127.0.0.1:62050 127.0.0.1:46877 users:(("some-process",pid=...))
```

So the service fails to start with `address already in use`, and the usual
command to find the culprit shows an empty result. It is intermittent by nature
— it depends on which source port the kernel happened to pick — which is why it
can appear weeks after everything was set up, and clear when whatever held the
port is restarted.

Optimize also writes the ports your tunnels listen on into
`net.ipv4.ip_local_reserved_ports`, so a tunnel port that *does* fall inside the
range can never be taken this way either.

**If a service on your server cannot bind its port**, check the range first:

```bash
cat /proc/sys/net/ipv4/ip_local_port_range      # expect: 32768   60999
grep -r ip_local_port_range /etc/sysctl.conf /etc/sysctl.d/
ss -tnp | grep <the port>                       # -tnp, not -tlnp
```

A range wider than the default, from any source, puts every service above
`32768` at risk. Reserve those ports in `ip_local_reserved_ports` or put the
range back.

---

<div dir="rtl">

## Many connections: `backpack tune`

```bash
sudo backpack tune high-concurrency --reserve-ports 62050,62051
sudo backpack tune restore
sudo backpack tune path-mtu <tunnel-name> <measured-ipv4-mtu>
```

`high-concurrency` is for a server that runs out of source ports, which one
busy local backend can cause. It first reserves what is already reserved, the
TCP ports something is listening on and the tunnels' ports, then widens the
ephemeral range to 10240-65535 and turns busy polling off. Name fixed UDP
services and stopped services yourself with `--reserve-ports`. It is opt-in,
survives a reboot and Optimize, and `restore` puts the original values back.

`path-mtu` sets the tunnel's TCP MSS from a measured path MTU (MTU − 40) and
restarts that tunnel. Run it on both ends; `0` clears it.

## خلاصهٔ فارسی

همه‌چیز از یک منو در دسترس است: `sudo backpack`.

**منوی اصلی:** ۱) ساخت سرور ایران ۲) ساخت کلاینت خارج ۳) مدیریت ۴) پشتیبان‌گیری
و بازگردانی ۵) پنل وب ۶) بهینه‌سازی کرنل (BBR، بافرها، محدودیت فایل) ۷) ربات
تلگرام ۸) آپدیت (با بازگشت خودکار) ۹) حذف کامل.

**منوی Manage** علاوه بر مدیریت تونل‌ها این‌ها را دارد: **Status** (جدول زنده)،
**Health Check** (مشکل را پیدا می‌کند و زیر هرکدام راه‌حل می‌نویسد — از اینجا
شروع کن)، **Link Test** (مسیر را می‌سنجد و ترنسپورت و نسبت FEC پیشنهاد می‌دهد)، **Exit Health**
(امتیازدهی و رتبه‌بندی همهٔ آدرس‌های سرور)، **IP Spoofing Tester**،
**Tunnel Metrics**، **Restart ALL**، **Auto Refresh**، **Built-in Proxy**
(خود این سرور SOCKS5/HTTP شود) و **File Locations**. پراکسی داخلی را بی‌رمز
نگذار مگر پورتِ forward‌شده روی سرور ایران به روی همه جز خودت بسته باشد: توکن
تونل دو سرور را احراز می‌کند، نه کسی را که از پورت استفاده می‌کند. در هر حال به
loopback، link-local (از جمله metadata ابر) و multicast خودِ سرور وصل نمی‌شود.

**منوی Edit** بسته به نقش و ترنسپورت فرق می‌کند. روی سرور: پورت تونل، پورت‌های
forward شده، ترنسپورت، پریست، آی‌پی واقعی کاربر، محدودیت‌ها، **Forward UDP**،
MSS clamp، فلگ‌های TCP (فقط pck)، IP Spoofing (فقط spoof) و گواهی (فقط wss).
روی تونل direct از نوع **GRE** به‌جای توکن و حامل: نمایش کلید GRE و آدرس سرور
مقابل.

**GRE در Setup → Direct:** GRE خودِ کرنل است و **رمزنگاری ندارد** — به‌صورت
IP protocol 47 خام می‌رود و هر چه از آن رد شود آشکار است مگر خودش رمز شده باشد.
سؤال‌هایش کمتر است: آدرس خارج (IPv4 یعنی `gre`، IPv6 یعنی `ip6gre`)، پورت‌های
forward، نام، UDP، preset. پورت تونل، توکن و FEC ندارد. اینترفیس، ‎`/30`‎ و
**کلید GRE** برای هر تونل خودکار انتخاب می‌شود، پس چند تونل GRE روی یک سرور —
حتی چندتا به یک خارج — ممکن است و لینک setup کلید و آدرس ایران را به خارج می‌برد.

**PCK در Setup → Direct:** از نسخهٔ 2.0.0 موتور PCK همان paqet است (KCP و smux
روی بسته‌های TCP ساخته‌شده با libpcap) و **TUN ندارد**، پس فقط پورت forward
می‌کند و سؤال‌های آدرس تونل، MTU، FEC و توکن را نمی‌پرسد. سؤال‌های سرور ایران به
ترتیب: آدرس خارج (فقط IPv4)، **پورت تونل** `[9000]` (چیزی نباید روی سرور خارج
روی این پورت گوش بدهد)، **پورت‌های forward** (اجباری؛ پورتی که روی این سرور
قبلاً گرفته شده رد می‌شود)، UDP هم؟، نام تونل، **پریست** (Turbo پیش‌فرض،
Balance، Aggressive — هرکدام با کاری که در موتور می‌کند، مثلاً
`2 sessions, fast2, 4096-packet windows, 8 MiB buffers, 8 MiB capture`)، و
**Fine-Tune** اختیاری (تعداد session، حالت KCP، پنجره‌های ارسال و دریافت، اندازهٔ
بسته، رمز، محدودیت‌ها — `0` یا Enter یعنی همان مقدار پریست)، و ری‌استارت
زمان‌بندی‌شده. توکن همین‌جا ساخته می‌شود و کلید رمزنگاری است؛ لینک setup آن را
به خارج می‌برد. روی خارج **Setup Link** فقط نام می‌پرسد و **Manual** پورت تونل،
نام، توکن سرور ایران و پریست را. سرور خارج به‌طور پیش‌فرض فقط به سرویس‌های خودش
(127.0.0.1 و آدرس‌های خودش) وصل می‌شود؛ برای مقصدی روی ماشین دیگر
`pck_remote_targets = true` را در فایل سرور خارج بگذار.
روی کلاینت: آدرس و پورت سرور، ترنسپورت، آدرس‌های پشتیبان، پریست و لود بالانس.
هر تغییر یک‌جا نوشته و اعمال می‌شود و **اگر تونل بالا نیامد خودکار برمی‌گردد
عقب**.

**تنظیمات پیشرفته (Fine Tune)** آخر ویزارد پرسیده می‌شود و پیش‌فرضش «نه» است —
**به هیچ‌کدامشان نیاز نداری**، چون پریست همه را پر کرده. اگر دستی عوضشان کنی
تونل «Custom» علامت می‌خورد تا تغییر پریست بعدی جواب‌هایت را پاک نکند. شامل:
TCP_NODELAY، keepalive، heartbeat، سطح لاگ، لاگ JSON؛ روی سرور channel size؛
روی کلاینت اندازهٔ pool و aggressive pool؛ MSS clamp؛ تنظیمات mux؛ تنظیمات KCP و
FEC؛ و zero-copy (فقط روی tcp ساده).

</div>

---
[← Back to the docs index](README.md)

---

*Last verified against Backpack v2.2.0.*
