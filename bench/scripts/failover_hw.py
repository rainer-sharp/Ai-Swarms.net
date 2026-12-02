#!/usr/bin/env python3
# SPDX-License-Identifier: AGPL-3.0-or-later
# Copyright (C) 2026 Rainer Sestig und Mitwirkende.
"""Messung Verfügbarkeit auf Hardware (spec/measurement-plan.md, „Availability:
failover between providers“).

Startet in einem eigenen Arbeitsverzeichnis ein eigenes privates Testnetz
(eigener Schlüssel, eigene Ports): einen Koordinator ohne Modell und k
Anbieter, die alle dasselbe Modell eines OpenAI-kompatiblen Servers anbieten.
Jeder Anbieter erreicht das Backend über einen kleinen Proxy, der sich
sperren lässt. Nach einem festen Plan mit Startwert fallen Anbieter aus
(kill -9, SIGTERM, Pause des Ressourcenmanagers, gesperrtes Backend), während
in festem Takt Anfragen an den Koordinator gehen.

  python3 bench/scripts/failover_hw.py --bin ./swarmainet \\
      --backend http://host-a:8000/v1 --model nvidia/Qwen3.8-Flash-Next-FP4-Local \\
      --workdir /tmp/failover-hw --k 1,2,3 --seconds 300

Ergebnis: requests.jsonl und report.md im Arbeitsverzeichnis. Laufende
Knoten des Rechners bleiben unberührt; das Skript nutzt die Ports ab
--port-base (Standard 4740, Gateways ab 7740, Proxys ab 18740).
"""

import argparse
import http.server
import json
import math
import os
import random
import signal
import statistics
import subprocess
import threading
import time
import urllib.error
import urllib.request

KINDS = ["kill -9", "sigterm", "pause", "backend gesperrt"]


def post(url, body=None, headers=None, timeout=10):
    data = json.dumps(body).encode() if body is not None else b""
    req = urllib.request.Request(url, data=data, method="POST",
                                 headers={"Content-Type": "application/json", **(headers or {})})
    with urllib.request.urlopen(req, timeout=timeout) as r:
        return json.loads(r.read() or b"{}")


def get(url, timeout=5):
    with urllib.request.urlopen(url, timeout=timeout) as r:
        return json.loads(r.read())


class Proxy:
    """Leitet an das Backend weiter; gesperrt antwortet er mit 500."""

    def __init__(self, port, backend):
        self.blocked = False
        self.last = 0.0  # Zeitpunkt der letzten Chat-Anfrage
        proxy = self

        class H(http.server.BaseHTTPRequestHandler):
            def log_message(self, *a):
                pass

            def forward(self, method):
                n = int(self.headers.get("Content-Length") or 0)
                body = self.rfile.read(n) if n else None
                if "chat/completions" in self.path:
                    proxy.last = time.time()
                if proxy.blocked:
                    self.send_error(500, "backend gesperrt")
                    return
                url = backend.rstrip("/") + self.path.removeprefix("/v1")
                hdr = {k: v for k, v in self.headers.items() if k.lower() in ("content-type", "authorization")}
                try:
                    with urllib.request.urlopen(urllib.request.Request(url, data=body, method=method, headers=hdr),
                                                timeout=600) as r:
                        data, status, ctype = r.read(), r.status, r.headers.get("Content-Type", "application/json")
                except urllib.error.HTTPError as e:
                    data, status, ctype = e.read(), e.code, "application/json"
                except Exception as e:  # Backend nicht erreichbar
                    self.send_error(502, str(e)[:100])
                    return
                self.send_response(status)
                self.send_header("Content-Type", ctype)
                self.send_header("Content-Length", str(len(data)))
                self.end_headers()
                self.wfile.write(data)

            def do_GET(self):
                self.forward("GET")

            def do_POST(self):
                self.forward("POST")

        class Server(http.server.ThreadingHTTPServer):
            def handle_error(self, request, client_address):
                # Ein Anbieter, der per kill -9 wegfällt, reißt die Verbindung ab;
                # das ist gewollt und kein Fehler des Proxys.
                pass

        self.srv = Server(("127.0.0.1", port), H)
        threading.Thread(target=self.srv.serve_forever, daemon=True).start()


