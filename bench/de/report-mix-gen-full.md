# Lauf: voller Aufgabensatz mit Bilderzeugung (Hypothese 2, Abdeckung)

[English](../report-mix-gen-full.md) · **Deutsch**

29.11.2026. Die Messung mit dem vollen Aufgabensatz: 30 Aufgaben, eine Stichprobe je Aufgabe. Sie wiederholt den [Lauf mit 6 Aufgaben](report-mix-gen.md) mit 24 weiteren Aufgaben, deren Code-, Rechen- und Bildteile schwerer sind. Frage wie in [Hypothese 2](../../spec/de/measurement-plan.md#hypothese-2-team-kleiner-spezialisten): Löst ein Team Aufgaben, die keines seiner Mitglieder und kein großer Generalist allein löst?

## Aufbau

- **Aufgaben:** [`tasks-mix-gen.jsonl`](../tasks-mix-gen.jsonl) (SHA-256 `caf66816…`), 30 Aufgaben mit je 3 Teilen: eine Python-Funktion (Unit-Tests), eine Rechnung (exakter Wert) und ein zu erzeugendes Bild. Die Reihenfolge der Teile wechselt. Die ersten 6 Aufgaben sind der Entwurf; die übrigen 24 verlangen Algorithmen mit Randfällen (Intervalle zusammenführen, Klammerprüfung, Spiralreihenfolge, Luhn-Prüfung), mehrstufige Rechnungen (Zinseszins, Bevölkerungsrückgang, Summen mit Bedingungen) und Bilder mit mehreren Bedingungen („genau drei rote Äpfel auf einem weißen Teller“). Erzeugt und gegen Musterlösungen geprüft von [`scripts/make_tasks_mix_gen.py`](../scripts/make_tasks_mix_gen.py).
- **Bewertung:** wie im ersten Lauf; Qwen3.8 Flash als Prüfer antwortet je Bild YES/NO.
- **Plan:** [`plan-mix-gen-full.yaml`](../plan-mix-gen-full.yaml), `max_tokens: 32768`. Ergebnisse: [`results-mix-gen-full.jsonl`](../results-mix-gen-full.jsonl) (Bilder entfernt, nur Größe und SHA-256 behalten; Peer-IDs und Backend-Adressen ersetzt). Code-Stand `6e3ea2b`.
- **Aufbauten:** wie im ersten Lauf – Qwen3.8-27B und Qwen3.8 Flash je allein (B); das Team mit `llama3.1:8b` als Koordinator und das Team mit Flash als Koordinator, jeweils mit `qwen2.5-coder:7b`, `mathstral:7b` und Z-Image-Turbo (A). Das 27B lief zuerst und allein und wurde danach entladen, damit Spezialisten und Bildmodell den Speicher ihrer Maschine für sich hatten.

## Ergebnisse

| Lauf | gelöst | Teile richtig | Code | Zahl | Bild | Fehler | Tokens je gelöste Aufgabe | Median s | Δ zu 27B (95 %) | nur 27B / nur Lauf | p (McNemar) |
|---|---|---|---|---|---|---|---|---|---|---|---|
| Generalist Qwen 27B | 0/30 | 55/90 | 27/30 | 28/30 | 0/30 | 0 | – | 16 | Referenz | – | – |
| Generalist Qwen3.8 Flash | 0/30 | 54/81 | 27/27 | 27/27 | 0/27 | 3 | – | 292 | ±0 pp | 0 / 0 | 1,0 |
| Team, Koordinator `llama3.1:8b` | 2/30 | 49/90 | 9/30 | 13/30 | 27/30 | 0 | 85.900 | 39 | +6,7 pp [0; +16,7] | 0 / 2 | 0,50 |
| **Team, Koordinator Flash** | **27/30** | **81/81** | 27/27 | 27/27 | 27/27 | 3 | 7.600 | 170 | **+90 pp [+76,7; +100]** | **0 / 27** | **1,5 · 10⁻⁸** |

Fehler sind Abbrüche ohne Antwort. Sie zählen als nicht gelöst, und ihre Teile werden nicht bewertet. Daher stehen dort je Art 27 statt 30 Teile.

## Was die Antworten zeigen

- **Die Generalisten lösen Code und Rechnung fast vollständig, aber keinen Bildteil.** Sie schreiben „I cannot generate images“ oder bieten statt eines Bildes PIL-Code an. Qwen 27B hat 5 der 60 Code- und Rechenteile falsch:
  - Drei Funktionen fallen durch die Tests: Intervalle zusammenführen, Spiralreihenfolge, Matrixmultiplikation.
  - Bei der Summe der Vielfachen von 3 oder 5 bis 1000 fehlt die 1000 selbst: 233.168 statt 234.168.
  - Bei der Bevölkerung nach 4 Jahren kommt 44.128 statt 44.265 heraus.
- **Das Team mit Flash als Koordinator hat keinen bewerteten Teil falsch.** Alle 27 beantworteten Aufgaben sind gelöst, auch alle 27 Bilder, darunter die mit mehreren Bedingungen. Die Arbeitsteilung kostet keine Qualität: Code und Zahlen der Spezialisten kommen unverändert durch die Synthese.
- **Das Team mit kleinem Koordinator scheitert wie zuvor an der Synthese.**
  - Bilder: 27 von 30 sind richtig. Eines fehlt, weil der Plan von `llama3.1:8b` ungültig war. Zwei lehnte der Prüfer ab: „genau drei rote Äpfel“ und „ein Schneemann mit Karottennase und schwarzem Hut“.
  - Code und Rechnung: Nur 9 von 30 Code- und 13 von 30 Rechenteilen stimmen. Die Synthese vermischt Code mit Rechnungen (`A = initial * (1 + rate)^(years)`), füllt ihn mit PIL-Code für das Bild auf und verliert Antwortzeilen.
  - In 15 von 30 Antworten schrieb sie wieder Bildverweise in Code-Blöcke, die der Orchestrator entfernte.
- **Aufwand:** Das Team mit Flash braucht 7.600 Tokens je gelöste Aufgabe, ein Neuntel des kleinen Teams. Es ist langsamer als das 27B, im Median 170 s statt 16 s. Planer, Spezialisten, Bildmodell und Synthese laufen nacheinander, und die Spezialisten teilen sich eine Maschine.

### Die sechs Abbrüche

Alle sechs sind Grenzen des Messaufbaus, keine falschen Antworten:

- **Team mit Flash** (`gen/20`, `gen/21`, `gen/28`): Abbruch nach genau 300 s. Das ist die Standardfrist eines Auftrags auf dem Knoten (`tasks.deadline_s`). Die übrigen Aufgaben dieses Laufs dauerten 79 bis 299 s.
- **Flash allein:** Zweimal (`gen/05`, `gen/18`) griff die feste Zeitgrenze von 10 Minuten des Backend-Clients, während Flash noch nachdachte. Einmal (`gen/11`) lieferte vLLM eine leere Antwort.

Jede Seite verliert so drei Aufgaben. Selbst wenn man die drei des Teams dem 27B als gelöst gutschriebe, bliebe das Ergebnis eindeutig: 27 zu 3, p < 10⁻⁵.

## Ergebnis

Die volle Messung bestätigt den Lauf mit 6 Aufgaben: **Ein starker Koordinator mit kleinen Spezialisten und einem Bildmodell löst 27 von 30 Aufgaben, die keiner der Generalisten löst.** Dabei geht keine Aufgabe verloren, die das 27B löst. Das Intervall des Vorsprungs (+77 bis +100 Prozentpunkte) liegt weit von null.

Der Vorteil kommt aus der Abdeckung, also dem Bild, und kostet nichts: Das Team hat bei Code und Rechnung keinen Fehler, das 27B fünf.

Wie zuvor ist das die Form von Hypothese 2, die der Schwarm heute einlöst: **„starker Koordinator plus Spezialisten für Fähigkeiten, die ihm fehlen“**. Nur mit kleinen Modellen bleibt das Team schwach (2/30). Die Behauptung des Messplans, ein Team *kleiner* Spezialisten, ist nicht erfüllt, weil der Koordinator kein kleines Modell ist.

**Grenzen:**
- Eine Stichprobe je Aufgabe.
- Flash ist zugleich Koordinator und Prüfer der Bilder. Es bewertet nur Bilder, die es nicht selbst erzeugt hat.
- Aufbau C des Messplans, jeder Spezialist allein, ist nicht gemessen. Dass keiner allein eine Aufgabe löst, folgt aus den Aufgaben: Die Sprachmodelle erzeugen keine Bilder, das Bildmodell schreibt keinen Code.
- Die sechs Abbrüche ließen sich mit höheren Grenzen wiederholen (`bench run -retry-errors`).
