# Usage

**English** · [Deutsch](de/usage.md)

Every node provides an OpenAI-compatible API and a status page at `http://127.0.0.1:7711`. The gateway listens on localhost only. Any application that knows an OpenAI endpoint can use the swarm: Open WebUI, an IDE or a coding agent. Enter `http://127.0.0.1:7711/v1` as the endpoint; the gateway does not need an API key.

## Model names: how the swarm works

The model name selects the pattern by which the models work together:

| Model name | Pattern |
|---|---|
| `swarmainet` | Default from `tasks.pattern` (draft + verifier + synthesis) |
| `swarmainet/single` | Best specialist, the next one if it fails |
| `swarmainet/parallel` | Up to three models of different families independently, synthesis locally |
| `swarmainet/draft_verify_synthesize` | Draft, review by a different family, synthesis only if flaws are found |
| `swarmainet/parallel_verify` | Like `parallel`, then the synthesis is reviewed by a different family, revision only if flaws are found |
| `swarmainet/cascade` | A cheap model first, review by a different family; only if flaws are found does the best other model solve the task anew |
| `swarmainet/decompose` | A planner (preferably your own model) splits a multi-part task into subtasks with dependencies; each runs with its own pattern, independent ones in parallel, and a synthesis merges the results. If there is nothing to split, the task runs as with `tasks.pattern` |

