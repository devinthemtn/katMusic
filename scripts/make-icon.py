#!/usr/bin/env python3
"""Draws build/appicon.png (1024x1024): a music note over the mini bar on the
app's dark-to-accent gradient. Needs Pillow. Run: python3 scripts/make-icon.py"""
from pathlib import Path

from PIL import Image, ImageDraw, ImageFilter

S = 4  # supersampling factor for smooth edges
N = 1024 * S
ACCENT = (124, 156, 255)
DARK = (18, 18, 24)


def lerp(a, b, t):
    return tuple(int(a[i] + (b[i] - a[i]) * t) for i in range(3))


# diagonal gradient background
bg = Image.new("RGB", (N, N))
px = bg.load()
for y in range(0, N, S):
    for x in range(0, N, S):
        c = lerp((40, 44, 78), DARK, min(1, (x + y) / (2 * N) * 1.3))
        for dy in range(S):
            for dx in range(S):
                px[x + dx, y + dy] = c

# rounded-square mask with a margin, like modern app icons
mask = Image.new("L", (N, N), 0)
m = int(N * 0.06)
ImageDraw.Draw(mask).rounded_rectangle([m, m, N - m, N - m], radius=int(N * 0.2), fill=255)

icon = Image.new("RGBA", (N, N), (0, 0, 0, 0))
icon.paste(bg, mask=mask)
d = ImageDraw.Draw(icon)

def box(x0, y0, x1, y1):
    return [int(N * x0), int(N * y0), int(N * x1), int(N * y1)]

# beamed eighth notes
stem_w = 0.045
d.ellipse(box(0.26, 0.56, 0.43, 0.69), fill=ACCENT)           # left head
d.ellipse(box(0.53, 0.50, 0.70, 0.63), fill=ACCENT)           # right head
d.rectangle(box(0.43 - stem_w, 0.27, 0.43, 0.63), fill=ACCENT)  # left stem
d.rectangle(box(0.70 - stem_w, 0.21, 0.70, 0.57), fill=ACCENT)  # right stem
d.polygon([(N * (0.43 - stem_w), N * 0.27), (N * 0.70, N * 0.21),
           (N * 0.70, N * 0.30), (N * (0.43 - stem_w), N * 0.36)], fill=ACCENT)  # beam

# the mini bar: a translucent strip with a progress line, drawn on its own
# layer because ImageDraw replaces pixels rather than blending them
bar = Image.new("RGBA", (N, N), (0, 0, 0, 0))
b = ImageDraw.Draw(bar)
b.rounded_rectangle(box(0.20, 0.76, 0.80, 0.84), radius=int(N * 0.04), fill=(255, 255, 255, 40))
b.rounded_rectangle(box(0.56, 0.795, 0.76, 0.805), radius=int(N * 0.005), fill=(255, 255, 255, 70))
b.rounded_rectangle(box(0.24, 0.795, 0.56, 0.805), radius=int(N * 0.005), fill=ACCENT + (255,))
icon = Image.alpha_composite(icon, bar)

out = icon.filter(ImageFilter.SMOOTH).resize((1024, 1024), Image.LANCZOS)
dest = Path(__file__).resolve().parent.parent / "build" / "appicon.png"
out.save(dest)
print("wrote", dest)
