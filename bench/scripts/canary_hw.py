#!/usr/bin/env python3
# SPDX-License-Identifier: AGPL-3.0-or-later
# Copyright (C) 2026 Rainer Sestig und Mitwirkende.
"""Kanarienaufgaben auf Hardware (spec/cooperation.md § 2.3, § 11 Stufe 6).

Startet in einem eigenen Arbeitsverzeichnis ein privates Testnetz (eigener
Schlüssel, eigene Ports): einen Koordinator ohne Modell mit
cooperation.selection: bandit und einen Anbieter mit den Modellen aus
--agents. Dann gehen echte Aufträge (draft_verify_synthesize) an den Koordinator: zur
Hälfte Textaufgaben mit bekannter Zahl als Lösung (reasoning.math oder
general), zur Hälfte allgemeine Fragen. Die Besetzung wählt der Koordinator
nach Profil; nebenbei schickt er Kanarien.

Gemessen wird:
  - ob Kanarien im Betrieb hinausgehen und verbucht werden (Logzeilen
    „kanarie“ des Koordinators),
  - wie oft jeder Agent Kanarien richtig löst bzw. richtig beurteilt,
  - ob das zum Abschneiden bei den echten Rechenaufgaben passt (Entwurf
    des Erstellers aus dem Trace),
  - die Bewertungen im Profil am Ende.

Mit --code sind die Rechenaufgaben durch Code-Aufträge ersetzt
(code.python); Agenten mit code.python bekommen dann auch Code-Kanarien
(spec/sandbox.md § 8 Stufe 3). Die echten Code-Aufträge werden nicht
bewertet (kein Code außerhalb der Sandbox).

  python3 bench/scripts/canary_hw.py --bin ./swarmainet --workdir /tmp/canary-hw \\
      --agents 'flash=http://host-a:8000/v1|nvidia/Qwen3.8-Flash-Next-FP4-Local|qwen|general,reasoning.math|preloaded' \\
      --agents 'llama=http://host-b:11434/v1|llama3.1:8b|llama|general' \\
      --tasks 80 --canary-rate 0.25 --newcomer-rate 0.5

Ergebnis: tasks.jsonl, canaries.jsonl, profile.json und report.md im
Arbeitsverzeichnis. Ports ab --port-base (Standard 4760, Gateway +3000).
"""

import argparse
import json
import os
import random
import re
import subprocess
import time
import urllib.error
import urllib.request


def post(url, body, headers=None, timeout=10):
    req = urllib.request.Request(url, data=json.dumps(body).encode(), method="POST",
                                 headers={"Content-Type": "application/json", **(headers or {})})
    with urllib.request.urlopen(req, timeout=timeout) as r:
        return json.loads(r.read() or b"{}")


def get(url, timeout=5):
    with urllib.request.urlopen(url, timeout=timeout) as r:
        return json.loads(r.read())


NUM = re.compile(r"-?\d[\d.,' ]*\d|-?\d")


def last_number(s):
    """Wie lastNumber im Knoten: letzte ganze Zahl, Tausendertrenner ignoriert."""
    m = NUM.findall(s or "")
    if not m:
        return None
    t = "".join(ch for ch in m[-1] if ch.isdigit() or ch == "-")
    try:
        return int(t)
    except ValueError:
        return None


# Echte Rechenaufgaben: anders formuliert als die Kanarien, aber mit einer
# ganzen Zahl als Lösung.
WORD = [
    ("A warehouse has {a} shelves with {b} boxes each. {c} boxes are shipped out. "
     "How many boxes remain? Answer with the number at the end.", lambda a, b, c: a * b - c),
    ("Ein Verein kauft {a} Kisten zu je {b} Flaschen und bekommt {c} Flaschen geschenkt. "
     "Wie viele Flaschen hat er? Nenne am Ende die Zahl.", lambda a, b, c: a * b + c),
    ("A train has {b} carriages. Each carriage carries {a} passengers, plus {c} staff in total. "
     "How many people are on the train? End with the number.", lambda a, b, c: a * b + c),
    ("Eine Firma zahlt {b} Mitarbeitenden je {a} Euro Bonus und zieht {c} Euro Gebühren ab. "
     "Wie hoch ist die Summe? Gib am Ende die Zahl an.", lambda a, b, c: a * b - c),
]

