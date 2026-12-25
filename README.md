<p align="center">
  <img src="img/image.png" alt="BackPack" width="100%">
</p>

<h1 align="center">BackPack</h1>

<p align="center">
  <b>High-performance tunneling between Iran and abroad — built in Go.</b>
</p>

<p align="center">
  <a href="https://github.com/AminMGMT/BackPack/releases/latest">
    <img src="https://img.shields.io/github/v/release/AminMGMT/BackPack?logo=github&label=release&color=orange" alt="Latest release">
  </a>
  <a href="go.mod">
    <img src="https://img.shields.io/github/go-mod/go-version/AminMGMT/BackPack?logo=go&label=Go" alt="Go version">
  </a>
  <a href="LICENSE">
    <img src="https://img.shields.io/github/license/AminMGMT/BackPack?color=orange" alt="License">
  </a>
  <a href="https://github.com/AminMGMT/BackPack/stargazers">
    <img src="https://img.shields.io/github/stars/AminMGMT/BackPack?style=flat&logo=github&color=orange" alt="GitHub stars">
  </a>
  <a href="https://github.com/AminMGMT/BackPack/releases">
    <img src="https://img.shields.io/github/downloads/AminMGMT/BackPack/total?logo=github&label=downloads&color=orange" alt="Downloads">
  </a>
</p>

<p align="center">
  <a href="https://www.star-history.com/aminmgmt/backpack">
    <img src="https://api.star-history.com/badge?repo=AminMGMT/BackPack&type=trending&theme=dark" alt="GitHub Trending Repository of the Day">
  </a>
</p>

<p align="center">
  <a href="tutorial/README.md">Tutorials</a> ·
  <a href="docs/README.md">Documentation</a> ·
  <a href="README_FA.md">فارسی</a> ·
  <a href="README_RU.md">Русский</a> ·
  <a href="https://t.me/BlackProtocols">Telegram</a> ·
  <a href="https://t.me/BlackProtocolsGroup">Community</a>
</p>

---

# What's inside

One binary, a terminal menu **and** a web panel. It tunnels in two directions:
**reverse** (the kharej dials Iran) and **direct** (Iran dials the kharej and
builds a private IP tunnel).

## Transports

| Family | Transports | Guide |
|---|---|---|
| TCP | TCP · TCP Mux · TCP + Stealth · TCP + PCK | [TCP](tutorial/tcp.md) · [Mux](tutorial/tcp-mux.md) · [Stealth](tutorial/tcp-stealth.md) · [PCK](tutorial/tcp-pck.md) |
| UDP | UDP · UDP + KCP + FEC · UDP + QUIC | [UDP](tutorial/udp.md) · [KCP](tutorial/udp-kcp-fec.md) · [QUIC](tutorial/udp-quic.md) |
| WebSocket | WS · WS Mux · WSS · WSS Mux | [WS](tutorial/websocket.md) · [WSS](tutorial/websocket-tls.md) |
| HTTPS | Native · XHTTP · Vision | [HTTPS](tutorial/https.md) · [Vision](docs/vision-setup.md) |
| ICMP | xDiRvs | [xDi](tutorial/xdi-icmp.md) |
| Experimental | Sudoku · Ledger · Tide · Chameleon | [Experimental](tutorial/experimental.md) |
| Direct | xDi · PCK · IP Spoofing · SNI Spoofing · GRE | [Direct tunnel](docs/l3-direct-tunnel.md) · [Direct PCK](tutorial/direct-pck.md) · [Spoofing](tutorial/ip-spoofing.md) |
| Direct, over HTTP/3 | MASQUE | [MASQUE](tutorial/masque.md) |
| Direct, native | AmneziaWG | [AmneziaWG](tutorial/amneziawg.md) |
| Direct, kernel | FOU-GRE · GUE-IPIP · IPIP · SIT · xGRE (not encrypted) | [Kernel tunnels](tutorial/kernel-tunnels.md) |

IP Spoofing and SNI Spoofing are set up from the menu only. On top, the TCP and
WebSocket transports take [encryption](docs/encryption.md) (Stealth, Stealth+;
Scrap on TCP), and TCP and TCP Mux take [Stripe](docs/speed.md).

## Features

