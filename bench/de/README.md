# Benchmark

[English](../README.md) · **Deutsch**

Aufgaben und Lauf-Pläne für den Benchmark aus [`spec/de/benchmark.md`](../../spec/de/benchmark.md).

| Datei | Inhalt |
|---|---|
| `tasks-r1.jsonl` | Runde 1: 40 Code-Aufgaben (HumanEval/0, /4, … /156) und 40 Mathe-Aufgaben (GSM8K-Test 0, 33, … 1287) |
| `plan-r1.yaml` | Läufe für den Testaufbau (vLLM auf `host-a`, llama.cpp und Ollama auf `host-b`) |
| `results-r1.jsonl` | Ergebnisse, eine Zeile je Lauf und Aufgabe (entsteht beim Lauf) |
| `report-r1.md` | Bericht und Bewertung der Runde 1 (17.10.2026) |
| `tasks-mix-draft.jsonl` | Entwurf für Hypothese 2 (Team kleiner Spezialisten): 10 gemischte Aufgaben mit je 3 Teilen ([Format](../../spec/de/benchmark.md#gemischter-aufgabensatz-hypothese-2)) |
| `plan-mix.yaml` | Aufbauten A (Team mit `decompose`), B (große Generalisten) und C (jeder Spezialist allein) für Hypothese 2 |
| `results-mix-probe.jsonl`, `report-mix-probe.md` | Probelauf zu Hypothese 2 (29.11.2026): Das Team kleiner Spezialisten liegt klar hinter dem 27B-Generalisten |
| `tasks-mix-gen-draft.jsonl`, `plan-mix-gen.yaml` | Entwurf für die Abdeckung mit Bilderzeugung: 6 Aufgaben mit einem Teil, der ein Bild verlangt, geprüft von einem Bildmodell als Prüfer; erzeugt von `scripts/make_tasks_mix_gen.py` |
| `tasks-mix-gen.jsonl`, `plan-mix-gen-full.yaml` | Voller Satz für die Abdeckung mit Bilderzeugung: 30 Aufgaben, der Entwurf plus 24 mit schwereren Code-, Rechen- und Bildteilen |
| `results-mix-gen.jsonl`, `report-mix-gen.md`, `img/mix-gen-images.jpg` | Lauf mit Bilderzeugung (29.11.2026): Das Team mit Flash als Koordinator löst 6 von 6, die Generalisten keine |
| `results-mix-gen-full.jsonl`, `report-mix-gen-full.md` | Voller Satz mit Bilderzeugung (29.11.2026): Das Team mit Flash als Koordinator löst 27 von 30, die Generalisten keine |
| `results-failover-sim.jsonl`, `results-failover-hw.jsonl`, `results-failover-*-retry.jsonl`, `results-failover-sites.jsonl`, `report-failover.md`, `scripts/failover_hw.py`, `scripts/failover_sites.py` | Verfügbarkeit beim Ausfall von Anbietern (1./2.12.2026): zwei Anbieter beantworten 96,6 %, drei 99,2 %, einer 79 %; mit neuem Versuch 99,8 %, 100 % und 90 % |
| `results-canary.jsonl`, `results-canary-tasks.jsonl`, `report-canary.md`, `scripts/canary_hw.py` | Kanarienaufgaben auf Hardware (2.12.2026): Qwen3.8 Flash löste 14/14 Kanarien und 37/37 echte Textaufgaben, die kleinen Modelle beides meist nicht; ein schwacher Prüfer blieb ohne Einfluss |
| `results-code-canary.jsonl`, `results-code-canary-tasks.jsonl`, `report-code-canary.md`, `scripts/canary_hw.py --code` | Code-Kanarien auf Hardware (4.12.2026): Inkling-2-Mini und qwen3.8 lösten 10/10 Code-Kanarien, llama3.1:8b und gemma3:4b 5/10; gemma3:4b scheitert beim Rechnen, schreibt aber einfachen Code |
| `results-checks.jsonl`, `report-checks.md`, `scripts/checks_hw.py` | Code-Prüfung in Aufträgen auf Hardware (6.12.2026): Inkling-2-Mini bestand alle 43 geprüften Schritte, gemma3:4b 15/18, llama3.1:8b 11/16; die Besetzung wanderte zu Inkling, die kleinen Prüfer lösten 7 Fehlalarme aus und übersahen den einen falschen Entwurf |
| `results-credit-hw.jsonl`, `report-credit-hw.md` | Hardware-Test des gegenseitigen Kredits (7.12.2026), drei Knoten im offenen Testnetz: Ein Peer, der nur anfragt, bekommt den Unchoking-Anteil (etwa 101 s Slot-Zeit in 15 Minuten, 2 Ablehnungen `kredit ausgeschöpft`), ein Peer, der vorher geleistet hat, wird frei bedient (39 von 42 Anfragen, keine Kreditablehnung) |
| `results-credit-sim.jsonl`, `report-credit-sim.md` | Simulation des gegenseitigen Kredits (6.12.2026): Trittbrettfahrer und ein Sybil-Angreifer bekommen 10 % der Kapazität statt bis zu 77 %, ehrliche Knoten behalten 99,99–100 % ihrer Anfragen; die erste Fassung der Zulassung fiel durch und wurde überarbeitet |
| `results-soak-hw.jsonl`, `report-soak.md`, `scripts/soak_hw.py` | Langzeittest (30./31.12.2026): 24 Stunden mit 14.393 wechselnden Identitäten, kein Absturz, alle 77.761 Chat-Anfragen beantwortet; die Kredit-Boni werden im laufenden Betrieb nicht aufgeräumt |
| `tasks-mix-images-draft.jsonl`, `plan-mix-images.yaml` | Entwurf für die Abdeckung: 6 gemischte Aufgaben mit je einem erzeugten Bild, erzeugt von `scripts/make_tasks_mix_images.py` |

## Ablauf

```sh
./swarmainet bench hash bench/tasks-r1.jsonl          # SHA-256 muss mit tasks_sha256 im Plan übereinstimmen
./swarmainet bench run -limit 1 bench/plan-r1.yaml    # Probelauf: je Lauf eine Aufgabe pro Art
./swarmainet bench run bench/plan-r1.yaml             # voller Lauf, über Nacht
./swarmainet bench report bench/results-r1.jsonl      # Auswertung als Markdown
```

- Der Lauf ist **fortsetzbar**: bereits vorhandene Ergebnisse werden übersprungen. `-retry-errors` führt Aufgaben mit Fehler erneut aus, `-only lauf1,lauf2` beschränkt auf einzelne Läufe.
- Stimmt der SHA-256 des Aufgabensatzes nicht mit `tasks_sha256` im Plan überein, verweigert `bench run` den Lauf (Commit-Reveal).
- Schwarm-Läufe brauchen einen laufenden Knoten auf der VM und die Peers mit den in `agents` genannten Modellen.
- Die Pläne nennen die beiden Rechenserver des Testaufbaus `host-a` (vLLM) und `host-b` (llama.cpp, Ollama, llama-swap). Diese Namen in `/etc/hosts` auf die eigenen Server abbilden oder in einer Kopie des Plans ersetzen.
- `timeout_s` je Lauf begrenzt eine einzelne Anfrage (Standard 600 s bei `direct`, 1800 s bei `swarm`). Bei `decompose` gilt zusätzlich `tasks.decompose_deadline_s` des Knotens.
- `reasoning_effort` je Lauf (nur `direct`) stellt die Denkstufe des Modells ein, zum Beispiel `low`, `medium` oder `xhigh`; der Wert geht unverändert ans Backend. Ohne Angabe gilt der Standard des Modells; bei manchen ist das die höchste Stufe, die `max_tokens` aufbrauchen kann, bevor eine Antwort kommt.

## Bewertung

- **Code:** Der Code aus der Antwort läuft mit den verdeckten HumanEval-Tests in einer Sandbox (`bwrap`): nur `/usr` lesbar, kein Netz, keine Umgebungsvariablen, 1 GiB Speicher, 10 s CPU, 20 s Gesamtzeit.
- **Mathematik:** Die Zahl aus der letzten Zeile `Answer: …` (sonst die letzte Zahl im Text) muss exakt der GSM8K-Lösung entsprechen.
- **Zwischenschritte** (Schwarm-Läufe): Der Lauf fordert mit `X-SwarmAiNet-Trace: 1` die Texte aller Schritte an und bewertet Entwürfe, Teillösungen und Synthesen wie eine Endantwort (`step_solved`). Daraus berechnet der Bericht Trefferquote und Fehlalarme des Prüfers sowie die Wirkung von Überarbeitung und Synthese. Die Ergebnisdatei wird dadurch mehrere MB groß.
- **Self-Consistency** (`samples > 1`): Mathematik per Mehrheitsentscheid; Code nimmt den ersten Versuch, der die Beispiele aus dem Docstring besteht, sonst den ersten Versuch. 21 der 40 Code-Aufgaben haben keine brauchbaren Beispiele (17 ohne, 4 mit fehlerhaften Beispielen in HumanEval).

## Lizenzen

Die Aufgaben stammen aus [HumanEval](https://github.com/openai/human-eval) und [GSM8K](https://github.com/openai/grade-school-math), beide © OpenAI unter MIT-Lizenz (`LICENSE-human-eval`, `LICENSE-gsm8k`). Die Prompts sind um eine Antwortanweisung ergänzt.
