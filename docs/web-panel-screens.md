# The web panel, screen by screen

[Web panel](web-panel.md) explains what the panel is and how to turn it on.
This page is the map: every screen it has, how you get there, what it shows, and
which CLI menu entry does the same job. It exists because the panel is the part
of Backpack hardest to describe in prose — there is no command to quote and no
file to show.

<p align="center"><img src="../img/panel-map.svg" alt="The panel's navigation: three sections in a dock — Overview, Servers, Tunnels — with dialogs opening over whichever section you were on." width="100%"></p>

## How the panel is shaped

Three things, and it helps to know which is which before reading the list:

**The dock** sits under the header on every page, in three groups and then
Manage: **Overview**; **Tunnels**, **Connection test**, **Analysis**;
**Terminal**, **Assistant**; **Manage**. Only these are pages (Servers is out of
the dock for now, and its address still works). Each renders into the same slot,
and switching between them is the only navigation that replaces what you are
looking at.

**The strip** belongs to no screen. It is this machine right now: processor,
memory, disk, swap and what is moving this second — in full on the Overview, one
line on every other page. It keeps updating while a dialog is open.

**Dialogs** — everything else. A dialog opens *over* the section you were on
and closing it puts you back exactly there, so opening Health check from the
Overview does not land you on the Tunnels when you close it.

Every screen has its own URL, and the URL is a hash: `#/t/fr-relay/metrics`.
That is deliberate — the panel is served by a Go mux that knows nothing about
client-side paths, and a hash reloads correctly everywhere. Any screen below can
be bookmarked or linked to.

Addresses in this page are relative to the panel's secret base path, which is
random per installation: the real URL of the Overview is
`https://your-server:7777/<base>/#/`.

## The sections

### Overview — `#/`

The whole installation on one screen, and the screen the panel opens on.

It repeats nothing from the strip. The strip is now; this is everything that is
not a live meter — what has been carried since the server was set up, which
tunnels carried it, and whatever is currently wrong. Trouble is shown first on
purpose: a page that opens with healthy numbers and hides the one failure among
them is a page that gets glanced at and trusted.

Beside the traffic card sits a square **Sponsored** box: an image (GIF, PNG,
JPEG or WebP) and a link, published in this repository's `img` folder (`ad.json`
and the image it names) so it changes with a commit, not a release. To change
it, edit `img/ad.json` (`image`, `link`, `title`) or replace the image file;
panels pick it up within 30 minutes. The panel fetches it in the background — direct,
then through the tunnel relay, like an update — every 30 minutes at most, caches
it under `/etc/backpack/showcase/`, and serves it from its own origin; the
browser never contacts the publishing server. With nothing cached the box is
left out and the page looks as it did before.

*CLI: the opening screen, plus Manage → Status.*

### Servers — `#/servers`

Out of the dock for now; the address still opens it. The managed fleet: other machines this panel can build and run tunnels on.

Adding one is a form. The panel logs into the server over SSH — which is
already running and already how that machine is administered — so there is no
command to carry to the other end and nothing to wait for. See
[managed servers](managed-servers.md).

*CLI: nothing. There is no Backpack state on a managed server to configure.*

### AmneziaWG / kernel… — the Tunnels screen

The **AmneziaWG / kernel…** button next to *Add tunnel* makes the Iran end of an AmneziaWG
tunnel or of a kernel one (fou-gre, gue-ipip, ipip, sit, xgre) in two boxes: which kind,
then that kind's own fields, filled with a free subnet, a free name and this server's public
IP. AmneziaWG has no kharej address to give (the kharej dials in); a kernel tunnel needs the
kharej's IPv4; the kinds that carry IPv6 inside have no forwarded ports. The tunnel is
written and started by the same routine the menu uses, then the panel opens its Share
screen, where the setup link for the kharej is. Kernel tunnels are not encrypted, and the
box says so. The kharej end is that link, applied on the other server.
CLI: Setup Iran → Direct → AmneziaWG or a kernel method.
### Review before saving — the Edit screen