class Instance:
    def __init__(self, args, work, name, port, gw):
        self.args, self.name, self.port, self.gw = args, name, port, gw
        self.dir = os.path.join(work, name)
        os.makedirs(self.dir, exist_ok=True)
        self.cfg = os.path.join(self.dir, "config.yaml")
        self.proc = None

    def write_config(self, key, backends, static_peers, provide):
        cfg = {
            "node": {"data_dir": self.dir, "listen": [f"/ip4/127.0.0.1/tcp/{self.port}"],
                     "gateway": f"127.0.0.1:{self.gw}", "network_id": "failover-test", "mdns": False,
                     "network_key_file": key, "static_peers": static_peers, "provide": provide,
                     "dns_seeds": ["none"], "pex": False},
            "backends": backends,
            "resources": {"prioritize_own_use": False, "accept_public_tasks": False,
                          "hardware": {"max_parallel_jobs": 8, "gpu_util_mean_max": 0, "ram_reserve_gib": 0,
                                       "temperature_stop_c": 0},
                          "schedule": {"windows": [], "gpu_minutes_per_day": 0},
                          "energy": {"mode": "off"}},
            "tasks": {"pattern": "single", "deadline_s": self.args.deadline, "max_tokens": self.args.max_tokens},
        }
        with open(self.cfg, "w") as f:
            json.dump(cfg, f)  # JSON ist gültiges YAML

    def start(self):
        log = open(os.path.join(self.dir, "node.log"), "a")
        self.proc = subprocess.Popen([self.args.bin, "run", "-config", self.cfg], stdout=log, stderr=log)
        for _ in range(200):
            try:
                return get(f"http://127.0.0.1:{self.gw}/api/status")
            except Exception:
                time.sleep(0.1)
        raise RuntimeError(f"{self.name} startet nicht")

    def stop(self, sig=signal.SIGTERM):
        if self.proc and self.proc.poll() is None:
            self.proc.send_signal(sig)
            try:
                self.proc.wait(10)
            except subprocess.TimeoutExpired:
                self.proc.kill()
                self.proc.wait()


def plan(rng, duration, mean_up, mean_down, first):
    out, t, i = [], rng.expovariate(1 / mean_up), first
    while t < duration:
        down = max(2.0, rng.expovariate(1 / mean_down))
        out.append((t, min(t + down, duration), KINDS[i % len(KINDS)]))
        t += down + rng.expovariate(1 / mean_up)
        i += 1
    return out


def wilson(x, n, z=1.959964):
    if n == 0:
        return 0, 0
    p = x / n
    c = (p + z * z / (2 * n)) / (1 + z * z / n)
    h = z / (1 + z * z / n) * math.sqrt(p * (1 - p) / n + z * z / (4 * n * n))
    return c - h, c + h


