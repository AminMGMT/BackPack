# Setting up a MASQUE tunnel

A direct tunnel carried inside a real **HTTP/3** request (CONNECT-UDP), with a
verified certificate. To the path it is a browser talking to a web server.

**Reach for it when:** UDP passes, you have a domain for the Iran server, and
you want the tunnel to look like ordinary web traffic over UDP.

**You need:** UDP between the two servers, a domain pointing at **Iran**, and a
certificate and key for it (Let's Encrypt is fine; a self-signed one is not).

> **The one direct carrier where Iran listens and the kharej dials**, because
> the certificate lives on Iran.

---

## Iran

**Setup Iran → Direct → How Should The Packets Travel? → `MASQUE`**

| Question | Answer |
|---|---|
| Domain Name | the name that points at this server |
| Certificate File, Private Key File | Let's Encrypt's paths are suggested |
| UDP Port | 443 |
| Forwarded Ports | the services on the kharej; blank makes a plain private network |
| Tunnel Name | anything |
| Security Token | press Enter to keep the generated one |
| What the ports carry | TCP, UDP or both (only when ports were given) |
| Preset | how hard to tune |

The summary shows the **Setup Link**. It carries the domain, port and token,
never the certificate or key.

Firewall on Iran: the UDP port, and the forwarded ports.

## Kharej

```bash
sudo backpack addtunnel '<the setup link>'
```

or **Setup Kharej → Direct → MASQUE → Setup Link**. The kharej needs no
certificate; it verifies Iran's.

---

## If it does not come up

1. **UDP.** If UDP on that port is filtered, this carrier cannot help.
2. **The name.** It must resolve to Iran and match the certificate.
3. **Renewal.** Keep the certificate valid; the kharej refuses an expired one.

More: [The MASQUE carrier](../docs/masque-carrier.md).

---

<div dir="rtl">

## خلاصهٔ فارسی

تونل مستقیم داخل یک درخواست واقعی **HTTP/3** با گواهی معتبر. لازم است UDP بین
دو سرور رد شود، یک دامنه روی **ایران** باشد و گواهی آن را داشته باشی.

برخلاف بقیهٔ حامل‌های مستقیم، اینجا **ایران گوش می‌دهد** و خارج وصل می‌شود.
روی ایران `Setup Iran → Direct → MASQUE` را بزن و دامنه، مسیر گواهی و پورت
(۴۴۳) را بده؛ روی خارج فقط `sudo backpack addtunnel '<link>'`.

</div>

---
[← Back to the tutorials](README.md)