# Echte Code-Aufträge: anders als die Code-Kanarien (keine Umformungsketten).
CODE = [
    "Write a Python function `count_words(text: str) -> dict` that counts how often each word occurs, "
    "case-insensitive, ignoring punctuation.",
    "Schreibe eine Python-Funktion `is_palindrome(s: str) -> bool`, die Groß- und Kleinschreibung sowie "
    "Leerzeichen ignoriert.",
    "Write a Python function `merge_intervals(iv: list[tuple[int, int]]) -> list[tuple[int, int]]` that merges "
    "overlapping intervals.",
    "Schreibe eine Python-Funktion `roman(n: int) -> str`, die eine Zahl von 1 bis 3999 in römische Ziffern "
    "umwandelt.",
    "Write a Python function `flatten(x: list) -> list` that flattens arbitrarily nested lists.",
    "Schreibe eine Python-Funktion `chunks(xs: list, n: int) -> list[list]`, die eine Liste in Stücke der "
    "Länge n teilt (das letzte darf kürzer sein).",
    "Write a Python function `second_largest(xs: list[int]) -> int | None` that returns the second largest "
    "distinct value, or None.",
    "Schreibe eine Python-Funktion `caesar(s: str, k: int) -> str`, die Buchstaben um k Stellen verschiebt "
    "und alles andere lässt.",
]

GENERAL = [
    "Explain in three sentences why the sky is blue.",
    "Nenne drei Vorteile von Fahrradwegen in Städten.",
    "Summarize the idea of public-key cryptography in two sentences.",
    "Was ist der Unterschied zwischen Wetter und Klima? Kurz.",
    "Give two tips for writing readable code.",
    "Erkläre in zwei Sätzen, was ein Compiler tut.",
    "What is the main purpose of a database index? Answer briefly.",
    "Warum gefriert Salzwasser bei tieferer Temperatur als Süßwasser? Kurz.",
]


class Node:
    def __init__(self, args, name, port):
        self.args, self.name, self.port, self.gw = args, name, port, port + 3000
        self.dir = os.path.join(args.workdir, name)
        os.makedirs(self.dir, exist_ok=True)
        self.cfg = os.path.join(self.dir, "config.yaml")
        self.log = os.path.join(self.dir, "node.log")
        self.proc = None

    def write_config(self, key, backends, static_peers, provide, coop=None):
        cfg = {
            "node": {"data_dir": self.dir, "listen": [f"/ip4/127.0.0.1/tcp/{self.port}"],
                     "gateway": f"127.0.0.1:{self.gw}", "network_id": "canary-test", "mdns": False,
                     "network_key_file": key, "static_peers": static_peers, "provide": provide,
                     "dns_seeds": ["none"], "pex": False},
            "backends": backends,
            "resources": {"prioritize_own_use": False, "accept_public_tasks": False,
                          "hardware": {"max_parallel_jobs": 8, "gpu_util_mean_max": 0, "ram_reserve_gib": 0,
                                       "temperature_stop_c": 0},
                          "schedule": {"windows": [], "gpu_minutes_per_day": 0},
                          "energy": {"mode": "off"}},
            "tasks": {"pattern": "draft_verify_synthesize", "deadline_s": self.args.deadline,
                      "max_tokens": self.args.max_tokens},
        }
        if coop:
            cfg["cooperation"] = coop
        with open(self.cfg, "w") as f:
            json.dump(cfg, f)  # JSON ist gültiges YAML

    def start(self):
        log = open(self.log, "a")
        self.proc = subprocess.Popen([self.args.bin, "run", "-config", self.cfg], stdout=log, stderr=log)
        for _ in range(200):
            try:
                return get(f"http://127.0.0.1:{self.gw}/api/status")
            except Exception:
                time.sleep(0.1)
        raise RuntimeError(f"{self.name} startet nicht")

    def stop(self):
        if self.proc and self.proc.poll() is None:
            self.proc.terminate()
            try:
                self.proc.wait(15)
            except subprocess.TimeoutExpired:
                self.proc.kill()
                self.proc.wait()


def parse_agent(spec):
    """name=url|modell|familie|skills[|preloaded]"""
    name, rest = spec.split("=", 1)
    parts = rest.split("|")
    url, model, family, skills = parts[:4]
    return {"backend": name, "url": url, "model": model, "family": family, "skills": skills.split(","),
            "preloaded": "preloaded" in parts[4:]}


