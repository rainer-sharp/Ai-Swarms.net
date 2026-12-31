# Langzeittest: 24 Stunden mit wechselnden Teilnehmern

[English](../report-soak.md) · **Deutsch**

30./31.12.2026. Bleiben Speicher, Goroutinen und Dateien eines Knotens begrenzt, wenn ständig neue Teilnehmer kommen und gehen, und arbeitet er dabei fehlerfrei? Die Qualität der Antworten wurde nicht gemessen.

**Ergebnis:** stabiler Betrieb ohne Absturz, jede Chat-Anfrage beantwortet. Das Speicherkriterium ist **nicht ganz erfüllt**: Die Kredit-Boni werden im laufenden Betrieb nie aufgeräumt (etwa 11 MiB am Tag bei einer Anfrage je Sekunde). Die übrigen großen Posten haben eine Obergrenze, die die meisten nach 24 Stunden noch nicht erreicht hatten.

## Aufbau

- **Ein Rechner** der DGX-Spark-Klasse, eigenes offenes Testnetz auf 127.0.0.1 ohne DNS-Seed und mDNS, Code-Stand nach v0.26.0 mit den Grenzen für Koordinator und Kompetenzprofil.
- **Dauerhaft:** ein Koordinator ohne Modelle und ein fester Anbieter, die einander vertrauen. Beide wurden gemessen.
- **Wechselnd:** sechs Anbieter gleichzeitig. Alle 6 s endete einer (abwechselnd SIGTERM und `kill -9`), und ein neuer **mit neuer Identität** nahm seinen Platz ein: 14.393 Identitäten in 24 Stunden, 4.017 davon bekamen Arbeit.
- **Künstliches Backend** mit fester Antwort nach etwa 0,2 s; kein Modell und keine GPU beteiligt.
- **Last:** etwa eine Anfrage je Sekunde an den Koordinator (Chat, jede zehnte ein Embedding), dazu Anfragen der wechselnden Knoten selbst.
- **Messung:** jede Minute Speicher, Threads und offene Dateien aus `/proc`; Go-Heap und Goroutinen über pprof, das es nur in einem Test-Build gibt (Build-Tag `soak`). Skript: [`scripts/soak_hw.py`](../scripts/soak_hw.py), Daten alle 10 Minuten: [`results-soak-hw.jsonl`](../results-soak-hw.jsonl).

## Ergebnisse

| Kriterium | Ergebnis | Erfüllt |
|---|---|---|
| Goroutinen und offene Dateien steigen in den letzten 12 h um weniger als 5 % | 99 Goroutinen, 17 und 18 offene Dateien, unverändert (Median je 2 h) | ja |
| Mindestens 99 % beantwortet, Latenz am Ende nicht höher als am Anfang | Chat 77.761 von 77.761, Embeddings 8.637 von 8.640, wechselnde Knoten 4.660 von 4.668; Median 204 bis 205 ms, unverändert | ja |
| Kein Absturz, `profile.json` und Peer-Cache begrenzt | kein Absturz, kein Fehler im Log; `profile.json` höchstens 87 KB, Peer-Cache höchstens 2 KB | ja |
| Jeder Speicheranstieg gehört zu Quittungen, Schutz vor wiederholten Nachrichten oder DHT-Einträgen | nein: Auch die Kredit-Boni steigen | **nein** |

- **Gescheiterte Embeddings:** alle drei in den ersten 30 Sekunden, bevor der Koordinator das Embedding-Modell des Anbieters kannte.
- **Gescheiterte Anfragen wechselnder Knoten:** alle acht nach etwa 26 s mit geschlossener Verbindung. Das passt zum Ende des fragenden Knotens selbst, der etwa 36 s lebte; einzeln belegt ist es nicht.
- **Warten auf verschwundene Anbieter:** 172 der 4.668 Anfragen wechselnder Knoten (3,7 %) dauerten etwa 15 s, vermutlich weil sie einen gerade beendeten Anbieter gewählt hatten und die Ersatzanfrage frühestens nach 15 s startet. Die eigenen Anfragen des Koordinators, fast alle vom festen Anbieter bedient, dauerten höchstens 350 ms.

### Speicher

| | 2 h | 6 h | 12 h | 18 h | 24 h |
|---|---|---|---|---|---|
| Koordinator, RSS (MiB) | 60 | 109 | 150 | 179 | 197 |
| Koordinator, Heap (MiB) | 12 | 38 | 59 | 85 | 100 |
| Fester Anbieter, RSS (MiB) | 49 | 76 | 105 | 120 | 142 |
| Fester Anbieter, Heap (MiB) | 8 | 26 | 52 | 67 | 86 |

Herkunft laut Heap-Profilen in MiB (Stichprobe, daher auf etwa 1 MiB genau; jede Anforderung ist nach ihrem Aufrufweg zugeordnet):

| | Koordinator 12 h → 24 h | Anbieter 12 h → 24 h | Grenze |
|---|---|---|---|
| Quittungen | 26,7 → 49,6 | 19,2 → 39,5 | `credit.max_receipts`, 100.000 (aufgeräumt bei 110.000); 86.400 erreicht |
| DHT-Einträge und Peer-Adressen | 9,0 → 17,2 | 10,1 → 21,1 | verfallen spätestens nach 48 h und 24 h |
| Schutz vor wiederholten Nachrichten | 14,2 → 10,2 | 13,8 → 15,3 | 100.000 Einträge |
| **Kredit-Boni** | **5,4 → 11,2** | – | **keine bis zum Neustart** |
| Kreditkonten | – | 0 → 0,5 | keine bis zum Neustart |
| Kompetenzprofil | 1,5 → 1,0 | – | 2.000 Agenten |
| Übriges | 8,1 → 12,6 | 10,1 → 18,6 | siehe unten |

- **Kredit-Boni** (`internal/credit`): Der Knoten merkt sich jede Quittung für eigene Aufträge und jeden Bonus, damit eine spätere Bewertung noch gebucht werden kann. Löscht der Quittungsspeicher alte Quittungen, bleiben diese Einträge stehen. Auch das Journal `credit-bonus.jsonl` (1,7 MB nach 24 h) wird nie gekürzt, auch nicht beim Start. *Nach diesem Lauf behoben:* Boni, Journal und Konten werden jetzt zusammen mit den Quittungen aufgeräumt; der Lauf wurde nicht wiederholt.
- **Kreditkonten:** ein Eintrag je Peer, mit dem der Knoten je Arbeit getauscht hat, ebenfalls bis zum Neustart. Viel kleiner.
- **Übriges** ist vor allem Text aus gelesenen Nachrichten. Das passt zu den Quittungen, die solchen Text behalten; das Profil belegt es aber nicht.
- **Dateien:** `receipts.jsonl` wuchs auf 61 MB und ist wie die Quittungen begrenzt. Das Log des Koordinators wuchs um 16 MB am Tag; der Knoten rotiert es nicht selbst.

## Grenzen

- **24 Stunden sind zu kurz für das Plateau:** Die Quittungen hätten ihre Höchstzahl nach etwa 30 Stunden erreicht, die DHT-Einträge nach 48. Dass der Speicher dann nicht weiter steigt, folgt aus den Grenzen im Code, nicht aus dieser Messung.
- Alle Knoten liefen auf einem Rechner: kein NAT, kein Relay, kein Standortwechsel.
- Eine Anfrage je Sekunde über Tage ist weit mehr, als ein privater Knoten sieht; dort ist der Zuwachs am Tag entsprechend kleiner.
