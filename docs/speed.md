# Speed: Stripe

An Iran route often slows each TCP connection on its own, and a little
packet loss cuts one connection's rate hard; several connections together
get more. Backpack's pool and mux already spread *different* user
connections over several tunnel connections, but one download still rides
one tunnel connection, so one socket, and hits that one socket's ceiling.

`speed = "stripe"` carries every tunnel connection over several TCP sockets
at once. It is asked at setup (**Speed**), changed later from
**Edit → Speed**, and the Setup Link carries it to the kharej. In the panel
it is the **Speed** field, with **Sockets per connection** under it.

**Both ends must have the same.** An end without it is a tunnel that never
comes up.

| Key | Values | What it does |
|---|---|---|
| `speed` | `none` (default), `stripe` | Stripe on or off |
| `stripe_conns` | 2–32, default 8 | how many sockets the kharej opens for each tunnel connection; Iran takes what comes |

## Where it runs

TCP and TCP Mux, with any encryption: none, Stealth, Stealth+, Scrap, and the
Experimental Sudoku, Ledger and Chameleon (under Chameleon each socket picks
its own cover). Not on Tide, which spreads its own sockets, nor on the
WebSocket transports, the UDP ones, or Native, XHTTP and Vision.

## How it works

- The kharej opens a tunnel connection as one socket, then the rest of its
  sockets join it. Each socket is its own connection under the tunnel's
  encryption, so on the wire it looks like the tunnel's other connections.
- The connection's bytes are cut into numbered pieces of up to 16 KB. Each
  socket takes the next piece as soon as it has room for it, so a fast socket
  carries more and a slow one less. The other end puts the pieces back in
  order.
- Both ends say which pieces have arrived, and how long the first missing
  one has been missing while later ones came in. Once that is well past the
  path's round trip, it and the next few missing are sent again on other
  sockets, and whichever copy comes first is kept. One socket stuck in loss
  recovery does not hold the others back.
- A socket that dies costs nothing: its pieces go again on the others, and
  the kharej opens a new socket in its place.
- Up to 16 MB per direction is in flight or waiting to be read, per tunnel
  connection.

## When it helps

| Path | Effect |
|---|---|
| Each connection throttled on its own | large: the sockets' limits add up |
| Packet loss | large: one socket's loss slows one socket, not the connection |
| Clean path | about the same |
| The link or the server is full | none: nothing goes past the line's capacity |

It costs more sockets: with a pool of 8 and 8 sockets each, the kharej keeps
64 connections open to the Iran server.

## Measured

MEASURED

The **Connection Test** runs TCP MUX + Stripe beside TCP MUX, so the two can
be compared on a real path.

---

<div dir="rtl">

## خلاصهٔ فارسی

با `speed = "stripe"` هر اتصال تونل روی چند سوکت TCP هم‌زمان می‌رود
(`stripe_conns`، پیش‌فرض ۸). بایت‌ها تکه‌تکه و شماره‌دار پخش می‌شوند و طرف دیگر
به ترتیب سرهمشان می‌کند. تکه‌ای که روی سوکتِ گیرکرده مانده، روی سوکت دیگری
دوباره فرستاده می‌شود. روی مسیری که هر اتصال را جدا محدود می‌کند یا loss دارد
کمک زیادی می‌کند. روی مسیر تمیز تقریباً فرقی ندارد. فقط TCP و TCP Mux (با هر
encryption به‌جز Tide). هر دو سرور باید یکسان باشند. موقع ساخت پرسیده می‌شود و
از Edit → Speed عوض می‌شود.

</div>

---
[← Back to the docs index](README.md)
