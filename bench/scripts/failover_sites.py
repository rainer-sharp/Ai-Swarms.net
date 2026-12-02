#!/usr/bin/env python3
# SPDX-License-Identifier: AGPL-3.0-or-later
# Copyright (C) 2026 Rainer Sestig und Mitwirkende.
"""Messung Verfügbarkeit über Standorte (spec/measurement-plan.md,
„Availability: failover between providers“), Ergänzung zu failover_hw.py.

Die Knoten laufen auf verschiedenen Rechnern in einem eigenen privaten
Testnetz (eigener Schlüssel) und finden sich über einen Helfer. Jeder
Standort startet einen Anbieter, der sich selbst nach dem gemeinsamen Plan
abschießt und neu startet; ein Koordinator stellt in festem Takt Anfragen.
Alle Rechner richten sich nach derselben Startzeit (Unix-Zeit, per NTP
gestellte Uhren) und demselben Startwert, so dass jeder den Plan der
anderen kennt, ohne dass sie miteinander reden.

Drei Phasen hintereinander: Phase 1 nutzt nur Anbieter 1, Phase 2 die
Anbieter 1 und 2, Phase 3 alle drei (X-SwarmAiNet-Agents). Die Anbieter
laufen und fallen über alle Phasen aus.

  # je Standort (Index 1, 2, 3; gleiche --start, --seed, --key, --helper)
  python3 failover_sites.py provider --index 1 --bin ./swarmainet \\
      --backend http://<modellserver>:8000/v1 --model <modell> --port 4747 \\
      --key swarm.key --helper /dns/<helfer>/tcp/4715/p2p/<id> --start <unix-zeit>
  # Koordinator
  python3 failover_sites.py coordinator --bin ./swarmainet --model <modell> \\
      --key swarm.key --helper ... --start <unix-zeit> --workdir <verzeichnis>
"""

import argparse
import json
import os
import random
import signal
import subprocess
import sys
import threading
import time
import urllib.error

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from failover_hw import KINDS, Proxy, get, pct, plan, post, wilson  # noqa: E402

NETWORK = "failover-test"


def node_config(args, workdir, port, backends, provide):
    cfg = {
        "node": {"data_dir": workdir, "listen": [f"/ip4/0.0.0.0/tcp/{port}", f"/ip6/::/tcp/{port}"],
                 "gateway": f"127.0.0.1:{port + 3000}", "network_id": NETWORK, "mdns": False,
                 "network_key_file": os.path.abspath(args.key), "static_peers": [args.helper],
                 "provide": provide, "dns_seeds": ["none"], "pex": True},
        "backends": backends,
        "resources": {"prioritize_own_use": False, "accept_public_tasks": False,
                      "hardware": {"max_parallel_jobs": 8, "gpu_util_mean_max": 0, "ram_reserve_gib": 0,
                                   "temperature_stop_c": 0},
                      "schedule": {"windows": [], "gpu_minutes_per_day": 0},
                      "energy": {"mode": "off"}},
        "tasks": {"pattern": "single", "deadline_s": args.deadline, "max_tokens": args.max_tokens},
    }
    os.makedirs(workdir, exist_ok=True)
    path = os.path.join(workdir, "config.yaml")
    with open(path, "w") as f:
        json.dump(cfg, f)  # JSON ist gültiges YAML
    return path


class Node:
    def __init__(self, binary, cfg, workdir, gw):
        self.binary, self.cfg, self.workdir, self.gw, self.proc = binary, cfg, workdir, gw, None

    def start(self):
        log = open(os.path.join(self.workdir, "node.log"), "a")
        self.proc = subprocess.Popen([self.binary, "run", "-config", self.cfg], stdout=log, stderr=log)
        for _ in range(300):
            try:
                return get(f"http://127.0.0.1:{self.gw}/api/status")
            except Exception:
                time.sleep(0.1)
        raise RuntimeError("knoten startet nicht")

    def stop(self, sig=signal.SIGTERM):
        if self.proc and self.proc.poll() is None:
            self.proc.send_signal(sig)
            try:
                self.proc.wait(10)
            except subprocess.TimeoutExpired:
                self.proc.kill()
                self.proc.wait()


def plans(args, n):
    total = args.phase_seconds * len(args.k)
    return [plan(random.Random(args.seed * 1000 + i), total, args.mean_up, args.mean_down, i - 1)
            for i in range(1, n + 1)]


