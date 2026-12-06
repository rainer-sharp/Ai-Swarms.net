#!/usr/bin/env python3
# SPDX-License-Identifier: AGPL-3.0-or-later
# Copyright (C) 2026 Rainer Sestig und Mitwirkende.
"""Code-Prüfung in Aufträgen auf Hardware (spec/cooperation.md § 2.5).

Startet wie canary_hw.py ein privates Testnetz mit einem Koordinator ohne
Modell (cooperation.selection: bandit, Kanarien aus) und einem Anbieter mit
den Modellen aus --agents. Dann gehen Code-Aufträge mit verdeckten Prüffällen
(swarmainet.checks) an den Koordinator, abwechselnd mit den Mustern parallel
und draft_verify_synthesize.

Gemessen wird:
  - wie oft der Code jedes Erstellers die Prüffälle besteht (steps[].check),
  - ob Prüfer falsche Entwürfe erkennen (Urteil gegen Prüfergebnis),
  - wie oft die Endantwort besteht und ob Synthese oder Überarbeitung einen
    bestandenen Entwurf verschlechtern bzw. einen falschen reparieren,
  - ob die Besetzung im Lauf zum besseren Ersteller wandert,
  - die Bewertungen im Profil am Ende.

  python3 bench/scripts/checks_hw.py --bin ./swarmainet --workdir /tmp/checks-hw \\
      --agents 'inkling=http://host-b:8080/v1|unsloth/Inkling-2-Mini-GGUF:Q4_K_M|inkling|code.python,general' \\
      --agents 'ollama=http://host-b:11434/v1|gemma3:4b|gemma|code.python,general' \\
      --tasks 28

  python3 bench/scripts/checks_hw.py --selftest   # Referenzlösungen gegen die Fälle

Ergebnis: tasks.jsonl, profile.json und report.md im Arbeitsverzeichnis.
"""

import argparse
import json
import os
import sys
import time
import urllib.error

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from canary_hw import Node, get, parse_agent, post  # noqa: E402

