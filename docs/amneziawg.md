# Experimental AmneziaWG

`backpack awg` is an opt-in **independent point-to-point L3 engine**, pinned to
[amneziawg-go v3.1.20261221](https://github.com/amnezia-vpn/amneziawg-go/tree/v3.1.20261221).
It carries IP using AmneziaWG's own authenticated protocol, rather than wrapping
the existing GRE/Noise tunnel in another encrypted tunnel. No helper download,
kernel module or `awg-quick` installation is needed.

Run on Linux with `/dev/net/tun`, `CAP_NET_ADMIN` (normally root), and `iproute2`.
UDP must pass between the hosts. Obfuscation cannot make a blocked IP or a
blocked UDP path reachable. The settings are a conservative bounded prototype,
not a claim that any particular ISP will carry the traffic.

## Create a pair

On the listening server, choose an unused UDP port and unused tunnel addresses:

```sh
umask 077
backpack awg init --endpoint 203.0.113.10:25999 --dir /root/awg-pair \
  --address 10.254.248.1/32 --peer-address 10.254.248.2/32
backpack awg check --config /root/awg-pair/server.json
backpack awg run --config /root/awg-pair/server.json
```

Replace the documentation IP with the listener's real address. `init` refuses
an existing directory. It generates two independent private identities, paired
public keys, a shared preshared key, a shared header-protection key and disjoint
randomized header ranges. **Copy only `client.json`** to the connecting host
over a trusted channel; `server.json` stays on the listener. Protect both files
with mode `0600`. Do not publish either file or paste it into an issue.

On the connecting host:

```sh
chmod 600 /root/client.json
backpack awg check --config /root/client.json
backpack awg run --config /root/client.json
```

Run the two processes in separate terminals, then verify the tunnel:

```sh
ping -c 10 10.254.248.1
```

The generated name is `bpawg0` on each machine. Change `interface` to another
`bpawg`-prefixed name for multiple pairs. An existing interface is refused
atomically: the command never attaches to or deletes another process's TUN.
Stopping with SIGTERM/Ctrl+C closes the device and removes its interface and
interface-bound routes. A failed startup also closes the new interface.

IPv6 tunnel addresses must be `/128`; both sides must use the same inner family.
The outer endpoint may be IPv4 or bracketed IPv6, for example `[2001:db8::10]:25999`.
The endpoint is a literal IP, not a DNS name, and must differ from the inner
addresses. The initial MTU is 1280, with validated padding bounded to fit a
1500-byte outer path. Paths with a smaller MTU require separate evaluation.

## What the prototype configures

Only its new TUN, its local address, one **peer host route**, and its own UDP
sockets. `AllowedIPs` contains exactly that peer host prefix. It never replaces
an existing route or changes default routing, NAT, IP forwarding, DNS, firewall
rules, global kernel tuning or existing BackPack tunnels. No UAPI control socket
is exposed, and private key material is never printed.

The command stays in the foreground. Interface readiness is not a handshake or
availability verdict: test actual payload transfer in both directions. Normal
WireGuard rekey behavior applies; after a peer loses its session state, recovery
may wait for the next handshake. Existing application connections may time out.

The standalone JSON command does not install services. A tunnel run as a
service uses an `[awg]` table in a tunnel config file instead, which the engine
starts with `backpack -c file.toml`, with port forwarding and metrics. That file
holds private keys, so it must be a regular file with mode `0600`. The menus,
setup links know it: under Setup Iran / Setup Kharej choose Direct, then AmneziaWG, and
Iran prints a setup link that carries the peer's own identity (never the
listener's private key) for `sudo backpack link apply '<link>'` on the kharej.
The panel shows and edits it (forwarded ports, TCP/UDP, limits); creating one
is done from the menu or a setup link. General routed subnets
and endpoint failover remain outside this bounded peer-only engine.
Use `awg check` before `awg run`; it validates configuration without creating an
interface, opening network sockets or modifying routes. `init` and `check` also
work on platforms where running the engine is unsupported.

## Connection Test

With direct tests on, the Connection Test adds an AmneziaWG row and one row per
kernel method (`kernel-fou-gre`, `kernel-gue-ipip`, `kernel-ipip`,
`kernel-sit`). Both servers need root; each row carries traffic through the
tunnel interface and is judged like any direct row. These rows are
measurements only: the recommendation and Setup From Test do not choose them.

## Verification

The test suite checks paired identities, invalid settings, file permissions,
encrypted IPv4/IPv6 packets over real loopback UDP, rejected source addresses and
rejected preshared keys. CI additionally uses real Linux TUN devices in isolated
network/mount namespaces, byte-identical transfers in both directions, duplicate
interface refusal, peer restart, a lossy path and cleanup after shutdown. These
tests establish implementation behavior, not resistance to every censor.

## خلاصهٔ فارسی

<div dir="rtl">

دستور `backpack awg` یک موتور اختیاری و مستقل لایه ۳ بین دو سرور است که IP را با پروتکل احراز هویت‌شدهٔ خود AmneziaWG حمل می‌کند. به دانلود ابزار جانبی یا ماژول کرنل نیاز نیست.

روی لینوکس با `/dev/net/tun`، دسترسی `CAP_NET_ADMIN` (معمولاً root) و `iproute2` کار می‌کند و UDP باید بین دو سرور عبور کند. مبهم‌سازی آی‌پی یا مسیر UDP مسدودشده را باز نمی‌کند و تضمینی نیست که هر اپراتوری این ترافیک را عبور دهد.

</div>

---
[← Back to the docs index](README.md)

---

*Last verified against Backpack v2.2.0.*
