# Diagnostics: finding out why

Which tool answers which question.

| Question | Tool | Where |
|---|---|---|
| Is everything on this server in order? | [Health Check](health-check.md) | menu **Manage**, panel **Manage** |
| Which transport should I use? | [Connection Test](connection-test.md), [Link Test](choosing-a-transport.md) | menu, panel |
| **Why** does this route fail? | Path analysis | panel **Analysis** |
| What happened while I was away? | Diagnosis | panel **Manage** |
| What do I send someone who is helping me? | Report | panel **Manage** |
| Is it heavy loss or delay right now? | [Tunnel Metrics](tunnel-metrics.md) | tunnel cards, menu |

## Path analysis

Measures the way to a tunnel's far end, or to any address and port, from this
server alone:

- ping: loss, round trip, jitter;
- fifteen TCP connections to the tunnel port, each opened, refused or silent;
- a few other ports on the same address;
- the packet size the path carries (Linux);
- whether this server's DNS agrees with a public resolver.

It reads them together and names what it looks like (a blackholed address, one
silent port, injected resets, intermittent drops, a narrow path, rewritten DNS)
with what to do about each. A filter cannot be seen from outside, only its
effects, so the wording says what the evidence *resembles*.

## Diagnosis

The server's own record: a tunnel down or restarted, a stretch of heavy
resending, a firewall change. Newest first, each with its evidence and the cause
that could be worked out, or a statement that none could.

## Report

One text holding the tunnels' state, the Diagnosis findings and the last path
analysis, to copy or save. Tunnel names and the host part of addresses are
hidden unless you choose otherwise. Nothing is sent anywhere.

The [Assistant](assistant.md) lets an AI read the same things for you.

## خلاصهٔ فارسی

<div dir="rtl">

- **Path analysis** (بخش Analysis در پنل): می‌گوید یک مسیر **چرا** مشکل دارد؛
  پینگ و جیتر، اتصال‌های TCP به پورت تونل، چند پورت دیگر، اندازهٔ پکت و DNS را
  می‌سنجد و راه‌حل پیشنهاد می‌کند.
- **Diagnosis** (بخش Manage): چیزهایی که سرور ثبت کرده، مثل قطعی یا ری‌استارت
  تونل، همراه دلیل احتمالی.
- **Report**: یک متن از وضعیت تونل‌ها برای فرستادن به کسی که کمک می‌کند؛ اسم‌ها
  و آی‌پی‌ها پیش‌فرض مخفی‌اند و خود پنل چیزی ارسال نمی‌کند.

</div>

---
[← Back to the docs index](README.md)

---

*Last verified against Backpack v2.2.0.*
