# AI-Swarms.net Protokoll v0.1

[English](../protocol-v0.1.md) · **Deutsch**

Status: Entwurf, Phase 0/1. Referenzimplementierung: `internal/protocol`, `internal/p2p`.
Die Schlüsselwörter MUSS, SOLL und KANN sind normativ.

## 1. Identität

- Jeder Knoten hat ein lokal erzeugtes Ed25519-Schlüsselpaar. Die Peer-ID ist die libp2p-Peer-ID dieses Schlüssels und bleibt bei IP-Wechsel gleich.
- Es gibt keine Accounts und keine zentrale Registrierung.

## 2. Transport

| Protokoll-ID | Zweck |
|---|---|
| `/swarmainet/capability/0.1` | Abruf der signierten Fähigkeitsanzeige eines Peers |
| `/swarmainet/task/0.1` | Ein Teilauftrag pro Stream: Angebot, Annahme, Ergebnis, Quittung |
| `/swarmainet/pex/0.1` | Peer-Austausch (Phase 2, siehe [P2P-Schicht](p2p-layer.md) § 2.4) |
| `/swarmainet/job/0.1` | Asynchrone Aufträge bei einem koordinierenden Peer (Phase 3, siehe [Kooperation](cooperation.md) § 7.4) |
| `/swarmainet/lease/0.1` | Prüfpunkte und Lease bei einem Ersatzkoordinator (Phase 3, siehe [Kooperation](cooperation.md) § 7.4) |
| `/swarmainet/relay-receipt/0.1` | Relay-Quittungen: Der Client schickt eine von ihm signierte Quittung, das Relay antwortet mit ihr gegengezeichnet oder mit einer Ablehnung (Phase 4, zurückgestellt, siehe [Kredit](credit.md) § 6.2) |

- Rahmung: genau eine JSON-Nachricht (Envelope) pro Zeile, abgeschlossen mit `\n`, höchstens 4 MiB.
- mDNS-Dienstname: `swarmainet-<network_id>`. Private Schwärme nutzen zusätzlich einen libp2p-PSK (dann nur TCP).
- Inferenz-Backend und Verwaltungsport lauschen nur auf `localhost`; nach außen geht nur der P2P-Port.
- Ab Phase 2 (Entwurf, siehe [P2P-Schicht](p2p-layer.md)): Kademlia-DHT `/swarmainet/kad/1.0.0` (offenes Netz) bzw. `/swarmainet/<network_id>/kad/1.0.0` (privates Netz), AutoNAT v2, DCUtR und Circuit Relay v2. Die Protokolle oben MÜSSEN auch über Relay-Verbindungen (begrenzte Verbindungen) angeboten werden.

## 3. Envelope

```json
{
  "protocol": "/swarmainet/0.1",
  "type": "TASK_PROPOSE",
  "task_id": "<id>",
  "sender": "<peer-id>",
  "expires_at": "2026-10-14T12:05:00Z",
  "nonce": "<128 bit hex>",
  "payload": { },
  "signature": "<base64>"
}
```

**Signatur:** Ed25519 über

```
"swarmainet/sig/v0.1\n" + protocol + "\n" + type + "\n" + task_id + "\n" + sender + "\n"
+ expires_at (RFC 3339, UTC, Nanosekunden ohne Nullen) + "\n" + nonce + "\n" + hex(sha256(payload-bytes)) + "\n"
```

`payload-bytes` sind die Bytes der Payload exakt so, wie sie auf der Leitung stehen (kompaktes JSON).

Empfänger MÜSSEN verwerfen, wenn
1. `protocol` nicht passt,
2. `expires_at` erreicht ist,
3. die Signatur nicht zum Schlüssel in `sender` passt,
4. `sender` nicht der Gegenstelle der Verbindung entspricht,
5. das Paar (`sender`, `nonce`) bereits vor Ablauf gesehen wurde (Replay).

**Erweiterbarkeit:** Unbekannte Felder in der Payload MÜSSEN ignoriert werden. Neue Kopffelder gibt es nur mit neuer Protokollversion; Erweiterungen gehören in die Payload, damit die Signatur stabil bleibt.

## 4. Nachrichten

