#!/usr/bin/env python3
"""Original Hex Dictate app icon: white microphone on green rounded
square, amber badge with Bengali অ (Bengali + English dictation).
Renders a 1024px master, then a multi-size .ico (16..256) and PNGs."""
import math
from PIL import Image, ImageDraw, ImageFont

S = 1024
img = Image.new("RGBA", (S, S), (0, 0, 0, 0))
d = ImageDraw.Draw(img)

# green gradient rounded square
top, bot = (16, 150, 92), (7, 92, 58)
grad = Image.new("RGBA", (S, S))
gd = ImageDraw.Draw(grad)
for y in range(S):
    t = y / S
    gd.line([(0, y), (S, y)], fill=tuple(int(top[i] + (bot[i] - top[i]) * t) for i in range(3)) + (255,))
mask = Image.new("L", (S, S), 0)
ImageDraw.Draw(mask).rounded_rectangle([8, 8, S - 8, S - 8], radius=210, fill=255)
img.paste(grad, (0, 0), mask)
d = ImageDraw.Draw(img)
d.rounded_rectangle([8, 8, S - 8, S - 8], radius=210, outline=(255, 255, 255, 70), width=6)

W = (255, 255, 255, 255)
cx = 470  # mic slightly left, badge bottom-right
# mic capsule
d.rounded_rectangle([cx - 118, 150, cx + 118, 560], radius=118, fill=W)
# capsule detail lines (green slits)
for yy in (265, 345, 425):
    d.rounded_rectangle([cx - 62, yy, cx + 62, yy + 26], radius=13, fill=(10, 115, 72, 255))
# cradle arc
d.arc([cx - 205, 330, cx + 205, 720], start=15, end=165, fill=W, width=52)
# stem + base
d.rounded_rectangle([cx - 27, 700, cx + 27, 810], radius=20, fill=W)
d.rounded_rectangle([cx - 140, 795, cx + 140, 852], radius=28, fill=W)
# sound arcs top-right of mic
for r, a in ((150, 255), (225, 170)):
    d.arc([cx + 60 - r, 300 - r, cx + 60 + r, 300 + r], start=-58, end=8,
          fill=(255, 255, 255, a), width=34)

# amber badge with অ
bx, by, br = 745, 745, 205
d.ellipse([bx - br, by - br, bx + br, by + br], fill=(245, 166, 35, 255),
          outline=(255, 255, 255, 255), width=18)
font = ImageFont.truetype("/usr/share/fonts/truetype/noto/NotoSansBengali-Bold.ttf", 300)
d.text((bx, by + 6), "অ", font=font, fill=(60, 38, 0, 255), anchor="mm")

img.save("icon-master.png")
sizes = [16, 32, 48, 64, 128, 256]
img.save("hex-dictate.ico", format="ICO", sizes=[(s, s) for s in sizes])
img.resize((256, 256), Image.LANCZOS).save("hex-dictate-icon.png")
# contact sheet preview: icon at several sizes on light + dark
sheet = Image.new("RGBA", (980, 420), (245, 245, 240, 255))
sd = ImageDraw.Draw(sheet)
sd.rectangle([490, 0, 980, 420], fill=(32, 34, 38, 255))
x = 30
for s in (256, 128, 64, 48, 32, 16):
    ic = img.resize((s, s), Image.LANCZOS)
    sheet.paste(ic, (x, 420 - 40 - s), ic)
    sheet.paste(ic, (x + 490, 420 - 40 - s), ic)
    x += s + 18 if s > 64 else s + 26
sheet.convert("RGB").save("hex-dictate-icon-preview.png")
print("icon written: hex-dictate.ico sizes", sizes)
