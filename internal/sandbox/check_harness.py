# SPDX-License-Identifier: AGPL-3.0-or-later
# Copyright (C) 2026 Rainer Sestig und Mitwirkende.

# Harness für Paare aus Eingabe und Ausgabe (spec/sandbox.md § 5): ruft den
# Einstiegspunkt der Lösung mit jeder Eingabe auf und meldet je Fall eine
# Zeile "\x1eR" + JSON {"i", "value" | "raises" | "unserializable"}. Die
# erwarteten Werte kennt das Harness nicht; das Urteil fällt außerhalb.
import io
import json
import sys

PREFIX = "\x1eR"
cfg = json.load(open("cases.json"))
out = sys.stdout
sys.stdout = io.StringIO()  # Ausgaben der Lösung nicht in den Ergebniskanal


def emit(obj):
    try:
        s = json.dumps(obj, allow_nan=False)
    except (TypeError, ValueError, RecursionError, OverflowError):
        s = json.dumps({"i": obj.get("i"), "unserializable": True})
    out.write(PREFIX + s + "\n")
    out.flush()


glob = {"__name__": "solution"}
try:
    exec(compile(open("solution.py").read(), "solution.py", "exec"), glob)
except BaseException as e:  # auch SystemExit: die Lösung beendet nichts
    emit({"load_error": type(e).__name__})
    sys.exit(0)
fn = glob.get(cfg["entry"])
if not callable(fn):
    emit({"load_error": "missing " + cfg["entry"]})
    sys.exit(0)
for i, args in enumerate(cfg["args"]):
    try:
        emit({"i": i, "value": fn(*args)})
    except BaseException as e:
        emit({"i": i, "raises": type(e).__name__})
