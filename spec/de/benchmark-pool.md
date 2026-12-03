# Benchmark-Pool (Phase 4)

[English](../benchmark-pool.md) · **Deutsch**

Stand: **Entwurf**, nichts umgesetzt. Macht die „Benchmarks ohne Prüfstelle“ des [Konzepts](../../docs/de/concept.md) konkret und ersetzt die lokalen Aufgabensätze aus Phase 3 ([Kooperation](cooperation.md) § 2.3).

Heute fehlt zweierlei. Die **Messung** der Hypothesen 1 und 2 ([Messplan](measurement-plan.md)) braucht mehrere hundert Aufgaben, an denen das beste Einzelmodell oft scheitert; die Sätze in [`bench/`](../../bench/de/README.md) haben 30 bis 80, und Runde 1 lief in einen Deckeneffekt. Das **Kompetenzprofil** braucht objektive Signale über das Rechnen hinaus; Kanarienaufgaben prüfen heute nur Rechnungen, mit einem Satz, den jeder Knoten selbst schreibt. Ein gemeinsamer Pool soll beides bedienen.

**Ziele**

1. Ein gemeinsamer, wachsender Bestand an Aufgaben, deren Lösungen automatisch geprüft werden, mehrere hundert je Kategorie.
2. Schwere Aufgaben: Der Pool misst, wie oft starke Modelle scheitern, und nimmt Aufgaben aus dem Verkehr, die alle lösen.
3. Niemand kann sich auf eine Aufgabe vorbereiten: Feste Aufgaben bleiben bis zum Einsatz geheim, Kanarien werden für jeden Einsatz neu erzeugt.
4. Keine Prüfstelle: Jeder kann beitragen; jeder Knoten entscheidet selbst, wessen Aufgaben er nutzt.
5. Ein Format für `swarmainet bench`, Kanarien und das Kompetenzprofil.

**Nicht-Ziele:** eine öffentliche Rangliste von Modellen; Aufgaben, die nur ein Mensch bewerten kann (offene Planung bleibt im Messplan); persönliche oder vertrauliche Daten – alles im Pool ist öffentlich.

## 1. Begriffe

| Begriff | Bedeutung |
|---|---|
| **Aufgabe** | ein Prompt mit einem oder mehreren Teilen, jeder mit einer Prüfung (§ 2); wie heute in `bench/tasks-*.jsonl` |
| **Generator** | eine Vorlage, die für jeden Einsatz eine neue Aufgabe samt Lösung erzeugt (§ 3) |
| **Einreicher** | der Schlüssel, der Aufgaben und Generatoren signiert; eine Person oder eine Gemeinschaft, kein Knoten |
| **Festlegung** | der veröffentlichte Hash einer festen Aufgabe und ihrer Prüfung, bevor die Aufgabe selbst bekannt ist |
| **Aufdeckung** | Veröffentlichung von Aufgabe und Prüfung nach dem Einsatz |
| **Sammlung** | die signierte, nur fortschreibbare Liste der Festlegungen, Aufdeckungen und Generatoren eines Einreichers |
| **Abonnement** | die Auswahl der Sammlungen, die ein Knoten nutzt |

## 2. Aufgabenformat