def provider(args):
    wd = os.path.abspath(args.workdir)
    px = Proxy(args.port + 14000, args.backend)
    backends = [{"name": f"fo{args.index}", "url": f"http://127.0.0.1:{args.port + 14000}/v1", "preloaded": True,
                 "models": [{"name": args.model, "family": "qwen", "skills": ["general"],
                             "context": 32768, "offer": True}]}]
    node = Node(os.path.abspath(args.bin), node_config(args, wd, args.port, backends, True), wd, args.port + 3000)
    node.start()
    my = plans(args, args.index)[args.index - 1]
    t0 = args.start
    print(f"anbieter {args.index} läuft; {len(my)} ausfälle geplant, start in {t0 - time.time():.0f} s", flush=True)
    log = open(os.path.join(wd, f"provider-{args.index}.jsonl"), "a")
    for start, end, kind in my:
        time.sleep(max(0, t0 + start - time.time()))
        if kind == "kill -9":
            node.stop(signal.SIGKILL)
        elif kind == "sigterm":
            node.stop(signal.SIGTERM)
        elif kind == "pause":
            post(f"http://127.0.0.1:{node.gw}/api/pause")
        else:
            px.blocked = True
        time.sleep(max(0, t0 + end - time.time()))
        rejoin = None
        if kind in ("kill -9", "sigterm"):
            back = time.time()
            node.start()
            while px.last < back and time.time() - back < 120:
                time.sleep(0.2)
            rejoin = round(time.time() - back, 2) if px.last >= back else None
        elif kind == "pause":
            post(f"http://127.0.0.1:{node.gw}/api/resume")
        else:
            px.blocked = False
        log.write(json.dumps({"index": args.index, "start_s": round(start, 2), "end_s": round(end, 2),
                              "kind": kind, "rejoin_s": rejoin}) + "\n")
        log.flush()
        print(f"{kind} {start:.0f}–{end:.0f} s, wieder genutzt nach {rejoin} s", flush=True)
    time.sleep(max(0, t0 + args.phase_seconds * len(args.k) + 30 - time.time()))
    node.stop()
    px.srv.shutdown()


