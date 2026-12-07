# Stand der Entwicklung

[English](../status.md) · **Deutsch**

AI-Swarms.net ist ein **Prototyp in aktiver Entwicklung**. Die Netzschicht ist ausgereifter als die Zusammenarbeit der Modelle: Standardmäßig folgt die Auswahl festen Regeln; eine gelernte Auswahl nach Kompetenzprofil (Bandit) lässt sich zuschalten. Der Schwarm lohnt sich heute als **Verbund verteilter Hardware und Fähigkeiten**: Er kann mehr als jeder einzelne Rechner und weicht beim Ausfall eines Knotens auf andere aus. Dass er bessere Antworten liefert als das beste Einzelmodell, ist nicht gezeigt.

## Was gezeigt ist und was offen bleibt

| Vorteil | Beleg |
|---|---|
| **Modelle kombinieren, wenn ein Rechner nicht reicht** | **Gemessen.** Ein starker Koordinator auf einer Maschine mit kleinen Spezialisten und einem Bildmodell auf einer anderen löste 27 von 30 Aufgaben mit Code, Rechnung und Bild; Qwen 27B und Qwen3.8 Flash allein keine (McNemar p = 1,5 · 10⁻⁸, [Bericht](../../bench/de/report-mix-gen-full.md)). Auf einer einzigen Maschine hätten die Modelle nicht zusammen in den Speicher gepasst. Ebenso dient ein Transkriptionsmodell auf einem Knoten allen Knoten. Grenze: Der Koordinator muss stark sein; mit einem 8B-Koordinator 2 von 30. |
| **Ausfallschutz** | **Gemessen.** Ist jeder Anbieter 20 % der Zeit nicht verfügbar, beantwortete der Schwarm mit zwei Anbietern desselben Modells 99,8 % der Anfragen, mit drei 100 %, gegen 90 % mit einem (Simulation, Frist 5 s); auf Hardware alle Anfragen mit einem bis drei Anbietern, doch während eines Ausfalls brauchte ein einzelner Anbieter im Median 10 s, zwei nur 0,7 s. Ein neu gestarteter Anbieter wurde binnen Sekunden wieder genutzt ([Bericht](../../bench/de/report-failover.md); Simulation, auf einem Rechner mit echtem Modell bestätigt). Ein ausgefallener Peer blockiert keinen Auftrag; Absagen und Backend-Fehler führen zu einem anderen Modell; nach einem Ausfall des Helfers verbinden sich die Knoten von selbst wieder; ein Ersatzkoordinator übernimmt asynchrone Aufträge. Über Standorte bestätigt, mit einem Notebook im Mobilfunk, das über ein Relay erreicht wurde: 100 % mit zwei und drei Anbietern. Nicht gemessen: gemeinsame Ursachen (Strom, gemeinsames Backend). Eine Kette mehrerer Modelle hat auch mehr Stellen, an denen sie scheitern kann: Im vollen Lauf verlor das Team drei Aufgaben an der Frist des Knotens. |
| **Aufgaben zerlegen und verteilen** | **Funktioniert; lohnt sich in zwei Fällen.** Wenn die Teile verschiedene Fähigkeiten brauchen (siehe oben), und wenn sie parallel laufen – eine Aufnahme von 57 Minuten in sieben Stücken in 143 s. Bei reinen Textaufgaben kostet das Zerlegen Zeit (im Median 170 s statt 16 s) und Tokens, ohne bessere Qualität. |
| **Datenschutz** | **Auf Hardware erprobt.** Freigabeklassen halten vertrauliche Aufträge lokal, auch über Standorte hinweg. `reduced` kürzt und pseudonymisiert für fremde Knoten; über Standorte mit einem fremden Knoten auf einem VPS getestet. Feste Werte (E-Mail, IBAN, Telefon) kommen ersetzt an, Namen nur so weit, wie das Erkennungsmodell sie findet (siehe bekannte Lücken). |
| **Modelle mit unterschiedlichen Stärken (Text, Code, Rechnen)** | **Nicht gezeigt.** Runde 1: kein signifikanter Unterschied, das 3- bis 8-Fache an Tokens; Probelauf: kleine Spezialisten klar hinter Qwen 27B. Heutige Generalisten sind in allen Disziplinen schon gut (Qwen 27B hatte 5 von 60 Code- und Rechenteilen falsch), ein Team hat also wenig auszugleichen. Ein Nachweis bräuchte Aufgaben, an denen das beste Einzelmodell oft scheitert, Modelle mit wirklich unterschiedlichen Schwächen und einige hundert Aufgaben. Eigene erzeugte Aufgaben leisten das nicht: Im Probelauf vom Dezember 2026 löste das stärkste Modell alle bis zur schwersten Stufe. Gemessen wird mit vorhandenen, anerkannten Benchmarks und mit Prüfungen echter Anfragen ([Kooperation](../../spec/de/cooperation.md) § 2.5). |