With `cooperation.selection: bandit`, the plain model name `swarmainet` lets the node choose the pattern per task category from its [competence profile](#feedback-and-competence-profile) instead of using `tasks.pattern`.

```sh
curl -s http://127.0.0.1:7711/v1/chat/completions \
  -H 'Content-Type: application/json' \
  -H 'X-SwarmAiNet-Privacy: trusted' \
  -d '{"model":"swarmainet","messages":[{"role":"user","content":"Write a Python function for prime numbers"}]}'
```

The response additionally contains the field `swarmainet` with the procedure, the review verdict, the flaws found and limitations. `steps[]` lists agent, peer, duration and tokens for each step; a step with `status: "cancelled"` was stopped because another provider answered first ([hedged request](../spec/cooperation.md) § 4.4). `selected_by` says who chose the pattern (`request`, `rules` or `bandit`), `routed_by` who determined the kind of task `skill` (`request`, `rules` or `model`, the [router model](configuration.md)), `domain` the subject area, if one was named or recognised (also if no model offers it), `escalated: true` that the cascade escalated, `graph[]` the subtasks of `decompose` with skill, dependencies, pattern and status, and with the competence profile also `fit`: whether the planning model lacks the skill (`missing`), another one is proven better (`better`), none is better (`not_better`) or data is missing (`unknown`).

## Streaming

With `stream: true`, the answer arrives piece by piece as Server-Sent Events in the OpenAI format. Anything not yet reviewed goes into `delta.reasoning_content`, which Open WebUI shows collapsed as the thinking phase: a heading per step (draft, review, revision, synthesis, escalation) with the model, the text of the draft, the verdict and the thinking of the model that writes the answer. `delta.content` only carries text after which no review follows: with `single` straight away, with `draft_verify_synthesize`, `parallel_verify` and `cascade` the revision or escalation. If the verifier finds no flaws, the reviewed draft follows as one block. Headings and notes follow the language of the request: in English for an English request, otherwise in German; the models answer in the language of the request as well.

If a step fails after it has already streamed text, a separator follows ("This version was discarded; a new one follows.", in German for a German request) and then the new version. The last chunk carries `finish_reason` and the field `swarmainet`. Errors before the first piece are ordinary HTTP errors (e.g. 400); after it, they appear in the text. With tools, the text streams live as well; the tool calls arrive complete in the last piece, only after the node has checked that the model calls nothing but allowed tools. Models on nodes with version 0.3.0 or older answer as one block.

## Optional headers

| Header | Meaning |
|---|---|
| `X-SwarmAiNet-Privacy` | Privacy class `local`, `trusted`, `reduced` or `public`: who may see the request ([privacy classes](../spec/privacy-classes.md)) |
| `X-SwarmAiNet-Skill` | Skill, e.g. `code.python`; if omitted, the router decides |
| `X-SwarmAiNet-Domain` | Subject area: `finance`, `law`, `medicine`, `engineering`, `science` or a name of your own; `none` switches recognition off. If omitted, the router decides ([subject areas](../spec/domains.md)) |
| `X-SwarmAiNet-Agents` | Comma-separated agent IDs to which the selection is restricted (for measurements) |
| `X-SwarmAiNet-Trace: 1` | Texts of the intermediate steps in `steps[].output` |
| `X-SwarmAiNet-Coordinator` | Only for `/v1/jobs`: peer ID of a trusted node that coordinates the job ([below](#asynchronous-jobs)) |
| `X-SwarmAiNet-Substitute` | Only for `/v1/jobs`: peer ID of a trusted node, or `auto`, that holds checkpoints and takes over if the coordinator fails |

Without the header, `tasks.privacy_class` from the configuration applies (default `trusted`): the request only goes to your own or trusted devices. Foreign nodes in the open network can receive `public` tasks and minimised, pseudonymised `reduced` subtasks if they have enabled `accept_public_tasks`. If the privacy class excludes all known agents, the gateway responds with 400 and states the reason, e.g. for `trusted` without your own model and without trusted nodes.

With `reduced`, foreign nodes in the open network also come into question, but they only see a shortened task with placeholders. If the request contains a history or system instructions, your own or a trusted model first rewrites the last request as a self-contained task with only what is needed; foreign nodes get this task instead of the conversation. In it, names, organisations, places, email addresses, phone numbers, IBANs, recognisable passwords and API keys and the like become `[PERSON_1]`, `[EMAIL_1]`, `[SECRET_1]` etc., and the answer comes back with the originals. Names are recognised by your own or a trusted model; terms in `tasks.pseudonymize_terms` are always replaced. Own and trusted devices still see the original. In the thinking phase, the steps "Minimierung" and "Pseudonymisierung" show how much was shortened and how many terms are replaced. Without a model for shortening and recognition, nothing goes to foreign nodes. Details and limits: [privacy classes, rule 9](../spec/privacy-classes.md).

## Open WebUI

1. *Settings → Connections → OpenAI API*: URL `http://127.0.0.1:7711/v1`, any key.
2. The models `swarmainet`, `swarmainet/single` etc. appear in the model selection.
3. For tools (e.g. Open Terminal): in the model's *Advanced Params*, set **Function Calling to "Native"**.

If Open WebUI runs in Docker or on another computer, use [remote access](#remote-access-from-the-local-network) with a key of its own.

**All services through one node.** Besides chat, Open WebUI can send speech input, reading aloud, image generation, OCR and document search to the node; its applications then only need the address of the node and one key. The engines are set in the *Admin Panel → Settings*, not in the personal settings, which offer only the browser and Kokoro.js (leave *Default* there):

| Open WebUI | Setting | Details |
|---|---|---|
| *Audio → Speech-to-Text* | engine *OpenAI*, model `swarmainet` | [transcription](#transcription) |
| *Audio → Text-to-Speech* | engine *OpenAI*, model `swarmainet`, a voice of your speech model | [speech output](#speech-output) |
| *Images* | engine *OpenAI*, any model | [image generation](#image-generation) |
| *Documents → Content Extraction Engine* | *Mistral OCR*, *use Base64* on | [OCR](#text-recognition-ocr) |
| *Documents → Embedding* | engine *OpenAI*, as model the name from the web interface of the node | [embeddings](#embeddings) |

URL everywhere `http://127.0.0.1:7711/v1` or the remote address with the client key. Tested on 18 Dec 2026 with Open WebUI 0.14.0 in Docker via remote access with TLS: all five services through one node, a question about an uploaded PDF answered correctly.

- **Embedding model:** Open WebUI suggests `text-embedding-3-small`; the node answers 404 with the available names, and the document is not indexed. Enter the name of your model and let Open WebUI rebuild the index.
- **Behind a reverse proxy** (e.g. nginx for HTTPS), Open WebUI needs WebSocket forwarding; without it, the interface loads but no answer arrives (Nginx Proxy Manager: *Websockets Support*).
- **Voice mode:** the browser only releases the microphone over HTTPS or on `localhost`.

For Open WebUI on the same computer as a node, e.g. a notebook on the road, [`deploy/openwebui/compose.yaml`](../deploy/openwebui/README.md) presets all of this.

## Remote access from the local network

Devices, containers and agents in the local network can use a node without running a node of their own: the node becomes a **hub**, every client gets its own API key. Only the OpenAI API (`/v1`) is reachable; status, pause, stop, credit and the web UI stay on `127.0.0.1:7711` of the hub. Details and rules: [remote access](../spec/remote-access.md).

Do not put a reverse proxy in front of `127.0.0.1:7711` to reach it from outside: that address has no keys and no limits for `/v1`, because only the computer itself reaches it, and the proxy would open it to everyone who reaches the proxy. Use the remote address instead; it has keys, `max_parallel` and its own TLS ([remote access](../spec/remote-access.md) § 7, § 8).

**Switching it on:** `swarmainet setup` asks for it (“Allow access from the local network with a key?”), also for an existing configuration. It proposes a port (e.g. `7712`), creates the first client and shows URL and key once. By hand: in the configuration

```yaml
remote:
  enabled: true
  listen: [private:7712]   # all private addresses of the computer (LAN, Docker bridge)
```

then restart the node and create a client with `swarmainet client add NAME`. Addresses that appear later, e.g. the Docker bridge when Docker starts after the node, are picked up within 30 s.

**In the application:** URL `http://<hub>:7712/v1` and the key, as for any OpenAI-compatible server.

| Application | URL |
|---|---|
| Open WebUI in Docker on the hub | `http://172.17.0.1:7712/v1` (address of the Docker bridge; in a Compose network the gateway of that network, e.g. `172.18.0.1`) |
| Open WebUI, agent or IDE on another computer | `http://192.168.1.20:7712/v1` (LAN address of the hub) |

```python
from openai import OpenAI
client = OpenAI(base_url="http://192.168.1.20:7712/v1", api_key="sk-swarm-…")
print(client.chat.completions.create(model="swarmainet", messages=[{"role": "user", "content": "Hello"}]).choices[0].message.content)
```

```sh
curl -s http://192.168.1.20:7712/v1/chat/completions -H "Authorization: Bearer sk-swarm-…" \
  -H 'Content-Type: application/json' -d '{"model":"swarmainet","messages":[{"role":"user","content":"Hello"}]}'
```

**Managing clients** on the hub:

```sh
swarmainet client add open-webui                    # key with privacy class trusted, 4 requests at a time
swarmainet client add agent-docs -privacy local     # may only use the hub's own models
swarmainet client list                              # with requests and last use, if the hub is running
swarmainet client revoke agent-docs                 # refused from the next request on, without a restart
```

A client's privacy class is the most open one it may use; without the header `X-SwarmAiNet-Privacy`, its requests get this class, a header may only choose a more closed one. Jobs (`/v1/jobs`) belong to the client that created them.

**One hub per network type:** a hub belongs to exactly one swarm network. For private, group and public tasks, set up separate instances, e.g. `swarmainet setup -config ~/hub-private/config.yaml` and `swarmainet setup -config ~/hub-public/config.yaml`, each with its own port and its own clients. Which network an application reaches is decided by the URL you give it.

**Firewall:** on Windows, the rule that `setup` creates covers the remote address (private and domain networks). On Linux with `ufw`, for example `sudo ufw allow from 192.168.0.0/16 to any port 7712 proto tcp` and, for containers, `sudo ufw allow in on docker0 to any port 7712 proto tcp`.

**Encryption (optional):** without TLS, requests, answers and keys cross the local network in the clear. `setup` offers TLS (`remote.tls: auto`): the hub creates a certificate authority of its own, `remote-ca.pem` in its data directory, and serves only HTTPS. Clients trust this file once:

| Client | Trusting `remote-ca.pem` |
|---|---|
| curl | `curl --cacert remote-ca.pem https://192.168.1.20:7712/v1/models -H "Authorization: Bearer sk-swarm-…"` |
| Python `openai` | `OpenAI(base_url="https://192.168.1.20:7712/v1", api_key="sk-swarm-…", http_client=httpx.Client(verify="remote-ca.pem"))` |
| Linux (system-wide, e.g. for Open WebUI on the host) | `sudo cp remote-ca.pem /usr/local/share/ca-certificates/ai-swarms-hub.crt && sudo update-ca-certificates` |
| Open WebUI in Docker | see below |
| Windows (current user) | `Import-Certificate -FilePath remote-ca.pem -CertStoreLocation Cert:\CurrentUser\Root` |

**Open WebUI in Docker** uses Python; it trusts a bundle that `SSL_CERT_FILE` points to. Put the bundle into its data volume, so that it survives recreating the container (on the hub, container name `open-webui`, standard image):

```sh
docker exec open-webui sh -c 'cp "$(python3 -c "import certifi; print(certifi.where())")" /app/backend/data/ca-bundle.pem'
docker exec -i open-webui sh -c 'cat >> /app/backend/data/ca-bundle.pem' < ~/.swarmainet/remote-ca.pem
```

Then add to the service in the Compose file and recreate the container:

```yaml
    environment:
      - SSL_CERT_FILE=/app/backend/data/ca-bundle.pem
      - REQUESTS_CA_BUNDLE=/app/backend/data/ca-bundle.pem
```

In Portainer, enter the lines in the stack's **editor** (the Compose file), not under “Environment variables” of the stack: those only replace placeholders in the Compose file and do not reach the container. Check with `docker exec open-webui env | grep SSL_CERT_FILE`, then set the connection in Open WebUI to `https://…/v1`. After an update of the image, repeat the two commands, so that the bundle contains its current certificate authorities.

Compare the SHA-256 fingerprint that `setup` and `swarmainet status` show (`remote.tls.ca_sha256`) with that of the copied file. The certificate authority can only certify private addresses and the hub's name, never names on the internet; its key `remote-ca.key` never leaves the hub. Instead of `auto`, `remote.tls: files` with `tls_cert` and `tls_key` uses a certificate of your own; renewed files are picked up within a minute.

**Security:** in networks that others share (guest WLAN, office), use TLS or keep remote access off. Give every application its own key and revoke it if it gets known. Access from outside the local network (internet, VPN) is not supported.

## Coding agents and tools

Requests with `tools` (e.g. from pi or Open WebUI with function calling "Native") go to exactly one model that has `tools: true` in the configuration; the pattern is always `single`, regardless of the model name. The response contains `tool_calls` and `finish_reason: "tool_calls"`, also when streaming.

The tools are executed by the **application itself**, i.e. Open WebUI or the agent on your computer, not by the model. But every result goes back to the model. That is why `allowed_tools` defines per network which tools its models may see:

| Network | without `allowed_tools` | with a list |
|---|---|---|
| own node | all | all |
| private network (PSK) | all | only the list |
| membership network | none | only the list |
| open network, foreign nodes | none | only the list |
| `trusted_peers` | all | all |

If no agent with the required permission is found, the gateway responds with 400. If a model calls a tool that was not shown to it, the response is discarded. Details: [privacy classes, rule 6](../spec/privacy-classes.md).

Content given as a list of text parts is joined. Images come as parts of type `image_url` with an embedded data URL (`data:image/png;base64,…`; PNG, JPEG, WebP, GIF), together at most 2.75 MiB per request, including images earlier in the history; the gateway does not fetch links. They only go to models with `vision: true` ([configuration](configuration.md)), also as verifier; with `reduced`, they stay with your own and trusted devices, because an image cannot be pseudonymised ([privacy classes, rule 10](../spec/privacy-classes.md)). Open WebUI sends images this way.

## Checking code

A request can bring input/output pairs for the code it asks for, in the body field `swarmainet.checks`. The node checks the code of every draft and of the final answer with them in the sandbox and records the result in the competence profile ([cooperation](../spec/cooperation.md) § 2.5). The models never see the cases.

```sh
curl -s http://127.0.0.1:7711/v1/chat/completions -H 'Content-Type: application/json' -d '{
  "model": "swarmainet/parallel",
  "messages": [{"role": "user", "content": "Write a Python function merge_intervals(xs) that merges overlapping intervals."}],
  "swarmainet": {"checks": {"entry": "merge_intervals", "cases": [
    {"args": [[[1, 3], [2, 6], [8, 10]]], "expect": [[1, 6], [8, 10]]},
    {"args": [[]], "expect": []},
    {"args": [null], "raises": "TypeError"}
  ]}}}'
```

- `entry` is the function to call, `args` its arguments as JSON, `expect` the expected value (numbers exactly, tuples as lists) or `raises` the name of the expected exception. 1 to 100 cases, at most 256 KiB.
- The answer contains `swarmainet.check` and, per draft, `steps[].check` with `status` (`passed`, `failed`, `unavailable`, `error`), `cases` and `correct`. If the final answer fails, `limitations` says so, also whether a draft passed.
- The checked code is the longest Python block of the answer. It runs only in the sandbox, today only on Linux with `bwrap`; without it, the answer says `unavailable` and nothing is run.
- Not together with `tools`, and for `/v1/jobs` only if this node coordinates the job.

## Transcription

`POST /v1/audio/transcriptions` accepts a recording in the format of the OpenAI transcription API (`multipart/form-data` with `file`, optionally `language`, `prompt`, `response_format` `json` or `text`) and has it transcribed by a model with the skill `audio.transcribe`, e.g. on another node of your own network. The node providing the model calls `/audio/transcriptions` of its backend (e.g. Whisper); if that does not exist, it sends the recording via the chat as `audio_url` with thinking disabled (e.g. vLLM with Nemotron-Transcribe). The field `model` is ignored; the swarm chooses the model. Audio only goes to your own or trusted devices, never into the open network (`X-SwarmAiNet-Privacy: public` gives 400).

```sh
curl -s http://127.0.0.1:7711/v1/audio/transcriptions -F file=@aufnahme.wav -F language=de
```

One subtask carries at most 2.75 MiB. The gateway splits longer recordings (up to 512 MiB) itself: into pieces of 10 minutes with 1 minute of overlap, as mono MP3 at 16 kHz. It sends up to four pieces through the swarm at the same time and joins the transcripts; within each overlap it looks for the longest common sequence of words and cuts in its middle, so no words are lost or doubled. If a provider stays busy, the piece waits and is sent again; if a piece fails, the whole request fails with the cause. Splitting needs `ffmpeg` and `ffprobe` on the node with the gateway (Debian/Ubuntu: `apt install ffmpeg`; container: the image variant `docker build --target tools -t swarmainet:tools .`, about 260 MB instead of 50 MB); without them, recordings over 2.75 MiB give 413. With `response_format=verbose_json`, the field `swarmainet` contains `duration_s`, `chunks` and the procedure of every piece in `parts[]`.

In Open WebUI: *Admin Settings → Audio → Speech-to-Text*, engine *OpenAI*, URL `http://127.0.0.1:7711/v1`, any key and model.

A transcription model is entered like any other, only with its own skill, so that it never receives text questions:

```yaml
- name: nvidia/NVIDIA-Nemotron-3.5-Transcribe-30B-A4B-NVFP4
  family: nemotron
  skills: [audio.transcribe]
  offer: true
```

## Speech output

`POST /v1/audio/speech` reads a text aloud, in the format of the OpenAI speech API: `input` (at most 4,096 characters), `voice`, optionally `model`, `response_format` (`mp3` by default, also `opus`, `aac`, `flac`, `wav`, `pcm`), `speed` (0.25 to 4) and `instructions`. A model with the skill `audio.speech` speaks it, e.g. Qwen3-TTS in vLLM-Omni on another node of your own network. The answer is the audio file; the headers `X-SwarmAiNet-Model`, `X-SwarmAiNet-Voice`, `X-SwarmAiNet-Parts` and `X-SwarmAiNet-Agents` say who spoke it, `X-SwarmAiNet-Task-Id` names the task, and `X-SwarmAiNet-Sample-Rate` gives the sampling rate in Hz where it is known (needed to play `pcm`).

```sh
curl -s http://127.0.0.1:7711/v1/audio/speech -H 'Content-Type: application/json' \
  -d '{"input":"Good morning, this is the swarm speaking.","voice":"vivian"}' -o hello.mp3
```

With `model` empty, `swarmainet` or an OpenAI name such as `tts-1`, the swarm chooses the model and keeps its choice per voice name for an hour, so that the voice does not change in the middle of an answer that an application sends sentence by sentence; another name uses only that model. A voice the model does not offer, e.g. `alloy`, gets the model's default voice; `tasks.speech_voices` maps names to voices of your models, e.g. `{alloy: vivian, onyx: ryan}`. Models and voices are shown in the web interface under *Speech models* and in `GET /api/status` (`speech_models`).

Longer texts are split at sentence ends into parts of at most 600 characters, spoken at the same time by providers of the same model and joined; if a provider fails, another provider of the same model takes over, never another model. 3,825 characters took 36 s instead of 123 s one after another. Long texts in `opus`, `aac` or `flac` need `ffmpeg` on the node with the gateway (otherwise 501); `mp3`, `wav` and `pcm` work without it. Speech output follows the privacy class like chat text, because only text is sent; `reduced` counts as `trusted`, because placeholders would be read aloud.

In Open WebUI: *Admin Settings → Audio*, text-to-speech engine *OpenAI*, API base URL `http://127.0.0.1:7711/v1` (or the [remote address](#remote-access-from-the-local-network) with a client key), any key, model `tts-1` or `swarmainet`, voice e.g. `vivian`, *Response splitting* by punctuation. The engine *OpenAI* is only offered in the admin panel; the personal settings offer only the browser and Kokoro.js, there leave *Default*. For voice mode, the browser only releases the microphone to Open WebUI over HTTPS or on `localhost`.

A speech model is entered with this skill and its voices; the first is its default. `speech_language: true` for servers that take the field `language` (vLLM-Omni); the provider then sets German or English from the text:

```yaml
- name: Qwen/Qwen3-TTS-12Hz-1.7B-CustomVoice
  family: qwen3-tts
  skills: [audio.speech]
  voices: [vivian, serena, ryan, aiden, eric, dylan, ono_anna, sohee, uncle_fu]
  speech_language: true
  offer: true
```

Numbers, amounts, dates and abbreviations are read as the model reads them; in a test, amounts came back wrong when transcribed again, and “354 n. Chr.” was read badly. Because Open WebUI sends every sentence on its own, voice and loudness can vary from sentence to sentence even with the same model and voice; a fixed `seed` does not change that ([speech output](../spec/speech.md) § 4, § 7, § 8).

## Embeddings

`POST /v1/embeddings` accepts a request in the format of the OpenAI embeddings API (`input` as a string or a list of strings, `model`, optionally `encoding_format` `float` or `base64` and `dimensions`) and has the texts turned into vectors by a model with the skill `retrieval.embed`, e.g. on another node of your own network. Unlike chat, transcription and image generation, **the field `model` decides**: vectors of different models do not fit together, so the swarm never chooses or changes the model itself. The names on offer are shown in the web interface under *Embedding models* and in `GET /api/status` (`embedding_models`); `GET /v1/models` does not list them, so chat clients don't offer them as chat models. Documents only go to your own or trusted devices (`public` gives 400, `reduced` counts as `trusted`).

```sh
curl -s http://127.0.0.1:7711/v1/embeddings -H 'Content-Type: application/json' \
  -d '{"model":"nomic-embed-text","input":["first piece of text","second piece of text"]}'
```

To make sure it really is the same model, every providing node embeds a fixed test text when it starts and announces the length and the first values of the vector. The node remembers this fingerprint for every name the first time it sees it (`embed-models.json` in the data directory) and never uses a model with the same name but a different fingerprint; the log says so once. The same model on another server or another computer passes this check. After a deliberate change of model, delete the file and rebuild the index in the application.

Large requests are split into parts of at most 256 texts and 1 MiB of text. The node sends each part to the provider of the same model that will probably finish it first, at most as many parts at a time as the provider has free slots, and keeps track of this across all requests. If a provider fails, its parts go to the others; if no provider is left, the whole request fails, because an index with gaps is worse than a clear error. When nothing is left to start and a part takes much longer than the others, a free provider calculates it a second time and the first result counts. A text much longer than the context of the model gives 400; splitting documents is the job of the application.

In Open WebUI: *Admin Settings → Documents*, embedding model engine *OpenAI*, URL `http://127.0.0.1:7711/v1` (or the [remote address](#remote-access-from-the-local-network) with a client key), any key, and as embedding model the name from the web interface, e.g. `nomic-embed-text`. If you change the model, Open WebUI has to rebuild its index.

An embedding model is entered with this skill only, so that it never receives chat requests:

```yaml
- name: nomic-embed-text
  family: nomic-bert
  skills: [retrieval.embed]
  context: 2048
  offer: true
```

## Reranking

`POST /v1/rerank` scores documents for a question with a reranking model (skill `retrieval.rerank`), in the format used by llama.cpp, vLLM, Infinity and the external reranker of Open WebUI: `model`, `query`, `documents` (strings or objects with `text`), optionally `top_n` and `return_documents`. The answer lists `results[]` with `index` and `relevance_score`, highest first. As for embeddings, **the field `model` decides**, the names are shown in the web interface under *Reranking models* and in `GET /api/status` (`rerank_models`), and documents only go to your own or trusted devices.

```sh
curl -s http://127.0.0.1:7711/v1/rerank -H 'Content-Type: application/json' \
  -d '{"model":"qwen3-reranker","query":"How tall is the Eiffel Tower?","documents":["Paris is the capital of France.","The Eiffel Tower is 330 metres tall."]}'
```

Every providing node scores a fixed test question with four fixed test documents when it starts; the node remembers these scores per name (`rerank-models.json` in the data directory) and never uses a model with the same name but different scores. Up to 64 documents go undivided to one provider, because reranking lies on the path of every question; larger requests are split and the scores merged. If a provider fails, another provider of the same model takes over. A document that does not fit into the context of the model together with the question gives 400 and is never cut off, because a cut-off document would get a wrong score.

In Open WebUI: *Admin Settings → Documents*, turn on hybrid search, reranking engine *External*, URL `http://127.0.0.1:7711/v1/rerank` (or the remote address with a client key), and as reranking model the name from the web interface. The scale of the scores depends on the model; set the *relevance threshold* for it (Qwen3-Reranker: 0 to 1).

A reranking model is entered with this skill only. llama.cpp needs `--reranking` and no speculative decoding:

```yaml
- name: qwen3-reranker
  family: qwen3-reranker
  skills: [retrieval.rerank]
  context: 8192
  offer: true
```

## Text recognition (OCR)

`POST /v1/ocr` turns images and PDFs into text with OCR models (skill `vision.ocr`), in the format of the Mistral OCR API: `model`, `document` as `{"type": "document_url", "document_url": "data:application/pdf;base64,…"}` or `{"type": "image_url", "image_url": "data:image/png;base64,…"}`, optionally `pages` (page numbers from 0). The answer lists `pages[]` with `index` and `markdown`, the text of the page. With `model: swarmainet` (or `mistral-ocr-latest`, which Open WebUI sends), the swarm chooses among all OCR models; another name uses only that model. The names are shown in the web interface under *OCR models* and in `GET /api/status` (`ocr_models`). Documents only go to your own or trusted devices, also for public requests.

```sh
curl -s http://127.0.0.1:7711/v1/ocr -H 'Content-Type: application/json' \
  -d "{\"model\":\"swarmainet\",\"document\":{\"type\":\"document_url\",\"document_url\":\"data:application/pdf;base64,$(base64 -w0 scan.pdf)\"}}"
```

The node renders PDFs page by page with `pdftoppm` (Debian/Ubuntu: `apt install poppler-utils`; container: the image variant `--target tools`, see [transcription](#transcription)); without it, only images work. Every page is a subtask of its own, distributed over all OCR providers; if one fails, another takes over. At most 50 pages and 32 MiB per request, an image at most 2.75 MiB. A page on which the model runs into its output limit (4096 tokens, mostly an endless repetition) comes back empty with the cause in `swarmainet.page_errors`; the other pages are kept.

In Open WebUI: *Admin Settings → Documents → Content Extraction Engine* *Mistral OCR*, API base URL `http://127.0.0.1:7711/v1` (or the remote address with a client key), any API key, *use Base64* on. Open WebUI sends only PDFs this way.

**Images in chat:** if a chat request contains images and no model that may take it understands images, the node first has every image read by an OCR model and replaces it with its text; a text model then answers. With `tasks.image_ocr: always`, the text is added in addition to the image, which helps small vision models that misread numbers; `never` turns this off. The OCR step appears in `swarmainet.steps` with the role `tool`.

An OCR model is entered with this skill only; it gets no chat tasks, because OCR models cannot answer questions. GLM-OCR (`glm-ocr:bf16` in Ollama) read all test pages correctly; DeepSeek-OCR needs `ocr_prompt: "Free OCR."`. Models with a thinking phase are unsuitable: they take many times as long ([OCR](../spec/ocr.md) § 7).

```yaml
- name: glm-ocr:bf16
  family: glm
  skills: [vision.ocr]
  vision: true
  context: 8192
  offer: true
```

## Image generation

`POST /v1/images/generations` accepts a request in the format of the OpenAI image API (`prompt`, optionally `n` up to 4, `size` such as `1024x1024`, `response_format` `b64_json` or `url`) and has the images generated by a model with the skill `image.generate`, e.g. Z-Image or Stable Diffusion behind llama-swap or LocalAI on another node of your own network. The node providing the model calls `/images/generations` of its backend. The field `model` is ignored; the swarm chooses the model. With `url`, the images come as data URLs. A request with `reduced` stays with your own and trusted devices, because a pseudonymised description would produce an image with placeholders.

```sh
curl -s http://127.0.0.1:7711/v1/images/generations -H 'Content-Type: application/json' \
  -d '{"prompt":"a red bicycle leaning against a blue wall","size":"512x512"}'
```

In Open WebUI: *Admin Settings → Images*, engine *OpenAI*, URL `http://127.0.0.1:7711/v1`, any key and model.

An image model is entered with this skill only, so that it never receives chat requests, and language models never receive image requests:

```yaml
- name: z-image-turbo
  family: z-image
  skills: [image.generate]
  offer: true
```

## Asynchronous jobs

Long tasks, e.g. with `swarmainet/decompose`, can run in the background: `POST /v1/jobs` accepts the same request as `/v1/chat/completions` and responds immediately with a job ID. You fetch the result later; the client does not have to keep the connection open.

```sh
curl -s http://127.0.0.1:7711/v1/jobs -H 'Content-Type: application/json' \
  -d '{"model":"swarmainet/decompose","messages":[{"role":"user","content":"…"}]}'
# {"id":"job-…","object":"job","status":"running","coordinator":"local",…}
curl -s http://127.0.0.1:7711/v1/jobs/job-…
```

| Request | Meaning |
|---|---|
| `POST /v1/jobs` | Submit a job (202); `stream` is ignored |
| `GET /v1/jobs/{id}` | Status `running`, `done`, `failed` or `canceled`; when done, the answer in the format of the chat API under `result` |
| `GET /v1/jobs` | Your own jobs, newest first |
| `DELETE /v1/jobs/{id}` | Cancel a running job (200) or delete a finished one (204) |

With the header `X-SwarmAiNet-Coordinator: <peer-id>`, a trusted node coordinates the job instead of your own, e.g. a computer with models that runs around the clock while the notebook is switched off. That node needs `cooperation.coordinate_for_others: true` ([configuration](configuration.md)). It sees the job in plain text and applies the privacy class from its own view; `local` never leaves your node. If the coordinator is not reachable, `GET` returns the last known status with `coordinator_error`. Finished jobs stay retrievable for 24 hours, also after a restart.

Without further measures, a job is lost if its coordinator fails (it then counts as failed). With `X-SwarmAiNet-Substitute: <peer-id>` or `auto`, a second trusted node holds checkpoints: the task and, with `decompose`, the finished subtasks. If the coordinator stops renewing its lease for 60 seconds, the substitute takes over and continues from the last checkpoint; `GET` then fetches the result there by itself. The substitute also needs `coordinate_for_others: true`, sees the task in plain text and must trust your node. Details: [cooperation](../spec/cooperation.md) § 7.4.

## Feedback and competence profile

Every node keeps a competence profile of the agents it works with: a Glicko-2 rating per agent and skill, plus a verifier statistic (how often a verifier's `issues` or `ok` turned out to be right). It always collects data; with `cooperation.selection: bandit` (the default) it casts the agents, and once a category has enough feedback (`cooperation.min_feedback`, default 20) it also chooses the pattern there ([cooperation](../spec/cooperation.md) § 2, § 3, § 3.5, § 6.3).

Feedback on an answer uses its `task_id` from the field `swarmainet`:

```sh
curl -s http://127.0.0.1:7711/v1/feedback -H 'Content-Type: application/json' \
  -d '{"task_id":"<task_id>","good":true}'
```

| Field | Meaning |
|---|---|
| `good` | the result was good (`true`) or not (`false`) |
| `objective` | `true` for a checked result (tests, exact solution): full weight; otherwise user feedback with weight ¼ |
| `step` | index in `steps[]`, e.g. to rate a draft separately; without it, the final result counts |

The response is 204, or 404 for an unknown task, 409 if feedback was already given for this step, 400 for an invalid step. `swarmainet bench run` sends its assessments as objective feedback automatically. `GET http://127.0.0.1:7711/api/profile` shows the profile; it is stored in `~/.swarmainet/profile.json`. In the answer, `steps[].verdict` shows each verifier's verdict.

**Feedback without extra work** ([cooperation](../spec/cooperation.md) § 2.6):

- **Regenerate:** if the same conversation arrives again within 10 minutes, as with "Regenerate" in Open WebUI, the previous answer counts as user feedback "bad". `feedback.regenerate: false` switches this off.
- **Ratings from Open WebUI:** the node can read the thumbs from Open WebUI and match them to its answers by their text. In Open WebUI, allow API keys (*Admin Panel → Settings → General*), create a key as an admin (*Settings → Account*), store it in a file readable only by you and enter it:

  ```yaml
  feedback:
    openwebui:
      url: http://127.0.0.1:3000
      api_key_file: ~/.swarmainet/openwebui.key
  ```

  Only answers of this node among its last 1,024 tasks are matched; ratings of other models are ignored.
- **Code checks:** if a request brings code checks, the result of the final answer counts with full weight.

**Response time:** with `cooperation.selection: bandit` and a target such as `cooperation.targets.general.latency_p90_s: 20`, the node measures the time to the final answer of every task and keeps its p90 near the target. It first lets the verifier answer without thinking, then synthesis and planner, and only then limits the effort down to `single`; the quality target always comes first. `swarmainet.speed_level` in the answer names the level (0 to 5), steps without thinking carry `thinking: "off"`, and the thinking section adds "ohne Nachdenken" / "without thinking". `GET /api/profile` shows the state under `controls.<category>.latency`. Switching off thinking works with vLLM and llama.cpp; Ollama's OpenAI API ignores it ([cooperation](../spec/cooperation.md) § 4.3).

`GET http://127.0.0.1:7711/api/credit` shows the accounts per peer computed from the receipts: units given and received, balance, the credit limit and whether a peer is exempt (trusted) or over its limit. A foreign peer that has provided nothing to this node yet or is over its limit gets work only via unchoking; everything else from it is refused as `kredit ausgeschöpft`, without naming the balance ([credit](../spec/credit.md), settings in [configuration](configuration.md); `credit.enforce: false` only shows the accounts). Checked work counts more: a result that passed an objective check (canary, code checks, feedback with `objective`) or got `ok` from a reliable verifier, work in a rare skill and a verifier verdict confirmed later raise the units of the receipt by half, a failed check halves them, together × 0.5 to × 2 (`bonuses` counts them; [credit](../spec/credit.md) § 6.1). `own_records` counts the subtasks for which the peer sent no matching receipt; this node booked them from its own record ([credit](../spec/credit.md) § 8). `GET /api/status` shows the same in total as `receipts_own` and per peer as `own` in `ledger`. The web UI shows the same table, with these subtasks next to the number of receipts.

## Commands

| Command | Purpose |
|---|---|
| `setup` | Set up the node in a dialogue: network, models, offering, service, start; with `-config PATH` a further instance ([installation](installation.md)) |
| `init [-open]` | Create configuration and keys, by default with a private network of your own; `-open` for the open network |
| `run` | Start the node |
| `status` | Status of the running node (JSON) |
| `pause`, `resume`, `stop` | Pause or resume foreign tasks, emergency stop (aborts running foreign tasks); pause and emergency stop also apply after a restart until `resume`; if the stored state (`<data_dir>/control.json`) is unreadable or unexpected, the node starts in emergency stop. The commands read the token of the running node from `<data_dir>/gateway.token`; own scripts send it as the header `X-SwarmAiNet-Token` with `Content-Type: application/json` ([web UI settings](../spec/settings.md) § 6) |
| `ping [-net ID] <peer>` | Check the path to a peer |
| `psk FILE` | Create a key for a private network |
| `invite [-with-key] [-lan] [-peer ADDR] [-net ID] [-qr] [-qr-png FILE]` | Create an invitation link (the node must be running), with `-qr` also as a QR code in the terminal, with `-qr-png` as a PNG image |
| `join [-key FILE] <link>` | Join a network from an invitation |
| `network create` | Create a membership network with a root key |
| `member invite\|request\|issue\|install\|revoke\|import-crl\|list` | Admit members and manage certificates; the options of each are shown by `swarmainet help` ([membership network](networks.md#membership-network-groups-and-companies)) |
| `client add [-privacy CLASS] [-parallel N] [-qr] NAME`, `client list`, `client revoke NAME` | Clients of the [remote access](#remote-access-from-the-local-network): `-privacy` is the most open class allowed (default `trusted`), `-parallel` the number of requests at a time (default 4), `-qr` shows the key as a QR code too |
| `tracker [-listen ADDR] [-tls-cert F -tls-key F] [-trust-proxy]` | Run an address mailbox |
| `bench run\|report\|hash` | Benchmark, see [`bench/`](../bench/README.md) |
| `version` | Show the version |

All commands accept `-config PATH` (default `~/.swarmainet/config.yaml`) and `-v` for verbose logs, `run` also `-log FILE` to append the log to a file (moved to `FILE.1` at the start once it exceeds 10 MiB); options come before the other arguments. The program's own messages and help texts are in German.

## Diagnostics

- **`swarmainet status`:** per network (`networks[]`) peer ID, addresses, `reachability` (open network), relay service and reservations, DHT mode and size, published capabilities and `hints` with plain-text advice; per peer network, role and `via: direct|relay`.
- **`swarmainet ping <peer-id>`** (or `/ip4/…/tcp/4711/p2p/<peer-id>`, `-net` for a specific network): known addresses, DHT lookup, connection setup directly or via relay (with a short wait for hole punching), round-trip time, offered agents; on failure with hints on firewall, network key or missing relay.
- **Status page** at `http://127.0.0.1:7711`: resources, own agents, connected nodes, own addresses and receipts; a peer can also be dialled manually there.
- **"kein passender agent verfügbar"** (no suitable agent available): no connected model has the requested skill and privacy class, or all are currently declining (time window, load). `status` shows which agents are known. If the privacy class is the reason, the message says so.
- **"token-limit erreicht"** (token limit reached): the model used up `max_tokens` before it answered, usually by thinking (reasoning models, long histories with tools). Raise `max_tokens` in the request (in Open WebUI under *Advanced Params*) or `tasks.max_tokens`; other failures of a provider only appear as "ausführung fehlgeschlagen" (execution failed), the cause is in the provider's log.