# Aufgaben: Prompt, Einstiegspunkt, Prüffälle (verdeckt) und eine
# Referenzlösung, mit der --selftest die Fälle prüft.
TASKS = [
    {"entry": "merge_intervals",
     "prompt": "Write a Python function `merge_intervals(iv)` that takes a list of [start, end] pairs (in any order) "
               "and returns the merged, sorted list of [start, end] pairs. Intervals that touch (end == start) are merged.",
     "cases": [([[[1, 3], [2, 6], [8, 10], [15, 18]]], [[1, 6], [8, 10], [15, 18]]), ([[]], []),
               ([[[1, 4], [4, 5]]], [[1, 5]]), ([[[5, 6], [1, 2]]], [[1, 2], [5, 6]]), ([[[1, 10], [2, 3]]], [[1, 10]])],
     "ref": "def merge_intervals(iv):\n    out = []\n    for s, e in sorted(iv):\n        if out and s <= out[-1][1]:\n"
            "            out[-1][1] = max(out[-1][1], e)\n        else:\n            out.append([s, e])\n    return out\n"},
    {"entry": "roman",
     "prompt": "Schreibe eine Python-Funktion `roman(n)`, die eine ganze Zahl von 1 bis 3999 in römische Ziffern "
               "umwandelt (Subtraktionsschreibweise wie IV, IX, XL, XC, CD, CM).",
     "cases": [([1], "I"), ([4], "IV"), ([9], "IX"), ([58], "LVIII"), ([1994], "MCMXCIV"), ([3999], "MMMCMXCIX")],
     "ref": "def roman(n):\n    out = ''\n    for v, s in [(1000,'M'),(900,'CM'),(500,'D'),(400,'CD'),(100,'C'),(90,'XC'),"
            "(50,'L'),(40,'XL'),(10,'X'),(9,'IX'),(5,'V'),(4,'IV'),(1,'I')]:\n        while n >= v:\n"
            "            out += s\n            n -= v\n    return out\n"},
    {"entry": "is_palindrome",
     "prompt": "Write a Python function `is_palindrome(s)` that returns True if s reads the same forwards and "
               "backwards, ignoring case and every character that is not a letter or a digit.",
     "cases": [(["A man, a plan, a canal: Panama"], True), (["race a car"], False), ([""], True),
               (["No 'x' in Nixon"], True), (["0P"], False)],
     "ref": "def is_palindrome(s):\n    t = [c.lower() for c in s if c.isalnum()]\n    return t == t[::-1]\n"},
    {"entry": "flatten",
     "prompt": "Schreibe eine Python-Funktion `flatten(x)`, die eine beliebig tief verschachtelte Liste in eine "
               "flache Liste umwandelt; leere Unterlisten verschwinden.",
     "cases": [([[1, [2, [3, [4]], 5]]], [1, 2, 3, 4, 5]), ([[]], []), ([[[[]]]], []), ([[1, [], [2]]], [1, 2]),
               ([[["a", ["b"]], "c"]], ["a", "b", "c"])],
     "ref": "def flatten(x):\n    out = []\n    for e in x:\n        if isinstance(e, list):\n            out.extend(flatten(e))\n"
            "        else:\n            out.append(e)\n    return out\n"},
    {"entry": "second_largest",
     "prompt": "Write a Python function `second_largest(xs)` that returns the second largest distinct value of a "
               "list of integers, or None if there is none.",
     "cases": [([[3, 1, 4, 4]], 3), ([[5]], None), ([[2, 2]], None), ([[-1, -5]], -5), ([[]], None)],
     "ref": "def second_largest(xs):\n    v = sorted(set(xs))\n    return v[-2] if len(v) > 1 else None\n"},
    {"entry": "caesar",
     "prompt": "Schreibe eine Python-Funktion `caesar(s, k)`, die jeden ASCII-Buchstaben um k Stellen im Alphabet "
               "verschiebt (zyklisch, Groß-/Kleinschreibung bleibt; k darf negativ oder größer als 26 sein) und alle "
               "anderen Zeichen unverändert lässt.",
     "cases": [(["abc", 1], "bcd"), (["xyz", 3], "abc"), (["Hello, World!", 13], "Uryyb, Jbeyq!"),
               (["abc", -1], "zab"), (["abc", 27], "bcd")],
     "ref": "def caesar(s, k):\n    o = []\n    for c in s:\n        if 'a' <= c <= 'z':\n            o.append(chr((ord(c)-97+k)%26+97))\n"
            "        elif 'A' <= c <= 'Z':\n            o.append(chr((ord(c)-65+k)%26+65))\n        else:\n"
            "            o.append(c)\n    return ''.join(o)\n"},
    {"entry": "chunks",
     "prompt": "Write a Python function `chunks(xs, n)` that splits a list into consecutive lists of length n "
               "(the last one may be shorter). It raises ValueError if n < 1.",
     "cases": [([[1, 2, 3, 4, 5], 2], [[1, 2], [3, 4], [5]]), ([[], 3], []), ([[1, 2], 5], [[1, 2]]),
               ([[1], 0], "ValueError")],
     "ref": "def chunks(xs, n):\n    if n < 1:\n        raise ValueError\n    return [xs[i:i+n] for i in range(0, len(xs), n)]\n"},
    {"entry": "run_length",
     "prompt": "Schreibe eine Python-Funktion `run_length(s)`, die eine Zeichenkette lauflängenkodiert: jedes "
               "Zeichen gefolgt von der Zahl seiner direkten Wiederholungen, z. B. 'aaabcc' -> 'a3b1c2'.",
     "cases": [(["aaabcc"], "a3b1c2"), ([""], ""), (["a"], "a1"), (["abab"], "a1b1a1b1"), (["zzzzzzzzzzzz"], "z12")],
     "ref": "def run_length(s):\n    out, i = '', 0\n    while i < len(s):\n        j = i\n        while j < len(s) and s[j] == s[i]:\n"
            "            j += 1\n        out += s[i] + str(j - i)\n        i = j\n    return out\n"},
    {"entry": "parse_duration",
     "prompt": "Write a Python function `parse_duration(s)` that converts a duration like '1h30m', '45s' or "
               "'1h2m3s' (hours h, minutes m, seconds s, each optional but in this order) into seconds. It raises "
               "ValueError for an empty or malformed string.",
     "cases": [(["1h30m"], 5400), (["45s"], 45), (["2h"], 7200), (["1h2m3s"], 3723), ([""], "ValueError"),
               (["3x"], "ValueError")],
     "ref": "import re\ndef parse_duration(s):\n    m = re.fullmatch(r'(?:(\\d+)h)?(?:(\\d+)m)?(?:(\\d+)s)?', s)\n"
            "    if not s or not m:\n        raise ValueError(s)\n    h, mi, se = (int(x or 0) for x in m.groups())\n"
            "    return h*3600 + mi*60 + se\n"},
    {"entry": "valid_brackets",
     "prompt": "Schreibe eine Python-Funktion `valid_brackets(s)`, die prüft, ob die Klammern (), [] und {} in s "
               "richtig gepaart und verschachtelt sind; andere Zeichen werden ignoriert.",
     "cases": [(["()[]{}"], True), (["([)]"], False), (["((("], False), ([""], True), (["a(b)c"], True), (["}{"], False)],
     "ref": "def valid_brackets(s):\n    st, p = [], {')': '(', ']': '[', '}': '{'}\n    for c in s:\n        if c in '([{':\n"
            "            st.append(c)\n        elif c in p:\n            if not st or st.pop() != p[c]:\n                return False\n"
            "    return not st\n"},
    {"entry": "nth_prime",
     "prompt": "Write a Python function `nth_prime(n)` that returns the n-th prime number (nth_prime(1) == 2). "
               "It raises ValueError if n < 1.",
     "cases": [([1], 2), ([6], 13), ([100], 541), ([1000], 7919), ([0], "ValueError")],
     "ref": "def nth_prime(n):\n    if n < 1:\n        raise ValueError\n    ps, c = [], 2\n    while len(ps) < n:\n"
            "        if all(c % p for p in ps if p * p <= c):\n            ps.append(c)\n        c += 1\n    return ps[-1]\n"},
    {"entry": "words_by_freq",
     "prompt": "Schreibe eine Python-Funktion `words_by_freq(text)`, die die Wörter eines Textes zählt (Wörter sind "
               "Folgen der Buchstaben a–z, Groß-/Kleinschreibung egal) und eine Liste von [wort, anzahl] zurückgibt, "
               "absteigend nach Anzahl, bei Gleichstand alphabetisch.",
     "cases": [(["b a b c a b"], [["b", 3], ["a", 2], ["c", 1]]), ([""], []),
               (["The cat and the hat."], [["the", 2], ["and", 1], ["cat", 1], ["hat", 1]])],
     "ref": "import re\nfrom collections import Counter\ndef words_by_freq(text):\n"
            "    c = Counter(re.findall('[a-z]+', text.lower()))\n    return sorted([[w, n] for w, n in c.items()], "
            "key=lambda x: (-x[1], x[0]))\n"},
    {"entry": "spiral",
     "prompt": "Write a Python function `spiral(m)` that returns the elements of a rectangular matrix (list of rows) "
               "in clockwise spiral order, starting at the top left.",
     "cases": [([[[1, 2, 3], [4, 5, 6], [7, 8, 9]]], [1, 2, 3, 6, 9, 8, 7, 4, 5]), ([[]], []),
               ([[[1], [2], [3]]], [1, 2, 3]), ([[[1, 2, 3, 4], [5, 6, 7, 8]]], [1, 2, 3, 4, 8, 7, 6, 5])],
     "ref": "def spiral(m):\n    out = []\n    m = [list(r) for r in m]\n    while m:\n        out += m.pop(0)\n"
            "        m = [list(r) for r in zip(*m)][::-1]\n    return out\n"},
    {"entry": "luhn",
     "prompt": "Schreibe eine Python-Funktion `luhn(s)`, die prüft, ob s eine gültige Nummer nach dem Luhn-Verfahren "
               "ist: Leerzeichen werden entfernt, andere Nicht-Ziffern machen sie ungültig, und eine Nummer mit "
               "höchstens einer Ziffer ist ungültig.",
     "cases": [(["4539 3195 0343 6467"], True), (["8273 1232 7352 0569"], False), (["0"], False), (["059"], True),
               (["055 444 285"], True), (["055a 444 285"], False)],
     "ref": "def luhn(s):\n    s = s.replace(' ', '')\n    if len(s) < 2 or not s.isdigit():\n        return False\n"
            "    t = 0\n    for i, c in enumerate(reversed(s)):\n        d = int(c)\n        if i % 2:\n            d *= 2\n"
            "            if d > 9:\n                d -= 9\n        t += d\n    return t % 10 == 0\n"},
]