| Typ | Richtung | Payload |
|---|---|---|
| `CAPABILITY_ANNOUNCE` | Anbieter → beliebig | `Capability` |
| `TASK_PROPOSE` | Koordinator → Anbieter | `ProposePayload` |
| `TASK_BID` | Anbieter → Koordinator | `BidPayload` (ab Phase 3) |
| `TASK_ACCEPT` | Anbieter → Koordinator | `subtask_id`, `lease_expiry` |
| `TASK_REJECT` | Anbieter → Koordinator | `subtask_id`, `reason` (allgemein formuliert), optional `detail`: der genaue Grund einer Ablehnung durch den Ressourcenmanager (z. B. RAM-Reserve, Zeitfenster), nur an vertraute Peers |
| `TASK_PROGRESS` | Anbieter → Koordinator | Status oder Token-Stream (`ProgressPayload`, § 4.2) |
| `TASK_RESULT` | Anbieter → Koordinator | `Result` |
| `VERIFY_REQUEST` | Koordinator → Prüfer | ab Phase 3, bis dahin `TASK_PROPOSE` mit `role: verifier` |
| `TASK_CANCEL` | beide | `subtask_id`, `reason` |
| `TASK_RECEIPT` | beide | `Receipt` (erst vom Koordinator, dann gegengezeichnet zurück) |
| `TRUST_ATTESTATION` | beliebig | ab Phase 3 |

`TASK_REJECT` ist gegenüber dem Gesamtkonzept ergänzt: Eine Ablehnung ist ein eigener Endzustand und braucht eine eigene Nachricht.

### 4.1 Capability

```json
{
  "peer_id": "<peer-id>",
  "expires_at": "2026-10-14T12:05:00Z",
  "agents": [{ "agent_id": "ollama/qwen2.5-coder:7b", "model_family": "qwen",
               "skills": ["code.python", "code.review"], "modalities": ["text"], "context_max": 32768,
               "strength": 5, "tools": true }],
  "availability": { "slots_now": 1, "windows": [] },
  "policy": { "accepts": ["trusted"], "retention": "no-prompt-storage" }
}
```

`availability.slots_now` ist die Zahl der Teilaufträge, die der Anbieter jetzt annähme. Gegenüber eigenen Geräten des Betreibers KANN sie auch Slots mitzählen, die deren Aufträge durch Verdrängen frei machen würden ([eigene Geräte](own-devices.md) § 4).

`strength` (optional, 1–10, fehlt = unbekannt) ist eine Selbsteinschätzung des Anbieters. Koordinatoren nutzen sie nur zur Reihung gleich geeigneter Agenten, etwa bei der Wahl des Prüfers; sie ist nicht überprüft (siehe Bedrohungsmodell).

`strengths` (optional) verfeinert sie je Fähigkeit oder Bereich, z. B. `{"code": 8, "code.csharp": 5}`. Es gilt die genaueste Angabe: `code.csharp` vor `code` vor `strength`. Empfänger MÜSSEN beide auf 1–10 begrenzen, andere Werte übergehen und KÖNNEN die Zahl der Einträge begrenzen (diese Umsetzung: 64). Knoten, die das Feld nicht kennen, nutzen `strength`.

`tools` (optional, fehlt = false) zeigt an, dass das Modell Werkzeug-Aufrufe im OpenAI-Format beherrscht (Konfiguration `models[].tools: true`).

`embed` (optional, nur bei Agenten mit `retrieval.embed`) `{ "model", "dims", "probe" }` kennzeichnet ein Embedding-Modell: Name, Länge der Vektoren und die ersten 32 Werte des Vektors eines festen Testtextes, auf vier Nachkommastellen gerundet ([Retrieval](retrieval.md) § 1). Ein Anbieter zeigt ein Embedding-Modell erst an, wenn dieser Fingerabdruck feststeht.

`rerank` (optional, nur bei Agenten mit `retrieval.rerank`) `{ "model", "probe" }` kennzeichnet ein Reranking-Modell: Name und die Werte von vier festen Testdokumenten zu einer festen Testfrage, auf vier Nachkommastellen gerundet ([Retrieval](retrieval.md) § 8.2). Ein Anbieter zeigt ein Reranking-Modell erst an, wenn dieser Fingerabdruck feststeht.

`ocr` (optional, `true` nur bei Agenten mit `vision.ocr`) sagt, dass der Agent Text in Bildern erkennt und das Feld `ocr` im Vorschlag versteht ([OCR](ocr.md) § 5). Ältere Anbieter setzen es nie und bekommen deshalb nie OCR-Aufträge, auch wenn sie `vision.ocr` als freies Tag führen.

