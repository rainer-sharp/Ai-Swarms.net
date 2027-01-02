# Bedrohungsmodell v0.1

[English](../threat-model.md) · **Deutsch**

**Schützenswert:** Prompts und Ergebnisse der Nutzer, die Hardware und Energie der Betreiber, die Integrität der Ergebnisse, die Verfügbarkeit des Netzes.

**Nicht versprochen:** Geheimhaltung auf fremden Rechnern, Korrektheit von Mehrheitsantworten, vollständige Sybil-Resistenz, grenzenlose Echtzeit-Skalierung.

## Angreifer

| Angreifer | Fähigkeiten |
|---|---|
| Neugieriger Anbieter | liest alle Prompts, die er verarbeitet |
| Böswilliger Anbieter | liefert falsche oder manipulierte Ergebnisse, auch Prompt-Injection |
| Trittbrettfahrer | nutzt Kapazität, ohne beizutragen |
| Sybil | erzeugt beliebig viele Identitäten |
| Netzangreifer | Replay, Eclipse, DHT-Vergiftung, Gossip-Spam |
| Webseite im Browser des Betreibers | spricht das lokale Gateway an (CSRF, DNS-Rebinding) |

## Angriffe und Gegenmaßnahmen

| Angriff | Gegenmaßnahme | Stand |
|---|---|---|
| Datenabgriff | Freigabeklassen, Fragmentierung, sensible Teile lokal | Klassen umgesetzt; Fragmentierung offen |
| Gefälschte Ergebnisse | Prüfer anderer Familien, Canary-Aufgaben, Stichproben | Prüfer anderer Familie umgesetzt; Canary ab Phase 3 |
| Überhöhte Selbsteinschätzung (`strength`, `strengths`) | beim Empfang auf 1–10 begrenzt; wirkt nur als Reihung bei gleicher Eignung; Prüfer bleibt aus anderer Familie; gemessene Bewertung (Elo) ersetzt die Angabe | Phase 1: nur vertrauter Kreis; Elo ab Phase 3 |
| Behauptetes Fachgebiet (`domain.…`) eines fremden Knotens | zählt bei der Auswahl nicht ohne Messwert in diesem Gebiet ([Fachgebiete](domains.md) § 6) | umgesetzt; Kanarien decken Fachgebiete nicht ab |
| Prompt-Injection zwischen Modellen | Ergebnisse sind Daten; Begrenzer; strukturierte Ausgaben; Anweisungsmuster verwerfen | umgesetzt (Heuristik) |
| Untergeschobene Werkzeug-Aufrufe (ein Anbieter lässt den lokalen Agenten Befehle ausführen), Abfluss von Werkzeug-Ergebnissen | Werkzeugliste je Netz, ohne Liste keine bei Fremden und in Mitgliedsnetzen; nicht genannte Aufrufe werden verworfen, Verlauf mit anderen Werkzeugen geht nicht an eingeschränkte Agenten; nur Muster `single`, nur Modelle mit `tools: true`. Die Liste prüft nur Namen; Bestätigung riskanter Aufrufe bleibt Aufgabe des Agenten | umgesetzt |
| Stimmen und Inhalte von Aufnahmen bei fremden Knoten | Audio höchstens bis `trusted`, durchgesetzt von Koordinator und Anbieter; nur Agenten mit `audio.transcribe` bekommen Aufnahmen | umgesetzt |
| Eingescannte Dokumente und abfotografierte Seiten bei fremden Knoten (OCR) | OCR höchstens bis `trusted`, auch in einer `public`-Chat-Anfrage, durchgesetzt von Koordinator und Anbieter; nur Agenten mit `vision.ocr`, die `ocr` melden, bekommen Seiten ([OCR](ocr.md) § 5) | umgesetzt |
| Replay | Nonce + Ablaufzeit + Signatur | umgesetzt |
| Identitätsfälschung | Absender = Gegenstelle der Verbindung, Signatur über Peer-ID-Schlüssel | umgesetzt |
| Überlastung des Anbieters | REM: Slots, Zeitfenster, GPU-Minuten, mittlere Auslastung, Temperatur, RAM-Reserve; max. 4 Streams pro Peer; 4 MiB pro Nachricht | umgesetzt |
| Eigenbedarf verdrängt | eigene Nutzung bricht Fremdjobs ab; Aufträge eigener Geräte brechen die anderer ab ([eigene Geräte](own-devices.md)) | umgesetzt |
| Koordinator liest oder missbraucht übergebene Aufträge | nur an beidseitig vertraute Peers, Koordination als Opt-in (`coordinate_for_others`), `local` nie; höchstens 4 Aufträge für andere, 2 je Peer; jeder Auftraggeber sieht nur seine eigenen. Der Koordinator sieht den Auftrag im Klartext und wendet die Freigabeklasse mit seiner eigenen Vertrauensliste an. Ein Ersatzkoordinator (der den Auftrag ebenfalls sieht) nur auf Wunsch je Auftrag und nur, wenn er dem Auftraggeber vertraut; Prüfpunkte nur im Speicher. Doppelte Ausführung nach einer Übernahme: Anbieter lehnen ältere Lease-Epochen ab | umgesetzt |
| Zugriff auf Gateway von außen | Verwaltung nur an localhost gebunden, Prüfung von Absender und Host-Header | umgesetzt |
| Webseite im Browser löst Verwaltungsaktionen aus (CSRF) | ändernde Anfragen an `/api/` nur als JSON, mit eigenem Ursprung und einem Token je Start ([Einstellungen in der Weboberfläche](settings.md) § 6) | umgesetzt |
| Missbrauch des Fernzugriffs auf die OpenAI-API | standardmäßig aus; nur private Adressen des lokalen Netzes; ein widerrufbarer Schlüssel je Client, nur dessen Hash gespeichert; nur `/v1`; Freigabeklasse je Client; ein Netz je Hub; Sperre nach Fehlversuchen; optionales TLS mit eigener Zertifizierungsstelle mit Namensbeschränkung ([Fernzugriff](remote-access.md) § 10) | umgesetzt |
| Trittbrettfahrer | Kreditlimits, Tit-for-Tat, begrenztes Optimistic Unchoking | Quittungen ab Phase 1, Kredit ab Phase 4, Entwurf: [Kredit](credit.md) |
| Sybil | Proof of Useful Work, erarbeitetes Vertrauen, Bürgschaften | Phase 1: nur vertrauter Kreis |
| Bewertungs-Kartelle | subjektives Vertrauen, objektive Prüfungen vor Meinungen | Phase 3 |
| Benchmark-Manipulation | Kanarien nur aus Generatoren (neue Aufgabe je Einsatz), lokaler Ruf der Einreicher ([Kanarien-Pool](benchmark-pool.md)) | Phase 4 |
| Eclipse | viele Einstiegsquellen, Peers aus verschiedenen Netzen, vertraute Peers merken, Diversitätsfilter in Peer-Cache und Routing-Tabelle | Phase 2, umgesetzt ([P2P-Schicht](p2p-layer.md) § 2.1, § 8) |
| DHT-Vergiftung, Gossip-Spam | keine frei beschreibbaren DHT-Werte, Provider-Einträge nur für sich selbst, Fähigkeiten signiert direkt beim Peer, kein Gossip in Phase 2, Ratenlimits | Phase 2, umgesetzt ([P2P-Schicht](p2p-layer.md) § 4, § 5, § 8) |
| Missbrauch fremder Relays | im offenen Netz automatisch nur bei öffentlich erreichbaren Knoten und mit sparsamem Zeit-, Daten- und Verbindungsbudget, abschaltbar; Inhalt Ende-zu-Ende verschlüsselt, Metadaten sichtbar | Phase 2, umgesetzt ([P2P-Schicht](p2p-layer.md) § 6) |
| Verknüpfung privater und öffentlicher Teilnahme | eigener Schlüssel und eigener Host je Netz; private Netze nie im offenen Netz veröffentlicht | Phase 2, umgesetzt ([P2P-Schicht](p2p-layer.md) § 9) |
| Übernommener Helfer, ausgeschiedenes Mitglied, abgefangene Einladung in Gruppen | Mitgliedsnetze: Zertifikat je Knoten, Rolle `helper` ohne Aufträge, Widerruf einzeln, Einladung einmalig ([Mitgliedsnetze](membership.md) § 9) | umgesetzt, auf Hardware über zwei Standorte geprüft; im PSK-Netz Widerruf nur durch neuen Schlüssel für alle |
| Ausführung fremden Codes | Sandbox ohne Netz/Dateien: heute `bwrap` unter Linux; WebAssembly für andere Plattformen zurückgestellt | Phase 4 (Sandbox-Audit), Entwurf: [Sandbox](sandbox.md) |

## Grundsätze

- Keine sicherheitskritische Entscheidung allein auf Basis von Peer-Stimmen.
- Fremde Aufträge haben keine Shell-, Datei-, Browser- oder Netzwerkrechte.
- Fehlende oder veraltete Messwerte führen zu „keine neuen Jobs“, nicht zu „alles erlaubt“.
