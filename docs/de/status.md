# Stand der Entwicklung

[English](../status.md) · **Deutsch**

AI-Swarms.net ist ein **Forschungsprototyp**. Die Netzschicht ist weiter entwickelt als die Zusammenarbeit der Modelle: Die Auswahl folgt bisher festen Regeln, und ein Qualitätsvorteil des Schwarms gegenüber dem besten Einzelmodell ist noch nicht nachgewiesen (siehe [Benchmark](#benchmark)).

## Phasen

| Phase | Inhalt | Stand |
|---|---|---|
| 0 · Spezifikation | Protokoll, Freigabeklassen, Bedrohungsmodell, Messplan | Entwurf v0.1 in [`spec/`](../../spec/de/README.md) |
| 1 · Lokaler Schwarm | mDNS, statische Peers, OpenAI-Backends, Ressourcenmanager, Muster, Lastverteilung, Modellstärke, Quittungen | **abgeschlossen**, auf echter Hardware getestet: 3 Geräte, 3 Modellfamilien, Ollama, llama.cpp und vLLM |
| 2 · P2P-Schicht | DHT, Einstiegsquellen, AutoNAT, Hole Punching, Relay; private, Mitglieds- und offene Netze, auch gleichzeitig | **privates Netz, Mitgliedsnetz und offenes Netz auf Hardware über zwei Standorte bestätigt** |
| 3 · Selbstorganisierte Kooperation | Kompetenzprofil, Bandit, PI-Regler, Task-Graph, Lease-Koordinator | Spezifikation im Entwurf: [`spec/de/cooperation.md`](../../spec/de/cooperation.md); **Stufen 1 bis 5 umgesetzt** (Kompetenzprofil, Bandit über Muster als Opt-in, Kaskade, PI-Regler für Aufwand und `θ`, mit Simulationen geprüft; Task-Graph `decompose` auf Wunsch; Stufe 5: asynchrone Aufträge, auch koordiniert von einem vertrauten Peer, mit Ersatzkoordinator, der nach einem Ausfall übernimmt) |
| 4 · Offenes Testnetz | Ein-Klick-Client, Kredit, Sandbox, Benchmark-Pool | offen |

## Erprobung auf Hardware

- **Lokaler Schwarm:** *„Zwei Modelle je Auftrag, Peer-Ausfall blockiert nicht“* – abgedeckt durch `internal/node/node_test.go` und im Betrieb mit drei Geräten bestätigt, einschließlich Ausweichen bei Absagen und Backend-Fehlern.
- **Privates Netz über Standorte:** Ein Notebook im Mobilfunknetz (CGNAT) und eine VM hinter einer FritzBox ohne Portfreigabe fanden sich über einen Helfer an einem anderen Anschluss. Ein Auftrag lief über das Relay, und nach einem Ausfall des Helfers verbanden sich alle Knoten von selbst wieder. Einzelheiten: [`spec/de/p2p-layer.md`](../../spec/de/p2p-layer.md) § 14.
- **Mitgliedsnetz über Standorte:** Aussteller im Heimnetz, Helfer auf einem VPS, neues Mitglied am Mobilfunk-Router. Beitritt per Einladung und Auftrag über das Relay gelangen; ein gesperrtes Mitglied verlor seine Zulassung nach 0,4 s. Einzelheiten: [`spec/de/membership.md`](../../spec/de/membership.md) § 11.
- **Offenes Netz über Standorte:** VM hinter einer FritzBox und Notebook im Mobilfunknetz fanden sich allein über den DNS-Seed und einen Startknoten auf einem VPS, ohne Einladung. Ein öffentlicher Auftrag lief, ein vertraulicher blieb auf dem Notebook. Hole Punching über IPv6/QUIC gelang, die Verbindung lief direkt. Fremde Modelle sahen nur die mit `allowed_tools` freigegebenen Werkzeuge. Einzelheiten: [`spec/de/p2p-layer.md`](../../spec/de/p2p-layer.md) § 15.
- **Werkzeuge:** Open WebUI mit Open Terminal über den Schwarm, Werkzeug-Aufrufe und Streaming.

## Benchmark

Runde 1 (80 Aufgaben aus HumanEval und GSM8K, [Bericht](../../bench/de/report-r1.md)): Der Schwarm schadet kaum, kostet aber das 3- bis 8-Fache an Tokens. Die Aufgaben waren für das beste Einzelmodell zu leicht, kein Unterschied ist signifikant. Runde 2 mit schwereren Aufgaben und unterschiedlicheren Modellen steht aus.

Hypothese 2 (Team kleiner Spezialisten), Probelauf vom 29.11.2026 ([Bericht](../../bench/de/report-mix-probe.md)): Mit vier Spezialisten von 4B bis 8B Parametern löste das Team 0 bis 3 von 10 gemischten Aufgaben (Code, Rechnung, Fakten), Qwen 27B allein 7. Für solche Aufgaben ersetzt ein Team kleiner Modelle kein großes. Abdeckung, Lauf vom 29.11.2026 ([Bericht](../../bench/de/report-mix-gen.md)): Mit Qwen3.8 Flash als Koordinator, zwei kleinen Spezialisten und einem Bildmodell löste das Team alle 6 Aufgaben mit einem zu erzeugenden Bild, keiner der Generalisten eine (McNemar p = 0,031); mit einem 8B-Koordinator nur 1. Der volle Satz mit 30 Aufgaben und schwereren Teilen bestätigt das ([Bericht](../../bench/de/report-mix-gen-full.md)): Das Team mit Flash als Koordinator löste 27 von 30 ohne Fehler in einem bewerteten Teil, keiner der Generalisten eine (+90 Prozentpunkte, 95-%-Intervall +77 bis +100; McNemar p = 1,5 · 10⁻⁸); die übrigen drei Aufgaben liefen in die Frist des Knotens von 300 s. Mit einem 8B-Koordinator 2 von 30. Der Koordinator muss stark sein.

## Bekannte Lücken

**Zusammenarbeit der Modelle**

- Der Router ist eine Stichwort-Heuristik, kein Modell. Das Kompetenzprofil bewertet die Agenten, die Auswahl der Agenten nutzt es aber noch nicht; der Bandit (Opt-in) wählt nur das Muster.
- Die Freigabeklasse `reduced` kürzt und pseudonymisiert für fremde Knoten, beides erledigt aber ein Modell: Beim Kürzen kann Nötiges verloren gehen, und die Erkennung von Namen ist nicht vollständig. Auf Hardware mit zwei Knoten auf einem Rechner getestet (Verlauf mit neun persönlichen Angaben, keine kam beim fremden Knoten an); über Standorte hinweg mit fremden Knoten auf anderer Hardware noch nicht.
- Streaming zeigt die Antwort nur dort live, wo keine Prüfung mehr folgt; mit Prüfung läuft der Entwurf in die Denkphase.
- Bilder in Anfragen nur als eingebettete data-URL und nur an Modelle mit `vision: true`; auf Hardware mit einem fremden Knoten und Qwen3.8-Flash getestet. Audio nur als Transkription (`/v1/audio/transcriptions`, nur bis `trusted`); lange Aufnahmen teilt das Gateway mit `ffmpeg` in überlappende Stücke. Auf Hardware getestet: eine Aufnahme von 57 Minuten in einer einzigen Anfrage, sieben Stücke von der VM über einen Knoten mit Nemotron-Transcribe in 143 s, ohne doppelte oder fehlende Wörter an den Nahtstellen. Die Stücke laufen parallel, der Gewinn hängt aber davon ab, wie viele Anbieter frei sind; mit nur einem Modell laufen sie nacheinander.

**Ressourcen**

- `vram_budget_gib` und `extra_power_max_w` werden noch nicht durchgesetzt; GPU-Messung nur über `nvidia-smi` (ROCm und macOS folgen).
- Energiequelle nur Home Assistant (REST, lesend); MQTT und Modbus/SunSpec folgen.

**Netz**

- Noch nicht auf Hardware getestet: der Brückenknoten über VPN, Windows und macOS als Plattform, Mitgliedsnetze im Dauerbetrieb über Wochen.
- Hole Punching gelang im Hardwaretest über IPv6/QUIC, über IPv4 hinter Mobilfunk-CGNAT und über TCP nicht; dort laufen Verbindungen zwischen Standorten dauerhaft über einen Helfer.
- Portfreigabe nur per UPnP und NAT-PMP für IPv4, nicht per PCP; IPv6-Freigaben müssen im Router von Hand gesetzt werden. `port_mapping` ist nur mit einer NAT-Attrappe getestet.
- WebTransport/WebSocket über Port 443 fehlen; in Netzen, die nur Web-Verkehr erlauben, kommt ein Knoten nicht hinaus.
- `invite` braucht einen laufenden Knoten. Den Link liest ein Telefon mit `-qr` vom Bildschirm ab; auf ein anderes Gerät ohne Kamera muss er weiter auf anderem Weg (z. B. per Mail an sich selbst).
- Mitglieder eines privaten Netzes (PSK) lassen sich nicht einzeln entfernen; dafür gibt es Mitgliedsnetze.
- Der eingebaute DNS-Seed `seed.ai-swarms.net` nennt bisher nur einen Startknoten; das Konzept sieht mehrere unabhängige Betreiber vor.

**Verteilung**

- Fertige Programmdateien ab Version 0.4.0, aber nicht signiert; Windows und macOS sind noch nicht auf Hardware getestet.
- Protokoll in Version 0.1, inkompatible Änderungen sind möglich.
