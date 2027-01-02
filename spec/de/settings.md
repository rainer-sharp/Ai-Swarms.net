# Einstellungen in der Weboberfläche (Phase 4)

[English](../settings.md) · **Deutsch**

Stand: **Entwurf**, Stufe 1 umgesetzt (§ 9: Schutz der Verwaltungsadresse). Teil des Ein-Klick-Clients aus Phase 4 ([Stand](../../docs/de/status.md)): Die häufigsten Änderungen an einem Knoten werden in seiner Weboberfläche gemacht statt in `config.yaml`, und der Knoten startet sich selbst neu, wo eine Änderung das braucht. Die Verwaltung bleibt auf localhost.

Heute schreibt `swarmainet setup` die Konfiguration einmal; jede spätere Änderung heißt YAML von Hand bearbeiten und den Dienst neu starten, etwa um `resources.hardware.max_parallel_jobs` anzuheben, ein Sprachmodell mit seinen Stimmen hinzuzufügen oder ein Modell dem offenen Netz anzubieten. Fehler bei Einrückung oder Schlüsselnamen zeigen sich erst beim nächsten Start, und dann ist der Knoten aus.

**Ziele**

1. Die häufigen Einstellungen (§ 3) lassen sich in der Weboberfläche ändern, mit denselben Prüfungen wie beim Laden der Datei.
2. `config.yaml` bleibt die einzige Quelle: Die Weboberfläche schreibt sie, erhält ihre Kommentare und speichert Einstellungen nirgends sonst.
3. Änderungen, die der laufende Knoten übernehmen kann, gelten sofort; für alle anderen sagt die Weboberfläche, dass ein Neustart nötig ist, und bietet ihn an.
4. Eine falsche Änderung legt den Knoten nie still: Sie wird abgewiesen, bevor sie geschrieben wird.
5. Kein neuer Weg von außen: nur auf der Verwaltungsadresse auf localhost, geschützt gegen Anfragen fremder Webseiten (§ 6).

**Nicht-Ziele:** Einstellungen, die Identität oder Netz des Knotens festlegen (§ 3.3), Bearbeiten von einem anderen Rechner aus, mehrere Benutzer oder Rollen, eine Desktop-Anwendung, mehrere Instanzen in einer Seite verwalten.

## 1. Begriffe

| Begriff | Bedeutung |
|---|---|
| Einstellungsseite | der Teil der Weboberfläche auf der Verwaltungsadresse (`node.gateway`, `127.0.0.1:7711`), der Einstellungen ändert |
| Live-Einstellung | eine Einstellung, die der laufende Knoten ohne Neustart übernimmt |
| Neustart-Einstellung | eine Einstellung, die erst nach einem Neustart des Knotens wirkt |
| Revision | SHA-256 des Inhalts von `config.yaml`, wie der Knoten sie zuletzt gelesen oder geschrieben hat |

## 2. Schreiben der Konfiguration

1. Der Knoten MUSS Änderungen in die Datei schreiben, mit der er gestartet wurde (`-config`), und nur dorthin.
2. Der Knoten MUSS Kommentare, die Reihenfolge der Schlüssel und Schlüssel, die er nicht ändert, erhalten, wie es `swarmainet join` schon tut (`config.UpdateSection`); er erweitert das auf verschachtelte Schlüssel und auf Einträge von Listen (Backends, Modelle, Zeitfenster).
3. Vor dem Schreiben MUSS der Knoten das Ergebnis prüfen wie eine Datei beim Start (`config.Load` auf eine temporäre Datei daneben). Schlägt die Prüfung fehl, bleibt die Datei unverändert, und die Seite zeigt die Meldung der Prüfung am betroffenen Feld.
4. Das Schreiben MUSS atomar sein: temporäre Datei mit Modus `0600`, dann umbenennen.
5. Vor der ersten Änderung nach einem Start SOLL der Knoten die vorherige Datei als `config.yaml.bak` aufheben, damit sich eine Änderung von Hand rückgängig machen lässt.
6. **Änderungen von außen:** Jede Änderung trägt die Revision, mit der die Seite geladen wurde. Wurde die Datei seitdem geändert (von Hand, von `setup` oder von einer zweiten Seite), MUSS der Knoten die Änderung mit `409` abweisen, und die Seite MUSS anbieten, neu zu laden. Eine Änderung überschreibt nie still eine andere.
7. Eine Einstellung, die aus den Voreinstellungen kommt und nicht aus der Datei, wird erst in die Datei geschrieben, wenn sie geändert wird.