*Save* on a tunnel's Edit screen first asks the server what the edit would change, writing
nothing, and shows it: each setting with what it was and what it becomes, credentials
hidden, as the menu's *Review Changes* does. *Save and restart* applies it; an edit that
changes nothing says so instead of restarting the tunnel. Reverse, direct, AmneziaWG and
kernel tunnels all go through it.
### Server tuning — the Manage screen

A card on *Manage* with the menu's *Optimize* screen: **Apply optimizations** (BBR and fq,
socket-buffer ceilings, file limits, your tunnels' ports kept out of the source-port pool)
and **Turn on high concurrency** / **Restore the original range** (the opt-in profile that
widens the source ports to `10240 65535`; no tunnel restarts). Each asks first, then shows
what it did. The buttons are disabled, with the reason, when the panel is not running as root
or the host is not Linux. Admin only.

### Path analysis — `#/analysis`

The step beyond the Connection Test: why a route fails, not only whether it does.
Pick the far end of one of the server's tunnels, or type an address and port, and
the panel measures the way there from this server alone — an echo series (loss,
round trip, jitter), fifteen TCP connections to the tunnel port with each outcome
named (opened, refused, silent), a few other ports on the same address, the packet
size the path carries (Linux), and whether this server's DNS agrees with a public
resolver. The measurements are read together into findings (a blackholed address, a
single silent port, refusals that look like injected resets, intermittent drops, a
narrow path, rewritten DNS), each with what to do. Every verdict is worded as what the
evidence resembles: a filter cannot be seen from outside, only its effects. The
report can be copied as text, with the host part of every address hidden by
default. One analysis runs at a time; admin only to start one. The page is laid out
like the Connection Test: the far end or the verdict on the left, one row for each
measurement on the right, its evidence folded under it.

### Assistant — `#/assistant`

How to let an AI assistant read both ends of the tunnels. `backpack --mcp` answers an
assistant over standard input and output — the Model Context Protocol — and the assistant
starts it itself, over ssh for a server that is not the machine it runs on, so nothing new
is exposed: no port, no token. The page is laid out like Path analysis: on the left the
app (Claude Code, Claude Desktop, ChatGPT/Codex, Gemini CLI, Cursor, VS Code, any other
MCP app, or a web chat), the two addresses and the SSH port; on the right the steps — an
SSH key, the command or file in that app's own spelling, and questions to ask. A web chat
cannot start a local server, so for it the page builds the report to paste. Every tool
only reads: the report, the Diagnosis findings, one path analysis of a tunnel's far end,
and a tunnel's journal. By default tunnel names are shown as tunnel-1, tunnel-2… and the
host part of every address is hidden; `--mcp-unmasked` turns that off, and the page says
where that goes.

### Connection test — `#/conntest`

The Iran side of the menu's Connection Test. Public IPv4 and IPv6 addresses on
active interfaces are detected locally. Choose IPv4, IPv6, or both sequentially;
when several addresses exist, select one per family or enter an address/hostname
manually (including private or NAT addresses). Detection is not a reachability
claim: Kharej checks the selected coordinators. Hostnames are resolved once to
the selected family, so an IPv6 test cannot fall back to IPv4.

Copy one `sudo backpack link apply 'backpack://t.…'` command to Kharej. A test of
both families uses a versioned link and requires an updated Backpack on both
servers; existing single-path links remain supported. Each family is measured
separately, including download/upload, stability, RTT and path MTU. Paths run in
sequence so their bandwidth tests do not interfere. An unreachable coordinator
is reported as an unavailable path, without a protocol verdict, and the other
family continues. All paths can be stopped together.

**Earlier tests** sits under the test: every finished test is saved (the menu and the
panel keep the same store), and the table compares each transport across all of them —
how many saved runs held, loss, RTT, and the median speed of the healthy ones. It is the
menu's *Test history → Compare* and `backpack test compare`. Steady is a count of
samples, not an uptime percentage; a test stopped early and a skipped row are left out,
and a gaming test is compared only with other gaming tests.

