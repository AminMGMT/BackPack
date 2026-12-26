# The command line

`sudo backpack` opens the menu ([reference](cli-menu.md)). The commands below do
their job and exit, for scripts, cron and SSH one-liners.

## Tunnels

```bash
backpack tunnel list [--json]            # every tunnel and its state
backpack tunnel status <name> [--json]   # state, peer, and what it has carried
backpack tunnel reset-usage <name>       # zero its usage counter (restarts it); --all for every tunnel
backpack check -c <file>                 # validate a config without starting it
sudo backpack addtunnel '<setup link>'   # build the tunnel a setup link describes
```

`addtunnel` is the same as `link apply`; its options are on
[Setup links](setup-links.md).

## Features

```bash
sudo backpack proxy enable socks5 1085 --user U --pass P   # the built-in proxy
backpack proxy status [--json]
sudo backpack proxy disable

sudo backpack assistant enable --tunnel <name>             # reach Iran through a tunnel
sudo backpack assistant join '<code>'
backpack assistant status

backpack test history [--json]                             # saved Connection Tests
backpack test compare [--json]
```

See [Built-in proxy](built-in-proxy.md), [Assistant](assistant.md) and
[Connection Test](connection-test.md).

## Tuning

```bash
sudo backpack tune high-concurrency [--reserve-ports LIST]  # widen source ports for many connections
sudo backpack tune restore                                  # put the original range back
sudo backpack tune path-mtu <name> <measured-ipv4-mtu>      # clamp a tunnel's TCP MSS to the path
```

## Other

```bash
backpack version [--json]
backpack help
```

## Exit codes

| Code | Meaning |
|---|---|
| `0` | ok |
| `1` | failed |
| `2` | wrong usage |
| `3` | not found |
| `4` | unhealthy |

## خلاصهٔ فارسی

<div dir="rtl">

دستورهایی که بدون منو کارشان را می‌کنند و خارج می‌شوند: لیست و وضعیت تونل‌ها
(`backpack tunnel list`)، ساخت تونل از لینک (`addtunnel`)، پروکسی داخلی
(`proxy`)، دستیار (`assistant`)، تاریخچهٔ تست اتصال (`test`) و تنظیم سرور
(`tune`). با `--json` خروجی مناسب اسکریپت می‌دهند.

</div>

---
[← Back to the docs index](README.md)

---

*Last verified against Backpack v2.2.0.*
