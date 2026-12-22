# Open WebUI neben einem Knoten

[English](../README.md) · **Deutsch**

[`compose.yaml`](../compose.yaml) startet Open WebUI auf demselben Rechner wie ein Knoten, etwa einem Notebook ohne eigene Modelle: Chat, Spracheingabe, Vorlesen, Bilderzeugung, OCR und Dokumentensuche gehen alle an den Knoten und von dort an die Modelle Ihres Netzes – zu Hause und unterwegs, ohne VPN.

- **Host-Netz, nur auf `127.0.0.1:3000`:** Open WebUI erreicht das Gateway des Knotens direkt auf `127.0.0.1:7711`, ohne Fernzugriff und ohne Client-Schlüssel. Im fremden WLAN ist es von außen nicht erreichbar.
- **`http://localhost:3000` im Browser:** `localhost` gilt als sichere Herkunft, daher gibt der Browser das Mikrofon für den Sprachmodus ohne HTTPS frei.
- **Alle Dienste vorbelegt:** Die Engines für Sprache zu Text, Text zu Sprache, Bilder, Embeddings und Inhaltsextraktion (*Mistral OCR*) zeigen auf den Knoten ([Nutzung](../../../docs/de/usage.md#open-webui)).

## Start

1. Auf dem Rechner läuft ein Knoten, verbunden mit Ihrem Netz ([Installation](../../../docs/de/installation.md)).
2. In `compose.yaml` zwei Namen an Ihr Netz anpassen: `AUDIO_TTS_VOICE` (eine Stimme Ihres Sprachmodells) und `RAG_EMBEDDING_MODEL` (der Name unter *Embedding-Modelle* in der Weboberfläche des Knotens). Bei Embeddings muss der Name genau stimmen; sonst antwortet der Knoten mit 404, und Dokumente werden nicht erfasst.
3. `docker compose up -d`, dann `http://localhost:3000` öffnen und das Admin-Konto anlegen.

Open WebUI übernimmt diese Werte nur beim **ersten Start** in seine Datenbank; spätere Änderungen im *Administrationsbereich → Einstellungen*. Ist Port 3000 belegt, `PORT` ändern.

Getestet unter Linux (Ubuntu) mit Open WebUI 0.14.0. Unterwegs am 22.12.2026 (Knoten v0.24.0): ein Notebook in einem fremden WLAN, ohne VPN, nur über den Helfer auf einem VPS mit den Modellen zu Hause verbunden; Chat, Spracheingabe, Vorlesen, Bilderzeugung, OCR und Dokumentensuche funktionierten. Unter macOS und Windows behandelt Docker Desktop das Host-Netz anders; dort Open WebUI ohne `network_mode: host` betreiben und den [Fernzugriff](../../../docs/de/usage.md#fernzugriff-aus-dem-lokalen-netz) mit Client-Schlüssel nutzen.