Use the path buttons to inspect separate results and compare recommendations.
The overall recommendation identifies both the winning address and transport.
Failed and skipped rows remain visible, including the reason for each skip.
Native socket transports can test IPv6. Raw IPv4 carriers (PCK, every Direct
carrier — PCK, xDi and SNI — and IP spoofing) are explicitly skipped for IPv6. IPv6 PMTU
uses a 1280-byte minimum, its own fragmentation option and a 40-byte IP header;
a suggested TCP MSS subtracts 60 bytes. Missing managed helpers are skipped as
before. All temporary test engines and files are removed when the test ends.

The form's **What to measure** switch is *Full test* or *Gaming*. Gaming
echoes ten times a second for thirty seconds per transport and runs no speed
test; each row shows its round trip, jitter, worst echo and loss in place of
speeds, and the recommendation is the lowest latency, not the fastest.

The form's **Transports** switch is *All of them* or *Only some*: the second
shows one tick box per transport (served by the panel, so a transport added to
the test appears in it), and only the ticked ones are tested. Nothing ticked
tests them all.

*CLI: 4 Connection Test → Iran.*

### Terminal — `#/terminal`

A root shell on this server. It opens only from its button, only for a signed-in
browser (never an API token), and each one opened is written to the audit record
and the alert feed. The shell stays open while you move between sections.

*CLI: none — it is SSH, in the page.*

### Manage — `#/manage`

