# Sprachausgabe (Text zu Sprache) über den Schwarm (Phase 4)

[English](../speech.md) · **Deutsch**

Stand: **umgesetzt** am 16.12.2026; Abnahme mit einem Sprachmodell auf zwei Anbietern erfüllt; in Open WebUI am 18.12.2026 getestet, dieselbe Stimme bei zwei verschiedenen Modellen am 27.12.2026 (§ 8); Messungen in § 7; Diskussion: [Issue #9](https://github.com/rainer-sharp/Ai-Swarms.net/issues/9).

Sprachausgabe liest Text vor: Antworten in Open WebUI, Benachrichtigungen, einen Sprachassistenten. Sprachmodelle wie Qwen3-TTS, Kokoro oder Piper können nicht chatten: Sie machen aus Text Audio und sonst nichts. Im Schwarm sind sie ein Werkzeugknoten, wie Transkriptions-, OCR-, Embedding- und Reranking-Modelle. Zusammen mit der Transkription (`/v1/audio/transcriptions`) ergibt das einen Sprachassistenten, dessen Teile auf verschiedenen Rechnern laufen dürfen: einer hört, einer denkt, einer spricht.

**Ziele**

1. `POST /v1/audio/speech` im Format der OpenAI-Sprach-API, damit Open WebUI und andere Anwendungen Text über den Schwarm vorlesen lassen können.
2. **Dieselbe Stimme** für alles, was zusammengehört: alle Teile eines langen Textes und die Sätze einer Antwort, die Open WebUI einzeln schickt.
3. Lange Texte werden geteilt und parallel gesprochen, damit sie früher fertig sind als bei einem Anbieter.

Anders als bei OCR ist das Modell nicht beliebig austauschbar: Ein anderes Modell spricht mit einer anderen Stimme. Anders als bei Embeddings geht nichts kaputt, wenn es einmal wechselt; es klingt nur falsch. Der Schwarm wählt das Modell deshalb selbst, hält eine einmal getroffene Wahl aber fest (§ 4).

## 1. Fähigkeit und Agenten

1. Sprachagenten tragen die Fähigkeit `audio.speech`. Sie ist eine Sonderfähigkeit wie `audio.transcribe`: Ein Agent, der nur `audio.speech` hat, bekommt keine Chat-Aufträge.
2. In der Knotenkonfiguration: `skills: [audio.speech]` und `voices`, die Stimmen des Modells; die erste ist seine Standardstimme. Einen einheitlichen Weg, einen Server nach seinen Stimmen zu fragen, gibt es nicht (vLLM-Omni hat `GET /v1/audio/voices`, Speaches `GET /v1/audio/speech/voices`, OpenAI keinen); deshalb werden sie aufgezählt. Optional `speech_language: true` für Server, die ein Feld `language` annehmen (vLLM-Omni); dann setzt es der Anbieter (§ 2).
3. Der Client KANN ein Modell nennen (`model`); dann werden nur Agenten mit diesem Namen genutzt, und ein unbekannter Name ergibt 404 mit den verfügbaren Namen. Die Namen der OpenAI-Modelle (`tts-1`, `tts-1-hd`, `gpt-4o-mini-tts`), `swarmainet` und ein leeres Feld lassen den Schwarm wählen: Open WebUI schickt standardmäßig `tts-1` (§ 7).
4. Kein Fingerabdruck: Dasselbe Modell mit derselben Stimme klingt bei jedem Anbieter gleich; ein anderes Modell klingt anders, spricht den Text aber richtig.

## 2. Anfrage und Antwort

- **Anfrage** wie in der OpenAI-API: `input` (höchstens 4.096 Zeichen, wie bei OpenAI), `model` (§ 1.3), `voice`, optional `response_format` (`mp3`, `opus`, `aac`, `flac`, `wav`, `pcm`; Standard `mp3` wie bei OpenAI, nicht `wav` wie bei vLLM-Omni: ein Siebtel der Größe, § 7), `speed` (0,25 bis 4,0) und `instructions` (Sprechweise, etwa „ruhig und freundlich“; wird weitergegeben, Server, die es nicht kennen, übergehen es). Andere Felder werden übergangen.
- **Stimme:** Eine Stimme, die das gewählte Modell anbietet, wird so genommen. Jeder andere Name, auch die OpenAI-Stimmen (`alloy`, `nova`, …), die Open WebUI standardmäßig schickt, bekommt statt eines Fehlers die Standardstimme des Modells (vLLM-Omni beantwortet `alloy` mit 400, § 7). Optional ordnet der anfragende Knoten Namen Stimmen zu (`tasks.speech_voices`, etwa `{alloy: vivian, onyx: ryan}`).
- **Sprache:** Mit `speech_language: true` schickt der Anbieter `language` (`German`, `English`, sonst `Auto`), erkannt aus dem Text wie bei der Sprache der Antworten. Mit `Auto` sprachen drei von zehn Stimmen von Qwen3-TTS einen deutschen Testsatz weniger deutlich (§ 7).
- **Antwort:** das Audio selbst mit passendem `Content-Type` (`audio/mpeg`, `audio/ogg`, `audio/aac`, `audio/flac`, `audio/wav`, `audio/pcm`; PCM als 16 Bit mono mit der Abtastrate des Modells in `X-SwarmAiNet-Sample-Rate`). Weil der Inhalt binär ist, stehen die Angaben, die andere Endpunkte in `swarmainet` liefern, in Kopfzeilen: `X-SwarmAiNet-Task-Id`, `X-SwarmAiNet-Model`, `X-SwarmAiNet-Voice`, `X-SwarmAiNet-Parts` und `X-SwarmAiNet-Agents` (die beteiligten Agenten, durch Kommas getrennt, jeder als `agent@peer` mit den letzten acht Zeichen der Peer-ID, weil Anbieter desselben Modells oft dieselbe Agent-ID tragen).
- **Fehler:** 400 bei leerem Text, mehr als 4.096 Zeichen oder unbekanntem Format; 404 bei unbekanntem Modell; 501 bei einem langen Text in `opus`, `aac` oder `flac` auf einem Knoten ohne `ffmpeg` (§ 3); 503, wenn kein Sprachagent erreichbar ist oder alle Anbieter des Modells scheitern, etwa weil ihr Sprachserver nicht läuft, mit dem Grund in der Meldung; 502 bei anderen Fehlern, etwa Teilen, die sich nicht zusammenfügen lassen.

## 3. Teilen und Verteilen

- **Teile von höchstens 600 Zeichen**, geteilt am Satzende (`.`, `!`, `?`, `;`, Zeilenumbruch); ein längerer Satz an einem Komma, sonst an einem Leerzeichen. 600 Zeichen ergeben etwa 45 bis 50 Sekunden Sprache, als WAV etwa 2,3 MB, unter der Grenze eines Teilauftrags (2,75 MiB), und weit weg von der Länge, bei der Qwen3-TTS abbricht: Mit 3.425 Zeichen in einer Anfrage sprach es nur 295 von 522 Wörtern (§ 7).
- **Alle Teile einer Anfrage gehen an Agenten desselben Modells mit derselben Stimme** (§ 4), verteilt nach demselben Buch wie OCR-Seiten und Embeddings ([Retrieval](retrieval.md) § 2): freie Plätze und Sekunden je Zeichen über alle Anfragen hinweg, eigene Agenten zuerst, am Ende eine zweite Ausführung eines langsamen Teils, wenn Anbieter frei sind. 1.712 Zeichen in drei Teilen gleichzeitig brauchten 21,6 s statt 65,8 s am Stück (§ 7).
- **Fällt ein Anbieter aus**, geht sein Teil an einen anderen Agenten desselben Modells. Gibt es keinen, scheitert die ganze Anfrage: Ein vorgelesener Text mit einer Lücke ist schlechter als ein Fehler. Ein anderes Modell wird für einen einzelnen Teil nie genommen.
- **Zusammenfügen:** `pcm` wird einfach aneinandergehängt; `wav` ohne die Köpfe der Teile aneinandergehängt und mit einem neuen Kopf versehen; `mp3`-Frames werden aneinandergehängt und, wenn `ffmpeg` da ist, einmal in eine neue Datei kopiert (`-c copy`), weil sonst die Länge im Kopf des ersten Teils falsch ist (§ 7: angezeigt 120,5 s statt 137,4 s; die Wiedergabe war richtig). Für `opus`, `aac` und `flac` werden die Teile als `wav` angefordert und einmal mit `ffmpeg` kodiert; ohne `ffmpeg` ergibt ein Text aus mehr als einem Teil in diesen Formaten 501.
- **Abgeschnitten:** Ein Anbieter, dessen Backend eine abgeschnittene Antwort meldet (`x-audio-truncated: true` bei vLLM-Omni), wertet den Teil als gescheitert. Bei 600 Zeichen sollte das nicht vorkommen.
- **Frist:** `tasks.deadline_s` für den ersten Teil und 30 s mehr für jeden weiteren.

## 4. Dieselbe Stimme

Open WebUI schickt eine Antwort nicht im Ganzen, sondern Satz für Satz (*Response splitting* nach Satzzeichen), jeden Satz in einer eigenen Anfrage. Wählte der Schwarm das Modell jedes Mal neu, könnte die Stimme mitten in einer Antwort wechseln, sobald zwei verschiedene Sprachmodelle verfügbar sind.

1. Der anfragende Knoten merkt sich je angefragtem Stimmennamen (`voice`, nach `tasks.speech_voices`), welches Modell und welche Stimme er zuletzt gewählt hat. Solange ein Agent dieses Modells erreichbar ist, bleibt er dabei; eine Stunde nach der letzten Nutzung wählt er neu.
2. Die erste Wahl bevorzugt eigene Agenten, dann vertraute, dann das Modell mit den meisten Anbietern; bei gleicher Lage fällt sie nach jedem Start gleich aus.
3. Ist das Modell nicht mehr erreichbar, wählt der Knoten ein anderes und sagt das einmal im Log; die Stimme wechselt dann, weil es nicht anders geht.
4. Ein genanntes Modell (§ 1.3) braucht kein Gedächtnis: Es wird genommen, wie genannt.

Dasselbe Modell mit demselben Stimmennamen ist bei jedem Anbieter derselbe Sprecher: Die Stimmen von Qwen3-TTS (CustomVoice) sind im Modell festgelegt. Von Satz zu Satz schwankt der Klang aber: Sprechmelodie, Lautstärke und hörbar auch die Klangfarbe ändern sich von Anfrage zu Anfrage (derselbe Satz dauerte 24,6 bis 29,4 s, § 7; in Open WebUI wechselten Stimme und Lautstärke innerhalb einer Antwort, § 8). Ein fester `seed` hilft nicht: Er macht denselben Satz Byte für Byte wiederholbar, verschiedene Sätze schwanken aber genauso (Lautheit 3,3 bis 4,0 dB von Satz zu Satz, mit und ohne `seed`). Der Knoten schickt deshalb keinen `seed` und gleicht die Lautstärke nicht an; ein gleichmäßiger Klang innerhalb einer Antwort braucht die ganze Antwort in einer Anfrage oder ein Modell, das ihn hält.

## 5. Datenschutz und Protokoll

- **Freigabeklasse wie bei Chat-Text, `reduced` zählt als `trusted`.** Anders als bei Transkription und OCR verlässt keine Stimme, keine Aufnahme und kein Foto den Knoten, sondern nur Text, derselbe Text, den eine Chat-Anfrage enthielte. `public` ist deshalb erlaubt, wenn die Anfrage oder `tasks.privacy_class` es sagt; der Standard `trusted` hält alles auf eigenen und vertrauten Geräten. `reduced` lässt sich nicht anwenden: Ein Platzhalter wie `[PERSON_1]` würde vorgelesen. Das weicht vom Vorschlag in Issue #9 ab (höchstens `trusted`); siehe § 9.
- **Stimmklonen** (eine Referenzaufnahme einer Person, die Aufgabe `Base` von Qwen3-TTS) ist nicht Teil dieses Entwurfs. Kommt es, ist die Aufnahme ein personenbezogenes Datum und geht höchstens an `trusted`, wie bei der Transkription ([Freigabeklassen](privacy-classes.md) Regel 7).
- Neue optionale Felder, kompatibel wie in [Protokoll](protocol-v0.1.md) § 4.2:

| Feld | Inhalt |
|---|---|
| `AgentInfo.voices` | die Stimmen eines Agenten mit `audio.speech`; nur Knoten, die `ProposePayload.speech` verstehen, melden es, und ein Koordinator schickt Sprachaufträge nur an Agenten mit diesem Feld. Ein älterer Knoten, der `audio.speech` als freie Angabe führt, bekommt keine |
| `ProposePayload.speech` | `{"input", "voice", "format", "speed", "instructions", "language"}` statt `messages`; `input` höchstens 1.000 Zeichen |
| `ResultBody.audio` | `{"mime": "…", "data": <base64>}`, bei PCM zusätzlich `sample_rate`; höchstens 2,75 MiB (`MaxAudioBytes`) |

- Ein Anbieter MUSS ablehnen: Sprache an einen Agenten ohne `audio.speech` (`agent spricht nicht`), Chat an einen Agenten, der nur `audio.speech` hat (`agent spricht nur`), eine Stimme, die der Agent nicht anbietet (`stimme unbekannt`), ein leeres `input` oder mehr als 1.000 Zeichen (`text leer oder zu lang`) und einen Auftrag, der `speech` zusammen mit `audio`, `ocr`, `embed`, `rerank` oder `image_gen` trägt (`sprachausgabe mit weiterem auftrag zugleich`). `public` und `reduced` von Fremden wie bei Chat (`accept_public_tasks`). Er schickt den Text an `/audio/speech` seines Backends; eine Antwort über `MaxAudioBytes` gilt als gescheitert. Sprachaufträge werden nicht gestreamt.
- **Kredit:** `prompt_tokens` wie vom Backend gemeldet, sonst Zeichen geteilt durch 4; `completion_tokens` wie vom Backend gemeldet, sonst 12,5 je Sekunde Audio (die Codec-Rate von Qwen3-TTS, § 7).

## 6. Gateway, Fernzugriff und Konfiguration

- `POST /v1/audio/speech` am Gateway und mit Client-Schlüssel an der Fernzugriffsadresse ([Fernzugriff](remote-access.md) § 6).
- Nicht in `GET /v1/models`; Status (`speech_models`, mit Stimmen und Anbietern) und Weboberfläche zeigen sie, wie bei OCR.
- Konfigurationsbeispiel (vLLM-Omni):

```yaml
backends:
  - name: tts
    url: http://127.0.0.1:8091/v1
    models:
      - name: Qwen/Qwen3-TTS-12Hz-1.7B-CustomVoice
        family: qwen3-tts
        skills: [audio.speech]
        voices: [vivian, serena, ryan, aiden, eric, dylan, ono_anna, sohee, uncle_fu]
        speech_language: true
        offer: true
```

- In Open WebUI: *Admin-Einstellungen → Audio*, Text-zu-Sprache-Engine *OpenAI*, API-Basis-URL `http://127.0.0.1:7711/v1` (oder die Fernzugriffsadresse mit Client-Schlüssel), beliebiger Schlüssel, Modell `swarmainet` (oder `tts-1` lassen), Stimme etwa `vivian`, *Response splitting* nach Satzzeichen.

## 7. Messungen

Gemessen am 16.12.2026 mit Qwen3-TTS (`Qwen/Qwen3-TTS-12Hz-1.7B-CustomVoice`) in vLLM-Omni als Docker-Container auf einem GPU-Server (GB10), direkt über das LAN aufgerufen. Testtexte auf Deutsch: ein Satz (54 Zeichen), ein Absatz mit Datum, Betrag und Uhrzeiten (281) und ein Text aus sechs Sätzen (570), wiederholt bis 3.425 Zeichen. Geprüft wurde, ob der Text vollständig gesprochen wird: Das Audio wurde über den Schwarm wieder abgeschrieben (Nemotron Transcribe) und die Wörter verglichen. Das ist eine Prüfung der Funktion, keine Bewertung der Stimmqualität.

| Messung | Ergebnis |
|---|---|
| Tempo | 0,44 bis 0,46 s Rechenzeit je Sekunde Sprache, vom Satz bis 1.712 Zeichen: ein Satz (4,6 s Sprache) in 2,1 s, der Absatz (24 s) in 10,6 s, 1.712 Zeichen (149 s) in 65,8 s |
| Formate (Absatz, 26 s) | `wav` 48 KB/s (auch ohne `response_format`), `mp3` 7,2 KB/s, `opus` 4,4 KB/s, `flac` 27 KB/s, `pcm` 48 KB/s; 24 kHz mono. In 2,75 MiB passen als WAV etwa 60 s, als MP3 etwa 6 min |
| Länge | bis 1.712 Zeichen vollständig gesprochen; 3.425 Zeichen brachen nach 295 von 522 Wörtern ab, nur in der Kopfzeile `x-audio-truncated: true` vermerkt (3.185 Ausgabe-Tokens; das Modell hat einen Kontext von 4.096) |
| Vollständigkeit | Satz und Texte ohne Zahlen: dieselben Wörter beim Wiederabschreiben (Ähnlichkeit 0,97 bis 1,0). Der Absatz mit Zahlen: Datum, Betrag und Uhrzeiten kamen als Ziffern oder falsch zurück („1.234,46 Euro 45“ für „1.234,56 Euro ist noch offen“); ob das Sprechen oder die Abschrift danebenlag, ließ sich nicht trennen |
| Stimmen und Sprache | alle 10 Stimmen sprachen einen deutschen Testsatz mit `language: German` vollständig; mit `Auto` waren drei weniger deutlich (Ähnlichkeit 0,81, 0,91, 0,94). Stimmen: `aiden`, `default`, `dylan`, `eric`, `ono_anna`, `ryan`, `serena`, `sohee`, `uncle_fu`, `vivian` |
| Wiederholbarkeit | ohne `seed` klingt derselbe Satz jedes Mal anders (4,24 und 4,40 s; der Absatz zwischen 24,6 und 29,4 s); mit `seed` Byte für Byte gleich |
| Mehrere Anfragen gleichzeitig | 4 Sätze auf einmal 2,3 s, 8 auf einmal 4,5 s, alle richtig |
| Parallele Teile | 1.712 Zeichen als drei Teile gleichzeitig: 21,6 s statt 65,8 s; als MP3 zusammengefügt vollständig (jeder Teil wieder abgeschrieben mit Ähnlichkeit 0,97 bis 0,99) |
| MP3 zusammenfügen | zwei einfach aneinandergehängte Teile spielen richtig; `ffprobe` zeigt für drei Teile 120,5 s statt 137,4 s, bis die Datei einmal mit `ffmpeg -c copy` kopiert ist |
| Streaming | `stream: true` mit `pcm`: etwa 2 s Audio nach 0,95 s, beim Satz wie beim Absatz; ohne Streaming dauerte der Satz 1,8 s und der Absatz 11,4 s |
| Anfragen wie von OpenAI-Clients | `model: tts-1` ergibt 404, `voice: alloy` 400; ohne `model` und `voice` nimmt der Server seinen eigenen Standard. `speed` und `instructions` werden angenommen |

**Folgen für den Entwurf:** Teile von höchstens 600 Zeichen (§ 3), MP3 als Standardformat (§ 2), unbekannte Stimmen und die OpenAI-Namen werden zugeordnet statt abgelehnt (§ 2), `language` setzt der Anbieter (§ 2), und die Wahl des Modells bleibt über Anfragen hinweg bestehen (§ 4).

## 8. Abnahme

**Erfüllt am 16.12.2026 mit einem Sprachmodell**; dieselbe Stimme bei zwei verschiedenen Modellen wurde am 27.12.2026 geprüft (unten). Aufbau: zwei Anbieterknoten auf einer VM, beide mit Qwen3-TTS (`Qwen/Qwen3-TTS-12Hz-1.7B-CustomVoice`) in vLLM-Omni auf **demselben** GPU-Server; der anfragende Knoten auf derselben VM; alle vertrauen einander. Die Vollständigkeit wurde geprüft, indem das Audio über den Schwarm wieder abgeschrieben wurde (Nemotron Transcribe).

| Anforderung | Ergebnis |
|---|---|
| Tests: Sprache nur an Agenten mit `audio.speech` und an Knoten, die `voices` melden, reine Sprachagenten bekommen keinen Chat, unbekannte Stimme vom Anbieter abgelehnt und vom Koordinator zugeordnet, Teilen an Satzenden, Zusammenfügen von `wav`, `pcm`, `mp3`, `opus`, `aac`, `flac`, Ausweichen eines Teils nur innerhalb des Modells, Wahl je Stimmenname gehalten und nach einer Stunde oder ohne das Modell neu getroffen, `reduced` bleibt auf vertrauten Geräten, `public` auch an Fremde, Fernzugriff nur mit Schlüssel | `internal/orchestrator/speech_test.go`, `internal/node/speech_test.go`, `internal/gateway/speech_test.go`, `internal/backend/speech_test.go`, `internal/audio/speech_test.go`, `internal/config`, `internal/remote` |
| Dieselbe Stimme | zwei Sätze, wie Open WebUI sie schickt (`tts-1`, `alloy`): beide vom selben Modell mit der Stimme `vivian`. Mit zwei verschiedenen Modellen: siehe unten |
| Vollständig | 3.825 Zeichen deutscher Text in 8 Teilen: beim Wiederabschreiben 585 und 586 von 586 Wörtern, Ähnlichkeit 0,992 bis 0,997, die Abweichungen einzelne verhörte Wörter („Lastkähnen“) |
| Schneller durch Teilen | 35,9 s mit zwei Anbietern, 37,0 s mit einem, 122,7 s für dieselben 8 Teile direkt nacheinander. **Nicht wie geplant erfüllt (60 % eines Anbieters):** Beide Anbieter teilen sich einen GPU-Server, und schon ein Anbieter spricht vier Teile gleichzeitig. Der Gewinn kommt aus den parallelen Teilen: 29 % der Zeit nacheinander |
| Ausweichen | ein Anbieter 8 s nach Beginn der 3.825 Zeichen gestoppt: alle 8 Teile vom anderen Anbieter desselben Modells, 38,3 s, der Text vollständig (Ähnlichkeit 0,997) |
| Latenz | ein Satz (64 Zeichen) je 20-mal direkt und über den Knoten: 6 ms mehr je Anfrage, nachdem die Länge des Audios herausgerechnet ist, die von Anfrage zu Anfrage um bis zu 1,5 s schwankt |
| Formate | 1.300 Zeichen in 3 Teilen als `wav`, `opus`, `flac` und `pcm` (24 kHz in `X-SwarmAiNet-Sample-Rate`): alle ohne Fehler dekodierbar |
| Fehler | leerer Text und mehr als 4.096 Zeichen 400, unbekanntes Modell 404 mit den verfügbaren Namen, unbekanntes Format 400 |

**Open WebUI (18.12.2026):** Open WebUI 0.14.0 mit der Engine *OpenAI* für Sprache zu Text und Text zu Sprache, beide an der Fernzugriffsadresse eines Knotens mit Client-Schlüssel, Modell `swarmainet`, Stimme `vivian`. Spracheingabe: von Nemotron Transcribe über den Schwarm in 266 ms transkribiert. Vorlesen: eine Antwort mit 1.596 Zeichen als 19 Anfragen, eine je Satz, nacheinander geschickt; alle vom selben Modell mit der Stimme `vivian`, ohne Fehler, 66,6 s Rechenzeit für etwa 150 s Sprache, der erste Satz nach 3,3 s. Gehört: Stimme und Lautstärke wechselten von Satz zu Satz (siehe § 4), und Abkürzungen wie „354 n. Chr.“ wurden schlecht gelesen; das Modell schreibt sie nicht aus (wie bei Zahlen und Beträgen, § 7). Der Sprachmodus braucht im Browser eine sichere Herkunft (HTTPS oder `localhost`) für das Mikrofon.

**Unterwegs (22.12.2026):** Open WebUI neben einem Knoten v0.24.0 auf einem Notebook ([`deploy/openwebui`](../../deploy/openwebui/de/README.md)), in einem fremden WLAN ohne VPN, nur über den Helfer auf einem VPS mit dem Netz zu Hause verbunden: Spracheingabe und Vorlesen funktionierten, ebenso Chat, Bilderzeugung, OCR und Dokumentensuche.

**Zwei verschiedene Sprachmodelle (27.12.2026):** drei Knoten auf einer VM, die einander vertrauen: ein anfragender ohne Modelle, ein Anbieter mit Qwen3-TTS auf dem GPU-Server, einer mit Piper (`speaches-ai/piper-de_DE-thorsten-medium`, Stimme `thorsten`) in Speaches 0.8.3 auf der CPU der VM. Anfragen wie von Open WebUI (`tts-1`, eine je Satz, MP3), alle mit dem Stimmennamen `alloy` außer den Kontrollen. Alle 22 Anfragen gelangen; die Abtastrate jeder Datei (Piper 22,05 kHz, Qwen3-TTS 24 kHz) passte zum Modell im Antwort-Header.

| Schritt | Gesprochen von |
|---|---|
| nur Piper im Netz, 1 Satz | Piper |
| Qwen3-TTS kommt dazu; 6 Sätze nacheinander, 4 gleichzeitig | Piper, alle 10 |
| Kontrolle: neuer Stimmenname | Qwen3-TTS, ohne das Gedächtnis (§ 4) hätte die Stimme also gewechselt |
| Piper gestoppt, 3 Sätze | Qwen3-TTS, ein Wechsel im Log |
| Piper zurück, 1 Satz | Qwen3-TTS |
| Qwen3-TTS gestoppt, 2 Sätze | Piper, ein Wechsel im Log |
| Qwen3-TTS zurück, 3 Sätze | Piper, alle 3 |
| Kontrolle: neuer Stimmenname | Qwen3-TTS |

Nicht getestet: ein Anbieter, der mitten in einem Satz ausfällt, die Stunde, nach der neu gewählt wird (nur Unit-Tests), und dieser Aufbau mit Open WebUI. Piper brauchte ohne GPU etwa 0,1 s je kurzem Satz, Qwen3-TTS 1 bis 2 s.

**Was die Abnahme geändert hat:** `X-SwarmAiNet-Agents` nannte die beiden Anbieter als einen, weil beide dieselbe Agent-ID tragen; jetzt nennt es Agent und Peer (§ 2).

## 9. Offene Fragen

1. **`public` oder höchstens `trusted`?** Issue #9 schlug höchstens `trusted` vor, wie bei der Transkription. Der Entwurf erlaubt `public`, weil nur Text gesendet wird. Dagegen spricht: Ein vorgelesener Text ist oft eine Antwort aus einem privaten Gespräch, und die Anwendung sagt dem Knoten nicht, welche Klasse dieses Gespräch hatte.
2. **Streaming:** der erste Ton nach 0,95 s statt nach dem ganzen Text. Für Open WebUI, das Satz für Satz schickt, macht das kaum etwas aus; für lange Texte und einen Sprachassistenten schon. Die Teile gingen dann der Reihe nach zurück, sobald sie fertig sind (§ 3).
3. **Zahlen, Beträge und Daten:** vor dem Sprechen ausschreiben (etwa mit einem kleinen Sprachmodell) oder dem Sprachmodell überlassen?
4. **OpenAI-Stimmennamen:** `alloy`, `nova`, `onyx` … standardmäßig Stimmen ähnlicher Art zuordnen oder nur per Konfiguration wie in § 2?
5. **Sprache in einer Chat-Anfrage** (eine Antwort als Text und Audio in einer Anfrage, für einen Sprachassistenten ohne Open WebUI): später, wenn es einen Client dafür gibt.