| | |
|---|---|
| **[Web panel](docs/web-panel.md)** | live tunnel cards, add and edit, a terminal, on desktop and phone |
| **[Connection Test](docs/connection-test.md)** | tries every transport between your two servers and ranks them |
| **[Diagnostics](docs/diagnostics.md)** | why a route fails, what happened, and a report to send |
| **[Setup links](docs/setup-links.md)** | set up the other server with one line |
| **[Built-in proxy](docs/built-in-proxy.md)** | SOCKS5 or HTTP at the tunnel's exit, nothing else to install |
| **[Assistant](docs/assistant.md)** | your AI reads the tunnels (MCP, read-only) |
| **[Telegram bot](docs/telegram-bot.md) and [alerts](docs/alerts.md)** | know when something breaks |
| **[Failover](docs/failover-load-balancing.md) and [fallback](docs/transport-fallback.md)** | another address or transport when one is blocked |
| **[Backup](docs/backup-restore.md) and [updates](docs/updates.md)** | verified updates with rollback |
| **[Managed servers](docs/managed-servers.md)** | both ends of a tunnel from one screen |
| **[Command line](docs/command-line.md)** | the same jobs without the menu |

---

# Quick Start

## 1. Install

On both servers:

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/AminMGMT/BackPack/main/install.sh)
```

Then:

```bash
sudo backpack
```

The installer downloads the release for the server architecture, verifies its published checksum, installs it and opens the CLI.

Supported release architectures currently include:

```text
x86_64  → amd64
aarch64 → arm64
```

If the server cannot reach GitHub, BackPack also supports a completely offline installation.

See [Installation](docs/install.md).

---

<p align="center">
  <sub>This project is sponsored by</sub><br>
  <a href="https://cloudsnap.cloud/"><img src="img/banner.gif" alt="Cloud Snap" width="100%"></a>
</p>

## 2. Configure the Iran server

```bash
sudo backpack
```

Then:

```text
1. Setup Iran
→ Reverse
→ Transport
→ Iran IP Or Domain (the detected one is the default)
→ Tunnel Port
→ Forwarded Ports
→ Tunnel Name
→ Security Token (generated — press Enter)
→ Carry UDP As Well As TCP
→ the transport's own questions (certificate for WSS, flags for PCK, …)
→ How Should The Tunnel Be Tuned?
```

The summary before **Create This Tunnel** shows a one-line **Setup Link** (`backpack://…`). Copy it.

For a first deployment, **TCP** is the simplest starting point.

---

## 3. Configure the kharej server

```bash
sudo backpack
```

Then:

```text
2. Setup Kharej
→ Reverse
→ Same transport
→ Setup Link → paste the link → Tunnel Name → Create This Tunnel
```

**Manual** is there too: Iran IP, the same tunnel port, a name, the same token, the same preset.

Or skip the menu, in one line:

```bash
sudo backpack addtunnel '<setup link>'
```

---

## 4. Check the tunnel

Use:

```text
Manage → Status
```

Then:

```text
Manage → Health Check
```

If you are unsure which transport to use:

```text
Manage → Link Test
```

Link Test measures the route over TCP, including latency, jitter and packet loss, and recommends a suitable transport.

See [Choosing a transport](docs/choosing-a-transport.md), or run the [Connection Test](docs/connection-test.md) to try them all for real.

---

## 5. Open the web panel

On the Iran server:

```text
sudo backpack → 5. Web Panel
```

See [Web Panel](docs/web-panel.md).

---

# Documentation

BackPack intentionally separates **setup tutorials** from **technical reference**.

## Tutorials

The `tutorial/` directory explains how to actually build a tunnel, step by step, following the CLI wizard.

### Start here

* [Before you start](tutorial/before-you-start.md)

### Reverse transports

* [TCP](tutorial/tcp.md)
* [TCP Mux](tutorial/tcp-mux.md)
* [TCP + Stealth](tutorial/tcp-stealth.md)
* [TCP + PCK](tutorial/tcp-pck.md)
* [UDP](tutorial/udp.md)
* [UDP + KCP + FEC](tutorial/udp-kcp-fec.md)
* [UDP + QUIC](tutorial/udp-quic.md)
* [WS / WS Mux](tutorial/websocket.md)
* [WSS / WSS Mux](tutorial/websocket-tls.md)
* [xDi / ICMP](tutorial/xdi-icmp.md)
* [HTTPS: Native, XHTTP, Vision](tutorial/https.md)
* [Experimental: Sudoku, Ledger, Tide, Chameleon](tutorial/experimental.md)

### Direct tunnels

* [Direct PCK](tutorial/direct-pck.md)
* [MASQUE](tutorial/masque.md)
* [AmneziaWG](tutorial/amneziawg.md)
* [Kernel tunnels](tutorial/kernel-tunnels.md)

### Special deployments

* [Forwarded UDP](tutorial/udp-forwarding.md)
* [Behind X-UI / 3x-ui / Marzban](tutorial/behind-a-panel.md)
* [Direct tunnel (stream engine) — removed in v2.0.0](tutorial/direct-tunnel.md)
* [IP Spoofing](tutorial/ip-spoofing.md)

