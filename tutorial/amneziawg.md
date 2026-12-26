# Setting up an AmneziaWG tunnel

A point-to-point IP tunnel using AmneziaWG's own encrypted protocol, built into
Backpack. **Experimental.** No kernel module and no `awg-quick`.

**Reach for it when:** you want a WireGuard-like private link, UDP passes, and
plain WireGuard is recognised on your path.

**You need:** Linux, root, `/dev/net/tun`, `iproute2`, and UDP between the two
servers. Iran needs a literal public IP.

---

## Iran

**Setup Iran → Direct → How Should The Packets Travel? → `AmneziaWG`**

| Question | Suggested |
|---|---|
| Iran Literal Public IP | this server's |
| Public UDP Port | 25999 |
| Tunnel Name | `awg-iran-<port>` |
| Iran Tunnel Host Prefix | `10.254.248.1/32` |
| Kharej Tunnel Host Prefix | `10.254.248.2/32` |
| Exclusive Interface Name | generated |
| Forwarded Ports | blank for a plain private link |

A second AmneziaWG tunnel on the same server is offered the next free port and
addresses. The kharej cannot hold two tunnels with the same addresses: if it
already has one from another Iran server, type different ones.

The keys and header ranges are generated. Iran prints a **Setup Link** carrying
the kharej's own identity, never Iran's private key.

Treat that link as a password: it holds the kharej's private key.

Firewall on Iran: the UDP port.

## Kharej

```bash
sudo backpack addtunnel '<the setup link>'
```

or **Setup Kharej → Direct → AmneziaWG**, and paste it.

---

## Checking it

```bash
ping -c 10 10.254.248.1     # from the kharej
```

The tunnel comes up on the first handshake, so send traffic before judging it.
Running it by hand without a service, and what it changes on the host:
[AmneziaWG](../docs/amneziawg.md).

---

<div dir="rtl">

## خلاصهٔ فارسی

تونل خصوصی لایه ۳ با پروتکل رمزشدهٔ خود **AmneziaWG** (آزمایشی). روی ایران
`Setup Iran → Direct → AmneziaWG` را بزن؛ همه‌ی مقدارها پیشنهاد می‌شوند و
کلیدها خودکار ساخته می‌شوند. لینک را روی خارج با
`sudo backpack addtunnel '<link>'` اجرا کن.

لینک را مثل رمز عبور نگه دار، چون کلید خصوصی سمت خارج داخلش است.

</div>

---
[← Back to the tutorials](README.md)