`voices` (optional, nur bei Agenten mit `audio.speech`) nennt die Stimmen eines Sprachmodells, seine Standardstimme zuerst, und sagt, dass der Agent das Feld `speech` im Vorschlag versteht ([Sprachausgabe](speech.md) § 5). Ältere Anbieter setzen es nie und bekommen deshalb nie Sprachaufträge.

`loaded` (optional) sagt, ob das Modell gerade auf dem Server des Anbieters geladen ist; fehlend = unbekannt. Ein Anbieter DARF es nur an Peers schicken, denen er vertraut, denn es zeigt, ob der Rechner kürzlich benutzt wurde. Koordinatoren nutzen es nur für die Wahl zwischen Anbietern desselben Modells und für Ersatzanfragen ([Kooperation](cooperation.md) § 4.5).

Die Anzeige enthält keine Prompts, internen IPs, Hardware- oder Energiedaten und nicht den Grund der Verfügbarkeit. `peer_id` MUSS dem Envelope-Absender entsprechen. Empfänger prüfen bei Anzeigen die Regeln 1 bis 4 aus § 3, aber nicht Regel 5 (Replay): Der Empfänger holt die Anzeige selbst über einen Stream, den er geöffnet hat, sodass ein Dritter keine aufgezeichnete unterschieben kann (Regel 4), und ein Anbieter, der eine eigene ältere Anzeige noch einmal schickt, zeigt nur seine eigenen veralteten Angaben, höchstens bis zu deren `expires_at`. Weil Anzeigen jede Minute geholt werden, liefe ein Replay-Cache nur mit ihnen voll. TTL: 5 Minuten, Abruf beim Verbindungsaufbau und jede Minute. Reißt die letzte Verbindung zu einem Peer ab, bleibt seine Anzeige noch 30 Sekunden gültig (danach wird sie verworfen, auch vor Ablauf der TTL), und vertraute Peers werden neu angewählt: von der Seite mit der kleineren Peer-ID sofort, von der anderen erst nach 2 bis 3 Sekunden und nur, wenn bis dahin keine Verbindung besteht. Wählten beide zugleich, entstünde über TCP mit Port-Wiederverwendung ein Simultaneous Open, bei dem der Handshake auf beiden Seiten scheitert. Ein Teilauftrag, der auf die Wählsperre von libp2p trifft (dial backoff), hebt sie für diesen Peer auf und wählt einmal neu.

### 4.2 ProposePayload

```json
{
  "subtask_id": "<id>", "role": "specialist|verifier|synthesizer|planner|router|tool",
  "skill": "code.python", "agent_id": "<agent>",
  "messages": [{ "role": "user", "content": "..." }],
  "limits": { "deadline": "...", "max_depth": 1, "depth": 1, "max_subtasks": 8,
              "max_tokens": 2048, "max_bytes": 0, "privacy_class": "trusted" },
  "json_schema": "<optional>",
  "tools": [ ... ], "tool_choice": "auto"
}
```

`messages[]` folgt dem OpenAI-Format einschließlich `tool_calls` (Assistent), `tool_call_id` und `name` (Rolle `tool`). `tools` und `tool_choice` (optional) sind die Werkzeugbeschreibungen der aufrufenden Anwendung und werden unverändert an das Modell gegeben. Der Anbieter führt keine Werkzeuge aus; er liefert nur die Aufrufe zurück, ausgeführt werden sie beim Auftraggeber. Welche Werkzeuge ein Agent sehen darf, entscheidet deshalb der Auftraggeber ([Freigabeklassen](privacy-classes.md), Regel 6). Ein Anbieter MUSS einen Auftrag mit `tools` ablehnen, wenn der gewählte Agent `tools` nicht anzeigt (`agent beherrscht keine werkzeuge`).

`limits.max_tokens` ist die Obergrenze für die Antwort. Ein Anbieter DARF sie senken, damit Eingabe und Antwort in den Kontext seines Modells passen. Verbraucht das Modell die Grenze ohne Antwort (typisch bei Reasoning-Modellen, deren Nachdenken mitzählt), SOLLTE der Anbieter mit dem Grund `token-limit erreicht` abbrechen; sonst meldet er einen Fehlschlag nur allgemein (`ausführung fehlgeschlagen`), ohne Inhalte.

