# Lauf: Team mit Bilderzeugung (Hypothese 2, Abdeckung)

[English](../report-mix-gen.md) · **Deutsch**

29.11.2026. Ein kleiner Lauf, nicht die vollständige Messung: 6 Aufgaben, eine Stichprobe je Aufgabe. Er prüft den zweiten Zweig von [Hypothese 2](../../spec/de/measurement-plan.md#hypothese-2-team-kleiner-spezialisten): Löst ein Team Aufgaben, die keines seiner Mitglieder und kein großer Generalist allein löst? Nach dem [Probelauf](report-mix-probe.md) bringt das Team eine Fähigkeit ein, die den Generalisten fehlt: Es kann Bilder erzeugen.

## Aufbau

- **Aufgaben:** [`tasks-mix-gen-draft.jsonl`](../tasks-mix-gen-draft.jsonl) (SHA-256 `6302ae7a…`), 6 Aufgaben mit je 3 Teilen: eine Python-Funktion (Unit-Tests), eine Rechnung (exakter Wert) und ein zu erzeugendes Bild (etwa „ein rotes Fahrrad vor einer blauen Wand“). Gelöst ist eine Aufgabe, wenn alle Teile stimmen. Erzeugt von [`scripts/make_tasks_mix_gen.py`](../scripts/make_tasks_mix_gen.py), das Code und Zahlen gegen Musterlösungen prüft.
- **Bewertung der Bilder:** Die Bilder der Antwort (data-URLs) gehen der Reihe nach an die Bildteile; Qwen3.8 Flash als Prüfer beantwortet, ob das Bild die Kriterien zeigt (YES/NO). Ohne Bild ist der Teil falsch.
- **Plan:** [`plan-mix-gen.yaml`](../plan-mix-gen.yaml), `max_tokens: 32768` für alle Läufe. Ergebnisse: [`results-mix-gen.jsonl`](../results-mix-gen.jsonl) (Bilder entfernt, nur Größe und SHA-256 behalten; Peer-IDs ersetzt). Code-Stand `914435b`.
- **B · Generalisten:** Qwen3.8-27B (Q4, llama.cpp) und Qwen3.8 Flash (vLLM), je allein.
- **A · Team, kleiner Koordinator:** `llama3.1:8b` (Planer und Synthese), `qwen2.5-coder:7b`, `mathstral:7b` und Z-Image-Turbo (`image.generate`, hinter llama-swap), mit `decompose`.
- **A · Team, starker Koordinator:** Qwen3.8 Flash als einziger Agent mit `general` – also Planer und Synthese – mit `qwen2.5-coder:7b`, `mathstral:7b` und Z-Image-Turbo. Flash läuft auf eigener Maschine; Spezialisten und Bildmodell teilen sich eine andere.

## Ergebnisse

| Lauf | gelöst | Teile richtig | Code | Zahl | Bild | Tokens je gelöste Aufgabe | Median s | p (McNemar) gegen 27B |
|---|---|---|---|---|---|---|---|---|
| Generalist Qwen 27B | 0/6 | 12/18 | 6/6 | 6/6 | 0/6 | – | 14 | Referenz |
| Generalist Qwen3.8 Flash | 0/6 | 12/18 | 6/6 | 6/6 | 0/6 | – | 261 | 1,0 |
| Team, Koordinator `llama3.1:8b` | 1/6 | 13/18 | 2/6 | 5/6 | 6/6 | 33.700 | 40 | 1,0 |
| **Team, Koordinator Flash** | **6/6** | **18/18** | 6/6 | 6/6 | 6/6 | 5.700 | 104 | **0,031** |

Alle 12 von den Teams erzeugten Bilder hat der Prüfer akzeptiert. Die sechs Bilder des Teams mit Flash als Koordinator:

![Sechs erzeugte Bilder: rotes Fahrrad vor blauer Wand, gelbe Gummiente auf dem Wasser, verschneite Berge im Sonnenuntergang, Kaffeetasse von oben, schwarze Katze auf einem Bücherstapel, Leuchtturm bei Nacht](../img/mix-gen-images.jpg)

## Was die Antworten zeigen

- **Die Generalisten lösen Code und Rechnung vollständig, aber keinen Bildteil.** Qwen 27B schreibt „I cannot generate images“; kein Generalist kommt auf eine gelöste Aufgabe.
- **Der Koordinator entscheidet.** Beide Teams liefern die Bilder und die Zahlen. Mit `llama3.1:8b` verdirbt die Synthese den Code des Coders: Aus Funktionen wird `print("Answer 2:", "def celsius_to_kelvin…")`, Beispiele werden mit PIL-Code für das Bild aufgefüllt, Antwortzeilen fehlen. Flash übernimmt den Code der Spezialisten unverändert und nummeriert die Antwortzeilen richtig – mit einem Sechstel der Tokens.
- **Der erste Versuch** (vor den Korrekturen in `914435b`, mit `max_tokens: 8192`) löste mit dem kleinen Koordinator 2 von 6: Die Synthese schrieb den Platzhalter `image = Bild 1` in den Code und verschob die Nummerierung, der Planer wählte Go statt Python. Flash als Generalist endete bei drei Aufgaben im Nachdenken am Token-Limit. Planer und Synthese wurden angepasst, das Limit auf 32768 erhöht und der Lauf mit allen Aufbauten wiederholt.

## Ergebnis

Die Abdeckung ist gezeigt: Ein Team aus starkem Koordinator, kleinen Spezialisten und einem Bildmodell löst alle 6 Aufgaben, während keiner der Generalisten eine löst und kein Mitglied allein eine lösen könnte (Flash allein: 0/6; die Spezialisten erzeugen keine Bilder, das Bildmodell schreibt keinen Code). Nur mit kleinen Modellen bleibt das Team schwach (1/6), wie im Probelauf: Planung und Synthese brauchen ein starkes Modell.

Das ist die Form von Hypothese 2, die der Schwarm heute einlöst: **„starker Koordinator plus Spezialisten für Fähigkeiten, die ihm fehlen“**, nicht „kleine Modelle ersetzen ein großes“. Streng genommen weicht der Aufbau von der Behauptung des Messplans ab, weil der Koordinator kein kleines Modell ist.

**Grenzen:** nur 6 leichte Aufgaben mit je einer Stichprobe; p = 0,031 sagt nur, dass alle 6 unterschiedlich ausgegangenen Aufgaben an das Team gingen. Der Vorteil kommt ganz aus der Abdeckung, nicht aus besserer Qualität bei Text und Code. Flash ist zugleich Koordinator und Prüfer der Bilder; der Prüfer bewertet nur das Bild, das Flash nicht erzeugt hat. Nächster Schritt: 20 bis 30 Aufgaben mit schwereren Code- und Rechenteilen.
