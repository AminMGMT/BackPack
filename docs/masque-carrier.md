# The MASQUE carrier

`carrier = "masque"` in `[l3]` carries the tunnel's datagrams inside a real
**HTTP/3 CONNECT-UDP** request (RFC 9298, using QUIC DATAGRAM frames). To a
path it is a browser talking to a web server over UDP, with a **verified TLS
certificate**, not a self-signed one.

Unlike `xdi`, `pck`, `sni` and `spoof`, it opens an ordinary UDP socket: it
needs **no `CAP_NET_RAW`**. What it needs instead is a certificate and key on
the listening (Iran) side, for a name the dialler can verify.

It is a datagram carrier on purpose. Datagrams are unreliable like UDP, so
loss inside the tunnel is handled by the flows it carries; a stream carrier
would retransmit under them and collapse under loss (see the l3 package doc).
There is no HTTP/2 or TCP fallback for that reason.

## Setting it up

Both ends use the same `[l3]` table with the same `token` and `masque_target`.

Listening end:

```toml
[l3]
mode    = "listen"
carrier = "masque"
addr    = "0.0.0.0:443"
token   = "..."
masque_cert = "/etc/backpack/tls/fullchain.pem"
masque_key  = "/etc/backpack/tls/privkey.pem"
```

Dialling end:

```toml
[l3]
mode    = "dial"
carrier = "masque"
addr    = "iran.example.com:443"
token   = "..."
masque_server_name = "iran.example.com"   # optional; defaults to addr's host
masque_ca           = "/path/ca.pem"      # optional; for a private CA
```

`masque_target` is a private loopback UDP socket the listener uses internally
to hand packets between its HTTP/3 side and the tunnel. It must be a loopback
`IP:port` (default `127.0.0.1:62101`), the same on both ends, and different for
each MASQUE tunnel on one host. It is never reachable from outside.

## What is checked

- The dialler always verifies the certificate; there is no "insecure" switch.
- A request must carry an `Authorization` header derived from the token, or it
  is answered `401`. An unauthenticated QUIC connection is closed after 12 s.
- Only the one configured target is allowed; another is refused with `403`.
- The listener holds at most 16 connections. Peers are accepted only when they
  authenticated; the Noise layer above still authenticates the tunnel itself.

## Limits

- UDP must pass between the two servers. If UDP/443 is blocked, this carrier
  cannot help.
- It is set up from the menu (Setup → Direct → MASQUE) and from the panel's Add
  form, on both ends. **Iran listens and the kharej dials**, the other way round
  from every other direct carrier, because the listening end needs the
  certificate and a domain points at Iran. Wherever the tools show which server
  a tunnel is, a MASQUE one is shown by that geography, not by its `mode`.
- The Iran server's setup link carries the domain to verify, the port, the
  token and the private target. It never carries the certificate or key, which
  stay on the Iran server, and the kharej needs none.
- A tunnel cannot be moved onto or off MASQUE by editing the carrier, because it
  needs the certificate settings on Iran and the other carriers have Iran dial
  out; set it up anew on both servers. Its other settings edit as usual.
- Give each MASQUE tunnel on one server its own `masque_target`; the menu picks
  a free one.

Ported in part from [dr-hoseyn/BackPack](https://github.com/dr-hoseyn/BackPack).

## خلاصهٔ فارسی

<div dir="rtl">

با `carrier = "masque"` در بخش `[l3]`، بسته‌های تونل داخل درخواست واقعی HTTP/3 CONNECT-UDP (استاندارد RFC 9298) روی QUIC حمل می‌شوند و برای مسیر مثل یک مرورگر است که با یک وب‌سرور حرف می‌زند، آن هم با گواهی TLS معتبر.

برخلاف حامل‌های `xdi`، `pck`، `sni` و `spoof` به `CAP_NET_RAW` نیازی ندارد؛ در عوض سمت شنونده (ایران) گواهی و کلید معتبر برای یک نام دامنه لازم دارد (`masque_cert` و `masque_key`) و سمت دیگر همیشه گواهی را بررسی می‌کند. حالت «بدون بررسی» وجود ندارد.

هر دو سر باید توکن و `masque_target` یکسان داشته باشند. `masque_target` یک سوکت UDP محلی (loopback) است و از بیرون در دسترس نیست. UDP باید بین دو سرور رد شود و حامل جایگزین TCP عمداً وجود ندارد. در منو (Setup ← Direct ← MASQUE) و در فرم Add پنل هست؛ سمت ایران گوش می‌دهد و سمت خارج وصل می‌شود، برعکس بقیهٔ حامل‌ها، چون گواهی روی ایران است. لینک setup دامنه و پورت و توکن و `masque_target` را می‌برد، نه گواهی و کلید را.

</div>

---
[← Back to the docs index](README.md)

---

*Last verified against Backpack v2.1.0.*