`limits.thinking` (optional) `"off"` bittet den Anbieter, ohne Nachdenken zu antworten; der Latenz-Regler setzt es für Prüfer, Synthese und Planer ([Kooperation](cooperation.md) § 4.3). Ein Anbieter SOLLTE es an sein Backend weitergeben, wenn er kann (vLLM und llama.cpp: `chat_template_kwargs.enable_thinking: false`; gpt-oss: `reasoning_effort: low`), und sonst wie gewohnt antworten. Anbieter, die das Feld nicht kennen, übergehen es.

`audio` (optional) trägt eine Aufnahme für eine Transkription: `{ "data": <base64>, "mime", "filename", "language", "prompt" }`, höchstens 2,75 MiB Audio (`MaxAudioBytes`), damit die Nachricht unter 4 MiB bleibt. Ein solcher Teilauftrag hat die Fähigkeit `audio.transcribe`, das Ergebnis ist die Abschrift in `result.content`. Stimmen sind personenbezogene Daten: Ein Koordinator DARF Audio nicht mit der Freigabeklasse `public` senden, und ein Anbieter MUSS es ablehnen (`audio nur im vertrauten kreis`), ebenso Audio an einen Agenten ohne `audio.transcribe` (`agent verarbeitet kein audio`) und leere oder zu große Aufnahmen (`aufnahme leer oder zu groß`). Der Anbieter gibt die Aufnahme an `/audio/transcriptions` seines Backends oder, wenn das Backend diese Schnittstelle nicht hat, an den Chat als `audio_url`. Längere Aufnahmen teilt der Koordinator in überlappende Stücke, je ein eigener Teilauftrag, und fügt die Abschriften selbst zusammen.

`image_gen` (optional) `{ "prompt", "size", "n" }` verlangt Bilderzeugung statt Chat (Fähigkeit `image.generate`, höchstens 4 Bilder, Beschreibung höchstens 4000 Bytes); das Ergebnis trägt die Bilder in `result.images[]` (`mime`, `data` in Base64), zusammen höchstens 2,75 MiB. Ein Anbieter MUSS `image_gen` für einen Agenten ohne `image.generate` ablehnen (`agent erzeugt keine bilder`) und Chat für einen Agenten, der nur `image.generate` anbietet (`agent erzeugt nur bilder`).

`images` (optional, in einem Element von `messages[]`) trägt eingebettete Bilder: `[{ "mime": "image/png", "data": <base64> }, …]`, Formate `image/png`, `image/jpeg`, `image/webp` und `image/gif`, zusammen höchstens 2,75 MiB je Teilauftrag (`MaxImageBytes`). Agenten, die Bilder verstehen, melden die Modalität `image`. Ein Koordinator schickt Bilder nur an solche Agenten und nie als `reduced` an Fremde, denn ein Bild lässt sich nicht pseudonymisieren ([Freigabeklassen](privacy-classes.md), Regel 10). Ein Anbieter MUSS Bilder ablehnen an einen Agenten ohne `image` (`agent verarbeitet keine bilder`), bei `reduced` von Fremden (`bilder bei reduced nur im vertrauten kreis`) und in unbekannten Formaten oder über der Grenze (`bilder zu groß oder in unbekanntem format`). Er gibt sie im OpenAI-Format als `image_url` mit data-URL an den Chat seines Backends. Anbieter mit älteren Versionen kennen das Feld nicht; sie melden nie `image` und bekommen deshalb nie Bilder.

`embed` (optional) `{ "model", "inputs", "dimensions" }` verlangt Embeddings statt Chat (Fähigkeit `retrieval.embed`, höchstens 256 Texte und 1 MiB Text); das Ergebnis trägt je Eingabe einen Vektor in `result.vectors[]`, jeweils als Base64 von 32-Bit-Gleitkommazahlen (Little Endian). Ein Koordinator DARF ihn nur an Agenten schicken, die `embed` mit diesem Modell nennen. Ein Anbieter MUSS ihn ablehnen bei Freigabeklasse `public` oder von einem Peer, dem er nicht vertraut (`embeddings nur im vertrauten kreis`), für einen Agenten ohne dieses Modell (`agent erzeugt keine embeddings dieses modells`), wenn er leer oder zu groß ist (`embedding-auftrag leer oder zu groß`), und Chat für einen Agenten mit `retrieval.embed` (`agent erzeugt nur embeddings`). Aufträge mit `embed` werden nicht gestreamt ([Retrieval](retrieval.md) § 4).

