#!/usr/bin/env python3
"""Turns terminal output with ANSI colour codes into an HTML fragment.

Reads the output on standard input and writes the fragment to standard output:
text with one <span style="..."> per run of one style. It understands what
arc prints: bold, dim, italic, underline, the 16 basic colours, the 256-colour
palette and 24-bit colour. Every other escape sequence is dropped. A carriage
return goes back to the start of the line, as it does in a terminal.
"""
import html
import re
import sys

# The 16 basic colours as a Tokyo Night terminal shows them.
BASIC = ("#15161e", "#f7768e", "#9ece6a", "#e0af68", "#7aa2f7", "#bb9af7", "#7dcfff", "#a9b1d6",
         "#414868", "#f7768e", "#9ece6a", "#e0af68", "#7aa2f7", "#bb9af7", "#7dcfff", "#c0caf5")
CUBE = (0, 95, 135, 175, 215, 255)
ESCAPE = re.compile(r"\x1b\[([0-9;]*)m|\x1b\[[0-9;?]*[A-Za-z]|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)|\x1b[()][A-Za-z0-9]|\x1b[=>]")
FLAGS = {1: ("bold", True), 2: ("dim", True), 3: ("italic", True), 4: ("underline", True),
         22: ("bold", False), 23: ("italic", False), 24: ("underline", False)}
CSS = {"bold": "font-weight:700", "dim": "opacity:.7", "italic": "font-style:italic", "underline": "text-decoration:underline"}


def palette(n):
    if n < 16:
        return BASIC[n]
    if n < 232:
        n -= 16
        return "#%02x%02x%02x" % (CUBE[n // 36], CUBE[n // 6 % 6], CUBE[n % 6])
    level = 8 + (n - 232) * 10
    return "#%02x%02x%02x" % (level, level, level)


def extended(codes, i):
    """Reads the colour after a 38 or 48 at codes[i]; returns it and the next index."""
    if codes[i + 1:i + 2] == [5] and i + 2 < len(codes):
        return palette(codes[i + 2]), i + 3
    if codes[i + 1:i + 2] == [2] and i + 4 < len(codes):
        return "#%02x%02x%02x" % tuple(codes[i + 2:i + 5]), i + 5
    return None, len(codes)


def apply(style, codes):
    style = dict(style)
    i = 0
    while i < len(codes):
        code = codes[i]
        step = 1
        if code == 0:
            style = {}
        elif code in FLAGS:
            name, on = FLAGS[code]
            style[name] = on
            if code == 22:
                style["dim"] = False
        elif code in (38, 48):
            colour, nxt = extended(codes, i)
            style["fg" if code == 38 else "bg"] = colour
            step = nxt - i
        elif code in (39, 49):
            style["fg" if code == 39 else "bg"] = None
        elif 30 <= code <= 37 or 90 <= code <= 97:
            style["fg"] = BASIC[code - 30 if code < 90 else code - 82]
        elif 40 <= code <= 47 or 100 <= code <= 107:
            style["bg"] = BASIC[code - 40 if code < 100 else code - 92]
        i += step
    return {key: value for key, value in style.items() if value}


def css(style):
    parts = [CSS[name] for name in CSS if style.get(name)]
    if style.get("fg"):
        parts.append("color:" + style["fg"])
    if style.get("bg"):
        parts.append("background:" + style["bg"])
    return ";".join(parts)


def cells(line, style):
    """Lays one line out as (character, css) cells, honouring carriage returns."""
    row, column, position = [], 0, 0
    for match in ESCAPE.finditer(line):
        column = put(row, column, line[position:match.start()], css(style))
        if match.group(1) is not None:
            style = apply(style, [int(code or 0) for code in match.group(1).split(";")])
        position = match.end()
    put(row, column, line[position:], css(style))
    return row, style


def put(row, column, text, look):
    for char in text:
        if char == "\r":
            column = 0
        elif char == "\b":
            column = max(column - 1, 0)
        elif char >= " ":
            row[column:column + 1] = [(char, look)]
            column += 1
    return column


def render(row):
    while row and row[-1] == (" ", ""):
        row.pop()
    out, i = [], 0
    while i < len(row):
        look, j = row[i][1], i
        while j < len(row) and row[j][1] == look:
            j += 1
        text = html.escape("".join(char for char, _ in row[i:j]), quote=False)
        out.append(f'<span style="{look}">{text}</span>' if look else text)
        i = j
    return "".join(out)


def convert(text):
    style, lines = {}, []
    for line in text.replace("\r\n", "\n").split("\n"):
        row, style = cells(line, style)
        lines.append(render(row))
    while lines and not lines[-1]:
        lines.pop()
    return "\n".join(lines) + "\n"


if __name__ == "__main__":
    sys.stdout.write(convert(sys.stdin.read()))
