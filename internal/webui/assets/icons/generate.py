#!/usr/bin/env python3
"""Regenerate the PNG icons in this directory. Run by hand when the mark changes:

    python3 internal/webui/assets/icons/generate.py internal/webui/assets/icons

Rasterises the Backpack mark, a pack with a terminal prompt cut out of it.

The mark already exists as an SVG (internal/webui/handlers_app.go) and that is
what desktop browsers use. iOS ignores SVG for a home-screen icon, and Android's
maskable icons want a real bitmap with a safe zone, so the same artwork is drawn
here as signed distance fields and written out as PNG. No rasteriser is needed
on the machine and the geometry stays in one place: the numbers below are the
SVG's own path data.
"""
import math, struct, zlib

# --- the artwork, in the SVG's 100x100 coordinate space -----------------------
DOWN = 4.0                              # the SVG's translate(0 4)
HANDLE_W = 3.0                          # half of the handle's stroke-width:6
CUT_W = 3.75                            # half the width of the prompt cut-out
BODY = (19.0, 21.0, 81.0, 86.0)         # x0,y0,x1,y1
BODY_R = (19.0, 19.0, 19.0, 19.0)       # tl, tr, br, bl
CHEVRON = [(34.0, 43.0), (46.0, 54.0), (34.0, 65.0)]
BAR = [(52.0, 68.0), (67.0, 68.0)]
GROUND = (0x0b, 0x0b, 0x0d)
INK = (0xff, 0x6a, 0x2b)


def bezier(p0, p1, p2, p3, steps=48):
    out = []
    for i in range(steps + 1):
        t = i / steps
        u = 1 - t
        out.append(tuple(u*u*u*a + 3*u*u*t*b + 3*u*t*t*c + t*t*t*d
                         for a, b, c, d in zip(p0, p1, p2, p3)))
    return out


HANDLE = [(38.0, 22.0)] + bezier((38, 17), (38, 7), (62, 7), (62, 17)) + [(62.0, 22.0)]


def sd_segment(px, py, ax, ay, bx, by):
    vx, vy, wx, wy = bx - ax, by - ay, px - ax, py - ay
    d = vx * vx + vy * vy
    t = 0.0 if d == 0 else max(0.0, min(1.0, (wx * vx + wy * vy) / d))
    return math.hypot(wx - t * vx, wy - t * vy)


def sd_line(px, py, points):
    return min(sd_segment(px, py, *a, *b) for a, b in zip(points, points[1:]))


def sd_round_box(px, py, x0, y0, x1, y1, r):
    """Signed distance to a rounded rectangle; negative inside."""
    cx, cy = (x0 + x1) / 2, (y0 + y1) / 2
    hx, hy = (x1 - x0) / 2, (y1 - y0) / 2
    qx, qy = px - cx, py - cy
    rr = r[1] if qx > 0 else r[0]        # right pair vs left pair
    if qy > 0:
        rr = r[2] if qx > 0 else r[3]
    dx, dy = abs(qx) - hx + rr, abs(qy) - hy + rr
    outside = math.hypot(max(dx, 0.0), max(dy, 0.0))
    return outside + min(max(dx, dy), 0.0) - rr


def glyph_distance(x, y):
    """Distance to the mark: <=0 is ink."""
    y -= DOWN
    cut = min(sd_line(x, y, CHEVRON), sd_line(x, y, BAR)) - CUT_W
    body = max(sd_round_box(x, y, *BODY, BODY_R), -cut)
    return min(body, sd_line(x, y, HANDLE) - HANDLE_W)


def cover(d, px_per_unit):
    """SDF -> coverage, antialiased over one device pixel."""
    return max(0.0, min(1.0, 0.5 - d * px_per_unit))


def render(size, inset=0.0, rounded=True):
    """One icon. `inset` shrinks the artwork to leave a maskable safe zone."""
    scale = size / 100.0
    art = 1.0 - 2.0 * inset
    rows = []
    for py in range(size):
        row = bytearray([0])                        # PNG filter: none
        for px in range(size):
            # device pixel -> art space
            u = (px + 0.5) / size
            v = (py + 0.5) / size
            x = ((u - inset) / art) * 100.0
            y = ((v - inset) / art) * 100.0

            if rounded:
                bg = cover(sd_round_box(x, y, 0, 0, 100, 100, (23,) * 4), scale * art)
            else:
                bg = 1.0                            # maskable: the OS clips it
            if bg <= 0.0:
                row += b"\x00\x00\x00\x00"
                continue

            ink = cover(glyph_distance(x, y), scale * art)
            r, g, b = (c + (i - c) * ink for c, i in zip(GROUND, INK))
            row += bytes((int(r + 0.5), int(g + 0.5), int(b + 0.5), int(bg * 255 + 0.5)))
        rows.append(bytes(row))
    return png(size, size, b"".join(rows))


def png(w, h, raw):
    def chunk(tag, data):
        c = tag + data
        return struct.pack(">I", len(data)) + c + struct.pack(">I", zlib.crc32(c))
    return (b"\x89PNG\r\n\x1a\n"
            + chunk(b"IHDR", struct.pack(">IIBBBBB", w, h, 8, 6, 0, 0, 0))
            + chunk(b"IDAT", zlib.compress(raw, 9))
            + chunk(b"IEND", b""))


if __name__ == "__main__":
    import sys
    out = sys.argv[1].rstrip("/")
    for name, size, inset, rounded in [
        ("icon-192.png", 192, 0.0, True),
        ("icon-512.png", 512, 0.0, True),
        # Maskable: Android may crop to a circle, so the mark is pulled inside
        # the 80% safe zone and the background runs edge to edge.
        ("icon-maskable-512.png", 512, 0.14, False),
        # iOS composites its own rounding and shows no transparency.
        ("apple-touch-icon.png", 180, 0.0, False),
    ]:
        data = render(size, inset, rounded)
        open(f"{out}/{name}", "wb").write(data)
        print(f"{name:26} {size}x{size}  {len(data):6} bytes")
