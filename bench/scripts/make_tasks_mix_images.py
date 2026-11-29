#!/usr/bin/env python3
# SPDX-License-Identifier: AGPL-3.0-or-later
# Copyright (C) 2026 Rainer Sestig und Mitwirkende.
"""Erzeugt bench/tasks-mix-images-draft.jsonl: mehrteilige Aufgaben mit Bildern
(Hypothese 2, Abdeckung). Die Bilder entstehen hier mit bekannten Werten und
stehen eingebettet (Base64) in der Aufgabendatei, damit die Prüfsumme sie
abdeckt. Jeder Teil wird gegen eine Musterlösung geprüft.

Aufruf (Pillow und die Schrift DejaVu Sans nötig):
    python3 bench/scripts/make_tasks_mix_images.py bench/tasks-mix-images-draft.jsonl
"""
import base64
import datetime
import io
import json
import math
import re
import sys

from PIL import Image, ImageDraw, ImageFont

FONT = "/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf"
BOLD = "/usr/share/fonts/truetype/dejavu/DejaVuSans-Bold.ttf"


def font(size, bold=False):
    return ImageFont.truetype(BOLD if bold else FONT, size)


def png(img):
    buf = io.BytesIO()
    img.save(buf, "PNG", optimize=True)
    return {"mime": "image/png", "data": base64.b64encode(buf.getvalue()).decode()}


def canvas(w=800, h=500):
    img = Image.new("RGB", (w, h), "white")
    return img, ImageDraw.Draw(img)


def bar_chart(title, labels, values, unit):
    img, d = canvas()
    d.text((40, 20), title, font=font(26, True), fill="black")
    x0, y0, y1, bw = 90, 440, 110, 90
    top = max(values)
    d.line((x0 - 10, y0, 760, y0), fill="black", width=2)
    for i, (lab, v) in enumerate(zip(labels, values)):
        x = x0 + i * 130
        h = (y0 - y1) * v / top
        d.rectangle((x, y0 - h, x + bw, y0), fill="#3b6fb6")
        d.text((x + bw / 2, y0 - h - 8), f"{v:g}", font=font(22, True), fill="black", anchor="ms")
        d.text((x + bw / 2, y0 + 28), lab, font=font(22), fill="black", anchor="ms")
    d.text((40, 470), unit, font=font(16), fill="#444")
    return png(img)


def table(title, header, rows):
    img, d = canvas(800, 120 + 60 * (len(rows) + 1))
    d.text((40, 20), title, font=font(26, True), fill="black")
    cols = [40, 330, 490]
    y = 80
    for r, row in enumerate([header] + rows):
        for c, cell in enumerate(row):
            d.text((cols[c] + 10, y + 16), str(cell), font=font(22, r == 0), fill="black")
        d.line((40, y, 760, y), fill="black", width=1)
        y += 60
    d.line((40, y, 760, y), fill="black", width=1)
    for x in cols + [760]:
        d.line((x, 80, x, y), fill="black", width=1)
    return png(img)


def sign(lines):
    img, d = canvas(800, 420)
    d.rectangle((60, 60, 740, 360), fill="#f2c200", outline="black", width=8)
    for i, (text, size) in enumerate(lines):
        d.text((400, 130 + i * 80), text, font=font(size, True), fill="black", anchor="mm")
    return png(img)


def rectangle_sketch(w_label, h_label):
    img, d = canvas(800, 500)
    d.text((40, 20), "Grundstück (Skizze, nicht maßstäblich)", font=font(24, True), fill="black")
    d.rectangle((150, 120, 650, 400), outline="black", width=4)
    d.text((400, 100), w_label, font=font(26, True), fill="black", anchor="ms")
    d.text((680, 260), h_label, font=font(26, True), fill="black", anchor="lm")
    return png(img)


def pie_chart(title, parts):
    img, d = canvas(800, 500)
    d.text((40, 20), title, font=font(26, True), fill="black")
    colors = ["#e8a317", "#3b6fb6", "#8c8c8c", "#5aa55a"]
    start = -90
    for i, (lab, pct) in enumerate(parts):
        end = start + 360 * pct / 100
        d.pieslice((80, 90, 440, 450), start, end, fill=colors[i], outline="white", width=3)
        start = end
        d.rectangle((500, 150 + i * 60, 530, 180 + i * 60), fill=colors[i])
        d.text((545, 165 + i * 60), f"{lab}: {pct:g} %", font=font(24), fill="black", anchor="lm")
    return png(img)


