<div dir="rtl">

<p align="center"><img src="img/image.png" alt="BackPack" width="100%"></p>

# بک‌پک 🎒

<p align="center">
  <a href="go.mod"><img alt="Go version" src="https://img.shields.io/github/go-mod/go-version/AminMGMT/BackPack?logo=go&label=Go"></a>
  <a href="https://github.com/AminMGMT/BackPack/releases/latest"><img alt="Latest release" src="https://img.shields.io/github/v/release/AminMGMT/BackPack?logo=github&label=release&color=blue"></a>
  <a href="LICENSE"><img alt="License" src="https://img.shields.io/github/license/AminMGMT/BackPack?color=green"></a>
  <a href="https://github.com/AminMGMT/BackPack/stargazers"><img alt="Stars" src="https://img.shields.io/github/stars/AminMGMT/BackPack?style=flat&logo=github&color=yellow"></a>
  <a href="https://github.com/AminMGMT/BackPack/releases"><img alt="Total downloads across all releases" src="https://img.shields.io/github/downloads/AminMGMT/BackPack/total?logo=github&label=total%20downloads&color=orange"></a>
</p>

<p align="center">
  <a href="https://www.star-history.com/aminmgmt/backpack">
    <img src="https://api.star-history.com/badge?repo=AminMGMT/BackPack&type=trending&theme=dark" alt="GitHub Trending Repository of the Day">
  </a>
</p>

**بک‌پک** یک هستهٔ تونل با کارایی بالاست که کاملاً با **Go** نوشته شده و برای
ست‌آپ سرور ایران ⇄ خارج طراحی شده. یک باینری واحد است با یک منوی تعاملی CLI
**و** یک پنل وب امن — یعنی همه‌چیز را با ترمینال یا بدون ترمینال می‌توانی
مدیریت کنی.

تونل را به دو شکل می‌برد: **معکوس** (خارج به ایران وصل می‌شود) و **مستقیم**
(ایران به خارج وصل می‌شود و یک تونل کامل IP می‌سازد).

</div>

<p align="center">
  <b><a href="tutorial/README.md">📘 آموزش‌های راه‌اندازی</a></b> ·
  <b><a href="docs/README.md">📚 مستندات</a></b> ·
  <b><a href="README.md">🇬🇧 English</a></b> ·
  <b><a href="README_RU.md">🇷🇺 Русский</a></b> ·
  <b><a href="https://t.me/BlackProtocols">✈️ تلگرام</a></b>
</p>

<div dir="rtl">

> هر صفحهٔ `docs/` و `tutorial/` در انتها یک **خلاصهٔ فارسی** دارد.

---

## نصب

فقط یک دستور با کاربر root روی VPS. آرشیو ریلیز مخصوص معماری سرورت را دانلود
می‌کند، **با چک‌سام منتشرشده تأیید می‌کند**، نصب می‌کند و خودش منو را باز می‌کند:

