#!/usr/bin/env python3
# SPDX-License-Identifier: AGPL-3.0-or-later
# Copyright (C) 2026 Rainer Sestig und Mitwirkende.
"""Probelauf zum Benchmark-Pool (spec/benchmark-pool.md § 3.2, § 9.1): Liefern
Generatoren mit per Code berechneter Lösung Aufgaben, an denen starke Modelle
scheitern? Vier Generatoren mit je vier Schwierigkeitsstufen, je Stufe
mehrere Ausprägungen, deterministisch aus einem Startwert. Ausgabe im Format
der mehrteiligen Aufgaben (kind multi, ein Teil), damit `swarmainet bench`
sie bewertet. Die ID nennt Generator, Stufe und Nummer: gp/<gen>/L<stufe>/<nr>.

Aufruf:
    python3 bench/scripts/make_tasks_gen_probe.py bench/tasks-gen-probe.jsonl
    python3 bench/scripts/make_tasks_gen_probe.py -n 5 -seed 1 bench/tasks-gen-probe.jsonl
"""
import argparse
import datetime as dt
import json
import random
import string

FORMAT_CODE = "\n\nPut the complete function in a single ```python block."
FORMAT_VALUE = ("\n\nWork it out step by step without writing code. End your answer with one line exactly in the form "
                "`Answer 1: <value>`.")


# --- arith: Rechenausdruck mit ganzen Zahlen -------------------------------

def gen_arith(rng, level):
    """Ausdruck aus 2+2·level Operanden mit + − ×, Zahlen bis 10^(level+1),
    zufällig geklammert; das Ergebnis ist eine ganze Zahl."""
    def expr(n):
        if n == 1:
            return str(rng.randint(2, 10 ** (level + 1)))
        k = rng.randint(1, n - 1)
        op = rng.choice(["+", "-", "*"])
        return f"({expr(k)} {op} {expr(n - k)})"
    e = expr(2 + 2 * level)[1:-1]
    value = eval(e)  # nur Zahlen und + - * aus dem eigenen Generator
    shown = e.replace("*", "×").replace("-", "−")
    prompt = f"Compute exactly, without a calculator: {shown}\nGive the result as an integer."
    return prompt, {"kind": "number", "answer": str(value), "tolerance": 0.5}


# --- dates: Kalender- und Arbeitstage ------------------------------------

def add_workdays(d, n, holidays):
    step = 1 if n >= 0 else -1
    while n != 0:
        d += dt.timedelta(days=step)
        if d.weekday() < 5 and d not in holidays:
            n -= step
    return d


def gen_dates(rng, level):
    """Startdatum, dann level+1 Schritte: Kalendertage vor/zurück oder
    Arbeitstage (Mo–Fr) unter Auslassung genannter Feiertage."""
    d = dt.date(2026, 1, 1) + dt.timedelta(days=rng.randint(0, 700))
    holidays = sorted({d + dt.timedelta(days=rng.randint(1, 120)) for _ in range(2 + level)})
    lines = [f"Start date: {d.isoformat()} ({d.strftime('%A')})."]
    lines.append("Holidays (no working days): " + ", ".join(h.isoformat() for h in holidays) + ".")
    lines.append("Working days are Monday to Friday, except the holidays. Apply these steps in order:")
    for i in range(level + 1):
        kind = rng.choice(["cal", "work", "work"])
        n = rng.randint(3, 15 * level + 10) * rng.choice([1, 1, -1])
        if kind == "cal":
            d += dt.timedelta(days=n)
            lines.append(f"{i + 1}. {'add' if n > 0 else 'subtract'} {abs(n)} calendar days")
        else:
            d = add_workdays(d, n, set(holidays))
            lines.append(f"{i + 1}. {'add' if n > 0 else 'subtract'} {abs(n)} working days")
    lines.append("What is the resulting date? Answer in the form YYYY-MM-DD.")
    return "\n".join(lines), {"kind": "text", "pattern": rf"^\W*{d.isoformat()}\W*$"}


# --- table: gefilterte Summe aus einer Tabelle -----------------------------

ITEMS = ["bolt", "nut", "washer", "screw", "hinge", "bracket", "spring", "clamp", "rivet", "pin", "gear",
         "valve", "seal", "plug", "cable", "fuse", "relay", "lamp", "switch", "socket"]
CATS = ["A", "B", "C", "D"]
REGIONS = ["north", "south", "east", "west"]


def gen_table(rng, level):
    """Tabelle mit 6·level+4 Zeilen; Umsatz (Menge × Preis, abzüglich Rabatt)
    für Zeilen, die level Bedingungen erfüllen, auf Cent gerundet. Mindestens
    zwei Zeilen müssen passen, sonst wird neu gezogen."""
    while True:
        prompt, part, hits = table_once(rng, level)
        if hits >= 2:
            return prompt, part


