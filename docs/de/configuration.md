# Konfiguration

[English](../configuration.md) · **Deutsch**

Die Konfiguration liegt in `~/.swarmainet/config.yaml` (anlegen mit `swarmainet init`, andere Datei mit `-config PFAD`). Ein vollständiges, kommentiertes Beispiel mit allen Abschnitten ist [`config.example.yaml`](../../config.example.yaml):

| Abschnitt | Inhalt |
|---|---|
| `node` | Adressen, Gateway, Netz, Vertrauen, Erreichbarkeit (Tabelle unten) |
| `backends` | Inferenz-Server und ihre Modelle: `family`, `skills` ([Namen](#fähigkeiten-eines-modells-skills)), `context`, `strength` (1–10), `strengths` (abweichende Stärke je Fähigkeit oder Bereich, z. B. `{code: 8, code.csharp: 5}`; die genaueste Angabe gilt, sonst `strength`); ein Modell mit Fachgebiet bekommt z. B. `skills: [general, domain.finance]`, `tools`, `vision` (versteht Bilder), `offer`; `timeout_s`: Zeitgrenze eines einzelnen Aufrufs dieses Backends (Standard 600), mehr für langsame Reasoning-Modelle; `preloaded: true` für Server, die ihre Modelle dauerhaft geladen halten (z. B. vLLM), damit die RAM-Reserve Aufträge an sie nicht blockiert; Modelle, die nur transkribieren (`audio.transcribe`), Bilder erzeugen (`image.generate`) Embeddings berechnen (`retrieval.embed`), Dokumente bewerten (`retrieval.rerank`) oder Text erkennen (`vision.ocr`), tragen nur diese Fähigkeit; `ocr_prompt`: Anweisung, die mit dem Bild an ein OCR-Modell geht (DeepSeek-OCR braucht `Free OCR.`); Sprachmodelle (`audio.speech`) tragen `voices`, ihre Stimmen mit der Standardstimme zuerst, und optional `speech_language: true` für Server, die das Feld `language` annehmen (vLLM-Omni) ([Nutzung](usage.md#sprachausgabe)) |
| `remote` | Fernzugriff auf die OpenAI-API aus dem lokalen Netz (standardmäßig aus): `enabled`, `listen` (private Adressen mit Port oder `private:PORT` für alle privaten Adressen des Rechners). Nur `/v1`, nur mit Schlüssel je Client (`swarmainet client add NAME`); die Verwaltung bleibt auf `node.gateway`. Nur mit einem einzigen Schwarmnetz (`node.networks` leer). Optional TLS: `tls` `off` (Standard), `auto` (eigene Zertifizierungsstelle `remote-ca.pem` im Datenverzeichnis) oder `files` mit `tls_cert` und `tls_key`. ([Fernzugriff](../../spec/de/remote-access.md)) |
| `resources` | Ressourcenmanager: parallele Aufträge (`hardware.max_parallel_jobs`, Standard 1; auch Aufträge der eigenen anderen Geräte zählen als fremd, siehe [Netzarten](networks.md#eigene-geräte-zählen-als-fremd), verdrängen aber mit `prioritize_own_devices`, Standard `true`, die anderer; über mehrere Instanzen auf einem Rechner hinweg mit `yield_lock`, einer gemeinsamen Datei, und `yield: true` in der Instanz, die weicht), GPU-Grenzen, Temperatur, RAM-Reserve (`ram_reserve_gib`, Standard 16, `swarmainet setup` setzt ein Viertel des Arbeitsspeichers, 2 bis 16; nicht für Backends mit `preloaded` und Server auf anderen Rechnern), zusätzlicher Grafikspeicher und zusätzliche GPU-Leistung durch Fremdaufträge (`vram_budget_gib`, `extra_power_max_w`, Standard 0 = aus; darüber werden Fremdaufträge abgebrochen und ähnliche eine Stunde lang abgelehnt; nur mit `nvidia-smi` messbar), Zeitfenster, GPU-Minuten pro Tag (`schedule.gpu_minutes_per_day`, 0 = keine Grenze; die Zeit laufender Aufträge zählt mit, parallele Aufträge zählen jeweils voll; ist die Grenze erreicht, nimmt der Knoten keine neuen Fremdaufträge an, laufende rechnen zu Ende), Energie (PV-Überschuss, Strompreis über Home Assistant) |
| `tasks` | Standardmuster, Standard-Freigabeklasse, Token-Grenze `max_tokens` (Standard 8192, gilt, wenn eine Anfrage keine nennt; der Anbieter senkt sie auf den `context` des Modells), Fristen (`deadline_s`, Standard 300; `decompose_deadline_s` für das Muster `decompose`, bei dem Planer, Teilaufgaben und Synthese nacheinander laufen, Standard 900; `job_deadline_s` für [asynchrone Aufträge](usage.md#asynchrone-aufträge), Standard 3600), Teilaufträge; `pseudonymize_terms`: eigene Begriffe (Namen, Projekte, Kunden), die bei `reduced` für fremde Knoten immer ersetzt werden ([Nutzung](usage.md#optionale-header)); `image_ocr`: Bilder im Chat zuerst von einem OCR-Modell lesen lassen, `fallback` (Vorgabe: nur, wenn kein Modell, das die Anfrage nehmen darf, Bilder versteht), `always` (Text zusätzlich zum Bild) oder `never` ([Nutzung](usage.md#texterkennung-ocr)); `speech_voices`: Stimmennamen, die Anwendungen schicken, Stimmen der eigenen Sprachmodelle zugeordnet, etwa `{alloy: vivian}` ([Nutzung](usage.md#sprachausgabe)); `first_token_timeout_s`: wie lange ein Schritt auf das erste Token eines Anbieters wartet, bevor derselbe Teilauftrag zusätzlich an den nächsten Kandidaten geht, solange für diesen Anbieter weniger als 5 Messwerte vorliegen; sie überdauern einen Neustart (Vorgabe 20, 0 = aus; [Kooperation](../../spec/de/cooperation.md) § 4.4) |
| `cooperation` | Wie das Muster gewählt wird, wenn eine Anfrage keines nennt (Tabelle unten) |
| `credit` | Gegenseitiger Kredit: Konten je Peer aus den Quittungen und die Kreditgrenze für fremde Peers (Tabelle unten) |
| `feedback` | Rückmeldungen aus dem Alltag für die gelernte Auswahl ([Kooperation](../../spec/de/cooperation.md) § 2.6): `regenerate` (Standard `true`): Kommt dieselbe Unterhaltung binnen 10 Minuten noch einmal, wie bei „Neu generieren“ in Open WebUI, gilt die vorige Antwort als schlecht; `openwebui`: die Bewertungen (Daumen) aus Open WebUI lesen, mit `url`, `api_key_file` (Datei mit dem API-Schlüssel eines Admin-Kontos) und `interval_s` (Standard 60) ([Nutzung](usage.md#rückmeldungen-und-kompetenzprofil)) |

Geheimnisse gehören nicht in die Datei: Der Home-Assistant-Token kommt aus einer Umgebungsvariablen (`token_env`), Netzschlüssel stehen in eigenen Dateien mit Rechten 0600.

## Fähigkeiten eines Modells (`skills`)

`skills` gibt an, wofür ein Modell geeignet ist. Fehlt die Angabe, gilt `general`. Die Namen:

| Fähigkeit | Wofür |
|---|---|
| `general` | alles ohne besondere Art; Rückfall für Code, Mathe und Fachgebiete |
| `code` | Programmieren in jeder Sprache |
| `code.<sprache>` | eine Sprache. In Anfragen erkannt werden: `python`, `go`, `cpp`, `c`, `csharp`, `rust`, `java`, `javascript`, `typescript`, `kotlin`, `swift`, `php`, `ruby`, `shell`, `sql` |
| `code.review` | Code prüfen. Wird nie von selbst erkannt, sondern gilt, wenn eine Anfrage sie nennt oder der Planer von `decompose` sie wählt |
| `reasoning.math` | Mathe und Rechnen |
| `domain.<gebiet>` | ein Fachgebiet: `domain.finance`, `domain.law`, `domain.medicine`, `domain.engineering`, `domain.science`. Eigene Namen sind möglich, werden aber nicht von selbst erkannt ([Fachgebiete](../../spec/de/domains.md)) |
| `audio.transcribe`, `audio.speech`, `image.generate`, `retrieval.embed`, `retrieval.rerank`, `vision.ocr` | Sonderfähigkeiten: nur für Modelle, die nichts anderes tun ([Nutzung](usage.md)) |

Wie gut ein Modell zu einer Anfrage passt:

| Angabe beim Modell | Anfrage `code.python` | Anfrage `code` (keine Sprache erkannt) | Anfrage `domain.law` |
|---|---|---|---|
| `code.python` | genau | verwandt | – |
| `code` | verwandt | genau | – |
| `code.go` | verwandt | verwandt | – |
| `domain.law` | – | – | genau |
| `domain.finance` | – | – | – |
| `general` | Rückfall | Rückfall | Rückfall |

- Modelle, die nicht passen, kommen nur infrage, wenn keines passt. Unter den passenden zählen auch Stärke und gemessene Ergebnisse.
- Für Programmieren allgemein genügt `code`: `skills: [general, code]`. Sprachen zusätzlich nennen, wenn das Modell sie besonders gut beherrscht: `skills: [general, code, code.python]`.
- **Platzhalter gibt es nicht:** `code` schreiben, nicht `code.*`. Die Namen in `skills` werden nicht geprüft, ein Tippfehler wie `domain.laws` wird also nicht gemeldet.
- `domain` allein passt zu keinem Fachgebiet; immer das Gebiet nennen.
- `strengths` nimmt dieselben Namen; die genaueste Angabe gilt. Mit `strengths: {code: 7, code.go: 4}` gilt 7 für alles Programmieren und 4 für Go.
- Diese Namen beschreiben das **Modell**. Welche Fähigkeit eine Anfrage bekommt, entscheidet ihr Text ([Kooperation](../../spec/de/cooperation.md) § 3.4) oder der Header `X-SwarmAiNet-Skill` ([Nutzung](usage.md#optionale-header)).

## Wahl des Musters (`cooperation.…`)

| Schlüssel | Standard | Bedeutung |
|---|---|---|
| `selection` | `bandit` | `bandit`: Der Knoten besetzt Ersteller und Prüfer nach seinem Kompetenzprofil und wählt das Muster je Aufgabenkategorie, sobald er dort genug Rückmeldungen hat (`min_feedback`), vorher gilt `tasks.pattern` ([Kooperation](../../spec/de/cooperation.md) § 3, § 3.5); `rules`: immer `tasks.pattern`, keine Kanarien (Verhalten bis 0.22); bei `decompose` werden nur Teile abgegeben, die ein anderes Modell nachweislich besser kann oder die dem planenden Modell fehlen (§ 6.3). Eine Anfrage mit `swarmainet/<muster>` bekommt immer dieses Muster |
| `router_agent` | leer | Agent-ID eines kleinen Modells, z. B. `ollama/llama3.1:8b`, das Anfragen einordnet (Code, Mathe, allgemein; mit einem Fachmodell auch das Fachgebiet), die die Stichwortregeln nicht erkennen. Nur eigene Modelle oder die vertrauter Peers; antwortet es nicht binnen 2 s, gelten die Regeln. Das Modell sollte dauerhaft geladen bleiben: Hält der Server nur ein Modell zugleich, verdrängen sich Router und antwortendes Modell ständig (bei Ollama `OLLAMA_MAX_LOADED_MODELS` ab 2) ([Kooperation](../../spec/de/cooperation.md) § 3.4) |
| `coordinate_for_others` | `false` | [asynchrone Aufträge](usage.md#asynchrone-aufträge) vertrauter Peers koordinieren und ihre Prüfpunkte als Ersatzkoordinator halten; dieser Knoten sieht deren Aufträge dann im Klartext |
| `min_feedback` | `20` | Gewichtete Rückmeldungen zu Endergebnissen je Kategorie (objektiv 1, Nutzer ¼), bevor der Bandit dort das Muster wählt und erkundet; Rückmeldungen kommen aus `POST /v1/feedback`, Prüffällen und den Signalen unter `feedback` ([Kooperation](../../spec/de/cooperation.md) § 3.5) |
| `exploration` | `0.05` | Anteil zufälliger Wahl unter den besetzbaren Mustern (0 bis 0,5), nur in Kategorien mit genug Rückmeldungen |
| `canary_rate` | `0.05` | Mit `bandit`: Anteil der Teilaufträge je Agent, denen eine Kanarienaufgabe mit bekannter Lösung folgt, nur an eigene und vertraute Agenten; `0` schaltet Kanarien ab ([Kooperation](../../spec/de/cooperation.md) § 2.3) |
| `canary_newcomer_rate` | `0.2` | Dasselbe für Agenten in der Neulingsphase |
| `canary_timeout_s` | `180` | Wie lange eine Kanarie in Sekunden dauern darf; danach gibt sie kein Signal. Modelle, die lange nachdenken, brauchen eventuell mehr |
| `targets` | code 0,9, math 0,95, sonst 0,85 | Sollwerte je Kategorie, z. B. `code: { quality: 0.9, cascade_error: 0.05 }`. Mit `bandit` halten Regler die Erfolgsquote bei `quality` (über einen Mindestaufwand) und die Fehlerquote der günstigen Stufe der Kaskade bei `cascade_error` (Standard 0,05, über die Schwelle `θ`) ([Kooperation](../../spec/de/cooperation.md) § 4.2); `latency_p90_s` (Sekunden, z. B. `general: { latency_p90_s: 20 }`) schaltet den Latenz-Regler für die Kategorie ein: Er hält die p90-Antwortzeit nahe diesem Wert, indem Prüfer, Synthese und Planer ohne Nachdenken antworten und, wenn das nicht reicht, der Aufwand begrenzt wird; der Qualitäts-Sollwert geht immer vor ([Kooperation](../../spec/de/cooperation.md) § 4.3). `quality` darf fehlen; dann gilt die Vorgabe |

## Gegenseitiger Kredit (`credit.…`)

Konten je Peer aus den signierten Quittungen ([Kredit](../../spec/de/credit.md)), angezeigt unter `GET /api/credit` und in der Weboberfläche. Ein fremder Peer, der für diesen Knoten noch nichts geleistet hat oder dessen Stand bis an seine Kreditgrenze gefallen ist, bekommt nur über Unchoking Arbeit; der Teilauftrag wird mit `kredit ausgeschöpft` abgelehnt, was sein Koordinator wie einen ausgelasteten Anbieter behandelt. Vertraute Peers, Teilnehmer eines privaten Netzes und Mitglieder eines Mitgliedsnetzes werden nie abgelehnt.

| Schlüssel | Standard | Bedeutung |
|---|---|---|
| `enforce` | `true` | Kreditgrenze anwenden; `false`: Konten nur anzeigen |
| `half_life_d` | `90` | Nach so vielen Tagen zählt Arbeit nur noch halb; `0`: kein Verblassen |
| `newcomer_units` | `20` | Vorschuss eines Peers, der etwas geleistet hat: seine Grenze liegt so viel über dem Doppelten seiner Leistung; eine Einheit sind 1000 erzeugte Tokens, gelesene zählen ein Viertel |
| `growth` | `2` | Zusätzlicher Kredit je Einheit, die der Peer geleistet hat |
| `max_units` | `2000` | Höchste Kreditgrenze |
| `unchoke_share` | `0.1` | Anteil der Slot-Zeit (`resources.hardware.max_parallel_jobs`), den sich Peers, die noch nichts geleistet haben, und Peers jenseits ihrer Grenze teilen; zugleich höchstens dieser Anteil der Slots (aufgerundet, mindestens einer), je Peer ein Teilauftrag; `0`: solche Peers bekommen keine Arbeit |
| `members` | `false` | Die Grenze auch für Mitglieder eines Mitgliedsnetzes anwenden (große Gruppen) |
| `receipt_retention_d` | `0` | So viele Tage bleiben Quittungen gespeichert; `0`: acht Halbwertszeiten (720 Tage bei `half_life_d` 90), ohne Verblassen ohne Altersgrenze |
| `max_receipts` | `100000` | Höchstens so viele Quittungen; darüber fallen die ältesten weg; `0`: unbegrenzt |

## Netz-Schlüssel (`node.…`)

| Schlüssel | Standard | Bedeutung |
|---|---|---|
| `listen` | 4711 TCP/QUIC, IPv4 und IPv6 | Listen-Adressen; `[]` heißt nur ausgehend, erreichbar über Relays |
| `gateway` | `127.0.0.1:7711` | OpenAI-API und Status-Seite, nur localhost |
| `network_id` | `swarmainet` | Netz-Kennung; `swarmainet` ist das offene Netz |
| `network_key_file` | – | Schlüsseldatei eines privaten Netzes (PSK) |
| `membership` | – | macht ein Netz zum Mitgliedsnetz: `root`, optional `cert_file` |
| `mdns` | `true` | andere Knoten im LAN automatisch finden |
| `static_peers` | `[]` | dauerhaft verbundene Adressen |
| `bootstrap` | `[]` | Einstiegsadressen, angewählt, solange der Knoten keine Peers, keine DHT-Partner oder hinter NAT keinen Relay-Platz hat (`join` trägt sie ein) |
| `trackers` | `[]` | HTTPS-Adressbriefkästen |
| `trusted_peers` | `[]` | Peer-IDs, denen vertrauliche Aufträge und alle Werkzeuge zugehen dürfen. Im offenen Netz gelten sie auch als eigene Geräte: Ihre Aufträge verdrängen hier die von Fremden (`resources.prioritize_own_devices`), auch wenn es der Eintrag eines Freundes ist |
| `provide` | `false` | eigene Modelle im Netz anbieten |
| `allowed_tools` | PSK alle, sonst keine | Werkzeuge, die Modelle dieses Netzes sehen dürfen |
| `pex` | `true` | Peer-Austausch mit verbundenen Knoten |
| `relay_service` | `auto` | Verbindungen anderer weiterleiten: `auto` im offenen Netz bei öffentlicher Erreichbarkeit, `true` immer (Helfer), `false` nie |
| `relay_limits` | – | Grenzen des Relays: `reservations`, `circuits_per_peer`, `data_mib`, `duration_s`; je weitergeleitete Verbindung standardmäßig 8 MiB und 10 Minuten. Helfer eines privaten Netzes, die Aufnahmen oder lange Antworten für Mitglieder unterwegs tragen, brauchen mehr, z. B. `{data_mib: 64, duration_s: 1800}` (`deploy/vps/private.yaml`) |
| `helper` | `false` | nur Netz tragen (Relay, DHT-Server), keine Modelle, keine Aufträge |
| `dht_server` | `auto` | `auto`: offenes Netz bei öffentlicher Erreichbarkeit, privat mit eigener Listen-Adresse oder als Relay; `true`/`false` erzwingen |
| `dns_seeds` | offen: `seed.ai-swarms.net` | Domains mit `_dnsaddr`-Einträgen für den Einstieg; `[none]` schaltet ab. Gilt auch für die Netze unter `networks`, soweit sie keine eigenen angeben; Mitgliedsnetze nutzen keine |
| `announce` | `[]` | zusätzlich bekannt gegebene Adressen ohne `/p2p`, z. B. `/dns4/swarm.example.de/tcp/4711` hinter einer Portfreigabe |
| `announce_private` | `false` | interne Adressen auch im offenen Netz veröffentlichen (nur Testnetze) |
| `port_mapping` | `false` | Portfreigabe per UPnP/NAT-PMP beim Router anfordern; Status unter `networks[].port_mapping` |
| `networks` | – | weitere Netze, je mit eigenem Port und `identity: separate` (Standard) oder `shared`; siehe [Netzarten](networks.md#mehrere-netze-gleichzeitig) |

## Dateien unter `~/.swarmainet/`

| Datei | Inhalt |
|---|---|
| `config.yaml` | Konfiguration |
| `identity.key` | privater Schlüssel des Knotens, bestimmt die Peer-ID |
| `*.key` | Netzschlüssel privater Netze |
| `peers-<network_id>.json` | zuletzt erfolgreich verbundene Peers |
| `jobs.json` | asynchrone Aufträge und ihre Antworten, 24 Stunden lang |
| `profile.json` | Kompetenzprofil der Agenten (siehe [Nutzung](usage.md#rückmeldungen-und-kompetenzprofil)) |
| `gateway.token` | Token des laufenden Knotens für ändernde Verwaltungsanfragen (Pause, Fortsetzen, Stopp, Verbinden, Ping); bei jedem Start neu, siehe [Einstellungen in der Weboberfläche](../../spec/de/settings.md) § 6 |
| Dateien je Mitgliedsnetz | Zertifikat, Sperrlisten, beim Aussteller dessen Schlüssel und das Register offener Einladungen |

Schlüsseldateien nie weitergeben und nicht in ein Repository legen. Wer `identity.key` hat, tritt unter Ihrer Peer-ID auf.