## Phasen

| Phase | Inhalt | Stand |
|---|---|---|
| 0 · Spezifikation | Protokoll, Freigabeklassen, Bedrohungsmodell, Messplan | Entwurf v0.1 in [`spec/`](../../spec/de/README.md) |
| 1 · Lokaler Schwarm | mDNS, statische Peers, OpenAI-Backends, Ressourcenmanager, Muster, Lastverteilung, Modellstärke, Quittungen | **abgeschlossen**, auf echter Hardware getestet: 3 Geräte, 3 Modellfamilien, Ollama, llama.cpp und vLLM |
| 2 · P2P-Schicht | DHT, Einstiegsquellen, AutoNAT, Hole Punching, Relay; private, Mitglieds- und offene Netze, auch gleichzeitig | **privates Netz, Mitgliedsnetz und offenes Netz auf Hardware über zwei Standorte bestätigt** |
| 3 · Selbstorganisierte Kooperation | Kompetenzprofil, Bandit, PI-Regler, Task-Graph, Lease-Koordinator | Spezifikation im Entwurf: [`spec/de/cooperation.md`](../../spec/de/cooperation.md); **Stufen 1 bis 6 umgesetzt** (Kompetenzprofil, Bandit über Muster als Opt-in, Kaskade, PI-Regler für Aufwand und `θ`, mit Simulationen geprüft; Task-Graph `decompose` auf Wunsch; Stufe 5: asynchrone Aufträge, auch koordiniert von einem vertrauten Peer, mit Ersatzkoordinator, der nach einem Ausfall übernimmt; Stufe 6: Kanarienaufgaben für Ersteller und Prüfer, Manipulationstests in Simulation, Kanarien auf Hardware geprüft ([Bericht](../../bench/de/report-canary.md))). **Gate erfüllt** (Entscheidung vom 6.12.2026) in der Form „starker Koordinator plus Spezialisten“ von Hypothese 2: 27 von 30 gemischten Aufgaben gegen 0 von 30 bei beiden Generalisten ([Messplan](../../spec/de/measurement-plan.md#hypothese-2-team-kleiner-spezialisten)). Nicht gezeigt: ein Team nur aus kleinen Modellen (2 von 30) und Hypothese 1 |
| 4 · Offenes Testnetz | Ein-Klick-Client, Kredit, Sandbox, Kanarien-Pool | in Arbeit: gegenseitiger Kredit Stufen 1 und 2 umgesetzt (Konten, Zulassung mit Kreditgrenze und Unchoking, [`spec/credit.md`](../../spec/de/credit.md)); sein Gate erfüllt: In der Simulation bekommen Trittbrettfahrer und Sybil-Identitäten 10 % der Kapazität, ehrliche Knoten behalten ihren Durchsatz ([Bericht](../../bench/de/report-credit-sim.md)), und auf Hardware mit drei Knoten im offenen Testnetz wird ein Peer, der nur anfragt, auf den Unchoking-Anteil begrenzt, einer, der vorher geleistet hat, frei bedient ([Bericht](../../bench/de/report-credit-hw.md)); Sandbox Stufen 1 und 3 (`bwrap` unter Linux; WebAssembly für andere Plattformen zurückgestellt, [`spec/sandbox.md`](../../spec/de/sandbox.md)); Code-Prüfung in Aufträgen ([Kooperation](../../spec/de/cooperation.md) § 2.5); Kanarien-Pool als Entwurf. Einrichtung in einem Schritt (`swarmainet setup`, `install.sh`) als erster Teil des Ein-Klick-Clients. Offen: Rest des Ein-Klick-Clients (Dienst unter macOS und Windows, grafische Oberfläche) |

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

- Der Router ist eine Stichwort-Heuristik, kein Modell. Mit `cooperation.selection: bandit` (Opt-in) wählt der Bandit das Muster, und das Kompetenzprofil besetzt Ersteller und Prüfer; Planer und Synthese gehen weiter an das stärkste Modell, ohne Opt-in gelten feste Regeln.
- Die Freigabeklasse `reduced` kürzt und pseudonymisiert für fremde Knoten, beides erledigt aber ein Modell: Beim Kürzen kann Nötiges verloren gehen, und die Erkennung von Namen ist nicht vollständig. Auf Hardware mit zwei Knoten auf einem Rechner getestet (Verlauf mit neun persönlichen Angaben, keine kam beim fremden Knoten an) und über Standorte: Ein Koordinator auf einer VM mit Llama 3.1 8B zum Kürzen und Erkennen schickte einen Verlauf mit Name, Adresse, Geburtsdatum, Versichertennummer, E-Mail, Telefon und IBAN einer Patientin sowie dem Namen ihres Arztes an einen fremden Knoten auf einem VPS, der alles Empfangene aufzeichnete. Der Test fand zwei Lücken, die jetzt behoben sind (nur ein Teil einer E-Mail-Adresse ersetzt; der Nachname allein, nachdem der volle Name erkannt war). Danach kamen in vier Läufen E-Mail, IBAN, Telefon, Adresse, Geburtsdatum und der Name der Patientin nie an; der Name des Arztes kam in drei Läufen ganz oder teilweise an, weil das 8B-Modell ihn nicht oder nur als „Dr. Albers“ markierte. Die Erkennung ist also nur so vollständig wie das Modell dahinter.
- Streaming zeigt die Antwort nur dort live, wo keine Prüfung mehr folgt; mit Prüfung läuft der Entwurf in die Denkphase.
- Bilder in Anfragen nur als eingebettete data-URL und nur an Modelle mit `vision: true`; auf Hardware mit einem fremden Knoten und Qwen3.8-Flash getestet. Audio nur als Transkription (`/v1/audio/transcriptions`, nur bis `trusted`); lange Aufnahmen teilt das Gateway mit `ffmpeg` in überlappende Stücke. Auf Hardware getestet: eine Aufnahme von 57 Minuten in einer einzigen Anfrage, sieben Stücke von der VM über einen Knoten mit Nemotron-Transcribe in 143 s, ohne doppelte oder fehlende Wörter an den Nahtstellen. Die Stücke laufen parallel, der Gewinn hängt aber davon ab, wie viele Anbieter frei sind; mit nur einem Modell laufen sie nacheinander.

**Ressourcen**

- `vram_budget_gib` und `extra_power_max_w` (standardmäßig aus) zählen, was Fremdaufträge über den Wert ohne sie hinaus belegen; messbar nur über `nvidia-smi`, ohne greifen sie nicht (auch nicht für den Grafikspeicher bei gemeinsamem Speicher). Eigene Nutzung während eines Fremdauftrags zählt mit. GPU-Messung nur über `nvidia-smi` (ROCm und macOS folgen).
- Energiequelle nur Home Assistant (REST, lesend); MQTT und Modbus/SunSpec folgen.

**Netz**

- Noch nicht auf Hardware getestet: der Brückenknoten über VPN, Windows und macOS als Plattform, Mitgliedsnetze im Dauerbetrieb über Wochen.
- Hole Punching gelang im Hardwaretest über IPv6/QUIC, über IPv4 hinter Mobilfunk-CGNAT und über TCP nicht; dort laufen Verbindungen zwischen Standorten dauerhaft über einen Helfer.
- Portfreigabe nur per UPnP und NAT-PMP für IPv4, nicht per PCP; IPv6-Freigaben müssen im Router von Hand gesetzt werden. `port_mapping` ist nur mit einer NAT-Attrappe getestet.
- WebTransport/WebSocket über Port 443 fehlen; in Netzen, die nur Web-Verkehr erlauben, kommt ein Knoten nicht hinaus.
- `invite` braucht einen laufenden Knoten. Den Link liest ein Telefon mit `-qr` vom Bildschirm ab oder mit `-qr-png` aus einem Bild; auf ein anderes Gerät ohne Kamera muss er weiter auf anderem Weg (z. B. per Mail an sich selbst).
- Mitglieder eines privaten Netzes (PSK) lassen sich nicht einzeln entfernen; dafür gibt es Mitgliedsnetze.
- Der eingebaute DNS-Seed `seed.ai-swarms.net` nennt bisher nur einen Startknoten; das Konzept sieht mehrere unabhängige Betreiber vor.

**Verteilung**

- Fertige Programmdateien ab Version 0.4.0, aber nicht signiert; Windows und macOS sind noch nicht auf Hardware getestet.
- Protokoll in Version 0.1, inkompatible Änderungen sind möglich.
