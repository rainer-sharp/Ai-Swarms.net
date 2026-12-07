# Hardware-Test: gegenseitiger Kredit im offenen Testnetz

[English](../report-credit-hw.md) · **Deutsch**

7.12.2026. Der Hardware-Teil des Gates des gegenseitigen Kredits ([Kredit](../../spec/de/credit.md) § 9): Wird mit mindestens drei Knoten im offenen Testnetz ein Peer, der nur anfragt, begrenzt, und einer, der auch anbietet, bedient? Der Simulationsteil steht im [Simulationsbericht](report-credit-sim.md).

## Aufbau

- **Drei Knoten auf drei Rechnern in einem LAN,** jeder eine frische Instanz im offenen Netz `swarmainet`, eingerichtet mit `swarmainet setup`, Code-Stand von v0.14.0. Sie kennen einander nur aus dem offenen Netz: keine `trusted_peers`, kein privates oder Mitgliedsnetz, Kredit mit den Standardwerten (`enforce` an, `unchoke_share` 0.1, `newcomer_units` 20, `growth` 2).
  - **Anbieter:** ein Rechner der DGX-Spark-Klasse mit Qwen3.8-Flash-Next (FP4, vLLM), `accept_public_tasks`, ein Slot für fremde Aufträge (`max_parallel_jobs` 1). Sein Unchoking-Budget beträgt damit 0,1 Slot-Sekunden je Sekunde, höchstens 60 s.
  - **Anbieter und Anfragender:** eine VM mit gpt-oss:20b (Ollama auf einem eigenen KI-Server), `accept_public_tasks`.
  - **Anfragender:** ein Notebook ohne Modelle.
- **Vorlauf:** Der Anbieter schickte zuerst Aufträge an das Modell der VM, damit die VM für ihn etwas geleistet hatte (0,58 Einheiten, Kreditgrenze 21,2 Einheiten). Das Notebook hat nie etwas geleistet.
- **Last:** 10 bis 14 Minuten gleichzeitig, jeweils public-Aufträge (`X-SwarmAiNet-Privacy: public`, Muster `single`, `max_tokens` 800) nur an das Modell des Anbieters (`X-SwarmAiNet-Agents`):
  - **Notebook:** zwei parallele Anfragen ohne Pause;
  - **VM:** eine Anfrage alle 10 s, etwa 40 % des Slots.
- **Messung:** alle 10 s `GET /api/credit` des Anbieters (Budget, Konten), dazu je Anfrage Dauer und Ergebnis beim Anfragenden. Skript außerhalb des Repositorys; Daten: [`results-credit-hw.jsonl`](../results-credit-hw.jsonl) (Knoten nach Rolle benannt, ohne Peer-IDs).

## Ergebnisse

Dritter Lauf, 892 s beim Anbieter. Der erste Lauf wurde verworfen (`max_tokens` 150 war für das nachdenkende Modell zu klein), der zweite ebenso (nach 4 Minuten belegte ein anderer Nutzer die GPU des Anbieters, und sein Ressourcenmanager lehnte alle fremden Aufträge ab).

| | Anfragender (Notebook) | Anbieter und Anfragender (VM) |
|---|---|---|
| Anfragen | 19 | 42 |
| beantwortet | 11 | 39 |
| abgelehnt mit `kredit ausgeschöpft` | 2 | 0 |
| abgelehnt mangels Kapazität (`keine kapazität`) | 6 | 0 |
| andere Fehler | 0 | 3 (Token-Grenze des Modells) |
| Teilaufträge beim Anbieter (Quittungen) | 11 | 39 |
| vom Anbieter erhaltene Einheiten | 4,0 | 14,8 |
| Zulassung | nur über das Unchoking-Budget | frei, ohne Budget |
| Dauer beantworteter Anfragen | 4 bis 99 s | Median 9,9 s, höchstens 92 s (allein 3,6 s) |

- **Der Anfragende wird begrenzt:** Sobald die Last des Notebooks lief, fiel das Budget des Anbieters von 60 s auf 8 s und blieb danach zwischen 5 und 17 s: Das Notebook bekam nur, was mit 0,1 s je Sekunde nachfloss. Über den ganzen Lauf nutzte es etwa 101 s Slot-Zeit (geschätzt aus den Budget-Proben), unter der Grenze von 60 s plus 10 % von 892 s, 149 s. Zweimal lehnte der Anbieter es ausdrücklich mit `kredit ausgeschöpft` ab, genau als das Budget fast leer war.
- **Der Anbieter wird bedient:** Keine Anfrage der VM wurde vom Kredit abgelehnt, und ihre Teilaufträge berührten das Budget nicht (es blieb voll, solange nur die VM arbeitete). Die VM nutzte 372 s der Slot-Zeit des Anbieters, fast viermal so viel wie das Notebook.
- **Der Preis für die VM ist Warten:** Mit nur einem Slot musste die VM warten, wenn ein Teilauftrag des Notebooks ihn belegte; ihre Dauer stieg im Median von 3,6 s auf 9,9 s. Das passt zur Simulation (dort stieg die p95-Wartezeit ehrlicher Knoten mit zwei Slots je Knoten von 0 auf 3–4 s).

## Grenzen

- **Drei Knoten, ein Anbieter, ein Slot.** Der Test zeigt die Zulassung auf echter Hardware und über das echte Protokoll; der Anteil von 10 % über viele Anbieter und Angreifer kommt aus der Simulation.
- **Kapazitätsablehnungen nicht zugeordnet:** Sechs Anfragen des Notebooks scheiterten mit `keine kapazität`, während das Budget voll war, und die VM kam in denselben Minuten nur mit etwa jeder dritten Anfrage durch. Entweder war der Slot belegt, oder die mittlere GPU-Auslastung überschritt unter der Testlast die Schwelle des Ressourcenmanagers (60 %); dessen Zustand wurde nicht mitgeschrieben. Es sind keine Kreditablehnungen (die lauten `kredit ausgeschöpft`), sie verkürzen aber die Messung auf der Seite des Notebooks.
- **Gleiches LAN:** Die Knoten fanden einander über das offene Netz, waren aber direkt verbunden; Latenz spielt für die Zulassung keine Rolle.
- **Kurze Läufe:** 15 Minuten; Verblassen (Halbwertszeit 90 Tage) spielt keine Rolle.

## Fazit

Der Hardware-Teil des Gates ist erfüllt: Ein Peer, der nur angefragt hat, bekommt den Unchoking-Anteil des Anbieters und wird abgelehnt, sobald das Budget verbraucht ist; ein Peer, der vorher etwas geleistet hat, wird frei bedient. Zusammen mit der Simulation ist das Gate der Kredit-Stufen 1 und 2 erfüllt.
