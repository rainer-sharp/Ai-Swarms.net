# Dokumentsuche über den Schwarm: Embeddings und Reranking (Phase 4)

[English](../retrieval.md) · **Deutsch**

Status: Embeddings (§ 1–7) **umgesetzt** am 15.12.2026, Abnahme erfüllt (§ 6); Diskussion: [Issue #7](https://github.com/rainer-sharp/Ai-Swarms.net/issues/7). Reranking (§ 8) **umgesetzt** am 15.12.2026, Abnahme erfüllt (§ 8.6); Diskussion: [Issue #8](https://github.com/rainer-sharp/Ai-Swarms.net/issues/8).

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

## 8. Reranking

Status: **umgesetzt** am 15.12.2026, Abnahme erfüllt (§ 8.6). Diskussion: [Issue #8](https://github.com/rainer-sharp/Ai-Swarms.net/issues/8).

Die Vektorsuche aus § 1–7 findet Textstücke, die der Frage *ähneln*, nicht unbedingt die, die sie *beantworten*. Ein Reranking-Modell (Cross-Encoder) liest die Frage und ein Textstück zusammen und gibt einen Relevanzwert. Anwendungen wie Open WebUI lassen die Vektorsuche etwa 10 bis 50 Kandidaten finden, lassen sie vom Reranker bewerten und geben nur die besten wenigen an das Sprachmodell. Reranking-Modelle sind so klein wie Embedding-Modelle (etwa Qwen3-Reranker-0.6B, bge-reranker-v2-m3).

Anders als Embeddings liegt Reranking auf dem Weg jeder Frage: Die Anwendung wartet darauf, bevor das Sprachmodell beginnt. Hier zählt deshalb die Latenz, nicht der Durchsatz.

### 8.1 Anfrageformat

Es gibt keinen OpenAI-Standard. Die gängigen Server und Open WebUI nutzen dasselbe Format, das auf Cohere und Jina zurückgeht:

| | llama.cpp (`--reranking`) | vLLM | Infinity | Open WebUI (externer Reranker) |
|---|---|---|---|---|
| Pfad | `/v1/rerank`, auch `/rerank` | `/v1/rerank`, `/rerank` | `/rerank` | einstellbar, Vorgabe `…/v1/rerank` |
| Anfrage | `model`, `query`, `documents[]`, `top_n` | dasselbe | dasselbe | schickt `model`, `query`, `documents`, `top_n` = Zahl der Dokumente |
| Antwort | `results[]` mit `index`, `relevance_score` | dasselbe | dasselbe | liest `results[].index` und `relevance_score` |

Text Embeddings Inference (TEI) nutzt `/rerank` mit `query` und `texts` und antwortet mit einer Liste aus `index` und `score`; Ollama hat keine Reranking-API. Beide werden im ersten Schritt nicht unterstützt.

Der Knoten bietet deshalb **`POST /v1/rerank`** in diesem Format an:

- **Anfrage:** `model` (Pflicht, siehe § 8.2), `query`, `documents` als Liste von Zeichenketten, optional `top_n` und `return_documents`. Dokumente als Objekte (`{"text": …}`) werden angenommen und auf ihren Text reduziert.
- **Antwort:** `results[]` mit `index` (Position in `documents`) und `relevance_score`, nach Wert sortiert, höchster zuerst, höchstens `top_n`; mit `return_documents` zusätzlich `document: {"text": …}`. Dazu `model`, `usage.prompt_tokens`, wenn der Server sie meldet, und `swarmainet` mit den beteiligten Agenten.
- Die Werte werden so weitergegeben, wie der Modellserver sie liefert. Ihre Skala hängt vom Modell ab; Anwendungen, die an einer Schwelle abschneiden (Open WebUI: *Relevanzschwelle*), müssen sie für das Modell einstellen.

### 8.2 Fähigkeit und Identität des Modells

1. Reranking-Modelle tragen die Fähigkeit `retrieval.rerank` und nur diese; wie bei `retrieval.embed` bekommt ein Agent damit keine Chat-Aufträge.
2. **Der Client nennt das Modell**, wie bei Embeddings. Gründe: Eine Schwelle in der Anwendung passt nur zu einem Modell, und die Werte der Teile einer geteilten Anfrage (§ 8.3) sind nur vergleichbar, wenn sie vom selben Modell kommen. `swarmainet` ergibt 400, ein unbekannter Name 404 mit den verfügbaren Namen.
3. **Fingerabdruck:** Beim Start lässt der anbietende Knoten eine feste Testfrage mit vier festen Testdokumenten bewerten und nennt die vier Werte (`AgentInfo.rerank`: `{"model", "probe"}`). **Dasselbe Modell** heißt: gleicher Name und kein Wert, der um mehr als 1 % der Spanne der vier Werte abweicht. Das hält auch die Reihenfolge aller Dokumente, deren Werte sich deutlich unterscheiden; zwei fast gleiche Werte (etwa beide nahe 0) dürfen auf anderer Hardware die Plätze tauschen. Die Schwellen sind durch Messung zu bestätigen (§ 8.6), wie in § 1 für Embeddings.
4. **Bezug** wie in § 1.5, in `<data_dir>/rerank-models.json`.

### 8.3 Verteilung und Ausweichen

- Eine Anfrage mit bis zu 64 Dokumenten geht ungeteilt an **einen** Anbieter: Open WebUI schickt meist weit weniger, und Teilen kostet mehr Zeit, als es spart. Größere Anfragen werden in Teile von höchstens 64 Dokumenten und 1 MiB Text geteilt; jeder Teil trägt die Frage mit. Das geht, weil ein Cross-Encoder jedes Paar für sich bewertet: Der Wert eines Dokuments hängt nicht von den anderen ab.
- Der Anbieter wird über dasselbe Buch gewählt wie bei Embeddings (§ 2): freie Plätze und Sekunden je Dokument über alle Anfragen; eigene Agenten zuerst. Fällt ein Anbieter aus, gilt er für diese Anfrage als ausgefallen, und sein Teil geht an einen anderen Anbieter desselben Modells. Eine zweite Kopie langsamer Teile gibt es nicht: Anfragen sind kurz, und eine zweite Kopie würde die Last jeder Frage verdoppeln.
- Der Knoten führt die Werte zusammen, sortiert sie und schneidet bei `top_n` ab. Anbieter geben immer alle Werte ihres Teils zurück; die Dokumente werden nicht zurückgeschickt.
- **Zu lang:** Frage und ein Dokument zusammen müssen in den Kontext des Modells passen, geschätzt mit vier Zeichen je Token. Deutlich längere werden mit 400 abgewiesen und nicht stillschweigend abgeschnitten, weil ein abgeschnittenes Dokument einen falschen Wert bekommt. Auch llama.cpp schneidet nicht ab: Jenseits seines Kontexts antwortet es selbst mit 400 (`exceed_context_size_error`).

Gemessen am 15.12.2026 mit Qwen3-Reranker-0.6B (Q8_0) in llama.cpp auf einem GPU-Server, direkt über das LAN aufgerufen:

| Frage | Ergebnis |
|---|---|
| Skala der Werte | 0 bis 1 (etwa 0,9998 für die Antwort, 0,00002 für einen fremden Text) |
| Dieselbe Anfrage zweimal | identische Werte |
| Wert unabhängig von den anderen Dokumenten | 20 Dokumente auf einmal, in zwei Hälften und in umgekehrter Reihenfolge: identische Werte, Teilen ist also sicher |
| Latenz, Dokumente zu 1.000 Zeichen | 5 Dokumente 0,09 s, 20 Dokumente 0,35 s (etwa 17 ms je Dokument), 60 Dokumente 0,80 s |
| Mehrere Anfragen gleichzeitig (`parallel = 1`) | der Server reiht sie ein: 4 Anfragen mit 20 Dokumenten sind nach 0,35 bis 1,35 s fertig; keine wird abgewiesen |
| Paar länger als der Kontext | 400 vom Server mit der Zahl der Token; nichts wird abgeschnitten. Ein Paar mit 20.000 Zeichen hatte 5.274 Token (3,8 Zeichen je Token) |
| `top_n`, Dokumente als Objekte | unterstützt; `return_documents` wird ignoriert, der Knoten ergänzt die Texte deshalb selbst |

### 8.4 Freigabe und Protokoll

- Höchstens `trusted`, wie in § 3: Die Dokumente sind Auszüge aus den Dateien des Nutzers, die Frage ist seine Frage. `reduced` zählt als `trusted`.
- Neue optionale Felder, wie in § 4:

| Feld | Inhalt |
|---|---|
| `AgentInfo.rerank` | `{"model": "…", "probe": [4 Werte]}`; nur Agenten mit `retrieval.rerank` |
| `ProposePayload.rerank` | `{"model": "…", "query": "…", "documents": ["…"]}` statt `messages` |
| `ResultBody.scores` | ein Wert je Dokument des Teils, in dessen Reihenfolge |

- Ein Anbieter prüft wie in § 4: Fähigkeit, Name wie angekündigt, höchstens 64 Dokumente und 1 MiB, Freigabeklasse nicht `public`, Auftraggeber vertraut. Kredit nach `prompt_tokens`, wenn der Server sie meldet, sonst aus der Länge geschätzt.

### 8.5 Gateway, Fernzugriff und Konfiguration

- `POST /v1/rerank` am Gateway und mit Client-Schlüssel an der Fernadresse; `/rerank` ohne `/v1` wird nicht angeboten, weil der Fernzugriff nur `/v1` erlaubt.
- Nicht in `GET /v1/models`; Status (`rerank_models`) und Weboberfläche zeigen Name und Anbieter, wie bei Embeddings.
- In der Knotenkonfiguration ist ein Reranking-Modell ein Modell eines Backends, dessen Server neben der OpenAI-API `<url>/rerank` anbietet (`url` endet auf `/v1`), mit `skills: [retrieval.rerank]` und seinem `context`. llama.cpp braucht `--reranking` (in einem Router-Preset `reranking = true`, und kein spekulatives Dekodieren: `spec-type = none`, wenn der gemeinsame Abschnitt eines setzt) und ein als Reranker umgewandeltes Modell, etwa `ggml-org/Qwen3-Reranker-0.6B-Q8_0-GGUF`. Scheitert die Probe beim Start, wird der Agent nicht angeboten, und der Knoten versucht es jede Minute neu, wie bei Embeddings.
- In Open WebUI: *Admin-Einstellungen → Dokumente*, Reranking-Engine *External*, URL `http://127.0.0.1:7711/v1/rerank` (oder die Fernadresse), ein beliebiger Schlüssel oder der Client-Schlüssel, als Modell der Name aus der Weboberfläche.

### 8.6 Abnahme

**Erfüllt am 15.12.2026**, bis auf den Fingerabdruck auf einer CPU. Aufbau: zwei Anbieterknoten auf einer VM, beide mit Qwen3-Reranker-0.6B (Q8_0) in llama.cpp auf einem GPU-Server; der anfragende Knoten und Open WebUI 0.14 auf einem dritten Rechner; alle in einem privaten Netz, über das LAN verbunden.

| Anforderung | Ergebnis |
|---|---|
| Tests: Reihenfolge und `top_n` über Teile, Ausweichen nur auf dasselbe Modell, anderer Fingerabdruck nie genutzt, `public` abgewiesen, keine Reranking-Aufträge an ältere Peers, Fernzugriff nur mit Schlüssel | `internal/orchestrator/rerank_test.go`, `internal/node/rerank_test.go`, `internal/gateway/rerank_test.go`, `internal/protocol/rerank_test.go`, `internal/remote` |
| Werte wie bei einem direkten Aufruf | 8 Fragen mit je 20 Dokumenten: gleiche Reihenfolge bei 8 von 8, identische Werte; 150 Dokumente in 3 Teilen: gleiche Reihenfolge wie direkt |
| Fingerabdruck | beide Anbieter lieferten identische Testwerte. **Offen:** dasselbe Modell auf einer CPU; der zweite Server dafür ließ sich im Test nicht starten. Ein anderes Modell unter gleichem Namen: abgewiesen mit einem Fehler, der den Fingerabdruck nennt (Tests) |
| Open WebUI mit Reranking über einen Knoten | zwei frische Instanzen mit hybrider Suche, eine mit dem Reranker über den Knoten, eine direkt: für 8 von 8 Fragen dieselben 5 Treffer in derselben Reihenfolge mit denselben Werten; die Antwort mit Quellen von Qwen3.8 Flash war in beiden richtig |
| Ausweichen | der erste Anbieter während 40 s mit Anfragen gestoppt: 122 Anfragen, keine gescheitert; die eine, die auf den gestoppten Anbieter traf, dauerte 0,62 s |
| Latenz | 20 Dokumente zu 1.000 Zeichen: 0,356 s statt 0,351 s direkt, +5 ms im Median aus 25; 5 Dokumente +6 ms; eine Suche in Open WebUI 0,44 s über den Knoten, 0,45 s direkt |
| Fehler | `swarmainet` 400, unbekannter Name 404 mit den verfügbaren Namen, leere Liste 400, ein Dokument länger als der Kontext 400, bevor etwas gesendet wird |

**Was die Messungen geändert haben:** Wurde der Anbieter gestoppt, dauerte jede Anfrage zunächst 30 s: Ein Teil an einen nicht mehr erreichbaren Anbieter wartete wie beim Chat mit wachsenden Pausen auf dessen Rückkehr, bis das Verzeichnis ihn strich. Teile von Embeddings und Reranking kehren jetzt sofort zurück und gehen an einen anderen Anbieter desselben Modells. Das gilt auch für Embeddings (§ 2).

### 8.7 Offene Fragen

1. Soll `swarmainet` als Modell den Schwarm einen Reranker wählen lassen? Für eine einzelne Anfrage wäre das harmlos, weil kein Index davon abhängt; aber die Schwelle in der Anwendung passte nicht mehr. Vorerst nein.
2. Soll der Schwarm Reranking selbst nutzen, etwa wenn er für ein Werkzeug Dokumente durchsucht? Erst, wenn es ein solches Werkzeug gibt.
3. Das Format von TEI (`texts`, `score`) als Backend unterstützen? Nur, wenn jemand es braucht.