def coordinator(args):
    wd = os.path.abspath(args.workdir)
    n = max(args.k)
    node = Node(os.path.abspath(args.bin), node_config(args, os.path.join(wd, "koordinator"), args.port, [], False),
                os.path.join(wd, "koordinator"), args.port + 3000)
    node.start()
    agents = [f"fo{i}/{args.model}" for i in range(1, n + 1)]

    def visible():
        try:
            st = get(f"http://127.0.0.1:{node.gw}/api/status")
        except Exception:
            return set()
        return {a["agent_id"] for p in st["peers"] for a in (p.get("agents") or [])}

    while time.time() < args.start:
        print(f"sichtbar: {sorted(visible() & set(agents))}, start in {args.start - time.time():.0f} s", flush=True)
        time.sleep(min(15, max(0.1, args.start - time.time())))
    pl = plans(args, n)
    reqs, lock = [], threading.Lock()

    def request(phase, k, at):
        begin = time.time()
        down = sum(1 for p in pl[:k] for (s, e, _) in p if s <= at < e)
        r = {"k": k, "at_s": round(at, 2), "providers_down": down}
        try:
            ans = post(f"http://127.0.0.1:{node.gw}/v1/chat/completions",
                       {"model": "swarmainet/single", "max_tokens": args.max_tokens,
                        "messages": [{"role": "user", "content": "Reply with the single word: ok"}]},
                       {"X-SwarmAiNet-Agents": ",".join(agents[:k]), "X-SwarmAiNet-Privacy": "trusted"},
                       timeout=args.deadline + 30)
            r["ok"] = bool((ans.get("choices") or [{}])[0].get("message", {}).get("content", "").strip())
            steps = (ans.get("swarmainet") or {}).get("steps") or []
            done = [s for s in steps if s.get("status") != "failed"]
            if done:
                r["agent"] = done[-1].get("agent_id")
            r["failed_attempts"] = len(steps) - len(done)
            if not r["ok"]:
                r["error"] = json.dumps(ans)[:300]
        except urllib.error.HTTPError as e:
            r["ok"], r["error"] = False, e.read().decode(errors="replace")[:300]
        except Exception as e:
            r["ok"], r["error"] = False, str(e)[:300]
        r["latency_ms"] = int((time.time() - begin) * 1000)
        with lock:
            reqs.append(r)

    workers = []
    for phase, k in enumerate(args.k):
        at = phase * args.phase_seconds
        while at < (phase + 1) * args.phase_seconds:
            time.sleep(max(0, args.start + at - time.time()))
            w = threading.Thread(target=request, args=(phase, k, at))
            w.start()
            workers.append(w)
            at += args.interval
        print(f"phase k={k} gestellt", flush=True)
    for w in workers:
        w.join()
    node.stop()
    with open(os.path.join(wd, "requests.jsonl"), "w") as f:
        for r in sorted(reqs, key=lambda r: r["at_s"]):
            f.write(json.dumps(r) + "\n")

    u = args.mean_down / (args.mean_up + args.mean_down)
    lines = [f"Über Standorte: {args.phase_seconds:.0f} s je Aufbau, Startwert {args.seed}, Anfrage alle "
             f"{args.interval} s, Frist {args.deadline} s, Modell {args.model}, u = {u:.2f} (Plan)", "",
             "| k | Anfragen | beantwortet | 95 % | Ziel 1 − u^k | Zeit mit allen k weg | beantwortet, solange "
             "mindestens einer da war | Latenz Median/P95 ms (ohne Ausfall) | mit Ausfall | Antworten je Anbieter |",
             "|---|---|---|---|---|---|---|---|---|---|"]
    for k in args.k:
        rs = [r for r in reqs if r["k"] == k]
        ok = [r for r in rs if r["ok"]]
        some = [r for r in rs if r["providers_down"] < k]
        low, high = wilson(len(ok), len(rs))
        lat = [r["latency_ms"] for r in ok if r["providers_down"] == 0]
        lat_out = [r["latency_ms"] for r in ok if r["providers_down"] > 0]
        per = {a: sum(1 for r in ok if r.get("agent") == a) for a in agents[:k]}
        lines.append(f"| {k} | {len(rs)} | {100 * len(ok) / len(rs):.1f} % | [{100 * low:.1f}; {100 * high:.1f}] | "
                     f"{100 * (1 - u ** k):.1f} % | {100 * (len(rs) - len(some)) / len(rs):.1f} % | "
                     f"{100 * sum(r['ok'] for r in some) / max(1, len(some)):.1f} % | {pct(lat, 50)} / {pct(lat, 95)} | "
                     f"{pct(lat_out, 50)} / {pct(lat_out, 95)} | "
                     + ", ".join(f"{a.split('/')[0]} {c}" for a, c in per.items()) + " |")
    report = "\n".join(lines) + "\n"
    with open(os.path.join(wd, "report.md"), "w") as f:
        f.write(report)
    print(report)


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("role", choices=["provider", "coordinator"])
    ap.add_argument("--bin", required=True)
    ap.add_argument("--model", required=True)
    ap.add_argument("--key", required=True, help="Schlüssel des Testnetzes (swarmainet psk)")
    ap.add_argument("--helper", required=True, help="Multiadresse des Helfers mit /p2p/<id>")
    ap.add_argument("--start", type=float, required=True, help="gemeinsame Startzeit (Unix-Zeit)")
    ap.add_argument("--workdir", default="failover-sites")
    ap.add_argument("--index", type=int, help="Anbieter 1, 2 oder 3")
    ap.add_argument("--backend", help="OpenAI-kompatibler Server des Anbieters")
    ap.add_argument("--port", type=int, default=4740, help="P2P-Port; Gateway +3000, Proxy +14000")
    ap.add_argument("--k", default="1,2,3")
    ap.add_argument("--phase-seconds", type=float, default=300)
    ap.add_argument("--interval", type=float, default=2.0)
    ap.add_argument("--deadline", type=int, default=60)
    ap.add_argument("--max-tokens", type=int, default=4096)
    ap.add_argument("--mean-up", type=float, default=40.0)
    ap.add_argument("--mean-down", type=float, default=10.0)
    ap.add_argument("--seed", type=int, default=1)
    args = ap.parse_args()
    args.k = [int(x) for x in args.k.split(",")]
    if args.role == "provider":
        if not args.index or not args.backend:
            ap.error("provider braucht --index und --backend")
        provider(args)
    else:
        coordinator(args)


if __name__ == "__main__":
    main()
