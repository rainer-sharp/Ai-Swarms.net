# Spezifikation (Phase 0)

[English](../README.md) · **Deutsch**

Versionierte, sprachunabhängige Spezifikation von AI-Swarms.net. Grundlage ist das [Gesamtkonzept](../../docs/de/concept.md).

| Dokument | Inhalt |
|---|---|
| [protocol-v0.1.md](protocol-v0.1.md) | Identität, Transport, Envelope, Nachrichten, Ablauf, Zustände |
| [p2p-layer.md](p2p-layer.md) | Phase 2: private und offene Netze, Netzeintritt, Erreichbarkeit, DHT, Relay, Ergebnis auf Hardware |
| [membership.md](membership.md) | Entwurf: Mitgliedsnetze für Gruppen und Firmen, Zertifikate statt Netzschlüssel, Rollen, Widerruf |
| [cooperation.md](cooperation.md) | Phase 3 (Entwurf): Kompetenzprofil, Bandit über Rezepte, PI-Regler, Kaskade, Task-Graph, Lease-Koordinator |
| [domains.md](domains.md) | Entwurf: Fachgebiete wie Finanzen, Recht oder Medizin: Benennung, Erkennung und wie sich Fachmodell und Programmiermodell einen Auftrag teilen; ein Fachmodell kann auch ein Modell plus Dokumentsammlung sein |
| [privacy-classes.md](privacy-classes.md) | Wer darf welche Daten sehen |
| [threat-model.md](threat-model.md) | Angreifer, Angriffe, Gegenmaßnahmen, Umsetzungsstand |
| [measurement-plan.md](measurement-plan.md) | Einzelmodell gegen Schwarm bei gleichem Budget |
| [benchmark.md](benchmark.md) | Erste Benchmark-Runde: Aufbau, Aufgaben, Ablauf, Ergebnis, offene Fragen |
| [benchmark-pool.md](benchmark-pool.md) | Phase 4 (Entwurf): Kanarien-Pool ohne Prüfstelle: Generatoren, die für jede Kanarie eine neue Aufgabe mit berechneter Lösung erzeugen; keine eigenen Messsätze |
| [sandbox.md](sandbox.md) | Phase 4 (Entwurf): fremden Code für Code-Prüfungen und Kanarien in einer `bwrap`-Sandbox ausführen (WebAssembly zurückgestellt), Prüfung, die sich nicht fälschen lässt |
| [remote-access.md](remote-access.md) | Phase 4 (Entwurf): Fernzugriff auf die OpenAI-API eines Hubs aus dem lokalen Netz, ein Schlüssel je Client, eine Instanz je Netzart, Verwaltung bleibt auf localhost |
| [own-devices.md](own-devices.md) | Phase 4 (umgesetzt): Aufträge eigener Geräte gehen Aufträgen anderer vor: Stufen, Verdrängung, neuer Versuch beim abgebrochenen Koordinator, Vorrang über Instanzen auf einem Rechner hinweg |
| [settings.md](settings.md) | Phase 4 (Entwurf): Einstellungen in der Weboberfläche auf localhost, zurückgeschrieben in `config.yaml` mit ihren Kommentaren, live wo möglich, sonst Neustart aus der Seite; Schutz der Verwaltungsadresse gegen fremde Webseiten |
| [retrieval.md](retrieval.md) | Phase 4: Dokumentsuche über den Schwarm: Embeddings und Reranking (`/v1/embeddings`, `/v1/rerank`, beide umgesetzt), immer dasselbe Modell mit Fingerabdruck, höchstens `trusted` |
| [ocr.md](ocr.md) | Phase 4: Texterkennung über den Schwarm (umgesetzt): `/v1/ocr` für Bilder und PDFs im Format der Mistral-OCR-API, eine Seite je Teil, OCR als Schritt im Chat, Fähigkeit `vision.ocr`, höchstens `trusted` |
| [speech.md](speech.md) | Phase 4: Sprachausgabe über den Schwarm (umgesetzt): `/v1/audio/speech` im OpenAI-Format, lange Texte an Satzenden geteilt und parallel gesprochen, dasselbe Modell und dieselbe Stimme über Anfragen hinweg, Fähigkeit `audio.speech` |
| [credit.md](credit.md) | Phase 4 (Entwurf): gegenseitiger Kredit, Konten je Peer aus Quittungen, Kreditgrenzen, Unchoking für Neulinge, Belohnungen, Verrechnung unter einander vertrauenden Peers |

**Versionierung:** `MAJOR.MINOR`. Inkompatible Änderungen erhöhen die Protokoll-ID (`/swarmainet/<version>`). Neue optionale Payload-Felder sind kompatibel. Eine zweite, unabhängige Implementierung (z. B. Rust) prüft die Spezifikation auf Interoperabilität.

**Lizenz:** Die Spezifikation steht unter [CC BY 4.0](../../LICENSE-DOCS). Eigene Umsetzungen des Protokolls sind ausdrücklich erwünscht.

**Gate Phase 0:** Spezifikation versioniert, Testfälle und Bedrohungsmodell vorhanden. Die Testfälle liegen als Go-Tests neben dem Code (`go test ./...`).