`rerank` (optional) `{ "model", "query", "documents" }` verlangt Relevanzwerte statt Chat (Fähigkeit `retrieval.rerank`, höchstens 64 Dokumente und 1 MiB Text samt Frage); das Ergebnis trägt je Dokument einen Wert in `result.scores[]`, in der Reihenfolge von `documents`. Ein Koordinator DARF ihn nur an Agenten schicken, die `rerank` mit diesem Modell nennen. Ein Anbieter MUSS ihn ablehnen bei Freigabeklasse `public` oder von einem Peer, dem er nicht vertraut (`reranking nur im vertrauten kreis`), für einen Agenten ohne dieses Modell (`agent bewertet keine dokumente mit diesem modell`), wenn er leer oder zu groß ist (`reranking-auftrag leer oder zu groß`), zusammen mit `embed`, und Chat für einen Agenten mit `retrieval.rerank` (`agent bewertet nur dokumente (reranking)`). Aufträge mit `rerank` werden nicht gestreamt ([Retrieval](retrieval.md) § 8.4).

`ocr` (optional) `{ "mime", "data" }` verlangt den Text eines Bilds statt Chat (Fähigkeit `vision.ocr`, Formate wie bei `images`, höchstens 2,75 MiB); das Ergebnis trägt den Text in `result.content`, der bei einer Seite ohne Text leer sein darf, und `limits.max_tokens` ist 4096. Ein Koordinator DARF ihn nur an Agenten schicken, die `ocr` melden. Ein Anbieter MUSS ihn ablehnen bei Freigabeklasse `public` oder von einem Peer, dem er nicht vertraut (`ocr nur im vertrauten kreis`), für einen Agenten ohne `vision.ocr` (`agent erkennt keinen text`), bei einem leeren oder zu großen Bild oder unbekanntem Format (`bild zu groß oder in unbekanntem format`), zusammen mit `embed`, `rerank`, `audio` oder `image_gen` (`ocr-auftrag mit weiterem auftrag zugleich`), und Chat für einen Agenten, der nur `vision.ocr` hat (`agent erkennt nur text (ocr)`). Eine an der Token-Grenze abgeschnittene Antwort ist ein Fehlschlag mit dem Grund `token-limit erreicht` (§ 4.2 zu `limits.max_tokens`). Aufträge mit `ocr` werden nicht gestreamt ([OCR](ocr.md) § 5).

`speech` (optional) `{ "input", "voice", "format", "speed", "instructions", "language" }` verlangt, einen Text vorzulesen statt Chat (Fähigkeit `audio.speech`, `input` höchstens 1.000 Zeichen, `format` eins von `mp3`, `opus`, `aac`, `flac`, `wav`, `pcm`, `language` als ISO 639-1 oder leer); das Ergebnis trägt das Audio in `result.audio` (`data` in Base64, `mime`, bei PCM `sample_rate`), höchstens 2,75 MiB. Ein Koordinator MUSS es nur an Agenten schicken, die `voices` melden, mit einer dieser Stimmen. Die Freigabeklasse gilt wie bei Chat-Text; ein Koordinator behandelt `reduced` als `trusted`, weil Platzhalter vorgelesen würden. Ein Anbieter MUSS ablehnen: für einen Agenten ohne `audio.speech` (`agent spricht nicht`), für eine Stimme, die der Agent nicht anbietet (`stimme unbekannt`), für einen leeren oder zu langen Text (`text leer oder zu lang`), für ein unbekanntes Format oder ein Tempo außerhalb von 0 bis 4 (`sprachauftrag ungültig`), zusammen mit `audio`, `ocr`, `embed`, `rerank` oder `image_gen` (`sprachausgabe mit weiterem auftrag zugleich`) und Chat für einen Agenten, der nur `audio.speech` hat (`agent spricht nur`). Vom Backend abgeschnittenes Audio ist ein Fehlschlag mit dem Grund `token-limit erreicht`. Aufträge mit `speech` werden nicht gestreamt ([Sprachausgabe](speech.md) § 5).