## 3. Was sich ändern lässt

### 3.1 Live-Einstellungen

| Bereich | Schlüssel | Wirkt |
|---|---|---|
| Angebot | `resources.accept_public_tasks`, `resources.prioritize_own_use`, `resources.prioritize_own_devices`, `offer` je Modell | ab der nächsten Anfrage |
| Grenzen | `resources.hardware.max_parallel_jobs`, `gpu_util_mean_max`, `ram_reserve_gib`, `temperature_stop_c`, `vram_budget_gib`, `extra_power_max_w` | ab der nächsten Zulassungsprüfung |
| Zeit | `resources.schedule.windows`, `gpu_minutes_per_day` | ab der nächsten Zulassungsprüfung |
| Clients | Clients des Fernzugriffs: hinzufügen (Schlüssel einmal angezeigt, wahlweise als QR-Code), widerrufen ([Fernzugriff](remote-access.md) § 4) | binnen 5 s, wie heute |
| Anfragen | `tasks.pattern`, `tasks.privacy_class`, `tasks.deadline_s`, `tasks.speech_voices` | ab der nächsten Anfrage |

Der Ressourcenmanager MUSS einen neuen Satz Grenzen als Ganzes zwischen zwei Zulassungsprüfungen übernehmen; laufende Aufträge behalten ihren Platz. Ein zurückgezogenes Angebot betrifft nur neue Teilaufträge.

### 3.2 Neustart-Einstellungen

| Bereich | Schlüssel |
|---|---|
| Backends | hinzufügen, ändern, entfernen: `name`, `url`, `api_key`, `timeout_s`, `preloaded` |
| Modelle | hinzufügen, ändern, entfernen: `name`, `family`, `skills`, `context`, `strength`, `strengths`, `tools`, `vision`, `voices`, `speech_language` |
| Kooperation | `cooperation.selection`, `cooperation.router_agent`, `cooperation.canary_rate` |
| Rückmeldungen | `feedback.regenerate`; die URL von `feedback.openwebui` (dessen Schlüssel nur als Dateipfad, § 5) |

1. **Backend hinzufügen:** Die Seite fragt nach der URL und liest wie `setup` die Modellliste des Servers (`/v1/models`, bei Ollama auch dessen Details), schlägt Familie, Kontext und Fähigkeiten vor und lässt die Modelle auswählen. Jeder vorgeschlagene Wert lässt sich vor dem Speichern ändern.
2. Modelle mit `audio.speech` MÜSSEN `voices` haben; die Seite fragt danach, weil der Server sie nicht meldet.
3. Die Seite MUSS die seit dem Start geänderten Neustart-Einstellungen auflisten und einen Neustart anbieten (§ 4).

### 3.3 Nicht in der Weboberfläche

Bleiben bei `setup`, den Befehlen oder in der Datei: Identität und Datenverzeichnis, `node.gateway`, Lauschadressen und Ports, Netze, Netzschlüssel und Mitgliedschaft (`node.networks`, `invite`, `join`, `member`), `remote.enabled`, `remote.listen` und `remote.tls`, Energiequellen mit ihren Tokens, `node.relay_limits` und die Helferrolle. Sie entscheiden, wer den Knoten erreicht und zu welchem Netz er gehört; ein Fehler dort kann den Knoten abschneiden oder öffnen, und die Seite, die ihn korrigieren würde, ist dann womöglich nicht mehr erreichbar. Die Seite zeigt diese Werte nur an und nennt den Befehl, der sie ändert.

## 4. Neustart

1. **Linux und macOS:** Der Knoten schließt Gateway und P2P-Host geordnet, wartet bis zu 30 s auf laufende Aufträge und ersetzt sich dann durch dasselbe Programm mit denselben Argumenten (`exec`). Prozessnummer, systemd-Unit und Log bleiben dieselben.
2. **Windows:** Der Knoten startet dasselbe Programm mit denselben Argumenten als neuen Prozess und beendet sich, sobald der neue Prozess die Verwaltungsadresse geöffnet hat. Startet der neue Prozess nicht binnen 30 s, läuft der alte weiter, und die Seite zeigt den Fehler.
3. Vor dem Neustart MUSS der Knoten die Datei noch einmal prüfen (§ 2.3); ist sie nicht gültig, gibt es keinen Neustart.
4. Startet der Knoten mit der neuen Konfiguration trotzdem nicht, startet ihn systemd oder die geplante Aufgabe wie heute neu, und er scheitert erneut; das Log nennt die Ursache, und `config.yaml.bak` (§ 2.5) ist der Weg zurück. Die Seite SOLL vor dem Neustart darauf hinweisen.
5. Die Seite wartet, bis der Knoten wieder antwortet, und lädt sich dann neu.

