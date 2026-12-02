# Lauf: Verfügbarkeit beim Ausfall von Anbietern

[English](../report-failover.md) · **Deutsch**

1.12.2026. Die Messung zur Behauptung im [Messplan](../../spec/de/measurement-plan.md#verfügbarkeit-ausweichen-zwischen-anbietern): Ist jeder von *k* Anbietern einer Fähigkeit einen Anteil *u* der Zeit nicht verfügbar, beantwortet der Schwarm dann den Anteil 1 − *u*<sup>*k*</sup>, den Redundanz zulässt? Und wird ein Anbieter, der zurückkommt, schnell wieder genutzt?

## Aufbau

- **Ausfälle:** Jeder Anbieter fällt unabhängig von den anderen nach einem festen Plan mit Startwert 1 aus. Geplant ist *u* = 0,2 (exponentiell verteilte Zeiten, im Mittel 4 : 1 Betrieb zu Ausfall). Die Arten wechseln reihum:
  - Knoten weg: Absturz oder Beenden, danach Neustart mit gleicher Identität und gleichem Port.
  - Absage durch den Ressourcenmanager (Pause).
  - Fehler des Backends.

  Abstürze während eines laufenden Auftrags kommen von selbst vor.
- **Anfragen** kommen in festem Takt, unabhängig davon, wie lange frühere dauern, jeweils mit Frist. Der Koordinator hat kein eigenes Modell und darf nur die *k* Anbieter nutzen (`X-SwarmAiNet-Agents`). Beantwortet heißt: eine Antwort innerhalb der Frist.
- **Simulation:** Knoten in einem Prozess, Test-Backends mit 300 ms Latenz. Je Aufbau 120 s, eine Anfrage alle 150 ms (800 je Aufbau), Frist 5 s. Code: [`internal/node/failover_test.go`](../../internal/node/failover_test.go); sie läuft mit `SWARMAINET_FAILOVER_OUT=<verzeichnis>`.
- **Hardware:** ein Koordinator und *k* Anbieter als eigene Prozesse auf einem Rechner, in einem eigenen Testnetz. Alle Anbieter bieten dasselbe Qwen3.8 Flash an (vLLM, auf einem anderen Rechner), jeder über einen Proxy, der sich sperren lässt. Ausfälle per `kill -9`, `SIGTERM`, Pause über die API und gesperrtem Backend. Je Aufbau 300 s, eine Anfrage alle 2 s (150 je Aufbau), Frist 60 s. Skript: [`scripts/failover_hw.py`](../scripts/failover_hw.py).
- **Rohdaten:** [`results-failover-sim.jsonl`](../results-failover-sim.jsonl) und [`results-failover-hw.jsonl`](../results-failover-hw.jsonl), Peer-IDs ersetzt. Code-Stand `b037172` plus Messcode.

## Ergebnisse

| Stufe | *k* | Anfragen | beantwortet | 95 % | Ziel 1 − *u*<sup>*k*</sup> | Zeit mit allen *k* weg | beantwortet, solange mindestens einer verfügbar war | Latenz Median / P95 (ms) | wieder genutzt nach Neustart (Median / max) |
|---|---|---|---|---|---|---|---|---|---|
| Simulation | 1 | 800 | 79,1 % | [76,2; 81,8] | 80,0 % | 22,1 % | 94,4 % | 302 / 303 | 0,1 / 0,1 s |
| Simulation | 2 | 800 | **96,6 %** | [95,1; 97,7] | 96,0 % | 3,0 % | 99,0 % | 302 / 303 | 0,1 / 0,1 s |
| Simulation | 3 | 800 | **99,2 %** | [98,4; 99,7] | 99,2 % | 0,5 % | 99,5 % | 302 / 303 | 0,1 / 0,3 s |
| Hardware | 1 | 150 | 84,0 % | [77,3; 89,0] | 80,0 % | 22,7 % | 99,1 % | 687 / 1.265 | 0,8 / 1,5 s |
| Hardware | 2 | 150 | 92,7 % | [87,3; 95,9] | 96,0 % | 6,0 % | 98,6 % | 639 / 1.012 | 1,1 / 1,7 s |
| Hardware | 3 | 150 | 98,0 % | [94,3; 99,3] | 99,2 % | 1,3 % | 99,3 % | 692 / 950 | 1,6 / 3,1 s |

„Zeit mit allen *k* weg“ ist der Anteil der Anfragen, die begannen, während laut Plan alle Anbieter ausgefallen waren. Geplant ist *u*<sup>*k*</sup>, also 20 %, 4 % und 0,8 %. Die Latenz ist die der beantworteten Anfragen ohne Ausfall zu Beginn.

## Was die Ergebnisse zeigen

- **Mit einem zweiten und dritten Anbieter steigt die Verfügbarkeit so weit, wie Redundanz es zulässt.**
  - In der Simulation erreicht der Schwarm genau das Ziel: 96,6 % mit zwei, 99,2 % mit drei Anbietern, gegen 79 % mit einem.
  - Das Ausweichen kostet keine spürbare Zeit. Mit einem Ausfall zu Beginn bleibt der Median der Latenz bei 302 ms; das 95. Perzentil liegt bei etwa zwei Backend-Aufrufen (604 ms).
- **Auf Hardware fallen fast alle verlorenen Anfragen in Zeiten, in denen alle Anbieter zugleich weg waren.**
  - Solange mindestens ein Anbieter verfügbar war, beantwortete der Schwarm 98,6 bis 99,3 % der Anfragen.
  - Mit nur 15 bis 22 Ausfällen je Aufbau hatte der Plan mehr Überlappung als geplant: 6,0 % statt 4 % bei zwei Anbietern. Deshalb bleibt der beantwortete Anteil unter dem Ziel.
- **Ein Anbieter, der zurückkommt, wird binnen Sekunden wieder genutzt:** in der Simulation nach 0,1 bis 0,3 s, auf Hardware nach 0,8 bis 3,1 s. Das umfasst Start des Prozesses, Verbindung, Anzeige und ersten Auftrag.
- **Was verloren geht, obwohl ein Anbieter verfügbar ist:**
  - Anfragen, deren Anbieter *während* des Auftrags ausfällt, wenn in dem Moment kein anderer frei ist.
  - Bei einem einzigen Anbieter Anfragen während eines Knotenausfalls: Der Koordinator wartet nur auf einen Anbieter, der absagt, nicht auf einen, der weg ist.

  Mit einem Anbieter auf Hardware überbrückte der Koordinator Absagen durch Warten, daher 84 % und ein Median von 18 s für Antworten während eines Ausfalls. Knotenausfälle überbrückte er nicht.

## Ergebnis

**Simulation: Kriterium erfüllt.** Für zwei und drei Anbieter liegt die Untergrenze des 95-%-Intervalls (95,1 % und 98,4 %) weniger als 2 Prozentpunkte unter dem Ziel (96 % und 99,2 %). Jeder neu gestartete Anbieter wurde binnen 0,3 s wieder genutzt.

**Hardware: Kriterium in der festgelegten Form verfehlt.** Die Untergrenzen (87,3 % und 94,3 %) liegen weiter unter dem Ziel. Ursache ist der kurze Lauf, nicht das Ausweichen: Der Plan ließ öfter als geplant alle Anbieter zugleich ausfallen. Solange mindestens einer verfügbar war, beantwortete der Schwarm 98,6 % und 99,3 %. Das Kriterium der Wiederaufnahme (30 s) ist mit höchstens 3,1 s erfüllt.

Die Aussage der README ist damit belegt: **Mit mehreren Anbietern derselben Fähigkeit bleibt der Schwarm so weit verfügbar, wie Redundanz es zulässt.** Einen einzelnen Anbieter macht er nicht zuverlässiger. Nach der unten beschriebenen Verbesserung überbrückt der Schwarm kurze Ausfälle zusätzlich durch Warten, und Redundanz hält die Antworten schnell.

**Grenzen:**
- Ein Startwert.
- Auf Hardware alle Knoten auf einem Rechner, also kein Netz zwischen Standorten.
- Ein schnelles Modell mit kurzen Antworten.
- Die Ausfälle sind unabhängig voneinander. Ein Stromausfall oder ein gemeinsames Backend wären es nicht.

Ein längerer Hardware-Lauf, etwa 30 Minuten je Aufbau, würde die Intervalle verengen.

## Nach der Verbesserung: neuer Versuch, wenn Anbieter weg sind

Der Lauf zeigte zwei Lücken:
- Bei einem einzigen Anbieter wartete der Koordinator nicht auf einen, der gerade weggefallen war.
- Ein Auftrag, dessen Anbieter während des Laufs abstürzte, ging verloren, wenn in dem Moment kein anderer frei war.

Seitdem wartet der Koordinator auch dann kurz und versucht es erneut, wenn jeder Kandidat nur ausgelastet *oder vorübergehend nicht verfügbar* war: nicht erreichbar, Verbindung während des Auftrags verloren, Fehler des Backends beim Anbieter. Das gilt höchstens 30 Sekunden oder bis zur Frist. Beide Läufe wurden unverändert wiederholt, mit demselben Plan und demselben Startwert. Rohdaten: [`results-failover-sim-retry.jsonl`](../results-failover-sim-retry.jsonl) und [`results-failover-hw-retry.jsonl`](../results-failover-hw-retry.jsonl).

| Stufe | *k* | beantwortet vorher | beantwortet nachher | 95 % nachher | Latenz mit Ausfall zu Beginn, Median / P95 (nachher) | wieder genutzt (max) |
|---|---|---|---|---|---|---|
| Simulation (Frist 5 s) | 1 | 79,1 % | **90,4 %** | [88,1; 92,2] | 1,8 / 4,5 s | 0,1 s |
| Simulation | 2 | 96,6 % | **99,8 %** | [99,1; 99,9] | 0,3 / 1,9 s | 0,2 s |
| Simulation | 3 | 99,2 % | **100 %** | [99,5; 100] | 0,3 / 0,6 s | 0,3 s |
| Hardware (Frist 60 s) | 1 | 84,0 % | **100 %** | [97,5; 100] | 10,4 / 50,2 s | 0,7 s |
| Hardware | 2 | 92,7 % | **100 %** | [97,5; 100] | 0,7 / 9,9 s | 1,7 s |
| Hardware | 3 | 98,0 % | **100 %** | [97,5; 100] | 0,7 / 2,5 s | 3,1 s |

- **Der beantwortete Anteil liegt jetzt über der Grenze 1 − *u*<sup>*k*</sup>.** Der Koordinator überbrückt kurze Ausfälle innerhalb der Frist, auch wenn alle Anbieter zugleich weg sind. Mit zwei Anbietern wurden in der Simulation alle 24 Anfragen beantwortet, die in einem solchen Moment begannen, auf Hardware alle 9.
- **Redundanz zeigt sich jetzt in der Latenz.** Auf Hardware mit einer Frist von 60 s beantwortete sogar ein einzelner Anbieter jede Anfrage. Während eines Ausfalls dauerte die Antwort aber im Median 10 s und bis zu 50 s. Mit zwei Anbietern waren es im Median 0,7 s, mit drei ebenfalls 0,7 s und in 95 % der Fälle höchstens 2,5 s.
- **Das Kriterium des Messplans ist jetzt in beiden Stufen erfüllt.** Die Untergrenzen (Simulation 99,1 % und 99,5 %, Hardware je 97,5 %) liegen über den Zielen von 96 % und 99,2 % abzüglich 2 Prozentpunkten. Jeder neu gestartete Anbieter wurde binnen 3,1 s wieder genutzt.

## Über Standorte

2.12.2026, mit dem neuen Versuch.

**Aufbau:**
- **Anbieter:** drei Rechner, jeder bietet Qwen3.8 Flash an.
  - ein Notebook am Handy-Hotspot, hinter dem NAT des Netzbetreibers; es erreicht das Modell über einen SSH-Tunnel,
  - der Modellserver selbst,
  - eine VM im Heimnetz.
- **Koordinator:** auf der VM.
- **Netz:** Die Knoten bildeten ein eigenes Testnetz und fanden sich über einen befristeten Helfer auf einem VPS. Das Notebook war **über das Relay** des Helfers verbunden.
- **Ausfälle:** Jeder Rechner führte seinen Anbieter mit demselben Ausfallplan (Startwert 1, *u* = 0,2) und gemeinsamer Startzeit aus, mit [`scripts/failover_sites.py`](../scripts/failover_sites.py).
- **Ablauf:** drei Phasen à 300 s, eine Anfrage alle 2 s, Frist 60 s.
  - Phase 1: nur das Notebook.
  - Phase 2: Notebook und Modellserver.
  - Phase 3: alle drei.
- **Rohdaten:** [`results-failover-sites.jsonl`](../results-failover-sites.jsonl).

| Phase | Anbieter | beantwortet | 95 % | Zeit mit allen weg | Latenz ohne Ausfall, Median / P95 | mit Ausfall, Median / P95 | Antworten je Anbieter |
|---|---|---|---|---|---|---|---|
| 1 | Notebook (Mobilfunk, Relay) | **98,0 %** | [94,3; 99,3] | 22,7 % | 0,9 / 7,7 s | 14,8 / 49,8 s | 147 |
| 2 | + Modellserver | **100 %** | [97,5; 100] | 5,3 % | 0,8 / 4,1 s | 1,0 / 9,3 s | 84 / 66 |
| 3 | + VM | **100 %** | [97,5; 100] | 0,7 % | 0,8 / 1,5 s | 0,8 / 9,1 s | 41 / 47 / 62 |

- **Das Ergebnis auf einem Rechner hält auch über Standorte.** Mit einem zweiten und dritten Anbieter wurden alle Anfragen beantwortet. Die drei verlorenen Anfragen in Phase 1 waren Aufträge, bei denen der einzige Anbieter – das Notebook hinter Mobilfunk-NAT – die Verbindung mitten in der Arbeit verlor.
- **Redundanz zeigt sich wieder in der Latenz.** Allein antwortete das Notebook während seiner Ausfälle erst nach 15 s im Median und nach bis zu 50 s, weil auf seinen Neustart und die neue Verbindung über das Relay gewartet wurde. Mit dem Modellserver als zweitem Anbieter sank der Median während eines Ausfalls auf 1 s.
- **Der Mobilfunk kostet im Normalbetrieb wenig:** im Median 0,9 s gegen 0,7 s auf einem Rechner. Beim 95. Perzentil sind es mehr (7,7 s), vor allem wegen Neustarts und dem Neuaufbau der Verbindung über das Relay.
- **Ein erster Versuch wurde verworfen:** Ein VPN auf dem Notebook hatte sich von selbst wieder eingeschaltet, sodass die Knoten direkt über das Heimnetz sprachen.

**Grenzen:**
- Ein Lauf je Aufbau, ein Startwert, ein Netzbetreiber.
- Der Modellserver wurde von allen Anbietern geteilt; seine Ausfälle waren nicht Teil des Tests.