---

## Documentation reference

### Architecture & internals

* [Architecture](docs/architecture.md)
* [Design decisions](docs/design-decisions.md)
* [Performance notes](docs/performance-notes.md)
* [Configuration reference](docs/config-reference.md)

### Transports & networking

* [Transports](docs/transports.md)
* [Choosing a transport](docs/choosing-a-transport.md)
* [Transport fallback](docs/transport-fallback.md)
* [Direct layer-3 tunnel](docs/l3-direct-tunnel.md)
* [Direct stream tunnel — removed in v2.0.0](docs/direct-tunnel.md)
* [TCP + PCK](docs/tcp-pck.md)
* [Direct PCK](docs/direct-pck.md)
* [MASQUE carrier](docs/masque-carrier.md)
* [Kernel tunnels](docs/kernel-tunnels.md)
* [AmneziaWG](docs/amneziawg.md)
* [Encryption](docs/encryption.md)
* [Speed: Stripe](docs/speed.md)
* [Vision setup](docs/vision-setup.md)
* [Checking a heavily filtered path](docs/filtered-paths.md)
* [IP Spoofing](docs/ip-spoofing.md)
* [Port mappings](docs/port-mappings.md)
* [Forwarded UDP](docs/forwarded-udp.md)
* [TCP MSS clamp](docs/mss-clamp.md)
* [Filtered / dirty IP](docs/filtered-or-dirty-ip.md)
* [WSS camouflage](docs/camouflage.md)

### Operations

* [Installation](docs/install.md)
* [CLI menu](docs/cli-menu.md)
* [Command line](docs/command-line.md)
* [Setup links](docs/setup-links.md)
* [Connection Test](docs/connection-test.md)
* [Diagnostics](docs/diagnostics.md)
* [Built-in proxy](docs/built-in-proxy.md)
* [Assistant (MCP)](docs/assistant.md)
* [Server layout](docs/server-layout.md)
* [Web Panel](docs/web-panel.md)
* [Web Panel screens](docs/web-panel-screens.md)
* [Managed servers](docs/managed-servers.md)
* [Health Check](docs/health-check.md)
* [Tunnel Metrics](docs/tunnel-metrics.md)
* [Monitor service](docs/monitor-service.md)
* [Troubleshooting](docs/troubleshooting.md)

### Reliability & maintenance

* [Failover & load balancing](docs/failover-load-balancing.md)
* [Transport fallback](docs/transport-fallback.md)
* [Backup & Restore](docs/backup-restore.md)
* [Updates & rollback](docs/updates.md)
* [Performance presets](docs/performance-presets.md)
* [Per-tunnel limits](docs/limits.md)
* [Real client IP](docs/real-client-ip.md)

### Management & security

* [Access control](docs/access-control.md)
* [Telegram bot](docs/telegram-bot.md)
* [Alerts](docs/alerts.md)
* [Log schema](docs/log-schema.md)

### Development

* [Contributing](CONTRIBUTING.md)
* [Releasing](docs/releasing.md)

> Every documentation page includes a Persian summary where applicable.

---

# License

Copyright © 2026 Amin Mohammadi (AminMGMT).

BackPack is released under the **GNU Affero General Public License v3.0 (AGPL-3.0)**.

See:

* [LICENSE](LICENSE)
* [NOTICE](NOTICE)
* [TRADEMARK.md](TRADEMARK.md)

You may use, study, modify, redistribute and build a business on BackPack under the terms of the license.

Additional attribution and trademark conditions apply.

### Attribution

Modified versions must keep this line, unaltered, in their README (and in NOTICE):

```text
Based on BackPack by Amin Mohammadi (AminMGMT)
https://github.com/AminMGMT/BackPack
```

### Name & logo

**BackPack**, its name and logo are not licensed as part of the source code.

Forks should use their own name and branding.

It is permitted to truthfully state that a project is based on or compatible with BackPack.

See [TRADEMARK.md](TRADEMARK.md) for the complete terms.

---

## Star History

<a href="https://www.star-history.com/?repos=aminmgmt%2Fbackpack&type=date&legend=top-left">
 <picture>
   <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/chart?repos=aminmgmt/backpack&type=date&theme=dark&legend=top-left" />
   <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/chart?repos=aminmgmt/backpack&type=date&legend=top-left" />
   <img alt="Star History Chart" src="https://api.star-history.com/chart?repos=aminmgmt/backpack&type=date&legend=top-left" />
 </picture>
</a>