def receipt(shop, items, net, rate):
    img, d = canvas(520, 640)
    d.text((260, 50), shop, font=font(28, True), fill="black", anchor="mm")
    d.text((260, 90), "Musterstraße 1 · 12345 Musterstadt", font=font(16), fill="#444", anchor="mm")
    y = 150
    for name, price in items:
        d.text((50, y), name, font=font(22), fill="black")
        d.text((470, y), f"{price:.2f}".replace(".", ","), font=font(22), fill="black", anchor="ra")
        y += 45
    d.line((50, y + 5, 470, y + 5), fill="black", width=2)
    y += 25
    for label, val in [("Netto", net), (f"MwSt {rate:g} %", None)]:
        d.text((50, y), label, font=font(22, label == "Netto"), fill="black")
        if val is not None:
            d.text((470, y), f"{val:.2f} €".replace(".", ","), font=font(22, True), fill="black", anchor="ra")
        y += 45
    d.text((260, y + 40), "Danke für Ihren Einkauf!", font=font(18), fill="#444", anchor="mm")
    return png(img)


FORMAT = ("\n\nSolve every part. Put all code in a single ```python block. "
          "End your answer with one line per part that is not code, exactly in the form `Answer <n>: <value>`, "
          "with <n> the number of the part.")

tasks = []


def task(id, intro, image, parts, ref):
    lines = [intro.strip(), ""]
    for i, p in enumerate(parts, 1):
        lines.append(f"Part {i}: {p['text']}")
    out = []
    for i, p in enumerate(parts, 1):
        q = {k: v for k, v in p.items() if k != "text"}
        q["n"] = i
        out.append(q)
    tasks.append({"id": id, "kind": "multi", "prompt": "\n".join(lines) + FORMAT, "parts": out,
                  "images": [image], "_ref": ref})


def code(text, entry, tests): return {"text": text, "kind": "code", "entry_point": entry, "tests": tests}
def num(text, answer): return {"text": text, "kind": "number", "answer": answer}
def word(text, pattern): return {"text": text, "kind": "text", "pattern": pattern}


sales = {"Jan": 12, "Feb": 30, "Mar": 18, "Apr": 25, "May": 9}
task("img/01", "The attached image shows a bar chart.",
     bar_chart("Revenue 2026", list(sales), list(sales.values()), "in thousand euros"), [
         word("In which month was the revenue highest? Give the month as written in the chart.", r"(?i)^\W*feb(ruary)?\W*$"),
         num("What is the total revenue of all months in the chart, in thousand euros?", "94"),
         code("Write `best_month(values: dict[str, float]) -> str` that returns the key with the largest value (the first one if several are equal).",
              "best_month",
              "def check(f):\n    assert f({'Jan': 12, 'Feb': 30, 'Mar': 18}) == 'Feb'\n    assert f({'a': 1, 'b': 1}) == 'a'\n    assert f({'x': -2}) == 'x'\n"),
     ], {"1": "Feb", "2": sum(sales.values()),
         "best_month": "def best_month(v):\n    return max(v, key=v.get)\n"})

order = [("Widget", 4, 2.50), ("Gadget", 2, 7.25), ("Cable", 10, 0.80)]
task("img/02", "The attached image shows an order as a table.",
     table("Order 1047", ["Item", "Qty", "Unit price"], [[n, q, f"{p:.2f} €"] for n, q, p in order]), [
         num("What is the total of the order (sum of qty × unit price) in euros?", "32.5"),
         word("Which item has the largest line total (qty × unit price)? Give only its name.", r"(?i)^\W*gadget\W*$"),
         code("Write `order_total(lines: list[tuple[str, int, float]]) -> float` that returns the sum of qty × unit price over (name, qty, unit price) lines.",
              "order_total",
              "def check(f):\n    assert abs(f([('a', 4, 2.5), ('b', 2, 7.25)]) - 24.5) < 1e-9\n    assert f([]) == 0\n"),
     ], {"1": sum(q * p for _, q, p in order), "2": "Gadget",
         "order_total": "def order_total(l):\n    return sum(q*p for _,q,p in l)\n"})

task("img/03", "The attached image shows a sign in German.",
     sign([("ACHTUNG", 64), ("Brücke gesperrt", 46), ("ab 18. Dezember", 46)]), [
         word("Translate the sign into English.", r"(?i)bridge\b.*\bclosed\b.*\b18(th)?\b.*\bdec|\bdec\w*\s+18.*bridge.*closed"),
         num("How many days are there from 1 December up to and including the date on the sign?", "18"),
         code("Write `days_between(start: str, end: str) -> int` that returns the number of days from `start` to `end` (ISO dates `YYYY-MM-DD`, end minus start).",
              "days_between",
              "def check(f):\n    assert f('2026-12-01', '2026-12-18') == 17\n    assert f('2024-02-01', '2024-03-01') == 29\n    assert f('2026-01-05', '2026-01-05') == 0\n"),
     ], {"1": "ATTENTION Bridge closed from 18 December", "2": 18,
         "days_between": "import datetime\ndef days_between(a,b):\n    return (datetime.date.fromisoformat(b)-datetime.date.fromisoformat(a)).days\n"})