def pct(v, p):
    if not v:
        return 0
    v = sorted(v)
    return v[min(len(v) - 1, len(v) * p // 100)]


def run(args, k, work, key):
    base = args.port_base
    coord = Instance(args, work, f"k{k}-koordinator", base, base + 3000)
    coord.write_config(key, [], [], False)
    st = coord.start()
    caddr = f"/ip4/127.0.0.1/tcp/{base}/p2p/{st['peer_id']}"
    provs, proxies = [], []
    for i in range(k):
        px = Proxy(base + 14000 + 1 + i, args.backend)
        p = Instance(args, work, f"k{k}-anbieter{i + 1}", base + 1 + i, base + 3001 + i)
        p.write_config(key, [{"name": "fo", "url": f"http://127.0.0.1:{base + 14001 + i}/v1", "preloaded": True,
                              "models": [{"name": args.model, "family": "qwen", "skills": ["general"],
                                          "context": 32768, "offer": True}]}], [caddr], True)
        p.start()
        provs.append(p)
        proxies.append(px)
    agent = f"fo/{args.model}"

    def agents():
        try:
            return sum(1 for p in get(f"http://127.0.0.1:{coord.gw}/api/status")["peers"]
                       for a in (p.get("agents") or []) if a["agent_id"] == agent)
        except Exception:
            return -1

    t_wait = time.time()
    while agents() < k:
        if time.time() - t_wait > 60:
            raise RuntimeError("anbieter erscheinen nicht beim koordinator")
        time.sleep(0.5)

    plans = [plan(random.Random(args.seed * 1000 + i + 1), args.seconds, args.mean_up, args.mean_down, i)
             for i in range(k)]
    counts = {kind: sum(1 for pl in plans for o in pl if o[2] == kind) for kind in KINDS}
    down_total = sum(o[1] - o[0] for pl in plans for o in pl)
    t0 = time.time()
    rejoin, lock = [], threading.Lock()

    def control(i):
        p, px = provs[i], proxies[i]
        for start, end, kind in plans[i]:
            time.sleep(max(0, t0 + start - time.time()))
            if kind == "kill -9":
                p.stop(signal.SIGKILL)
            elif kind == "sigterm":
                p.stop(signal.SIGTERM)
            elif kind == "pause":
                post(f"http://127.0.0.1:{p.gw}/api/pause")
            else:
                px.blocked = True
            time.sleep(max(0, t0 + end - time.time()))
            if kind in ("kill -9", "sigterm"):
                back = time.time()
                p.start()
                while px.last < back and time.time() - back < 120:
                    time.sleep(0.2)
                with lock:
                    rejoin.append(time.time() - back)
            elif kind == "pause":
                post(f"http://127.0.0.1:{p.gw}/api/resume")
            else:
                px.blocked = False

    def down_at(t):
        return sum(1 for pl in plans for (s, e, _) in pl if s <= t < e)

    reqs = []

    def request(at):
        begin = time.time()
        r = {"k": k, "at_s": round(at, 2), "providers_down": down_at(at)}
        try:
            ans = post(f"http://127.0.0.1:{coord.gw}/v1/chat/completions",
                       {"model": "swarmainet/single", "max_tokens": args.max_tokens,
                        "messages": [{"role": "user", "content": "Reply with the single word: ok"}]},
                       {"X-SwarmAiNet-Agents": agent, "X-SwarmAiNet-Privacy": "trusted"}, timeout=args.deadline + 30)
            r["ok"] = bool((ans.get("choices") or [{}])[0].get("message", {}).get("content", "").strip())
            if not r["ok"]:
                r["error"] = json.dumps(ans)[:300]
        except urllib.error.HTTPError as e:
            r["ok"], r["error"] = False, e.read().decode(errors="replace")[:300]
        except Exception as e:
            r["ok"], r["error"] = False, str(e)[:300]
        r["latency_ms"] = int((time.time() - begin) * 1000)
        with lock:
            reqs.append(r)

    ctl = [threading.Thread(target=control, args=(i,)) for i in range(k)]
    for c in ctl:
        c.start()
    workers, at = [], 0.0
    while at < args.seconds:
        time.sleep(max(0, t0 + at - time.time()))
        w = threading.Thread(target=request, args=(at,))
        w.start()
        workers.append(w)
        at += args.interval
    for w in workers:
        w.join()
    for c in ctl:
        c.join()
    for p in provs:
        p.stop()
    coord.stop()
    for px in proxies:
        px.srv.shutdown()
        px.srv.server_close()

    ok = [r for r in reqs if r["ok"]]
    low, high = wilson(len(ok), len(reqs))
    lat = [r["latency_ms"] for r in ok if r["providers_down"] == 0]
    lat_out = [r["latency_ms"] for r in ok if r["providers_down"] > 0]
    return reqs, {"k": k, "requests": len(reqs), "answered": len(ok), "share": len(ok) / len(reqs),
                  "low": low, "high": high, "target": 1 - (args.mean_down / (args.mean_up + args.mean_down)) ** k,
                  "p50": pct(lat, 50), "p95": pct(lat, 95), "p50_out": pct(lat_out, 50), "p95_out": pct(lat_out, 95),
                  "rejoin": rejoin, "outages": counts, "down_share": down_total / (k * args.seconds)}


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    ap.add_argument("--bin", required=True)
    ap.add_argument("--backend", required=True, help="OpenAI-kompatibler Server, z. B. http://host-a:8000/v1")
    ap.add_argument("--model", required=True)
    ap.add_argument("--workdir", required=True)
    ap.add_argument("--k", default="1,2,3")
    ap.add_argument("--seconds", type=float, default=300)
    ap.add_argument("--interval", type=float, default=2.0, help="Takt der Anfragen in s")
    ap.add_argument("--deadline", type=int, default=60, help="Frist je Anfrage in s (tasks.deadline_s)")
    ap.add_argument("--max-tokens", type=int, default=4096)
    ap.add_argument("--mean-up", type=float, default=40.0)
    ap.add_argument("--mean-down", type=float, default=10.0)
    ap.add_argument("--seed", type=int, default=1)
    ap.add_argument("--port-base", type=int, default=4740)
    args = ap.parse_args()
    args.bin = os.path.abspath(args.bin)
    os.makedirs(args.workdir, exist_ok=True)
    key = os.path.join(args.workdir, "swarm.key")
    if not os.path.exists(key):
        subprocess.run([args.bin, "psk", key], check=True, stdout=subprocess.DEVNULL)
    sums = []
    with open(os.path.join(args.workdir, "requests.jsonl"), "a") as f:
        for k in [int(x) for x in args.k.split(",")]:
            reqs, s = run(args, k, args.workdir, key)
            for r in reqs:
                f.write(json.dumps(r) + "\n")
            sums.append(s)
            print(f"k={k}: {s['answered']}/{s['requests']} beantwortet", flush=True)
    u = args.mean_down / (args.mean_up + args.mean_down)
    lines = [f"Hardware: {args.seconds:.0f} s je Aufbau, Startwert {args.seed}, Anfrage alle {args.interval} s, "
             f"Frist {args.deadline} s, Modell {args.model}, u = {u:.2f} (Plan)", "",
             "| k | Anfragen | beantwortet | 95 % | Ziel 1 − u^k | Latenz Median/P95 ms (ohne Ausfall) | mit Ausfall "
             "| Wiederaufnahme s (Median/max) | Ausfälle | tatsächlicher Ausfallanteil |",
             "|---|---|---|---|---|---|---|---|---|---|"]
    for s in sums:
        rj = f"{statistics.median(s['rejoin']):.1f} / {max(s['rejoin']):.1f}" if s["rejoin"] else "–"
        out = ", ".join(f"{kind} {s['outages'][kind]}" for kind in KINDS)
        lines.append(f"| {s['k']} | {s['requests']} | {100 * s['share']:.1f} % | [{100 * s['low']:.1f}; "
                     f"{100 * s['high']:.1f}] | {100 * s['target']:.1f} % | {s['p50']} / {s['p95']} | "
                     f"{s['p50_out']} / {s['p95_out']} | {rj} | {out} | {100 * s['down_share']:.1f} % |")
    report = "\n".join(lines) + "\n"
    with open(os.path.join(args.workdir, "report.md"), "w") as f:
        f.write(report)
    print(report)


if __name__ == "__main__":
    main()