## 5. Geheimnisse

1. `GET`-Antworten der Einstellungs-API DÜRFEN KEINE Geheimnisse enthalten: `api_key` von Backends erscheint nur als „gesetzt“ oder „nicht gesetzt“.
2. Ein Geheimnis lässt sich nur ersetzen oder entfernen, nie zurücklesen. Ein leeres Feld beim Speichern heißt „unverändert“.
3. Geheimnisse, die die Konfiguration schon aus der Datei heraushält (`token_env`, `api_key_file`), bleiben draußen: Die Seite zeigt nur den Namen der Variablen oder den Pfad.
4. Client-Schlüssel des Fernzugriffs werden einmal beim Anlegen angezeigt, wie bei `swarmainet client add`.

## 6. Schutz

Die Einstellungsseite ändert, was der Knoten anderen anbietet und wohin er Anfragen schickt. Heute prüft die Verwaltungsadresse nur, dass eine Anfrage von localhost kommt und einen lokalen `Host`-Header trägt. Eine Webseite im Browser des Nutzers kann trotzdem einfache `POST`-Anfragen an `127.0.0.1:7711` schicken (ein Formular oder `fetch` mit `no-cors`); die Antwort kann sie nicht lesen, aber die Aktion geschieht. Für Einstellungen reicht das nicht.

1. Jede ändernde Anfrage (`POST`, `PUT`, `PATCH`, `DELETE`) an `/api/` auf der Verwaltungsadresse, auch die bestehenden (`/api/pause`, `/api/resume`, `/api/stop`, `/api/connect`, `/api/ping`), MUSS:
   - `Content-Type: application/json` tragen, den eine fremde Seite nicht ohne Preflight schicken kann, den das Gateway nicht beantwortet;
   - wenn der Browser `Origin` schickt, den Ursprung der Verwaltungsadresse haben; wenn er `Sec-Fetch-Site` schickt, den Wert `same-origin` oder `none`;
   - den Header `X-SwarmAiNet-Token` mit einem Zufallswert tragen, den der Knoten bei jedem Start erzeugt und nur in die Seite schreibt, die er selbst ausliefert.
2. Anfragen ohne Browser schicken kein `Origin`. Die Befehle `swarmainet pause`, `resume` und `stop` und eigene Skripte lesen das Token aus der Datei `gateway.token` im Datenverzeichnis, die nur der Eigentümer lesen kann.
3. Die Einstellungs-API schickt keine CORS-Header.
4. Die OpenAI-API unter `/v1` bleibt für Anwendungen auf demselben Rechner ohne Token nutzbar; sie ändert keine Einstellungen.
5. Jede Änderung wird mit den geänderten Schlüsseln protokolliert, nie mit Werten von Geheimnissen.
6. **Mehrere Benutzer auf einem Rechner:** Jeder lokale Benutzer erreicht `127.0.0.1`. Die Token-Datei kann nur der Eigentümer lesen, die Seite mit dem Token wird aber jedem lokalen Prozess ausgeliefert. Auf Rechnern, die man mit anderen teilt, schaltet `node.web_settings: false` die Einstellungsseite ab; die Statusseite bleibt.

## 7. API

Alle Endpunkte nur auf der Verwaltungsadresse, alle Antworten JSON.

| Endpunkt | Zweck |
|---|---|
| `GET /api/settings` | aktuelle Werte aus § 3.1 und § 3.2, Nur-Lese-Werte aus § 3.3, Revision, Liste der seit dem Start geänderten Neustart-Einstellungen |
| `PATCH /api/settings` | Änderungen: `{"revision": "…", "set": {"resources.hardware.max_parallel_jobs": 4, …}}`; Antwort: neue Revision, welche Änderungen live gelten und welche einen Neustart brauchen; `400` mit Feld und Meldung der Prüfung, `409`, wenn die Revision veraltet ist |
| `POST /api/settings/discover` | `{"url": "…", "api_key": "…"}` liest die Modellliste eines Servers für § 3.2.1 |
| `POST /api/settings/backends`, `PUT`/`DELETE /api/settings/backends/{name}` | ein Backend mit seinen Modellen hinzufügen, ändern, entfernen |
| `POST /api/settings/clients`, `DELETE /api/settings/clients/{name}` | Clients hinzufügen (die Antwort enthält den Schlüssel einmal) und widerrufen |
| `POST /api/restart` | Neustart (§ 4) |