</div>

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/AminMGMT/BackPack/main/install.sh)
```

<div dir="rtl">

دفعات بعد هر وقت خواستی با `sudo backpack` بازش کن.

> **سرور به اینترنت دسترسی ندارد؟** یک مسیر نصب آفلاین کامل وجود دارد — فقط یک
> آرشیو را کپی کن. build از سورس هم به‌عنوان راه دوم کار می‌کند.
> **← [راهنمای کامل نصب](docs/install.md)**

---

<p align="center">
  <sub>حامی این پروژه</sub><br>
  <a href="https://cloudsnap.cloud/"><img src="img/banner.gif" alt="Cloud Snap" width="100%"></a>
</p>

## چه چیزهایی داخلش هست

### ترنسپورت‌ها

| خانواده | ترنسپورت‌ها | آموزش |
|---|---|---|
| TCP | TCP · TCP Mux · TCP + Stealth · TCP + PCK | [TCP](tutorial/tcp.md) · [Mux](tutorial/tcp-mux.md) · [Stealth](tutorial/tcp-stealth.md) · [PCK](tutorial/tcp-pck.md) |
| UDP | UDP · UDP + KCP + FEC · UDP + QUIC | [UDP](tutorial/udp.md) · [KCP](tutorial/udp-kcp-fec.md) · [QUIC](tutorial/udp-quic.md) |
| WebSocket | WS · WS Mux · WSS · WSS Mux | [WS](tutorial/websocket.md) · [WSS](tutorial/websocket-tls.md) |
| HTTPS | Native · XHTTP · Vision | [HTTPS](tutorial/https.md) · [Vision](docs/vision-setup.md) |
| ICMP | xDiRvs | [xDi](tutorial/xdi-icmp.md) |
| آزمایشی | Sudoku · Ledger · Tide · Chameleon | [آزمایشی‌ها](tutorial/experimental.md) |
| مستقیم | xDi · PCK · IP Spoofing · SNI Spoofing · GRE | [تونل مستقیم](docs/l3-direct-tunnel.md) · [Direct PCK](tutorial/direct-pck.md) · [Spoofing](tutorial/ip-spoofing.md) |
| مستقیم روی HTTP/3 | MASQUE | [MASQUE](tutorial/masque.md) |
| مستقیم با پروتکل خودش | AmneziaWG | [AmneziaWG](tutorial/amneziawg.md) |
| مستقیم با کرنل | FOU-GRE · GUE-IPIP · IPIP · SIT · xGRE (بدون رمزنگاری) | [تونل‌های کرنلی](tutorial/kernel-tunnels.md) |

IP Spoofing و SNI Spoofing فقط از منو ساخته می‌شوند. روی ترنسپورت‌های TCP و
WebSocket می‌توانی [رمزنگاری](docs/encryption.md) (Stealth و Stealth+؛ و Scrap
روی TCP) اضافه کنی، و روی TCP و TCP Mux [Stripe](docs/speed.md) را.

### امکانات

| | |
|---|---|
| **[پنل وب](docs/web-panel.md)** | کارت زندهٔ تونل‌ها، ساخت و ویرایش، ترمینال؛ روی دسکتاپ و موبایل |
| **[Connection Test](docs/connection-test.md)** | همهٔ ترنسپورت‌ها را بین دو سرور امتحان و مقایسه می‌کند |
| **[عیب‌یابی هوشمند](docs/diagnostics.md)** | چرا مسیر مشکل دارد، چه اتفاقی افتاده، و گزارش برای فرستادن |
| **[Setup Link](docs/setup-links.md)** | سرور دوم با یک خط ساخته می‌شود |
| **[پروکسی داخلی](docs/built-in-proxy.md)** | SOCKS5 یا HTTP در خروجی تونل، بدون نصب چیز دیگر |
| **[دستیار](docs/assistant.md)** | هوش مصنوعیِ خودت وضعیت تونل‌ها را می‌خواند (MCP، فقط خواندن) |
| **[ربات تلگرام](docs/telegram-bot.md) و [هشدارها](docs/alerts.md)** | وقتی چیزی خراب شد خبر می‌دهند |
| **[Failover](docs/failover-load-balancing.md) و [fallback](docs/transport-fallback.md)** | وقتی آدرس یا ترنسپورتی بلاک شد، بعدی |
| **[بکاپ](docs/backup-restore.md) و [آپدیت](docs/updates.md)** | آپدیت تأییدشده با امکان برگشت |
| **[سرورهای مدیریت‌شده](docs/managed-servers.md)** | هر دو سر تونل از یک صفحه |
| **[خط فرمان](docs/command-line.md)** | همین کارها بدون منو |

---

## شروع سریع

**اول نقش‌ها را درست بگیر** — تنها جایی که همه اشتباه می‌کنند همین است:

| سرور | نقش | گزینهٔ منو | چرا |
|------|-----|------------|-----|
| **ایران** | ورودی | **۱. Setup Iran** | پورت‌ها را باز می‌کند؛ کاربر به **آی‌پی ایران** وصل می‌شود. |
| **خارج** | خروجی | **۲. Setup Kharej** | به سرور ایران وصل می‌شود و ترافیک را به سرویس واقعی می‌رساند. |

**همیشه اول سرور ایران را بساز** — کلاینت به آدرس ایران و توکنی که سرور می‌سازد
نیاز دارد.

</div>

```bash
# روی سرور ایران
sudo backpack   →  1. Setup Iran
#   Reverse → ترنسپورت → آی‌پی/دامنهٔ ایران → پورت تونل → پورت‌های forward
#   → نام → توکن (Enter) → سؤال UDP → پریست (Turbo) → Setup Link را کپی کن

