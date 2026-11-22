"""Builds the Garret logo files from one geometry.

Run from the repo root: python assets/logo/make.py
Writes assets/logo/garret.svg (32 px and up), garret-small.svg (16 to 24 px),
garret-512.png, and internal/tray/garret.ico. Needs Pillow.

The mark: branches grow from one trunk to points that sit exactly on a normal
curve. Small sizes get their own drawing with fewer, thicker branches.
"""
import math
import os
from PIL import Image, ImageDraw

OUT = "assets/logo"
ICO = "internal/tray/garret.ico"
BLUE, WHITE, CURVE = "#1E3A8A", "#FFFFFF", "#8EA3DD"


def gauss_y(x, mu, sigma, base, top):
    return base - (base - top) * math.exp(-((x - mu) / sigma) ** 2 / 2)


def design(vb, rx, mu, sigma, base, top, half, offsets, root, foot, branch_w, trunk_w, dot_r, curve_w):
    nodes = [(mu + d, gauss_y(mu + d, mu, sigma, base, top)) for d in offsets]
    curve = None
    if curve_w:
        n = 60
        curve = [(mu - half + 2 * half * i / n, gauss_y(mu - half + 2 * half * i / n, mu, sigma, base, top)) for i in range(n + 1)]
    return dict(vb=vb, rx=rx, curve=curve, curve_w=curve_w, nodes=nodes, root=root, foot=foot,
                branch_w=branch_w, trunk_w=trunk_w, dot_r=dot_r)


LARGE = design(64, 14, 32, 10.5, 44.4, 16.4, 27, [-20, -13.5, -6.5, 0, 6.5, 13.5, 20],
               root=(32, 44.4), foot=(32, 57), branch_w=2.6, trunk_w=3.2, dot_r=2.7, curve_w=1.6)
SMALL = design(16, 3.5, 8, 2.9, 10.4, 2.2, 0, [-5.4, -3, 0, 3, 5.4],
               root=(8, 12.2), foot=(8, 14.8), branch_w=1.0, trunk_w=1.5, dot_r=1.1, curve_w=0)


def svg(d):
    vb = d["vb"]
    out = [f'<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {vb} {vb}">',
           f'  <rect width="{vb}" height="{vb}" rx="{d["rx"]}" fill="{BLUE}"/>']
    if d["curve"]:
        pts = " ".join(f"{x:.2f},{y:.2f}" for x, y in d["curve"])
        out.append(f'  <polyline points="{pts}" fill="none" stroke="{CURVE}" stroke-width="{d["curve_w"]}" stroke-linecap="round"/>')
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
            line(p, q, d["curve_w"], CURVE)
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
sizes = [16, 20, 24, 32, 40, 48]  # tray and window sizes up to 200% scaling
imgs = {n: png(SMALL if n <= 24 else LARGE, n) for n in sizes}
imgs[48].save(ICO, sizes=[(n, n) for n in sizes],
              append_images=[imgs[n] for n in sizes if n != 48], bitmap_format="bmp")
print("wrote", OUT, ICO)
