# The Assistant: let an AI read your tunnels

`backpack --mcp` answers an AI assistant over standard input and output (the
Model Context Protocol). The assistant starts it itself, over SSH for a server
it is not running on, so **nothing new is exposed**: no port, no web address, no
API key.

Every tool it offers **only reads**: the report, the Diagnosis findings, one
path analysis of a tunnel's far end, and a tunnel's journal. It cannot change or
restart anything.

## Setting it up

Open **Assistant** in the web panel. Pick your app (Claude Code, Claude Desktop,
ChatGPT/Codex, Gemini CLI, Cursor, VS Code or another MCP app), check the two
server addresses and the SSH port, and follow the steps it writes for that app:
an SSH key, the command or config file, and questions to try.

A web chat cannot start a local program. For it, the page builds the report to
paste into the chat.

## What the assistant sees

By default tunnel names are shown as `tunnel-1`, `tunnel-2`… and the host part
of every address is hidden. `--mcp-unmasked` turns that off. Whatever the
assistant reads goes to the company that runs it, so leave the masking on unless
you need it off.

## Reaching Iran when SSH cannot

If your computer can SSH into the kharej but not into Iran, the assistant can
reach Iran from the kharej through a tunnel you already have:

```bash
# on Iran
sudo backpack assistant enable --tunnel <name>
# on the kharej, with the line the first command prints
sudo backpack assistant join '<code>'
```

Then ask with `server: iran`. `backpack assistant status` shows which end this
server is, and
`backpack assistant disable` (on both) takes the link out again.

## خلاصهٔ فارسی

<div dir="rtl">

`backpack --mcp` اجازه می‌دهد یک دستیار هوش مصنوعی وضعیت تونل‌ها را **فقط
بخواند**: گزارش، Diagnosis، یک Path analysis و لاگ تونل. پورت یا آدرس تازه‌ای
باز نمی‌شود؛ دستیار خودش از طریق SSH آن را اجرا می‌کند.

در پنل بخش **Assistant** را باز کن، برنامه‌ات را انتخاب کن و مرحله‌ها را دنبال
کن. اسم تونل‌ها و آی‌پی‌ها پیش‌فرض مخفی‌اند. اگر با SSH به خارج دسترسی داری ولی
به ایران نه، `backpack assistant enable --tunnel <name>` ایران را از داخل تونل
در دسترس دستیار می‌گذارد.

</div>

---
[← Back to the docs index](README.md)

---

*Last verified against Backpack v2.2.0.*
