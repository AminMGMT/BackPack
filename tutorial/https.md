# Setting up an HTTPS tunnel: Native, XHTTP, Vision

A reverse tunnel carried by a real HTTPS implementation: the plain TCP engine
runs on loopback, and a pinned helper (sing-box and NaiveProxy, or Xray) carries
it across the path.

**Reach for it when:** the path only lets ordinary HTTPS through, or it
fingerprints the home-grown TLS of the other transports.

| Variant | What the path sees | What you need |
|---|---|---|
| **Native** | an HTTPS proxy (NaiveProxy's HTTP/2) | a certificate; a private one is made for you |
| **XHTTP** | HTTP/2 streaming over TLS | a certificate, made for you; XHTTP needs a name in it |
| **Vision** | a real site's TLS handshake | nothing: no domain, no certificate |

**Limits, all three:** Linux on amd64 or arm64, TCP forwarding only, one
address (no fallbacks, no outbound proxy), and the same build on both servers.

> Read [TCP](tcp.md) first. Only the differences are below.

---

## Iran

**Setup Iran → Reverse → Select Transport Family → `HTTPS` → Native, XHTTP or Vision**

The wizard suggests an answer for almost everything: **Space or Enter** keeps it,
typing replaces it.

1. **Tunnel Name**, **Iran IP Or Domain** (what the kharej dials) and the kharej's
   address.
2. **Tunnel Port.** 443 when it is free, otherwise another HTTPS-like port.
3. **Forwarded Ports.** The one thing it cannot guess.
4. The carrier's own step:
   - **Native:** *Private Certificate* (the default) or *Existing Certificate
     And Key* (PEM files, for example Let's Encrypt).
   - **XHTTP:** the same choice. Reached by IP, you are offered a name for the
     certificate; it does not have to point anywhere.
   - **Vision:** the cover site, checked from this server before it is offered.
     See [Setting up Vision](../docs/vision-setup.md).
5. **Encryption** inside the carrier: `None`, `Stealth` or `Stealth+`.
6. **Preset**, then the usual optional fine-tuning and scheduled restart.

The token, password, UUID, path and keys are generated. The helper is found or
installed. The summary shows the **Setup Link**.

Firewall on Iran: the tunnel port and the forwarded ports on `tcp`.

## Kharej

**Setup Kharej → Reverse → HTTPS →** the same variant **→ Setup Link**, paste the
link, confirm. Or in one line:

```bash
sudo backpack addtunnel '<the setup link>'
```

The link carries everything the kharej needs, including the public half of a
private certificate. Private keys stay on Iran.

---

## A server that cannot reach GitHub

The helpers are downloaded on first use. Copy the archive into `/root/BackPack`
or `/root` instead; the file names are listed under
[Helpers without the installer](../docs/transports.md#helpers-without-the-installer).

## Verifying it is really up

```
sudo backpack  →  3. Manage  →  Status
```

Then connect through a forwarded port: a listening helper is not yet proof that
the path carries the tunnel. The [Connection Test](../docs/connection-test.md)
measures all three for real before you choose.

---

<div dir="rtl">

## خلاصهٔ فارسی

سه ترنسپورت **HTTPS**: موتور TCP معمولی روی خود سرور می‌ماند و یک ابزار واقعی
(sing-box و NaiveProxy، یا Xray) آن را از مسیر عبور می‌دهد.

- **Native:** از بیرون شبیه یک پروکسی HTTPS است.
- **XHTTP:** استریم HTTP/2 روی TLS.
- **Vision:** handshake یک سایت واقعی را نشان می‌دهد؛ دامنه و گواهی لازم ندارد.

فقط TCP رد می‌کنند، روی لینوکس amd64 و arm64 کار می‌کنند و هر دو سرور باید یک
نسخه باشند. روی ایران **HTTPS** را انتخاب کن، فقط پورت‌ها را خودت وارد کن و
بقیه را با Enter تأیید کن. روی خارج همان لینک را بچسبان یا
`sudo backpack addtunnel '<link>'` را بزن.

</div>

---
[← Back to the tutorials](README.md)
