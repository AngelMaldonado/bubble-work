"""BubbleBar's images, all derived from one render (bubble-render.png).

    python3 -I desktop/macos/Assets/src/make.py \
        desktop/macos/Assets/src/bubble-render.png desktop/macos/Assets

Writes bubble-<state>.png (the menu-bar icon per state, recoloured from the
render so every state is the same object), bubble.png (notifications) and
AppIcon.png (the 1024 app icon on the macOS grid). The render is the brand orb
(frontend/public/favicon.svg colours) made with Codex's image tool in the finish
of frontend/public/i3d, 1024 px, transparent.
"""
import sys, math
from PIL import Image, ImageFilter, ImageDraw, ImageChops

src = Image.open(sys.argv[1]).convert("RGBA")
out = sys.argv[2]

def recolor(im, hue_shift=0.0, sat=1.0, val=1.0, alpha=1.0):
    r, g, b, a = im.split()
    h, s, v = Image.merge("RGB", (r, g, b)).convert("HSV").split()
    h = h.point(lambda x: int(x + hue_shift * 255 / 360) % 256)
    s = s.point(lambda x: max(0, min(255, int(x * sat))))
    v = v.point(lambda x: max(0, min(255, int(x * val))))
    rgb = Image.merge("HSV", (h, s, v)).convert("RGB")
    a = a.point(lambda x: int(x * alpha))
    return Image.merge("RGBA", (*rgb.split(), a))

# Traffic-light states, as the app's IconState: orange = working, red = needs
# you, green = calm, grey = no open bubbles, faded grey = offline.
states = {
    "hot": dict(),
    "rip": dict(hue_shift=-17, sat=1.05),
    "calm": dict(hue_shift=142, sat=0.85, val=0.9),
    "empty": dict(sat=0.05, val=0.8),
    "offline": dict(sat=0.0, val=0.55),
}
for name, kw in states.items():
    recolor(src, **kw).resize((128, 128), Image.LANCZOS).save(f"{out}/bubble-{name}.png", optimize=True)
recolor(src).resize((512, 512), Image.LANCZOS).save(f"{out}/bubble.png", optimize=True)

# App icon: macOS grid, 1024 canvas, an 824 squircle at 100 with the drop shadow
# macOS draws for its own icons, so it sits with the system's icons in the Dock.
def squircle(size, n=5.0, ss=4):
    S = size * ss
    m = Image.new("L", (S, S), 0)
    px = m.load()
    c = (S - 1) / 2
    for y in range(S):
        dy = abs((y - c) / c)
        t = (1 - dy ** n)
        if t <= 0: continue
        dx = t ** (1 / n) * c
        for x in range(int(c - dx), int(c + dx) + 1):
            px[x, y] = 255
    return m.resize((size, size), Image.LANCZOS)

def vgrad(size, top, bottom):
    g = Image.new("RGB", (1, 256))
    for i in range(256):
        t = i / 255
        g.putpixel((0, i), tuple(int(top[k] + (bottom[k] - top[k]) * t) for k in range(3)))
    return g.resize((size, size), Image.BICUBIC)

def radial(size, color, cx, cy, r, alpha):
    m = Image.new("L", (size, size), 0)
    ImageDraw.Draw(m).ellipse((cx - r, cy - r, cx + r, cy + r), fill=alpha)
    m = m.filter(ImageFilter.GaussianBlur(r * 0.45))
    layer = Image.new("RGBA", (size, size), color + (0,))
    layer.putalpha(m)
    return layer

mask = squircle(824)
def icon(name, top, bottom, glow_alpha, shadow_alpha, rim):
    tile = vgrad(824, top, bottom).convert("RGBA")
    tile.alpha_composite(radial(824, (255, 140, 80), 412, 470, 300, glow_alpha))
    # the bubble a little up and right, two small ones rising from the lower
    # left: bubbles floating up, not a lens on a square.
    def put(size, x, y, shadow_alpha, alpha=1.0):
        sh = Image.new("L", (824, 824), 0)
        w = size * 0.62
        cx, base = x + size / 2, y + size + size * 0.16
        ImageDraw.Draw(sh).ellipse((cx - w / 2, base - size * 0.05, cx + w / 2, base + size * 0.05), fill=shadow_alpha)
        sh = sh.filter(ImageFilter.GaussianBlur(max(4, size * 0.04)))
        shade = Image.new("RGBA", (824, 824), (20, 8, 4, 0)); shade.putalpha(sh)
        tile.alpha_composite(shade)
        tile.alpha_composite(recolor(src.resize((size, size), Image.LANCZOS), alpha=alpha), (int(x), int(y)))
    put(520, 210, 120, shadow_alpha)
    put(150, 92, 500, shadow_alpha // 2, 0.92)
    put(78, 200, 640, shadow_alpha // 3, 0.85)
    # a hairline rim so the tile edge reads on any wallpaper
    edge = ImageChops.subtract(mask, mask.filter(ImageFilter.MinFilter(5)))
    rim_l = Image.new("RGBA", (824, 824), rim[:3] + (0,)); rim_l.putalpha(edge.point(lambda x: x * rim[3] // 255))
    tile.alpha_composite(rim_l)
    tile.putalpha(ImageChops.multiply(tile.getchannel("A"), mask))
    canvas = Image.new("RGBA", (1024, 1024), (0, 0, 0, 0))
    ds = Image.new("L", (1024, 1024), 0); ds.paste(mask.point(lambda x: x * 0.5), (100, 112))
    ds = ds.filter(ImageFilter.GaussianBlur(14))
    drop = Image.new("RGBA", (1024, 1024), (0, 0, 0, 0)); drop.putalpha(ds)
    canvas.alpha_composite(drop)
    canvas.alpha_composite(tile, (100, 100))
    canvas.save(f"{out}/{name}.png", optimize=True)

# A dark tile: the orange glows on it, and it stands apart in the Dock.
icon("AppIcon", (44, 40, 58), (16, 15, 24), 70, 150, (255, 255, 255, 40))
