"""Generate a video-like frame with burnt-in subtitles (YouTube style).

Usage (Pillow, the Roboto variable font from Google Fonts):
    python3 make_video_subtitle.py subtitle_video_de.png Roboto[wdth,wght].ttf
    python3 make_video_subtitle.py subtitle_outline_de.png Roboto[wdth,wght].ttf outline

The optional style is box (default: YouTube's translucent box), outline (a
2 px black outline, no box: VLC, mpv, streaming services) or shadow (a drop
shadow only, no box: white text over a bright sky is then lost, a known
limit of the subtitles mode).

Made for the tests instead of a real video capture, which is not ours to
publish. The text is "Die Sonde misst seit Jahren winzige / Schwankungen im
Magnetfeld der Erde."

Background: an indoor/outdoor-looking scene made of blurred shapes, a bright
horizon line, sunlit texture and sensor noise; then the frame goes through a
JPEG round trip to get video-like compression artefacts. Rendered at 2x and
scaled down so the glyph edges are soft, as in a real video frame.
"""
import io
import random
import sys

from PIL import Image, ImageDraw, ImageFilter, ImageFont

random.seed(7)
OUT, FONT = sys.argv[1], sys.argv[2]
STYLE = sys.argv[3] if len(sys.argv) > 3 else "box"
W, H = 1008, 149
S = 2  # supersampling

img = Image.new("RGB", (W * S, H * S))
d = ImageDraw.Draw(img)

# Sky to wall gradient (top), floor (bottom).
for y in range(H * S):
    t = y / (H * S)
    if t < 0.55:
        c = (int(150 + 60 * t), int(170 + 50 * t), int(205 + 20 * t))
    else:
        c = (int(95 - 30 * t), int(85 - 25 * t), int(70 - 20 * t))
    d.line([(0, y), (W * S, y)], fill=c)

# A bright window, a dark jacket-like shape, a sunlit patch, a red object.
d.rectangle([60 * S, 5 * S, 230 * S, 70 * S], fill=(238, 240, 236))
d.ellipse([380 * S, 30 * S, 720 * S, 260 * S], fill=(32, 34, 38))
d.polygon([(760 * S, 0), (1008 * S, 0), (1008 * S, 60 * S), (820 * S, 80 * S)], fill=(225, 214, 170))
d.rectangle([880 * S, 95 * S, 990 * S, 140 * S], fill=(176, 40, 44))
# Bright horizon / handrail line across the frame.
d.line([(0, 82 * S), (W * S, 78 * S)], fill=(235, 235, 228), width=3 * S)

img = img.filter(ImageFilter.GaussianBlur(3 * S))

# Sunlit texture: small bright specks (gravel, leaves).
px = img.load()
for _ in range(9000):
    x, y = random.randrange(W * S), random.randrange(H * S)
    v = random.randint(150, 250)
    px[x, y] = (v, v, max(0, v - 10))
img = img.filter(ImageFilter.GaussianBlur(0.6 * S))

# Subtitles: white text on per-line translucent black boxes.
font = ImageFont.truetype(FONT, 34 * S)
try:
    font.set_variation_by_name("Regular")
except Exception:
    pass
over = Image.new("RGBA", img.size, (0, 0, 0, 0))
od = ImageDraw.Draw(over)
lines = ["Die Sonde misst seit Jahren winzige", "Schwankungen im Magnetfeld der Erde."]
y = 22 * S
for line in lines:
    w = od.textlength(line, font=font)
    x = (W * S - w) / 2
    asc, desc = font.getmetrics()
    if STYLE == "outline":
        od.text((x, y), line, font=font, fill=(255, 255, 255, 255), stroke_width=2 * S, stroke_fill=(0, 0, 0, 255))
    elif STYLE == "shadow":
        od.text((x + 3 * S, y + 3 * S), line, font=font, fill=(0, 0, 0, 200))
        od.text((x, y), line, font=font, fill=(255, 255, 255, 255))
    else:
        od.rectangle([x - 10 * S, y - 4 * S, x + w + 10 * S, y + asc + desc + 2 * S], fill=(8, 8, 8, 185))
        od.text((x, y), line, font=font, fill=(255, 255, 255, 255))
    y += asc + desc + 8 * S
img = Image.alpha_composite(img.convert("RGBA"), over).convert("RGB")

# Back to video size, light sensor noise, JPEG round trip.
img = img.resize((W, H), Image.LANCZOS)
px = img.load()
for yy in range(H):
    for xx in range(W):
        r, g, b = px[xx, yy]
        n = random.randint(-6, 6)
        px[xx, yy] = (max(0, min(255, r + n)), max(0, min(255, g + n)), max(0, min(255, b + n)))
buf = io.BytesIO()
img.save(buf, "JPEG", quality=72)
Image.open(io.BytesIO(buf.getvalue())).convert("RGB").save(OUT, optimize=True)
