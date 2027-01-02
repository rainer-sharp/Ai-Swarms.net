# Nutzung

[English](../usage.md) · **Deutsch**

Jeder Knoten stellt auf `http://127.0.0.1:7711` eine OpenAI-kompatible API und eine Status-Seite bereit. Das Gateway lauscht nur auf localhost. Jede Anwendung, die einen OpenAI-Endpunkt kennt, kann den Schwarm nutzen: Open WebUI, eine IDE oder ein Coding-Agent. Als Endpunkt `http://127.0.0.1:7711/v1` eintragen; einen API-Schlüssel braucht das Gateway nicht.

## Modellnamen: Wie der Schwarm arbeitet

Der Modellname wählt das Muster, nach dem die Modelle zusammenarbeiten:

| Modellname | Muster |
|---|---|
| `swarmainet` | Standard aus `tasks.pattern` (Entwurf + Prüfer + Synthese) |
| `swarmainet/single` | bester Spezialist, bei Ausfall der nächste |
| `swarmainet/parallel` | bis zu drei Modelle verschiedener Familien unabhängig, Synthese lokal |
| `swarmainet/draft_verify_synthesize` | Entwurf, Prüfung durch eine andere Familie, Synthese nur bei Mängeln |
| `swarmainet/parallel_verify` | wie `parallel`, danach Prüfung der Synthese durch eine andere Familie, Überarbeitung nur bei Mängeln |
| `swarmainet/cascade` | erst ein günstiges Modell, Prüfung durch eine andere Familie; nur bei Mängeln löst das beste andere Modell neu |
| `swarmainet/decompose` | ein Planer (bevorzugt das eigene Modell) zerlegt eine mehrteilige Aufgabe in Teilaufgaben mit Abhängigkeiten; jede läuft mit eigenem Muster, unabhängige parallel, und eine Synthese führt die Ergebnisse zusammen. Gibt es nichts zu zerlegen, läuft der Auftrag wie mit `tasks.pattern` |

