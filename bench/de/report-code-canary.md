# Lauf: Code-Kanarien auf Hardware

[English](../report-code-canary.md) · **Deutsch**

4.12.2026. Eine Prüfung der Code-Kanarien ([Sandbox](../../spec/de/sandbox.md) § 8 Stufe 3, [Kooperation](../../spec/de/cooperation.md#23-canary-aufgaben) § 2.3) mit echten Modellen: Gehen Code-Kanarien hinaus und werden verbucht, funktioniert die Prüfung in der Sandbox mit echten Antworten, und trennen sie starke von schwachen Modellen? Gleicher Aufbau wie der [Kanarien-Lauf](report-canary.md) vom 2.12., mit Code statt Textaufgaben.

## Aufbau

- **Netz:** ein Koordinator ohne eigenes Modell (`cooperation.selection: bandit`) und ein Anbieter als getrennte Prozesse auf einem Rechner, in einem eigenen privaten Testnetz.
- **Zwei Läufe mit je zwei Modellen,** alle auf einem Rechner, mit den Fähigkeiten `code.python` und `general`:

  | Lauf | Modell | Server |
  |---|---|---|
  | stark | Inkling-2-Mini (Q4_K_M) | llama.cpp |
  | stark | qwen3.8 | Ollama |
  | klein | llama3.1:8b | Ollama |
  | klein | gemma3:4b | Ollama |

- **Aufträge:** 24 je Lauf, nacheinander, jeweils mit dem Muster `draft_verify_synthesize`. Jeder zweite ist eine kurze Code-Anfrage (`code.python`, z. B. Intervalle zusammenfassen, römische Zahlen, verschachtelte Listen abflachen; deutsch oder englisch), die übrigen sind kurze allgemeine Fragen (`general`). Die echten Code-Anfragen werden nicht bewertet: Dazu müsste ihr Code außerhalb der Sandbox laufen.
- **Kanarien:** Bei einem Agenten mit beiden Fähigkeiten wird je Kanarie zwischen einer Rechnung (`general`) und einer Code-Kanarie (`code.python`) gelost. Eine Code-Kanarie verlangt eine Funktion `transform(s)`, die zwei bis vier Umformungen einer Zeichenkette anwendet; der Knoten berechnet die erwarteten Ausgaben selbst und prüft die Funktion mit 10 Paaren aus Eingabe und Ausgabe in der `bwrap`-Sandbox, das Urteil fällt außerhalb ([Sandbox](../../spec/de/sandbox.md) § 5). Prüfer bekommen einen Entwurf, der in der Hälfte der Fälle bei mindestens einer Eingabe falsch rechnet.
- **Kanarienrate für die Messung erhöht:** `canary_rate` 0,5 und `canary_newcomer_rate` 1,0 statt 0,05 und 0,2. `max_tokens` 6144, Frist 600 s je Auftrag; eine Kanarie darf höchstens 3 Minuten dauern (im Knoten fest).
- **Ergebnisse:**
  - [`results-code-canary-tasks.jsonl`](../results-code-canary-tasks.jsonl): Aufträge und Schritte, Feld `run` = `strong` oder `small`.
  - [`results-code-canary.jsonl`](../results-code-canary.jsonl): Kanarien aus dem Log des Koordinators, Peer-IDs entfernt.
  - Skript: [`scripts/canary_hw.py`](../scripts/canary_hw.py) mit `--code`.
  - Code-Stand `f09af8d`.

## Ergebnisse

Beide Läufe beantworteten alle 24 Aufträge: der starke in 42 Minuten (Median 94 s je Auftrag), der kleine in 5 Minuten (Median 10 s).

**Code-Kanarien**

| Modell | Ersteller richtig | Richtige Fälle falscher Ersteller | Prüfer richtig | Falsche Entwürfe erkannt | Richtige Entwürfe bestätigt |
|---|---|---|---|---|---|
| qwen3.8 | **7/7** | – | **5/5** | 3/3 | 2/2 |
| Inkling-2-Mini | **3/3** | – | **5/5** | 2/2 | 3/3 |
| gemma3:4b | 4/6 | 3 und 4 von 10 | 1/2 | 1/1 | 0/1 |
| llama3.1:8b | 1/4 | 1, 1 und 2 von 10 | 4/4 | 3/3 | 1/1 |

**Rechen-Kanarien (`general`), zum Vergleich**

| Modell | Ersteller richtig | Prüfer richtig |
|---|---|---|
| qwen3.8 | 8/8 | 3/3 |
| Inkling-2-Mini | 5/5 | 4/4 |
| gemma3:4b | 0/6 | 3/4 |
| llama3.1:8b | 0/5 | 4/5 |

Kanarien insgesamt: 40 verbucht im starken Lauf, 36 im kleinen. Je Lauf blieb eine Kanarie ohne Signal: im starken Lauf lief eine Prüfer-Kanarie an Inkling über die 3 Minuten; im kleinen Lauf lieferte gemma3:4b ein Urteil, das kein gültiges JSON war.

Profil am Ende (Ersteller, Glicko-2, Startwert 1500):

| Modell | `code.python` r (Partien) | `general` r (Partien) |
|---|---|---|
| Inkling-2-Mini | 1784 (3) | 1836 (5) |
| qwen3.8 | 1762 (8) | 1884 (8) |
| gemma3:4b | 1596 (6) | 1196 (7) |
| llama3.1:8b | 1346 (4) | 1164 (5) |

Die beiden Läufe hatten getrennte Profile; die Bewertungen vergleichen Modelle innerhalb eines Laufs, nicht über die Läufe hinweg.

## Was die Ergebnisse zeigen

- **Code-Kanarien funktionieren im Betrieb.** Alle Code-Kanarien wurden innerhalb der Zeitgrenze beantwortet, keine scheiterte an der Sandbox. Die Funktionen der starken Modelle bestanden jedes Mal alle 10 Fälle.
- **Sie trennen starke von schwachen Modellen.**
  - Die starken Modelle lösten alle 10 Code-Kanarien.
  - Von den kleinen Modellen löste gemma3:4b 4 von 6, llama3.1:8b 1 von 4. Ihre falschen Funktionen trafen 1 bis 4 von 10 Fällen: plausibler Code, der bei einem Teil der Eingaben scheitert.
- **Code und Rechnen sind verschiedene Fähigkeiten.** gemma3:4b löst keine Rechen-Kanarie (0/6), aber die meisten Code-Kanarien (4/6); seine Bewertung in `code.python` stieg über den Startwert, in `general` fiel sie auf 1196. Ein Profil je Fähigkeit bildet das ab; ein einziger Wert je Modell nicht.
- **Prüfer erkennen falsche Code-Entwürfe meist,** auch die kleinen: Alle falschen Entwürfe wurden beanstandet. gemma3:4b lehnte allerdings auch den einen richtigen Entwurf ab, den es sah – ein Fehlalarm.
- **Die Besetzung folgt mit 24 Aufträgen nur langsam.** Im starken Lauf war qwen3.8 in der zweiten Hälfte bei 5 von 6 Code-Anfragen Ersteller (erste Hälfte 3 von 6). Im kleinen Lauf war gemma3:4b in der zweiten Hälfte bei 4 von 6 Code-Anfragen Ersteller (erste Hälfte 3 von 6). Bei so wenigen Aufträgen ist das eine Richtung, kein Ergebnis.

## Grenzen

- **Rate erhöht:** Mit den Standardwerten (5 %, Neulinge 20 %) braucht dieselbe Zahl Kanarien fünf- bis zehnmal so viele Aufträge.
- **Wenige Kanarien je Modell und Fähigkeit** (zwei bis acht). Die Zahlen zeigen die Richtung, keine genauen Quoten.
- **Nur eine Art von Code-Kanarien:** Ketten von Umformungen einer Zeichenkette. Den starken Modellen fallen sie leicht; Kanarien sollen schwache oder unehrliche Agenten erkennen, nicht starke einordnen.
- **Echte Code-Anfragen nicht bewertet:** Der Vergleich zwischen Kanarien und echten Aufträgen aus dem ersten Kanarien-Lauf fehlt hier. Dafür bräuchten auch die echten Anfragen Paare aus Eingabe und Ausgabe.
- **Zeitgrenze fest bei 3 Minuten:** Bei Modellen, die lange nachdenken, lief eine von 40 Kanarien darüber. Eine einstellbare Grenze wäre besser.
- **Keine Manipulation auf Hardware:** Alle Modelle waren ehrlich. Dass eine unehrliche Antwort (`os._exit(0)`, verändertes Harness) nicht besteht, decken Tests in `internal/sandbox` ab.

## Fazit

Code-Kanarien verhalten sich auf Hardware wie spezifiziert: Sie gehen mit der eingestellten Rate hinaus, werden in der Sandbox über Paare aus Eingabe und Ausgabe geprüft, fließen je Fähigkeit ins Profil und trennen die starken Modelle (10/10) von den kleinen (5/10). Sie zeigen auch, wozu ein Profil je Fähigkeit gut ist: Ein kleines Modell, das beim Rechnen scheitert, kann trotzdem einfachen Code schreiben.
