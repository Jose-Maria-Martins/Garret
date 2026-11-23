"""Builds the Garret logo files from one geometry.

Run from the repo root: python assets/logo/make.py
Writes assets/logo/garret.svg (the round-1 drawing, used from 40 px up), garret-small.svg
(the 16 px drawing; 20 to 36 px follow the same pixel rules), garret-512.png, garret-256.png
(exe icon frame), and internal/tray/garret.ico. Needs Pillow. After a logo change, also run
go run ./cmd/winres to rebuild the exe resource.

The mark: branches grow from one trunk to dots on a faint bell curve. Small sizes
get their own pixel-snapped drawing with fewer branches and no curve.
"""
import math
import os
from PIL import Image, ImageDraw

OUT = "assets/logo"
ICO = "internal/tray/garret.ico"
BLUE, WHITE = "#1E3A8A", "#FFFFFF"
CURVE = "#8393BF"  # white at 45% opacity over BLUE


def bezier(p0, p1, p2, p3, n=30):
    pts = []
    for i in range(n + 1):
        t = i / n
        u = 1 - t
        pts.append(tuple(u**3 * a + 3 * u * u * t * b + 3 * u * t * t * c + t**3 * d
                         for a, b, c, d in zip(p0, p1, p2, p3)))
    return pts


# The round-1 drawing the user picked (garret_logo_concepts_v2, 22 Nov), exact
# coordinates moved from its 120 px tile at (40, 40) to the origin.
def _o(x, y):
    return (x - 40, y - 40)


LARGE = dict(vb=120, rx=24, curve_w=1.5, curve_opacity=0.45,
             curve=bezier(_o(52, 122), _o(80, 122), _o(86, 70), _o(100, 70))
             + bezier(_o(100, 70), _o(114, 70), _o(120, 122), _o(148, 122))[1:],
             nodes=[_o(64, 114), _o(76, 98), _o(88, 80), _o(100, 71), _o(112, 80), _o(124, 98), _o(136, 114)],
             root=_o(100, 126), foot=_o(100, 148), branch_w=3.5, trunk_w=3.5, dot_r=4.5)


def pixel_design(n):
    """The round-1 drawing for one small size, snapped to the pixel grid.

    Every point of LARGE is scaled to n pixels and moved to a pixel centre, so the
    1 px trunk and centre branch and the 3 px dots land on whole pixels and stay
    sharp. Only the slanted branches are anti-aliased. Fewer branches at small
    sizes, evenly spread along the same line of dots: three below 24 px, five
    below 32 px. The faint curve is left out.
    """
    s = n / LARGE["vb"]
    snap = lambda v: math.floor(v * s) + 0.5
    cx = snap(60)
    dots = sorted(LARGE["nodes"])
    if n < 32:
        xs = [30, 60, 90] if n < 24 else [24, 42, 60, 78, 96]
        dots = [(x, _along(dots, x)) for x in xs]
    nodes = [(cx + round((x - 60) * s), snap(y)) for x, y in dots]
    return dict(vb=n, rx=round(n * 0.2), curve=None, curve_w=0, nodes=nodes,
                root=(cx, snap(86)), foot=(cx, snap(108)),
                branch_w=1.0, trunk_w=1.0, dot_r=1.5)


def _along(points, x):
    """y on the polyline through the dots, at x."""
    for (x1, y1), (x2, y2) in zip(points, points[1:]):
        if x1 <= x <= x2:
            return y1 + (y2 - y1) * (x - x1) / (x2 - x1)
    raise ValueError(x)


SMALL = pixel_design(16)


def svg(d):
    vb = d["vb"]
    out = [f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {vb} {vb}">',
           f'  <rect width="{vb}" height="{vb}" rx="{d["rx"]}" fill="{BLUE}"/>']
    if d["curve"]:
        out.append(f'  <path d="M12 82 C 40 82, 46 30, 60 30 C 74 30, 80 82, 108 82" fill="none" '
                   f'stroke="{WHITE}" stroke-opacity="{d["curve_opacity"]}" stroke-width="{d["curve_w"]}"/>')
    rx, ry = d["root"]
    paths = " ".join(f"M{rx},{ry} L{x:.2f},{y:.2f}" for x, y in d["nodes"])
    out.append(f'  <path d="{paths}" stroke="{WHITE}" stroke-width="{d["branch_w"]}" stroke-linecap="round" fill="none"/>')
    fx, fy = d["foot"]
    out.append(f'  <path d="M{rx},{ry} L{fx},{fy}" stroke="{WHITE}" stroke-width="{d["trunk_w"]}" stroke-linecap="round"/>')
    for x, y in d["nodes"]:
        out.append(f'  <circle cx="{x:.2f}" cy="{y:.2f}" r="{d["dot_r"]}" fill="{WHITE}"/>')
    out.append("</svg>\n")
    return "\n".join(out)


def png(d, size, ss=16):
    s = size * ss / d["vb"]
    img = Image.new("RGBA", (size * ss, size * ss), (0, 0, 0, 0))
    g = ImageDraw.Draw(img)

    def line(p, q, w, color):
        (x1, y1), (x2, y2) = p, q
        g.line([(x1 * s, y1 * s), (x2 * s, y2 * s)], fill=color, width=max(1, round(w * s)))
        for x, y in (p, q):
            dot((x, y), w / 2, color)

    def dot(c, r, color):
        x, y = c
        g.ellipse([(x - r) * s, (y - r) * s, (x + r) * s, (y + r) * s], fill=color)

    g.rounded_rectangle([0, 0, size * ss - 1, size * ss - 1], radius=d["rx"] * s, fill=BLUE)
    if d["curve"]:
        pts = d["curve"]
        for p, q in zip(pts, pts[1:]):
            line(p, q, d["curve_w"], CURVE)  # white at 45% over the blue
    for n in d["nodes"]:
        line(d["root"], n, d["branch_w"], WHITE)
    line(d["root"], d["foot"], d["trunk_w"], WHITE)
    for n in d["nodes"]:
        dot(n, d["dot_r"], WHITE)
    return img.resize((size, size), Image.LANCZOS)


os.makedirs(OUT, exist_ok=True)
with open(os.path.join(OUT, "garret.svg"), "w", newline="\n") as f:
    f.write(svg(LARGE))
with open(os.path.join(OUT, "garret-small.svg"), "w", newline="\n") as f:
    f.write(svg(SMALL))
png(LARGE, 512).save(os.path.join(OUT, "garret-512.png"))
# The 256 px frame for the exe icon (cmd/winres). Not in the tray .ico.
png(LARGE, 256).save(os.path.join(OUT, "garret-256.png"))
# Small-icon sizes for display scales 100, 125, 150, 175, 200, 225, 250 and 300%.
# Windows shrinks the next larger picture when its exact size is missing, which blurs it.
sizes = [16, 20, 24, 28, 32, 36, 40, 48]
imgs = {n: png(pixel_design(n), n) if n <= 36 else png(LARGE, n) for n in sizes}
imgs[48].save(ICO, sizes=[(n, n) for n in sizes],
              append_images=[imgs[n] for n in sizes if n != 48], bitmap_format="bmp")
print("wrote", OUT, ICO)