def canary_lines(path):
    """Logzeilen „kanarie“ des Koordinators (slog-Textformat)."""
    out = []
    pat = re.compile(r'(\S+?)=("(?:[^"\\]|\\.)*"|\S+)')
    with open(path, errors="replace") as f:
        for line in f:
            if 'msg=kanarie' not in line and 'msg="kanarie' not in line:
                continue
            kv = {k: v.strip('"') for k, v in pat.findall(line)}
            kv["msg"] = kv.get("msg", "")
            # Peer-ID vorn im Agenten entfernen (Rohdaten kommen ins öffentliche Repo)
            if kv.get("agent", "").startswith("12D3Koo"):
                kv["agent"] = kv["agent"].split("/", 1)[-1]
            out.append(kv)
    return out


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--bin", required=True)
    ap.add_argument("--workdir", required=True)
    ap.add_argument("--agents", action="append", required=True,
                    help="name=url|modell|familie|skills[|preloaded]; mehrfach")
    ap.add_argument("--tasks", type=int, default=80)
    ap.add_argument("--canary-rate", type=float, default=0.25)
    ap.add_argument("--newcomer-rate", type=float, default=0.5)
    ap.add_argument("--deadline", type=int, default=300)
    ap.add_argument("--max-tokens", type=int, default=4096)
    ap.add_argument("--seed", type=int, default=1)
    ap.add_argument("--code", action="store_true", help="Code-Aufträge statt Rechenaufgaben")
    ap.add_argument("--port-base", type=int, default=4760)
    ap.add_argument("--report-only", action="store_true", help="nur report.md aus einem fertigen Lauf erzeugen")
    args = ap.parse_args()
    if args.report_only:
        with open(os.path.join(args.workdir, "profile.json")) as f:
            report(args, json.load(f))
        return
    args.bin = os.path.abspath(args.bin)
    os.makedirs(args.workdir, exist_ok=True)
    key = os.path.join(args.workdir, "swarm.key")
    if not os.path.exists(key):
        subprocess.run([args.bin, "psk", key], check=True, stdout=subprocess.DEVNULL)

    agents = [parse_agent(s) for s in args.agents]
    backends = {}
    for a in agents:
        b = backends.setdefault(a["backend"], {"name": a["backend"], "url": a["url"], "timeout_s": args.deadline,
                                               "preloaded": a["preloaded"], "models": []})
        b["models"].append({"name": a["model"], "family": a["family"], "skills": a["skills"],
                            "context": 32768, "offer": True})

    coord = Node(args, "koordinator", args.port_base)
    coord.write_config(key, [], [], False, {"selection": "bandit", "canary_rate": args.canary_rate,
                                             "canary_newcomer_rate": args.newcomer_rate})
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
        except Exception:
            seen = set()
        if want <= seen:
            break
        if time.time() - t0 > 60:
            raise RuntimeError(f"agenten fehlen beim koordinator: {want - seen}")
        time.sleep(0.5)

    rng = random.Random(args.seed)
    math_skills = sorted({s for a in agents for s in a["skills"] if s in ("reasoning.math", "general")})
    out = open(os.path.join(args.workdir, "tasks.jsonl"), "a")
    try:
        for i in range(args.tasks):
            r = {"i": i}
            if i % 2 == 0 and args.code:
                prompt, r["skill"] = rng.choice(CODE), "code.python"
            elif i % 2 == 0:
                form, fn = rng.choice(WORD)
                a, b, c = rng.randint(12, 999), rng.randint(3, 99), rng.randint(10, 999)
                prompt, r["expected"] = form.format(a=a, b=b, c=c), fn(a, b, c)
                r["skill"] = "reasoning.math" if "reasoning.math" in math_skills else "general"
            else:
                prompt, r["skill"] = rng.choice(GENERAL), "general"
            begin = time.time()
            try:
                ans = post(f"http://127.0.0.1:{coord.gw}/v1/chat/completions",
                           {"model": "swarmainet/draft_verify_synthesize", "max_tokens": args.max_tokens,
                            "messages": [{"role": "user", "content": prompt}]},
                           {"X-SwarmAiNet-Skill": r["skill"], "X-SwarmAiNet-Privacy": "trusted",
                            "X-SwarmAiNet-Trace": "1"}, timeout=args.deadline + 60)
                sw = ans.get("swarmainet") or {}
                r["verdict"] = sw.get("verdict", "")
                r["steps"] = [{"role": s.get("role"), "agent": s.get("agent_id"), "status": s.get("status"),
                               "verdict": s.get("verdict", ""), "ms": s.get("duration_ms"),
                               **({"number": last_number(s.get("output", ""))}
                                  if "expected" in r and s.get("role") == "specialist" else {})}
                              for s in sw.get("steps") or []]
                r["ok"] = True
            except urllib.error.HTTPError as e:
                r["ok"], r["error"] = False, e.read().decode(errors="replace")[:300]
            except Exception as e:
                r["ok"], r["error"] = False, str(e)[:300]
            r["ms"] = int((time.time() - begin) * 1000)
            out.write(json.dumps(r, ensure_ascii=False) + "\n")
            out.flush()
            spec = next((s for s in r.get("steps", []) if s["role"] == "specialist"), {})
            print(f"{i + 1}/{args.tasks} {r['skill']:<15} {spec.get('agent', '-'):<45} "
                  f"{'ok' if r['ok'] else 'fehler'} {r['ms'] / 1000:.0f} s", flush=True)
        # laufende Kanarien abwarten
        time.sleep(min(180, args.deadline))
        prof = get(f"http://127.0.0.1:{coord.gw}/api/profile")
        with open(os.path.join(args.workdir, "profile.json"), "w") as f:
            json.dump(prof, f, indent=1, ensure_ascii=False)
    finally:
        out.close()
        prov.stop()
        coord.stop()

    report(args, prof)


