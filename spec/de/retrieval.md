# Embeddings über den Schwarm (Phase 4)

[English](../retrieval.md) · **Deutsch**

Status: **Entwurf** vom 15.12.2026, nicht umgesetzt. Diskussion: [Issue #7](https://github.com/rainer-sharp/Ai-Swarms.net/issues/7). Reranking (Issue #8) soll in diesem Dokument folgen.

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

Gemessen am 15.12.2026: `nomic-embed-text` in Ollama lieferte für denselben Text bei zwei Aufrufen identische Vektoren (768 Werte).

## 2. Anfrage und Antwort

- **Eingabe:** `input` als Zeichenkette oder Liste von Zeichenketten, `model` wie oben, optional `encoding_format` (`float` oder `base64`) und `dimensions` (nur weitergereicht, wenn der Server es kann). Token-Listen als Eingabe werden mit 400 abgelehnt.
- **`model`:** der Name eines Embedding-Modells. `swarmainet` und Musternamen werden mit 400 abgelehnt, denn sonst wählte der Schwarm das Modell und könnte es später wechseln. Ein unbekannter Name ergibt 404 mit der Liste der verfügbaren Namen.
- **Antwort:** wie bei OpenAI: `data[]` mit `index` und `embedding` in der Reihenfolge der Eingabe, `model`, `usage.prompt_tokens`. Dazu `swarmainet` mit den beteiligten Agenten, wie bei der Transkription.
- **Stapel:** Das Gateway teilt große Anfragen in Teilaufträge mit höchstens 256 Texten und 1 MiB Text und schickt sie parallel an alle Anbieter desselben Modells. Scheitert ein Teilauftrag nach allen Ausweichversuchen, scheitert die ganze Anfrage, denn ein Index mit Lücken ist schlechter als ein klarer Fehler.
- **Zu lang:** Ein Text, der länger ist als der Kontext des Modells, wird mit 400 abgelehnt. Dokumente zu zerlegen ist Aufgabe der Anwendung.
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

1. Tests: Reihenfolge der Vektoren über Teilaufträge hinweg, Ausweichen nur auf dasselbe Modell, ein Agent mit gleichem Namen und anderem Fingerabdruck wird nie verwendet, `public` abgelehnt, ältere Peers ohne `embed` bekommen keine Embedding-Aufträge, Fernzugriff nur mit Schlüssel.
2. Auf Hardware: Die Vektoren über den Schwarm stimmen mit denen eines direkten Aufrufs überein (Kosinus-Ähnlichkeit mindestens 0,9999).
3. Open WebUI mit einer Dokumentsammlung über einen Knoten: Hochladen, Suche und Antwort funktionieren; die Treffer sind dieselben wie bei direkter Anbindung an das Modell.
4. Ausweichen: Bei zwei Anbietern desselben Modells läuft eine Anfrage weiter, wenn einer während eines Stapels ausfällt; mit einem Anbieter eines anderen Modells scheitert sie stattdessen mit einer klaren Meldung.
5. Ein Stapel von 1.000 Textstücken dauert höchstens 20 % länger als direkt am Server des Modells, mit einem Anbieter im lokalen Netz.

## 7. Offene Fragen

1. Soll der Knoten die Vektoren für ein neues Modell selbst neu berechnen können? Vorerst nein: Der Index liegt in der Anwendung.
2. Große `dims` (etwa 4.096) und viele Texte machen Ergebnisse groß; sind 256 Texte je Teilauftrag dann zu viele? Der Anbieter kann weiter teilen, wenn die Nachrichtengrenze von 4 MiB überschritten würde.
