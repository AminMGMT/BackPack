# Setting up a kernel tunnel: FOU-GRE, GUE-IPIP, IPIP, SIT, xGRE

Linux's own tunnel devices, set up by Backpack on both ends. The fastest thing
here, and **not encrypted**.

**Reach for it when:** the path itself is trusted or what you carry is already
encrypted, and you want the kernel's speed.

**You need:** Linux, root and `iproute2` on both servers, and a literal IPv4
address for each.

| Method | Choose it when | Needs open |
|---|---|---|
| **fou-gre** | a sensible default: GRE inside UDP crosses NAT and most firewalls | UDP 5555 |
| **gue-ipip** | the same, IP-in-IP inside UDP | UDP 5555 |
| **ipip** | the path passes IP protocol 4 | protocol 4 |
| **sit** | you need IPv6 inside an IPv4 path | protocol 41 |
| **xgre** | you are joining an existing GRE peer | protocol 47 |

---

## Iran

**Setup Iran → Direct → How Should The Packets Travel? → `Kernel Tunnel`**

1. **Method**, from the table.
2. **Tunnel Name**.
3. **Iran** and **Kharej** underlay IPv4 addresses.
4. **Tunnel addresses** inside the link; a free pair is suggested.
5. **UDP Port** for the two UDP methods, **GRE key** for xgre, then **MTU**. A
   second tunnel is offered the next free port; open that one too.
6. **Forwarded Ports** (optional; not with `sit`), and whether to forward UDP too.

It prints the **Setup Link** before creating anything.

## Kharej

```bash
sudo backpack addtunnel '<the setup link>'
```

---

## Keep the port closed to everyone else

There is no authentication on the wire. Restrict the UDP port, or the IP
protocol, to the other server's address:

```bash
ufw allow from <the other server> to any port 5555 proto udp
```

## Checking it

```bash
ping <the other end's tunnel address>
```

More, including what is changed on the host: [Kernel tunnels](../docs/kernel-tunnels.md).

---

<div dir="rtl">

## خلاصهٔ فارسی

تونل‌های خود کرنل لینوکس (`fou-gre`، `gue-ipip`، `ipip`، `sit` و `xgre`):
سریع‌ترین گزینه، ولی **بدون رمزنگاری**. روی ایران
`Setup Iran → Direct → Kernel Tunnel` را بزن، متد و دو آی‌پی را بده و لینک را
روی خارج با `sudo backpack addtunnel '<link>'` اجرا کن.

چون احراز هویتی روی سیم نیست، پورت را در فایروال فقط برای آی‌پی طرف مقابل باز
بگذار.

</div>

---
[← Back to the tutorials](README.md)
