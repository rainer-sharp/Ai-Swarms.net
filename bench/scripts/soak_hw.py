#!/usr/bin/env python3
# SPDX-License-Identifier: AGPL-3.0-or-later
# Copyright (C) 2026 Rainer Sestig und Mitwirkende.
"""Langzeittest mit wechselnden Teilnehmern: Bleiben Speicher, Goroutinen und
Dateien eines Knotens begrenzt, wenn ständig neue Peers kommen und gehen?

Startet auf einem Rechner ein eigenes offenes Testnetz auf 127.0.0.1 (eigene
Ports und Daten, ohne DNS-Seed und mDNS): einen Koordinator ohne Modell, einen
festen Anbieter und --churners wechselnde Anbieter. Alle --churn Sekunden
endet einer (abwechselnd SIGTERM und kill -9), und ein neuer mit neuer
Identität nimmt seinen Platz ein. Das Backend ist künstlich und antwortet mit
festem Text; Modelle und GPU bleiben unberührt.

  go build -tags soak -o /tmp/swarmainet-soak ./cmd/swarmainet
  python3 bench/scripts/soak_hw.py run --bin /tmp/swarmainet-soak \\
      --workdir /tmp/soak --hours 24
  python3 bench/scripts/soak_hw.py report --workdir /tmp/soak

Ergebnis im Arbeitsverzeichnis: samples.jsonl (jede Minute), requests.jsonl,
Heap-Profile (heap-*.pb.gz) und die Daten der beiden festen Knoten. Die
wechselnden Knoten werden nach ihrem Ende gelöscht. SIGTERM beendet den Lauf
geordnet. Peer-IDs stehen nur in den Daten der Knoten.
"""

import argparse
import collections
import http.server
import json
import os
import re
import shutil
import signal
import statistics
import subprocess
import sys
import threading
import time
import urllib.error
import urllib.request

EMBED = "soak-embed"
stop = threading.Event()


def http_json(url, body=None, headers=None, timeout=10):
    data = json.dumps(body).encode() if body is not None else None
    req = urllib.request.Request(url, data=data, headers={"Content-Type": "application/json", **(headers or {})})
    with urllib.request.urlopen(req, timeout=timeout) as r:
        return json.loads(r.read() or b"{}")


class Backend(http.server.ThreadingHTTPServer):
    """Künstliches Backend. Der Pfad beginnt mit dem Namen des Knotens, damit
    sich zählen lässt, wer Arbeit bekam: http://…/<name>/v1/…"""

    daemon_threads = True
    request_queue_size = 128

    def __init__(self, port, latency, models):
        self.latency, self.models, self.lock = latency, models, threading.Lock()
        self.served = collections.Counter()
        super().__init__(("127.0.0.1", port), Handler)

    def handle_error(self, request, client_address):
        pass  # kill -9 reißt Verbindungen ab, das ist gewollt