`stream` (optional, fehlt = false) fordert Zwischenstände an. Der Anbieter schickt dann, während das Modell arbeitet, `TASK_PROGRESS` mit `{ "subtask_id", "status": "delta", "delta", "reasoning" }`: `delta` ist neuer Text der Antwort, `reasoning` neuer Text der Denkphase des Modells, beides seit dem vorigen Zwischenstand. Er SOLL sie bündeln (die Referenzimplementierung schickt höchstens alle 100 ms oder 16 KiB eine Nachricht). Die aneinandergereihten `delta`-Texte sind eine Vorschau; maßgeblich sind `TASK_RESULT`, seine Prüfsumme und die Quittung. Anbieter, die `stream` nicht kennen, schicken keine Zwischenstände, und der Koordinator wartet wie bisher auf das Ergebnis. Ein Koordinator DARF `stream` anfordern, ohne den Text weiterzugeben, um zu sehen, ob der Anbieter begonnen hat; kommt nicht rechtzeitig ein erster Text, schickt er den Teilauftrag zusätzlich an einen anderen Kandidaten und bricht den langsameren mit `TASK_CANCEL` ab (Ersatzanfrage, [Kooperation](cooperation.md) § 4.4). Ein vor dem Ergebnis abgebrochener Teilauftrag bekommt keine Quittung. Aufträge mit `audio` werden nicht gestreamt. Mit `tools` wird nur Text gestreamt: Werkzeug-Aufrufe MUSS der Anbieter aus `TASK_PROGRESS` heraushalten; sie kommen nur im Ergebnis, damit der Auftraggeber sie vor der Weitergabe prüfen kann (Regel 6 der [Freigabeklassen](privacy-classes.md)).

`job` (optional) `{ "id", "epoch" }` nennt den asynchronen Auftrag und seine Lease-Epoche ([Kooperation](cooperation.md) § 7.4). Ein Anbieter MUSS einen Teilauftrag ablehnen, dessen Epoche kleiner ist als die höchste, die er für diesen Auftrag gesehen hat (`veraltete lease-epoche`); er merkt sich Epochen mindestens 6 Stunden.

`depth` zählt die bisherigen Delegationen (beim ersten Empfänger 1). Ein Anbieter MUSS ablehnen, wenn `depth > max_depth`; ein fehlendes oder `0` als `max_depth` zählt wie 1, nicht als unbegrenzt (Knoten bis 0.24 schicken bei Embeddings, Reranking, OCR und Sprache 0). Weiterdelegationen erben gleiche oder strengere Grenzen und verbrauchen dasselbe Budget.

### 4.3 Result

Wie im Gesamtkonzept: `task_id`, `subtask_id`, `producer_peer`, `role`, `result {status, summary, content}`, `evidence[]`, `confidence {value, kind}`, `limitations[]`, `usage`. Bei Aufträgen mit Werkzeugen enthält `result` zusätzlich `tool_calls[]` (`id`, `type: "function"`, `function {name, arguments}`); `content` darf dann leer sein. Bei der Bilderzeugung trägt `result.images[]` die Bilder, bei Embeddings `result.vectors[]` die Vektoren, beim Reranking `result.scores[]` die Werte, bei der Sprachausgabe `result.audio` das Audio; bei OCR ist `result.content` der Text der Seite. `confidence.kind = "self-reported"` ist keine kalibrierte Wahrscheinlichkeit; `evidence.digest` belegt Unverändertheit, nicht Richtigkeit.

### 4.4 Receipt

Felder: `task_id`, `subtask_id`, `coordinator`, `provider`, `role`, `agent_id`, `model_family`, `status`, `finished_at`, `duration_ms`, `prompt_tokens`, `completion_tokens`, `result_digest`, `coordinator_sig`, `provider_sig`.
Signiert wird `"swarmainet/receipt/v0.1\n" + JSON(Receipt ohne Signaturen)`. Der Anbieter zeichnet nur gegen, wenn Digest und Token-Zahlen seiner Leistung entsprechen und `finished_at` zwischen der Annahme des Teilauftrags und jetzt liegt, mit 5 Minuten Spielraum für abweichende Uhren; der Koordinator darf die Token-Zahlen auf plausible Obergrenzen senken, die der Anbieter annimmt ([Kredit](credit.md) § 2). Quittungen sind idempotent über (`task_id`, `subtask_id`, `provider`). Kommt keine passende Quittung, behält der Anbieter eine nur von ihm signierte eigene Aufzeichnung; sie zählt nur in seinen eigenen Konten und wird nie verschickt ([Kredit](credit.md) § 8).

