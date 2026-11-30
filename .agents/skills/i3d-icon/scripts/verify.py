#!/usr/bin/env python3
"""Checks 3D icons against the app's pattern (frontend/public/i3d).

    python3 -I verify.py <dir-or-png>... [--loose]

Every icon is `<name>-<variant>.png` with the variants clay, color and tint,
and each file must be:

- a 128x128 RGBA PNG with a fully transparent border (no leftover background);
- one object, filling 70-96% of the canvas by its longer side, centred;
- clay: light, nearly colourless (white-grey clay);
- color: the brand gradient, aqua-green to blue;
- tint: natural colours, so not a copy of the clay one.

Exit 0 when everything passes, 1 otherwise. Warnings (a missing variant, a
borderline colour) fail only without --loose. Needs Pillow.
"""
import colorsys
import os
import sys
from collections import defaultdict

from PIL import Image

SIZE = 128
VARIANTS = ("clay", "color", "tint")


def stats(im):
    """Opaque pixels' mean saturation, value and the share in the brand hues."""
    px = [p for p in im.getdata() if p[3] > 200]
    if not px:
        return 0.0, 0.0, 0.0, 0
    sat = val = 0.0
    brand = colourful = 0
    for r, g, b, _ in px:
        h, s, v = colorsys.rgb_to_hsv(r / 255, g / 255, b / 255)
        sat += s
        val += v
        if s > 0.25:
            colourful += 1
            if 0.40 <= h <= 0.67:  # aqua-green (~145°) to blue (~240°)
                brand += 1
    n = len(px)
    return sat / n, val / n, (brand / colourful if colourful else 0.0), n


def check(path):
    """(errors, warnings) for one file."""
    errors, warnings = [], []
    try:
        im = Image.open(path)
    except Exception as e:  # noqa: BLE001 - any unreadable file is an error
        return [f"not an image: {e}"], []
    if im.format != "PNG":
        errors.append(f"format {im.format}, want PNG")
    if im.size != (SIZE, SIZE):
        errors.append(f"size {im.size[0]}x{im.size[1]}, want {SIZE}x{SIZE}")
    if im.mode != "RGBA":
        errors.append(f"mode {im.mode}, want RGBA (transparency)")
        im = im.convert("RGBA")
    if errors:
        return errors, warnings

    a = im.getchannel("A")
    w, h = im.size
    border = [a.getpixel((x, y)) for x in range(w) for y in (0, 1, h - 2, h - 1)]
    border += [a.getpixel((x, y)) for y in range(h) for x in (0, 1, w - 2, w - 1)]
    if max(border) > 8:
        errors.append("the border is not transparent: a background was left behind")

    box = a.point(lambda v: 255 if v > 24 else 0).getbbox()
    if not box:
        return errors + ["empty: nothing is drawn"], warnings
    bw, bh = box[2] - box[0], box[3] - box[1]
    fill = max(bw, bh) / SIZE
    if not 0.70 <= fill <= 0.96:
        errors.append(f"fills {fill:.0%} by its longer side, want 70-96% (about 86%)")
    cx, cy = (box[0] + box[2]) / 2, (box[1] + box[3]) / 2
    if abs(cx - SIZE / 2) > 10 or abs(cy - SIZE / 2) > 10:
        errors.append(f"off centre: its box's centre is at ({cx:.0f}, {cy:.0f}), want near (64, 64)")

    sat, val, brand, n = stats(im)
    if n < SIZE * SIZE * 0.12:
        warnings.append(f"only {n} opaque pixels: is it too thin or too faint?")
    variant = os.path.basename(path).rsplit("-", 1)[-1].removesuffix(".png")
    if variant == "clay":
        if sat > 0.12:
            errors.append(f"clay is coloured (saturation {sat:.2f}, want under 0.12)")
        if val < 0.55:
            warnings.append(f"clay looks dark (value {val:.2f}); it is a light white-grey clay")
    elif variant == "color":
        if sat < 0.30:
            errors.append(f"color is too grey (saturation {sat:.2f}): it is the brand gradient")
        elif brand < 0.60:
            warnings.append(f"color is {brand:.0%} in the aqua-to-blue range; the brand gradient is aqua-green to blue")
    elif variant == "tint":
        if sat < 0.06:
            warnings.append(f"tint is nearly colourless (saturation {sat:.2f}): natural colours, not clay")
    else:
        errors.append(f"unknown variant {variant!r}: the name ends in -clay, -color or -tint")
    return errors, warnings


def main(argv):
    loose = "--loose" in argv
    targets = [a for a in argv if a != "--loose"]
    if not targets:
        print(__doc__)
        return 2
    files = []
    for t in targets:
        if os.path.isdir(t):
            files += sorted(os.path.join(t, f) for f in os.listdir(t) if f.endswith(".png"))
        else:
            files.append(t)
    if not files:
        print("no PNG files found")
        return 1

    names = defaultdict(set)
    failed = warned = 0
    for f in files:
        base = os.path.basename(f).removesuffix(".png")
        if "-" in base:
            name, variant = base.rsplit("-", 1)
            names[name].add(variant)
        errors, warnings = check(f)
        mark = "FAIL" if errors else ("warn" if warnings else "ok  ")
        print(f"{mark}  {os.path.basename(f)}")
        for e in errors:
            print(f"        ✗ {e}")
        for w in warnings:
            print(f"        ! {w}")
        failed += bool(errors)
        warned += bool(warnings) and not errors
    for name, have in sorted(names.items()):
        missing = [v for v in VARIANTS if v not in have]
        if missing:
            print(f"warn  {name}: missing {', '.join(missing)} (every icon comes in clay, color and tint)")
            warned += 1
    print(f"\n{len(files)} files · {failed} failed · {warned} with warnings")
    return 1 if failed or (warned and not loose) else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
