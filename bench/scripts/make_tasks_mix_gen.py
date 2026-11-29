#!/usr/bin/env python3
# SPDX-License-Identifier: AGPL-3.0-or-later
# Copyright (C) 2026 Rainer Sestig und Mitwirkende.
"""Erzeugt bench/tasks-mix-gen-draft.jsonl: mehrteilige Aufgaben, bei denen
ein Teil ein Bild erzeugen lässt (Hypothese 2, Abdeckung). Sprachmodelle
allein können diesen Teil nicht lösen; ein Bildmodell als Prüfer (judge im
Plan) entscheidet, ob ein erzeugtes Bild die Kriterien erfüllt. Code- und
Rechenteile werden gegen Musterlösungen geprüft.

Aufruf:
    python3 bench/scripts/make_tasks_mix_gen.py bench/tasks-mix-gen-draft.jsonl
"""
import json
import math
import sys

FORMAT = ("\n\nSolve every part. Put all code in a single ```python block. If a part asks for an image, the image "
          "itself must be part of your answer. End your answer with one line per part that is neither code nor an "
          "image, exactly in the form `Answer <n>: <value>`, with <n> the number of the part.")

tasks = []


def task(id, parts, ref):
    lines = [f"Part {i}: {p['text']}" for i, p in enumerate(parts, 1)]
    out = []
    for i, p in enumerate(parts, 1):
        q = {k: v for k, v in p.items() if k != "text"}
        q["n"] = i
        out.append(q)
    tasks.append({"id": id, "kind": "multi", "prompt": "\n".join(lines) + FORMAT, "parts": out, "_ref": ref})


def code(text, entry, tests): return {"text": text, "kind": "code", "entry_point": entry, "tests": tests}
def num(text, answer): return {"text": text, "kind": "number", "answer": answer}
def image(text, criteria): return {"text": text, "kind": "image", "criteria": criteria}


task("gen/01", [
    code("Write `is_palindrome(s: str) -> bool` that ignores case and every character that is not a letter or digit.",
         "is_palindrome",
         "def check(f):\n    assert f('A man, a plan, a canal: Panama') is True\n    assert f('race a car') is False\n    assert f('') is True\n"),
    num("What is 17 × 23?", "391"),
    image("Generate an image of a red bicycle leaning against a blue wall.", "a red bicycle in front of a blue wall"),
], {"is_palindrome": "def is_palindrome(s):\n    t=[c.lower() for c in s if c.isalnum()]\n    return t==t[::-1]\n", "2": 17 * 23})

task("gen/02", [
    num("What is the average of 4, 8, 15, 16, 23 and 42?", "18"),
    code("Write `celsius_to_kelvin(c: float) -> float`.", "celsius_to_kelvin",
         "def check(f):\n    assert abs(f(0) - 273.15) < 1e-9\n    assert abs(f(-273.15)) < 1e-9\n    assert abs(f(100) - 373.15) < 1e-9\n"),
    image("Generate an image of a yellow rubber duck floating on water.", "a yellow rubber duck on water"),
], {"1": sum([4, 8, 15, 16, 23, 42]) / 6, "celsius_to_kelvin": "def celsius_to_kelvin(c):\n    return c+273.15\n"})

task("gen/03", [
    code("Write `count_vowels(s: str) -> int` that counts the vowels a, e, i, o, u in `s`, ignoring case.", "count_vowels",
         "def check(f):\n    assert f('Hello World') == 3\n    assert f('xyz') == 0\n    assert f('AEIOU aeiou') == 10\n"),
    num("1000 euros earn 5 % interest per year, compounded yearly. How many euros are there after 3 years? Round to two decimal places.", "1157.63"),
    image("Generate an image of snowy mountains at sunset under an orange sky.", "snow-covered mountains with an orange sunset sky"),
], {"count_vowels": "def count_vowels(s):\n    return sum(c in 'aeiou' for c in s.lower())\n", "2": round(1000 * 1.05 ** 3, 2)})

task("gen/04", [
    code("Write `fizzbuzz(n: int) -> list[str]` that returns the FizzBuzz sequence from 1 to n (\"Fizz\" for multiples of 3, \"Buzz\" for multiples of 5, \"FizzBuzz\" for both, otherwise the number as text).",
         "fizzbuzz",
         "def check(f):\n    assert f(5) == ['1', '2', 'Fizz', '4', 'Buzz']\n    assert f(15)[-1] == 'FizzBuzz'\n    assert f(0) == []\n"),
    num("How many minutes are there in 2.5 days?", "3600"),
    image("Generate an image of a cup of coffee on a wooden table, seen from above.", "a cup of coffee on a wooden table seen from above"),
], {"fizzbuzz": "def fizzbuzz(n):\n    return ['FizzBuzz' if i%15==0 else 'Fizz' if i%3==0 else 'Buzz' if i%5==0 else str(i) for i in range(1,n+1)]\n",
    "2": 2.5 * 24 * 60})

task("gen/05", [
    num("What is 15 % of 240?", "36"),
    code("Write `median(nums: list[float]) -> float` that returns the median (the mean of the two middle values for an even count).",
         "median",
         "def check(f):\n    assert f([3, 1, 2]) == 2\n    assert f([4, 1, 3, 2]) == 2.5\n    assert f([7]) == 7\n"),
    image("Generate an image of a black cat sitting on a stack of books.", "a black cat sitting on a stack of books"),
], {"1": 240 * 0.15, "median": "def median(v):\n    v=sorted(v); n=len(v)\n    return v[n//2] if n%2 else (v[n//2-1]+v[n//2])/2\n"})

task("gen/06", [
    code("Write `to_roman(n: int) -> str` that converts 1 ≤ n ≤ 3999 into Roman numerals.", "to_roman",
         "def check(f):\n    assert f(1994) == 'MCMXCIV'\n    assert f(4) == 'IV'\n    assert f(3999) == 'MMMCMXCIX'\n"),
    num("What is the area of a square with a side length of 7.5?", "56.25"),
    image("Generate an image of a lighthouse on a rocky coast at night.", "a lighthouse on a rocky coast at night"),
], {"to_roman": "def to_roman(n):\n    out=''\n    for v,s in [(1000,'M'),(900,'CM'),(500,'D'),(400,'CD'),(100,'C'),(90,'XC'),(50,'L'),(40,'XL'),(10,'X'),(9,'IX'),(5,'V'),(4,'IV'),(1,'I')]:\n        while n>=v: out+=s; n-=v\n    return out\n",
    "2": 7.5 ** 2})

ok = True
for t in tasks:
    for p in t["parts"]:
        if p["kind"] == "code":
            g = {}
            exec(t["_ref"][p["entry_point"]], g)
            tg = dict(g)
            exec(p["tests"], tg)
            try:
                tg["check"](g[p["entry_point"]])
            except AssertionError:
                ok = False
                print("FEHLER", t["id"], p["entry_point"])
        elif p["kind"] == "number":
            r = float(t["_ref"][str(p["n"])])
            if abs(r - float(p["answer"])) > 1e-6 * max(1, abs(r)):
                ok = False
                print("FEHLER", t["id"], p["n"], r, p["answer"])
if not ok:
    sys.exit("selbstprüfung fehlgeschlagen")
with open(sys.argv[1], "w") as f:
    for t in tasks:
        f.write(json.dumps({k: v for k, v in t.items() if k != "_ref"}, ensure_ascii=False) + "\n")
print(f"{len(tasks)} aufgaben, {sum(len(t['parts']) for t in tasks)} teile, selbstprüfung ok")
