# Setup links

The Iran server's wizard ends with one line, `backpack://…`. It carries what the
kharej needs, so nothing is typed twice and nothing can be typed differently.

## Using one

On the kharej, either paste it into **Setup Kharej → Setup Link**, or:

```bash
sudo backpack addtunnel '<the setup link>'
```

Keep the quotes. `addtunnel` is the short name of `backpack link apply`, and
works for every kind of tunnel the wizard builds: reverse, direct, HTTPS
carriers, kernel tunnels and AmneziaWG.

| Option | What it does |
|---|---|
| `--name N` | call the tunnel N instead of the name the link suggests |
| `--host IP` | dial this address for Iran: for a link made where the address could not be found, or to use another one |
| `--source IP` | on a kharej with several addresses, leave by this one |

For a kharej with no Backpack yet, the Iran wizard (and **Manage → Setup Link**)
also prints one command that installs it and applies the link. HTTPS, kernel and
AmneziaWG tunnels have no such command: install the same build there first.

## After a change on Iran

The link always describes the tunnel as it is now. When you change the
transport, port or addresses of a **reverse** tunnel on Iran, take the new link
from **Manage → Manage Tunnels → the tunnel → Setup Link** (or **Setup link…**
on its card in the panel) and apply it on the kharej again. The tunnel already
there is brought into step; a second one is not created.

A direct, kernel or AmneziaWG tunnel is not updated this way: delete it on the
kharej first, then apply the new link.

## What is inside

The addresses, ports, transport, token and the transport's own settings, such as
the cover site for Vision or the public half of a private certificate. Private
keys of the listening server and local file paths are not included.

**A setup link holds the tunnel's token. Share it the way you would share a
password.**

A **Connection Test** also hands over a link (`backpack://t.…`). Applying it
installs nothing: it runs the test and prints the verdict. See
[Connection Test](connection-test.md).

## خلاصهٔ فارسی

<div dir="rtl">

آخر ساخت تونل روی ایران یک خط `backpack://…` داده می‌شود. روی خارج آن را در
`Setup Kharej → Setup Link` بچسبان یا `sudo backpack addtunnel '<link>'` را بزن.
گزینه‌های `--name`، `--host` (آدرس ایران) و `--source` (آی‌پی خروجی همین سرور)
هم هست.

بعد از تغییر یک تونل **Reverse** روی ایران، لینک جدید را دوباره روی خارج اعمال
کن؛ تونل قبلی به‌روز می‌شود و دومی ساخته نمی‌شود. تونل‌های Direct، کرنلی و
AmneziaWG را اول روی خارج پاک کن. لینک توکن را در خود دارد، پس مثل رمز عبور
نگهش دار.

</div>

---
[← Back to the docs index](README.md)

---

*Last verified against Backpack v2.2.0.*