Auto Refresh (a 24-hour dial counting down to the next restart on the server's
clock), the Built-in Proxy (on this server, or wired to a reverse tunnel with the
kharej's `backpack proxy enable` line; a test that speaks its handshake) and
Server tuning and File Locations (a search bar that opens), on one page. Across
the top are the pages that open over it — Settings, Maintenance, Health check,
Alerts, Support — and the tools follow under *Tunnels*, *Watch* and *This
server*.

Below them, two cards for when something is wrong. **Diagnosis** lists what the
server recorded — a tunnel down or restarted, a stretch of heavy resending, a change
to the firewall — newest first, each with the evidence and the cause that could be
worked out (or the statement that none could); it copies as text and can be cleared.
**Report** builds one text of the tunnels' state, those findings and the last path
analysis, with names and the host part of addresses hidden by default, to copy or
save. Nothing is sent from the panel.

*CLI: 3 Manage → Auto Refresh, Built-in Proxy, File Locations.*

### Tunnels — `#/tunnels`

The fleet of tunnels, one card to a row. A card shows both ends and what is
switched on; ping, jitter, probe loss and resends with a chart of download and
upload; and the last 24 hours — a mark for each half hour, the uptime of the day
and the week, the drops, the newest finding from Diagnosis, today's traffic, the
connection pool, the limits and the tunnel process's memory and open files.
Every card is the same size; something wrong with a tunnel is said where its
newest finding stands. The
day comes from the history the monitor service writes every five minutes, so a
new tunnel shows none until the first of those. This is where start, stop,
restart and delete live, and where every per-tunnel screen below is opened from.

*CLI: Manage → Manage Tunnels.*

## Per-tunnel screens

Each takes the tunnel's name in the URL and opens over whichever section you
were on. `fr-relay` below is an example name.

| Screen | Address | What it is | CLI |
| --- | --- | --- | --- |
| Live log | `#/t/fr-relay/logs` | The tunnel's journald output as it happens, coloured by level. The level is read from the line, because journald hands the panel free text. | Manage → Manage Tunnels → Live Log |
| Metrics | `#/t/fr-relay/metrics` | Everything known about one tunnel: traffic, the peer, limits, the bot relay, the certificate, failover, the connection pool, and on a KCP link what the error correction is repairing. Sections with nothing behind them are removed rather than shown empty. | Manage → Tunnel Metrics |
| History | `#/t/fr-relay/history` | The long view: speed over the last day, per-day totals for the week, both uptime figures, and the configuration changes inside the window. | Manage → Tunnel Metrics |
| Link test | `#/t/fr-relay/link` | Twelve TCP connects to the tunnel port, then the transport the measurement argues for. Same branch logic as the CLI's recommendation, in the same order. | Manage → Link Test |
| Setup link | `#/t/fr-relay/share` | The link that builds the tunnel's other end, with the one line for a kharej (`sudo backpack link apply '…'`) and the install-and-set-up line for one without Backpack. Add tunnel shows the same block when it builds only this end. | Manage → Manage Tunnels → Setup Link |
| Traffic limit | `#/t/fr-relay/quota` | How much the tunnel may carry, in and out together, before it goes offline: used, limit and what is left, presets from 50 GB to 10 TB or any amount, and quick adds. Opened from the pencil in the card's bottom band, on the Iran end only. The count survives restarts and updates; the engine takes the tunnel offline the moment it reaches the limit and brings it back when the limit is raised. Reset usage (either end) restarts the tunnel and starts the count from zero, keeping the limit; `backpack tunnel reset-usage <name>` or `--all` does the same from a terminal. | — (panel only) |
| Add port | the **⋯** menu on a server-end tunnel's card | A box with one field: type `8443` (the same port on the other end) or `8443=127.0.0.1:80`, and it is added to the tunnel's forwarded ports without retyping the list; several can be typed at once. A port already forwarded is refused in the box. It is the tunnel's own edit underneath, so the tunnel restarts once. Not on direct tunnels, whose ports are on their Edit form. | Manage → Manage Tunnels → Edit |
| Ping all | the **Ping all** button above the tunnel cards | Measures the path to every tunnel's far end in the background and lists one line a tunnel: latency and loss, no reply, or not connected (a server with no peer). *Ping again* measures afresh. The menu's *Manage → Ping All* and the Telegram bot's *Ping all* are the same list. | Manage → Ping All |
| Change Iran address | the **⋯** menu on a kharej (client) reverse tunnel's card | A box with one field: the new IP or hostname of the Iran server. The tunnel keeps its port, so a port typed with it is refused with the reason; the address it already uses is refused too. It is the tunnel's own edit underneath, so the tunnel restarts once. The Iran end must already be listening on the new address. | Manage → Manage Tunnels → Edit |
| Add backup Iran address | the **⋯** menu on the same card | A box with one field: another Iran address, tried in turn when the main one stops answering. A bare address uses the tunnel's port; `203.0.113.9:5555` names another. One the tunnel already has is refused. The rest of the connection block (proxy, pinned interface, load balancing) is written back as it was. | Manage → Manage Tunnels → Backup server addresses |
| Strict peer auth | the **⋯** menu on a card whose transport has the proof handshake (tcp, tcpmux, ws, wss, wsmux, wssmux, udp), either end | Turns `peer_auth = "required"` on or off after saying what it does: with it on this end refuses a peer that does not prove itself, so the other end must be v2.0.0 or later. The tunnel restarts once. A setup link from v2.0.0 already turns it on for both ends; the Add form's *Connection* drawer has the same switch. | Manage → Manage Tunnels → Edit → Strict Peer Authentication |
| Edit | `#/t/fr-relay/edit` | Every setting the tunnel has. The values come from the same call the CLI's edit screen makes, so a tunnel edited here is byte for byte a tunnel edited in the terminal. | Manage → Manage Tunnels → Edit |
| Undo | `#/t/fr-relay/undo` | The configuration history for this tunnel, and a restore back to any earlier version of it. | Manage → Manage Tunnels → Config history |

## Installation screens

These belong to the machine rather than to one tunnel.

| Screen | Address | What it is | CLI |
| --- | --- | --- | --- |
| Add tunnel | `#/add` | Five steps: this server as the Iran end with reverse or direct under it, the tunnel (forwarded ports with a Random), performance (preset cards and what the chosen one sets — on PCK, the engine's sessions, mode, windows and buffers, with a PCK fine-tune drawer for the six `pck_*` values), optional, done. On PCK the form shows no interface, tunnel addresses, error correction or stealth, fills a free tunnel port, and the Iran side makes the token. Only this server's end is built; the last step hands over its setup link — the kharej's `sudo backpack link apply '…'` line. The families and presets are served rather than written into the page. | 1 Setup Iran, 2 Setup Kharej |
| Settings | `#/settings` | Panel access (port, certificate, password, address path, a new login code, restart), security, the Telegram bot, and the release channel. | 5 Web Panel, 7 Telegram Bot, 8 Update → Release channel |
| Alerts | `#/alerts` | The alert history: what fired, when, and about which tunnel. | The alert history |
| Health check | `#/health` | The machine-level checks — the same list the CLI runs, with the same fixes offered. Reached from the warning bar as well as directly. | Manage → Health Check |
| Maintenance | `#/maintenance` | Update (also from an uploaded archive), restore points with roll back, and backup: download or upload one, the archives kept on this server with Test / Restore / Delete, and the off-site copy command. The fleet key stays in the menu on purpose. | 4 Backup & Restore, 8 Update |
| Support | `#/support` | Static. Addresses copy on click. | — |
| Enjoying Backpack? | `#/star` | Static. | — |

## Keeping this page honest

`internal/webui/panelroutes_test.go` reads the routes out of
`panel/js/main.js` and the addresses out of this file, and fails when they
disagree. A screen added to the panel without a line here, or a line here for a
screen that no longer exists, is a failing test rather than a page that quietly
goes wrong.

Screenshots are deliberately not part of this page. A photograph of a panel goes
stale on the next restyle and nothing detects it, whereas the map above is
checked on every build. [The README](../README.md) carries one picture of the
panel for people deciding whether they want it; this page is for people using
it.

---

<div dir="rtl">

## خلاصهٔ فارسی

[Web panel](web-panel.md) می‌گوید پنل چیست و چطور روشنش کنی؛ این صفحه **نقشه**
است: هر صفحه‌ای که پنل دارد، چطور به آن می‌رسی، چه نشان می‌دهد، و کدام گزینهٔ CLI
همان کار را می‌کند. وجود دارد چون پنل سخت‌ترین بخشِ این محصول برای توصیف با نوشته
است — نه دستوری برای نقل‌کردن دارد و نه فایلی برای نشان‌دادن.

**شکل پنل سه چیز است.** **dock** زیر سرصفحه و در همهٔ صفحه‌هاست، در سه گروه و بعد
Manage: **Overview**؛ **Tunnels**، **Connection test**، **Analysis**؛ **Terminal**،
**Assistant**؛ و **Manage**. فقط همین‌ها صفحه‌اند (Servers فعلاً از dock بیرون
است). **نوار وضعیت سرور** به هیچ صفحه‌ای تعلق ندارد: همین حالای این ماشین —
پردازنده، حافظه، دیسک و آنچه همین ثانیه در حرکت است — روی Overview کامل و در
بقیهٔ صفحه‌ها یک‌خطی، و زیر دیالوگ هم به کارش ادامه می‌دهد. **دیالوگ‌ها** بقیهٔ چیزهایند: روی بخشی که در
آن بودی باز می‌شوند و بستن‌شان دقیقاً به همان‌جا برمی‌گرداند — پس بازکردن Health
check از Overview، موقع بستن تو را روی Tunnels نمی‌اندازد.

هر صفحه نشانی خودش را دارد و نشانی یک hash است: `#/t/fr-relay/metrics`. این عمدی
است — پنل را یک mux در Go سرو می‌کند که چیزی از مسیرهای سمت مرورگر نمی‌داند، و
hash همه‌جا درست reload می‌شود. هر صفحه‌ای در این فهرست را می‌شود bookmark کرد.
نشانی‌ها نسبت به **مسیر مخفی** پنل‌اند که برای هر نصب تصادفی است.

**اسکرین‌شات عمداً اینجا نیست.** عکسِ یک پنل با اولین تغییر ظاهر کهنه می‌شود و هیچ
چیزی این را تشخیص نمی‌دهد؛ این نقشه نمی‌تواند کهنه شود، چون یک تست مسیرها را از
`panel/js/main.js` و نشانی‌ها را از همین صفحه می‌خواند و وقتی با هم نخوانند شکست
می‌خورد.

</div>

---
[← Back to the docs index](README.md)

---

*Last verified against Backpack v2.1.0.*
