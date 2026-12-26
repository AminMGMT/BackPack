# The built-in proxy

A SOCKS5 or HTTP proxy inside Backpack, so the tunnel's exit **is** the proxy:
no Xray, no panel, nothing else to keep running.

The proxy runs on the **kharej** (the exit side) and listens on `127.0.0.1`
only. A tunnel then forwards one of Iran's ports to it, and users point their
app at that port on Iran.

| Type | Use it for |
|---|---|
| **SOCKS5** | most apps; carries UDP too |
| **HTTP** | programs that only take an HTTP proxy |

## Setting it up

**From the web panel on Iran:** **Manage → Built-in Proxy → Through a tunnel**.
Choose the tunnel, the port people connect to, the proxy port and a username and
password, then **Wire it up**. The panel does Iran's half and gives you the one
line to run on the kharej.

**By hand:**

1. On the kharej, menu **Manage → Built-in Proxy**, or:

   ```bash
   sudo backpack proxy enable socks5 1085 --user alice --pass 'a-long-password'
   ```

2. On Iran, add the forwarded port `8443=127.0.0.1:1085` to the tunnel.

```bash
backpack proxy status
sudo backpack proxy disable
```

## Use a password

The tunnel makes the proxy reachable on a **public** port of the Iran server,
and the tunnel token authenticates the two servers, not the people using that
port. Without a username and password it is an open proxy for anyone who finds
it.

The proxy always refuses to reach the server it runs on (loopback, link-local
and cloud metadata addresses, after resolving names). Private addresses behind
the kharej stay reachable.

## خلاصهٔ فارسی

<div dir="rtl">

یک پروکسی **SOCKS5** یا **HTTP** داخل خود بک‌پک؛ خروجی تونل خودش پروکسی است و
نصب Xray یا پنل لازم نیست. پروکسی روی **خارج** اجرا می‌شود و تونل یک پورت ایران
را به آن می‌رساند.

ساده‌ترین راه: در پنل ایران `Manage → Built-in Proxy → Through a tunnel` و بعد
اجرای خطی که می‌دهد روی خارج. حتماً **یوزر و پسورد** بگذار، چون پورت روی ایران
عمومی است.

</div>

---
[← Back to the docs index](README.md)

---

*Last verified against Backpack v2.2.0.*