Das Format der vorhandenen Sätze bleibt ([Benchmark](benchmark.md#gemischter-aufgabensatz-hypothese-2)): `id`, `prompt`, `parts` mit `kind` und Prüfung, Bilder als Base64 eingebettet. Neue Felder:

| Feld | Bedeutung |
|---|---|
| `category` | `code`, `math`, `facts`, `multimodal`, `mixed` (Messplan) |
| `skills` | Fähigkeiten wie in der Fähigkeitsanzeige, z. B. `reasoning.math`, `code.python` |
| `lang` | Sprache des Prompts |
| `license` | Lizenz der Aufgabe, standardmäßig CC BY 4.0; Aufgaben aus anderen Benchmarks nur mit verträglicher Lizenz (wie `bench/LICENSE-gsm8k`) |
| `source` | `own`, `generated` (mit dem Hash des Generators) oder der Name eines Datensatzes |

Prüfungen, wie in `swarmainet bench` umgesetzt:

| `kind` | Prüfung | Objektives Signal |
|---|---|---|
| `number` | Wert gleich `answer` (Toleranz) | ja |
| `text` | Wert passt auf `pattern` | ja |
| `code` | verborgene Tests in der Sandbox | ja, erst wenn die Sandbox aus Phase 4 existiert |
| `image` | ein Bildmodell als Richter | nein: das Urteil eines Modells, höchstens wie ein Prüferurteil ([Kooperation](cooperation.md) § 2.2) |

Die **Inhaltsadresse** einer Aufgabe ist der SHA-256 ihres kanonischen JSON (Schlüssel sortiert, ohne Leerraum). Die Prüfung ist ein eigenes Objekt mit eigenem Hash, damit die Aufgabe genutzt werden kann, bevor ihre Lösung aufgedeckt ist.

## 3. Zwei Arten von Aufgaben

Vorab berechnete Antworten sind der wichtigste Angriff: Wer eine Aufgabe vorher kennt, lässt sie einmal von einem starken Modell lösen und antwortet später aus einer Tabelle. Der Pool unterscheidet deshalb, wie eine Aufgabe genutzt wird.

### 3.1 Feste Aufgaben (Messung)

Für Messläufe mit eigenen und vertrauten Modellen, bei denen es darum geht, ob ein Modell die Aufgabe im Training gesehen hat und ob der Satz nach dem Lauf angepasst wurde.

1. **Festlegen:** Der Einreicher veröffentlicht den Hash der Aufgabe und den Hash ihrer Prüfung (mit zufälligem Salz), mit Kategorie und Fähigkeiten, aber ohne den Text.
2. **Einsetzen:** Wer misst, bekommt die Aufgaben direkt vom Einreicher oder aus der Sammlung, sobald sie für Läufe freigegeben sind, und legt den Satz vor dem Lauf per Hash im Plan fest (Messplan, „Aufgabensätze“).
3. **Aufdecken:** Nach dem Lauf werden Aufgabe, Prüfung und Salz öffentlich. Jeder kann sie gegen die Festlegung prüfen.
4. **Ausgemustert:** Eine aufgedeckte Aufgabe wird für neue Messungen nicht mehr genutzt, weil sie ab jetzt in Trainingsdaten geraten kann. Sie bleibt im Archiv, damit veröffentlichte Ergebnisse nachvollziehbar bleiben.

Feste Aufgaben sind keine Kanarien im offenen Netz: Während des Einsatzes sieht jeder Beteiligte den Text.

### 3.2 Generatoren (Kanarien)

Für objektive Signale über fremde Agenten. Ein Generator beschreibt eine Familie von Aufgaben mit Parametern; jeder Einsatz zieht neue Parameter und berechnet die Lösung, wie es die Rechen-Kanarien heute tun (Kooperation § 2.3). Den Generator zu kennen hilft beim Schummeln nicht, weil die Ausprägung neu ist; es hilft nur, wenn das Modell die Aufgabe tatsächlich lösen kann.

- **Deklarativ** in der ersten Fassung: Parameter mit Wertebereichen, ein Prompt mit Platzhaltern, die Lösung als Ausdruck über die Parameter (Arithmetik, Datum, Einheiten, Zeichenketten, Sortieren). Es wird kein Code von Fremden ausgeführt.
- **Mit Code** erst, wenn die Sandbox aus Phase 4 existiert: ein Generator als kleines Programm, bei gegebenem Startwert deterministisch, ausgeführt mit Zeit- und Speichergrenze.
- **Schwierigkeit** als Parameter (Zahl der Schritte, Größe der Eingabe, Randfälle), damit ein Generator Aufgaben erzeugen kann, an denen starke Modelle scheitern – und die Lösung trotzdem exakt berechnet wird, ohne Modell.
- Die Ausprägung sieht aus wie eine gewöhnliche Anfrage; der Name des Generators steht nicht darin.

## 4. Sammlungen und Abonnements

Kein Pool ist für alle verbindlich. Wie die Filterlisten im Konzept (Moderation ohne Zensor) wählt jeder Knoten, welchen Einreichern er traut.

- Eine **Sammlung** ist eine nur fortschreibbare Liste signierter Einträge (Ed25519, wie die Identitäten): Festlegung, Aufdeckung, Generator, Ausmusterung, Berichtigung. Jeder Eintrag nennt seinen Vorgänger per Hash, damit sich die Geschichte nicht unbemerkt ändern lässt.
- `benchmark.collections` in der Konfiguration listet die abonnierten Sammlungen (Schlüssel des Einreichers und Adresse). Ohne Eintrag nutzt der Knoten nur seinen lokalen Satz, wie heute.
- **Verteilung:** Sammlungen sind klein (Aufgaben ohne Bilder haben wenige KiB). Vorschlag: Helfer halten Kopien und liefern sie über ein Protokoll `/swarmainet/pool/0.1` aus; zusätzlich kann jeder HTTPS-Server eine Sammlung bereitstellen, wie einen Adressbriefkasten. In die DHT kommen nur Verweise auf Sammlungen, im reservierten Validator-Namensraum `/swarmainet/` ([P2P-Schicht](p2p-layer.md) § 4).
- Das Projekt pflegt eine eigene Sammlung mit den vorhandenen Sätzen (Runde 1, gemischte Aufgaben), als Startpunkt und Beispiel.

## 5. Qualität und Schwierigkeit

- **Schwierigkeit** einer Aufgabe: Anteil gescheiterter Versuche starker Modelle, je Modellfamilie, aus den Ergebnissen, die Knoten freiwillig zurückmelden (§ 6), oder aus eigenen Läufen. Ziel für Messungen: Das beste Einzelmodell löst 30 bis 70 % (Benchmark, Runde 2).
- **Decke:** Aufgaben, die jede starke Familie löst, werden für Messungen ausgemustert; Generatoren bekommen schwerere Parameter.
- **Falsche Referenzlösungen:** Einigen sich mindestens drei starke Modelle verschiedener Familien auf eine Antwort, die von der Referenz abweicht, wird die Aufgabe als strittig markiert und zählt nicht mehr als objektives Signal, bis der Einreicher sie berichtigt oder zurückzieht. Bestätigte Fehler senken den Ruf des Einreichers **lokal**, in dem Knoten, der sie bemerkt hat; einen globalen Ruf gibt es nicht.
- **Dubletten:** Dieselbe Inhaltsadresse zählt einmal, auch wenn mehrere Sammlungen sie enthalten.

## 6. Nutzung

| Zweck | Art | Was der Knoten tut |
|---|---|---|
| Messung (`swarmainet bench`) | feste Aufgaben | zieht eine Stichprobe nach Kategorie und Schwierigkeit aus den abonnierten Sammlungen, legt sie per Hash im Plan fest, deckt die Aufgaben des Laufs danach auf, wenn er der Einreicher ist |
| Kanarien | Generatoren | erzeugt je Kanarie eine Ausprägung für die geprüfte Fähigkeit (Kooperation § 2.3); damit auch `facts` und, mit der Sandbox, `code` |
| Kompetenzprofil | beide | objektives Signal von Rang 1 (Kooperation § 2.2); Bildrichter zählen wie ein Prüferurteil |
| Rückmeldung an den Pool | – | optional und standardmäßig aus: anonymisierte Erfolgsquoten je Aufgabe und Modellfamilie, damit die Schwierigkeit messbar wird |

## 7. Bedrohungen

| Bedrohung | Gegenmaßnahme |
|---|---|
| Vorab berechnete Antworten (Tabelle bekannter Aufgaben) | Kanarien nur aus Generatoren; feste Aufgaben nur für Messungen mit eigenen und vertrauten Modellen |
| Auswendiglernen durch Training | Festlegen und Aufdecken; aufgedeckte Aufgaben werden für Messungen ausgemustert |
| Satz nach dem Lauf anpassen | Satz vor dem Lauf per Hash festgelegt |
| Falsche Referenzlösungen (Profil vergiften) | strittige Aufgaben zählen nicht; lokaler Ruf des Einreichers; Abonnement nur bekannter Einreicher |
| Spam, viele Einreicher-Schlüssel (Sybil) | kein automatisches Abonnement; ein Knoten nutzt nur Sammlungen, die er gewählt hat |
| Prompt-Injection in Aufgaben | Aufgaben sind öffentliche Anfragen wie andere: Werkzeugfreigaben (`allowed_tools`) und die Prüfung der Ergebnisse gelten |
| Persönliche Daten, rechtswidrige Inhalte | der Einreicher ist verantwortlich; Knoten können einzelne Aufgaben oder ganze Sammlungen sperren |
| Lizenzverstöße (kopierte Benchmarks) | Feld `license`; die Sammlung des Projekts nimmt nur Aufgaben mit verträglicher Lizenz |
| Rückmeldung verrät die Nutzung | Rückmeldung standardmäßig aus, ohne Peer-IDs, nur je Modellfamilie zusammengefasst |

## 8. Umsetzung in Stufen

1. **Lokaler Pool:** das Format aus § 2 mit Inhaltsadressen; `swarmainet bench` liest Aufgaben aus einer lokalen Sammlung; die vorhandenen Sätze in `bench/` werden in die Sammlung des Projekts überführt.
2. **Generatoren (deklarativ):** Kanarien aus Generatoren für `reasoning.math` und `facts`; Schwierigkeit als Parameter; die heutigen Rechen-Kanarien werden der erste Generator.
3. **Signierte Sammlungen:** Einträge, Festlegen und Aufdecken für feste Aufgaben, `benchmark.collections`, Prüfung der Geschichte.
4. **Verteilung:** `/swarmainet/pool/0.1` auf Helfern, HTTPS-Spiegel, Verweise in der DHT.
5. **Code:** Code-Prüfungen und Generatoren mit Code, sobald die Sandbox existiert.

**Gate:** mindestens 300 Aufgaben in mindestens drei Kategorien, auf denen das beste Einzelmodell des Testaufbaus 30 bis 70 % erreicht; Runde 2 von Hypothese 1 darauf gelaufen.

## 9. Offene Fragen

1. **Woher kommen schwere Aufgaben?** Vorschlag: vor allem Generatoren mit per Code berechneten Lösungen, nach Schwierigkeit gefiltert gegen das stärkste verfügbare Modell; dazu eigene Aufgaben und lizenzierte Datensätze. Von einem Modell geschriebene Aufgaben nur nach Prüfung durch Modelle dreier Familien.
2. **Ausdrücke deklarativer Generatoren:** eine kleine feste Sprache (Arithmetik, Datum, Zeichenkettenfunktionen) oder eine vorhandene (z. B. CEL)?
3. **Epochen:** Sollen feste Aufgaben nur in Zeitfenstern für Messungen freigegeben werden, damit mehrere Gruppen auf demselben unaufgedeckten Satz messen?
4. **Rückmeldung:** Reicht eine anonymisierte Rückmeldung je Modellfamilie, um die Schwierigkeit zu messen, ohne den Pool zum Überwachungsinstrument zu machen?
5. **Bilder und Audio:** Generatoren für Bilder mit bekanntem Inhalt gibt es als Skript (`make_tasks_mix_images.py`); sollen sie Teil des deklarativen Formats werden oder Programme für die Sandbox bleiben?