# روی سرور خارج
sudo backpack   →  2. Setup Kharej
#   Reverse → همان ترنسپورت → Setup Link → لینک را پیست کن → نام → تمام
#   (یا Manual: آی‌پی ایران + همان پورت تونل → نام → همان توکن → همان پریست)
#   یا بدون منو:  sudo backpack addtunnel '<setup link>'

# پنل وب روی سرور ایران
sudo backpack   →  5. Web Panel
```

<div dir="rtl">

بعد با `Manage → Status` هر دو طرف را ببین، و اگر چیزی درست نبود
`Manage → Health Check` زیر هر مشکل راه‌حلش را می‌نویسد.

**← [قبل از شروع](tutorial/before-you-start.md)** نقش‌ها، توکن، نگاشت پورت‌ها و
فایروال را کامل توضیح می‌دهد. بعد از آن، هر ترنسپورت صفحهٔ قدم‌به‌قدم خودش را دارد.

> روی سرور خارج **X-UI، 3x-ui یا مرزبان** داری؟ رایج‌ترین حالت همین است و چهار
> نکتهٔ مخصوص خودش را دارد — **[← پشت یک پنل](tutorial/behind-a-panel.md)**.

---

## مستندات

**از اینجا شروع کن**

| | |
|---|---|
| **[📘 آموزش‌ها](tutorial/README.md)** | قدم‌به‌قدم، برای هر ترنسپورت یک صفحه — با تک‌تک سؤال‌های ویزارد و جوابشان |
| **[📚 فهرست مستندات](docs/README.md)** | مرجع: هر بخش چیست و چه تنظیماتی دارد |
| **[🚑 عیب‌یابی](docs/troubleshooting.md)** | به ترتیبِ اینکه هر علت چند وقت یک‌بار واقعاً جواب است |
| **[🖥 منوی CLI](docs/cli-menu.md)** | تک‌تک گزینه‌های همهٔ منوها، از جمله Fine Tune |

**تونل‌ها و ترنسپورت‌ها**

| | |
|---|---|
| [ترنسپورت‌ها](docs/transports.md) · [کدام را بردارم](docs/choosing-a-transport.md) | مقایسهٔ ترنسپورت‌ها، و چطور تصمیم بگیری |
| [Direct PCK](docs/direct-pck.md) · [MASQUE](docs/masque-carrier.md) · [تونل‌های کرنلی](docs/kernel-tunnels.md) · [AmneziaWG](docs/amneziawg.md) | حامل‌های دیگرِ تونل مستقیم |
| [رمزنگاری](docs/encryption.md) · [Stripe](docs/speed.md) · [Vision](docs/vision-setup.md) · [مسیر خیلی فیلتر](docs/filtered-paths.md) | لایه‌های روی ترنسپورت، و وقتی مسیر سخت است |
| [تونل مستقیم](docs/l3-direct-tunnel.md) · [تونل لایه‌۴ (حذف‌شده)](docs/direct-tunnel.md) | تونل کامل IP با حامل‌های xDi، PCK، IP Spoofing، SNI Spoofing و GRE؛ و تونل قدیمی `[direct]` که در v2.0.0 حذف شد |
| [نگاشت پورت‌ها](docs/port-mappings.md) · [UDP روی تونل](docs/forwarded-udp.md) | هر شکلی که `ports = [...]` قبول می‌کند؛ و اگر UDP رد نشد |
| [fallback ترنسپورت](docs/transport-fallback.md) · [failover](docs/failover-load-balancing.md) | وقتی حامل بلاک است، و وقتی آدرس بلاک است |
| [استتار](docs/camouflage.md) · [IP Spoofing](docs/ip-spoofing.md) · [TCP + PCK](docs/tcp-pck.md) | سایت تقلبی، مبدأ جعلی، و TCP بدون کرنل |
| [MSS clamp](docs/mss-clamp.md) · [آی‌پی فیلتر یا کثیف](docs/filtered-or-dirty-ip.md) | راه‌حل «وصل است ولی چیزی رد نمی‌شود»، و آدرس بلاک‌شده |

**اجرا و نگه‌داری**

| | |
|---|---|
| [Connection Test](docs/connection-test.md) · [عیب‌یابی مسیر](docs/diagnostics.md) · [Setup Link](docs/setup-links.md) | انتخاب ترنسپورت، پیدا کردن علت، و ساخت طرف دوم |
| [پروکسی داخلی](docs/built-in-proxy.md) · [دستیار](docs/assistant.md) · [خط فرمان](docs/command-line.md) | پروکسی خروجی، MCP، و دستورهای بدون منو |
| [نصب](docs/install.md) · [آپدیت](docs/updates.md) · [بکاپ و ریستور](docs/backup-restore.md) | نصبش، به‌روز نگه‌داشتنش، و برگرداندنش |
| [پنل وب](docs/web-panel.md) · [صفحه‌به‌صفحه](docs/web-panel-screens.md) · [کنترل دسترسی](docs/access-control.md) | داشبورد، هر صفحه‌ای که دارد، و اینکه چه کسی چه کاری می‌تواند بکند |
| [سرورهای مدیریت‌شده](docs/managed-servers.md) · [سرویس مانیتور](docs/monitor-service.md) | ناوگان از یک صفحه، و سرویسی که مراقبش است |
| [ربات تلگرام](docs/telegram-bot.md) · [هشدارها](docs/alerts.md) · [Health Check](docs/health-check.md) | چه چیزی به تو می‌گوید، و کِی |
| [متریک تونل](docs/tunnel-metrics.md) · [فرستادن لاگ](docs/log-schema.md) · [آی‌پی واقعی کاربر](docs/real-client-ip.md) | چه چیزی را می‌سنجد، و چطور از سرور بیرونش بیاوری |
| [محدودیت‌ها](docs/limits.md) · [پریست‌ها](docs/performance-presets.md) · [چیدمان سرور](docs/server-layout.md) | سقف‌ها، تیونینگ، و اینکه هر چیزی روی دیسک کجاست |

**زیر کاپوت**

| | |
|---|---|
| [معماری](docs/architecture.md) · [مرجع کانفیگ](docs/config-reference.md) | از چه ساخته شده، و هر کلیدی که می‌خواند |
| [تصمیم‌های طراحی](docs/design-decisions.md) · [یادداشت‌های کارایی](docs/performance-notes.md) | چه کارهایی را عمداً نمی‌کند، و اندازه‌گیری‌هایی که تمامش کردند |
| [انتشار](docs/releasing.md) · [مشارکت](CONTRIBUTING.md) | چک‌لیست انتشار، و اینکه این کدبیس چطور نوشته می‌شود |

هر صفحه در انتها یک خلاصهٔ فارسی دارد.

---

## لایسنس

**کپی‌رایت © ۲۰۲۶ امین محمدی (AminMGMT).**
تحت **GNU Affero General Public License v3.0 (AGPL-3.0)** منتشر شده — فایل
[LICENSE](LICENSE) و [NOTICE](NOTICE).

می‌توانی از آن استفاده کنی، بخوانی‌اش، تغییرش بدهی، بازتوزیعش کنی و رویش
کسب‌وکار بسازی. دو شرط همراهش می‌آید که هر دو را بخش ۷ همان مجوز صریحاً اجازه
می‌دهد و هیچ‌کدام چیزی از آزادی‌هایی که می‌دهد کم نمی‌کند:

- **انتساب را نگه دار.** یک نسخهٔ تغییریافته باید این خط را بدون تغییر در README
  خودش (و در NOTICE) داشته باشد:

  ```text
  Based on BackPack by Amin Mohammadi (AminMGMT)
  https://github.com/AminMGMT/BackPack
  ```

- **از نام خودت استفاده کن.** «BackPack»، نام و لوگو همراه کد لایسنس نشده‌اند —
  یک fork به نام خودش نیاز دارد. گفتن این حقیقت که کارت بر پایهٔ BackPack است یا
  با آن سازگار است همیشه آزاد است. [TRADEMARK.md](TRADEMARK.md) را ببین.

---

## Star History

<a href="https://www.star-history.com/?repos=aminmgmt%2Fbackpack&type=date&legend=top-left">
 <picture>
   <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/chart?repos=aminmgmt/backpack&type=date&theme=dark&legend=top-left" />
   <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/chart?repos=aminmgmt/backpack&type=date&legend=top-left" />
   <img alt="Star History Chart" src="https://api.star-history.com/chart?repos=aminmgmt/backpack&type=date&legend=top-left" />
 </picture>
</a>

</div>
