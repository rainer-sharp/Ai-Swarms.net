# Änderungen

[English](../CHANGELOG.md) · **Deutsch**

Alle nennenswerten Änderungen an AI-Swarms.net. Das Format folgt [Keep a Changelog](https://keepachangelog.com/de/1.1.0/); die Versionen folgen [Semantic Versioning](https://semver.org/lang/de/) mit dem üblichen Vorbehalt für 0.x: Zwischen Minor-Versionen sind inkompatible Änderungen noch möglich.

## [Unveröffentlicht]

## [0.27.0] – 2027-01-02

Der Router erkennt jetzt Fachgebiete und mehr Programmiersprachen: Eine Frage zu Steuern, Recht oder Medizin geht an ein dafür eingetragenes Modell, und die Stärke eines Modells lässt sich je Fähigkeit angeben. Mit `reduced` erreichen Passwörter und Schlüssel fremde Knoten nicht mehr, sofern sie als solche erkennbar sind. Mehrere Speicher, die bei lange laufenden Knoten unbegrenzt wuchsen, sind jetzt begrenzt; ein Langzeittest über 24 Stunden half, sie zu finden. Die Anleitung beschreibt jetzt jeden Konfigurationsschlüssel. Das Protokoll bleibt bei Version 0.1; Knoten mit 0.27.0 und 0.13.x bis 0.26.0 arbeiten zusammen.

### Hinweise zum Umstieg

- **Nichts muss geändert werden:** Bestehende Konfigurationen bleiben gültig. Ein Blick ins Protokoll nach dem ersten Start lohnt sich: Es nennt Fähigkeiten mit Tippfehlern.
- **Bewertungen je Sprache beginnen neu:** Für Sprachen, die der Router jetzt unterscheidet, etwa C#, Java oder SQL, beginnen Agenten mit ihrer `strength`; bisher zählten ihre Ergebnisse unter `code`.
- **Mehrere Netze:** In der Anleitung stand fälschlich, dass `trackers` und `allowed_tools` unter `node.networks` vom ersten Netz übernommen werden. Sie sind je Netz einzutragen; am Verhalten hat sich nichts geändert. ([Konfiguration](../docs/de/configuration.md#netz-schlüssel-node))
- **Zurück zu einer älteren Version:** Versionen bis 0.26.0 kennen den Schlüssel `strengths` nicht und starten damit nicht; vorher aus `config.yaml` entfernen.

### Hinzugefügt

- **`reduced`: Passwörter und Schlüssel werden ersetzt:** Fremde Knoten bekommen jetzt `[SECRET_1]` statt privater Schlüssel, Zugangsschlüssel mit bekannter Form (unter anderem OpenAI, Anthropic, GitHub, AWS, Google, Slack, JWT) und Werten, die der Text als Passwort oder Schlüssel benennt (`password=…`, „mein Passwort ist …“, JSON-Felder), auch dort, wo dasselbe Passwort ohne Benennung steht. Bisher wurden nur Zugangsdaten in URLs erkannt. Ein Passwort, das nichts als solches ausweist, wird weiterhin nicht gefunden; was den vertrauten Kreis nicht verlassen darf, gehört zu `trusted`. ([Freigabeklassen](../spec/de/privacy-classes.md), Regel 9)
- **Stärke je Fähigkeit:** `strengths` verfeinert `strength` je Fähigkeit oder Bereich, z. B. `strengths: {code: 8, code.csharp: 5}`; die genaueste Angabe gilt. Sie zählt bei der Wahl des Prüfers und als Startwert des Kompetenzprofils; gemessene Ergebnisse ersetzen sie wie bisher. Bestehende Konfigurationen bleiben gültig. Ältere Knoten übergehen das neue Feld der Fähigkeitsanzeige und nutzen weiter `strength`. Vor der Rückkehr zu einer älteren Version `strengths` aus `config.yaml` entfernen. ([Protokoll](../spec/de/protocol-v0.1.md))
- **Mehr Programmiersprachen:** Der Router unterscheidet neben Python, Go, C++ und Rust jetzt auch C, C#, Java, JavaScript, TypeScript, Kotlin, Swift, PHP, Ruby, Shell und SQL, sodass das Kompetenzprofil jede für sich bewertet. Bisher unter `code` gesammelte Bewertungen bleiben erhalten, zählen bei der Besetzung aber nicht mehr für Anfragen, deren Sprache jetzt erkannt wird; dort beginnen die Agenten mit ihrer `strength`. ([Kooperation](../spec/de/cooperation.md) § 3.4)
- **Fachgebiete werden erkannt:** Eine Frage zu Steuern, Recht, Medizin, Technik oder Naturwissenschaft geht jetzt an ein Modell mit diesem Gebiet (`skills: [general, domain.finance]`), wenn eines erreichbar ist; sonst ändert sich nichts. Der Client kann das Gebiet mit `X-SwarmAiNet-Domain` nennen oder das Erkennen mit `none` abschalten; die Antwort zeigt es als `domain`. Ein eingestelltes Router-Modell bestimmt auch das Gebiet. Ein Gebiet, das ein fremder Knoten nur behauptet, zählt ohne Messwerte nicht. ([Fachgebiete](../spec/de/domains.md) § 3)
- **Warnung bei unbekannten Fähigkeiten:** Der Knoten warnt beim Start vor unbekannten Namen in `skills` und `strengths`, etwa `domain.laws` oder `code.*`, und nennt den wahrscheinlich gemeinten; eigene Fachgebiete bleiben erlaubt. Alle Konfigurationsschlüssel sind jetzt in der Anleitung beschrieben, vor allem die für Ressourcen und Energie. ([Konfiguration](../docs/de/configuration.md))

### Behoben

- **GPU-Minuten pro Tag zählen laufende Aufträge mit:** `schedule.gpu_minutes_per_day` sah nur beendete Aufträge; ein Knoten nahm deshalb neue an, obwohl die laufenden die Grenze schon ausgeschöpft hatten. Ihre Zeit zählt jetzt fortlaufend, auch in `GET /api/status`, und wird jede Minute gespeichert, sodass bei einem Absturz höchstens die letzte Minute fehlt. Laufende Aufträge werden an der Grenze nicht abgebrochen. Ein Auftrag über Mitternacht zählt am neuen Tag nur mit der Zeit nach Mitternacht. Ist `gpu-usage.json` beschädigt oder nicht lesbar, warnt der Knoten, statt stillschweigend bei null zu beginnen. ([Konfiguration](../docs/de/configuration.md))
- **Speicher bei langer Laufzeit:** Der Koordinator behielt einen Eintrag für jeden Anbieter, den er je benutzt hatte. Jetzt behält er höchstens die 2.000 zuletzt benutzten; Einträge mit laufenden Teilaufträgen bleiben immer. Auch das Kompetenzprofil (`profile.json`) behält höchstens 2.000 Agenten und löscht die am längsten nicht beurteilten, eigene nie; bisher wuchs es mit jedem beurteilten Agenten und wurde bei jedem Auftrag ganz neu geschrieben. ([Kooperation](../spec/de/cooperation.md) § 2.1)
- **Kredit-Boni werden mit ihren Quittungen aufgeräumt:** Der Knoten merkte sich für die Boni jede Quittung eigener Aufträge bis zum Neustart und kürzte das Journal `credit-bonus.jsonl` nie; auch ein Kreditkonto behielt er für jeden Peer, mit dem er je Arbeit getauscht hatte. Alle drei fallen jetzt weg, wenn der Quittungsspeicher die Quittungen entfernt. Gefunden in einem [Langzeittest über 24 Stunden](../bench/de/report-soak.md) mit wechselnden Teilnehmern. ([Kredit](../spec/de/credit.md) § 6.1)
- **Überhöhte Stärke wird begrenzt:** Ein fremder Knoten konnte eine `strength` über 10 melden und bekam damit einen Startwert, den Messungen kaum eingeholt hätten. Angaben anderer Knoten werden jetzt auf 1–10 begrenzt. ([Bedrohungsmodell](../spec/de/threat-model.md))
- **numpy in der Sandbox:** Unter Debian und Ubuntu mit dem numpy des Systems scheiterten Programme, die es benutzen, in der `bwrap`-Sandbox, weil ein Verweis auf eine Bibliothek unter `/etc/alternatives` fehlte. Richtige Lösungen zählten dadurch als falsch, auch bei `swarmainet bench`; frühere Messungen mit Programmieraufgaben auf solchen Rechnern können zu niedrig sein. Das Verzeichnis ist jetzt nur lesbar sichtbar, sonst nichts aus `/etc`. ([Sandbox](../spec/de/sandbox.md) § 4.3)
- **Fachgebiete sind getrennt:** Ein Modell mit `domain.medicine` galt für `domain.finance` als fast so geeignet wie ein Finanzmodell, weil nur der Teil vor dem Punkt verglichen wurde; auch seine Messwerte zählten dort. Verwandt ist jetzt nur dasselbe Gebiet oder eine Verfeinerung (`domain.finance.tax`). Bei anderen Fähigkeiten ändert sich nichts: `code.java` hilft weiter bei `code.csharp`. ([Fachgebiete](../spec/de/domains.md) § 2)
- **Fachfragen gelten nicht mehr so leicht als Code oder Mathe:** Eine Frage zu einem Abrechnungs-, Bau- oder Gesetzes-„Code“ oder eine mit Zahlen wie Betrag oder Dosis ging an ein Programmier- oder Mathemodell, und der Prüfer verglich nur ein Ergebnis. Solche Fragen sind jetzt allgemeine Anfragen oder gehen an ein Fachmodell. ([Kooperation](../spec/de/cooperation.md) § 3.4)
- **`price_only` ohne PV-Anlage:** `resources.energy.mode: price_only` brauchte den Sensor `grid_export` und nahm sonst keine fremden Aufträge an. Jetzt genügt `price`. ([Konfiguration](../docs/de/configuration.md))
- **Fehler von Home Assistant sind sichtbar:** Ein ungültiges Token, ein unbekannter Sensor oder ein nicht erreichbarer Server standen nur im ausführlichen Protokoll. Jetzt gibt es je Sensor eine Warnung mit dem Grund und eine Zeile, wenn er wieder antwortet. ([Konfiguration](../docs/de/configuration.md))

## [0.26.0] – 2026-12-28

Wer seinen Rechner mit Fremden teilt, muss daran nicht mehr warten: Aufträge eigener Geräte verdrängen jetzt die anderer, auch über getrennte Instanzen auf demselben Rechner hinweg. Unter mehreren Anbietern desselben Modells bevorzugt der Koordinator einen, der es schon geladen hat, und was er über Antwortzeiten gelernt hat, übersteht einen Neustart. Ein vom Anbieter abgebrochener Auftrag wird erneut versucht, statt zu scheitern. Das Protokoll bleibt bei Version 0.1; Knoten mit 0.26.0 und 0.13.x bis 0.25.0 arbeiten zusammen.

### Hinweise zum Umstieg

- **`trusted_peers` im offenen Netz haben jetzt Vorrang:** Aufträge dieser Peers verdrängen die von Fremden, wenn kein Slot frei ist, auch wenn es der Eintrag eines Freundes ist. `resources.prioritize_own_devices: false` stellt das bisherige Verhalten wieder her. ([Netzarten](../docs/de/networks.md#eigene-geräte-zählen-als-fremd))
- **Mehrere Instanzen auf einem Rechner** nehmen erst Rücksicht aufeinander, wenn `resources.yield_lock` in beiden und `resources.yield: true` in der gesetzt ist, die weicht; ohne das ändert sich nichts.
- **Zurück zu einer älteren Version:** Versionen bis 0.25.0 kennen die Schlüssel `prioritize_own_devices`, `yield_lock` und `yield` nicht und starten damit nicht; vorher aus `config.yaml` entfernen.

### Hinzugefügt

- **Geladene Modelle bevorzugt:** Anbieter sagen vertrauten Peers, welche ihrer Modelle geladen sind (abgefragt bei Ollama, llama.cpp als Router und vLLM; `preloaded: true` gilt als geladen). Unter mehreren Anbietern desselben Modells fragt der Koordinator einen, der es geladen hat, und eine Ersatzanfrage meidet Anbieter, die erst laden müssten. Ein geladenes schwächeres Modell überholt nie ein besseres. Fremde im offenen Netz bekommen die Angabe nicht. `GET /api/status` zeigt sie als `loaded` je Agent. Arbeitet mit älteren Versionen zusammen, sie gelten einfach als unbekannt. ([Kooperation](../spec/de/cooperation.md) § 4.5, [Protokoll](../spec/de/protocol-v0.1.md) § 4.1)
- **Vorrang für eigene Geräte:** Findet ein Auftrag eines eigenen Geräts keinen freien Slot, bricht der Knoten einen Auftrag eines Fremden oder Gruppenmitglieds ab und nimmt ihn an, Fremde zuerst und den zuletzt gestarteten zuerst. Eigene Geräte sind die Knoten eines privaten Netzes und im offenen Netz die Peers in `trusted_peers`. Alle anderen Grenzen gelten weiter; nur die GPU-Last von Fremdaufträgen sperrt eigene Geräte nicht mehr aus. Standardmäßig an, aus mit `resources.prioritize_own_devices: false`. Bei getrennten Instanzen auf einem Rechner nennen beide dieselbe Datei unter `resources.yield_lock`, und die, die weicht, bekommt `resources.yield: true`: Eigene Nutzung und Aufträge eigener Geräte in der einen verdrängen dann auch Fremde in der anderen. `GET /api/status` zeigt die laufenden Aufträge je Stufe unter `resources.foreign_levels`. ([eigene Geräte](../spec/de/own-devices.md))
- **Anleitung für einen eigenen DNS-Seed:** wie man einen Startknoten des offenen Netzes betreibt, mit Konfiguration, DNS-Einträgen und Prüfung. ([Netzarten](../docs/de/networks.md#eigenen-dns-seed-betreiben))

### Geändert

- **Ersatzanfragen behalten ihre Messwerte:** Die Zeiten bis zum ersten Token je Anbieter, aus denen der Knoten ableitet, wie lange er vor einer Ersatzanfrage wartet, stehen jetzt im Kompetenzprofil (`profile.json`) und überdauern einen Neustart. Messwerte eines Anbieters, der 30 Tage nicht gemessen wurde, verfallen. `GET /api/profile` zeigt sie unter `first_token`. ([Kooperation](../spec/de/cooperation.md) § 4.4)

### Behoben

- **Abbruch durch den Anbieter ist nicht mehr endgültig:** Brach ein Anbieter einen Teilauftrag ab, weil sein Betreiber die Modelle selbst brauchte, ging der Koordinator zum nächsten Kandidaten, ließ den Schritt aber scheitern, wenn es keinen gab, und der Versuch verbrauchte einen Platz in `max_subtasks`. Jetzt wartet er und versucht es erneut, wie bei einem gescheiterten Backend. ([Protokoll](../spec/de/protocol-v0.1.md) § 7)

## [0.25.0] – 2026-12-22

Releases sind jetzt signiert: Ab dieser Version prüfen `install.sh` und `install.ps1` eine SSH-Signatur der Prüfsummen gegen den Schlüssel des Maintainers und lehnen ein Release ohne gültige Signatur ab. Der Quittungsspeicher wächst nicht mehr ohne Grenze und übersteht einen Absturz beim Schreiben; Arbeit für einen Koordinator, der keine Quittung schickt, bucht der Anbieter aus seiner eigenen Aufzeichnung. Go und die Abhängigkeiten stehen auf den Versionen, die `govulncheck` verlangt hat. Außerdem bekommen unbekannte Muster und fehlende Sprachmodelle jetzt klare Fehlercodes, und die P2P-Schicht, der Knotenschlüssel und das Rendern von PDFs haben Tests für ihre Prüfungen. Das Protokoll bleibt bei Version 0.1; Knoten mit 0.25.0 und 0.13.x bis 0.24.0 arbeiten zusammen.

### Sicherheit

- **Abhängigkeiten und Go aktualisiert:** Go 1.27.5 (auch im `Dockerfile`), `pion/dtls/v3` 3.1.16, `golang.org/x/net` 0.65.0, `golang.org/x/crypto` 0.62.0, `golang.org/x/text` 0.45.0 und OpenTelemetry 1.48.0 liegen auf oder über den korrigierten Versionen, die `govulncheck` für 0.24.0 genannt hat (darunter GO-2026-7069, GO-2026-7052 und mehrere in der Standardbibliothek). Für GO-2024-3218 in `go-libp2p-kad-dht` gibt es noch keine Korrektur; die DHT ist nur im offenen Netz aktiv. Ein neuer CI-Workflow führt `govulncheck` bei jeder Änderung und wöchentlich aus und schlägt bei erreichten Schwachstellen fehl, für die es eine korrigierte Version gibt.

### Hinweise zum Umstieg

- **Die Installation braucht `ssh-keygen`:** `install.sh` und `install.ps1` prüfen die Signatur mit `ssh-keygen` (OpenSSH 8.1 oder neuer). Unter Linux steckt es im Paket `openssh-client`; unter macOS und Windows 10/11 ist es schon vorhanden. Ohne es bricht die Installation mit einem Hinweis ab. ([Installation](../docs/de/installation.md#signierte-releases))
- **Die Sprachausgabe antwortet mit `503`** statt `502`, wenn kein Sprachmodell verfügbar ist; Anwendungen, die auf `502` reagieren, sollten `503` ebenfalls als vorübergehend behandeln.
- **Quittungen werden beim ersten Start aufgeräumt:** Quittungen, die älter als `credit.receipt_retention_d` sind (Standard 720 Tage), fallen weg, ebenso ungültige und doppelte Zeilen, und `receipts.jsonl` wird dann neu geschrieben; ungültige Zeilen und ein unvollständiges Dateiende landen in `receipts.jsonl.damaged`. Anbieter zeichnen nur Quittungen gegen, deren `finished_at` höchstens 5 Minuten von ihrer eigenen Uhr abweicht; die Uhren der Knoten daher synchron halten (NTP).

### Hinzugefügt

- **Aufbewahrungsfrist für Quittungen:** Der Quittungsspeicher wächst nicht mehr ohne Grenze. Quittungen, die älter als `credit.receipt_retention_d` Tage sind, fallen weg (Standard: acht Halbwertszeiten des Kredits, 720 Tage; danach zählt eine Quittung weniger als 0,4 %), und über `credit.max_receipts` (Standard 100 000) fallen die ältesten weg. Der Knoten räumt beim Start, einmal am Tag und bei einer Überschreitung der Höchstzahl um ein Zehntel auf und schreibt `receipts.jsonl` dann atomar neu. Bisher behielt ein Knoten, der monatelang für das offene Netz arbeitet, jede Quittung im Speicher und auf der Platte. ([Kredit](../spec/de/credit.md) § 3, [Konfiguration](../docs/de/configuration.md#gegenseitiger-kredit-credit))
- **Eigene Aufzeichnungen getrennt angezeigt:** Die Konten in `GET /api/credit` und der Weboberfläche zeigen, wie viele Teilaufträge der Anbieter aus seiner eigenen Aufzeichnung gebucht hat, weil der Peer keine passende Quittung geschickt hat (`own_records`); `GET /api/status` nennt die Gesamtzahl als `receipts_own` und je Peer `own` in `ledger`. ([Nutzung](../docs/de/usage.md), [Kredit](../spec/de/credit.md) § 8)
- **Signierte Releases:** Ab 0.25.0 trägt jedes Release `SHA256SUMS.sig`, eine SSH-Signatur (Ed25519) der Prüfsummen, die der Maintainer offline erstellt, nachdem er die Archive nachgebaut und mit denen von GitHub verglichen hat (`scripts/sign-release.sh`). `install.sh` und `install.ps1` prüfen sie mit `ssh-keygen` und lehnen ein Release ab 0.25.0 ohne gültige Signatur ab; bis zur Signatur bleibt ein neues Release ein Entwurf. Bisher kamen die Prüfsummen von derselben Stelle wie die Archive und schützten nur vor kaputten Downloads. ([Installation](../docs/de/installation.md#signierte-releases), [Mitwirken](CONTRIBUTING.md#veröffentlichen))

### Geändert

- **Sprachausgabe: 503, wenn kein Sprachmodell verfügbar ist:** `/v1/audio/speech` antwortet jetzt mit `503 Service Unavailable` statt `502 Bad Gateway`, wenn kein Sprachmodell erreichbar ist oder alle Anbieter des Modells scheitern, etwa weil der Sprachserver dahinter nicht läuft; die Meldung nennt das Modell und den letzten Fehler. Open WebUI zeigt nur den Statustext, und „Bad Gateway“ sah nach einem Fehler des Knotens aus. ([Sprachausgabe](../spec/de/speech.md) § 2)

### Behoben

- **Unbekanntes Muster abgelehnt:** Ein Modellname mit einem Muster, das es nicht gibt, etwa `swarmainet/paralell`, bekommt jetzt `400` mit den erlaubten Mustern, für Chat und `/v1/jobs`; bisher scheiterte die Anfrage mit `502`.
- **Delegationstiefe ohne `max_depth`:** Ein Anbieter behandelt ein fehlendes oder `0` als `max_depth` wie 1 statt als unbegrenzt, wie es das Protokoll verlangt; Koordinatoren schicken es jetzt immer mit. Knoten bis 0.24 schicken bei Embeddings, Reranking, OCR und Sprache 0 und arbeiten weiter mit. ([Protokoll](../spec/de/protocol-v0.1.md) § 4.2)
- **Prüffälle mit sehr langem Code:** Code über 64 KiB läuft nicht mehr in der Sandbox; die Antwort gilt als nicht bestanden, mit `limit: code`. ([Kooperation](../spec/de/cooperation.md) § 2.5)
- **Slot früher frei, wenn der Koordinator geht:** Schloss der Koordinator die Verbindung nach dem Ergebnis, ohne eine Quittung zu schicken, wartete der Anbieter trotzdem 30 s auf sie und hielt den Slot. Jetzt bucht er sofort seine eigene Aufzeichnung und gibt den Slot frei.
- **Arbeit zählt auch ohne Quittung:** Schickte ein Koordinator nach dem Ergebnis keine Quittung oder eine, die nicht zur Leistung passte, buchte der Anbieter nichts, und der Koordinator bekam die Arbeit ohne Schuld. Der Anbieter speichert jetzt eine nur von ihm signierte eigene Aufzeichnung mit den Token-Zahlen auf den plausiblen Obergrenzen und bucht sie in seinem Konto; für die Verrechnung zählt sie nicht. So war es im Bedrohungsmodell schon beschrieben. ([Kredit](../spec/de/credit.md) § 8)
- **Plausibler Abschlusszeitpunkt in Quittungen:** Ein Anbieter zeichnet eine Quittung nur gegen, wenn ihr `finished_at` zwischen der Annahme des Teilauftrags und jetzt liegt, mit 5 Minuten Spielraum für abweichende Uhren. Bisher konnte ein Koordinator eine Quittung Jahre in die Zukunft datieren, sodass sie im Quittungsspeicher nie abgelaufen wäre. ([Protokoll](../spec/de/protocol-v0.1.md) § 4.4)
- **Quittungen überstehen einen Absturz beim Schreiben:** Endete der Knoten mitten im Schreiben einer Quittung (Stromausfall, volle Platte), blieb die unvollständige Zeile am Ende von `receipts.jsonl` stehen, die nächste Quittung wurde daran angehängt, und beide gingen beim nächsten Start verloren; der Kredit zählte dann weniger Arbeit, als geleistet war. Der Knoten sichert ein unvollständiges Dateiende jetzt nach `receipts.jsonl.damaged` und schneidet es ab, bevor er wieder schreibt, und ein gescheiterter Schreibvorgang hinterlässt keine halbe Zeile mehr. Beim Einlesen übernimmt er nur von beiden Seiten signierte Quittungen, jede einmal, sodass eine in der Datei doppelte Quittung im Kredit nicht mehr doppelt zählt; übersprungene Zeilen erscheinen mit Zeilennummer im Log.

## [0.24.0] – 2026-12-19

Die Verwaltung eines Knotens ist jetzt gegen Webseiten geschützt, die im Browser des Betreibers offen sind: Bisher konnte eine solche Seite den Knoten pausieren, stoppen oder mit einem Peer verbinden lassen. Eigene Skripte, die die Verwaltung aufrufen, brauchen ab jetzt ein Token (siehe Hinweise zum Umstieg). Außerdem zeigt ein Beispiel Open WebUI neben einem Knoten, mit Chat, Sprache, Bildern, OCR und Dokumentensuche über den Schwarm, und ein Entwurf beschreibt Einstellungen in der Weboberfläche. Das Protokoll bleibt bei Version 0.1; Knoten mit 0.24.0 und 0.13.x bis 0.23.1 arbeiten zusammen.

### Sicherheit

- **Verwaltungsadresse gegen fremde Webseiten geschützt (CSRF):** Eine im Browser des Betreibers geöffnete Webseite konnte einfache `POST`-Anfragen an `127.0.0.1:7711` schicken und so den Knoten pausieren, stoppen oder mit einem Peer verbinden lassen; die Antwort konnte sie nicht lesen. Ändernde Anfragen an `/api/` müssen jetzt JSON sein, aus der eigenen Seite oder ohne Browser kommen und ein Token tragen, das der Knoten bei jedem Start erzeugt (`X-SwarmAiNet-Token`, Datei `gateway.token` im Datenverzeichnis). Weboberfläche und die Befehle `pause`, `resume`, `stop` und `ping` schicken es selbst; die OpenAI-API unter `/v1` bleibt unverändert. ([Einstellungen in der Weboberfläche](../spec/de/settings.md) § 6)

### Hinweise zum Umstieg

- **Eigene Skripte**, die `/api/pause`, `/api/resume`, `/api/stop`, `/api/connect` oder `/api/ping` aufrufen, brauchen `Content-Type: application/json` und den Header `X-SwarmAiNet-Token` mit dem Inhalt von `<data_dir>/gateway.token`; sonst bekommen sie `403`. Befehle einer älteren Version bekommen von einem aktualisierten Knoten `403`; Programmdatei und laufenden Knoten zusammen aktualisieren, wie es `install.sh` tut.

### Hinzugefügt

- **Open WebUI neben einem Knoten:** `deploy/openwebui/compose.yaml` startet Open WebUI auf demselben Rechner wie einen Knoten, etwa einem Notebook ohne eigene Modelle, mit Chat, Spracheingabe und Vorlesen, Bilderzeugung, OCR und Dokumentensuche über den Schwarm; die Nutzungsanleitung nennt die Einstellungen jedes Dienstes, getestet mit Open WebUI 0.14.0. ([Open WebUI](../deploy/openwebui/de/README.md), [Nutzung](../docs/de/usage.md#open-webui))
- **Entwurf: Einstellungen in der Weboberfläche:** häufige Einstellungen in der Weboberfläche auf localhost ändern und mit ihren Kommentaren in `config.yaml` zurückschreiben, live wo möglich, sonst Neustart aus der Seite; Stufe 1 ist der Schutz oben. ([Einstellungen in der Weboberfläche](../spec/de/settings.md))
- **Eigene Geräte zählen als fremd:** Die Anleitung zu den Netzarten erklärt, warum Anfragen der eigenen anderen Geräte den Ressourcengrenzen des anbietenden Knotens unterliegen und wie man `max_parallel_jobs` für einen Server anhebt, der nur die eigenen Geräte bedient. ([Netzarten](../docs/de/networks.md#eigene-geräte-zählen-als-fremd))

## [0.23.1] – 2026-12-17

Der Helfer eines privaten Netzes auf einem VPS trägt jetzt Aufnahmen und lange Antworten für Mitglieder unterwegs: In einem Test nutzte eine Anwendung in einem Docker-Container einen Notebook-Knoten für Transkription und Bewertung statt fester Server, und längere Aufnahmen könnten die bisherige Relay-Grenze von 8 MiB je Verbindung überschreiten. Das Programm selbst ist unverändert; neu sind nur die Vorlage für den VPS-Helfer und die Dokumentation. Das Protokoll bleibt bei Version 0.1; Knoten mit 0.23.1 und 0.13.x bis 0.23.0 arbeiten zusammen.

### Geändert

- **VPS-Helfer des privaten Netzes:** Die Vorlage `deploy/vps/private.yaml` hebt die Relay-Grenzen auf 64 MiB und 30 Minuten je Verbindung an (`node.relay_limits`, bisher 8 MiB / 10 Minuten), damit Aufnahmen zur Transkription und lange Antworten auch von unterwegs durchkommen. Bestehende Installationen: die Zeile in `data-private/config.yaml` ergänzen und den Container neu starten.

## [0.23.0] – 2026-12-16

Der Knoten lernt jetzt standardmäßig, welche Modelle und Muster sich bewähren: Das Kompetenzprofil besetzt Ersteller und Prüfer von Anfang an, und sobald für eine Aufgabenart genug Rückmeldungen vorliegen, wählt der Knoten dort auch das Muster, etwa die günstigere Kaskade, wo sie genügt. Rückmeldungen kommen jetzt auch ohne Zusatzaufwand, aus „Neu generieren“ und auf Wunsch aus den Daumen in Open WebUI. Das Protokoll bleibt bei Version 0.1; Knoten mit 0.23.0 und 0.13.x bis 0.22.0 arbeiten zusammen, und bestehende Konfigurationen laufen weiter.

### Hinzugefügt

- **Rückmeldungen aus dem Alltag:** Kommt dieselbe Unterhaltung binnen 10 Minuten noch einmal, wie bei „Neu generieren“ in Open WebUI, gilt die vorige Antwort als Nutzer-Rückmeldung „schlecht“ (`feedback.regenerate`, standardmäßig an). Mit `feedback.openwebui` (URL und API-Schlüssel eines Admin-Kontos) liest der Knoten die Daumen aus Open WebUI und ordnet sie über ihren Text seinen Antworten zu. Prüffälle einer Anfrage zählen jetzt auch dann für das Muster, wenn die Synthese die Antwort lieferte. ([Kooperation](../spec/de/cooperation.md) § 2.6, [Nutzung](../docs/de/usage.md#rückmeldungen-und-kompetenzprofil))

### Geändert

- **Gelernte Auswahl ist Standard** (`cooperation.selection: bandit`): Das Kompetenzprofil besetzt Ersteller und Prüfer, Kanarien prüfen die Agenten, Planer und Latenz-Regler nutzen das Profil. Das Muster einer Aufgabenart wählt der Bandit erst, wenn dort 20 gewichtete Rückmeldungen eingegangen sind (`cooperation.min_feedback`); bis dahin gilt wie bisher `tasks.pattern`, ohne Erkundung. Wo die Kaskade den Qualitäts-Sollwert günstiger erreicht, wählt der Bandit sie dann. `cooperation.selection: rules` behält das bisherige Verhalten. ([Kooperation](../spec/de/cooperation.md) § 3.5)

### Behoben

- **Rückmeldung zu einem Schritt nach einer Ersatzanfrage:** Das Kompetenzprofil ließ abgebrochene Versuche weg, sodass der Index in `steps[]` bei `POST /v1/feedback` oder aus Prüffällen auf den falschen Schritt zeigen konnte. Abgebrochene Versuche bleiben jetzt in der Liste und zählen nur weder als Erfolg noch als Fehlschlag.

### Hinweise zum Umstieg

- **Die gelernte Auswahl ist jetzt an,** sofern die Konfiguration `cooperation.selection` nicht setzt. Ersteller und Prüfer besetzt das Kompetenzprofil, und Kanarien schicken bis zu 5 % zusätzliche Teilaufträge (Neulinge 20 %) an eigene und vertraute Agenten; `cooperation.canary_rate: 0` schaltet sie ab, `cooperation.selection: rules` stellt das bisherige Verhalten ganz wieder her. Das Muster bleibt `tasks.pattern`, bis eine Aufgabenart 20 gewichtete Rückmeldungen hat.
- **Ein Knoten mit nur einer Modellfamilie** antwortet jetzt mit `single` statt `draft_verify_synthesize`, weil ein Prüfer einer anderen Familie fehlt; `cooperation.selection: rules` behält das alte Muster.
- **„Neu generieren“ zählt als Rückmeldung:** Dieselbe Unterhaltung binnen 10 Minuten markiert die vorige Antwort als schlecht. Anwendungen, die absichtlich gleiche Anfragen schicken, schalten das mit `feedback.regenerate: false` ab.
- **Bewertungen aus Open WebUI** brauchen den API-Schlüssel eines Admin-Kontos (`feedback.openwebui`); zugeordnet werden nur Antworten unter den letzten 1.024 Aufträgen des Knotens.

## [0.22.0] – 2026-12-16

Der Schwarm kann jetzt vorlesen: Sprachmodelle wie Qwen3-TTS auf einem Knoten bedienen über `/v1/audio/speech` alle Knoten deines Netzes, etwa für Open WebUI, und lange Texte sprechen mehrere Anbieter gleichzeitig. Ein Anbieter, der einen Schritt annimmt, aber stumm bleibt, weil er sein Modell noch lädt oder sein Laptop eingeschlafen ist, hält die Antwort nicht mehr auf: Nach 20 s ohne erstes Token bekommt der nächste Kandidat denselben Schritt. Das Protokoll bleibt bei Version 0.1; Knoten mit 0.22.0 und 0.13.x bis 0.21.0 arbeiten zusammen, und bestehende Konfigurationen laufen ohne Änderung weiter.

### Hinzugefügt

- **Sprachausgabe über den Schwarm:** `POST /v1/audio/speech` im Format der OpenAI-Sprach-API, auch über den Fernzugriff. Sprachmodelle wie Qwen3-TTS tragen die Fähigkeit `audio.speech` und ihre `voices` und bekommen keine Chat-Aufträge. Lange Texte werden an Satzenden geteilt, von Anbietern desselben Modells gleichzeitig gesprochen und im gewünschten Format zusammengefügt (standardmäßig `mp3`); fällt ein Anbieter aus, übernimmt ein anderer Anbieter desselben Modells. Der Knoten bleibt je Stimmenname bei seiner Wahl von Modell und Stimme, damit die Stimme nicht mitten in einer Antwort wechselt, die Open WebUI Satz für Satz schickt; `tasks.speech_voices` ordnet Namen wie `alloy` Stimmen der eigenen Modelle zu. Die Sprachausgabe folgt der Freigabeklasse wie Chat-Text, `reduced` zählt als `trusted`. Getestet mit Qwen3-TTS in vLLM-Omni auf zwei Anbietern: 3.825 Zeichen deutscher Text vollständig in 36 s statt 123 s nacheinander, 6 ms mehr je Satz als direkt. ([Sprachausgabe](../spec/de/speech.md), [Nutzung](../docs/de/usage.md#sprachausgabe))
- **Ersatzanfrage bei stummen Anbietern:** Nimmt ein Anbieter einen Schritt an, schickt aber innerhalb eines Zeitlimits kein erstes Token, etwa weil er sein Modell noch lädt oder sein Laptop eingeschlafen ist, geht derselbe Teilauftrag zusätzlich an den nächsten Kandidaten; der erste mit Text gewinnt, der andere wird abgebrochen und bekommt keine Quittung. Das Zeitlimit ist `tasks.first_token_timeout_s` (Vorgabe 20 s, 0 = aus), bis der Knoten den Anbieter gemessen hat, danach das Dreifache seiner üblichen Zeit bis zum ersten Token. Nicht bei Schritten mit Werkzeugen. Abgebrochene Versuche stehen in `steps[]` als `cancelled` und zählen nicht im Kompetenzprofil. Mit Ollama getestet: Mit 1 s Zeitlimit kostete ein entladenes Modell 1,1 s statt 3,1 s und ein eingefrorener Anbieter 1,1 s statt 36 s. ([Kooperation](../spec/de/cooperation.md) § 4.4, [Issue #13](https://github.com/rainer-sharp/Ai-Swarms.net/issues/13))

### Geändert

- **Container-Image-Variante `tools`:** Die Variante mit `ffmpeg` enthält jetzt auch `poppler-utils` und Schriften, sodass ein Gateway im Container PDFs für die Texterkennung lesen kann; bauen mit `docker build --target tools -t swarmainet:tools .` (etwa 260 MB). Der frühere Name `--target audio` baut dasselbe. ([Installation](../docs/de/installation.md), [Nutzung](../docs/de/usage.md#texterkennung-ocr))

### Hinweise zum Umstieg

- **Sprachausgabe** nutzt nur Anbieter mit 0.22.0; Knoten mit älteren Versionen melden keine Stimmen. Die Knoten mit Sprachmodellen also aktualisieren und bei jedem Sprachmodell unter `voices` seine Stimmen eintragen, die Standardstimme zuerst; ein Modell mit `audio.speech` ohne `voices` hält den Knoten beim Start an.
- **Opus, AAC und FLAC** brauchen bei Texten, die länger als ein Teil sind, `ffmpeg` auf dem Knoten mit dem Gateway (Container-Image-Variante `tools`); ohne es geben solche Anfragen 501. MP3, WAV und PCM gehen ohne.
- **Ersatzanfragen sind standardmäßig an** (`tasks.first_token_timeout_s: 20`). Chat-Schritte fordern jetzt bei Anbietern immer Zwischenstände an, auch wenn die Anwendung nicht streamt. Wer das bisherige Verhalten behalten will, setzt den Schlüssel auf `0`.

## [0.21.0] – 2026-12-16

Embedding-, Reranking- und OCR-Modelle auf einem Knoten bedienen jetzt alle Knoten deines Netzes, sodass die Dokumentsuche in Open WebUI ganz über den Schwarm laufen kann. Mit eingeschalteter gelernter Auswahl hält der Knoten außerdem die Antwortzeiten nahe an einem Sollwert: Prüfer und Synthese antworten zuerst ohne Nachdenken, bevor der Aufwand sinkt. Das Protokoll bleibt bei Version 0.1; Knoten mit 0.21.0 und 0.13.x bis 0.20.0 arbeiten zusammen, und bestehende Konfigurationen laufen ohne Änderung weiter.

### Hinzugefügt

- **Embeddings über den Schwarm:** `POST /v1/embeddings` im OpenAI-Format, auch über den Fernzugriff. Ein Embedding-Modell auf einem Knoten bedient alle Knoten des Netzes, etwa für die Dokumentsuche in Open WebUI. Die Anwendung nennt das Modell; ein Fingerabdruck sorgt dafür, dass eine Anfrage nie an ein anderes Modell mit gleichem Namen geht, denn dessen Vektoren passten nicht zum vorhandenen Index. Große Stapel werden geteilt und nach freien Plätzen und Tempo der Anbieter verteilt; fällt ein Anbieter aus, übernehmen die anderen. Höchstens `trusted`. Mit Open WebUI getestet: dieselben Treffer wie bei direkter Anbindung, ein Stapel 5 bis 9 % langsamer als direkt. ([Retrieval](../spec/de/retrieval.md), [Nutzung](../docs/de/usage.md#embeddings))
- **Reranking über den Schwarm:** `POST /v1/rerank` im Format von llama.cpp, vLLM und dem externen Reranker von Open WebUI, auch über den Fernzugriff. Ein Reranking-Modell auf einem Knoten sortiert die Treffer der Dokumentsuche für alle Knoten deines Netzes. Wie bei Embeddings nennt die Anwendung das Modell, und ein Fingerabdruck stellt sicher, dass eine Anfrage nie an ein anderes Modell mit gleichem Namen geht. Bis zu 64 Dokumente gehen ungeteilt an einen Anbieter; fällt ein Anbieter aus, übernimmt sofort ein anderer. Höchstens `trusted`. Getestet mit Qwen3-Reranker in llama.cpp und Open WebUI: dieselben Treffer wie bei direkter Anbindung, 5 ms mehr. ([Retrieval](../spec/de/retrieval.md) § 8, [Nutzung](../docs/de/usage.md#reranking))
- **Texterkennung (OCR) über den Schwarm:** `POST /v1/ocr` für Bilder und PDFs im Format der Mistral-OCR-API, die Open WebUI als Engine zur Inhaltsextraktion nutzt, auch über den Fernzugriff. OCR-Modelle wie GLM-OCR tragen die Fähigkeit `vision.ocr` und bekommen keine Chat-Aufträge. Der Knoten rendert PDFs seitenweise mit `pdftoppm` und verteilt die Seiten auf alle OCR-Anbieter deines Netzes; fällt einer aus, übernimmt ein anderer. Im Chat liest zuerst ein OCR-Modell die Bilder, wenn kein Modell, das die Anfrage nehmen darf, Bilder versteht (`tasks.image_ocr`: `fallback`, `always`, `never`), damit Textmodelle Fragen zu einer Rechnung oder einem Scan beantworten können. Höchstens `trusted`, auch bei öffentlichen Anfragen. Getestet mit GLM-OCR in Ollama und Open WebUI: 20 eingescannte Seiten mit demselben Text wie direkt, 23 ms mehr je Seite. ([OCR](../spec/de/ocr.md), [Nutzung](../docs/de/usage.md#texterkennung-ocr))
- **Latenz-Regler:** Mit `cooperation.selection: bandit` und `cooperation.targets.<kategorie>.latency_p90_s` hält der Knoten die p90-Antwortzeit der Kategorie nahe am Sollwert. Er lässt zuerst den Prüfer ohne Nachdenken antworten, dann Synthese und Planer, und begrenzt erst danach den Aufwand bis hinunter zu `single`; der Qualitäts-Sollwert geht immer vor, und die Frist einer Anfrage schließt Muster aus, die nachweislich zu langsam sind. Neues Protokollfeld `limits.thinking`. Getestet mit Qwen3.8 Flash, `llama3.1:8b` und `gemma3:4b`: p90 bei allgemeinen Anfragen von 43,5 auf 21,1 s (Sollwert 20 s), bei Code von 97 auf 42 s (Sollwert 60 s); der Prüfer ohne Nachdenken fand in einer kleinen Prüfung alle bekannten Fehler. ([Kooperation](../spec/de/cooperation.md) § 4.3, [Nutzung](../docs/de/usage.md#rückmeldungen-und-kompetenzprofil))
- **Planer mit Kompetenzprofil:** Mit `cooperation.selection: bandit` gibt `decompose` nur Teile ab, die ein anderes Modell nachweislich besser kann oder die dem planenden Modell fehlen. Der Koordinator prüft den Plan am Kompetenzprofil: Er verwirft Zerlegungen ohne Nutzen und fasst die übrigen Teile zu einer Teilaufgabe zusammen. Der Planer selbst erfährt nichts aus dem Profil, ein fremder also auch nicht. `graph[]` in der Antwort nennt die Einschätzung in `fit`. ([Kooperation](../spec/de/cooperation.md) § 6.3)

### Geändert

- **Pläne kleiner Modelle:** Namen von Teilaufgaben mit unüblichen Zeichen oder mehr als 16 Zeichen machen einen Plan nicht mehr ungültig; sie werden ersetzt.
- **Gemessen vor angegeben:** Mit `cooperation.selection: bandit` kommt ein gesichert besser gemessenes Modell vor einem, das die Fähigkeit nur in seiner Konfiguration angibt, in jedem Muster außer der Kaskade. Für die Messdaten bekommen allgemeine Modelle auch Kanarienaufgaben im Rechnen und in Python-Code, wenn ein anderes Modell diese Fähigkeiten angibt.
- **Grenze für den Planer:** Er bekommt höchstens die Hälfte der verbleibenden Zeit eines Auftrags und höchstens 16.384 Ausgabe-Tokens. Kleine Modelle schrieben manchmal endlos, und für die Antwort blieb keine Zeit.

### Behoben

- **Code ohne erkannte Sprache:** Der Router nennt solche Anfragen `code`; Bandit, Qualitätsregler und Latenz-Regler zählten sie als `general`. Jetzt zählen sie als Code.

### Hinweise zum Umstieg

- **Embeddings, Reranking und OCR** nutzen nur Anbieter mit 0.21.0; Knoten mit älteren Versionen melden solche Modelle nicht. Die Knoten mit diesen Modellen also aktualisieren.
- **PDFs für OCR** brauchen `pdftoppm` und `pdfinfo` (Paket `poppler-utils`) auf dem Knoten mit dem Gateway; ohne sie gehen nur Bilder, PDFs geben 501. Die Container-Images enthalten sie nicht.
- **`latency_p90_s` wirkt jetzt:** Der Schlüssel war bisher reserviert. Ist er in `cooperation.targets` gesetzt und `cooperation.selection` auf `bandit`, lässt der Knoten jetzt Rollen ohne Nachdenken antworten und begrenzt den Aufwand, wenn die Kategorie zu langsam ist. Wer das bisherige Verhalten behalten will, entfernt den Schlüssel.
- **Anbieter mit älteren Versionen** ignorieren `limits.thinking` und denken weiter nach; der Latenz-Regler misst sie als langsamer.

## [0.20.0] – 2026-12-13

Der Schwarm erkennt Code und Mathe jetzt auch in englischen Anfragen und schickt sie an die Modelle, die das gut können; bisher kannten die Regeln fast nur deutsche Stichwörter. Auf Wunsch ordnet ein kleines eigenes Modell die Anfragen ein, die die Regeln nicht erkennen. Das Protokoll bleibt bei Version 0.1; Knoten mit 0.20.0 und 0.13.x bis 0.19.x arbeiten zusammen, und bestehende Konfigurationen laufen ohne Änderung weiter.

### Hinzugefügt

- **Router-Modell (Opt-in):** Mit `cooperation.router_agent` ordnet ein kleines eigenes oder vertrautes Modell Anfragen ein, die die Stichwortregeln nicht als Code oder Mathe erkennen. Fremde Knoten fragt der Router nie. Antwortet das Modell nicht binnen 2 s, gelten die Regeln. Die Antwort nennt in `routed_by`, wer die Aufgabenart bestimmt hat. Mit `llama3.1:8b` waren 189 von 190 neuen Beispielen richtig eingeordnet, mit den Regeln allein 181; ein Aufruf dauert etwa 0,16 s. ([Kooperation](../spec/de/cooperation.md) § 3.4)
- **Beschreibung des öffentlichen Startknotens:** was `seed.ai-swarms.net` tut, was er sieht (weder Anfragen noch Antworten), was bei einem Ausfall passiert und wie man einen eigenen betreibt; aus der README verlinkt. ([Netzarten](../docs/de/networks.md#der-öffentliche-startknoten))

### Behoben

- **Suche nach Bildmodellen im offenen Netz:** Bei einer öffentlichen Bilderzeugung suchte der Knoten nach allgemeinen Modellen statt nach Bildmodellen. Suche und Auswahl verwenden jetzt dieselbe Aufgabenart.
- **Code und Mathe in englischen Anfragen erkennen:** Der Router kannte fast nur deutsche Stichwörter. „Write a program“ oder „what is the derivative“ galten deshalb als allgemeine Fragen und gingen nicht an das Code- oder Mathemodell. Daten wie `2026-12-13`, Uhrzeiten und Telefonnummern galten dagegen als Rechnung. Die Regeln decken jetzt beide Sprachen ab; von 45 englischen Beispielen, die nicht zum Anpassen dienten, ordnen sie 38 statt 20 richtig ein.
- **`install.sh` startet auch Dienste aus der Vorlage neu:** Es erkannte nur systemd-Benutzerdienste, deren `ExecStart` das Programm mit vollem Pfad nennt, wie `swarmainet setup` es schreibt. Dienste aus der Vorlage in `deploy/linux`, die `%h/.local/bin/swarmainet` schreibt, liefen mit der alten Fassung weiter, und das Skript meldete „keine laufenden Dienste“.

### Hinweise zum Umstieg

- **Englische Code- und Matheanfragen** beantwortet jetzt möglicherweise ein anderes Modell als bisher: das Code- oder Mathemodell statt eines allgemeinen. Einzustellen ist dafür nichts.
- **Vor dem Einschalten des Router-Modells:** Der Modellserver muss das Router-Modell neben dem antwortenden Modell geladen halten. Hält Ollama nur ein Modell geladen, verdrängen sich beide gegenseitig, der Router antwortet zu spät, und es gelten die Regeln. Abhilfe schafft `OLLAMA_MAX_LOADED_MODELS=2` oder ein eigener Modellserver, beides braucht mehr Speicher.

## [0.19.1] – 2026-12-08

Ein neuer Knoten im offenen Netz ohne eigenes Modell bekommt jetzt gleich Antworten, auch aus Open WebUI: `swarmainet setup` fragt, wohin eigene Anfragen gehen dürfen, statt jede Anfrage auf eigenen und vertrauten Geräten zu halten. Das Protokoll bleibt bei Version 0.1; Knoten mit 0.19.1 und 0.13.x bis 0.19.0 arbeiten zusammen.

### Behoben

- **Erste Anfrage im offenen Netz:** Ein neuer Knoten im offenen Netz ohne eigenes Modell behielt die voreingestellte Freigabeklasse `trusted` und beantwortete jede Anfrage mit Fehler 400, auch in Open WebUI, wo sich kein Header setzen lässt. `swarmainet setup` fragt jetzt beim offenen Netz, wohin eigene Anfragen gehen dürfen: ohne eigenes Modell voreingestellt `public`, mit eigenem `reduced`; wer nein sagt, behält `trusted`. Die Fehlermeldung nennt die Einstellung `tasks.privacy_class` und ist bei einer englischen Anfrage englisch. Getestet mit einem frischen Knoten im offenen Netz: Antwort von einem öffentlichen Anbieter in 2,5 s. ([Installation](../docs/de/installation.md#schnellstart))

### Hinweise zum Umstieg

- **Vorhandene Knoten im offenen Netz** behalten ihre Freigabeklasse. Beantwortet ein Knoten ohne eigenes Modell jede Anfrage mit Fehler 400, in seiner Konfiguration `tasks.privacy_class: public` setzen und ihn neu starten – aber nur, wenn das Gefragte von Fremden gesehen werden darf.

## [0.19.0] – 2026-12-08

Der Schwarm antwortet jetzt in der Sprache der Frage: Eine englische Anfrage bekommt englische Befunde des Prüfers, eine englische Antwort und englische Überschriften im Denkbereich, eine deutsche bleibt deutsch. Bisher kamen Teile der Antworten auf englische Fragen auf Deutsch, weil die Anweisungen an die Modelle deutsch sind. Die README zeigt jetzt auf den ersten Blick, worum es geht: eine Übersicht über Knoten an mehreren Standorten und in Gruppen und eine animierte Terminal-Demo eines echten Laufs über zwei Knoten. Das Protokoll bleibt bei Version 0.1; Knoten mit 0.19.0 und 0.13.x bis 0.18.x arbeiten zusammen, und bestehende Konfigurationen laufen ohne Änderung weiter.

### Geändert

- **README:** ein neuer erster Bildschirm mit einer Übersichtsgrafik (ein Knoten je Standort oder Mitglied, weitere Rechner als Modellserver, verbunden über das Internet ohne zentralen Server), der Installation mit einem Befehl und einer animierten Demo einer echten Anfrage: Entwurf auf einem Knoten, Prüfung auf einem anderen mit den gefundenen Mängeln, Überarbeitung.

### Behoben

- **Antworten in der Sprache der Anfrage:** Die Anweisungen an Prüfer, Synthese, Planer, Minimierung und Bilderfassung sind deutsch und sagten nicht, in welcher Sprache geantwortet werden soll. Auf eine englische Frage kamen Befunde des Prüfers und Teile der Endantwort oft auf Deutsch. Der Knoten erkennt jetzt die Sprache der letzten Nutzernachricht (Englisch oder Deutsch, sonst „die Sprache der Aufgabe“) und nennt sie in jeder Anweisung; Bildbeschreibungen für die Bilderzeugung bleiben englisch. Getestet mit einer englischen und einer deutschen Anfrage: Antwort und Befunde in der Sprache der Frage.
- **Überschriften im Denkbereich in der Sprache der Anfrage:** Bei einer englischen Anfrage heißen die Schritte jetzt „Draft“, „Review“, „Revision“, „Synthesis“ usw., und auch Hinweise wie „Verdict: flaws“, „Subtask a: done“ und der Trenner nach einer verworfenen Fassung sind englisch; sonst bleibt alles deutsch. Einschränkungen im Feld `swarmainet.limitations` und die Protokolle bleiben deutsch.
- **Englische Anweisungen für Prüfer und Synthese:** Bei einer englischen Anfrage bekommen sie ihre Anweisung jetzt auf Englisch. Ein kleines Modell schrieb sonst trotz Sprachhinweis „Offene Risiken“ ans Ende einer englischen Antwort, weil es der deutschen Formulierung folgte.

## [0.18.0] – 2026-12-08

Im gegenseitigen Kredit zählt geprüfte Arbeit jetzt mehr als viele Tokens: Ein Knoten hebt das Konto eines fremden Anbieters, dessen Ergebnis eine objektive Prüfung bestand, aus einer seltenen Fähigkeit kam oder dessen Prüferurteil sich bestätigte, und senkt es bei einer gescheiterten Prüfung. Die Boni sind lokal, niemand kann sie einfordern. Relay-Quittungen sind spezifiziert, aber zurückgestellt, bis Relays anderer im offenen Netz laufen. Das Protokoll bleibt bei Version 0.1; Knoten mit 0.18.0 und 0.13.x bis 0.17.x arbeiten zusammen, und bestehende Konfigurationen laufen ohne Änderung weiter.

### Hinzugefügt

- **Gegenseitiger Kredit, Stufe 3: Boni** ([Kredit](../spec/de/credit.md) § 6.1): Geprüfte Arbeit zählt mehr. Ein Ergebnis eines fremden Anbieters, das eine objektive Prüfung bestand (Kanarie, Prüffälle, Rückmeldung mit `objective`) oder von einem bewährten Prüfer `ok` bekam, Arbeit in einer seltenen Fähigkeit (höchstens zwei bekannte Anbieter, schon bewertet, kein negatives Signal) und ein später bestätigtes Prüferurteil heben die Einheiten seiner Quittung um die Hälfte; eine gescheiterte Prüfung halbiert sie; zusammen × 0,5 bis × 2. Boni sind lokal, werden zum Zeitpunkt der Quittung gebucht, damit sie mit ihr verblassen, und stehen in einem Journal (`credit-bonus.jsonl`) neben den Quittungen. `GET /api/credit` zählt sie unter `bonuses`. Relay-Quittungen sind spezifiziert, aber zurückgestellt, bis Relays anderer im offenen Netz laufen. ([Nutzung](../docs/de/usage.md))

## [0.17.0] – 2026-12-08

Der Fernzugriff lässt sich jetzt verschlüsseln: Ein Hub, den Geräte, Container und Agenten aus dem lokalen Netz nutzen, spricht auf Wunsch HTTPS, mit einer eigenen Zertifizierungsstelle, die `swarmainet setup` anlegt und die nichts anderes als private Adressen und den Namen des Hubs beglaubigen kann, oder mit einem eigenen Zertifikat. Auf Hardware getestet mit Open WebUI in Docker. TLS ist standardmäßig aus; bestehende Hubs laufen unverändert weiter. Das Protokoll bleibt bei Version 0.1; Knoten mit 0.17.0 und 0.13.x bis 0.16.x arbeiten zusammen.

### Hinzugefügt

- **Optionales TLS für den Fernzugriff** ([Fernzugriff](../spec/de/remote-access.md) § 8): `remote.tls: auto` legt auf dem Hub eine eigene Zertifizierungsstelle an (`remote-ca.pem`) und spricht nur noch HTTPS (TLS 1.2 oder neuer) mit einem Zertifikat für alle Adressen des Hubs, neu ausgestellt, wenn eine Adresse dazukommt. Namensbeschränkungen verhindern, dass die Zertifizierungsstelle etwas anderes beglaubigt als private Adressen und den Namen des Hubs, nie Namen im Internet. `remote.tls: files` nutzt ein eigenes Zertifikat (`tls_cert`, `tls_key`) und übernimmt erneuerte Dateien innerhalb einer Minute. `swarmainet setup` fragt danach, auch bei einem Hub mit schon eingeschaltetem Fernzugriff, und nennt Datei und Fingerabdruck; der Status zeigt die Betriebsart. Standardmäßig aus. Auf Hardware getestet mit Open WebUI in Docker auf dem Hub (Vertrauen in die Zertifizierungsstelle über `SSL_CERT_FILE`, siehe Nutzung). ([Nutzung](../docs/de/usage.md#fernzugriff-aus-dem-lokalen-netz))

### Hinweise zum Umstieg

- **Laufenden Hub auf TLS umstellen:** `swarmainet setup` bietet das bei einem Hub mit schon eingeschaltetem Fernzugriff an; Port, Clients und Schlüssel bleiben. Jeder Client muss danach `https://` verwenden und einmal `remote-ca.pem` des Hubs vertrauen; für Open WebUI in Docker siehe [Nutzung](../docs/de/usage.md#fernzugriff-aus-dem-lokalen-netz). Mit TLS nimmt der Hub kein einfaches HTTP mehr an.

## [0.16.0] – 2026-12-08

Der Schwarm lässt sich jetzt aus dem ganzen lokalen Netz nutzen: Ein Knoten wird zum Hub, den Geräte, Container und Agenten mit einem eigenen Schlüssel erreichen, ohne jeweils einen Knoten zu betreiben. Aus dem Netz erreichbar ist nur die OpenAI-API; die Verwaltung bleibt auf localhost. Private, Gruppen- und öffentliche Netze bleiben getrennt, ein Hub je Netzart. Auf Hardware getestet mit Open WebUI in Docker und einem zweiten Rechner. Das Protokoll bleibt bei Version 0.1; Knoten mit 0.16.0 und 0.13.x bis 0.15.x arbeiten zusammen.

### Hinzugefügt

- **Fernzugriff auf die OpenAI-API** ([Fernzugriff](../spec/de/remote-access.md)): Geräte, Container und Agenten im lokalen Netz nutzen die OpenAI-API eines Hubs mit einem Schlüssel je Client, statt jeweils einen Knoten zu betreiben. `remote.enabled` und `remote.listen` (nur private Adressen, `private:PORT` für alle, etwa LAN und Docker-Brücke); `swarmainet client add|list|revoke` legt Schlüssel an (einmal angezeigt, nur der Hash gespeichert) und widerruft sie ohne Neustart. Erreichbar ist nur `/v1`, die Verwaltung bleibt auf `node.gateway`; Freigabeklasse und parallele Anfragen je Client, Aufträge an ihren Client gebunden, Sperre nach 10 Fehlversuchen. Ein Hub gehört zu genau einem Schwarmnetz: privat, Gruppe und öffentlich laufen als getrennte Instanzen. `swarmainet setup` fragt danach, auch bei einer vorhandenen Konfiguration, und legt den ersten Client an; später erscheinende Adressen (etwa die Docker-Brücke) übernimmt der Knoten innerhalb von 30 s. Vorerst ohne TLS. Auf Hardware getestet: Open WebUI in Docker auf dem Hub und ein zweiter Rechner im LAN mit je eigenem Schlüssel; ein widerrufener Schlüssel wurde nach 0,8 s abgelehnt. ([Nutzung](../docs/de/usage.md#fernzugriff-aus-dem-lokalen-netz), [Konfiguration](../docs/de/configuration.md))

### Hinweise zum Umstieg

- **Fernzugriff ist standardmäßig aus;** bestehende Konfigurationen laufen unverändert weiter. `swarmainet setup` bietet ihn auch bei einer vorhandenen Konfiguration an und ändert dann nur den Abschnitt `remote:`.
- **Ein Hub gehört zu genau einem Schwarmnetz:** Mit `remote.enabled` muss `node.networks` leer sein, sonst startet der Knoten nicht. Ein Knoten in mehreren Netzen läuft ohne Fernzugriff weiter wie bisher.
- **Firewall:** Unter Linux muss der Port der Fernadresse eventuell freigegeben werden (etwa mit `ufw`, siehe [Nutzung](../docs/de/usage.md#fernzugriff-aus-dem-lokalen-netz)); unter Windows deckt ihn die Regel ab, die `setup` anlegt.

## [0.15.1] – 2026-12-07

Die Aktualisierung eines Knotens unter Windows funktioniert jetzt zuverlässig: Nach einer Aktualisierung startet der Knoten wieder, statt bis zum nächsten Hochfahren aus zu bleiben, und Fehler, die einen Knoten ohne Konsole beenden, landen in seiner Protokolldatei. Das Protokoll bleibt bei Version 0.1; Knoten mit 0.15.1 und 0.13.x bis 0.15.0 arbeiten zusammen.

### Behoben

- **Windows: Neustart nach einer Aktualisierung:** `install.ps1` stoppte die laufende Aufgabe und startete sie sofort wieder. Der alte Knoten, der sich geordnet beendete, hielt seine Ports noch einige Sekunden, nachdem die Aufgabe schon als beendet galt; der neue konnte deshalb nicht starten, und der Knoten blieb bis zum nächsten Hochfahren aus. Installationsskript und `swarmainet setup` warten jetzt, bis der alte Prozess beendet ist (nach 30 s beenden sie ihn), starten die Aufgabe und prüfen einige Sekunden später, ob sie noch läuft. Getestet auf einer Windows-VM.
- **Fehler in der Protokolldatei:** Mit `-log` schreibt ein Befehl, der mit einem Fehler endet, diesen jetzt auch ins Protokoll; eine geplante Aufgabe hat keine Konsole, auf der er erschiene.
- **Windows: Protokoll lesen:** Der Befehl, den `setup` anzeigt, liest das Protokoll als UTF-8 (`Get-Content -Encoding UTF8`); Windows PowerShell 5.1 zeigte Umlaute sonst falsch an.

## [0.15.0] – 2026-12-07

AI-Swarms.net lässt sich jetzt auch unter Windows in einem Schritt einrichten: Ein PowerShell-Befehl installiert das neueste Release, und `swarmainet setup` lässt den Knoten als geplante Aufgabe mit dem Rechner starten, ohne Anmeldung und ohne Fenster. Getestet auf einer Windows-VM, einschließlich eines Auftrags an einen fremden Anbieter im offenen Netz. Das Protokoll bleibt bei Version 0.1; Knoten mit 0.15.0 und 0.13.x oder 0.14.x arbeiten zusammen, und bestehende Konfigurationen laufen ohne Änderung weiter.

### Hinzugefügt

- **Einrichtung unter Windows** (Ein-Klick-Client): [`install.ps1`](../install.ps1) installiert das neueste Release aus der PowerShell ohne Administratorrechte, prüft es gegen `SHA256SUMS`, trägt das Programm in den `PATH` des Benutzers ein und startet `swarmainet setup`. Dort legt `setup` statt eines systemd-Dienstes eine geplante Aufgabe an: Sie startet den Knoten beim Hochfahren als der Benutzer, ohne gespeichertes Kennwort und ohne Fenster, mit einer Firewall-Regel für private und Domänennetze, nach einer Bestätigung der Benutzerkontensteuerung; ohne Installationsskript gestartet, trägt es den Programmordner selbst in den `PATH` ein. Die Konsole zeigt Umlaute richtig an (UTF-8). Getestet auf einer Windows-VM: Start beim Hochfahren ohne Anmeldung, Aktualisieren eines laufenden Knotens, Pfade mit Leerzeichen, ein public-Auftrag an einen fremden Anbieter im offenen Netz. ([Installation](../docs/de/installation.md#windows))
- **Protokoll in eine Datei:** `swarmainet run -log DATEI` hängt das Protokoll an eine Datei an statt an die Konsole, für Dienste ohne Konsole; ab 10 MiB verschiebt ein Start die alte Datei nach `DATEI.1`.

### Behoben

- **Umlaute in Windows PowerShell 5.1:** Die JSON-Antworten des Gateways nennen jetzt ihren Zeichensatz (`application/json; charset=utf-8`). Ohne ihn las `Invoke-RestMethod` in Windows PowerShell 5.1 die UTF-8-Antwort als ISO-8859-1 und zeigte „gewÃ¤hlt“ statt „gewählt“. Streaming (`text/event-stream`) ist per Definition UTF-8 und bleibt unverändert.

### Hinweise zum Umstieg

- **`install.ps1` ist mit diesem Release neu;** unter Windows installiert es ab 0.15.0. Ein vorher von Hand eingerichteter Knoten läuft weiter wie bisher; `swarmainet setup` ergänzt bei einer vorhandenen Konfiguration die geplante Aufgabe, ohne die Konfiguration zu ändern.
- **Clients, die den Content-Type exakt vergleichen,** erhalten bei JSON-Antworten des Gateways jetzt `application/json; charset=utf-8` statt `application/json`.

## [0.14.1] – 2026-12-07

Die RAM-Reserve hält Knoten nicht mehr davon ab, für andere zu rechnen, wenn ihr Modell auf einem anderen Rechner läuft, und `swarmainet setup` bemisst sie nach dem Arbeitsspeicher des Rechners, statt überall 16 GiB freien Speicher zu verlangen. Außerdem hat der gegenseitige Kredit seinen Hardware-Test bestanden: Zusammen mit der Simulation ist das Gate der Kredit-Stufen 1 und 2 erfüllt. Das Protokoll bleibt bei Version 0.1; Knoten mit 0.14.1, 0.14.0 und 0.13.x arbeiten zusammen.

### Hinzugefügt

- **Hardware-Test des Kredits:** drei Knoten im offenen Testnetz, eingerichtet mit `swarmainet setup`: Ein Peer, der nur angefragt hat, bekam den Unchoking-Anteil des Anbieters (etwa 101 s Slot-Zeit in 15 Minuten, unter der Grenze von 149 s) und wurde zweimal mit `kredit ausgeschöpft` abgelehnt; ein Peer, der vorher geleistet hatte, wurde frei bedient (39 von 42 Anfragen, keine Kreditablehnung). Zusammen mit der Simulation ist das Gate der Kredit-Stufen 1 und 2 erfüllt. ([Bericht](../bench/de/report-credit-hw.md))

### Geändert

- **RAM-Reserve nur, wo Modelle laden:** `resources.hardware.ram_reserve_gib` schützt davor, dass ein fremder Auftrag auf diesem Rechner ein Modell lädt. Für Backends auf anderen Rechnern gilt sie nicht mehr (erkannt an der URL: nicht localhost und keine Adresse dieses Rechners; ein nicht auflösbarer Name gilt als lokal), wie schon bei `preloaded`. Bisher mussten 16 GiB frei sein, auch wenn das Modell auf einem eigenen KI-Server lief, und Knoten mit weniger freiem Speicher nahmen gar keine fremden Aufträge an.
- **`swarmainet setup` bemisst die RAM-Reserve:** ein Viertel des Arbeitsspeichers, 2 bis 16 GiB, statt 16 GiB auf jedem Rechner; ein Server auf dem vLLM-Port wird als `preloaded` markiert. ([Konfiguration](../docs/de/configuration.md))

## [0.14.0] – 2026-12-07

Ein Knoten lässt sich jetzt in einem Schritt einrichten: Unter Linux und macOS installiert ein Befehl das neueste Release und stellt einige Fragen – Netz, Modelle, Anbieten –, unter Linux läuft der Knoten danach als Dienst, der mit dem Rechner startet. Das ist der erste Teil des Ein-Klick-Clients aus Phase 4. Das Protokoll bleibt bei Version 0.1, Knoten mit 0.14.0 und 0.13.x arbeiten also zusammen; bestehende Konfigurationen laufen ohne Änderung weiter.

### Hinzugefügt

- **Einrichtung in einem Schritt** (erster Teil des Ein-Klick-Clients): `swarmainet setup` richtet einen Knoten in einem kurzen Dialog ein – Netz (offen, eigenes privates Netz oder Einladungslink), Modelle (findet Ollama, llama.cpp, LM Studio und vLLM auf ihren üblichen Ports; bei Ollama auch Kontextlänge, Werkzeuge und Bilder), Anbieten (im offenen Netz auch für Fremde, werktags nachts und am Wochenende oder immer), Programm in `~/.local/bin`, systemd-Benutzerdienst unter Linux – und zeigt Peer-ID und Verbindungen, sobald der Knoten läuft. Belegte Ports meidet es, so richtet `-config` eine weitere Instanz neben einem vorhandenen Knoten ein. Das neue [`install.sh`](../install.sh) installiert das neueste Release unter Linux und macOS ohne root und Go, prüft es gegen `SHA256SUMS` und startet `setup`; erneut ausgeführt, aktualisiert es das Programm und startet die laufenden Dienste neu. ([Installation](../docs/de/installation.md#schnellstart))

### Behoben

- **Beitritt zu einem privaten Netz nach `init -open`:** Die Konfiguration behielt die QUIC-Adressen des offenen Netzes, die private Netze nicht unterstützen; `join` behält jetzt nur die TCP-Adressen.

### Hinweise zum Umstieg

- **Installationsskript bei vorhandenen Knoten:** `install.sh` legt das Programm nach `~/.local/bin` und startet nur systemd-Benutzerdienste neu, deren `ExecStart` genau dieses Programm startet; anders gestartete Knoten (Terminal, Docker, anderer Pfad) laufen mit der alten Fassung weiter, bis Sie sie neu starten. Gibt es `~/.swarmainet/config.yaml`, startet es `setup` nicht.
- **`install.sh` kommt aus dem Zweig `main` und installiert das neueste Release;** eine bestimmte Version mit `SWARMAINET_VERSION=v0.14.0`.

## [0.13.0] – 2026-12-07

Phase 3 ist abgeschlossen, Phase 4 beginnt. Im offenen Netz bedient ein Anbieter Fremde jetzt nur im Verhältnis zu dem, was sie zurückgeben (gegenseitiger Kredit): Peers, die nichts beigetragen haben, teilen sich ein Zehntel seiner Slot-Zeit, gleich wie viele Identitäten sie anlegen; eine Simulation mit Trittbrettfahrern und einem Sybil-Angreifer bestätigt das. Anfragen können verdeckte Testfälle für Code mitbringen, die der Koordinator in einer Sandbox prüft und im Kompetenzprofil verbucht, und Code-Kanarien prüfen Coding-Agenten auf dieselbe Weise. Das Protokoll bleibt bei Version 0.1, Knoten mit 0.13.0 und 0.12.x arbeiten also zusammen (siehe Hinweise zum Umstieg). Bestehende Konfigurationen laufen ohne Änderung weiter; die Kreditgrenze ist standardmäßig an.

### Hinzugefügt

- **Gegenseitiger Kredit, Stufen 1 und 2** ([Kredit](../spec/de/credit.md)): Jeder Knoten berechnet aus seinen signierten Quittungen ein Konto je Peer – Einheiten aus Tokens (1000 erzeugte Tokens, gelesene zählen ein Viertel), alte Arbeit verblasst mit einer Halbwertszeit von 90 Tagen – und zeigt die Konten unter `GET /api/credit` und in der Weboberfläche. Ein fremder Peer wird frei nur bedient, wenn er etwas zurückgegeben hat und innerhalb seiner Kreditgrenze bleibt (20 Einheiten über dem Doppelten seiner Leistung). Peers, die noch nichts gegeben haben, und Peers jenseits ihrer Grenze teilen sich ein Zeitbudget (Unchoking: 10 % der Slot-Zeit, zugleich höchstens 10 % der Slots, je Peer ein Teilauftrag), neue Identitäten bringen also nichts. Die Ablehnung `kredit ausgeschöpft` nennt keinen Stand, Koordinatoren behandeln sie wie einen ausgelasteten Anbieter. Vertraute Peers, private Netze und Mitglieder eines Mitgliedsnetzes sind ausgenommen. Der Koordinator kappt die Tokenzahlen einer Quittung bei `max_tokens` und der Größe des Teilauftrags. Neue Einstellungen `credit.enforce` (standardmäßig an), `half_life_d`, `newcomer_units`, `growth`, `max_units`, `unchoke_share`, `members`. ([Konfiguration](../docs/de/configuration.md))
- **Simulation des Kredits:** mit den echten Konten und der echten Zulassung, 24 Stunden, 5 Startwerte: Trittbrettfahrer und ein Sybil-Angreifer mit neuer Identität je Anfrage bekommen 10 % der Kapazität statt 63 bis 77 % ohne Kredit, und ehrliche Knoten bekommen 99,99 bis 100 % ihrer Anfragen beantwortet. Die Simulation fand außerdem zwei Schwächen in einer ersten Fassung der Zulassung. ([Bericht](../bench/de/report-credit-sim.md))
- **Code-Prüfung in Aufträgen** ([Kooperation](../spec/de/cooperation.md) § 2.5): Eine Anfrage kann Paare aus Eingabe und Ausgabe im Body mitbringen (`swarmainet.checks`). Der Koordinator behält sie für sich, prüft den Code jedes Entwurfs und der endgültigen Antwort in der Sandbox, meldet das Ergebnis in `steps[].check` und `check` und verbucht es als objektives Signal im Profil, für Ersteller und für die Prüfer, die sie geprüft haben. Nur für Anfragen, die dieser Knoten koordiniert; ohne Sandbox sagt die Antwort `unavailable`. Auf Hardware bestand Inkling-2-Mini alle 43 geprüften Schritte, gemma3:4b und llama3.1:8b 15 von 18 und 11 von 16; die Besetzung wanderte im Lauf zu Inkling, und die kleinen Prüfer lösten 7 Fehlalarme aus und übersahen den einen falschen Entwurf. ([Benutzung](../docs/de/usage.md#code-prüfen), [Bericht](../bench/de/report-checks.md))
- **Sandbox für fremden Code** ([Sandbox](../spec/de/sandbox.md)): Ein Paket `internal/sandbox` führt Python-Code unter Linux in `bwrap` aus, mit Grenzen für Gesamtzeit, CPU-Zeit, Speicher, Ausgabe und Dateigröße, und meldet, welche Grenze erreicht wurde. Dateien kommen in ein größenbegrenztes tmpfs statt in ein Verzeichnis des Rechners. Tests prüfen jede Grenze und Ausbruchsversuche (Netz, Dateien und Umgebung des Rechners, Schreiben nach `/usr`). Das Urteil entsteht außerhalb der Sandbox aus Paaren von Eingabe und Ausgabe, sodass eine Antwort, die den Prozess mit Exit-Code 0 beendet oder das Harness verändert, nicht besteht; `swarmainet bench` nimmt solche Paare als `cases`. Die Sandbox dient nur internen Messungen (Code-Prüfungen, Code-Kanarien, `swarmainet bench`); eine WebAssembly-Sandbox für macOS und Windows ist zurückgestellt.
- **Code-Kanarien:** Wo die Sandbox läuft, prüfen Kanarien auch Agenten mit `code.python`: Ersteller schreiben eine Funktion, die zwei bis vier Umformungen einer Zeichenkette anwendet, und werden über Paare aus Eingabe und Ausgabe geprüft; Prüfer beurteilen einen Entwurf, der in der Hälfte der Fälle falsch ist. Auf Hardware lösten Inkling-2-Mini und qwen3.8 10 von 10, llama3.1:8b und gemma3:4b 5 von 10; Prüfer beanstandeten alle falschen Entwürfe. ([Kooperation](../spec/de/cooperation.md) § 2.3, [Bericht](../bench/de/report-code-canary.md))
- **Zeitgrenze für Kanarien einstellbar:** `cooperation.canary_timeout_s` (Standard 180 s, wie bisher). ([Konfiguration](../docs/de/configuration.md))
- **QR-Code als Bild:** `swarmainet invite -qr-png DATEI` und `swarmainet member invite -qr-png DATEI` schreiben den Einladungslink zusätzlich als QR-Code in ein neues PNG-Bild, etwa um ihn auf einem anderen Bildschirm zu zeigen oder auszudrucken. Die Datei ist nur für den Besitzer lesbar, eine vorhandene Datei wird nicht überschrieben. ([Netze](../docs/de/networks.md))
- **Glossar:** Begriffe aus Netz, Aufträgen, Rollen und Mustern, Kooperation, Prüfungen und Kredit, je mit Verweis auf das maßgebliche Dokument. ([Glossar](../docs/de/glossary.md))
- **Entwurf des Kanarien-Pools (Phase 4):** Kanarien aus Generatoren, die für jeden Einsatz eine neue Aufgabe mit berechneter Lösung erzeugen, damit vorab berechnete Antworten nicht helfen; jeder Knoten wählt selbst, wessen signierte Sammlungen von Generatoren er nutzt. Keine eigenen Aufgabensätze, um Qualität zu messen: In einem Probelauf löste das stärkste Modell des Testaufbaus alle erzeugten Aufgaben bis zur schwersten Stufe; Messungen nutzen deshalb vorhandene, anerkannte Benchmarks und Prüfungen echter Anfragen. ([Kanarien-Pool](../spec/de/benchmark-pool.md))

### Geändert

- **Gate von Phase 3 erfüllt:** am 6.12.2026 entschieden, in der Form „starker Koordinator plus Spezialisten“ von Hypothese 2 (27 von 30 gemischten Aufgaben gegen 0 von 30 bei beiden Generalisten). Ein Team nur aus kleinen Modellen und Hypothese 1 bleiben offen. ([Stand](../docs/de/status.md), [Messplan](../spec/de/measurement-plan.md))

### Behoben

- **`swarmainet bench`, Code in mehrteiligen Aufgaben:** Ein zweiter Code-Block mit einem Beispielaufruf im Interpreter (Zeilen mit `>>>`) ließ eine richtige Lösung scheitern, weil alle Blöcke zusammen ausgeführt wurden. Solche Blöcke bleiben jetzt außen vor; Doctests in einer Funktion bleiben erhalten.
- **`swarmainet bench`, Zahlen:** Antworten wurden als Gleitkommazahlen verglichen, sodass ab etwa 16 Stellen zwei verschiedene Ergebnisse als gleich gelten konnten. Zahlen werden jetzt exakt verglichen, auch bei der Mehrheitswahl über mehrere Versuche.

### Hinweise zum Umstieg

- **Die Kreditgrenze ist standardmäßig an.** Sie betrifft nur Knoten, die öffentliche Aufträge annehmen (`accept_public_tasks`), und nur fremde Peers: Peers, die für Ihren Knoten noch nichts geleistet haben, teilen sich 10 % seiner Slot-Zeit. Eigene Geräte, `trusted_peers`, private Netze und Mitgliedsnetze sind nicht betroffen. `credit.enforce: false` behält das bisherige Verhalten bei und zeigt die Konten nur an; `credit.unchoke_share` ändert den Anteil.
- **Gemischte Versionen:** Ein Koordinator mit 0.12.x behandelt die Ablehnung `kredit ausgeschöpft` für diesen Anbieter als endgültig und versucht den nächsten, statt zu warten. Ein Anbieter mit 0.12.x zeichnet eine Quittung nicht gegen, deren Tokenzahlen ein Koordinator mit 0.13.0 gekappt hat; das geschieht nur, wenn die gemeldeten Zahlen `max_tokens` oder die Größe des Teilauftrags übersteigen.
- **Code-Prüfungen und Code-Kanarien brauchen Linux mit `bwrap`;** auf anderen Systemen antwortet der Knoten wie gewohnt, nur ohne sie.

## [0.12.1] – 2026-12-03

Die Freigabeklasse `reduced` wurde erstmals über Standorte getestet, mit einem fremden Knoten auf einem VPS, der alles Empfangene aufzeichnete. Der Test fand zwei Lücken, durch die persönliche Daten bei fremden Knoten ankamen, und beide sind geschlossen: E-Mail-Adressen, IBAN und Telefonnummern werden jetzt immer ganz ersetzt, und die Teile eines erkannten Namens werden mit ersetzt. Namen sind weiterhin nur so weit geschützt, wie das Erkennungsmodell sie findet. Das Protokoll bleibt bei Version 0.1, Knoten mit 0.12.1 und 0.12.0 arbeiten also zusammen. Bestehende Konfigurationen laufen ohne Änderung weiter.

### Hinzugefügt

- **`reduced` über Standorte getestet:** Ein Koordinator auf einer VM schickte einen Verlauf mit persönlichen Angaben an einen fremden Knoten auf einem VPS an einem anderen Standort, der alles Empfangene aufzeichnete. ([Stand](../docs/de/status.md))

### Behoben

- **`reduced`: E-Mail-Adressen, IBAN und Telefonnummern werden ganz ersetzt:** Markierte das Erkennungsmodell einen Teil eines solchen Werts als Namen oder Ort (etwa die Domain einer E-Mail-Adresse), wurde nur dieser Teil ersetzt und der Rest ging an fremde Knoten (`k.wendel@[LOCATION_1]`). Die festen Regeln greifen jetzt vor den erkannten Namen.
- **`reduced`: Teile eines Personennamens werden mit ersetzt:** Erkannte das Modell „Katharina Wendel“, ging „Frau Wendel“ trotzdem an fremde Knoten. Bei mehrteiligen Namen wird jetzt jeder Teil mit mindestens drei Buchstaben einzeln ersetzt; Titel und Anreden wie Dr. oder Frau bleiben stehen. ([Freigabeklassen](../spec/de/privacy-classes.md), Regel 9)

### Hinweise zum Umstieg

- Die Korrekturen wirken auf dem Knoten, der eine Anfrage mit `reduced` koordiniert; Anbieter müssen nicht aktualisieren. Weil Namensteile einzeln zählen, nennt die Denkphase jetzt mehr ersetzte Begriffe als bisher.

## [0.12.0] – 2026-12-03

Neben GPU-Auslastung, Speicherreserve und Temperatur kann ein Knoten jetzt auch den zusätzlichen Grafikspeicher und die zusätzliche GPU-Leistung begrenzen, die Fremdaufträge belegen dürfen. Beide Grenzen sind standardmäßig aus. Eine Fehlermeldung nach abgelaufener Frist nennt jetzt auch, warum kein Kandidat verfügbar war. Das Protokoll bleibt bei Version 0.1 ohne neue Felder, Knoten mit 0.12.0 und 0.11.0 arbeiten also zusammen. Bestehende Konfigurationen laufen ohne Änderung weiter.

### Hinzugefügt

- **Grenzen für zusätzlichen Grafikspeicher und zusätzliche GPU-Leistung:** `resources.hardware.vram_budget_gib` und `extra_power_max_w` werden jetzt durchgesetzt. Sie zählen, was Fremdaufträge über den Wert hinaus belegen, der ohne sie gemessen wurde (GPU-Leistung gemittelt über `gpu_window_s`, summiert über alle GPUs). Über einer Grenze werden laufende Fremdaufträge abgebrochen, und eine Stunde lang lehnt der Knoten Fremdaufträge ab, die sie nach dem, was einer brauchte, wieder überschreiten würden. Ohne Messung (kein `nvidia-smi`, Grafikspeicher bei gemeinsamem Speicher) greift eine Grenze nicht; das steht einmal im Log, und `swarmainet status` nennt sie unter `unmeasurable` und zeigt die aktuelle Zusatzlast. ([Konfiguration](../docs/de/configuration.md))

### Geändert

- Die Standardwerte von `vram_budget_gib` und `extra_power_max_w` sind jetzt 0 (aus) statt 24 GiB und 180 W, die nie durchgesetzt wurden; bestehende Knoten verhalten sich wie bisher, solange sie die Grenzen nicht selbst setzen.
- `swarmainet status` (Ressourcen): Die GPU-Leistung ist jetzt die Summe über alle GPUs.

### Behoben

- Lief die Frist ab, während ein Auftrag auf einen ausgelasteten oder unerreichbaren Agenten wartete, meldete der Fehler nur `context deadline exceeded`; jetzt nennt er auch den letzten Grund (ausgelastet, nicht erreichbar).

### Hinweise zum Umstieg

- Eine Konfiguration, die `vram_budget_gib` oder `extra_power_max_w` ausdrücklich setzt, bekommt sie jetzt durchgesetzt; mit 0 bleibt das bisherige Verhalten.

## [0.11.0] – 2026-12-02

Das Kompetenzprofil prüft sich jetzt selbst: Mit `cooperation.selection: bandit` schickt der Knoten den Agenten, die für ihn gearbeitet haben, gelegentlich Aufgaben mit bekannter Lösung, und das Ergebnis zählt als objektives Signal. In der Simulation wurde ein Ersteller, der seine Stärke übertrieb, nach einigen Dutzend Aufgaben verdrängt, und ein Prüfer, der immer etwas bemängelt, bekam nie Einfluss; auf Hardware passten die Kanarien zu den echten Aufgaben (Qwen3.8 Flash 14/14 und 37/37, kleine Modelle meist falsch). Die Freigabeklasse `reduced` gilt jetzt für den ganzen Teilauftrag einschließlich Werkzeugen und Schema, die Namenserkennung wird streng geprüft, und eine beschädigte Steuerdatei hebt keinen Sofort-Stopp mehr auf. Außerdem ist die Verfügbarkeit über Standorte bestätigt. Das Protokoll bleibt bei Version 0.1 ohne neue Felder, Knoten mit 0.11.0 und 0.10.0 arbeiten also zusammen. Bestehende Konfigurationen laufen ohne Änderung weiter.

### Hinzugefügt

- **Kanarienaufgaben und Manipulationstests (Kooperation Stufe 6):** Mit `cooperation.selection: bandit` schickt der Knoten den Agenten, die an seinen Aufträgen gearbeitet haben, gelegentlich Aufgaben mit bekannter Lösung – Rechenaufgaben für Ersteller, richtige oder falsche Entwürfe für Prüfer –, höchstens `cooperation.canary_rate` (Standard 5 %) je Agent und Rolle, 20 % für Neulinge, nur an eigene und vertraute Agenten. Das Ergebnis ist ein objektives Signal für das Kompetenzprofil. In Simulationen war ein Ersteller, der sich als stark ausgibt, aber meist falsch liegt, nach 6 bis 85 Aufgaben erkannt; ein Prüfer, der nur Fehlalarme gibt, bekam nie Gewicht. ([Kooperation](../spec/de/cooperation.md) § 2.3, § 10)
- **Verfügbarkeit über Standorte:** Das Skript `bench/scripts/failover_sites.py` führt die Messung der Verfügbarkeit mit Anbietern auf mehreren Rechnern und gemeinsamem Ausfallplan aus. Mit einem Notebook im Mobilfunk (über Relay erreicht), einem Modellserver und einer VM beantworteten zwei und drei Anbieter alle Anfragen, das Notebook allein 98 %. ([Bericht](../bench/de/report-failover.md#über-standorte))
- **Kanarien auf Hardware:** Das Skript `bench/scripts/canary_hw.py` startet ein privates Testnetz mit Besetzung nach Profil und echten Modellen und vergleicht Kanarien mit echten Textaufgaben; der Knoten schreibt je Kanarie eine Logzeile. Mit Qwen3.8 Flash und vier kleinen Ollama-Modellen stimmten Kanarien und echte Aufgaben überein (Flash 14/14 und 37/37) ([Bericht](../bench/de/report-canary.md)).

### Geändert

- Die Urteile eines Prüfers zählen jetzt, sobald seine **ausgewogene Trefferquote** (Mittelwert aus „Fehler erkannt“ bei falschen und „bestätigt“ bei richtigen Ergebnissen) über mindestens 5 überprüfte Urteile 60 % erreicht; bisher die einfache Trefferquote, die ein Prüfer, der immer `issues` meldet, zufällig erreichen konnte. ([Kooperation](../spec/de/cooperation.md) § 2.2)

### Behoben

- **`reduced` gilt für den ganzen Teilauftrag:** Für fremde Agenten werden jetzt auch Werkzeugdefinitionen (Beschreibungen, `enum`, Vorgaben …) und das Antwortschema pseudonymisiert, nicht nur die Nachrichten; nur ihr Gerüst (Schlüssel, Typen, Namen der Werkzeuge, `required`, Formate) bleibt. Werkzeug-Argumente und JSON-Ergebnisse von Werkzeugen werden als JSON verarbeitet, so dass auch maskierte Zeichen wie `M\u00fcller` gefunden und ersetzt werden, und Argumente kommen als gültiges JSON zurück, auch wenn ein Original Anführungszeichen enthält. Ungültiges JSON in Argumenten, Werkzeugen oder Schema hält den Teilauftrag von Fremden fern. Die Namenserkennung sieht auch die Texte aus Werkzeugdefinitionen und Argumenten.
- **Namenserkennung wird streng geprüft:** Eine Antwort ohne die Liste `entities` oder mit einem Eintrag ohne `text` oder `kind` oder mit unbekannter Art gilt als gescheiterte Erkennung (Fremde bekommen nichts); bisher galt sie als „keine Namen gefunden“. Lange Texte werden an Zeilen- oder Wortgrenzen geteilt, nie in einem UTF-8-Zeichen, mit Überlappung, damit ein Name an einer Grenze in einem Abschnitt vollständig steht.
- **Steuerdatei beim Start geprüft:** Eine `control.json` mit gültigem JSON, die weder Pause noch Sofort-Stopp vermerkt (oder unbekannte Felder enthält), galt als Freigabe; da `resume` die Datei löscht, wird solcher Inhalt jetzt wie eine unlesbare Datei behandelt, und der Knoten startet im Sofort-Stopp.

### Hinweise zum Umstieg

- Kanarien laufen nur mit `cooperation.selection: bandit` und gehen nur an eigene und vertraute Agenten; sie kosten Rechenzeit der Anbieter und erscheinen in den Quittungen wie normale Aufträge. `cooperation.canary_rate: 0` schaltet sie ab.
- Bei `reduced` wird die Namenserkennung jetzt streng geprüft: Antwortet ein schwaches eigenes Modell nicht nach Schema, bekommen Fremde für diese Anfrage nichts. Ein eigenes oder vertrautes Modell nehmen, das zuverlässig JSON liefert.
- Bei `reduced` mit Werkzeugen sehen fremde Agenten Beschreibungen und `enum`-Werte der Werkzeuge jetzt mit Platzhaltern; Namen von Werkzeugen und Parametern bleiben unverändert. Teilaufträge mit ungültigem JSON in Werkzeug-Argumenten bleiben im vertrauten Kreis.
- Eine `control.json` im Datenverzeichnis, die weder Pause noch Sofort-Stopp vermerkt, lässt den Knoten jetzt im Sofort-Stopp starten; `swarmainet resume` hebt ihn auf und löscht die Datei.

## [0.10.0] – 2026-12-02

Der Schwarm bleibt jetzt verfügbar, wenn Anbieter ausfallen, und das ist gemessen: Ist jeder Anbieter ein Fünftel der Zeit nicht verfügbar, beantworteten zwei Anbieter desselben Modells 99,8 % der Anfragen und drei alle; ein Anbieter, der zurückkommt, wird binnen Sekunden wieder genutzt. Dafür versucht es der Koordinator jetzt auch erneut, wenn Anbieter nur vorübergehend weg sind. Langsame Modelle und lange Aufträge mit `decompose` bekommen einstellbare Zeitgrenzen, und mit `cooperation.selection: bandit` besetzt das Kompetenzprofil Ersteller und Prüfer. Das Protokoll bleibt bei Version 0.1; das neue Feld ist optional, Knoten mit 0.10.0 und 0.9.0 arbeiten also zusammen. Bestehende Konfigurationen laufen ohne Änderung weiter.

### Hinzugefügt

- **Agenten nach Kompetenzprofil besetzt:** Mit `cooperation.selection: bandit` entscheidet das Kompetenzprofil jetzt auch, wer die Arbeit macht: Unter gleich geeigneten, nicht ausgelasteten Agenten werden Ersteller nach einer Ziehung aus ihrer Glicko-2-Bewertung gewählt und Prüfer nach einer Ziehung aus ihrer Trefferquote (Thompson Sampling). Gut bewertete Agenten kommen meist zuerst, neue und unsichere erhalten Gelegenheiten. Planer und Synthese bleiben beim stärksten Modell; ohne Opt-in gelten wie bisher feste Regeln. ([Kooperation](../spec/de/cooperation.md) § 3.2)

- **Zeitgrenzen für langsame Modelle:** `timeout_s` je Backend setzt die Zeitgrenze eines einzelnen Aufrufs (Standard 600 s wie bisher); `tasks.decompose_deadline_s` gibt Aufträgen mit `decompose` eine eigene Frist (Standard 900 s statt 300 s), weil Planer, Teilaufgaben und Synthese nacheinander laufen. `swarmainet bench` nimmt `timeout_s` je Lauf an. ([Konfiguration](../docs/de/configuration.md))
- **`preloaded` je Backend:** Bei Servern, die ihre Modelle geladen halten (z. B. vLLM), blockiert die RAM-Reserve (`ram_reserve_gib`) keine Aufträge mehr; sie schützt vor dem Nachladen eines Modells, das dort nicht vorkommt. Auf Rechnern mit gemeinsamem Speicher zehrt das geladene Modell sonst die Reserve auf. ([Konfiguration](../docs/de/configuration.md))
- **Grund einer Ablehnung für vertraute Peers:** Lehnt der Ressourcenmanager eines Anbieters einen Teilauftrag ab, erfährt ein vertrauter Auftraggeber jetzt den Grund (neues optionales Feld `detail` in `TASK_REJECT`, z. B. „ram-reserve unterschritten“); Fremde sehen weiter nur „keine kapazität“. ([Protokoll](../spec/de/protocol-v0.1.md) § 4)
- **Verfügbarkeit gemessen:** Ist jeder Anbieter 20 % der Zeit nicht verfügbar, beantwortete der Schwarm mit zwei Anbietern 96,6 % der Anfragen, mit drei 99,2 %, gegen 79 % mit einem; ein neu gestarteter Anbieter wird binnen Sekunden wieder genutzt. Simulation mit Knoten in einem Prozess (`internal/node/failover_test.go`) und Skript für Hardware (`bench/scripts/failover_hw.py`). ([Bericht](../bench/de/report-failover.md), [Messplan](../spec/de/measurement-plan.md#verfügbarkeit-ausweichen-zwischen-anbietern))

### Geändert

- **Neuer Versuch, wenn Anbieter weg sind:** War kein Kandidat erreichbar oder fiel jeder während des Teilauftrags aus (Verbindung verloren, Absturz, Fehler des Backends beim Anbieter) oder war ausgelastet, wartet der Koordinator jetzt kurz und versucht es erneut, höchstens 30 Sekunden oder bis zur Frist – wie bisher schon, wenn alle ausgelastet waren. Ein einzelner Anbieter, der gerade neu startet, oder ein Auftrag, dessen Anbieter während des Laufs abstürzte, scheitert damit nicht mehr sofort. Solche Versuche zählen nicht gegen `max_subtasks`. In der Messung der Verfügbarkeit beantworteten zwei Anbieter damit 99,8 % statt 96,6 % der Anfragen, drei 100 % statt 99,2 %. ([Protokoll](../spec/de/protocol-v0.1.md) § 7, [Bericht](../bench/de/report-failover.md#nach-der-verbesserung-neuer-versuch-wenn-anbieter-weg-sind))
- Ein Anbieter lässt den Teilauftrag eines vertrauten Peers jetzt bis zu dessen Deadline laufen, höchstens 30 Minuten; bisher endete jeder Teilauftrag nach 5 Minuten. Für andere Peers bleibt es bei 5 Minuten. ([Protokoll](../spec/de/protocol-v0.1.md) § 5)

### Hinweise zum Umstieg

- Aufträge mit `decompose` haben jetzt standardmäßig 900 s statt 300 s; mit `tasks.decompose_deadline_s` lässt sich das ändern.
- Der neue Versuch bei weggefallenen Anbietern wirkt mit Anbietern jeder Version. Längere Teilaufträge für vertraute Peers (bis 30 Minuten) und der Grund einer Ablehnung (`detail`) brauchen 0.10.0 beim Anbieter.
- Auf einem Rechner mit gemeinsamem Speicher, dessen Modelle geladen bleiben (z. B. vLLM auf einer DGX Spark), an diesem Backend `preloaded: true` setzen oder `ram_reserve_gib` senken; sonst kann die Reserve jeden Auftrag ablehnen.
- Die Besetzung nach Profil gilt nur mit `cooperation.selection: bandit`; mit dem Standard `rules` werden Agenten wie bisher gewählt.

## [0.9.0] – 2026-11-30

Der Schwarm kann jetzt Bilder erzeugen und sie in zerlegten Aufgaben nutzen: Ein Modell mit der Fähigkeit `image.generate` auf einem beliebigen Knoten des eigenen Netzes beantwortet `/v1/images/generations`, und `decompose` gibt ihm die Bildteile einer Aufgabe. Damit wurde die zweite Hypothese von Phase 3 gemessen: Ein starker Koordinator mit kleinen Spezialisten und einem Bildmodell auf einer anderen Maschine löste 27 von 30 Aufgaben, die keiner der großen Generalisten löste. AI-Swarms.net ist jetzt ein Community-Projekt unter AGPL-3.0-or-later mit DCO. Das Protokoll bleibt bei Version 0.1; die neuen Felder sind optional, Knoten mit 0.9.0 und 0.8.0 arbeiten also zusammen. Bestehende Konfigurationen laufen ohne Änderung weiter.

### Hinzugefügt

- **Zweite Hypothese für Phase 3:** Neben der Qualität bei gleichem Budget prüft der Messplan jetzt auch, ob ein Team kleiner Spezialisten bei gemischten, mehrteiligen Aufgaben mit weniger Hardware die Qualität eines großen Generalisten erreicht oder Aufgaben löst, die keins seiner Mitglieder allein löst; das Gate von Phase 3 ist erfüllt, wenn eins von beiden zutrifft. Entwurf eines Aufgabensatzes mit 10 gemischten Aufgaben (`bench/tasks-mix-draft.jsonl`); `swarmainet bench` bewertet solche mehrteiligen Aufgaben je Teil und berichtet Teile je Art und Abdeckung; Plan mit den Aufbauten (`bench/plan-mix.yaml`). ([Messplan](../spec/de/measurement-plan.md#hypothese-2-team-kleiner-spezialisten), [Benchmark](../spec/de/benchmark.md#gemischter-aufgabensatz-hypothese-2))
- **Bilderzeugung:** `POST /v1/images/generations` (OpenAI-Format, auch für Open WebUI) lässt Bilder von einem Modell mit der neuen Fähigkeit `image.generate` erzeugen, etwa Z-Image hinter llama-swap, auch auf einem anderen Knoten. Bildmodelle bekommen nie Chat-Anfragen und Sprachmodelle nie Bildaufträge; `reduced` bleibt im vertrauten Kreis. Neue optionale Protokollfelder `image_gen` in Teilaufträgen und `images` in Ergebnissen. ([Nutzung](../docs/de/usage.md#bilderzeugung), [Protokoll](../spec/de/protocol-v0.1.md) § 4.2)
- **`decompose` mit Bilderzeugung:** Ist ein Bildmodell verfügbar, kann der Planer eine Teilaufgabe anlegen, die ein Bild erzeugt; die Bilder hängen als Markdown-Bilder an der Antwort. `swarmainet bench` bewertet solche Teile mit einem Bildmodell als Prüfer (`judge` im Plan); Entwurf eines Aufgabensatzes mit Bilderzeugung. Der Planer übernimmt Vorgaben der Aufgabe (Programmiersprache, Funktionsnamen, Rundung) in die Teilaufgaben; die Synthese behält die Nummerierung der Teile der Aufgabe. ([Kooperation](../spec/de/cooperation.md) § 6, [Benchmark](../spec/de/benchmark.md#gemischter-aufgabensatz-hypothese-2))
- **Abdeckung mit Bilderzeugung (Hypothese 2):** Ein Team aus Qwen3.8 Flash als Koordinator, zwei kleinen Spezialisten und einem Bildmodell löste 6 von 6 Aufgaben mit einem zu erzeugenden Bild, Qwen 27B und Flash allein keine (McNemar p = 0,031); mit einem 8B-Koordinator 1 von 6. ([Bericht](../bench/de/report-mix-gen.md)) Mit dem vollen Satz von 30 Aufgaben und schwereren Teilen: 27 von 30 mit Flash als Koordinator und ohne Fehler in einem bewerteten Teil, keiner der Generalisten eine (+90 Prozentpunkte, McNemar p = 1,5 · 10⁻⁸); mit dem 8B-Koordinator 2 von 30. ([Bericht](../bench/de/report-mix-gen-full.md))
- **Probelauf zu Hypothese 2:** Mit vier Spezialisten von 4B bis 8B Parametern löste das Team 0 bis 3 von 10 gemischten Aufgaben, Qwen 27B allein 7; bei Text, Code und Rechnen ersetzt ein Team kleiner Modelle kein großes. ([Bericht](../bench/de/report-mix-probe.md))
- **`decompose` mit Bildern:** Ein Bildmodell erfasst die Bilder zuerst als Text, dann arbeiten Planer, Spezialisten und Synthese damit, auch die ohne Bildverständnis. Entwurf eines Aufgabensatzes mit Bildern zur Messung der Abdeckung, und `swarmainet bench` schickt Bilder mit. ([Kooperation](../spec/de/cooperation.md) § 6, [Benchmark](../spec/de/benchmark.md#gemischter-aufgabensatz-hypothese-2))
- **Logos:** Wortmarke und Emblem in heller und dunkler Variante als SVG und PNG, Favicons und die Erzeugerskripte, unter CC BY 4.0. ([Logos](../logos/de/README.md))

### Geändert

- **Lizenz:** AI-Swarms.net ist ein Community-Projekt. Der Code steht jetzt unter der GNU AGPL-3.0-**or-later** (bisher AGPL-3.0-only); die kommerzielle Lizenz entfällt. Statt der Beitragsvereinbarung (CLA) bestätigen Beiträge das [Developer Certificate of Origin](../DCO) mit einer Zeile `Signed-off-by`. Die Dokumentation bleibt unter CC BY 4.0. ([LICENSING.md](LICENSING.md))
- Wo ein Modell in JSON antworten soll (Plan, Urteil, Kürzung, Namenserkennung), schickt der Knoten das Schema jetzt zusätzlich als `response_format`; Ollama, vLLM und llama.cpp erzwingen dann gültiges JSON, an dem kleine Modelle oft scheiterten. Backends, die das ablehnen, bekommen die Anfrage ohne erneut. ([Kooperation](../spec/de/cooperation.md) § 6)
- `decompose`: Die Synthese soll Code aus den Teilaufgaben unverändert übernehmen; lässt sie trotzdem einen Code-Block aus, hängt der Knoten ihn unverändert an.

### Behoben

- Planer und Synthese (`decompose`, `parallel`, Überarbeitungen) wurden wie Spezialisten reihum nach Auslastung verteilt und landeten so oft beim schwächsten Modell; sie gehen jetzt wie Prüfer an das stärkste eigene Modell mit passender Fähigkeit.
- `decompose`: Die Teilaufgaben konnten das ganze Budget (`max_subtasks`, Standard 8) verbrauchen, sodass für die Synthese kein Teilauftrag blieb und die Ergebnisse unverbunden zurückkamen; der letzte Teilauftrag ist jetzt der Synthese vorbehalten.
- Ein Ollama-Modell, das ohne Tag eingetragen ist (etwa `phi4-mini`), gilt jetzt als verfügbar; Ollama führt es als `phi4-mini:latest`.

### Hinweise zum Umstieg

- Bilderzeugung braucht 0.9.0 auf dem anfragenden Knoten und auf dem Knoten mit dem Bildmodell; das Bildmodell nur mit `skills: [image.generate]` eintragen ([Nutzung](../docs/de/usage.md#bilderzeugung)). Knoten mit 0.8.0 bekommen nie Bildaufträge, weil sie kein Modell mit dieser Fähigkeit anbieten.
- `response_format` wird automatisch mitgeschickt; lehnt ein Backend es ab, wiederholt der Knoten die Anfrage ohne. Nichts einzustellen.
- Beiträge brauchen ab jetzt eine Zeile `Signed-off-by` (`git commit -s`) statt der CLA.

## [0.8.0] – 2026-11-26

Lange Aufträge können jetzt im Hintergrund laufen: Ein Auftrag wird abgegeben und das Ergebnis später abgeholt, auch von einem vertrauten Knoten, der koordiniert, während das eigene Gerät offline ist, und ein Ersatzkoordinator übernimmt, wenn der Koordinator ausfällt. Damit sind die Stufen 1 bis 5 von Phase 3 umgesetzt. Das Protokoll bleibt bei Version 0.1; es gibt zwei neue Protokolle und ein optionales Feld in Teilaufträgen, Knoten mit 0.8.0 und 0.7.0 arbeiten also zusammen. Bestehende Konfigurationen funktionieren ohne Änderung weiter.

### Hinzugefügt

- **Asynchrone Aufträge (Kooperation Stufe 5):** `POST /v1/jobs` nimmt eine Chat-Anfrage an und antwortet sofort mit einer Auftragskennung; `GET /v1/jobs/{id}` liefert Zustand und, wenn fertig, die Antwort, `DELETE` bricht ab oder löscht. Mit dem Header `X-SwarmAiNet-Coordinator` koordiniert ein vertrauter Knoten mit `cooperation.coordinate_for_others: true` den Auftrag, sodass der Auftraggeber zwischendurch offline gehen darf (neues Protokoll `/swarmainet/job/0.1`). Abgeschlossene Aufträge bleiben 24 Stunden abrufbar, auch nach einem Neustart. ([Nutzung](../docs/de/usage.md#asynchrone-aufträge), [Kooperation](../spec/de/cooperation.md) § 7.4)
- **Ersatzkoordinator (Lease):** Mit `X-SwarmAiNet-Substitute: <peer-id>` oder `auto` hält ein zweiter vertrauter Knoten Prüfpunkte eines Auftrags (den Auftrag, bei `decompose` auch fertige Teilaufgaben) und übernimmt, wenn der Koordinator seinen Lease 60 Sekunden lang nicht verlängert; der Auftraggeber holt das Ergebnis dann dort ab. Anbieter lehnen Teilaufträge einer älteren Lease-Epoche ab, damit ein zurückkehrender Koordinator nicht doppelt arbeitet. Neues Protokoll `/swarmainet/lease/0.1` und optionales Feld `job` in Teilaufträgen. ([Kooperation](../spec/de/cooperation.md) § 7.4, [Protokoll](../spec/de/protocol-v0.1.md) § 4.2)

### Geändert

- Das Projekt heißt jetzt überall **AI-Swarms.net**, wie Domain und Repository (bisher „SwarmAiNet“). Nur der Anzeigename ändert sich: Programm `swarmainet`, Modellnamen `swarmainet/…`, Header `X-SwarmAiNet-…`, das Verzeichnis `~/.swarmainet` und die Protokolle bleiben, wie sie sind.

### Hinweise zum Aktualisieren

- Aufträge sind eine Ergänzung der API (`/v1/jobs`); Chat-Anfragen und Open WebUI funktionieren wie bisher. Der Knoten legt jetzt `jobs.json` in seinem Datenverzeichnis an.
- Auftraggeber, Koordinator und Ersatz brauchen alle 0.8.0. Ein Knoten koordiniert oder hält Prüfpunkte für andere nur mit `cooperation.coordinate_for_others: true`; er sieht deren Aufträge dann im Klartext.
- Anbieter mit 0.7.0 oder älter beachten die Lease-Epoche von Teilaufträgen nicht; der Schutz vor doppelter Ausführung nach einer Übernahme wirkt nur bei Anbietern mit 0.8.0.

## [0.7.0] – 2026-11-24

Ein Planer kann mehrteilige Aufgaben jetzt in einen Graphen aus Teilaufgaben zerlegen, die verschiedene Modelle bearbeiten (Muster `decompose`), und Reasoning-Modelle bekommen mehr Raum: Die Standard-Token-Grenze steigt von 2048 auf 8192. Das Protokoll bleibt bei Version 0.1 ohne neue Felder: Knoten mit 0.7.0 und 0.6.0 arbeiten zusammen. Bestehende Konfigurationen funktionieren ohne Änderung weiter.

### Hinzugefügt

- **Task-Graph (Kooperation Stufe 4):** neues Muster `decompose` (Modellname `swarmainet/decompose`). Ein Planer, bevorzugt das eigene Modell, zerlegt eine mehrteilige Aufgabe in Teilaufgaben mit Abhängigkeiten; unabhängige laufen parallel, jede mit eigenem Muster, und eine Synthese führt die Ergebnisse zusammen. Scheitert eine Teilaufgabe, entfallen ihre Nachfolger, und die Lücke wird genannt. Gibt es nichts zu zerlegen oder ist der Plan ungültig, läuft der Auftrag ohne Zerlegung. Die Antwort nennt die Teilaufgaben unter `graph`. Vorerst nur auf Wunsch; der Bandit wählt es nicht. ([Kooperation](../spec/de/cooperation.md) § 6, [Nutzung](../docs/de/usage.md#modellnamen-wie-der-schwarm-arbeitet))

### Geändert

- Der Standard für `tasks.max_tokens` ist jetzt 8192 statt 2048: Reasoning-Modelle mit langen Verläufen (etwa Open WebUI mit Werkzeugen) verbrauchten 2048 Tokens schon mit Nachdenken. Der Anbieter senkt die Grenze, damit Eingabe und Antwort in den `context` des Modells passen. ([Konfiguration](../docs/de/configuration.md))
- Verbraucht ein Modell `max_tokens` ohne Antwort, meldet der Anbieter jetzt `token-limit erreicht` statt `ausführung fehlgeschlagen`, und der Gateway ergänzt, wie es sich beheben lässt. ([Protokoll](../spec/de/protocol-v0.1.md) § 4.2, [Nutzung](../docs/de/usage.md#diagnose))

### Hinweise zum Aktualisieren

- Ohne `tasks.max_tokens` in der Konfiguration gilt der neue Standard 8192; ein ausdrücklich gesetzter Wert (etwa der frühere Beispielwert 2048) bleibt und sollte für Reasoning-Modelle erhöht werden. Antworten können jetzt länger dauern und mehr GPU-Zeit brauchen.
- Den Grund `token-limit erreicht` meldet der Anbieter: Modelle auf Knoten mit 0.6.0 oder älter melden weiterhin nur `ausführung fehlgeschlagen`.
- `decompose` braucht keine Konfiguration. Es kostet je einen Teilauftrag für Planer und Synthese und dazu die Teilaufgaben selbst; mit dem Standard `tasks.max_subtasks: 8` darf der Planer höchstens 3 Teilaufgaben bilden, mit 14 das Maximum von 6.

## [0.6.0] – 2026-11-24

Anfragen dürfen jetzt Bilder enthalten, und mit `reduced` bekommen fremde Knoten nur noch eine gekürzte Aufgabe statt des ganzen Gesprächs. Mit dem Bandit passen zwei Regler den Prüfaufwand an die Sollwerte an. Das Protokoll bleibt bei Version 0.1 und bekommt nur das optionale Feld `images`: Knoten mit 0.6.0 und 0.5.0 arbeiten zusammen. Bestehende Konfigurationen funktionieren ohne Änderung weiter.

### Hinzugefügt

- **Bilder in Anfragen:** Chat-Nachrichten dürfen Bilder als `image_url`-Teile mit eingebetteter data-URL enthalten (PNG, JPEG, WebP, GIF, zusammen höchstens 2,75 MiB), so wie Open WebUI sie schickt. Sie gehen nur an Modelle mit der neuen Einstellung `vision: true`, auch als Prüfer oder Synthese; das Backend bekommt sie im OpenAI-Format. Bei `reduced` bleiben Anfragen mit Bildern im vertrauten Kreis, weil sich ein Bild nicht pseudonymisieren lässt. Neues optionales Protokollfeld `images` in den Nachrichten; Anbieter mit älteren Versionen melden nie die Modalität `image` und bekommen deshalb nie Bilder. ([Nutzung](../docs/de/usage.md#coding-agenten-und-werkzeuge), [Freigabeklassen](../spec/de/privacy-classes.md) Regel 10, [Protokoll](../spec/de/protocol-v0.1.md) § 4.2)
- **Minimierung für `reduced`:** Enthält eine Anfrage einen Verlauf oder Systemanweisungen, schreibt ein eigenes oder vertrautes Modell zuerst die letzte Anfrage als in sich geschlossene Aufgabe, nur mit dem Nötigen; fremde Knoten, auch als Prüfer oder Synthese, bekommen diese Aufgabe pseudonymisiert statt des Gesprächs. Ohne sie geht nichts an Fremde. Mit Werkzeugen bleibt der Verlauf vollständig. ([Freigabeklassen](../spec/de/privacy-classes.md) Regel 9)
- **Regler für den Aufwand (Kooperation Stufe 3):** Mit `cooperation.selection: bandit` hält ein PI-Regler je Aufgabenkategorie die Erfolgsquote beim Sollwert `quality`, indem er dem Bandit einen Mindestaufwand vorgibt, und ein zweiter die Fehlerquote der günstigen Stufe der Kaskade beim neuen Sollwert `cascade_error` (Standard 0,05) über eine Konfidenzschwelle `θ`: Meldet der Prüfer `ok` mit einer Konfidenz unter `θ`, eskaliert die Kaskade. Beide lernen aus Rückmeldungen zum Endergebnis; ihr Zustand steht in `GET /api/profile` unter `controls` und übersteht Neustarts. Mit Simulationen geprüft, noch nicht mit echten Modellen. ([Kooperation](../spec/de/cooperation.md) § 4.2, § 5)
- **Container-Image mit `ffmpeg`:** `docker build --target audio` baut eine Variante (Alpine, etwa 230 MB statt 50 MB) für ein Gateway, das lange Aufnahmen teilt. ([Installation](../docs/de/installation.md#dauerbetrieb))

### Geändert

- Bei `reduced` sind die Platzhalter je Teilauftrag ab 1 nummeriert: Ein fremder Agent erkennt an `[PERSON_2]` nicht mehr, dass die Anfrage noch eine weitere Person nennt.
- Beschränkt die Anfrage die Auswahl auf Agenten (`X-SwarmAiNet-Agents`), die die Freigabeklasse ausschließt, antwortet das Gateway jetzt mit 400 und dem Grund statt mit 502.

### Hinweise zum Aktualisieren

- Bilder gehen nur an Modelle mit `vision: true`; für Modelle, die Bilder verstehen, in `backends[].models` ergänzen. Ein Modell auf einem anderen Knoten bekommt Bilder erst, wenn dieser Knoten 0.6.0 verwendet; auch der Knoten, dessen Gateway die Anfrage annimmt, braucht 0.6.0.
- Mit `reduced` kosten Anfragen mit Verlauf oder Systemanweisungen jetzt einen weiteren Modellaufruf beim eigenen oder einem vertrauten Modell (Kürzen), aber nur, wenn ein fremder Agent beteiligt ist.
- Die Regler wirken nur mit `cooperation.selection: bandit` und beginnen ohne Vorgaben (`θ` = 0, kein Mindestaufwand); sie brauchen Rückmeldungen über `POST /v1/feedback`, um zu lernen.
- Für ein Gateway im Container, das lange Aufnahmen teilt, das Image mit `--target audio` bauen.

## [0.5.0] – 2026-11-23

Fremde Knoten können jetzt auch bei persönlichen Anfragen helfen: Mit der Freigabeklasse `reduced` sehen sie nur Platzhalter statt Namen, Adressen und Kontonummern. Pause und Sofort-Stopp überstehen jetzt einen Neustart. Das Protokoll bleibt bei Version 0.1: Knoten mit 0.5.0 und 0.4.0 arbeiten zusammen. Bestehende Konfigurationen funktionieren ohne Änderung weiter.

### Hinzugefügt

- **Freigabeklasse `reduced` mit Pseudonymisierung:** Auch fremde Knoten bekommen jetzt `reduced`-Anfragen, aber nur mit Platzhaltern wie `[PERSON_1]` oder `[EMAIL_1]` statt Namen, Firmen, Orten, E-Mail-Adressen, Telefonnummern, IBAN, Kartennummern, IP-Adressen und Zugangsdaten in URLs; Antworten kommen mit den Originalen zurück, auch beim Streaming. Namen erkennt ein eigenes oder vertrautes Modell, dazu kommt die neue Liste `tasks.pseudonymize_terms`; ohne Erkennung geht nichts an Fremde. Eigene und vertraute Knoten sehen weiter das Original; Audio bleibt im vertrauten Kreis. Anbieter nehmen `reduced` von Fremden mit `accept_public_tasks` an, wie bei `public`; Anbieter mit älteren Versionen lehnen weiter ab. ([Freigabeklassen](../spec/de/privacy-classes.md) Regel 9, [Nutzung](../docs/de/usage.md#optionale-header))

### Geändert

- **Pause und Sofort-Stopp überstehen einen Neustart:** `swarmainet pause` und `stop` werden in `~/.swarmainet/control.json` gespeichert und gelten auch nach einem Neustart weiter, etwa wenn systemd den Dienst neu startet, bis `swarmainet resume`. Das Startprotokoll und der erste Hinweis in `swarmainet status` sagen es, mit Zeitpunkt. Eine unlesbare Steuerdatei führt zum Sofort-Stopp, statt übergangen zu werden. Lässt sich der Zustand nicht speichern, gilt er trotzdem sofort; der Befehl meldet dann aber einen Fehler, weil er einen Neustart nicht übersteht. ([Nutzung](../docs/de/usage.md#befehle))

### Behoben

- Firewall-Hinweise in `swarmainet status` und `swarmainet ping` nennen die Ports, die der Knoten tatsächlich verwendet (etwa `4711/tcp und 4711/udp`), statt immer `4711/tcp`.

### Hinweise zum Aktualisieren

- Fremde bekommen `reduced`-Anfragen erst, wenn sie 0.5.0 verwenden und `accept_public_tasks` eingeschaltet haben; bis dahin bleiben solche Anfragen wie bisher bei eigenen und vertrauten Knoten. Auch der koordinierende Knoten braucht 0.5.0, dazu ein eigenes oder vertrautes Modell, das Namen erkennt; ohne ein solches geht nichts an Fremde.
- Die Pseudonymisierung kostet einen zusätzlichen Modellaufruf je Anfrage, aber nur, wenn wirklich ein fremder Agent beteiligt ist. Was den vertrauten Kreis auf keinen Fall verlassen darf, gehört zu `trusted`: Modelle können Namen übersehen, und mittelbare Hinweise wie Rollen oder ungewöhnliche Einzelheiten bleiben im Text.
- Ein Knoten, der vor dem Aktualisieren pausiert oder gestoppt war, läuft nach dem Aktualisieren normal an; ab dann gelten `pause` und `stop` bis `swarmainet resume`.

## [0.4.0] – 2026-11-23

Antworten kommen jetzt gestreamt, auch von Modellen auf anderen Knoten und mit Werkzeugen, und jedes Release bringt fertige Programmdateien für Linux, macOS und Windows mit. Das Protokoll bleibt bei Version 0.1 und bekommt nur optionale Felder: Knoten mit 0.4.0 und 0.3.0 arbeiten zusammen. Bestehende Konfigurationen funktionieren ohne Änderung weiter.

### Hinzugefügt

- **Streaming:** Mit `stream: true` kommt die Antwort Stück für Stück, auch von Modellen auf anderen Knoten. Ungeprüfter Text (Entwurf, Urteil, Nachdenken des Modells) steht in `delta.reasoning_content`, das Open WebUI als eingeklappte Denkphase zeigt; `delta.content` trägt nur Text, nach dem keine Prüfung mehr folgt. Findet der Prüfer keine Mängel, folgt der geprüfte Entwurf als ein Block. Mit Werkzeugen läuft der Text live, und die Werkzeug-Aufrufe folgen vollständig am Ende, nach der Prüfung gegen die erlaubten Werkzeuge. Neue optionale Protokollfelder: `stream` im Teilauftrag und `delta`/`reasoning` in `TASK_PROGRESS`; Anbieter mit älteren Versionen antworten als ein Block. ([Nutzung](../docs/de/usage.md#streaming), [Protokoll](../spec/de/protocol-v0.1.md) § 4.2)
- **Fertige Programmdateien:** Jedes Release ab 0.4.0 enthält Archive für Linux, macOS und Windows (amd64 und arm64) mit `SHA256SUMS`, reproduzierbar gebaut von einem GitHub-Workflow bei jedem Tag `v*` (`scripts/build-release.sh`). ([Installation](../docs/de/installation.md#fertige-programmdateien))
- **`swarmainet version`**; ein laufender Knoten nennt seine Version auch in `swarmainet status` und beim Start. Container-Images bekommen sie über das Build-Argument `VERSION`.

### Hinweise zum Aktualisieren

- Ein Modell auf einem anderen Knoten streamt erst, wenn dieser Knoten 0.4.0 verwendet; bis dahin kommt seine Antwort wie bisher als ein Block. Auch der Knoten, dessen Gateway die Anfrage annimmt, braucht 0.4.0.
- Clients, die `delta.reasoning_content` nicht auswerten, sehen Entwürfe und Urteile nicht; sie bekommen die Antwort, sobald sie beginnt. Open WebUI zeigt sie als eingeklappte Denkphase.
- Selbst gebaute Container-Images melden als Version `dev`, wenn sie nicht mitgegeben wird: `SWARMAINET_VERSION=$(git describe --tags --always) docker compose build`.

## [0.3.0] – 2026-11-22

Phase 3 beginnt: Jeder Knoten führt ein Kompetenzprofil und kann das Muster per Bandit wählen; Aufnahmen lassen sich über den Schwarm abschreiben. Das Protokoll bleibt bei Version 0.1 und bekommt nur das optionale Feld `audio`: Knoten mit 0.3.0 und 0.2.0 arbeiten zusammen, Transkription anbieten kann aber nur ein Knoten mit 0.3.0. Bestehende Konfigurationen funktionieren ohne Änderung weiter; der neue Abschnitt `cooperation` ist optional.

### Hinzugefügt

- **Transkription:** `POST /v1/audio/transcriptions` im Format der OpenAI-API lässt eine Aufnahme von einem Modell mit der Fähigkeit `audio.transcribe` abschreiben, auch auf einem anderen Knoten (neues optionales Feld `audio` im Teilauftrag, höchstens 2,75 MiB). Audio geht höchstens bis zur Freigabeklasse `trusted`; Koordinator und Anbieter setzen das beide durch. Kennt ein Backend `/audio/transcriptions` nicht (etwa vLLM mit Nemotron-Transcribe), schickt der Knoten die Aufnahme über den Chat als `audio_url` mit abgeschaltetem Denkmodus und entfernt Steuer-Markierungen des Modells aus der Abschrift. Aufnahmen über 2,75 MiB (bis 512 MiB) teilt das Gateway mit `ffmpeg` in überlappende Stücke von 10 Minuten, lässt sie parallel abschreiben und fügt sie in jeder Überlappung an der längsten gemeinsamen Wortfolge zusammen. ([Nutzung](../docs/de/usage.md#transkription), [Protokoll](../spec/de/protocol-v0.1.md) § 4.2)
- **Kompetenzprofil** (Phase 3, Stufe 1): Jeder Knoten bewertet die Agenten, mit denen er arbeitet, je Fähigkeit (Glicko-2) und führt eine Prüferstatistik aus Treffern, Fehlalarmen und übersehenen Fehlern. Urteile bewährter Prüfer zählen als Signal; Rückmeldungen über `POST /v1/feedback`, Anzeige über `GET /api/profile`, gespeichert in `~/.swarmainet/profile.json`. `swarmainet bench run` sendet seine Bewertungen als objektive Rückmeldung. Die Auswahl der Agenten nutzt das Profil noch nicht. ([Nutzung](../docs/de/usage.md#rückmeldungen-und-kompetenzprofil), [Kooperation](../spec/de/cooperation.md) § 2)
- `steps[].verdict` in der Antwort zeigt das Urteil jedes Prüfers.
- **Muster `cascade`** (`swarmainet/cascade`, auch für `tasks.pattern` zulässig): erst ein günstiges Modell, Prüfung durch eine andere Familie; nur bei Mängeln löst das nach gemessener Bewertung beste andere Modell neu (`escalated: true`).
- **Bandit über Muster** (Phase 3, Stufe 2, Opt-in über `cooperation.selection: bandit`): Bei Anfragen ohne Muster wählt der Knoten je Aufgabenkategorie per Thompson Sampling das günstigste Muster, das den Qualitäts-Sollwert voraussichtlich erreicht, und lernt aus Rückmeldungen zu Endergebnissen. Standard bleibt `rules`. Die Antwort nennt, wer das Muster gewählt hat (`selected_by`). ([Konfiguration](../docs/de/configuration.md#wahl-des-musters-cooperation), [Kooperation](../spec/de/cooperation.md) § 3, § 5)

### Geändert

- **Agenten ohne passende Fähigkeit** dienen nur noch als Rückfall, wenn gar kein Agent passt; Agenten mit nur Audio-Fähigkeiten bekommen nie Textaufgaben, und Text-Generalisten (`general`) nie Audio.

### Behoben

- **Wiederverbinden nach kurzem Abriss:** Zwei vertraute Knoten wählten einander bisher im selben Augenblick neu an. Über TCP mit Port-Wiederverwendung entstand dabei ein Simultaneous Open, bei dem der Handshake auf beiden Seiten scheiterte, und beide sperrten einander danach einige Sekunden (dial backoff); ein Auftrag in dieser Zeit scheiterte, obwohl beide erreichbar waren. Jetzt wählt nur die Seite mit der kleineren Peer-ID sofort neu, die andere nach 2 bis 3 Sekunden, falls noch nötig, und ein Auftrag, der auf eine Wählsperre trifft, hebt sie auf und wählt einmal neu. ([Protokoll](../spec/de/protocol-v0.1.md) § 4.1)

### Hinweise zum Aktualisieren

- Für die Transkription braucht der Knoten mit dem Modell 0.3.0, ebenso der Knoten, dessen Gateway die Aufnahme annimmt. Um Aufnahmen über 2,75 MiB zu teilen, braucht dieser Gateway-Knoten außerdem `ffmpeg` und `ffprobe` (Debian/Ubuntu: `apt install ffmpeg`).
- Beim ersten Start legt der Knoten `~/.swarmainet/profile.json` für das Kompetenzprofil an. Die Wahl des Musters ändert sich nur mit `cooperation.selection: bandit`.
- Die Korrektur beim Wiederverbinden wirkt erst ganz, wenn beide Seiten einer Verbindung 0.3.0 verwenden.

## [0.2.0] – 2026-11-21

Das Protokoll ist unverändert (Version 0.1): Knoten mit 0.2.0 und 0.1.0 arbeiten zusammen. Bestehende Konfigurationen funktionieren ohne Änderung weiter.

### Geändert

- **`swarmainet init` richtet jetzt ein eigenes privates Netz ein**, mit zufälliger Kennung `p-…` und frischem Schlüssel, statt dem offenen Netz beizutreten. So wird niemand ungewollt für Fremde sichtbar. Das bisherige Verhalten gibt es mit `swarmainet init -open`. ([Netzarten](../docs/de/networks.md#privates-netz-eigene-geräte))
- **`swarmainet join` ersetzt das von `init` angelegte private Netz**, solange der Knoten noch nie lief und keine Einstiegsadressen hat, statt ein zweites Netz daneben anzulegen. Netze, die schon in Gebrauch sind, bleiben unangetastet.
- **Einstiegsknoten und DNS-Seeds werden erneut angewählt**, wenn die DHT-Routing-Tabelle leer ist oder ein Knoten hinter NAT keinen Relay-Platz hat, nicht nur ohne jeden Peer. Zwei Knoten hinter NAT, die nach dem Ausfall des Startknotens nur noch einander kannten, blieben bisher eine Insel, die neue Knoten nicht fanden; jetzt verbinden sie sich wenige Sekunden nach seiner Rückkehr wieder mit ihm. Fehlgeschlagene Einstiegsversuche erscheinen nur noch auf Stufe INFO, solange gar kein Peer verbunden ist. ([P2P-Schicht](../spec/de/p2p-layer.md) § 2)
- **`dns_seeds` gilt auch für die Netze unter `node.networks`**, soweit sie keine eigenen angeben; Mitgliedsnetze fragen nie einen Seed.
- **Verständlichere Meldung, wenn die Freigabeklasse alle Agenten ausschließt:** Bei `trusted`, `reduced` oder `local` ohne passende Agenten nennt der Fehler den Grund und den Ausweg (`X-SwarmAiNet-Privacy: public`), und das Gateway antwortet mit **400** statt 502.
- **Dokumentation auf Englisch und Deutsch:** Die englische Fassung ist jetzt die Hauptfassung; die deutsche liegt mit gleichem Dateinamen in Unterordnern `de/`. Die Doku-Dateien haben englische Namen bekommen, z. B. `docs/netze.md` → `docs/networks.md` (Deutsch: `docs/de/networks.md`), `spec/p2p-schicht.md` → `spec/p2p-layer.md`. Links auf die alten Pfade funktionieren nicht mehr.
- **Gesamtkonzept** auf aktuellen Stand gebracht, als Markdown in beiden Sprachen ([Konzept](../docs/de/concept.md)), mit neuen Grafiken; das Original vom 14.10.2026 liegt als PDF im Archiv.

### Hinzugefügt

- **QR-Code für Einladungen:** `swarmainet invite -qr` und `swarmainet member invite -qr` zeigen den Link zusätzlich als QR-Code im Terminal (neue Abhängigkeit `rsc.io/qr`, BSD-Lizenz).
- **Hardwaretest des offenen Netzes** über zwei Standorte ([P2P-Schicht](../spec/de/p2p-layer.md) § 15): Einstieg allein über den DNS-Seed, öffentlicher Auftrag zwischen Heimnetz und Mobilfunk, Hole Punching über IPv6/QUIC, Ausfall des Startknotens, Werkzeugrechte für Fremde.

### Hinweise zum Aktualisieren

- Trägt das eigene private Netz noch die Kennung `swarmainet` (den Namen des offenen Netzes), es auf allen Knoten gleichzeitig in eine eigene Kennung umbenennen, etwa `p-…` ([P2P-Schicht](../spec/de/p2p-layer.md) § 1).
- Von der Korrektur der Wiederanwahl profitieren Knoten hinter NAT erst, wenn sie 0.2.0 verwenden; Startknoten und Helfer betrifft sie nicht.

## [0.1.0] – 2026-11-17

Erste öffentliche Version: lokaler Schwarm (Phase 1) und P2P-Schicht mit privaten Netzen und Mitgliedsnetzen, auf Hardware über zwei Standorte getestet.

[0.27.0]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.26.0...v0.27.0
[0.26.0]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.25.0...v0.26.0
[0.25.0]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.24.0...v0.25.0
[0.24.0]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.23.1...v0.24.0
[0.23.1]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.23.0...v0.23.1
[0.23.0]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.22.0...v0.23.0
[0.22.0]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.21.0...v0.22.0
[0.21.0]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.20.0...v0.21.0
[0.20.0]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.19.1...v0.20.0
[0.19.1]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.19.0...v0.19.1
[0.19.0]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.18.0...v0.19.0
[0.18.0]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.17.0...v0.18.0
[0.17.0]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.16.0...v0.17.0
[0.16.0]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.15.1...v0.16.0
[0.15.1]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.15.0...v0.15.1
[0.15.0]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.14.1...v0.15.0
[0.14.1]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.14.0...v0.14.1
[0.14.0]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.13.0...v0.14.0
[0.13.0]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.12.1...v0.13.0
[0.12.1]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.12.0...v0.12.1
[0.12.0]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.11.0...v0.12.0
[0.11.0]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.10.0...v0.11.0
[0.10.0]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.9.0...v0.10.0
[0.9.0]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.8.0...v0.9.0
[0.8.0]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.7.0...v0.8.0
[0.7.0]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.6.0...v0.7.0
[0.6.0]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/rainer-sharp/Ai-Swarms.net/releases/tag/v0.1.0