**Relay-Quittungen** (geplant, zurückgestellt; [Kredit](credit.md) § 6.2) nutzen dieselbe Struktur mit drei optionalen Feldern: `kind: "relay"`, `relay_seconds` (Zeit der Reservierung im Zeitraum) und `circuits` (vermittelte Verbindungen). `coordinator` ist der Client, `provider` das Relay, `task_id` ist `relay`, `subtask_id` benennt den Zeitraum (`<netz>/<startzeit>`), `finished_at` ist sein Ende, `status` ist `ok`; Tokens und Digest bleiben leer. Quittungen ohne diese Felder werden genau wie bisher signiert, ältere Knoten prüfen Auftragsquittungen also weiter. Über `/swarmainet/relay-receipt/0.1` schickt der Client `{"receipt": …}`, signiert als Koordinator; das Relay antwortet mit `{"receipt": …}` samt seiner Signatur oder mit `{"error": "…"}`.

## 5. Ablauf eines Teilauftrags

```
Koordinator                         Anbieter
  TASK_PROPOSE  ───────────────────▶  prüft Freigabeklasse, Vertrauen, Deadline, Tiefe, REM
               ◀───────────────────  TASK_ACCEPT (Lease) | TASK_REJECT
               ◀───────────────────  TASK_PROGRESS*
               ◀───────────────────  TASK_RESULT | TASK_CANCEL
  TASK_RECEIPT (signiert) ─────────▶ prüft, zeichnet gegen
               ◀───────────────────  TASK_RECEIPT (beidseitig)
```

Die Zusage (`lease_expiry`) läuft bis zur Deadline des Teilauftrags, für andere Peers höchstens 5 Minuten, für vertraute Peers höchstens 30 Minuten (langsame Reasoning-Modelle, `decompose`); ohne Deadline 5 Minuten. Bricht der Koordinator ab, sendet er `TASK_CANCEL` und setzt den Stream zurück; der Anbieter bricht die Inferenz ab. Endet der Stream vor dem Ergebnis, gilt der Teilauftrag als abgebrochen.

## 6. Zustände

`CREATED → DISCOVERING → OFFERED → ACCEPTED → RUNNING → REVIEWING → COMPLETED`;
`OFFERED → REJECTED`; aus jedem nicht terminalen Zustand `CANCELLED`, `EXPIRED`, `FAILED`.
Ein Übergang in denselben Zustand ist erlaubt (idempotente Wiederholung).

## 7. Annahmeregeln des Anbieters (Phase 1)

| Freigabeklasse | vertrauter Peer | sonstiger Peer |
|---|---|---|
| `local` | ablehnen | ablehnen |
| `trusted` | annehmen* | ablehnen |
| `reduced` | annehmen* | nur mit `accept_public_tasks: true`*, vom Koordinator minimiert und pseudonymisiert ([Freigabeklassen](privacy-classes.md), Regel 9) |
| `public` | annehmen* | nur mit `accept_public_tasks: true`* |

\* sofern der Ressourcenmanager zustimmt. Lehnt er wegen fehlender Kapazität ab (`keine kapazität`), greift das Ratenlimit (`busy`) oder hat der Auftraggeber seinen Kredit ausgeschöpft (`kredit ausgeschöpft`, [Kredit](credit.md) § 4), versucht der Koordinator es mit anderen Kandidaten und wartet, wenn alle ausgelastet sind, mit wachsendem Abstand (1 s bis 8 s, höchstens 2 Minuten bzw. bis zur Deadline) erneut. Dasselbe gilt höchstens 30 Sekunden lang, wenn jeder Kandidat nur ausgelastet oder vorübergehend nicht verfügbar war: nicht erreichbar, Verbindung während des Teilauftrags verloren oder Abbruch des Anbieters, weil sein Backend scheiterte oder sein Ressourcenmanager den Slot brauchte (`abbruch durch anbieter`, [eigene Geräte](own-devices.md) § 3); ein Knoten, der neu startet, ist oft nach Sekunden zurück. Andere Absagen und Fehler sind endgültig. Vertraut ist ein Peer, dessen Schlüssel unter `trusted_peers` steht, jeder Teilnehmer eines privaten Schwarms (PSK) oder ein zugelassener Peer mit Rolle `member` oder `issuer` in einem [Mitgliedsnetz](membership.md).