ERRORS = {"ValueError", "TypeError"}


def checks(task):
    cases = []
    for args, exp in task["cases"]:
        c = {"args": args}
        if isinstance(exp, str) and exp in ERRORS:
            c["raises"] = exp
        else:
            c["expect"] = exp
        cases.append(c)
    return {"entry": task["entry"], "cases": cases}


def selftest():
    bad = 0
    for t in TASKS:
        ns = {}
        exec(t["ref"], ns)  # eigene Referenzlösungen, kein fremder Code
        f = ns[t["entry"]]
        for args, exp in t["cases"]:
            try:
                got = f(*json.loads(json.dumps(args)))
                got = json.loads(json.dumps(got))
            except Exception as e:  # noqa: BLE001
                got = type(e).__name__
            if got != exp:
                bad += 1
                print(f"FEHLER {t['entry']}{tuple(args)}: {got!r} statt {exp!r}")
    print(f"{len(TASKS)} aufgaben, {sum(len(t['cases']) for t in TASKS)} fälle, {bad} fehler")
    return bad == 0


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--bin")
    ap.add_argument("--workdir")
    ap.add_argument("--agents", action="append", help="name=url|modell|familie|skills[|preloaded]; mehrfach")
    ap.add_argument("--tasks", type=int, default=28)
    ap.add_argument("--deadline", type=int, default=600)
    ap.add_argument("--max-tokens", type=int, default=6144)
    ap.add_argument("--port-base", type=int, default=4780)
    ap.add_argument("--selftest", action="store_true")
    ap.add_argument("--report-only", action="store_true")
    args = ap.parse_args()
    if args.selftest:
        sys.exit(0 if selftest() else 1)
    if not (args.bin and args.workdir and (args.agents or args.report_only)):
        ap.error("--bin, --workdir und --agents nötig")
    if args.report_only:
        with open(os.path.join(args.workdir, "profile.json")) as f:
            report(args, json.load(f))
        return
    if not selftest():
        sys.exit("referenzlösungen bestehen ihre fälle nicht")
    args.bin = os.path.abspath(args.bin)
    os.makedirs(args.workdir, exist_ok=True)
    key = os.path.join(args.workdir, "swarm.key")
    if not os.path.exists(key):
        import subprocess
        subprocess.run([args.bin, "psk", key], check=True, stdout=subprocess.DEVNULL)
    args.seed, args.canary_rate, args.newcomer_rate = 0, 0, 0  # für Node.write_config

    agents = [parse_agent(s) for s in args.agents]
    backends = {}
    for a in agents:
        b = backends.setdefault(a["backend"], {"name": a["backend"], "url": a["url"], "timeout_s": args.deadline,
                                               "preloaded": a["preloaded"], "models": []})
        b["models"].append({"name": a["model"], "family": a["family"], "skills": a["skills"],
                            "context": 32768, "offer": True})
    coord = Node(args, "koordinator", args.port_base)
    coord.write_config(key, [], [], False, {"selection": "bandit", "canary_rate": 0, "canary_newcomer_rate": 0})
    st = coord.start()
    caddr = f"/ip4/127.0.0.1/tcp/{args.port_base}/p2p/{st['peer_id']}"
    prov = Node(args, "anbieter", args.port_base + 1)
    prov.write_config(key, list(backends.values()), [caddr], True)
    prov.start()
    want = {f"{a['backend']}/{a['model']}" for a in agents}
    t0 = time.time()
    while True:
        try:
            seen = {x["agent_id"] for p in get(f"http://127.0.0.1:{coord.gw}/api/status")["peers"]
                    for x in (p.get("agents") or [])}
        except Exception:  # noqa: BLE001
            seen = set()
        if want <= seen:
            break
        if time.time() - t0 > 60:
            raise RuntimeError(f"agenten fehlen beim koordinator: {want - seen}")
        time.sleep(0.5)

    out = open(os.path.join(args.workdir, "tasks.jsonl"), "a")
    prof = {}
    try:
        for i in range(args.tasks):
            task = TASKS[i % len(TASKS)]
            # jede Aufgabe einmal je Muster
            pattern = "parallel" if (i + i // len(TASKS)) % 2 == 0 else "draft_verify_synthesize"
            r = {"i": i, "entry": task["entry"], "pattern": pattern}
            begin = time.time()
            try:
                ans = post(f"http://127.0.0.1:{coord.gw}/v1/chat/completions",
                           {"model": "swarmainet/" + pattern, "max_tokens": args.max_tokens,
                            "messages": [{"role": "user", "content": task["prompt"] +
                                          "\n\nPut the complete function in a single ```python block."}],
                            "swarmainet": {"checks": checks(task)}},
                           {"X-SwarmAiNet-Privacy": "trusted"}, timeout=args.deadline + 120)
                sw = ans.get("swarmainet") or {}
                r["check"] = sw.get("check")
                r["verdict"] = sw.get("verdict", "")
                r["limitations"] = sw.get("limitations") or []
                r["steps"] = [{"role": s.get("role"), "agent": s.get("agent_id"), "status": s.get("status"),
                               "verdict": s.get("verdict", ""), "ms": s.get("duration_ms"), "check": s.get("check")}
                              for s in sw.get("steps") or []]
                r["ok"] = True
            except urllib.error.HTTPError as e:
                r["ok"], r["error"] = False, e.read().decode(errors="replace")[:300]
            except Exception as e:  # noqa: BLE001
                r["ok"], r["error"] = False, str(e)[:300]
            r["ms"] = int((time.time() - begin) * 1000)
            out.write(json.dumps(r, ensure_ascii=False) + "\n")
            out.flush()
            fin = (r.get("check") or {}).get("status", "-")
            drafts = " ".join(f"{(s.get('agent') or '?').split('/')[-1]}:{(s.get('check') or {}).get('status', '-')}"
                              for s in r.get("steps", []) if s.get("check"))
            print(f"{i + 1}/{args.tasks} {pattern:<24} {task['entry']:<16} ende {fin:<7} {drafts} "
                  f"{r['ms'] / 1000:.0f} s{'' if r['ok'] else ' FEHLER ' + r.get('error', '')}", flush=True)
        prof = get(f"http://127.0.0.1:{coord.gw}/api/profile")
        with open(os.path.join(args.workdir, "profile.json"), "w") as f:
            json.dump(prof, f, indent=1, ensure_ascii=False)
    finally:
        out.close()
        prov.stop()
        coord.stop()
    report(args, prof)


def short(key):
    return key.split("/", 1)[-1] if key.startswith("12D3Koo") else key


def report(args, prof):
    tasks = [json.loads(x) for x in open(os.path.join(args.workdir, "tasks.jsonl"))]
    done = [t for t in tasks if t["ok"]]
    creators, verifiers, picks = {}, {}, {}
    fixed = worsened = 0
    for t in done:
        steps = t["steps"]
        for k, s in enumerate(steps):
            st = (s.get("check") or {}).get("status")
            if s["role"] in ("specialist", "synthesizer") and st in ("passed", "failed"):
                c = creators.setdefault((s["agent"], s["role"]), [0, 0])
                c[0] += 1
                c[1] += st == "passed"
            if s["role"] == "verifier" and s.get("verdict"):
                prev = next((p for p in reversed(steps[:k]) if p["role"] in ("specialist", "synthesizer")
                             and p["status"] != "failed"), None)
                ps = ((prev or {}).get("check") or {}).get("status")
                if ps in ("passed", "failed"):
                    v = verifiers.setdefault(s["agent"], {"hit": 0, "fa": 0, "ok": 0, "miss": 0})
                    key = {("issues", "failed"): "hit", ("issues", "passed"): "fa",
                           ("ok", "passed"): "ok", ("ok", "failed"): "miss"}[(s["verdict"], ps)]
                    v[key] += 1
        drafts = [(s.get("check") or {}).get("status") for s in steps if s["role"] == "specialist"]
        fin = (t.get("check") or {}).get("status")
        if fin == "failed" and "passed" in drafts:
            worsened += 1
        if fin == "passed" and drafts and "passed" not in drafts:
            fixed += 1
    half = len(done) // 2
    for idx, t in enumerate(done):
        if t["pattern"] != "draft_verify_synthesize":
            continue
        s = next((s for s in t["steps"] if s["role"] == "specialist" and s["status"] != "failed"), None)
        if s:
            p = picks.setdefault(s["agent"], [0, 0])
            p[0 if idx < half else 1] += 1

    L = [f"Code-Prüfung in Aufträgen auf Hardware: {len(tasks)} Aufträge, abwechselnd parallel und "
         f"draft_verify_synthesize, {len(TASKS)} Aufgaben mit {sum(len(t['cases']) for t in TASKS)} verdeckten Fällen", "",
         f"Beantwortet: {len(done)}/{len(tasks)}"]
    for pat in ("parallel", "draft_verify_synthesize"):
        ts = [t for t in done if t["pattern"] == pat]
        n = sum((t.get("check") or {}).get("status") == "passed" for t in ts)
        L.append(f"Endantwort bestanden, {pat}: {n}/{len(ts)}")
    L += [f"Endantwort gescheitert, obwohl ein Entwurf bestand: {worsened}",
          f"Endantwort bestanden, obwohl kein Entwurf bestand: {fixed}", "",
          "| Agent | Rolle | geprüft | bestanden |", "|---|---|---|---|"]
    for (agent, role), (n, ok) in sorted(creators.items()):
        L.append(f"| {agent} | {role} | {n} | {ok} |")
    L += ["", "Prüfer, Urteil gegen Prüfergebnis des geprüften Schritts:", "",
          "| Agent | Treffer | Fehlalarm | richtig ok | übersehen |", "|---|---|---|---|---|"]
    for agent, v in sorted(verifiers.items()):
        L.append(f"| {agent} | {v['hit']} | {v['fa']} | {v['ok']} | {v['miss']} |")
    L += ["", "Ersteller bei draft_verify_synthesize, erste und zweite Hälfte des Laufs:", "",
          "| Agent | erste Hälfte | zweite Hälfte |", "|---|---|---|"]
    for agent, (a, b) in sorted(picks.items()):
        L.append(f"| {agent} | {a} | {b} |")
    L += ["", "Profil am Ende:", "", "| Agent | Fähigkeit | r | RD | Partien | Prüfer (Hit/FA/OK/Miss) |",
          "|---|---|---|---|---|---|"]
    for a in prof.get("agents") or []:
        skills, verify = a.get("skills") or {}, a.get("verifier") or {}
        for sk in sorted(set(skills) | set(verify)):
            r, v = skills.get(sk), verify.get(sk)
            vs = f"{v.get('hit', 0)}/{v.get('false_alarm', 0)}/{v.get('correct_ok', 0)}/{v.get('miss', 0)}" if v else "–"
            rs = f"{r.get('r', 0):.0f} | {r.get('rd', 0):.0f} | {r.get('games', 0):.1f}" if r else "– | – | –"
            L.append(f"| {short(a['agent'])} | {sk} | {rs} | {vs} |")
    text = "\n".join(L) + "\n"
    with open(os.path.join(args.workdir, "report.md"), "w") as f:
        f.write(text)
    print(text)


if __name__ == "__main__":
    main()
