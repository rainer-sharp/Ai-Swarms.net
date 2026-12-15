# Texterkennung (OCR) über den Schwarm (Phase 4)

[English](../ocr.md) · **Deutsch**

Status: **umgesetzt** am 15.12.2026, Abnahme erfüllt bis auf das Tempo mit zwei Anbietern auf einer GPU (§ 8); Messungen in § 7; Diskussion: [Issue #10](https://github.com/rainer-sharp/Ai-Swarms.net/issues/10).

OCR macht aus Scans, abfotografierten Seiten, Rechnungen und Tabellen Text. Modelle, die Bilder verstehen (`vision: true`), können schon heute Bilder in einer Chat-Anfrage lesen. Kleine OCR-Modelle wie GLM-OCR (0,9 Milliarden Parameter) oder DeepSeek-OCR (3 Milliarden) lesen genauer und schneller, können aber nicht chatten: Sie machen nur aus einem Bild Text. Im Schwarm sind sie ein Werkzeug-Knoten wie Embedding- und Reranking-Modelle ([Retrieval](retrieval.md)).

**Ziele**

1. `POST /v1/ocr` für Bilder und PDFs, damit Anwendungen wie Open WebUI eingescannte Dokumente über den Schwarm in Text verwandeln lassen können.
2. **OCR als eigener Schritt:** Bilder in einer Chat-Anfrage können zuerst von einem OCR-Agenten gelesen werden, sodass auch Modelle ohne Vision mit ihrem Inhalt arbeiten können.
3. Dokumente bleiben im vertrauten Kreis.

Anders als Embeddings braucht OCR kein festes Modell: Das Ergebnis ist Text, und kein Index hängt davon ab, welches Modell ihn erzeugt hat. Jeder OCR-Agent darf für einen anderen einspringen.

## 1. Fähigkeit und Agenten

1. OCR-Agenten tragen die Fähigkeit `vision.ocr`. Sie ist eine Sonderfähigkeit wie `retrieval.embed`: Ein Agent, der nur `vision.ocr` hat, bekommt keine Chat-Aufträge, weil OCR-Modelle keine Fragen beantworten (§ 7: GLM-OCR antwortet auf die Frage nach der Summe mit einem Ausschnitt der Seite). Ein allgemeines Vision-Modell KANN `vision.ocr` neben anderen Fähigkeiten tragen und bekommt dann beides.
2. In der Knotenkonfiguration: `skills: [vision.ocr]` und `vision: true` (die Fähigkeit schließt es ein), wahlweise `ocr_prompt`, die Anweisung, die der Anbieter mit dem Bild schickt. Vorgabe: „Extract all text from this image exactly as written. Output only the text; write tables as Markdown.“ DeepSeek-OCR braucht `Free OCR.`; GLM-OCR übergeht die Anweisung (§ 7).
3. Der Client KANN ein Modell nennen (`model` in der Anfrage); dann werden nur Agenten mit diesem Namen genutzt. Mit `swarmainet` wählt der Schwarm unter allen OCR-Agenten. Da Open WebUI immer `mistral-ocr-latest` schickt (§ 6), gelten Namen, die mit `mistral-ocr` beginnen, als `swarmainet`. Ein unbekannter Name gibt 404 mit den verfügbaren Namen.
4. Kein Fingerabdruck: Dasselbe Modell liest dasselbe Bild gleich (§ 7), und ein anderes Modell liefert schlimmstenfalls denselben Text in anderer Form.

## 2. Anfrage und Antwort

Für OCR gibt es keinen OpenAI-Standard. Open WebUI unterstützt mehrere externe Dienste; zu einem Knoten passt das Format der Mistral-OCR-API (Engine *Mistral OCR*, mit *Base64 verwenden*): eine Anfrage mit dem Dokument als Data-URL, eine Antwort mit dem Text je Seite. Der Knoten bietet deshalb **`POST /v1/ocr`** in diesem Format:

- **Anfrage:** `model` (§ 1.3), `document` als `{"type": "document_url", "document_url": "data:application/pdf;base64,…"}` oder `{"type": "image_url", "image_url": "data:image/png;base64,…"}`, wahlweise `pages` (Liste von Seitenindizes ab 0). `include_image_base64` und weitere Felder werden übergangen. Verweise auf andere Server (`https://…`) werden mit 400 abgelehnt: Der Knoten holt keine Dokumente von anderswo.
- **Antwort:** `pages[]` mit `index`, `markdown` (der Text, wie das Modell ihn liefert), `images: []` und `dimensions` (`dpi`, `width`, `height` des Seitenbilds), in Seitenreihenfolge; `model`; `usage_info` mit `pages_processed` und `doc_size_bytes`. Dazu `swarmainet` mit den beteiligten Agenten, wie bei der Transkription.
- **Formate:** PDF und Bilder als PNG, JPEG, WebP oder GIF, wie im Chat ([Protokoll](protocol-v0.1.md) § 4.2). Höchstens 50 Seiten und 32 MiB je Anfrage. Mit `pages` nennt die Antwort die gewählten Seiten in Seitenreihenfolge, jede einmal.
- **Fehler:** 400 bei unlesbarer Eingabe, zu vielen Seiten oder einer Seite, die es nicht gibt; 413 bei einem Dokument über 32 MiB oder einem Bild über 2,75 MiB (die Grenze eines Teilauftrags); 404 bei unbekanntem Modell; 501 bei einem PDF auf einem Knoten ohne `pdftoppm` (§ 3); 502, wenn kein OCR-Agent erreichbar ist oder alle scheitern.

Der Text wird unverändert weitergegeben: GLM-OCR schreibt Tabellen als HTML und Code als Markdown-Codeblock (§ 7). Open WebUI speichert beides als Text.

## 3. Teilen und Verteilen

- **PDFs:** Der anfragende Knoten rendert jede Seite mit `pdftoppm` (poppler-utils) bei 150 dpi als JPEG mit Qualität 90, so wie `ffmpeg` lange Aufnahmen für die Transkription teilt. Ohne `pdftoppm` (oder `pdfinfo`, das die Seiten zählt) gehen Bilder weiterhin, PDFs geben 501 mit einem Hinweis. 150 dpi reichen für normalen Druck; oberhalb von etwa 200 dpi verkleinert Ollama das Bild ohnehin (§ 7). JPEG statt PNG, weil eine eingescannte Seite als PNG 1,45 s und 840 KB brauchte, als JPEG 0,04 s und 140 KB, bei gleichem erkanntem Text (§ 7); eine Seite, die trotzdem größer als die Bildgrenze eines Teilauftrags (2,75 MiB) wäre, wird mit Qualität 60 neu gerendert.
- **Eine Seite, ein Teil.** Die Teile werden nach demselben Buch verteilt wie Embeddings ([Retrieval](retrieval.md) § 2): freie Plätze und Sekunden je Seite über alle Anfragen, eigene Agenten zuerst, am Ende eine zweite Kopie langsamer Seiten, wenn Anbieter frei sind. Fällt ein Anbieter aus, geht seine Seite an einen anderen OCR-Agenten; mit `swarmainet` darf das ein anderes Modell sein.
- **Zu lang:** Der Anbieter fragt sein Backend mit Temperatur 0 und höchstens 4096 Ausgabe-Tokens. Eine an dieser Grenze abgeschnittene Antwort gilt als gescheitert (`finish_reason: length`): OCR-Modelle können in eine endlose Wiederholung geraten (§ 7, DeepSeek-OCR bei einem Bild ohne Text). Da das an der Seite liegt und nicht am Anbieter, gilt der Anbieter nicht als ausgefallen; die Seite geht einmal an einen anderen OCR-Agenten. Scheitert auch der oder gibt es keinen, kommt die Seite mit leerem `markdown` und der Ursache in `swarmainet.page_errors` zurück, damit der Rest des Dokuments nicht verloren geht.
- **Frist:** `tasks.deadline_s` für die erste Seite und 30 s mehr für jede weitere.
- **Textebene:** PDFs, die schon Text enthalten, werden ebenfalls gerendert und gelesen. Wer in der Anwendung OCR wählt, will das; die Textebene direkt zu lesen ist eine offene Frage (§ 9).

## 4. OCR als Schritt im Chat

Heute geht eine Chat-Anfrage mit Bildern nur an Agenten mit Vision; gibt es keinen, antwortet der Knoten mit einem Fehler. Neu, einstellbar mit `tasks.image_ocr`:

| Wert | Verhalten |
|---|---|
| `fallback` (Vorgabe) | Versteht kein Agent, der die Anfrage nehmen darf, Bilder, ist aber ein OCR-Agent da, lässt der Knoten zuerst jedes Bild lesen und ersetzt es durch seinen Text (`[Text von Bild 1] …`). Die Anfrage geht dann an Textmodelle. |
| `always` | Jedes Bild wird zuerst gelesen, sein Text wird der Anfrage zusätzlich zum Bild beigefügt. Vision-Agenten sehen beides, Textmodelle nur den Text. Das hilft kleinen Vision-Modellen, die Zahlen falsch lesen. |
| `never` | wie heute |

- Der OCR-Schritt erscheint in `swarmainet.steps` mit der Rolle `tool` und dem OCR-Agenten; er läuft vor Einordnung und Zerlegung, damit beide schon den Text sehen.
- Scheitert der OCR-Schritt, antwortet `fallback` mit einem Fehler (ohne ihn könnte niemand das Bild lesen); `always` macht mit den Bildern allein weiter und sagt das in `limitations`.
- Eine Anfrage, in der der Nutzer *nur* den Text eines Bilds will („tipp das ab“, „was steht auf der Rechnung“), beantwortet wie bisher das Chat-Modell, jetzt mit dem Text des OCR-Schritts. Eine solche Anfrage direkt an ein OCR-Modell zu leiten, ginge meist schief: Das Modell kann keiner Anweisung folgen (§ 1.1). Solche Anfragen mit dem Router-Modell zu erkennen ist eine offene Frage (§ 9).

## 5. Datenschutz und Protokoll

- **Höchstens `trusted`**, auch wenn die Chat-Anfrage `public` ist: Es gehen ganze Dokumente und Fotos von Seiten hinaus. Das ist strenger als Regel 10 der [Freigabeklassen](privacy-classes.md) für Bilder im Chat und wie Regel 7 für Audio; die Umsetzung ergänzt es als eigene Regel. Bei `/v1/ocr` gibt `public` 400, `reduced` zählt als `trusted`. In einer `public`-Chat-Anfrage nutzt der OCR-Schritt nur eigene und vertraute Agenten; gibt es keine, entfällt er.
- Neue optionale Felder, kompatibel wie in [Protokoll](protocol-v0.1.md) § 4.2:

| Feld | Inhalt |
|---|---|
| `AgentInfo.ocr` | `true` für Agenten mit `vision.ocr`; nur Knoten, die `ProposePayload.ocr` verstehen, melden es, und ein Koordinator schickt OCR-Aufträge nur an solche Agenten. Ein älterer Knoten, der `vision.ocr` als freies Tag führt, bekommt keine |
| `ProposePayload.ocr` | `{"mime": "…", "data": <base64>}`: ein Bild statt `messages`, höchstens 2,75 MiB (`MaxImageBytes`); der Text kommt in `result.content` zurück |

- Ein Anbieter MUSS ablehnen: OCR an einen Agenten ohne `vision.ocr` (`agent erkennt keinen text`), Chat an einen Agenten, der nur `vision.ocr` hat (`agent erkennt nur text (ocr)`), OCR mit `public` oder von einem Anfragenden außerhalb des vertrauten Kreises (`ocr nur im vertrauten kreis`), ein leeres oder zu großes Bild oder ein unbekanntes Format (`bild zu groß oder in unbekanntem format`) und einen Auftrag, der `ocr` zusammen mit `embed`, `rerank`, `audio` oder `image_gen` trägt (`ocr-auftrag mit weiterem auftrag zugleich`). Er schickt das Bild mit seinem `ocr_prompt` an den Chat seines Backends als `image_url`, Temperatur 0, höchstens 4096 Ausgabe-Tokens. OCR-Aufträge werden nicht gestreamt.
- Kredit nach `prompt_tokens` und `completion_tokens`, wie das Backend sie meldet; eine Seite kostet etwa 400 bis 4.000 Prompt-Tokens (§ 7).

## 6. Gateway, Fernzugriff und Konfiguration

- `POST /v1/ocr` am Gateway und mit Client-Schlüssel an der Fernzugriffsadresse ([Fernzugriff](remote-access.md) § 6). Der Anfragekörper darf bis etwa 44 MiB groß sein (32 MiB Dokument in Base64).
- Nicht in `GET /v1/models`; Status (`ocr_models`) und Weboberfläche zeigen Name und Anbieter, wie bei Embeddings.
- Konfigurationsbeispiel (Ollama):

```yaml
backends:
  - name: ollama
    url: http://127.0.0.1:11434/v1
    models:
      - name: glm-ocr:bf16
        family: glm
        skills: [vision.ocr]
        vision: true
        context: 8192
        offer: true
```

- In Open WebUI: *Admin-Einstellungen → Dokumente → Content Extraction Engine* *Mistral OCR*, Basis-URL `http://127.0.0.1:7711/v1` (oder die Fernzugriffsadresse), beliebiger Schlüssel oder der Client-Schlüssel, *Base64 verwenden* an. Open WebUI schickt nur PDFs auf diesem Weg; andere Dateien behalten den Standard-Extraktor.

## 7. Messungen

Gemessen am 15.12.2026 mit Ollama 0.40.19 auf einem GPU-Server, direkt über das LAN über die OpenAI-API (`/v1/chat/completions`, Bild als Data-URL, Temperatur 0). Testbilder mit bekanntem Text erzeugt: eine Rechnung (deutsch, Tabelle, Umlaute, Beträge; 1240 × 1754), dieselbe Rechnung als Scan (um 1,5° gekippt, grau, verrauscht, unscharf, JPEG mit Qualität 60, 900 × 1290), eine Tabelle mit 7 Zeilen, zwei Absätze englischer Text in kleiner Schrift, 7 Zeilen Go-Code, ein Bild ohne Text. Geprüft wurde, ob die bekannten Zeichenfolgen in der Ausgabe stehen (14 bei der Rechnung, 28 Tabellenzellen), beim englischen Text die Ähnlichkeit des ganzen Texts. Das sind Prüfungen der Funktion, kein Qualitätsvergleich; echte Scans, Handschrift und Fotos wurden nicht gemessen.

| Modell | Ergebnis |
|---|---|
| GLM-OCR (`glm-ocr:bf16`, 0,9B, 2,5 GB) | alles gelesen: Rechnung 14/14, Scan 14/14, Tabelle 28/28 (als HTML-Tabelle), englischer Text identisch, Code 7/7 (als Go-Codeblock); 0,3 bis 2,6 s je Bild nach dem Laden; dasselbe Bild zweimal gibt denselben Text. Anweisung ohne Wirkung („Text Recognition:“ und „Table Recognition:“ geben dieselbe Ausgabe); eine Frage nach der Summe gibt einen Ausschnitt der Seite statt einer Antwort; ein Bild ohne Text gibt eine kurze Beschreibung |
| DeepSeek-OCR (`deepseek-ocr`, 3,3B, 6,4 GB) | mit `Free OCR.`: Rechnung 14/14, Scan 10/14 (die Preisspalte fehlt), Tabelle 28/28, Code 5/7, 0,6 bis 2 s. Mit der Markdown-Anweisung der Modellkarte: Rechnung 1/14. Bild ohne Text: 7.251 Tokens Wiederholung bis zur Grenze, 47 s; mit `max_tokens` 1024 ein anderes Mal 3 Tokens |
| Qwen3-VL 4B (`qwen3-vl:4b`, allgemeines Vision-Modell mit Denkphase) | liest richtig (Rechnung 14/14, Scan 13/14, Tabelle 28/28), denkt aber erst: 10 bis 53 s und 700 bis 3.500 Tokens je Bild; Code-Bild nach 10 Minuten ohne Ergebnis. Die Denkphase ließ sich über die OpenAI-API nicht abschalten (`reasoning_effort: none`, `think: false`). Als OCR-Agent ungeeignet; eine Variante ohne Denkphase wurde nicht getestet |
| Auflösung (GLM-OCR, A4-Seite aus einem PDF) | 100, 150, 200 und 300 dpi: 1.279, 2.791, 4.047 und 4.047 Prompt-Tokens, immer 14/14, 1,6 bis 3,8 s. Ollama verkleinert größere Bilder, mehr als 200 dpi bringt also nichts |
| Mehrere Anfragen zugleich | 4 Anfragen an GLM-OCR auf einmal: alle richtig, fertig nach 6,4 bis 8,1 s; Ollama reiht sie ein und lehnt keine ab |
| Seitenbilder als JPEG statt PNG (während der Abnahme, § 8) | 20 eingescannte Seiten bei 150 dpi: PNG 21 MB, 1,45 s je Seite auf dem anfragenden Knoten; JPEG mit Qualität 90 6,6 MB, 0,04 s; dieselben bekannten Zeichenfolgen erkannt (323 von 335), der Text auf 19 von 20 Seiten identisch. Auf drei sauberen digitalen Seiten war der Text identisch |

**Folgen für den Entwurf:** GLM-OCR als empfohlenes Modell; eine Grenze für Ausgabe-Tokens mit `finish_reason: length` als Fehlschlag (§ 3); die Anweisung je Modell in der Konfiguration (§ 1.2); 150 dpi (§ 3); OCR-Modelle bekommen nie Chat-Aufträge (§ 1.1).

## 8. Abnahme

**Erfüllt am 15.12.2026**, bis auf das Tempo mit zwei Anbietern. Aufbau: zwei Anbieterknoten auf einer VM, beide mit GLM-OCR (`glm-ocr:bf16`) in Ollama auf **demselben** GPU-Server; der anfragende Knoten mit Qwen3.8 Flash (ohne Vision) und Open WebUI 0.14 auf einem dritten Rechner; alle vertrauen sich, verbunden über das LAN. Testdokument: 20 erzeugte, eingescannte Seiten (Rechnungen, Tabellen, deutscher und englischer Text; gekippt, verrauscht, unscharf) mit 335 bekannten Zeichenfolgen.

| Anforderung | Ergebnis |
|---|---|
| Tests: OCR nur an Agenten mit `vision.ocr`, reine OCR-Agenten bekommen keinen Chat, Ausweichen einer Seite, eine abgeschnittene Antwort gilt als gescheitert und die Seite kommt leer zurück, Seitenreihenfolge bleibt, `public` bei Koordinator und Anbieter abgelehnt, Verweise abgelehnt, keine OCR-Aufträge an ältere Peers oder Fremde, Fernzugriff nur mit Schlüssel; OCR-Schritt im Chat mit `fallback`, `always` und `never` | `internal/orchestrator/ocr_test.go`, `internal/node/ocr_test.go`, `internal/gateway/ocr_test.go`, `internal/backend/ocr_test.go`, `internal/remote` |
| Text wie beim direkten Aufruf | 20 von 20 Seiten identisch mit einem direkten Aufruf desselben Modells (PNG-Seiten); 323 von 335 bekannten Zeichenfolgen, dieselben wie direkt; Seiten 12 zu 8 auf die Anbieter verteilt |
| Zeit höchstens 60 % eines Anbieters | **in diesem Aufbau nicht erfüllt:** 29,9 bis 32,0 s mit zwei Anbietern, 48,5 s mit einem (62 bis 66 %); beide Anbieter teilen sich eine GPU, die Ollama eine Anfrage nach der anderen bedient. Direkt nacheinander brauchten die Seiten 44,2 s |
| Ausweichen | der erste Anbieter während der 20 Seiten gestoppt: alle 20 Seiten mit demselben Text, 2 Teile gingen an den anderen Anbieter, 46 s |
| Open WebUI mit *Mistral OCR* über den Knoten | die 20 Seiten in 34 s gelesen, 323 von 335 bekannten Zeichenfolgen im gespeicherten Text; 3 von 3 Fragen zum Inhalt (eine Rechnungssumme, eine Rechnungsnummer nach Datum, ein Wert in einer Tabelle) richtig mit Quelle beantwortet |
| Chat mit einem Rechnungsbild, nur Textmodelle (`fallback`) | richtige Summe (3.361,26 €) in 7,9 s; Schritte: GLM-OCR als `tool`, dann Flash |
| Latenz | eine Seite als Bild: 0,886 s statt 0,863 s direkt, +23 ms im Median von 10 |
| Fehler | Verweis 400, unbekanntes Modell 404 mit den verfügbaren Namen, Seite, die es nicht gibt, 400, `text/plain` 400, `public` 400 |

**Was die Abnahme geändert hat:** Der erste Lauf brauchte 60 s statt 32 s, weil der Knoten die eingescannten Seiten als PNG renderte, 1,45 s je Seite, bevor die erste Seite hinausging. Seiten werden jetzt als JPEG gerendert (§ 3).

## 9. Offene Fragen

1. PDFs mit Textebene direkt lesen (`pdftotext`), statt sie zu rendern? Schneller und exakt, aber dann würde die Wahl von OCR in der Anwendung übergangen.
2. HTML-Tabellen in der Ausgabe in Markdown umwandeln? Sprachmodelle lesen beides; vorerst unverändert.
3. Soll das Router-Modell „bitte nur den Text dieses Bilds“ erkennen und direkt mit dem OCR-Text beantworten, ohne Chat-Modell?
4. TIFF, das Scanner oft liefern: auf dem anfragenden Knoten umwandeln oder ablehnen?
5. Positionen des Texts auf der Seite (DeepSeek-OCR kann Rahmen liefern): Für die Dokumentsuche nicht nötig; vorerst weglassen.
