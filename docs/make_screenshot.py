#!/usr/bin/env python3
"""Render a captured systop TUI frame (raw pty bytes) into a PNG image.

Usage: python3 docs/make_screenshot.py frame.raw out.png [cols] [rows] [title]

Requires pyte and Pillow. Documentation helper only: the systop binary itself
has no Python dependency.
"""
import sys

import pyte
from PIL import Image, ImageDraw, ImageFont

FONT = "/usr/share/fonts/truetype/dejavu/DejaVuSansMono.ttf"
FONT_BOLD = "/usr/share/fonts/truetype/dejavu/DejaVuSansMono-Bold.ttf"

BG = (14, 17, 23)
FG = (205, 210, 220)
DIM = (130, 138, 150)
TITLEBAR = 26
PAD = 18

BASE = {
    "default": FG,
    "black": (40, 44, 52),
    "red": (232, 96, 96),
    "green": (98, 214, 130),
    "yellow": (226, 192, 112),
    "blue": (86, 130, 214),
    "magenta": (198, 120, 221),
    "cyan": (86, 190, 214),
    "white": (238, 242, 248),
    "brightblack": (108, 116, 130),
    "brightred": (255, 120, 120),
    "brightgreen": (130, 230, 155),
    "brightyellow": (245, 214, 140),
    "brightblue": (120, 160, 240),
    "brightmagenta": (220, 150, 240),
    "brightcyan": (120, 215, 235),
    "brightwhite": (250, 252, 255),
    "brown": (200, 150, 60),
}

# 256-color entries systop uses (colOrange=208, colDarkGray=238).
XTERM = {
    "208": (255, 145, 60),
    "238": (58, 64, 78),
    "208m": (255, 145, 60),
}


BLOCK_LEVELS = {"█": 8, "▇": 7, "▆": 6, "▅": 5, "▄": 4, "▃": 3, "▂": 2, "▁": 1}


def color_of(name, default):
    if name in BASE:
        return BASE[name]
    if name in XTERM:
        return XTERM[name]
    hexname = str(name).rstrip("m")
    if len(hexname) == 6:  # pyte reports true 256-colours as "rrggbb"
        try:
            return tuple(int(hexname[i:i + 2], 16) for i in (0, 2, 4))
        except ValueError:
            pass
    try:  # generic 256-color index
        idx = int(hexname)
        if 16 <= idx <= 231:
            idx -= 16
            r, g, b = idx // 36, (idx % 36) // 6, idx % 6
            return tuple(40 + v * 40 for v in (r, g, b))
    except (TypeError, ValueError):
        pass
    return default


def last_frame(raw: bytes, rows: int) -> bytes:
    """Newest complete frame: systop ends every frame with ESC[J."""
    parts = [p for p in raw.split(b"\x1b[1;1H") if p]
    for part in reversed(parts):
        if b"\x1b[J" in part and part.count(b"\x1b[") >= rows:
            return b"\x1b[1;1H" + part
    return b"\x1b[1;1H" + parts[-1] if parts else raw


def render(raw: bytes, out: str, cols: int, rows: int, title: str) -> None:
    screen = pyte.Screen(cols, rows)
    pyte.ByteStream(screen).feed(last_frame(raw, rows))

    font = ImageFont.truetype(FONT, 15)
    font_bold = ImageFont.truetype(FONT_BOLD, 15)
    title_font = ImageFont.truetype(FONT_BOLD, 12)

    cw = font.getlength("M")
    ch = 18
    width = int(cols * cw + PAD * 2)
    height = int(rows * ch + PAD * 2 + TITLEBAR)
    img = Image.new("RGB", (width, height), BG)
    d = ImageDraw.Draw(img)

    d.rounded_rectangle([0, 0, width - 1, height - 1], radius=10, outline=(38, 44, 58))
    for i, col in enumerate([(255, 95, 86), (255, 189, 46), (39, 201, 63)]):
        cx = 18 + i * 18
        d.ellipse([cx - 5, 8, cx + 5, 18], fill=col)
    d.text((width // 2 - len(title) * 3.4, 6), title, font=title_font, fill=DIM)

    top = PAD + TITLEBAR
    for y in range(rows):
        for x in range(cols):
            cell = screen.buffer[y][x]
            char = cell.data if cell.data else " "
            fg = color_of(cell.fg, FG)
            bg = None if cell.bg == "default" else color_of(cell.bg, None)
            if cell.reverse:
                fg, bg = BG, (185, 195, 210)
            if cell.bold:
                fg = tuple(min(255, c + 22) for c in fg)
            px = PAD + x * cw
            py = top + y * ch
            if bg:
                d.rectangle([px, py, px + cw, py + ch], fill=bg)
            if char in BLOCK_LEVELS:
                # Draw block glyphs as exact rectangles: bars and graphs stay
                # crisp regardless of font metrics.
                hh = ch * BLOCK_LEVELS[char] / 8
                d.rectangle([px, py + ch - hh, px + cw - 0.5, py + ch], fill=fg)
            elif char != " ":
                d.text((px, py), char, font=font_bold if cell.bold else font, fill=fg)
    img.save(out)
    print(f"wrote {out} ({img.width}x{img.height})")


if __name__ == "__main__":
    if len(sys.argv) < 3:
        sys.exit(__doc__)
    cols = int(sys.argv[3]) if len(sys.argv) > 3 else 140
    rows = int(sys.argv[4]) if len(sys.argv) > 4 else 40
    title = sys.argv[5] if len(sys.argv) > 5 else "systop — system monitor"
    render(open(sys.argv[1], "rb").read(), sys.argv[2], cols, rows, title)
