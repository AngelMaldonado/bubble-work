#!/usr/bin/env python3
"""A contact sheet of icons, to judge a new set by eye beside the old one.

    python3 -I sheet.py <out.png> <dir-or-png>... [--with name,name...]

One column per icon name, one row per variant (clay, color, tint), drawn twice:
on the app's light background and on its dark one. `--with` adds existing
icons from frontend/public/i3d as neighbours, so the new ones are compared
with the family they join. Read the PNG it writes with your image viewer.
Needs Pillow.
"""
import os
import subprocess
import sys

from PIL import Image, ImageDraw

VARIANTS = ("clay", "color", "tint")
CELL, PAD, LABEL = 96, 10, 14
LIGHT, DARK = (238, 240, 244, 255), (24, 27, 34, 255)


def i3d_dir():
    root = subprocess.run(["git", "rev-parse", "--show-toplevel"], capture_output=True, text=True).stdout.strip()
    return os.path.join(root or ".", "frontend", "public", "i3d")


def collect(targets):
    """name -> {variant: path}, in the order met."""
    out = {}
    for t in targets:
        files = sorted(os.path.join(t, f) for f in os.listdir(t)) if os.path.isdir(t) else [t]
        for f in files:
            base = os.path.basename(f)
            if not base.endswith(".png") or "-" not in base:
                continue
            name, variant = base.removesuffix(".png").rsplit("-", 1)
            out.setdefault(name, {})[variant] = f
    return out


def main(argv):
    if len(argv) < 2:
        print(__doc__)
        return 2
    out, rest = argv[0], argv[1:]
    neighbours = []
    if "--with" in rest:
        i = rest.index("--with")
        neighbours = [n for n in rest[i + 1].split(",") if n] if i + 1 < len(rest) else []
        rest = rest[:i] + rest[i + 2:]
    icons = collect(rest)
    old = collect([os.path.join(i3d_dir(), f"{n}-{v}.png") for n in neighbours for v in VARIANTS
                   if os.path.exists(os.path.join(i3d_dir(), f"{n}-{v}.png"))])
    names = list(old) + [n for n in icons if n not in old]
    paths = {**old, **icons}
    if not names:
        print("no icons found")
        return 1

    cols, rows = len(names), len(VARIANTS)
    band_h = PAD + rows * (CELL + PAD)
    w = PAD + cols * (CELL + PAD)
    h = LABEL + 2 * band_h
    sheet = Image.new("RGBA", (w, h), LIGHT)
    draw = ImageDraw.Draw(sheet)
    draw.rectangle([0, LABEL + band_h, w, h], fill=DARK)
    for c, name in enumerate(names):
        x = PAD + c * (CELL + PAD)
        tag = name + (" (old)" if name in old and name not in icons else "")
        draw.text((x, 1), tag[:16], fill=(90, 90, 100, 255))
        for band in range(2):
            for r, v in enumerate(VARIANTS):
                y = LABEL + band * band_h + PAD + r * (CELL + PAD)
                p = paths[name].get(v)
                if p:
                    im = Image.open(p).convert("RGBA").resize((CELL, CELL), Image.LANCZOS)
                    sheet.alpha_composite(im, (x, y))
                else:
                    draw.rectangle([x, y, x + CELL, y + CELL], outline=(220, 60, 60, 255))
                    draw.text((x + 6, y + 6), f"no {v}", fill=(220, 60, 60, 255))
    sheet.save(out)
    print(f"{out}: {cols} icons x {rows} variants, light and dark")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
