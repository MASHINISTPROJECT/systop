#!/usr/bin/env python3
"""Turn `systop --dump` ANSI output into a PNG and an HTML preview.

    COLUMNS=140 LINES=40 SYSTOP_DUMP_ANSI=1 ./systop --dump > frame.ansi
    python3 tools/ansi_preview.py frame.ansi out.png out.html
"""
import html
import sys

from PIL import Image, ImageDraw, ImageFont

# A btop-ish palette for the SGR codes systop emits.
FG = {
    "31": "#ff6b6b", "32": "#5fd75f", "33": "#ffd75f", "34": "#6b9fff",
    "35": "#d18cff", "36": "#4fd6e0", "37": "#e6e6e6", "90": "#9a9a9a",
    "38;5;208": "#ff9f43", "38;5;238": "#555555",
}
BG = {
    "41": "#7a1f1f", "42": "#1f5f1f", "43": "#5f4f1f", "44": "#1f3a7a",
    "45": "#4a1f6a", "46": "#1f5f66", "47": "#6a6a6a", "100": "#3a3a3a",
    "48;5;208": "#6a3d00", "48;5;238": "#2a2a2a",
}
DEFAULT_FG = "#c8c8c8"
DEFAULT_BG = "#101014"

BOLD_FG = {
    "#ff6b6b": "#ff9494", "#5fd75f": "#8dff8d", "#ffd75f": "#ffe89a",
    "#6b9fff": "#9cc0ff", "#d18cff": "#e8bbff", "#4fd6e0": "#8ff0f5",
    "#e6e6e6": "#ffffff", "#9a9a9a": "#c0c0c0", "#ff9f43": "#ffc07a",
    "#555555": "#7a7a7a", DEFAULT_FG: "#ffffff",
}


def parse(data):
    """Return a list of rows, each a list of (ch, fg, bg, bold)."""
    rows = []
    row = []
    fg, bg, bold = DEFAULT_FG, DEFAULT_BG, False
    i = 0
    while i < len(data):
        ch = data[i]
        if ch == "\x1b":
            j = i + 1
            if j < len(data) and data[j] == "[":
                k = j + 1
                while k < len(data) and not data[k].isalpha():
                    k += 1
                cmd = data[k] if k < len(data) else ""
                arg = data[j + 1:k]
                if cmd == "H":
                    # absolute cursor position: <row>;<col>H
                    parts = arg.split(";")
                    new_row = int(parts[0]) - 1
                    while len(rows) <= new_row:
                        rows.append([])
                    row = rows[new_row]
                elif cmd == "m":
                    if arg in ("", "0"):
                        fg, bg, bold = DEFAULT_FG, DEFAULT_BG, False
                    else:
                        codes = arg.split(";")
                        n = 0
                        while n < len(codes):
                            c = codes[n]
                            if c == "1":
                                bold = True
                            elif c.startswith("38;5;"):
                                fg = FG.get(";".join(codes[n:n + 3]), fg)
                                n += 2
                            elif c.startswith("48;5;"):
                                bg = BG.get(";".join(codes[n:n + 3]), bg)
                                n += 2
                            elif "30" <= c <= "37" or "90" <= c <= "97" or c == "39":
                                fg = FG.get(c, DEFAULT_FG) if c != "39" else DEFAULT_FG
                            elif "40" <= c <= "47" or "100" <= c <= "107" or c == "49":
                                bg = BG.get(c, DEFAULT_BG) if c != "49" else DEFAULT_BG
                            n += 1
                i = k + 1
                continue
            i += 2
            continue
        if ch == "\n":
            rows.append([]) if not rows or rows[-1] else None
            row = rows[-1] if rows else row
            i += 1
            continue
        if ch in "\x00\r":
            i += 1
            continue
        row.append((ch, fg, bg, bold))
        i += 1
    rows = [r for r in rows if r]
    width = max((len(r) for r in rows), default=0)
    for r in rows:
        while len(r) < width:
            r.append((" ", DEFAULT_FG, DEFAULT_BG, False))
    return rows


def render_png(rows, path, scale=2):
    cw, chh = 9 * scale, 18 * scale
    w, h = len(rows[0]) * cw, len(rows) * chh
    img = Image.new("RGB", (w, h), DEFAULT_BG)
    d = ImageDraw.Draw(img)
    font = ImageFont.truetype("/usr/share/fonts/truetype/dejavu/DejaVuSansMono.ttf", 15 * scale)
    font_b = ImageFont.truetype("/usr/share/fonts/truetype/dejavu/DejaVuSansMono-Bold.ttf", 15 * scale)
    for y, r in enumerate(rows):
        for x, (ch, fg, bg, bold) in enumerate(r):
            if bg != DEFAULT_BG:
                d.rectangle([x * cw, y * chh, (x + 1) * cw - 1, (y + 1) * chh - 1], fill=bg)
            if ch != " ":
                color = BOLD_FG.get(fg, fg) if bold else fg
                d.text((x * cw, y * chh + scale), ch, font=font_b if bold else font, fill=color)
    img.save(path)


def render_html(rows, path):
    out = [
        "<!doctype html><meta charset=utf-8>",
        "<title>systop layout</title>",
        "<body style='margin:0;background:#101014'>",
        "<pre style='margin:0;padding:12px;font:14px/1.15 \"DejaVu Sans Mono\",monospace;"
        "color:#c8c8c8;white-space:pre'>",
    ]
    for r in rows:
        line = []
        cur = None
        for ch, fg, bg, bold in r:
            style = (BOLD_FG.get(fg, fg) if bold else fg, bg)
            if style != cur:
                if cur is not None:
                    line.append("</span>")
                fgcss = style[0]
                bgcss = "" if style[1] == DEFAULT_BG else "background:" + style[1] + ";"
                line.append("<span style='color:%s;%s'>" % (fgcss, bgcss))
                cur = style
            line.append(html.escape(ch))
        line.append("</span>\n")
        out.append("".join(line))
    out.append("</pre></body>")
    open(path, "w").write("".join(out))


def main():
    data = open(sys.argv[1], encoding="utf-8").read()
    rows = parse(data)
    render_png(rows, sys.argv[2])
    if len(sys.argv) > 3:
        render_html(rows, sys.argv[3])
    print("rows=%d cols=%d" % (len(rows), len(rows[0])))


main()