class Handler(http.server.BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"
    timeout = 60

    def log_message(self, *a):
        pass

    def reply(self, obj, ctype="application/json"):
        data = obj if isinstance(obj, bytes) else json.dumps(obj).encode()
        self.send_response(200)
        self.send_header("Content-Type", ctype)
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def do_GET(self):
        if self.path.endswith("/v1/models"):
            self.reply({"data": [{"id": m} for m in self.server.models]})
        else:
            self.send_error(404)

    def do_POST(self):
        body = json.loads(self.rfile.read(int(self.headers.get("Content-Length") or 0)) or b"{}")
        name = self.path.split("/")[1]
        time.sleep(self.server.latency)
        with self.server.lock:
            self.server.served[name] += 1
        if self.path.endswith("/embeddings"):
            texts = body.get("input")
            n = len(texts) if isinstance(texts, list) else 1
            self.reply({"model": EMBED, "usage": {"prompt_tokens": 5 * n, "total_tokens": 5 * n},
                        "data": [{"index": i, "embedding": [0.6, 0.8, 0.0, 0.0]} for i in range(n)]})
            return
        usage = {"prompt_tokens": 10, "completion_tokens": 1}
        if body.get("stream"):
            events = [{"choices": [{"index": 0, "delta": {"role": "assistant", "content": "ok"}}]},
                      {"choices": [{"index": 0, "delta": {}, "finish_reason": "stop"}]},
                      {"choices": [], "usage": usage}]
            self.reply(b"".join(b"data: " + json.dumps(e).encode() + b"\n\n" for e in events) + b"data: [DONE]\n\n",
                       "text/event-stream")
            return
        self.reply({"choices": [{"message": {"role": "assistant", "content": "ok"}, "finish_reason": "stop"}],
                    "usage": usage})


class Node:
    def __init__(self, args, name, slot, backend_port):
        self.args, self.name, self.backend_port = args, name, backend_port
        self.port, self.gw, self.pprof = args.port_base + slot, args.port_base + 100 + slot, args.port_base + 200 + slot
        self.dir = os.path.join(args.workdir, name)
        self.proc = self.peer_id = None
        self.log_at, self.warnings, self.errors = 0, 0, 0  # bis hier ist das Log gezählt

    def write_config(self, model, bootstrap, trusted=(), server=False):
        """server: einer der beiden festen Knoten."""
        os.makedirs(self.dir, exist_ok=True)
        backends = []
        if model:
            models = [{"name": model, "family": "soak", "skills": ["general"], "context": 32768, "offer": True}]
            if server:  # Embeddings gehen nie an Fremde (spec/retrieval.md)
                models.append({"name": EMBED, "family": "soak-embed", "skills": ["retrieval.embed"], "context": 2048, "offer": True})
            backends = [{"name": "soak", "url": f"http://127.0.0.1:{self.backend_port}/{self.name}/v1", "models": models}]
        cfg = {
            "node": {"data_dir": self.dir, "gateway": f"127.0.0.1:{self.gw}", "network_id": "soak-test",
                     "listen": [f"/ip4/127.0.0.1/tcp/{self.port}", f"/ip4/127.0.0.1/udp/{self.port}/quic-v1"],
                     "mdns": False, "dns_seeds": ["none"], "bootstrap": bootstrap, "trusted_peers": list(trusted),
                     "announce_private": True, "dht_server": "true" if server else "auto", "relay_service": "false",
                     "provide": bool(model)},
            "backends": backends,
            "resources": {"prioritize_own_use": False, "accept_public_tasks": bool(model),
                          "hardware": {"max_parallel_jobs": 8, "gpu_util_mean_max": 0, "ram_reserve_gib": 0,
                                       "temperature_stop_c": 0},
                          "schedule": {"windows": [], "gpu_minutes_per_day": 0}, "energy": {"mode": "off"}},
            "tasks": {"pattern": "single", "deadline_s": self.args.deadline},
            # Kanarien wären hier sinnlos: Das künstliche Backend löst keine Aufgaben.
            "cooperation": {"canary_rate": 0, "canary_newcomer_rate": 0},
        }
        self.cfg = os.path.join(self.dir, "config.yaml")
        with open(self.cfg, "w") as f:
            json.dump(cfg, f)  # JSON ist gültiges YAML

    def start(self, pprof=False):
        env = {**os.environ}
        env.pop("SWARMAINET_PPROF", None)
        if pprof:
            env["SWARMAINET_PPROF"] = f"127.0.0.1:{self.pprof}"
        with open(os.path.join(self.dir, "node.log"), "a") as log:
            self.proc = subprocess.Popen([self.args.bin, "run", "-config", self.cfg], stdout=log, stderr=log, env=env)
        for _ in range(300):
            try:
                self.peer_id = self.status()["peer_id"]
                return
            except Exception:
                if self.proc.poll() is not None:
                    break
                time.sleep(0.1)
        raise RuntimeError(f"{self.name} startet nicht, siehe {self.dir}/node.log")

    def status(self):
        return http_json(f"http://127.0.0.1:{self.gw}/api/status", timeout=5)

    def addr(self):
        return f"/ip4/127.0.0.1/tcp/{self.port}/p2p/{self.peer_id}"

    def end(self, sig=signal.SIGTERM):
        if self.proc and self.proc.poll() is None:
            self.proc.send_signal(sig)
            try:
                self.proc.wait(15)
            except subprocess.TimeoutExpired:
                self.proc.kill()
                self.proc.wait()

    def chat(self, n=0):
        """Eine öffentliche Anfrage; Antwort: (ok, Auftrags-ID oder Fehler)."""
        try:
            ans = http_json(f"http://127.0.0.1:{self.gw}/v1/chat/completions",
                            {"model": "swarmainet/single", "messages": [{"role": "user", "content": f"Frage {n}: sag ok"}]},
                            {"X-SwarmAiNet-Privacy": "public"}, timeout=self.args.deadline + 15)
            return ans["choices"][0]["message"]["content"].strip() == "ok", ans["id"].removeprefix("chatcmpl-")
        except urllib.error.HTTPError as e:
            return False, e.read().decode(errors="replace")[:300]
        except Exception as e:
            return False, repr(e)[:300]

    def embed(self, n=0):
        try:
            ans = http_json(f"http://127.0.0.1:{self.gw}/v1/embeddings",
                            {"model": EMBED, "input": [f"Text {n}-{i}" for i in range(4)]},
                            {"X-SwarmAiNet-Privacy": "trusted"}, timeout=self.args.deadline + 15)
            return len(ans["data"]) == 4, ""
        except urllib.error.HTTPError as e:
            return False, e.read().decode(errors="replace")[:300]
        except Exception as e:
            return False, repr(e)[:300]

    def pprof_get(self, what):
        with urllib.request.urlopen(f"http://127.0.0.1:{self.pprof}/debug/pprof/{what}", timeout=30) as r:
            return r.read()

    def measure(self):
        m = {"alive": self.proc.poll() is None}
        if not m["alive"]:
            return m
        with open(f"/proc/{self.proc.pid}/status") as f:
            st = dict(line.split(":", 1) for line in f)
        m["rss_kib"], m["threads"] = int(st["VmRSS"].split()[0]), int(st["Threads"])
        m["fds"] = len(os.listdir(f"/proc/{self.proc.pid}/fd"))
        # gc=1: nur, was nach einer Speicherbereinigung noch lebt
        heap = self.pprof_get("heap?gc=1&debug=1").decode()
        for key, name in (("heap_alloc", "HeapAlloc"), ("heap_objects", "HeapObjects")):
            m[key] = int(re.search(rf"# {name} = (\d+)", heap).group(1))
        m["goroutines"] = int(re.search(r"total (\d+)", self.pprof_get("goroutine?debug=1").decode()).group(1))
        m["files"] = {}
        for root, _, names in os.walk(self.dir):
            for n in names:
                try:
                    m["files"][n] = m["files"].get(n, 0) + os.path.getsize(os.path.join(root, n))
                except FileNotFoundError:
                    pass  # temporäre Datei, schon umbenannt
        with open(os.path.join(self.dir, "node.log"), "rb") as f:
            f.seek(self.log_at)
            for line in f:
                self.log_at += len(line)
                self.warnings += b"level=WARN" in line or b" WARN " in line
                self.errors += b"level=ERROR" in line or b" ERROR " in line
        m["warnings"], m["errors"] = self.warnings, self.errors
        return m


def run(args):
    args.bin, args.workdir = os.path.abspath(args.bin), os.path.abspath(args.workdir)
    if os.path.exists(args.workdir) and os.listdir(args.workdir):
        sys.exit(f"{args.workdir} ist nicht leer")
    os.makedirs(args.workdir, exist_ok=True)
    for s in (signal.SIGTERM, signal.SIGINT):
        signal.signal(s, lambda *_: stop.set())
    bport = args.port_base + 300
    backend = Backend(bport, args.latency, ["soak-fest", EMBED, *(f"soak-{i}" for i in range(args.churners))])
    threading.Thread(target=backend.serve_forever, daemon=True).start()

    coord, fixed = Node(args, "koordinator", 0, bport), Node(args, "fest", 1, bport)
    slots, lock = [None] * args.churners, threading.Lock()
    reqs, born, start_fail = [], [0], [0]
    out = {n: open(os.path.join(args.workdir, n + ".jsonl"), "a", buffering=1) for n in ("samples", "requests")}
    t0 = time.time()

    def request(kind, node, n, feedback=False):
        begin = time.time()
        ok, info = node.embed(n) if kind == "embed" else node.chat(n)
        r = {"t": round(begin - t0, 1), "kind": kind, "ok": ok, "ms": int((time.time() - begin) * 1000)}
        if not ok and kind == "fremd" and node.proc.poll() is not None:
            return  # er selbst wurde inzwischen beendet
        if not ok:
            r["error"] = info
        elif feedback:
            try:
                http_json(f"http://127.0.0.1:{node.gw}/v1/feedback", {"task_id": info, "good": True, "objective": True})
            except Exception as e:
                r["feedback_error"] = repr(e)[:200]
        with lock:
            reqs.append(r)
            out["requests"].write(json.dumps(r) + "\n")

    def spawn(i):
        with lock:
            born[0] += 1
            no = born[0]
        node = Node(args, f"w{no}", 2 + i, bport)
        node.write_config(f"soak-{i}", [coord.addr(), fixed.addr()])
        try:
            node.start()
        except RuntimeError as e:
            node.end(signal.SIGKILL)
            with lock:
                start_fail[0] += 1
            print(e, flush=True)
            return
        slots[i] = node
        if no % args.asker_every == 0:  # dieser fragt auch selbst
            if not stop.wait(min(10, args.churn * args.churners / 2)):
                request("fremd", node, no)

    def churn():
        k = 0
        while not stop.wait(args.churn):
            i, old = k % args.churners, slots[k % args.churners]
            slots[i] = None
            if old:
                old.end(signal.SIGKILL if k % 2 else signal.SIGTERM)
                shutil.rmtree(old.dir, ignore_errors=True)
            if not stop.is_set():
                threading.Thread(target=spawn, args=(i,), daemon=True).start()
            k += 1

    def load():
        n = 0
        while not stop.is_set():
            kind = "embed" if n % 10 == 9 else "chat"
            threading.Thread(target=request, args=(kind, coord, n, kind == "chat" and n % args.feedback_every == 0), daemon=True).start()
            n += 1
            stop.wait(max(0, t0 + n * args.interval - time.time()))

    crashed = False
    try:
        # Die beiden festen Knoten vertrauen einander: Embeddings gehen nur an
        # vertraute Peers, und den Koordinator träfe beim festen Anbieter sonst
        # das Ratenlimit für Fremde (10 Aufträge je Minute und Peer). Der erste
        # Start legt nur die Identität an.
        fixed.write_config("soak-fest", [], server=True)
        fixed.start()
        fixed.end()
        coord.write_config(None, [], trusted=[fixed.peer_id], server=True)
        coord.start(pprof=True)
        fixed.write_config("soak-fest", [coord.addr()], trusted=[coord.peer_id], server=True)
        fixed.start(pprof=True)
        for i in range(args.churners):
            spawn(i)
        time.sleep(3)
        t0 = time.time()
        workers = [threading.Thread(target=f) for f in (churn, load)]
        for w in workers:
            w.start()
        end, sample, heaps = t0 + args.hours * 3600, 0, {0.05, 0.25, 0.5, 0.75}
        while not stop.is_set():
            sample += 1
            stop.wait(max(0, min(t0 + sample * args.sample, end) - time.time()))
            s = {"t": round(time.time() - t0, 1), "identities": born[0], "start_failures": start_fail[0]}
            for name, node in (("koordinator", coord), ("fest", fixed)):
                try:
                    s[name] = node.measure()
                except Exception as e:
                    s[name] = {"alive": node.proc.poll() is None, "error": repr(e)[:200]}
            with lock:
                s["requests"], s["answered"] = len(reqs), sum(r["ok"] for r in reqs)
                reqs.clear()  # je Messung neu gezählt
            with backend.lock:
                s["served_fixed"] = backend.served["fest"]
                s["served_churn"] = sum(v for k, v in backend.served.items() if k != "fest")
                s["served_identities"] = len(backend.served)
            out["samples"].write(json.dumps(s) + "\n")
            for f in [f for f in heaps if s["t"] >= f * args.hours * 3600]:
                heaps.discard(f)
                save_heaps(args, (coord, fixed), f"{int(f * 100):02d}")
            if not all(s[n].get("alive") for n in ("koordinator", "fest")):
                crashed = True
                print("ein fester knoten ist beendet:", s, flush=True)
                break
            if time.time() >= end:
                save_heaps(args, (coord, fixed), "99")
                break
    finally:
        stop.set()
        time.sleep(1)
        for node in [coord, fixed, *slots]:
            if node:
                node.end()
        time.sleep(1)
        for node in slots:  # auch ein eben noch gestarteter
            if node:
                node.end(signal.SIGKILL)
                shutil.rmtree(node.dir, ignore_errors=True)
        backend.shutdown()
    report(args)
    sys.exit(1 if crashed else 0)


def save_heaps(args, nodes, tag):
    for n in nodes:
        try:
            for what in ("heap?gc=1", "goroutine"):
                kind = what.split("?")[0]
                with open(os.path.join(args.workdir, f"{kind}-{n.name}-{tag}.pb.gz"), "wb") as f:
                    f.write(n.pprof_get(what))
        except Exception as e:
            print("profil nicht gespeichert:", e, flush=True)


def pct(v, p):
    v = sorted(v)
    return v[min(len(v) - 1, len(v) * p // 100)] if v else 0


def report(args):
    def rows(name):
        with open(os.path.join(args.workdir, name + ".jsonl")) as f:
            return [json.loads(line) for line in f]
    ss, rs = rows("samples"), rows("requests")
    if not ss:
        sys.exit("keine messwerte")
    total = ss[-1]["t"]
    lines = [f"Dauer {total / 3600:.2f} h, {ss[-1]['identities']} Identitäten, davon {ss[-1]['served_identities']} mit Arbeit, "
             f"Startfehler {ss[-1]['start_failures']}", ""]
    fields = [("rss_kib", "RSS MiB", 1024), ("heap_alloc", "Heap MiB", 1 << 20), ("heap_objects", "Objekte Tsd.", 1000),
              ("goroutines", "Goroutinen", 1), ("threads", "Threads", 1), ("fds", "Offene Dateien", 1)]
    # Mediane über Zwölftel der Laufzeit; Anstieg: letztes Zwölftel gegen das erste nach der Hälfte
    parts = [[s for s in ss if total * i / 12 < s["t"] <= total * (i + 1) / 12] for i in range(12)]
    for name in ("koordinator", "fest"):
        lines += [f"### {name}", "", "| Größe | " + " | ".join(f"{total * (i + 1) / 12 / 3600:.2f} h" for i in range(12)) + " | Anstieg 2. Hälfte |",
                  "|---|" + "---|" * 13]
        for key, label, div in fields:
            med = [statistics.median(v) / div if (v := [s[name][key] for s in p if key in s[name]]) else None for p in parts]
            grow = f"{100 * (med[11] / med[6] - 1):+.1f} %" if med[6] and med[11] else "–"
            lines.append(f"| {label} | " + " | ".join("–" if m is None else f"{m:.1f}" for m in med) + f" | {grow} |")
        last = next((s[name] for s in reversed(ss) if "files" in s[name]), {"files": {}, "warnings": 0, "errors": 0})
        half = next((s[name] for s in ss if s["t"] > total / 2 and "files" in s[name]), last)
        lines += ["", "Dateien (KiB, Mitte → Ende): " + ", ".join(
            f"{f} {half['files'].get(f, 0) >> 10} → {n >> 10}" for f, n in sorted(last["files"].items())),
            f"Warnungen {last['warnings']}, Fehler {last['errors']}", ""]
    for kind in ("chat", "embed", "fremd"):
        v = [r for r in rs if r["kind"] == kind]
        if not v:
            continue
        ok = [r for r in v if r["ok"]]
        a = [r["ms"] for r in ok if r["t"] <= total / 12]
        b = [r["ms"] for r in ok if r["t"] > total * 11 / 12]
        lines.append(f"{kind}: {len(ok)}/{len(v)} beantwortet ({100 * len(ok) / len(v):.2f} %), Median/P95 ms "
                     f"am Anfang {pct(a, 50)}/{pct(a, 95)}, am Ende {pct(b, 50)}/{pct(b, 95)}")
    errs = collections.Counter(re.sub(r"12D3Koo\w+|[0-9a-f]{8,}|\d+", "#", r["error"])[:160] for r in rs if "error" in r)
    lines += [""] + [f"- {n}× {e}" for e, n in errs.most_common(8)]
    fb = sum("feedback_error" in r for r in rs)
    lines.append(f"\nServiert: fester Anbieter {ss[-1]['served_fixed']}, wechselnde {ss[-1]['served_churn']}; Fehler bei Rückmeldungen {fb}")
    text = "\n".join(lines) + "\n"
    with open(os.path.join(args.workdir, "report.md"), "w") as f:
        f.write(text)
    print(text)


def main():
    ap = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    sub = ap.add_subparsers(dest="cmd", required=True)
    r = sub.add_parser("run")
    r.add_argument("--bin", required=True, help="Test-Build mit -tags soak")
    r.add_argument("--workdir", required=True, help="leeres oder neues Verzeichnis")
    r.add_argument("--hours", type=float, default=24)
    r.add_argument("--churners", type=int, default=6)
    r.add_argument("--churn", type=float, default=6, help="Abstand der Wechsel in s")
    r.add_argument("--interval", type=float, default=1, help="Takt der Anfragen in s")
    r.add_argument("--sample", type=float, default=60, help="Takt der Messung in s")
    r.add_argument("--latency", type=float, default=0.2, help="Antwortzeit des künstlichen Backends in s")
    r.add_argument("--deadline", type=int, default=30)
    r.add_argument("--asker-every", type=int, default=3, help="jeder wievielte wechselnde Knoten selbst anfragt")
    r.add_argument("--feedback-every", type=int, default=5, help="jede wievielte Chat-Anfrage bewertet wird")
    r.add_argument("--port-base", type=int, default=24000, help="belegt base bis base+300, nur 127.0.0.1")
    p = sub.add_parser("report")
    p.add_argument("--workdir", required=True)
    args = ap.parse_args()
    (run if args.cmd == "run" else report)(args)


if __name__ == "__main__":
    main()