## 8. Bedrohungen

| Bedrohung | Gegenmaßnahme |
|---|---|
| Eine fremde Webseite ändert über den Browser Einstellungen (CSRF) | nur JSON, Prüfung von `Origin` und `Sec-Fetch-Site`, Token je Start (§ 6.1) |
| DNS-Rebinding | Prüfung des `Host`-Headers wie heute; Token (§ 6.1) |
| Zugriff aus dem Netz | Einstellungen nur auf der Verwaltungsadresse auf localhost; über den Fernzugriff nicht erreichbar ([Fernzugriff](remote-access.md) § 6) |
| Ein falscher Wert legt den Knoten still | Prüfung vor dem Schreiben (§ 2.3) und vor dem Neustart (§ 4.3); Netz und Adressen nicht änderbar (§ 3.3) |
| Eine Änderung überschreibt eine Bearbeitung von Hand | Revision, `409` (§ 2.6) |
| Geheimnisse gelangen über die Seite oder das Log nach außen | nur schreibbar (§ 5), Protokoll ohne Werte (§ 6.5) |
| Ein anderer lokaler Benutzer ändert Einstellungen | Token-Datei nur für den Eigentümer; `node.web_settings: false` auf geteilten Rechnern (§ 6.6) |

## 9. Umsetzung in Stufen

1. ✅ **Schutz der Verwaltungsadresse** (§ 6) für die bestehenden Endpunkte, unabhängig von der Einstellungsseite: JSON, Ursprung und Token je Start für ändernde Anfragen an `/api/`; `gateway.token` für die Befehle; Tests für jede Regel.
2. **Schreiben und Live-Einstellungen:** verschachtelte Änderungen mit erhaltenen Kommentaren, Revision, Sicherung; § 3.1 in der Weboberfläche, einschließlich der Clients des Fernzugriffs; der Ressourcenmanager übernimmt neue Grenzen.
3. **Neustart-Einstellungen und Neustart:** Backends und Modelle mit Modellsuche (§ 3.2.1), Neustart (§ 4) unter Linux, macOS und Windows.
4. **Dokumentation:** Nutzung, Konfiguration, beide Sprachen.

**Gate:** auf einem mit `setup` eingerichteten Knoten, ohne `config.yaml` von Hand zu bearbeiten: `max_parallel_jobs` wird angehoben, und die nächste Zulassungsprüfung nutzt den neuen Wert ohne Neustart; ein neues Ollama-Backend wird über die Modellsuche hinzugefügt, und nach einem Neustart aus der Seite wird sein Modell im Netz angekündigt; Kommentare der Datei bleiben erhalten; eine Änderung nach einer Bearbeitung von Hand wird mit `409` abgewiesen; ein `POST` an `/api/stop` und an `/api/settings` von einer Seite eines anderen Ursprungs im Browser wird abgewiesen; ein `max_parallel_jobs` von `0` oder ein Modell mit `audio.speech` ohne Stimmen wird mit der Meldung der Prüfung abgewiesen, und die Datei bleibt unverändert.

## 10. Offene Fragen

1. **Backends live:** Sollen hinzugefügte Modelle ohne Neustart angekündigt werden? Der Knoten müsste Agenten, Kompetenzprofil und Ankündigungen zur Laufzeit neu aufbauen; der Neustart ist einfacher und verliert nur laufende Aufträge.
2. **Rückgängig machen:** mehr als eine Sicherung aufheben, mit einer Liste der Änderungen in der Seite?
3. **Dienst unter macOS:** Der Neustart ersetzt den Prozess per `exec`; das hilft erst, wenn es einen Dienst unter macOS gibt ([Stand](../../docs/de/status.md)).
4. **Einrichtung im Browser:** Könnte die erste Einrichtung (`swarmainet setup`) später auch in der Weboberfläche laufen, für Nutzer, die kein Terminal wollen? Nicht in dieser Fassung: Vor der Einrichtung gibt es keine Konfiguration und keinen laufenden Knoten.