Mit `cooperation.selection: bandit` wählt der Knoten beim Modellnamen `swarmainet` ohne Zusatz das Muster je Aufgabenkategorie nach seinem [Kompetenzprofil](#rückmeldungen-und-kompetenzprofil), statt `tasks.pattern` zu nehmen.

```sh
curl -s http://127.0.0.1:7711/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -H 'X-SwarmAiNet-Privacy: trusted' \
  -d '{"model":"swarmainet","messages":[{"role":"user","content":"Schreibe eine Python-Funktion für Primzahlen"}]}'
```

Die Antwort enthält zusätzlich das Feld `swarmainet` mit Ablauf, Prüfurteil, gefundenen Mängeln und Einschränkungen. In `steps[]` stehen je Schritt Agent, Peer, Dauer und Tokens; ein Schritt mit `status: "cancelled"` wurde abgebrochen, weil ein anderer Anbieter zuerst antwortete ([Ersatzanfrage](../../spec/de/cooperation.md) § 4.4). `selected_by` nennt, wer das Muster gewählt hat (`request`, `rules` oder `bandit`), `routed_by`, wer die Aufgabenart `skill` bestimmt hat (`request`, `rules` oder `model`, das [Router-Modell](configuration.md)), `domain` das Fachgebiet, wenn eines genannt oder erkannt wurde (auch wenn kein Modell es anbietet), `escalated: true`, dass die Kaskade eskaliert hat, `graph[]` die Teilaufgaben von `decompose` mit Fähigkeit, Abhängigkeiten, Muster und Status, mit Kompetenzprofil auch `fit`: ob die Fähigkeit dem planenden Modell fehlt (`missing`), ein anderes nachweislich besser ist (`better`), keines besser ist (`not_better`) oder Messdaten fehlen (`unknown`).

## Streaming

Mit `stream: true` kommt die Antwort Stück für Stück als Server-Sent Events im OpenAI-Format. Was noch nicht geprüft ist, steht in `delta.reasoning_content`; Open WebUI zeigt das eingeklappt als Denkphase: je Schritt eine Überschrift (Entwurf, Prüfung, Überarbeitung, Synthese, Eskalation) mit dem Modell, der Text des Entwurfs, das Urteil und das Nachdenken des Modells, das die Antwort schreibt. `delta.content` trägt nur Text, nach dem keine Prüfung mehr folgt: bei `single` sofort, bei `draft_verify_synthesize`, `parallel_verify` und `cascade` die Überarbeitung oder Eskalation. Findet der Prüfer keine Mängel, folgt der geprüfte Entwurf als ein Block. Überschriften und Hinweise folgen der Sprache der Anfrage: bei einer englischen Anfrage englisch, sonst deutsch; auch die Modelle antworten in der Sprache der Anfrage.

Scheitert ein Schritt, nachdem er schon Text gestreamt hat, folgt ein Trenner („Diese Fassung wurde verworfen; es folgt eine neue.“) und dann die neue Fassung. Das letzte Stück trägt `finish_reason` und das Feld `swarmainet`. Fehler vor dem ersten Stück sind gewöhnliche HTTP-Fehler (etwa 400), danach erscheinen sie im Text. Mit Werkzeugen läuft der Text ebenfalls live; die Werkzeug-Aufrufe kommen vollständig im letzten Stück, erst nachdem der Knoten geprüft hat, dass das Modell nur erlaubte Werkzeuge aufruft. Modelle auf Knoten mit Version 0.3.0 oder älter antworten als ein Block.

## Optionale Header

| Header | Bedeutung |
|---|---|
| `X-SwarmAiNet-Privacy` | Freigabeklasse `local`, `trusted`, `reduced` oder `public`: wer die Anfrage sehen darf ([Freigabeklassen](../../spec/de/privacy-classes.md)) |
| `X-SwarmAiNet-Skill` | Fähigkeit, z. B. `code.python`; ohne Angabe entscheidet der Router |
| `X-SwarmAiNet-Domain` | Fachgebiet: `finance`, `law`, `medicine`, `engineering`, `science` oder ein eigener Name; `none` schaltet das Erkennen ab. Ohne Angabe entscheidet der Router ([Fachgebiete](../../spec/de/domains.md)) |
| `X-SwarmAiNet-Agents` | kommagetrennte Agent-IDs, auf die die Auswahl beschränkt wird (für Messungen) |
| `X-SwarmAiNet-Trace: 1` | Texte der Zwischenschritte in `steps[].output` |
| `X-SwarmAiNet-Coordinator` | nur für `/v1/jobs`: Peer-ID eines vertrauten Knotens, der den Auftrag koordiniert ([unten](#asynchrone-aufträge)) |
| `X-SwarmAiNet-Substitute` | nur für `/v1/jobs`: Peer-ID eines vertrauten Knotens oder `auto`, der Prüfpunkte hält und übernimmt, wenn der Koordinator ausfällt |

Ohne Header gilt `tasks.privacy_class` aus der Konfiguration (Standard `trusted`): Die Anfrage geht nur an eigene oder vertraute Geräte. Fremde Knoten im offenen Netz können `public`-Aufträge und minimierte, pseudonymisierte `reduced`-Teilaufträge erhalten, wenn sie `accept_public_tasks` aktiviert haben. Lässt die Freigabeklasse keinen der bekannten Agenten zu, antwortet das Gateway mit 400 und nennt den Grund, etwa bei `trusted` ohne eigenes Modell und ohne vertraute Knoten.

Mit `reduced` kommen auch fremde Knoten im offenen Netz in Frage, sie sehen aber nur eine gekürzte Aufgabe mit Platzhaltern. Enthält die Anfrage einen Verlauf oder Systemanweisungen, schreibt das eigene oder ein vertrautes Modell zuerst die letzte Anfrage als in sich geschlossene Aufgabe, nur mit dem Nötigen; fremde Knoten bekommen diese Aufgabe statt des Gesprächs. Darin werden Namen, Firmen, Orte, E-Mail-Adressen, Telefonnummern, IBAN, erkennbare Passwörter und API-Schlüssel und Ähnliches zu `[PERSON_1]`, `[EMAIL_1]`, `[SECRET_1]` usw., und die Antwort kommt mit den Originalen zurück. Namen erkennt das eigene oder ein vertrautes Modell; Begriffe aus `tasks.pseudonymize_terms` werden immer ersetzt. Eigene und vertraute Geräte sehen weiter das Original. In der Denkphase zeigen die Schritte „Minimierung“ und „Pseudonymisierung“, wie stark gekürzt wurde und wie viele Begriffe ersetzt werden. Ohne Modell für Kürzen und Erkennung geht nichts an fremde Knoten. Einzelheiten und Grenzen: [Freigabeklassen, Regel 9](../../spec/de/privacy-classes.md).

## Open WebUI

1. *Einstellungen → Verbindungen → OpenAI-API*: URL `http://127.0.0.1:7711/v1`, Schlüssel beliebig.
2. Die Modelle `swarmainet`, `swarmainet/single` usw. erscheinen in der Modellauswahl.
3. Für Werkzeuge (z. B. Open Terminal): beim Modell unter *Erweiterte Parameter* den **Funktionsaufruf auf „Nativ“** stellen.

Läuft Open WebUI in Docker oder auf einem anderen Rechner, den [Fernzugriff](#fernzugriff-aus-dem-lokalen-netz) mit einem eigenen Schlüssel nutzen.

**Alle Dienste über einen Knoten.** Außer dem Chat kann Open WebUI Spracheingabe, Vorlesen, Bilderzeugung, OCR und Dokumentensuche an den Knoten schicken; die Anwendung braucht dann nur die Adresse des Knotens und einen Schlüssel. Die Engines stehen im *Administrationsbereich → Einstellungen*, nicht in den persönlichen Einstellungen, die nur Browser und Kokoro.js anbieten (dort *Standard* lassen):

| Open WebUI | Einstellung | Einzelheiten |
|---|---|---|
| *Audio → Sprache-zu-Text* | Engine *OpenAI*, Modell `swarmainet` | [Transkription](#transkription) |
| *Audio → Text-zu-Sprache* | Engine *OpenAI*, Modell `swarmainet`, eine Stimme Ihres Sprachmodells | [Sprachausgabe](#sprachausgabe) |
| *Bilder* | Engine *OpenAI*, beliebiges Modell | [Bilderzeugung](#bilderzeugung) |
| *Dokumente → Content Extraction Engine* | *Mistral OCR*, *Base64 verwenden* an | [OCR](#texterkennung-ocr) |
| *Dokumente → Embedding* | Engine *OpenAI*, als Modell der Name aus der Weboberfläche des Knotens | [Embeddings](#embeddings) |

URL überall `http://127.0.0.1:7711/v1` oder die Fernzugriffsadresse mit dem Client-Schlüssel. Getestet am 18.12.2026 mit Open WebUI 0.14.0 in Docker über den Fernzugriff mit TLS: alle fünf Dienste über einen Knoten, eine Frage zu einer hochgeladenen PDF richtig beantwortet.

- **Embedding-Modell:** Open WebUI schlägt `text-embedding-3-small` vor; der Knoten antwortet mit 404 und den verfügbaren Namen, und das Dokument wird nicht erfasst. Den Namen des eigenen Modells eintragen und Open WebUI den Index neu aufbauen lassen.
- **Hinter einem Reverse Proxy** (etwa nginx für HTTPS) braucht Open WebUI die Weiterleitung von WebSockets; ohne sie lädt die Oberfläche, aber es kommt keine Antwort an (Nginx Proxy Manager: *Websockets Support*).
- **Sprachmodus:** Der Browser gibt das Mikrofon nur über HTTPS oder auf `localhost` frei.

Für Open WebUI auf demselben Rechner wie ein Knoten, etwa einem Notebook unterwegs, stellt [`deploy/openwebui/compose.yaml`](../../deploy/openwebui/de/README.md) all das voreingestellt bereit.

## Fernzugriff aus dem lokalen Netz

Geräte, Container und Agenten im lokalen Netz können einen Knoten nutzen, ohne einen eigenen Knoten zu betreiben: Der Knoten wird zum **Hub**, jeder Client bekommt einen eigenen API-Schlüssel. Erreichbar ist nur die OpenAI-API (`/v1`); Status, Pause, Stopp, Kredit und Weboberfläche bleiben auf `127.0.0.1:7711` des Hubs. Einzelheiten und Regeln: [Fernzugriff](../../spec/de/remote-access.md).

`127.0.0.1:7711` nicht über einen Reverse-Proxy von außen erreichbar machen: Diese Adresse hat für `/v1` keine Schlüssel und keine Grenzen, weil nur der Rechner selbst sie erreicht, und der Proxy öffnete sie für jeden, der den Proxy erreicht. Stattdessen die Fernadresse nutzen; sie hat Schlüssel, `max_parallel` und ein eigenes TLS ([Fernzugriff](../../spec/de/remote-access.md) § 7, § 8).

**Einschalten:** `swarmainet setup` fragt danach („Zugriff aus dem lokalen Netz mit Schlüssel erlauben?“), auch bei einer vorhandenen Konfiguration. Es schlägt einen Port vor (z. B. `7712`), legt den ersten Client an und zeigt URL und Schlüssel einmal. Von Hand: in der Konfiguration

```yaml
remote:
  enabled: true
  listen: [private:7712]   # alle privaten Adressen des Rechners (LAN, Docker-Brücke)
```

dann den Knoten neu starten und mit `swarmainet client add NAME` einen Client anlegen. Adressen, die später erscheinen, etwa die Docker-Brücke, wenn Docker nach dem Knoten startet, übernimmt er innerhalb von 30 s.

**In der Anwendung:** URL `http://<hub>:7712/v1` und der Schlüssel, wie bei jedem OpenAI-kompatiblen Server.

| Anwendung | URL |
|---|---|
| Open WebUI in Docker auf dem Hub | `http://172.17.0.1:7712/v1` (Adresse der Docker-Brücke; in einem Compose-Netz dessen Gateway, z. B. `172.18.0.1`) |
| Open WebUI, Agent oder IDE auf einem anderen Rechner | `http://192.168.1.20:7712/v1` (LAN-Adresse des Hubs) |

```python
from openai import OpenAI
client = OpenAI(base_url="http://192.168.1.20:7712/v1", api_key="sk-swarm-…")
print(client.chat.completions.create(model="swarmainet", messages=[{"role": "user", "content": "Hallo"}]).choices[0].message.content)
```

```sh
curl -s http://192.168.1.20:7712/v1/chat/completions -H "Authorization: Bearer sk-swarm-…" \
  -H 'Content-Type: application/json' -d '{"model":"swarmainet","messages":[{"role":"user","content":"Hallo"}]}'
```

**Clients verwalten** auf dem Hub:

```sh
swarmainet client add open-webui                    # Schlüssel mit Freigabeklasse trusted, 4 Anfragen zugleich
swarmainet client add agent-docs -privacy local     # darf nur die eigenen Modelle des Hubs nutzen
swarmainet client list                              # mit Anfragen und letzter Nutzung, wenn der Hub läuft
swarmainet client revoke agent-docs                 # ab der nächsten Anfrage abgelehnt, ohne Neustart
```

Die Freigabeklasse eines Clients ist die offenste, die er nutzen darf; ohne Header `X-SwarmAiNet-Privacy` bekommen seine Anfragen diese Klasse, ein Header kann nur eine geschlossenere wählen. Aufträge (`/v1/jobs`) gehören dem Client, der sie angelegt hat.

**Ein Hub je Netzart:** Ein Hub gehört zu genau einem Schwarmnetz. Für private, Gruppen- und öffentliche Aufgaben getrennte Instanzen einrichten, etwa `swarmainet setup -config ~/hub-privat/config.yaml` und `swarmainet setup -config ~/hub-public/config.yaml`, jede mit eigenem Port und eigenen Clients. Welches Netz eine Anwendung erreicht, entscheidet die URL, die Sie ihr geben.

**Firewall:** Unter Windows deckt die Regel, die `setup` anlegt, die Fernadresse ab (private und Domänennetze). Unter Linux mit `ufw` etwa `sudo ufw allow from 192.168.0.0/16 to any port 7712 proto tcp` und für Container `sudo ufw allow in on docker0 to any port 7712 proto tcp`.

**Verschlüsselung (optional):** Ohne TLS gehen Anfragen, Antworten und Schlüssel im Klartext durch das lokale Netz. `setup` bietet TLS an (`remote.tls: auto`): Der Hub legt eine eigene Zertifizierungsstelle an, `remote-ca.pem` in seinem Datenverzeichnis, und spricht nur noch HTTPS. Clients vertrauen dieser Datei einmal:

| Client | `remote-ca.pem` vertrauen |
|---|---|
| curl | `curl --cacert remote-ca.pem https://192.168.1.20:7712/v1/models -H "Authorization: Bearer sk-swarm-…"` |
| Python `openai` | `OpenAI(base_url="https://192.168.1.20:7712/v1", api_key="sk-swarm-…", http_client=httpx.Client(verify="remote-ca.pem"))` |
| Linux (systemweit, z. B. für Open WebUI auf dem Rechner) | `sudo cp remote-ca.pem /usr/local/share/ca-certificates/ai-swarms-hub.crt && sudo update-ca-certificates` |
| Open WebUI in Docker | siehe unten |
| Windows (aktueller Benutzer) | `Import-Certificate -FilePath remote-ca.pem -CertStoreLocation Cert:\CurrentUser\Root` |

**Open WebUI in Docker** nutzt Python; es vertraut einem Paket, auf das `SSL_CERT_FILE` zeigt. Das Paket ins Datenvolume legen, damit es ein Neuerstellen des Containers übersteht (auf dem Hub, Containername `open-webui`, Standard-Image):

```sh
docker exec open-webui sh -c 'cp "$(python3 -c "import certifi; print(certifi.where())")" /app/backend/data/ca-bundle.pem'
docker exec -i open-webui sh -c 'cat >> /app/backend/data/ca-bundle.pem' < ~/.swarmainet/remote-ca.pem
```

Dann beim Dienst in der Compose-Datei ergänzen und den Container neu erstellen:

```yaml
    environment:
      - SSL_CERT_FILE=/app/backend/data/ca-bundle.pem
      - REQUESTS_CA_BUNDLE=/app/backend/data/ca-bundle.pem
```

In Portainer die Zeilen im **Editor** des Stacks (der Compose-Datei) eintragen, nicht unter „Environment variables“ des Stacks: Die ersetzen nur Platzhalter in der Compose-Datei und kommen im Container nicht an. Prüfen mit `docker exec open-webui env | grep SSL_CERT_FILE`, dann in Open WebUI die Verbindung auf `https://…/v1` stellen. Nach einem Update des Images die beiden Befehle wiederholen, damit das Paket dessen aktuelle Zertifizierungsstellen enthält.

Den SHA-256-Fingerabdruck, den `setup` und `swarmainet status` zeigen (`remote.tls.ca_sha256`), mit dem der kopierten Datei vergleichen. Die Zertifizierungsstelle kann nur private Adressen und den Namen des Hubs beglaubigen, nie Namen im Internet; ihr Schlüssel `remote-ca.key` verlässt den Hub nie. Statt `auto` nutzt `remote.tls: files` mit `tls_cert` und `tls_key` ein eigenes Zertifikat; erneuerte Dateien übernimmt der Hub innerhalb einer Minute.

**Sicherheit:** In Netzen, die andere mitnutzen (Gast-WLAN, Büro), TLS nutzen oder den Fernzugriff aus lassen. Jeder Anwendung einen eigenen Schlüssel geben und ihn widerrufen, wenn er bekannt wird. Zugriff von außerhalb des lokalen Netzes (Internet, VPN) wird nicht unterstützt.

## Coding-Agenten und Werkzeuge

Anfragen mit `tools` (z. B. von pi oder Open WebUI mit Funktionsaufruf „Nativ“) gehen an genau ein Modell, das in der Konfiguration `tools: true` trägt; dabei gilt immer das Muster `single`, unabhängig vom Modellnamen. Die Antwort enthält `tool_calls` und `finish_reason: "tool_calls"`, auch beim Streaming.

Die Werkzeuge führt die **Anwendung selbst** aus, also Open WebUI oder der Agent auf Ihrem Rechner, nicht das Modell. Jedes Ergebnis geht aber zurück an das Modell. Deshalb legt `allowed_tools` je Netz fest, welche Werkzeuge dessen Modelle sehen dürfen:

| Netz | ohne `allowed_tools` | mit Liste |
|---|---|---|
| eigener Knoten | alle | alle |
| privates Netz (PSK) | alle | nur die Liste |
| Mitgliedsnetz | keine | nur die Liste |
| offenes Netz, fremde Knoten | keine | nur die Liste |
| `trusted_peers` | alle | alle |

Findet sich kein freigegebener Agent, antwortet das Gateway mit 400. Ruft ein Modell ein Werkzeug auf, das ihm nicht gezeigt wurde, wird die Antwort verworfen. Einzelheiten: [Freigabeklassen, Regel 6](../../spec/de/privacy-classes.md).

Inhalte als Liste von Textteilen werden zusammengefügt. Bilder kommen als Teile vom Typ `image_url` mit eingebetteter data-URL (`data:image/png;base64,…`; PNG, JPEG, WebP, GIF), zusammen höchstens 2,75 MiB je Anfrage, Bilder aus dem Verlauf eingerechnet; Links lädt das Gateway nicht nach. Sie gehen nur an Modelle mit `vision: true` ([Konfiguration](configuration.md)), auch als Prüfer; bei `reduced` bleiben sie bei eigenen und vertrauten Geräten, weil sich ein Bild nicht pseudonymisieren lässt ([Freigabeklassen, Regel 10](../../spec/de/privacy-classes.md)). Open WebUI schickt Bilder auf diese Weise.

## Code prüfen

Eine Anfrage kann Paare aus Eingabe und Ausgabe für den verlangten Code mitbringen, im Body-Feld `swarmainet.checks`. Der Knoten prüft damit den Code jedes Entwurfs und der endgültigen Antwort in der Sandbox und verbucht das Ergebnis im Kompetenzprofil ([Kooperation](../../spec/de/cooperation.md) § 2.5). Die Modelle sehen die Fälle nie.

```sh
curl -s http://127.0.0.1:7711/v1/chat/completions -H 'Content-Type: application/json' -d '{
  "model": "swarmainet/parallel",
  "messages": [{"role": "user", "content": "Schreibe eine Python-Funktion merge_intervals(xs), die überlappende Intervalle zusammenfasst."}],
  "swarmainet": {"checks": {"entry": "merge_intervals", "cases": [
    {"args": [[[1, 3], [2, 6], [8, 10]]], "expect": [[1, 6], [8, 10]]},
    {"args": [[]], "expect": []},
    {"args": [null], "raises": "TypeError"}
  ]}}}'
```

- `entry` ist die aufzurufende Funktion, `args` sind ihre Argumente als JSON, `expect` der erwartete Wert (Zahlen exakt, Tupel als Listen) oder `raises` der Name der erwarteten Ausnahme. 1 bis 100 Fälle, höchstens 256 KiB.
- Die Antwort enthält `swarmainet.check` und je Entwurf `steps[].check` mit `status` (`passed`, `failed`, `unavailable`, `error`), `cases` und `correct`. Scheitert die endgültige Antwort, sagt `limitations` das, auch ob ein Entwurf bestand.
- Geprüft wird der längste Python-Block der Antwort. Er läuft nur in der Sandbox, heute nur unter Linux mit `bwrap`; ohne sie sagt die Antwort `unavailable`, und nichts wird ausgeführt.
- Nicht zusammen mit `tools`, und bei `/v1/jobs` nur, wenn dieser Knoten den Auftrag koordiniert.

## Transkription

`POST /v1/audio/transcriptions` nimmt eine Aufnahme im Format der OpenAI-Transkriptions-API an (`multipart/form-data` mit `file`, optional `language`, `prompt`, `response_format` `json` oder `text`) und lässt sie von einem Modell mit der Fähigkeit `audio.transcribe` abschreiben, etwa auf einem anderen Knoten des eigenen Netzes. Der Knoten mit dem Modell ruft `/audio/transcriptions` seines Backends auf (etwa Whisper); gibt es das nicht, schickt er die Aufnahme über den Chat als `audio_url` mit abgeschaltetem Denkmodus (etwa vLLM mit Nemotron-Transcribe). Das Feld `model` wird ignoriert; der Schwarm wählt das Modell. Audio geht nur an eigene oder vertraute Geräte, nie ins offene Netz (`X-SwarmAiNet-Privacy: public` ergibt 400).

```sh
curl -s http://127.0.0.1:7711/v1/audio/transcriptions -F file=@aufnahme.wav -F language=de
```

Ein Teilauftrag trägt höchstens 2,75 MiB. Längere Aufnahmen (bis 512 MiB) teilt das Gateway selbst: in Stücke von 10 Minuten mit 1 Minute Überlappung, als Mono-MP3 mit 16 kHz. Bis zu vier Stücke schickt es gleichzeitig durch den Schwarm und fügt die Abschriften zusammen; in jeder Überlappung sucht es die längste gemeinsame Wortfolge und schneidet in deren Mitte, sodass keine Wörter fehlen oder doppelt stehen. Bleibt ein Anbieter ausgelastet, wartet das Stück und wird erneut geschickt; scheitert ein Stück, scheitert die ganze Anfrage mit der Ursache. Zum Teilen braucht der Knoten mit dem Gateway `ffmpeg` und `ffprobe` (Debian/Ubuntu: `apt install ffmpeg`; Container: die Image-Variante `docker build --target tools -t swarmainet:tools .`, etwa 260 MB statt 50 MB); ohne sie ergeben Aufnahmen über 2,75 MiB 413. Mit `response_format=verbose_json` enthält das Feld `swarmainet` `duration_s`, `chunks` und den Ablauf jedes Stücks in `parts[]`.

In Open WebUI: *Admin-Einstellungen → Audio → Sprache-zu-Text*, Engine *OpenAI*, URL `http://127.0.0.1:7711/v1`, Schlüssel und Modell beliebig.

Ein Transkriptionsmodell wird wie jedes andere eingetragen, nur mit eigener Fähigkeit, damit es nie Textfragen bekommt:

```yaml
- name: nvidia/NVIDIA-Nemotron-3.5-Transcribe-30B-A4B-NVFP4
  family: nemotron
  skills: [audio.transcribe]
  offer: true
```

## Sprachausgabe

`POST /v1/audio/speech` liest einen Text vor, im Format der OpenAI-Sprach-API: `input` (höchstens 4.096 Zeichen), `voice`, optional `model`, `response_format` (standardmäßig `mp3`, außerdem `opus`, `aac`, `flac`, `wav`, `pcm`), `speed` (0,25 bis 4) und `instructions`. Ein Modell mit der Fähigkeit `audio.speech` spricht ihn, etwa Qwen3-TTS in vLLM-Omni auf einem anderen Knoten des eigenen Netzes. Die Antwort ist die Audiodatei; die Kopfzeilen `X-SwarmAiNet-Model`, `X-SwarmAiNet-Voice`, `X-SwarmAiNet-Parts` und `X-SwarmAiNet-Agents` sagen, wer gesprochen hat, `X-SwarmAiNet-Task-Id` nennt den Auftrag und `X-SwarmAiNet-Sample-Rate`, soweit bekannt, die Abtastrate in Hz (nötig zum Abspielen von `pcm`).

```sh
curl -s http://127.0.0.1:7711/v1/audio/speech -H 'Content-Type: application/json' \
  -d '{"input":"Guten Tag, hier spricht der Schwarm.","voice":"vivian"}' -o hallo.mp3
```

Mit leerem `model`, `swarmainet` oder einem OpenAI-Namen wie `tts-1` wählt der Schwarm das Modell und bleibt je Stimmenname eine Stunde bei seiner Wahl, damit die Stimme nicht mitten in einer Antwort wechselt, die eine Anwendung Satz für Satz schickt; ein anderer Name nimmt nur dieses Modell. Eine Stimme, die das Modell nicht anbietet, etwa `alloy`, bekommt die Standardstimme des Modells; `tasks.speech_voices` ordnet Namen Stimmen der eigenen Modelle zu, etwa `{alloy: vivian, onyx: ryan}`. Modelle und Stimmen zeigt die Weboberfläche unter *Sprachmodelle* und `GET /api/status` (`speech_models`).

Längere Texte werden an Satzenden in Teile von höchstens 600 Zeichen geteilt, von Anbietern desselben Modells gleichzeitig gesprochen und zusammengefügt; fällt ein Anbieter aus, übernimmt ein anderer Anbieter desselben Modells, nie ein anderes Modell. 3.825 Zeichen brauchten 36 s statt 123 s nacheinander. Lange Texte in `opus`, `aac` oder `flac` brauchen `ffmpeg` auf dem Knoten mit dem Gateway (sonst 501); `mp3`, `wav` und `pcm` gehen ohne. Die Sprachausgabe folgt der Freigabeklasse wie Chat-Text, weil nur Text gesendet wird; `reduced` zählt als `trusted`, weil Platzhalter vorgelesen würden.

In Open WebUI: *Admin-Einstellungen → Audio*, Text-zu-Sprache-Engine *OpenAI*, API-Basis-URL `http://127.0.0.1:7711/v1` (oder die [Fernzugriffsadresse](#fernzugriff-aus-dem-lokalen-netz) mit Client-Schlüssel), beliebiger Schlüssel, Modell `tts-1` oder `swarmainet`, Stimme etwa `vivian`, *Response splitting* nach Satzzeichen. Die Engine *OpenAI* gibt es nur im Administrationsbereich; die persönlichen Einstellungen bieten nur Browser und Kokoro.js, dort *Standard* lassen. Für den Sprachmodus gibt der Browser das Mikrofon nur über HTTPS oder auf `localhost` an Open WebUI frei.

Ein Sprachmodell wird mit dieser Fähigkeit und seinen Stimmen eingetragen; die erste ist seine Standardstimme. `speech_language: true` für Server, die das Feld `language` annehmen (vLLM-Omni); der Anbieter setzt dann Deutsch oder Englisch aus dem Text:

```yaml
- name: Qwen/Qwen3-TTS-12Hz-1.7B-CustomVoice
  family: qwen3-tts
  skills: [audio.speech]
  voices: [vivian, serena, ryan, aiden, eric, dylan, ono_anna, sohee, uncle_fu]
  speech_language: true
  offer: true
```

Zahlen, Beträge, Daten und Abkürzungen liest das Modell, wie es sie liest; in einem Test kamen Beträge beim Wiederabschreiben falsch zurück, und „354 n. Chr.“ wurde schlecht gelesen. Weil Open WebUI jeden Satz einzeln schickt, können Stimme und Lautstärke auch bei gleichem Modell und gleicher Stimme von Satz zu Satz schwanken; ein fester `seed` ändert daran nichts ([Sprachausgabe](../../spec/de/speech.md) § 4, § 7, § 8).

## Embeddings

`POST /v1/embeddings` nimmt eine Anfrage im Format der OpenAI-Embeddings-API an (`input` als Zeichenkette oder Liste von Zeichenketten, `model`, optional `encoding_format` `float` oder `base64` und `dimensions`) und lässt die Texte von einem Modell mit der Fähigkeit `retrieval.embed` in Vektoren verwandeln, etwa auf einem anderen Knoten des eigenen Netzes. Anders als bei Chat, Transkription und Bilderzeugung **entscheidet das Feld `model`**: Vektoren verschiedener Modelle passen nicht zueinander, deshalb wählt oder wechselt der Schwarm das Modell nie selbst. Die angebotenen Namen stehen in der Weboberfläche unter *Embedding-Modelle* und in `GET /api/status` (`embedding_models`); `GET /v1/models` nennt sie nicht, damit Chat-Clients sie nicht als Chat-Modelle anbieten. Dokumente gehen nur an eigene oder vertraute Geräte (`public` ergibt 400, `reduced` gilt wie `trusted`).

```sh
curl -s http://127.0.0.1:7711/v1/embeddings -H 'Content-Type: application/json' \
  -d '{"model":"nomic-embed-text","input":["erstes Textstück","zweites Textstück"]}'
```

Damit es wirklich dasselbe Modell ist, berechnet jeder anbietende Knoten beim Start den Vektor eines festen Testtextes und nennt dessen Länge und erste Werte. Der Knoten merkt sich diesen Fingerabdruck je Name beim ersten Mal (`embed-models.json` im Datenverzeichnis) und verwendet nie ein Modell mit gleichem Namen und anderem Fingerabdruck; das Protokoll sagt es einmal. Dasselbe Modell auf einem anderen Server oder Rechner besteht die Prüfung. Nach einem bewussten Wechsel des Modells die Datei löschen und den Index in der Anwendung neu bauen.

Große Anfragen werden in Teile mit höchstens 256 Texten und 1 MiB Text zerlegt. Der Knoten schickt jeden Teil an den Anbieter desselben Modells, der ihn voraussichtlich am frühesten fertig hat, höchstens so viele Teile gleichzeitig, wie der Anbieter freie Plätze hat, und führt darüber Buch über alle Anfragen hinweg. Fällt ein Anbieter aus, gehen seine Teile an die anderen; bleibt keiner übrig, scheitert die ganze Anfrage, denn ein Index mit Lücken ist schlechter als ein klarer Fehler. Ist nichts mehr zu starten und braucht ein Teil viel länger als die anderen, rechnet ihn ein freier Anbieter ein zweites Mal, und das erste Ergebnis gilt. Ein Text, der deutlich länger ist als der Kontext des Modells, ergibt 400; Dokumente zu zerlegen ist Aufgabe der Anwendung.

In Open WebUI: *Admin-Einstellungen → Dokumente*, Embedding-Modell-Engine *OpenAI*, URL `http://127.0.0.1:7711/v1` (oder die [Fernadresse](#fernzugriff-aus-dem-lokalen-netz) mit Client-Schlüssel), beliebiger Schlüssel und als Embedding-Modell der Name aus der Weboberfläche, etwa `nomic-embed-text`. Wer das Modell wechselt, muss den Index in Open WebUI neu aufbauen.

Ein Embedding-Modell wird nur mit dieser Fähigkeit eingetragen, damit es nie Chat-Anfragen bekommt:

```yaml
- name: nomic-embed-text
  family: nomic-bert
  skills: [retrieval.embed]
  context: 2048
  offer: true
```

## Reranking

`POST /v1/rerank` bewertet Dokumente zu einer Frage mit einem Reranking-Modell (Fähigkeit `retrieval.rerank`), im Format von llama.cpp, vLLM, Infinity und dem externen Reranker von Open WebUI: `model`, `query`, `documents` (Zeichenketten oder Objekte mit `text`), optional `top_n` und `return_documents`. Die Antwort nennt `results[]` mit `index` und `relevance_score`, höchster Wert zuerst. Wie bei Embeddings **entscheidet das Feld `model`**, die Namen stehen in der Weboberfläche unter *Reranking-Modelle* und in `GET /api/status` (`rerank_models`), und Dokumente gehen nur an eigene oder vertraute Geräte.

```sh
curl -s http://127.0.0.1:7711/v1/rerank -H 'Content-Type: application/json' \
  -d '{"model":"qwen3-reranker","query":"Wie hoch ist der Eiffelturm?","documents":["Paris ist die Hauptstadt Frankreichs.","Der Eiffelturm ist 330 Meter hoch."]}'
```

Jeder anbietende Knoten bewertet beim Start eine feste Testfrage mit vier festen Testdokumenten; der Knoten merkt sich diese Werte je Name (`rerank-models.json` im Datenverzeichnis) und verwendet nie ein Modell mit gleichem Namen, aber anderen Werten. Bis zu 64 Dokumente gehen ungeteilt an einen Anbieter, weil Reranking auf dem Weg jeder Frage liegt; größere Anfragen werden geteilt und die Werte zusammengeführt. Fällt ein Anbieter aus, übernimmt ein anderer Anbieter desselben Modells. Ein Dokument, das mit der Frage nicht in den Kontext des Modells passt, ergibt 400 und wird nie abgeschnitten, weil ein abgeschnittenes Dokument einen falschen Wert bekäme.

In Open WebUI: *Admin-Einstellungen → Dokumente*, hybride Suche einschalten, Reranking-Engine *External*, URL `http://127.0.0.1:7711/v1/rerank` (oder die Fernadresse mit Client-Schlüssel) und als Reranking-Modell der Name aus der Weboberfläche. Die Skala der Werte hängt vom Modell ab; die *Relevanzschwelle* dafür einstellen (Qwen3-Reranker: 0 bis 1).

Ein Reranking-Modell wird nur mit dieser Fähigkeit eingetragen. llama.cpp braucht `--reranking` und kein spekulatives Dekodieren:

```yaml
- name: qwen3-reranker
  family: qwen3-reranker
  skills: [retrieval.rerank]
  context: 8192
  offer: true
```

## Texterkennung (OCR)

`POST /v1/ocr` macht aus Bildern und PDFs Text, mit OCR-Modellen (Fähigkeit `vision.ocr`), im Format der Mistral-OCR-API: `model`, `document` als `{"type": "document_url", "document_url": "data:application/pdf;base64,…"}` oder `{"type": "image_url", "image_url": "data:image/png;base64,…"}`, wahlweise `pages` (Seitennummern ab 0). Die Antwort nennt `pages[]` mit `index` und `markdown`, dem Text der Seite. Mit `model: swarmainet` (oder `mistral-ocr-latest`, das Open WebUI schickt) wählt der Schwarm unter allen OCR-Modellen; ein anderer Name nutzt nur dieses Modell. Die Namen zeigt die Weboberfläche unter *OCR-Modelle* und `GET /api/status` (`ocr_models`). Dokumente gehen nur an eigene oder vertraute Geräte, auch bei öffentlichen Anfragen.

```sh
curl -s http://127.0.0.1:7711/v1/ocr -H 'Content-Type: application/json' \
  -d "{\"model\":\"swarmainet\",\"document\":{\"type\":\"document_url\",\"document_url\":\"data:application/pdf;base64,$(base64 -w0 scan.pdf)\"}}"
```

Der Knoten rendert PDFs seitenweise mit `pdftoppm` (Debian/Ubuntu: `apt install poppler-utils`; Container: die Image-Variante `--target tools`, siehe [Transkription](#transkription)); ohne das gehen nur Bilder. Jede Seite ist ein eigener Teilauftrag, verteilt auf alle OCR-Anbieter; fällt einer aus, übernimmt ein anderer. Höchstens 50 Seiten und 32 MiB je Anfrage, ein Bild höchstens 2,75 MiB. Eine Seite, bei der das Modell an seine Ausgabegrenze stößt (4096 Tokens, meist eine endlose Wiederholung), kommt leer mit der Ursache in `swarmainet.page_errors` zurück; die übrigen Seiten bleiben erhalten.

In Open WebUI: *Admin-Einstellungen → Dokumente → Content Extraction Engine* *Mistral OCR*, API-Basis-URL `http://127.0.0.1:7711/v1` (oder die Fernzugriffsadresse mit Client-Schlüssel), beliebiger API-Schlüssel, *Base64 verwenden* an. Open WebUI schickt nur PDFs auf diesem Weg.

**Bilder im Chat:** Enthält eine Chat-Anfrage Bilder und versteht kein Modell, das sie nehmen darf, Bilder, lässt der Knoten zuerst jedes Bild von einem OCR-Modell lesen und ersetzt es durch seinen Text; dann antwortet ein Textmodell. Mit `tasks.image_ocr: always` kommt der Text zusätzlich zum Bild dazu, was kleinen Vision-Modellen hilft, die Zahlen falsch lesen; `never` schaltet das ab. Der OCR-Schritt erscheint in `swarmainet.steps` mit der Rolle `tool`.

Ein OCR-Modell wird nur mit dieser Fähigkeit eingetragen; es bekommt keine Chat-Aufträge, weil OCR-Modelle keine Fragen beantworten können. GLM-OCR (`glm-ocr:bf16` in Ollama) las alle Testseiten richtig; DeepSeek-OCR braucht `ocr_prompt: "Free OCR."`. Modelle mit Denkphase sind ungeeignet: Sie brauchen ein Vielfaches der Zeit ([OCR](../../spec/de/ocr.md) § 7).

```yaml
- name: glm-ocr:bf16
  family: glm
  skills: [vision.ocr]
  vision: true
  context: 8192
  offer: true
```

## Bilderzeugung

`POST /v1/images/generations` nimmt eine Anfrage im Format der OpenAI-Bild-API an (`prompt`, optional `n` bis 4, `size` wie `1024x1024`, `response_format` `b64_json` oder `url`) und lässt die Bilder von einem Modell mit der Fähigkeit `image.generate` erzeugen, etwa Z-Image oder Stable Diffusion hinter llama-swap oder LocalAI auf einem anderen Knoten des eigenen Netzes. Der Knoten mit dem Modell ruft `/images/generations` seines Backends auf. Das Feld `model` wird ignoriert; der Schwarm wählt das Modell. Mit `url` kommen die Bilder als data-URLs. Eine Anfrage mit `reduced` bleibt bei eigenen und vertrauten Geräten, weil eine pseudonymisierte Beschreibung ein Bild mit Platzhaltern ergäbe.

```sh
curl -s http://127.0.0.1:7711/v1/images/generations -H 'Content-Type: application/json' \
  -d '{"prompt":"ein rotes Fahrrad vor einer blauen Wand","size":"512x512"}'
```

In Open WebUI: *Admin-Einstellungen → Bilder*, Engine *OpenAI*, URL `http://127.0.0.1:7711/v1`, beliebiger Schlüssel und beliebiges Modell.

Ein Bildmodell wird nur mit dieser Fähigkeit eingetragen, damit es nie Chat-Anfragen bekommt und Sprachmodelle nie Bildaufträge:

```yaml
- name: z-image-turbo
  family: z-image
  skills: [image.generate]
  offer: true
```

## Asynchrone Aufträge

Lange Aufträge, etwa mit `swarmainet/decompose`, können im Hintergrund laufen: `POST /v1/jobs` nimmt dieselbe Anfrage an wie `/v1/chat/completions` und antwortet sofort mit einer Auftragskennung. Das Ergebnis holt man später ab; der Client muss die Verbindung nicht offen halten.

```sh
curl -s http://127.0.0.1:7711/v1/jobs -H 'Content-Type: application/json' \
  -d '{"model":"swarmainet/decompose","messages":[{"role":"user","content":"…"}]}'
# {"id":"job-…","object":"job","status":"running","coordinator":"local",…}
curl -s http://127.0.0.1:7711/v1/jobs/job-…
```

| Anfrage | Bedeutung |
|---|---|
| `POST /v1/jobs` | Auftrag abgeben (202); `stream` wird ignoriert |
| `GET /v1/jobs/{id}` | Zustand `running`, `done`, `failed` oder `canceled`; wenn fertig, unter `result` die Antwort im Format der Chat-API |
| `GET /v1/jobs` | eigene Aufträge, die neuesten zuerst |
| `DELETE /v1/jobs/{id}` | laufenden Auftrag abbrechen (200) oder abgeschlossenen löschen (204) |

Mit dem Header `X-SwarmAiNet-Coordinator: <peer-id>` koordiniert ein vertrauter Knoten den Auftrag statt des eigenen, etwa ein Rechner mit Modellen, der rund um die Uhr läuft, während das Notebook ausgeschaltet ist. Dieser Knoten braucht `cooperation.coordinate_for_others: true` ([Konfiguration](configuration.md)). Er sieht den Auftrag im Klartext und wendet die Freigabeklasse aus seiner Sicht an; `local` verlässt den eigenen Knoten nie. Ist der Koordinator nicht erreichbar, liefert `GET` den letzten bekannten Stand mit `coordinator_error`. Abgeschlossene Aufträge bleiben 24 Stunden abrufbar, auch nach einem Neustart.

Ohne Weiteres ist ein Auftrag verloren, wenn sein Koordinator ausfällt (er gilt dann als gescheitert). Mit `X-SwarmAiNet-Substitute: <peer-id>` oder `auto` hält ein zweiter vertrauter Knoten Prüfpunkte: den Auftrag und bei `decompose` die fertigen Teilaufgaben. Verlängert der Koordinator seinen Lease 60 Sekunden lang nicht, übernimmt der Ersatz und setzt am letzten Prüfpunkt fort; `GET` holt das Ergebnis dann von selbst dort ab. Auch der Ersatz braucht `coordinate_for_others: true`, sieht den Auftrag im Klartext und muss dem eigenen Knoten vertrauen. Details: [Kooperation](../../spec/de/cooperation.md) § 7.4.

## Rückmeldungen und Kompetenzprofil

Jeder Knoten führt ein Kompetenzprofil der Agenten, mit denen er arbeitet: eine Glicko-2-Bewertung je Agent und Fähigkeit, dazu eine Prüferstatistik (wie oft sich das `issues` oder `ok` eines Prüfers als richtig erwies). Es sammelt immer; mit `cooperation.selection: bandit` (Standard) besetzt es die Agenten, und sobald eine Kategorie genug Rückmeldungen hat (`cooperation.min_feedback`, Standard 20), wählt es dort auch das Muster ([Kooperation](../../spec/de/cooperation.md) § 2, § 3, § 3.5, § 6.3).

Eine Rückmeldung zu einer Antwort nutzt deren `task_id` aus dem Feld `swarmainet`:

```sh
curl -s http://127.0.0.1:7711/v1/feedback -H 'Content-Type: application/json' \
  -d '{"task_id":"<task_id>","good":true}'
```

| Feld | Bedeutung |
|---|---|
| `good` | das Ergebnis war gut (`true`) oder nicht (`false`) |
| `objective` | `true` für ein geprüftes Ergebnis (Tests, exakte Lösung): volles Gewicht; sonst Nutzerfeedback mit Gewicht ¼ |
| `step` | Index in `steps[]`, etwa um einen Entwurf einzeln zu bewerten; ohne Angabe zählt das Endergebnis |

Die Antwort ist 204, bei unbekanntem Auftrag 404, bei schon gemeldetem Schritt 409, bei ungültigem Schritt 400. `swarmainet bench run` sendet seine Bewertungen automatisch als objektive Rückmeldung. `GET http://127.0.0.1:7711/api/profile` zeigt das Profil; gespeichert wird es in `~/.swarmainet/profile.json`. In der Antwort zeigt `steps[].verdict` das Urteil jedes Prüfers.

**Rückmeldungen ohne Zusatzaufwand** ([Kooperation](../../spec/de/cooperation.md) § 2.6):

- **Neu generieren:** Kommt dieselbe Unterhaltung binnen 10 Minuten noch einmal, wie bei „Neu generieren“ in Open WebUI, gilt die vorige Antwort als Nutzer-Rückmeldung „schlecht“. `feedback.regenerate: false` schaltet das ab.
- **Bewertungen aus Open WebUI:** Der Knoten kann die Daumen aus Open WebUI lesen und über ihren Text seinen Antworten zuordnen. In Open WebUI API-Schlüssel erlauben (*Admin-Bereich → Einstellungen → Allgemein*), als Admin einen Schlüssel anlegen (*Einstellungen → Konto*), ihn in einer nur für dich lesbaren Datei ablegen und eintragen:

  ```yaml
  feedback:
    openwebui:
      url: http://127.0.0.1:3000
      api_key_file: ~/.swarmainet/openwebui.key
  ```

  Zugeordnet werden nur Antworten dieses Knotens unter seinen letzten 1.024 Aufträgen; Bewertungen anderer Modelle bleiben unbeachtet.
- **Prüffälle:** Bringt eine Anfrage Prüffälle für Code mit, zählt das Ergebnis der Endantwort mit vollem Gewicht.

**Antwortzeit:** Mit `cooperation.selection: bandit` und einem Sollwert wie `cooperation.targets.general.latency_p90_s: 20` misst der Knoten bei jedem Auftrag die Zeit bis zur Endantwort und hält ihren p90 nahe am Sollwert. Er lässt zuerst den Prüfer ohne Nachdenken antworten, dann Synthese und Planer, und begrenzt erst danach den Aufwand bis hinunter zu `single`; der Qualitäts-Sollwert geht immer vor. `swarmainet.speed_level` in der Antwort nennt die Stufe (0 bis 5), Schritte ohne Nachdenken tragen `thinking: "off"`, und der Denkbereich ergänzt „ohne Nachdenken“. `GET /api/profile` zeigt den Zustand unter `controls.<kategorie>.latency`. Das Abschalten des Nachdenkens wirkt bei vLLM und llama.cpp; die OpenAI-API von Ollama übergeht es ([Kooperation](../../spec/de/cooperation.md) § 4.3).

`GET http://127.0.0.1:7711/api/credit` zeigt die aus den Quittungen berechneten Konten je Peer: geleistete und empfangene Einheiten, Stand, Kreditgrenze und ob ein Peer ausgenommen (vertraut) oder über seiner Grenze ist. Ein fremder Peer, der für diesen Knoten noch nichts geleistet hat oder über seiner Grenze ist, bekommt nur über Unchoking Arbeit; alles andere von ihm wird mit `kredit ausgeschöpft` abgelehnt, ohne den Stand zu nennen ([Kredit](../../spec/de/credit.md), Einstellungen in der [Konfiguration](configuration.md); `credit.enforce: false` zeigt die Konten nur an). Geprüfte Arbeit zählt mehr: Ein Ergebnis, das eine objektive Prüfung bestand (Kanarie, Prüffälle, Rückmeldung mit `objective`) oder von einem bewährten Prüfer `ok` bekam, Arbeit in einer seltenen Fähigkeit und ein später bestätigtes Prüferurteil heben die Einheiten der Quittung um die Hälfte, eine gescheiterte Prüfung halbiert sie, zusammen × 0,5 bis × 2 (`bonuses` zählt sie; [Kredit](../../spec/de/credit.md) § 6.1). `own_records` zählt die Teilaufträge, für die der Peer keine passende Quittung geschickt hat; dieser Knoten hat sie aus seiner eigenen Aufzeichnung gebucht ([Kredit](../../spec/de/credit.md) § 8). `GET /api/status` zeigt dasselbe insgesamt als `receipts_own` und je Peer als `own` in `ledger`. Die Weboberfläche zeigt dieselbe Tabelle, mit diesen Teilaufträgen neben der Zahl der Quittungen.

## Befehle

| Befehl | Zweck |
|---|---|
| `setup` | Knoten im Dialog einrichten: Netz, Modelle, Anbieten, Dienst, Start; mit `-config PFAD` eine weitere Instanz ([Installation](installation.md)) |
| `init [-open]` | Konfiguration und Schlüssel anlegen, standardmäßig mit eigenem privatem Netz; `-open` für das offene Netz |
| `run` | Knoten starten |
| `status` | Status des laufenden Knotens (JSON) |
| `pause`, `resume`, `stop` | fremde Aufträge pausieren, fortsetzen, Sofort-Stopp (bricht laufende fremde Aufträge ab); Pause und Sofort-Stopp gelten auch nach einem Neustart, bis `resume`; ist der gespeicherte Zustand (`<data_dir>/control.json`) unlesbar oder unerwartet, startet der Knoten im Sofort-Stopp. Die Befehle lesen das Token des laufenden Knotens aus `<data_dir>/gateway.token`; eigene Skripte schicken es als Header `X-SwarmAiNet-Token` mit `Content-Type: application/json` ([Einstellungen in der Weboberfläche](../../spec/de/settings.md) § 6) |
| `ping [-net ID] <peer>` | Weg zu einem Peer prüfen |
| `psk DATEI` | Schlüssel für ein privates Netz erzeugen |
| `invite [-with-key] [-lan] [-peer ADR] [-net ID] [-qr] [-qr-png DATEI]` | Einladungslink erzeugen (Knoten muss laufen), mit `-qr` auch als QR-Code im Terminal, mit `-qr-png` als PNG-Bild |
| `join [-key DATEI] <link>` | Netz aus einer Einladung beitreten |
| `network create` | Mitgliedsnetz mit Wurzelschlüssel anlegen |
| `member invite\|request\|issue\|install\|revoke\|import-crl\|list` | Mitglieder aufnehmen und Zertifikate verwalten; die Optionen zeigt `swarmainet help` ([Mitgliedsnetz](networks.md#mitgliedsnetz-gruppen-und-firmen)) |
| `client add [-privacy KLASSE] [-parallel N] [-qr] NAME`, `client list`, `client revoke NAME` | Clients des [Fernzugriffs](#fernzugriff-aus-dem-lokalen-netz): `-privacy` ist die offenste erlaubte Freigabeklasse (Standard `trusted`), `-parallel` die Zahl gleichzeitiger Anfragen (Standard 4), `-qr` zeigt den Schlüssel zusätzlich als QR-Code |
| `tracker [-listen ADR] [-tls-cert F -tls-key F] [-trust-proxy]` | Adressbriefkasten betreiben |
| `bench run\|report\|hash` | Benchmark, siehe [`bench/`](../../bench/de/README.md) |
| `version` | Version anzeigen |

Alle Befehle nehmen `-config PFAD` (Standard `~/.swarmainet/config.yaml`) und `-v` für ausführliche Protokolle, `run` auch `-log DATEI`, um das Protokoll an eine Datei anzuhängen (beim Start nach `DATEI.1` verschoben, sobald sie größer als 10 MiB ist); Optionen stehen vor den übrigen Argumenten.

## Diagnose

- **`swarmainet status`:** je Netz (`networks[]`) Peer-ID, Adressen, `reachability` (offenes Netz), Relay-Dienst und -Reservierungen, DHT-Modus und -Größe, veröffentlichte Fähigkeiten und `hints` mit Hinweisen im Klartext; je Peer Netz, Rolle und `via: direct|relay`.
- **`swarmainet ping <peer-id>`** (oder `/ip4/…/tcp/4711/p2p/<peer-id>`, `-net` für ein bestimmtes Netz): bekannte Adressen, Suche in der DHT, Verbindungsaufbau direkt oder über Relay (mit kurzer Wartezeit auf Hole Punching), Laufzeit, angebotene Agenten; bei Fehlschlag mit Hinweisen zu Firewall, Netzschlüssel oder fehlendem Relay.
- **Status-Seite** unter `http://127.0.0.1:7711`: Ressourcen, eigene Agenten, verbundene Knoten, eigene Adressen und Quittungen; dort lässt sich auch ein Peer von Hand anwählen.
- **„kein passender agent verfügbar“:** Kein verbundenes Modell hat die verlangte Fähigkeit und Freigabeklasse, oder alle sagen gerade ab (Zeitfenster, Auslastung). `status` zeigt, welche Agenten bekannt sind.
- **„token-limit erreicht“:** Das Modell hat `max_tokens` verbraucht, bevor es antwortete, meist durch Nachdenken (Reasoning-Modelle, lange Verläufe mit Werkzeugen). `max_tokens` der Anfrage (in Open WebUI unter *Advanced Params*) oder `tasks.max_tokens` erhöhen; andere Fehlschläge eines Anbieters erscheinen nur als „ausführung fehlgeschlagen“, die Ursache steht im Log des Anbieters.
