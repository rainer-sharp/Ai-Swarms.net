# Lauf: Kanarienaufgaben auf Hardware

[English](../report-canary.md) · **Deutsch**

2.12.2026. Eine Prüfung von Stufe 6 der [Kooperations-Spezifikation](../../spec/de/cooperation.md#23-canary-aufgaben) mit echten Modellen: Gehen Kanarien im normalen Betrieb hinaus und werden verbucht? Passt, was sie über ein Modell aussagen, zu seinem Abschneiden bei echten Aufgaben? Und folgt die Besetzung nach Profil?

## Aufbau

- **Netz:** ein Koordinator ohne eigenes Modell (`cooperation.selection: bandit`) und ein Anbieter, als getrennte Prozesse auf einem Rechner, in einem eigenen privaten Testnetz. Der Anbieter bietet fünf Modelle an:

  | Modell | Server | Fähigkeiten |
  |---|---|---|
  | Qwen3.8 Flash | vLLM, auf einem anderen Rechner | `general`, `reasoning.math` |
  | llama3.1:8b | Ollama, auf einem dritten Rechner | `general` |
  | phi4-mini | Ollama, auf einem dritten Rechner | `general` |
  | gemma3:4b | Ollama, auf einem dritten Rechner | `general` |
  | mathstral:7b | Ollama, auf einem dritten Rechner | `reasoning.math` |

  Kein Modell gibt `strength` an; das Profil beginnt für alle gleich.
- **Aufträge:** 80 Aufträge nacheinander, jeweils im Muster `draft_verify_synthesize`. Jeder zweite ist eine Textaufgabe mit einer ganzen Zahl als Lösung (`reasoning.math`, anders formuliert als die Kanarien, auf Deutsch oder Englisch). Die übrigen sind kurze allgemeine Fragen (`general`).
- **Besetzung:** Ersteller und Prüfer wählt der Koordinator nach Profil.
- **Echte Aufträge:** Der Entwurf des Erstellers kommt aus dem Trace, seine letzte Zahl wird mit der Lösung verglichen.
- **Kanarienquote für die Messung erhöht:** `canary_rate` 0,25 und `canary_newcomer_rate` 0,5 statt 0,05 und 0,2, damit in 80 Aufträgen genug Kanarien zusammenkommen.
- **Ergebnisse:**
  - [`results-canary-tasks.jsonl`](../results-canary-tasks.jsonl): Aufträge und Schritte.
  - [`results-canary.jsonl`](../results-canary.jsonl): Kanarien, aus dem Log des Koordinators, Peer-IDs entfernt.
  - Skript: [`scripts/canary_hw.py`](../scripts/canary_hw.py).
  - Codestand `7ba8dd3` plus eine Logzeile je Kanarie.

## Ergebnisse

Alle 80 Aufträge wurden beantwortet, im Median nach 9,5 s, insgesamt in 22 Minuten. 49 Kanarien gingen hinaus; alle wurden beantwortet und verbucht, keine blieb ohne Signal.

| Modell | Ersteller: gewählt | Ersteller-Kanarien richtig | echte Textaufgaben richtig | Prüfer: gewählt | Prüfer-Kanarien richtig |
|---|---|---|---|---|---|
| Qwen3.8 Flash | 58 | **14/14** | **37/37** | 10 | **5/5** |
| mathstral:7b | 3 | 0/1 | 1/3 | 37 | 4/9 |
| llama3.1:8b | 6 | 1/3 | – | 6 | 1/3 |
| phi4-mini | 6 | 0/3 | – | 20 | 3/5 |
| gemma3:4b | 7 | 0/3 | – | 7 | 1/3 |

Echte Textaufgaben gingen nur an Modelle mit `reasoning.math`; für die allgemeinen Modelle gibt es deshalb keinen Vergleichswert.

Profil am Ende (Ersteller, Glicko-2):

| Modell | Fähigkeit | r | RD | Partien |
|---|---|---|---|---|
| Qwen3.8 Flash | `reasoning.math` | 1941 | 130 | 14 |
| llama3.1:8b | `general` | 1421 | 190 | 3 |
| mathstral:7b | `reasoning.math` | 1325 | 248 | 1 |
| phi4-mini | `general` | 1216 | 190 | 3 |
| gemma3:4b | `general` | 1216 | 190 | 3 |

Flash als Ersteller je 20 Aufträge: 13, 12, 18, 15.

## Was die Ergebnisse zeigen

- **Kanarien funktionieren im normalen Betrieb.** Ihr Aufwand fällt im Lauf nicht auf: Sie gehen nach dem Auftrag hinaus und verzögern die Antwort nicht.
- **Kanarien und echte Aufgaben stimmen überein.**
  - Flash löste jede Kanarie und jede echte Textaufgabe.
  - mathstral lag bei beiden meist daneben.
  - Die kleinen allgemeinen Modelle verrechneten sich in 8 von 9 Kanarien. Ihre Fehler lagen entweder knapp daneben (17.543 statt 17.563) oder es waren Antworten, die die Vorgabe „nur die Zahl“ nicht einhielten.
- **Die Besetzung folgt dem Profil.** Nach den ersten Kanarien ist Flash in den meisten Aufträgen Ersteller, in der zweiten Hälfte in 33 von 40.
  - Die kleinen Modelle bekommen bei allgemeinen Fragen noch gelegentlich eine Gelegenheit. Mit je drei Kanarien sind sie noch unsicher bewertet (RD 190), und die allgemeinen Fragen liefern kein anderes objektives Signal. Thompson Sampling gibt solchen Agenten absichtlich Gelegenheiten.
  - Mit mehr Kanarien schrumpft dieser Anteil weiter.
- **Ein schwacher Prüfer schadet nicht, weil ihm nicht vertraut wird.**
  - Bei Textaufgaben muss der Prüfer aus einer anderen Familie als der Ersteller kommen. Wenn Flash den Entwurf schreibt, bleibt nur mathstral; es wurde deshalb 37-mal Prüfer.
  - Bei echten Aufgaben erklärte es 12 der 37 richtigen Entwürfe von Flash für falsch.
  - Seine Prüfer-Kanarien zeigen dasselbe: 4 von 6 falschen Entwürfen übersehen, 1 von 3 richtigen abgelehnt. Seine ausgewogene Trefferquote liegt bei etwa 49 %, unter der Schwelle von 60 %; seine Urteile verschieben also keine Bewertung.
  - Die Bewertung von Flash beruht allein auf Kanarien und wurde von den Fehlalarmen nicht gedrückt.
  - Flash als Prüfer beurteilte die drei Entwürfe von mathstral richtig: Die zwei falschen bemängelte es, den richtigen ließ es gelten.

## Grenzen

- **Quote erhöht:** Mit den Standardwerten (5 %, Neulinge 20 %) braucht dieselbe Zahl Kanarien etwa fünfmal so viele Aufträge.
- **Ein Lauf, wenige Kanarien je kleinem Modell** (drei bis neun). Die Zahlen zeigen die Richtung, keine genauen Quoten.
- **Keine Manipulation auf Hardware:** Alle Modelle waren ehrlich. Die Manipulationstests (Saboteur, Fehlalarm-Prüfer) gibt es als Simulation ([§ 10](../../spec/de/cooperation.md#10-gate-und-messung)).
- **Nur Rechnen:** Kanarien prüfen `general` und `reasoning.math`; für Code braucht es die Sandbox (Phase 4).
- **Antworten auf Kanarien werden nicht gespeichert**, nur die daraus gelesene Zahl. Ein Modell, das mehr als die Zahl schreibt, kann als falsch zählen, weil die letzte Zahl seines Textes nicht das Ergebnis ist. Bei einigen Antworten von phi4-mini kam das vor (90 und 143 statt fünfstelliger Ergebnisse). Das passt zur Vorgabe „nur die Zahl“, mischt aber Rechnen und Befolgen der Anweisung.

## Fazit

Auf Hardware verhalten sich Kanarien wie spezifiziert: Sie gehen mit der eingestellten Quote hinaus, werden als objektives Signal verbucht und trennen innerhalb weniger Aufträge ein starkes Modell von schwachen. Was sie aussagen, passte zu den echten Aufgaben: 14/14 und 37/37 bei Flash; bei mathstral meist falsch (0/1 Kanarien, 1/3 echt). Ein schwacher Prüfer, der mangels Alternativen besetzt wird, bleibt dank der ausgewogenen Trefferquote ohne Einfluss auf die Bewertungen.
