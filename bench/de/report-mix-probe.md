# Probelauf: Team kleiner Spezialisten (Hypothese 2)

[English](../report-mix-probe.md) · **Deutsch**

29.11.2026. Ein Probelauf, nicht die Messung: 10 Aufgaben aus dem Entwurf des Aufgabensatzes, eine Stichprobe je Aufgabe. Er prüft, ob die Aufbauten von [Hypothese 2](../../spec/de/measurement-plan.md#hypothese-2-team-kleiner-spezialisten) zusammenspielen und wo das Team steht.

## Aufbau

- **Aufgaben:** [`tasks-mix-draft.jsonl`](../tasks-mix-draft.jsonl) (SHA-256 `0919af45…`), 10 gemischte Aufgaben mit je 3 Teilen (Code, Rechnung, Fakten), je Teil bewertet; gelöst, wenn alle Teile stimmen. Ergebnisse: [`results-mix-probe.jsonl`](../results-mix-probe.jsonl), Plan: [`plan-mix.yaml`](../plan-mix.yaml).
- **B · Generalisten:** Qwen3.8-27B (Q4, llama.cpp) und Qwen3.8 Flash (vLLM), je allein.
- **C · Spezialisten allein** (Ollama, alle gleichzeitig geladen, Kontext 16K): `qwen2.5-coder:7b` (Code), `llama3.1:8b` (allgemein, Stärke 5), `phi4-mini` (allgemein), `gemma3:4b` (allgemein, Bilder), `mathstral:7b` (Mathe).
- **A · Team:** diese Spezialisten als Schwarm, mit `decompose` (Planer, Teilaufgaben, Synthese) und zum Vergleich mit Entwurf und Prüfung ohne Zerlegung.
- Die direkten Läufe liefen einmal; die Team-Läufe in zwei Fassungen: zuerst mit Planer und Synthese reihum nach Auslastung und `phi4-mini` als Mathe-Spezialist (`-reihum`), dann, nach den Korrekturen unten, mit Planer und Synthese nach Stärke und `mathstral` als Mathe-Spezialist.

## Ergebnisse

| Lauf | gelöst | Teile richtig | Code | Zahl | Text | Tokens je gelöste Aufgabe |
|---|---|---|---|---|---|---|
| Generalist Qwen 27B | **7/10** | 26/30 | 10/11 | 12/14 | 4/5 | 800 |
| Generalist Qwen3.8 Flash | **8/10** | 24/24 ¹ | 9/9 | 12/12 | 3/3 | 2.600 |
| Coder allein | 3/10 | 21/30 | 9/11 | 8/14 | 4/5 | 1.350 |
| gemma3:4b allein | 2/10 | 17/30 | 10/11 | 5/14 | 2/5 | 3.000 |
| llama3.1:8b allein | 1/10 | 11/30 | 8/11 | 3/14 | 0/5 | 4.500 |
| phi4-mini allein | 0/10 | 12/30 | 6/11 | 3/14 | 3/5 | – |
| mathstral:7b allein | 0/10 | 6/30 | 2/11 | 4/14 | 0/5 | – |
| Team `decompose` (reihum) | 2/10 | 14/30 | 6/11 | 5/14 | 3/5 | 25.900 |
| Team `decompose` (nach Stärke) | **0/10** | 13/30 | 6/11 | 6/14 | 1/5 | – |
| Team Entwurf + Prüfung (reihum) | 1/10 | 14/30 | 3/11 | 9/14 | 2/5 | 19.100 |
| Team Entwurf + Prüfung (nach Stärke) | 3/10 | 18/30 | 5/11 | 10/14 | 3/5 | 4.400 |

¹ Zwei Aufgaben von Flash endeten wegen langen Nachdenkens am Token-Limit (8192); für sie gibt es keine bewerteten Teile.

Gegenüber Qwen 27B ist das Team mit `decompose` deutlich schlechter (−70 Prozentpunkte, McNemar p = 0,016); die Abdeckung ist 0, keine Aufgabe löst nur das Team.

## Was schiefging und was behoben wurde

Die Probeläufe haben Fehler aufgedeckt, die vor dem letzten Lauf behoben wurden:

- **Budget der Synthese:** Mit `max_subtasks: 8` verbrauchten Planer und Teilaufgaben das Budget, die Synthese fehlte und die Ergebnisse kamen unverbunden zurück. Der letzte Teilauftrag ist jetzt der Synthese vorbehalten.
- **Ungültiges JSON kleiner Planer:** Das Schema geht jetzt zusätzlich als `response_format` mit, sodass Ollama, vLLM und llama.cpp gültiges JSON erzwingen; die Fähigkeiten sind eine feste Auswahl.
- **Synthese lässt Code weg:** Sie soll Code unverändert übernehmen, fehlende Code-Blöcke werden angehängt.
- **Planer und Synthese beim schwächsten Modell:** Sie wurden reihum nach Auslastung verteilt; jetzt gehen sie an das stärkste eigene Modell (hier `llama3.1:8b`).
- **Bewertung:** Zeilen `Answer <n>:`, die kleine Modelle in den Code-Block schreiben, werden vor den Tests entfernt.

Besser wurde das Team dadurch nicht. Ein Blick in die Antworten:

- **Die Spezialisten liefern falsche Inhalte.** `mathstral` rechnet hier nicht besser als die anderen (Mehrwertsteuer 280,95 statt 276, Sprit 39,93 statt 39,78) und hält das Antwortformat kaum ein.
- **Die Synthese durch ein 8B-Modell verdirbt richtige Teile:** Sie verschiebt die Nummerierung („Answer 2: pear“ für den Text-Teil 3), ersetzt Funktionen durch Platzhalter und hängt fremde Schritte an.
- **Jede Übergabe kostet:** Planer → Teilaufgabe → Synthese sind drei Stellen, an denen kleine Modelle Information verlieren. Das Team ohne Zerlegung schneidet besser ab als `decompose`, aber nur so gut wie der Coder allein, mit dem Dreifachen an Tokens.

## Ergebnis

Bei Text, Code und Rechnen ersetzt ein Team aus 4B- bis 8B-Modellen mit diesem Aufbau keinen 27B-Generalisten; Hypothese 2 ist dort klar verfehlt. Grenzen: nur 10 leichte Aufgaben, eine Stichprobe, Standardeinstellungen der Modelle.

Offen bleibt die **Abdeckung**: Aufgaben mit Bildern und Sprache, die das 27B gar nicht bearbeiten kann, das Team aber schon (`gemma3:4b` sieht Bilder, Nemotron Transcribe transkribiert). Der nächste Schritt ist ein Aufgabensatz mit solchen Teilen ([Benchmark](../../spec/de/benchmark.md#gemischter-aufgabensatz-hypothese-2)).