def report(args, prof):
    tasks = [json.loads(x) for x in open(os.path.join(args.workdir, "tasks.jsonl"))]
    lines = canary_lines(os.path.join(args.workdir, "koordinator", "node.log"))
    with open(os.path.join(args.workdir, "canaries.jsonl"), "w") as f:
        for kv in lines:
            f.write(json.dumps(kv, ensure_ascii=False) + "\n")

    def short(key):
        return key.split("/", 1)[-1] if key.startswith("12D3Koo") else key

    stat = {}
    for kv in lines:
        role = "prüfer" if kv.get("prüfer") == "true" else "ersteller"
        s = stat.setdefault((short(kv.get("agent", "")), role), {"n": 0, "ok": 0, "none": 0})
        if kv["msg"] == "kanarie":
            s["n"] += 1
            s["ok"] += kv.get("richtig") == "true"
        else:
            s["none"] += 1
    real = {}
    for t in tasks:
        if "expected" not in t:
            continue
        for s in t.get("steps", []):
            if s["role"] == "specialist" and s["status"] != "failed":
                x = real.setdefault(s["agent"], {"n": 0, "ok": 0})
                x["n"] += 1
                x["ok"] += s.get("number") == t["expected"]
    picks = {}
    for t in tasks:
        for s in t.get("steps", []):
            picks.setdefault((s["agent"], s["role"]), 0)
            picks[(s["agent"], s["role"])] += 1

    # Kanarien je Fähigkeit (Rechnen oder Code), damit beide getrennt lesbar sind
    by_skill = {}
    for kv in lines:
        if kv["msg"] != "kanarie":
            continue
        role = "prüfer" if kv.get("prüfer") == "true" else "ersteller"
        s = by_skill.setdefault((short(kv.get("agent", "")), kv.get("skill", ""), role), [0, 0])
        s[0] += 1
        s[1] += kv.get("richtig") == "true"
    L = [f"Kanarien auf Hardware: {len(tasks)} Aufträge draft_verify_synthesize, canary_rate {args.canary_rate}, "
         f"canary_newcomer_rate {args.newcomer_rate}, Startwert {args.seed}", "",
         f"Aufträge beantwortet: {sum(t['ok'] for t in tasks)}/{len(tasks)}; "
         f"Kanarien verbucht: {sum(1 for k in lines if k['msg'] == 'kanarie')}, ohne Signal: "
         f"{sum(1 for k in lines if k['msg'] != 'kanarie')}", "",
         "| Agent | Rolle | gewählt | Kanarien | richtig | ohne Signal | echte Rechenaufgaben richtig |",
         "|---|---|---|---|---|---|---|"]
    keys = sorted({(a, r) for a, r in picks} | {(a, "verifier" if r == "prüfer" else "specialist")
                                                    for a, r in stat})
    for agent, role in keys:
        rr = real.get(agent) if role == "specialist" else None
        real_ok = f"{rr['ok']}/{rr['n']}" if rr else "–"
        if role in ("specialist", "verifier"):
            s = stat.get((agent, "prüfer" if role == "verifier" else "ersteller"), {"n": 0, "ok": 0, "none": 0})
            can = f"{s['n']} | {s['ok']} | {s['none']}"
        else:  # Kanarien gibt es nur für Ersteller und Prüfer
            can = "– | – | –"
        L.append(f"| {agent} | {role} | {picks.get((agent, role), 0)} | {can} | {real_ok} |")
    L += ["", "Kanarien je Fähigkeit:", "", "| Agent | Fähigkeit | Rolle | Kanarien | richtig |", "|---|---|---|---|---|"]
    for (agent, skill, role), (n, ok) in sorted(by_skill.items()):
        L.append(f"| {agent} | {skill} | {role} | {n} | {ok} |")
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