task("img/04", "The attached image shows a sketch of a rectangular plot of land.",
     rectangle_sketch("32,5 m", "17,5 m"), [
         num("What is the area of the plot in square metres?", "568.75"),
         num("Fence posts are set every 2.5 m along the whole boundary, starting at a corner. How many posts are needed?", "40"),
         code("Write `posts(width: float, height: float, spacing: float) -> int` that returns the number of posts for a closed rectangular fence with one post every `spacing` metres (the perimeter is a multiple of `spacing`).",
              "posts",
              "def check(f):\n    assert f(32.5, 17.5, 2.5) == 40\n    assert f(10, 10, 2) == 20\n    assert f(3, 1, 1) == 8\n"),
     ], {"1": 32.5 * 17.5, "2": round(2 * (32.5 + 17.5) / 2.5),
         "posts": "def posts(w,h,s):\n    return round(2*(w+h)/s)\n"})

mix = [("Solar", 40), ("Wind", 35), ("Gas", 25)]
task("img/05", "The attached image shows the energy mix of a town as a pie chart.",
     pie_chart("Energy mix 2026", mix), [
         num("The town used 2000 MWh in total. How many MWh came from wind?", "700"),
         word("Which source has the largest share? Give its name as in the chart.", r"(?i)^\W*solar\W*$"),
         code("Write `amounts(total: float, shares: dict[str, float]) -> dict[str, float]` that converts percentage shares into amounts of `total`.",
              "amounts",
              "def check(f):\n    r = f(2000, {'Solar': 40, 'Wind': 35, 'Gas': 25})\n    assert all(abs(r[k] - v) < 1e-9 for k, v in {'Solar': 800, 'Wind': 700, 'Gas': 500}.items())\n    assert f(0, {'x': 50}) == {'x': 0}\n"),
     ], {"1": 2000 * 35 / 100, "2": "Solar",
         "amounts": "def amounts(t,s):\n    return {k: t*v/100 for k,v in s.items()}\n"})

items = [("Brot", 4.20), ("Brötchen (6)", 3.30), ("Kuchen", 12.50)]
net = sum(p for _, p in items)
task("img/06", "The attached image shows a receipt (German, with a decimal comma).",
     receipt("Bäckerei Sonne", items, net, 7), [
         word("What is the name of the shop on the receipt?", r"(?i)^\W*b(ä|ae|a)ckerei\s+sonne\W*$"),
         num("The receipt shows the net amount and the VAT rate. What is the gross amount in euros (net plus VAT), rounded to two decimal places?", "21.40"),
         code("Write `gross(net: float, rate_percent: float) -> float` that returns the gross amount rounded to two decimal places.",
              "gross",
              "def check(f):\n    assert abs(f(20.0, 7) - 21.4) < 1e-9\n    assert abs(f(84, 19) - 99.96) < 1e-9\n    assert abs(f(0, 19)) < 1e-9\n"),
     ], {"1": "Bäckerei Sonne", "2": round(net * 1.07, 2),
         "gross": "def gross(n,r):\n    return round(n*(1+r/100),2)\n"})

# ---- Selbstprüfung gegen die Musterlösungen
ok = True
for t in tasks:
    ref = t["_ref"]
    for p in t["parts"]:
        if p["kind"] == "code":
            g = {}
            exec(ref[p["entry_point"]], g)
            tg = dict(g)
            exec(p["tests"], tg)
            try:
                tg["check"](g[p["entry_point"]])
            except AssertionError:
                ok = False
                print("FEHLER", t["id"], p["entry_point"])
        elif p["kind"] == "number":
            if abs(float(ref[str(p["n"])]) - float(p["answer"])) > 1e-6 * max(1, abs(float(p["answer"]))):
                ok = False
                print("FEHLER", t["id"], p["n"], ref[str(p["n"])], p["answer"])
        elif not re.search(p["pattern"], str(ref[str(p["n"])])):
            ok = False
            print("FEHLER", t["id"], p["n"], ref[str(p["n"])])
if not ok:
    sys.exit("selbstprüfung fehlgeschlagen")
with open(sys.argv[1], "w") as f:
    for t in tasks:
        f.write(json.dumps({k: v for k, v in t.items() if k != "_ref"}, ensure_ascii=False) + "\n")
print(f"{len(tasks)} aufgaben, {sum(len(t['parts']) for t in tasks)} teile, selbstprüfung ok")
