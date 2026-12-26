# Connection Test

Builds every transport and carrier between your two servers for real, one after
another, and shows which carry traffic steadily, which drop, and which never
come up. **Nothing is installed**: the test tunnels are gone when it ends.

Run it before choosing a transport, and again when a working tunnel starts to
struggle.

## Running it

1. **Iran:** menu **4. Connection Test**, or **Connection test** in the web panel.
2. Pick the IP path (IPv4, IPv6 or both), the preset, *Speed* or *Gaming*, and
   *All* or only some transports.
3. Copy the one line it prints to the **kharej** and run it:

   ```bash
   sudo backpack link apply 'backpack://t.…'
   ```

The verdict appears on both sides. A full run takes most of an hour; a few
transports take a few minutes. PCK, xDi and the direct carriers need root on
both servers, and both need the same Backpack version.

## Reading the result

- **OK** means every scheduled echo arrived and the bulk transfer completed
  intact. Anything interrupted or corrupted is not OK.
- **MAX ↓ / MAX ↑** is the best one second each way. Every healthy tunnel is
  speed tested once; UDP ones show a dash.
- **SKIPPED** always says why: no root, no IPv6 for a raw carrier, or a helper
  neither server could download.

**Gaming** echoes ten times a second for thirty seconds and runs no speed test.
It ranks by what a game feels: round trip, jitter, the worst echo and loss.

## From a result to a tunnel

In the menu, a finished test can set up the tunnel it recommends. Kernel tunnel
and AmneziaWG rows are measurements only.

## History

The newest 100 tests are kept on the Iran server (measurements only, no links or
tokens). **Connection Test → History** in the menu, **Earlier tests** in the
panel, or:

```bash
backpack test history
backpack test compare   # each transport across the saved runs
```

If the test itself cannot get through, see
[Checking a heavily filtered path](filtered-paths.md).

## خلاصهٔ فارسی

<div dir="rtl">

**Connection Test** همهٔ ترنسپورت‌ها را واقعاً بین دو سرور می‌سازد و نشان
می‌دهد کدام پایدار رد می‌کند، کدام قطع می‌شود و کدام اصلاً بالا نمی‌آید. چیزی
نصب نمی‌شود.

روی ایران گزینهٔ ۴ منو (یا بخش Connection test در پنل) را بزن و خطی را که
می‌دهد روی خارج اجرا کن. می‌توانی IPv4/IPv6، حالت سرعت یا **گیمینگ** (جیتر و
پکت‌لاس) و فقط چند ترنسپورت را انتخاب کنی. نتیجه‌ها ذخیره می‌شوند و با
`backpack test compare` مقایسه می‌شوند.

</div>

---
[← Back to the docs index](README.md)

---

*Last verified against Backpack v2.2.0.*
