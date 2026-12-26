# Kernel tunnels

`[kernel]` runs one of five **standard Linux IP tunnels**. They are the
kernel's own tunnel devices, created with `ip` (iproute2), so the far end can be
any standard endpoint, not only Backpack. They are **not encrypted**: use them
where you want the kernel's fast path and the path itself is trusted, or carry
something encrypted inside.

| Method | Carries | Wire | Port |
|---|---|---|---|
| `fou-gre` | IPv4 | GRE inside UDP (FOU), keyed | UDP, default 5555 |
| `xgre` | IPv4 | plain GRE, keyed with the full 32-bit key, fixed TTL 255, inner TOS, no path-MTU discovery | none |
| `gue-ipip` | IPv4 | IP-in-IP inside UDP (GUE) | UDP, default 5555 |
| `ipip` | IPv4 | plain IP-in-IP (protocol 4) | none |
| `sit` | IPv6 | IPv6-in-IPv4 (protocol 41) | none |

The two UDP methods cross NAT and firewalls that drop raw GRE or IP-in-IP.
`ipip` and `sit` need the IP protocol itself to pass between the two hosts.
The underlay (`local_addr`, `remote_addr`) is IPv4. There is no key exchange
and no authentication on the wire, so anyone who can reach the port can send
into the tunnel: filter it to the peer's address.

## Panel

The panel lists a kernel tunnel, shows its settings and edits forwarded ports,
TCP/UDP, limits and MTU. Creating one is done from the menu or a setup link;
the method and addresses are never edited on one end alone.

`xgre` is for joining an existing GRE peer. Its `id` is the whole 32-bit GRE key,
so copy the other end's key into it; the MTU defaults to 1472; and
`gre_ignore_df` sets whether the local end ignores the inner DF bit. It
defaults to true on Iran and false on Kharej, and a setup link makes each end
compute its own default. It sets `rp_filter=2` and `forwarding=1` on its own
interface only, and does not touch the host's global forwarding or firewall.

## Setup

The menu does it too: Setup Iran → Direct → Kernel Tunnel asks for the method
and the addresses and prints a setup link; on the kharej, Setup Kharej → Direct
→ Kernel Tunnel, or one line, `sudo backpack addtunnel '<link>'`, builds the
other end. In the web panel it is Add a tunnel → Direct, with the kernel methods
and AmneziaWG in the same list as the other carriers.

Both ends need Linux, root (`CAP_NET_ADMIN`) and `iproute2`. `fou-gre` and
`gue-ipip` also need the `fou` module, which Backpack loads if it can.

Iran:

```toml
[kernel]
method     = "fou-gre"
role       = "iran"
local_addr = "203.0.113.10"   # this server
remote_addr = "198.51.100.20" # the other server
local_ip   = "10.9.0.1/30"    # inside the tunnel
peer_ip    = "10.9.0.2"
token      = "at-least-24-random-characters"
ports      = ["443", "8080"]  # optional: forward these to peer_ip
```

Kharej is the mirror image: `role = "kharej"`, the two addresses swapped,
`local_ip = "10.9.0.2/30"`, `peer_ip = "10.9.0.1"`, and the **same token**.
The token is not a password. It derives the interface name and the GRE key, so
both ends agree on them without more settings.

## What it changes on the host

One interface, its address and one host route, plus the FOU port for the UDP
methods. All of it is tagged as this tunnel's and removed, in reverse order,
when the tunnel stops or a step fails. An existing interface with the same name
that is not tagged as ours is never touched; the tunnel refuses to start
instead. A second process cannot take over a running tunnel's interface.

It does not change firewall rules, forwarding sysctls or the default route.

## Port forwarding

`ports`, `accept_udp`, `max_connections` and `bandwidth_mbps` work as in `[l3]`:
the Iran end listens and forwards over the tunnel to `peer_ip`. A `sit` tunnel
carries IPv6 only, so it cannot forward.

Ported in part from [dr-hoseyn/BackPack](https://github.com/dr-hoseyn/BackPack).

## خلاصهٔ فارسی

<div dir="rtl">

بخش `[kernel]` یکی از چهار تونل استاندارد لینوکس را بالا می‌آورد: `fou-gre` و `gue-ipip` (داخل UDP، برای مسیرهایی که GRE یا IP-in-IP خام را می‌اندازند)، `ipip` (IPv4) و `sit` (IPv6 روی IPv4). این‌ها دستگاه‌های خود کرنل‌اند و با `ip` ساخته می‌شوند، پس طرف مقابل می‌تواند هر نقطهٔ استاندارد باشد.

**رمزنگاری ندارند.** توکن (حداقل ۲۴ نویسه) رمز نیست؛ فقط نام اینترفیس و کلید GRE را می‌سازد تا دو سر بدون تنظیم بیشتر هماهنگ شوند. پورت UDP را روی فایروال به آدرس طرف مقابل محدود کنید.

هر دو سرور لینوکس با دسترسی root و `iproute2` لازم دارند. فقط یک اینترفیس، یک آدرس و یک مسیر می‌سازد، و موقع توقف یا خطا همه را برمی‌دارد. اینترفیسی را که برچسب خود این تونل را ندارد دست نمی‌زند. فایروال و sysctl را تغییر نمی‌دهد.

</div>

---
[← Back to the docs index](README.md)

---

*Last verified against Backpack v2.2.0.*