def table_once(rng, level):
    rows = []
    for i in range(6 * level + 4):
        rows.append({"item": rng.choice(ITEMS) + f"-{i + 1}", "cat": rng.choice(CATS),
                     "region": rng.choice(REGIONS), "qty": rng.randint(1, 60),
                     "price": rng.randint(50, 9999) / 100, "discount": rng.choice([0, 0, 5, 10, 15, 20])})
    cat = rng.choice(CATS)
    conds = [("category is " + cat, lambda r: r["cat"] == cat)]
    if level >= 2:
        q = rng.randint(10, 40)
        conds.append((f"quantity is at least {q}", lambda r: r["qty"] >= q))
    if level >= 3:
        reg = rng.sample(REGIONS, 2)
        conds.append((f"region is {reg[0]} or {reg[1]}", lambda r: r["region"] in reg))
    if level >= 4:
        p = rng.randint(20, 60)
        conds.append((f"unit price is below {p}.00", lambda r: r["price"] < p))
    sel = [r for r in rows if all(c(r) for _, c in conds)]
    total = sum(r["qty"] * r["price"] * (100 - r["discount"]) / 100 for r in sel)
    head = "| item | category | region | quantity | unit price | discount % |\n|---|---|---|---|---|---|\n"
    body = "".join(f"| {r['item']} | {r['cat']} | {r['region']} | {r['qty']} | {r['price']:.2f} | {r['discount']} |\n"
                   for r in rows)
    prompt = (head + body + "\nRevenue of a row = quantity × unit price × (1 − discount/100). "
              "What is the total revenue of all rows where " + " and ".join(t for t, _ in conds) +
              "? Round to two decimals.")
    return prompt, {"kind": "number", "answer": f"{round(total + 1e-9, 2):.2f}", "tolerance": 0.005}, len(sel)


# --- pipeline: Code, Kette von Umformungen ----------------------------------

def caesar(s, k):
    out = []
    for c in s:
        if "a" <= c <= "z":
            out.append(chr((ord(c) - 97 + k) % 26 + 97))
        elif "A" <= c <= "Z":
            out.append(chr((ord(c) - 65 + k) % 26 + 65))
        else:
            out.append(c)
    return "".join(out)


def make_ops(rng):
    k = rng.randint(1, 5)
    r = rng.randint(1, 4)
    a, b = rng.sample(string.ascii_lowercase, 2)
    m = rng.randint(2, 4)
    return [
        ("reverse the string", lambda s: s[::-1]),
        ("swap the case of every letter", lambda s: s.swapcase()),
        (f"shift every ASCII letter {k} places forward in the alphabet, wrapping around and keeping its case "
         "(other characters unchanged)", lambda s, k=k: caesar(s, k)),
        (f"rotate the string left by {r} characters (if it is shorter, rotate by {r} modulo its length; "
         "the empty string stays empty)", lambda s, r=r: s[r % len(s):] + s[:r % len(s)] if s else s),
        (f"replace every '{a}' with '{b}' (lowercase only)", lambda s, a=a, b=b: s.replace(a, b)),
        ("remove all digits", lambda s: "".join(c for c in s if not c.isdigit())),
        (f"duplicate every {m}th character (positions {m}, {2 * m}, … counted from 1)",
         lambda s, m=m: "".join(c * 2 if (i + 1) % m == 0 else c for i, c in enumerate(s))),
        ("uppercase every vowel a, e, i, o, u (other characters unchanged)",
         lambda s: "".join(c.upper() if c in "aeiou" else c for c in s)),
        ("collapse runs of the same character into one character", lambda s: "".join(
            c for i, c in enumerate(s) if i == 0 or c != s[i - 1])),
    ]


def gen_pipeline(rng, level):
    """Funktion transform(s), die 2·level Umformungen nacheinander anwendet;
    verborgene Tests mit Randfällen."""
    ops = rng.sample(make_ops(rng), 2 * level)

    def ref(s):
        for _, f in ops:
            s = f(s)
        return s
    steps = "\n".join(f"{i + 1}. {t}" for i, (t, _) in enumerate(ops))
    prompt = ("Write a Python function `transform(s: str) -> str` that applies these steps in order:\n" + steps +
              "\nEach step works on the result of the previous one.")
    alphabet = string.ascii_letters + string.digits + " .,!-"
    inputs = ["", "a", "Hello, World 42!", "aaBBcc11", "zZ yY", "AbcDEfghIJ0"]
    inputs += ["".join(rng.choice(alphabet) for _ in range(rng.randint(5, 25))) for _ in range(6)]
    tests = "def check(f):\n" + "".join(f"    assert f({s!r}) == {ref(s)!r}\n" for s in inputs)
    return prompt, {"kind": "code", "entry_point": "transform", "tests": tests}


GENERATORS = {"arith": gen_arith, "dates": gen_dates, "table": gen_table, "pipeline": gen_pipeline}


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("-n", type=int, default=5, help="Ausprägungen je Generator und Stufe")
    ap.add_argument("-seed", type=int, default=1)
    ap.add_argument("out")
    a = ap.parse_args()
    with open(a.out, "w") as f:
        for name, gen in GENERATORS.items():
            for level in range(1, 5):
                rng = random.Random(f"{a.seed}/{name}/{level}")
                for i in range(1, a.n + 1):
                    prompt, part = gen(rng, level)
                    part["n"] = 1
                    task = {"id": f"gp/{name}/L{level}/{i:02d}", "kind": "multi", "prompt": prompt + (FORMAT_CODE if part["kind"] == "code" else FORMAT_VALUE),
                            "parts": [part]}
                    f.write(json.dumps(task, ensure_ascii=False) + "\n")


if __name__ == "__main__":
    main()
