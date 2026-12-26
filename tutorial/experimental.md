# Setting up an experimental transport: Sudoku, Ledger, Tide, Chameleon

Four shapes for a path that has learned the usual ones. Each is TCP Mux with a
different cover around every connection.

**Reach for them when:** the established transports are recognised and cut, and
you are willing to update both servers together: **the wire may change between
versions**.

| Transport | What the path sees | Suggested tunnel port |
|---|---|---|
| **Sudoku** | printable text instead of random bytes | any |
| **Ledger** | a log agent uploading JSON lines over HTTP | 8080 |
| **Tide** | Ledger, with uploads and downloads on separate connections | 8080 |
| **Chameleon** | a different cover per connection | 8080, plus one port per cover |

How each one works and what it measured:
[Experimental family](../docs/transports.md#experimental-family).

> Read [TCP](tcp.md) first. Only the differences are below.

---

## Iran

**Setup Iran → Reverse → Select Transport Family → `Experimental` →** the one you
want.

Everything is asked as for TCP Mux. The differences:

- **Tunnel Port** is suggested as 8080 for Ledger, Tide and Chameleon, where a
  log collector would listen. Type another one if something already listens
  there.
- **Encryption is not asked:** the transport *is* its encryption.
- **Chameleon** asks **Give Each Cover A Port Of Its Own**. Say yes and it
  suggests three free ports for Sudoku, Entropy and Stealth+ (Ledger stays on
  the tunnel port). Say no to put every cover on the tunnel port.

Firewall on Iran: the tunnel port, the forwarded ports, and Chameleon's extra
ports, all `tcp`.

## Kharej

**Setup Kharej → Reverse → Experimental →** the same transport **→ Setup Link**,
or:

```bash
sudo backpack addtunnel '<the setup link>'
```

The link carries the transport and, for Chameleon, the list of covers and ports.

---

## Before you rely on it

- Run the [Connection Test](../docs/connection-test.md) between your two servers;
  it includes all four.
- Ledger and Tide are plain HTTP on the outside, so something on the route can
  read the requests. The bytes inside are still Stealth-encrypted.
- Sudoku spends about 1.4 bytes per byte: on a full link expect about 70% of TCP
  Mux's speed.

---

<div dir="rtl">

## خلاصهٔ فارسی

چهار ترنسپورت **آزمایشی**، همه روی TCP Mux با یک پوشش متفاوت:

- **Sudoku:** به‌جای بایت تصادفی، متن قابل‌چاپ دیده می‌شود.
- **Ledger:** شبیه یک ابزار ارسال لاگ که JSON را با HTTP آپلود می‌کند.
- **Tide:** همان Ledger با آپلود و دانلود روی اتصال‌های جدا.
- **Chameleon:** هر اتصال یک پوشش دیگر، اگر بخواهی هر کدام روی پورت خودش.

فرمت روی سیم ممکن است بین نسخه‌ها عوض شود، پس هر دو سرور را با هم آپدیت کن.
روی ایران خانوادهٔ **Experimental** را انتخاب کن و لینک را روی خارج بچسبان.
قبل از استفادهٔ جدی، Connection Test را بین دو سرور اجرا کن.

</div>

---
[← Back to the tutorials](README.md)
