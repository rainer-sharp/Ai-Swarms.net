# Embeddings über den Schwarm (Phase 4)

[English](../retrieval.md) · **Deutsch**

Status: **umgesetzt** am 15.12.2026, Abnahme erfüllt (§ 6). Diskussion: [Issue #7](https://github.com/rainer-sharp/Ai-Swarms.net/issues/7). Reranking (Issue #8) soll in diesem Dokument folgen.

Ein Embedding-Modell macht aus einem Text einen Vektor, sodass ähnliche Texte ähnliche Vektoren bekommen. Anwendungen wie Open WebUI nutzen das für die Dokumentsuche (RAG): Sie zerlegen Dokumente in Stücke, speichern deren Vektoren und suchen zu einer Frage die Stücke mit den nächstgelegenen Vektoren. Embedding-Modelle sind klein und laufen auch auf schwacher Hardware. Ein Modell auf einem Knoten soll alle Knoten eines Netzes bedienen.

**Ziele**

1. `POST /v1/embeddings` im OpenAI-Format, damit Anwendungen nur eine URL und einen Modellnamen brauchen.
2. **Immer dasselbe Modell.** Vektoren verschiedener Modelle sind nicht vergleichbar. Ein Index, der mit einem Modell gebaut wurde, wird unbrauchbar, wenn auch nur eine Anfrage ein anderes beantwortet. Ein Wechsel zu einem anderen Modell DARF nie stillschweigend geschehen, auch nicht bei einem Ausfall.
3. Dokumente bleiben im vertrauten Kreis.

## 1. Fähigkeit und Identität des Modells

1. Embedding-Modelle tragen die Fähigkeit `retrieval.embed` und nur diese. Wie `image.generate` ist es eine Fähigkeit, die ein Modell haben muss: Ein solcher Agent bekommt keine Chat-Aufträge, und nur er bekommt Embedding-Aufträge.
2. **Name:** der Modellname, wie ihn sein Server meldet (`nomic-embed-text:latest`), ohne den Namen des Backends. Anwendungen wählen das Modell über diesen Namen.
3. **Fingerabdruck:** Beim Start berechnet der anbietende Knoten den Vektor eines festen Testtextes und nennt in seiner Fähigkeitsanzeige dessen Länge und die ersten 32 Werte, auf vier Nachkommastellen gerundet (`AgentInfo.embed`: `{"model", "dims", "probe"}`).
4. **Dasselbe Modell** heißt: gleicher Name, gleiche Länge und eine Kosinus-Ähnlichkeit der beiden Testvektoren von mindestens 0,999. Dasselbe Modell auf einem anderen Server oder Rechner besteht diese Prüfung, eine andere Quantisierung oder Version meist nicht.
5. **Bezug:** Der Knoten merkt sich je Name den Fingerabdruck, den er zuerst gesehen hat (`<data_dir>/embed-models.json`). Ein Agent mit gleichem Namen und anderem Fingerabdruck wird für diesen Namen nie verwendet; der Knoten protokolliert das einmal. Wer die Datei löscht, nimmt einen neuen Bezug an, etwa nach einem bewussten Update des Modells; danach muss der Index in der Anwendung neu gebaut werden.

Gemessen am 15.12.2026 mit `nomic-embed-text` in Ollama: Zwei Aufrufe lieferten identische Vektoren (768 Werte). Dasselbe Modell auf einer GPU und, auf einem anderen Rechner, auf einer CPU ergab Testvektoren mit einer Kosinus-Ähnlichkeit von 0,999998 (größte Abweichung eines Wertes 0,0003); der Testvektor eines anderen Textes wich mit 0,51 ab.

## 2. Anfrage und Antwort

- **Eingabe:** `input` als Zeichenkette oder Liste von Zeichenketten, `model` wie oben, optional `encoding_format` (`float` oder `base64`) und `dimensions` (nur weitergereicht, wenn der Server es kann). Token-Listen als Eingabe werden mit 400 abgelehnt.
- **`model`:** der Name eines Embedding-Modells. `swarmainet` und Musternamen werden mit 400 abgelehnt, denn sonst wählte der Schwarm das Modell und könnte es später wechseln. Ein unbekannter Name ergibt 404 mit der Liste der verfügbaren Namen.
- **Antwort:** wie bei OpenAI: `data[]` mit `index` und `embedding` in der Reihenfolge der Eingabe, `model`, `usage.prompt_tokens`. Dazu `swarmainet` mit den beteiligten Agenten, wie bei der Transkription.
- **Stapel:** Der Knoten teilt große Anfragen in Teilaufträge mit höchstens 256 Texten, 1 MiB Text und so vielen Vektoren, wie in eine Nachricht passen. Jeden Teil schickt er an den Anbieter desselben Modells, der ihn voraussichtlich am frühesten fertig hat: Er führt über alle Anfragen hinweg Buch, wie viele Teile bei jedem Anbieter laufen und wie viele Sekunden er je Text braucht, und schickt einem Anbieter höchstens so viele Teile gleichzeitig, wie er freie Plätze hat (eigene Modelle: zwei). Teile, die ein Anbieter als ausgelastet abweist, warteten mit wachsenden Pausen; ein belegter schneller Anbieter geht einem freien langsamen vor, wenn er trotzdem früher fertig ist. Fällt ein Anbieter aus, gilt er für diese Anfrage als ausgefallen, und sein Teil geht an einen anderen. Ist nichts mehr zu starten und dauert ein Teil mehr als doppelt so lange wie die fertigen im Median, rechnet ihn ein anderer freier Anbieter ein zweites Mal; das erste Ergebnis gilt, die andere Kopie wird abgebrochen. Bleibt kein Anbieter übrig, scheitert die ganze Anfrage, denn ein Index mit Lücken ist schlechter als ein klarer Fehler.
- **Zu lang:** Ein Text mit deutlich mehr Tokens als der Kontext des Modells (geschätzt mit vier Zeichen je Token) wird mit 400 abgelehnt; was nur knapp zu lang ist, lehnt der Modellserver ab. Dokumente zu zerlegen ist Aufgabe der Anwendung.
- `GET /v1/models` nennt keine Embedding-Modelle, weil Chat-Clients sie sonst als Chat-Modelle anbieten. Die Namen stehen in `GET /api/status` und in der Weboberfläche.

## 3. Datenschutz

- Höchstens `trusted`, wie bei der Transkription: Dokumente sind oft persönlich oder vertraulich. Bei `public` wird die Anfrage mit 400 abgelehnt; `reduced` gilt wie `trusted`, weil ein pseudonymisierter Text einen anderen Vektor ergibt und damit eine falsche Suche.
- Embedding-Aufträge gehen nur an eigene und vertraute Agenten. Im offenen Netz gibt es keine Suche nach Anbietern.

## 4. Protokoll

Neue optionale Felder, kompatibel wie in [Protokoll](protocol-v0.1.md) § 4.2:

| Feld | Inhalt |
|---|---|
| `AgentInfo.embed` | `{"model": "…", "dims": 768, "probe": [32 Werte]}`; nur Agenten mit `retrieval.embed` |
| `ProposePayload.embed` | `{"model": "…", "inputs": ["…"], "dimensions": 0}` statt `messages` |
| `ResultBody.vectors` | je Eingabe ein Vektor als Base64 von 32-Bit-Gleitkommazahlen (Little Endian); im JSON so lang wie der Text |

Ein Koordinator MUSS Embedding-Aufträge nur an Agenten schicken, die `embed` nennen. Ältere Knoten kennen das Feld nicht und hielten den Auftrag für einen leeren Chat.

Ein Anbieter prüft: Fähigkeit `retrieval.embed`, Name wie angezeigt, höchstens 256 Texte und 1 MiB, Freigabeklasse nicht `public`, Auftraggeber vertraut. Die Vektoren zählen in Quittungen und Kredit nach `prompt_tokens`, wie andere Arbeit.

## 5. Gateway und Fernzugriff

- `POST /v1/embeddings` am Gateway und mit Client-Schlüssel an der Fernadresse ([Fernzugriff](remote-access.md) § 6).
- Status und Weboberfläche zeigen die Embedding-Modelle mit Name, Länge und Anbietern.

## 6. Abnahme

**Erfüllt am 15.12.2026.** Aufbau: ein anbietender Knoten auf einer VM mit `nomic-embed-text` in Ollama auf einem GPU-Server, ein zweiter auf derselben VM mit demselben Modell in Ollama auf deren CPU, der anfragende Knoten auf einem dritten Rechner; alle drei in einem privaten Netz, verbunden über das LAN.

| Vorgabe | Ergebnis |
|---|---|
| Tests: Reihenfolge über Teilaufträge, Ausweichen nur auf dasselbe Modell, anderer Fingerabdruck nie verwendet, `public` abgelehnt, keine Embedding-Aufträge an ältere Peers, Fernzugriff nur mit Schlüssel | `internal/orchestrator/embed_test.go`, `internal/node/embed_test.go`, `internal/gateway/embed_test.go`, `internal/remote` |
| Vektoren wie beim direkten Aufruf (Kosinus ≥ 0,9999) | 833 Textstücke: Minimum 1,0 mit einem Anbieter; 0,99999 mit beiden, weil einige Teile von der CPU kamen |
| Open WebUI 0.14 mit einem Dokument über einen Knoten: dieselben Treffer wie direkt | zwei frische Instanzen, eine über den Schwarm, eine direkt an Ollama: bei 8 von 8 Fragen dieselben 5 Treffer in derselben Reihenfolge; die Antwort mit Quellen von Qwen3.8 Flash stimmte bei beiden |
| Ausweichen bei zwei Anbietern desselben Modells | GPU-Anbieter während eines Stapels von 2.400 Texten beendet: alle 2.400 Vektoren, der CPU-Anbieter übernahm seine Teile |
| Anderes Modell ergibt eine klare Meldung | unbekannter Name: 404 mit den verfügbaren Namen; gleicher Name mit anderem Fingerabdruck: Fehler mit Hinweis auf den Fingerabdruck (Tests) |
| 1.000 Textstücke höchstens 20 % langsamer als direkt, ein Anbieter | 833 Stücke (die Dokumentation des Projekts, je etwa 600 Zeichen): 5,0 bis 5,1 s statt 4,7 bis 4,8 s direkt, +5 bis +9 %; mit dem langsamen CPU-Anbieter dazu ebenso |

**Was die Messungen geändert haben:** Der Entwurf schickte alle Teile parallel an alle Anbieter. Mit einem Anbieter mit einem Platz wurden drei von vier Teilen als ausgelastet abgewiesen und warteten: 10 bis 11 s statt 5 s. Die Verteilung nach freien Plätzen brachte 5,1 s. Mit dem langsamen CPU-Anbieter dazu wartete der Stapel auf den Teil, der dort lief: 20 bis 25 s; seit der zweiten Kopie 5,1 s. Open WebUI schickt jedes Textstück als eigene Anfrage und viele gleichzeitig; mit einer Verteilung je Anfrage dauerte das Hochladen des Dokuments 32 s statt 4 s direkt, mit dem Buch über alle Anfragen 2,0 s wie direkt.

## 7. Offene Fragen

1. Soll der Knoten die Vektoren für ein neues Modell selbst neu berechnen können? Vorerst nein: Der Index liegt in der Anwendung.
2. Große `dims` (etwa 4.096) und viele Texte machen Ergebnisse groß; sind 256 Texte je Teilauftrag dann zu viele? Der Anbieter kann weiter teilen, wenn die Nachrichtengrenze von 4 MiB überschritten würde.
