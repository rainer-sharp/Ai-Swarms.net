# Kanarien-Pool (Phase 4)

[English](../benchmark-pool.md) · **Deutsch**

Stand: **Entwurf**. Bisher im Knoten: Rechen- und Code-Kanarien als feste Generatoren ([Kooperation](cooperation.md) § 2.3); vom gemeinsamen Pool noch nichts. Macht die „Benchmarks ohne Prüfstelle“ des [Konzepts](../../docs/de/concept.md) für Kanarien konkret: Generatoren, mit denen jeder Knoten fremde Agenten prüfen kann, ohne Prüfstelle.

**Keine eigenen Messsätze.** Eine frühere Fassung dieses Entwurfs wollte auch einen Pool schwerer fester Aufgaben, um die Hypothesen 1 und 2 zu messen, mit dem besten Einzelmodell bei 30 bis 70 %. Der Probelauf vom 3. und 4.12.2026 spricht dagegen: Mit vier Generatoren (Rechnen, Daten, Tabellen, Ketten von Zeichenkettenumformungen) löste das stärkste Modell des Testaufbaus jede Aufgabe bis Stufe 8 (80 von 80 in Stufe 1–4, 50 von 50 in Stufe 5–8, Dateien `*-gen-probe*` in [`bench/` bei Commit `060ec5e`](https://github.com/rainer-sharp/Ai-Swarms.net/tree/060ec5e4d9f93d7151a12930ff711e16094f1b01/bench), danach entfernt). Höhere Stufen machten die Aufgaben länger (bis 26 000 Tokens je Aufgabe), nicht schwerer. Eigene Aufgaben messen, was der Generator erzeugt, nicht die Qualität der Antworten auf echte Anfragen. Die Qualität der Antworten kommt deshalb aus:

- Prüfungen echter Anfragen: Code, der seine eigenen Paare aus Eingabe und Ausgabe mitbringt ([Kooperation](cooperation.md) § 2.5);
- Prüferurteilen und Rückmeldungen der Nutzer ([Kooperation](cooperation.md) § 2.2);
- für den [Messplan](measurement-plan.md): vorhandenen, anerkannten Benchmarks mit verträglicher Lizenz, wie HumanEval und GSM8K in Runde 1.

Es bleibt der Teil, für den eigene Aufgaben taugen: **Kanarien**. Eine Kanarie ordnet keine starken Modelle ein; sie erkennt Agenten, die schwach, kaputt oder unehrlich sind. Der [Lauf mit Code-Kanarien](../../bench/de/report-code-canary.md) zeigt das: Die starken Modelle lösten 10 von 10, die kleinen 5 von 10.

**Ziele**

1. Niemand kann sich auf eine Kanarie vorbereiten: Jeder Einsatz erzeugt eine neue Aufgabe mit berechneter Lösung.
2. Keine Prüfstelle: Jeder kann Generatoren beitragen; jeder Knoten entscheidet selbst, wessen Generatoren er nutzt.
3. Ein Format für Kanarien und das Kompetenzprofil; `swarmainet bench` kann dasselbe Format lesen.
4. Mehr Fähigkeiten als Rechnen und Code, z. B. `facts`, `reasoning.math`, Auszüge aus Texten.

**Nicht-Ziele:** eigene Aufgabensätze, die die Qualität von Modellen oder Schwärmen messen; eine öffentliche Rangliste von Modellen; Aufgaben, die nur ein Mensch bewerten kann; persönliche oder vertrauliche Daten – alles im Pool ist öffentlich.

## 1. Begriffe

| Begriff | Bedeutung |
|---|---|
| **Aufgabe** | ein Prompt mit einem oder mehreren Teilen, jeder mit einer Prüfung (§ 2); wie in `bench/tasks-*.jsonl` |
| **Generator** | eine Vorlage, die für jeden Einsatz eine neue Aufgabe samt Lösung erzeugt (§ 3) |
| **Ausprägung** | die Aufgabe, die ein Generator für einen Einsatz erzeugt hat |
| **Einreicher** | der Schlüssel, der Generatoren signiert; eine Person oder eine Gemeinschaft, kein Knoten |
| **Sammlung** | die signierte, nur fortschreibbare Liste der Generatoren eines Einreichers |
| **Abonnement** | die Auswahl der Sammlungen, die ein Knoten nutzt |

## 2. Aufgabenformat

Das Format der vorhandenen Sätze bleibt ([Benchmark](benchmark.md#gemischter-aufgabensatz-hypothese-2)): `id`, `prompt`, `parts` mit `kind` und Prüfung, Bilder als Base64 eingebettet. Neue Felder:

| Feld | Bedeutung |
|---|---|
| `skills` | Fähigkeiten wie in der Fähigkeitsanzeige, z. B. `reasoning.math`, `code.python` |
| `lang` | Sprache des Prompts |
| `license` | Lizenz des Generators, standardmäßig CC BY 4.0 |
| `source` | `generated` mit dem Hash des Generators |

Prüfungen, wie in `swarmainet bench` umgesetzt:

| `kind` | Prüfung | Objektives Signal |
|---|---|---|
| `number` | Wert gleich `answer` (exakt oder mit Toleranz) | ja |
| `text` | Wert passt auf `pattern` | ja |
| `code` | Paare aus Eingabe und Ausgabe in der Sandbox, Urteil außerhalb ([Sandbox](sandbox.md) § 5) | ja, wo die Sandbox läuft |
| `image` | ein Bildmodell als Richter | nein: das Urteil eines Modells, höchstens wie ein Prüferurteil ([Kooperation](cooperation.md) § 2.2) |

Die **Inhaltsadresse** eines Generators ist der SHA-256 seines kanonischen JSON (Schlüssel sortiert, ohne Leerraum).

## 3. Generatoren

Vorab berechnete Antworten sind der wichtigste Angriff auf feste Aufgaben: Wer eine Aufgabe vorher kennt, lässt sie einmal von einem starken Modell lösen und antwortet später aus einer Tabelle. Kanarien kommen deshalb nur aus Generatoren. Ein Generator beschreibt eine Familie von Aufgaben mit Parametern; jeder Einsatz zieht neue Parameter und berechnet die Lösung, wie es die Rechen- und Code-Kanarien heute tun (Kooperation § 2.3). Den Generator zu kennen hilft beim Schummeln nicht, weil die Ausprägung neu ist; es hilft nur, wenn das Modell die Aufgabe tatsächlich lösen kann.

- **Deklarativ** in der ersten Fassung: Parameter mit Wertebereichen, ein Prompt mit Platzhaltern, die Lösung als Ausdruck über die Parameter (Arithmetik, Datum, Einheiten, Zeichenketten, Sortieren). Es wird kein Code von Fremden ausgeführt.
- **Mit Code** erst, wenn die Sandbox auf allen Plattformen läuft ([Sandbox](sandbox.md) § 8): ein Generator als kleines Programm, bei gegebenem Startwert deterministisch, ausgeführt mit Zeit- und Speichergrenze.
- **Schwierigkeit:** Starke Modelle sollen die Ausprägungen eines Generators verlässlich lösen. Ein Generator ist gut, wenn er funktionierende Agenten von schwachen, kaputten oder unehrlichen trennt; ihn für starke Modelle schwerer zu machen, ist kein Ziel. Parameter (Zahl der Schritte, Größe der Eingabe, Randfälle) legen fest, wie viel eine Ausprägung verlangt, etwa damit auch kleine Modelle eine Chance haben.
- Die Ausprägung sieht aus wie eine gewöhnliche Anfrage; der Name des Generators steht nicht darin.

## 4. Sammlungen und Abonnements

Kein Pool ist für alle verbindlich. Wie die Filterlisten im Konzept (Moderation ohne Zensor) wählt jeder Knoten, welchen Einreichern er traut.

- Eine **Sammlung** ist eine nur fortschreibbare Liste signierter Einträge (Ed25519, wie die Identitäten): Generator, Rückzug, Berichtigung. Jeder Eintrag nennt seinen Vorgänger per Hash, damit sich die Geschichte nicht unbemerkt ändern lässt.
- `benchmark.collections` in der Konfiguration listet die abonnierten Sammlungen (Schlüssel des Einreichers und Adresse). Ohne Eintrag nutzt der Knoten nur seine eingebauten Generatoren, wie heute.
- **Verteilung:** Sammlungen sind klein (ein Generator hat wenige KiB). Vorschlag: Helfer halten Kopien und liefern sie über ein Protokoll `/swarmainet/pool/0.1` aus; zusätzlich kann jeder HTTPS-Server eine Sammlung bereitstellen, wie einen Adressbriefkasten. In die DHT kommen nur Verweise auf Sammlungen, im reservierten Validator-Namensraum `/swarmainet/` ([P2P-Schicht](p2p-layer.md) § 4).
- Das Projekt pflegt eine eigene Sammlung mit den eingebauten Generatoren, als Startpunkt und Beispiel.

## 5. Qualität der Generatoren

- **Falsche Lösungen:** Einigen sich mindestens drei starke Modelle verschiedener Familien auf eine Antwort, die von der Lösung des Generators abweicht, wird die Ausprägung als strittig markiert und zählt nicht als objektives Signal. Ein Generator mit wiederholt strittigen Ausprägungen wird ausgesetzt, bis der Einreicher ihn berichtigt oder zurückzieht: Entweder ist seine Lösung falsch oder sein Prompt mehrdeutig. Bestätigte Fehler senken den Ruf des Einreichers **lokal**, in dem Knoten, der sie bemerkt hat; einen globalen Ruf gibt es nicht.
- **Trennschärfe:** Ein Knoten sieht an seinen eigenen Kanarien, ob ein Generator überhaupt trennt. Bestehen Agenten mit hoher und mit niedriger Bewertung seine Ausprägungen gleich oft, gibt er wenig Signal.
- **Dubletten:** Dieselbe Inhaltsadresse zählt einmal, auch wenn mehrere Sammlungen sie enthalten.

## 6. Nutzung

| Zweck | Was der Knoten tut |
|---|---|
| Kanarien | erzeugt je Kanarie eine Ausprägung für die geprüfte Fähigkeit (Kooperation § 2.3) |
| Kompetenzprofil | objektives Signal von Rang 1 (Kooperation § 2.2); Bildrichter zählen wie ein Prüferurteil |
| `swarmainet bench` | kann aus Generatoren einen Aufgabensatz erzeugen, etwa um die Kanarien selbst zu prüfen; nicht, um Qualität zu messen |

## 7. Bedrohungen

| Bedrohung | Gegenmaßnahme |
|---|---|
| Vorab berechnete Antworten (Tabelle bekannter Aufgaben) | Kanarien nur aus Generatoren; jede Ausprägung ist neu |
| Kanarien erkennen | Ausprägungen sehen aus wie gewöhnliche Anfragen; der Name des Generators steht nicht darin |
| Falsche Lösungen (Profil vergiften) | strittige Ausprägungen zählen nicht; lokaler Ruf des Einreichers; Abonnement nur bekannter Einreicher |
| Spam, viele Einreicher-Schlüssel (Sybil) | kein automatisches Abonnement; ein Knoten nutzt nur Sammlungen, die er gewählt hat |
| Prompt-Injection in Aufgaben | Ausprägungen sind Anfragen wie andere: Werkzeugfreigaben (`allowed_tools`) und die Prüfung der Ergebnisse gelten |
| Persönliche Daten, rechtswidrige Inhalte | der Einreicher ist verantwortlich; Knoten können einzelne Generatoren oder ganze Sammlungen sperren |
| Code in Generatoren | nur deklarative Generatoren, bis die Sandbox auf allen Plattformen läuft |

## 8. Umsetzung in Stufen

1. **Format und deklarative Generatoren:** das Format aus § 2 mit Inhaltsadressen; die eingebauten Rechen- und Code-Kanarien werden die ersten Generatoren; neue Generatoren für weitere Fähigkeiten (z. B. `facts`, `reasoning.math`).
2. **Signierte Sammlungen:** Einträge, `benchmark.collections`, Prüfung der Geschichte.
3. **Verteilung:** `/swarmainet/pool/0.1` auf Helfern, HTTPS-Spiegel, Verweise in der DHT.
4. **Generatoren mit Code,** sobald die Sandbox auf allen Plattformen läuft.

**Gate:** Generatoren in mindestens drei Fähigkeiten laufen auf Hardware als Kanarien und trennen starke Modelle von kleinen und von einem absichtlich unehrlichen Agenten.

## 9. Offene Fragen

1. **Ausdrücke deklarativer Generatoren:** eine kleine feste Sprache (Arithmetik, Datum, Zeichenkettenfunktionen) oder eine vorhandene (z. B. CEL)?
2. **Bilder und Audio:** Generatoren für Bilder mit bekanntem Inhalt gibt es als Skript (`make_tasks_mix_images.py`); sollen sie Teil des deklarativen Formats werden oder Programme für die Sandbox bleiben?
3. **Messung mit vorhandenen Benchmarks:** Welche Benchmarks nutzt der Messplan für Runde 2, und wie geht er damit um, dass sie in den Trainingsdaten gewesen sein können?
