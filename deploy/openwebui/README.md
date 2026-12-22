# Open WebUI next to a node

**English** · [Deutsch](de/README.md)

[`compose.yaml`](compose.yaml) runs Open WebUI on the same computer as a node, e.g. a notebook without models of its own: chat, speech input, reading aloud, image generation, OCR and document search all go to the node, and from there to the models of your network – at home and on the road, without a VPN.

- **Host network, only on `127.0.0.1:3000`:** Open WebUI reaches the gateway of the node directly at `127.0.0.1:7711`, without remote access and without a client key. In a foreign Wi-Fi it is not reachable from outside.
- **`http://localhost:3000` in the browser:** `localhost` counts as a secure origin, so the browser releases the microphone for voice mode without HTTPS.
- **All services preset:** the engines for speech to text, text to speech, images, embeddings and content extraction (*Mistral OCR*) point to the node ([usage](../../docs/usage.md#open-webui)).

## Start

1. A node runs on the computer and is connected to your network ([installation](../../docs/installation.md)).
2. In `compose.yaml`, adjust two names to your network: `AUDIO_TTS_VOICE` (a voice of your speech model) and `RAG_EMBEDDING_MODEL` (the name under *Embedding models* in the web interface of the node). For embeddings the name must match exactly; otherwise the node answers 404 and documents are not indexed.
3. `docker compose up -d`, then open `http://localhost:3000` and create the admin account.

Open WebUI takes these values into its database only on the **first start**; later changes are made in the *Admin Panel → Settings*. If port 3000 is taken, change `PORT`.

Tested on Linux (Ubuntu) with Open WebUI 0.14.0. On the road on 22 Dec 2026 (node v0.24.0): a notebook in a foreign Wi-Fi, without a VPN, connected to the models at home only through the helper on a VPS; chat, speech input, reading aloud, image generation, OCR and document search worked. On macOS and Windows, Docker Desktop handles the host network differently; there, run Open WebUI without `network_mode: host` and use [remote access](../../docs/usage.md#remote-access-from-the-local-network) with a client key.
