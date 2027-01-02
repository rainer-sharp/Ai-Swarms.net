# AI-Swarms.net protocol v0.1

**English** · [Deutsch](de/protocol-v0.1.md)

Status: draft, phase 0/1. Reference implementation: `internal/protocol`, `internal/p2p`.
The keywords MUST, SHOULD and MAY are normative.

## 1. Identity

- Every node has a locally generated Ed25519 key pair. The peer ID is the libp2p peer ID of this key and stays the same when the IP changes.
- There are no accounts and no central registration.

## 2. Transport

| Protocol ID | Purpose |
|---|---|
| `/swarmainet/capability/0.1` | Fetching a peer's signed capability announcement |
| `/swarmainet/task/0.1` | One subtask per stream: offer, acceptance, result, receipt |
| `/swarmainet/pex/0.1` | Peer exchange (phase 2, see [P2P layer](p2p-layer.md) § 2.4) |
| `/swarmainet/job/0.1` | Asynchronous tasks at a coordinating peer (phase 3, see [cooperation](cooperation.md) § 7.4) |
| `/swarmainet/lease/0.1` | Checkpoints and lease at a substitute coordinator (phase 3, see [cooperation](cooperation.md) § 7.4) |
| `/swarmainet/relay-receipt/0.1` | Relay receipts: the client sends a receipt signed by itself, the relay answers with it countersigned or with a refusal (phase 4, postponed, see [credit](credit.md) § 6.2) |

- Framing: exactly one JSON message (envelope) per line, terminated with `\n`, at most 4 MiB.
- mDNS service name: `swarmainet-<network_id>`. Private swarms additionally use a libp2p PSK (then TCP only).
- Inference backend and management port listen on `localhost` only; only the P2P port faces outwards.
- From phase 2 (draft, see [P2P layer](p2p-layer.md)): Kademlia DHT `/swarmainet/kad/1.0.0` (open network) or `/swarmainet/<network_id>/kad/1.0.0` (private network), AutoNAT v2, DCUtR and Circuit Relay v2. The protocols above MUST also be offered over relay connections (limited connections).

## 3. Envelope

```json
{
  "protocol": "/swarmainet/0.1",
  "type": "TASK_PROPOSE",
  "task_id": "<id>",
  "sender": "<peer-id>",
  "expires_at": "2026-10-14T12:05:00Z",
  "nonce": "<128 bit hex>",
  "payload": { },
  "signature": "<base64>"
}
```

**Signature:** Ed25519 over

```
"swarmainet/sig/v0.1\n" + protocol + "\n" + type + "\n" + task_id + "\n" + sender + "\n"
+ expires_at (RFC 3339, UTC, nanoseconds without trailing zeros) + "\n" + nonce + "\n" + hex(sha256(payload-bytes)) + "\n"
```

`payload-bytes` are the bytes of the payload exactly as they appear on the wire (compact JSON).

Receivers MUST discard the message if
1. `protocol` does not match,
2. `expires_at` has been reached,
3. the signature does not match the key in `sender`,
4. `sender` is not the remote end of the connection,
5. the pair (`sender`, `nonce`) has already been seen before expiry (replay).

**Extensibility:** unknown fields in the payload MUST be ignored. New header fields only come with a new protocol version; extensions belong in the payload so that the signature stays stable.

## 4. Messages

| Type | Direction | Payload |
|---|---|---|
| `CAPABILITY_ANNOUNCE` | provider → anyone | `Capability` |
| `TASK_PROPOSE` | coordinator → provider | `ProposePayload` |
| `TASK_BID` | provider → coordinator | `BidPayload` (from phase 3) |
| `TASK_ACCEPT` | provider → coordinator | `subtask_id`, `lease_expiry` |
| `TASK_REJECT` | provider → coordinator | `subtask_id`, `reason` (worded generally), optionally `detail`: the exact reason of a refusal by the resource manager (e.g. RAM reserve, time window), only to trusted peers |
| `TASK_PROGRESS` | provider → coordinator | status or token stream (`ProgressPayload`, § 4.2) |
| `TASK_RESULT` | provider → coordinator | `Result` |
| `VERIFY_REQUEST` | coordinator → verifier | from phase 3, until then `TASK_PROPOSE` with `role: verifier` |
| `TASK_CANCEL` | both | `subtask_id`, `reason` |
| `TASK_RECEIPT` | both | `Receipt` (first from the coordinator, then countersigned back) |
| `TRUST_ATTESTATION` | anyone | from phase 3 |

`TASK_REJECT` has been added compared with the overall concept: a refusal is a terminal state of its own and needs a message of its own.

### 4.1 Capability

```json
{
  "peer_id": "<peer-id>",
  "expires_at": "2026-10-14T12:05:00Z",
  "agents": [{ "agent_id": "ollama/qwen2.5-coder:7b", "model_family": "qwen",
               "skills": ["code.python", "code.review"], "modalities": ["text"], "context_max": 32768,
               "strength": 5, "tools": true }],
  "availability": { "slots_now": 1, "windows": [] },
  "policy": { "accepts": ["trusted"], "retention": "no-prompt-storage" }
}
```

`availability.slots_now` is the number of subtasks the provider would accept now. Towards own devices of the operator it MAY also count slots that their tasks would free by displacing others ([own devices](own-devices.md) § 4).

`strength` (optional, 1–10, missing = unknown) is the provider's self-assessment. Coordinators only use it to order equally suitable agents, e.g. when choosing the verifier; it is not verified (see threat model).

`strengths` (optional) refines it per skill or domain, e.g. `{"code": 8, "code.csharp": 5}`. The most specific entry applies: `code.csharp` before `code` before `strength`. Receivers MUST limit both to 1–10, ignore other values and MAY limit the number of entries (this implementation: 64). Nodes that do not know the field use `strength`.

`tools` (optional, missing = false) indicates that the model can handle tool calls in the OpenAI format (configuration `models[].tools: true`).

`embed` (optional, only for agents with `retrieval.embed`) `{ "model", "dims", "probe" }` identifies an embedding model: name, vector length and the first 32 values of the vector of a fixed test text, rounded to four decimal places ([retrieval](retrieval.md) § 1). A provider announces an embedding model only once this fingerprint is known.

`rerank` (optional, only for agents with `retrieval.rerank`) `{ "model", "probe" }` identifies a reranking model: name and the scores of four fixed test documents for a fixed test question, rounded to four decimal places ([retrieval](retrieval.md) § 8.2). A provider announces a reranking model only once this fingerprint is known.

`ocr` (optional, `true` only for agents with `vision.ocr`) says that the agent recognises text in images and understands the propose field `ocr` ([OCR](ocr.md) § 5). Older providers never set it and therefore never receive OCR tasks, even if they list `vision.ocr` as a free tag.

`voices` (optional, only for agents with `audio.speech`) lists the voices of a speech model, its default first, and says that the agent understands the propose field `speech` ([speech output](speech.md) § 5). Older providers never set it and therefore never receive speech tasks.

`loaded` (optional) says whether the model is loaded at the provider's server right now; missing = unknown. A provider MUST send it only to peers it trusts, because it shows whether the computer was used recently. Coordinators use it only to choose between providers of the same model and for hedged requests ([cooperation](cooperation.md) § 4.5).

The announcement contains no prompts, internal IPs, hardware or energy data and not the reason for availability. `peer_id` MUST match the envelope sender. Receivers check rules 1 to 4 of § 3 for announcements, but not rule 5 (replay): the receiver fetches the announcement itself over a stream it opened, so a third party cannot slip in a recorded one (rule 4), and a provider that sends one of its own older announcements again only shows its own outdated data, at most until its `expires_at`. Because announcements are fetched every minute, a replay cache would only fill up with them. TTL: 5 minutes, fetched when a connection is established and every minute. If the last connection to a peer breaks, its announcement remains valid for another 30 seconds (after that it is discarded, even before the TTL expires), and trusted peers are redialled: the side with the smaller peer ID immediately, the other only after 2 to 3 seconds and only if no connection exists by then. If both dialled at the same time, TCP with port reuse would produce a simultaneous open in which the handshake fails on both sides. A subtask that hits libp2p's dial backoff clears it for this peer and dials once more.

### 4.2 ProposePayload

```json
{
  "subtask_id": "<id>", "role": "specialist|verifier|synthesizer|planner|router|tool",
  "skill": "code.python", "agent_id": "<agent>",
  "messages": [{ "role": "user", "content": "..." }],
  "limits": { "deadline": "...", "max_depth": 1, "depth": 1, "max_subtasks": 8,
              "max_tokens": 2048, "max_bytes": 0, "privacy_class": "trusted" },
  "json_schema": "<optional>",
  "tools": [ ... ], "tool_choice": "auto"
}
```

`messages[]` follows the OpenAI format including `tool_calls` (assistant), `tool_call_id` and `name` (role `tool`). `tools` and `tool_choice` (optional) are the tool descriptions of the calling application and are passed to the model unchanged. The provider does not execute tools; it only returns the calls, which are executed at the requester. Which tools an agent may see is therefore decided by the requester ([privacy classes](privacy-classes.md), rule 6). A provider MUST refuse a task with `tools` if the chosen agent does not announce `tools` (reason `agent beherrscht keine werkzeuge`, "agent does not support tools").

`limits.max_tokens` is the upper limit for the answer. A provider MAY lower it so that input and answer fit into the context of its model. If the model uses up the limit without an answer (typical for reasoning models, whose thinking counts towards the limit), the provider SHOULD cancel with the reason `token-limit erreicht` ("token limit reached"); otherwise a failure is reported only generally (`ausführung fehlgeschlagen`, "execution failed"), without content.

`limits.thinking` (optional) `"off"` asks the provider to answer without thinking; the latency loop sets it for verifier, synthesiser and planner ([cooperation](cooperation.md) § 4.3). A provider SHOULD pass it on to its backend if it can (vLLM and llama.cpp: `chat_template_kwargs.enable_thinking: false`; gpt-oss: `reasoning_effort: low`) and otherwise answer as usual. Providers that do not know the field ignore it.

`audio` (optional) carries a recording for a transcription: `{ "data": <base64>, "mime", "filename", "language", "prompt" }`, at most 2.75 MiB of audio (`MaxAudioBytes`), so that the message stays below 4 MiB. Such a subtask has the skill `audio.transcribe`, the result is the transcript in `result.content`. Voices are personal data: a coordinator MUST NOT send audio with privacy class `public`, and a provider MUST refuse it (`audio nur im vertrauten kreis`, "audio only within the trusted circle"), as well as audio to an agent without `audio.transcribe` (`agent verarbeitet kein audio`) and empty or too large recordings (`aufnahme leer oder zu groß`). The provider passes the recording to its backend's `/audio/transcriptions`, or, if the backend has no such endpoint, to the chat as `audio_url`. A coordinator splits longer recordings into overlapping pieces, each its own subtask, and joins the transcripts itself.

`image_gen` (optional) `{ "prompt", "size", "n" }` asks for image generation instead of chat (skill `image.generate`, at most 4 images, prompt at most 4000 bytes); the result carries the images in `result.images[]` (`mime`, `data` in Base64), together at most 2.75 MiB. A provider MUST refuse `image_gen` for an agent without `image.generate` (`agent erzeugt keine bilder`, "agent does not generate images") and chat for an agent that only offers `image.generate` (`agent erzeugt nur bilder`, "agent only generates images").

`images` (optional, in an element of `messages[]`) carries embedded images: `[{ "mime": "image/png", "data": <base64> }, …]`, formats `image/png`, `image/jpeg`, `image/webp` and `image/gif`, together at most 2.75 MiB per subtask (`MaxImageBytes`). Agents that understand images announce the modality `image`. A coordinator sends images only to such agents and never as `reduced` to strangers, because an image cannot be pseudonymised ([privacy classes](privacy-classes.md), rule 10). A provider MUST refuse images to an agent without `image` (`agent verarbeitet keine bilder`, "agent does not process images"), with `reduced` from strangers (`bilder bei reduced nur im vertrauten kreis`, "images with reduced only within the trusted circle") and in unknown formats or above the limit (`bilder zu groß oder in unbekanntem format`). It passes them to its backend's chat in the OpenAI format as `image_url` with a data URL. Providers with older versions do not know the field; they never announce `image` and therefore never receive images.

`embed` (optional) `{ "model", "inputs", "dimensions" }` asks for embeddings instead of chat (skill `retrieval.embed`, at most 256 texts and 1 MiB of text); the result carries one vector per input in `result.vectors[]`, each as Base64 of 32-bit floats (little endian). A coordinator MUST send it only to agents that announce `embed` with this model. A provider MUST refuse it with privacy class `public` or from a peer it does not trust (`embeddings nur im vertrauten kreis`, "embeddings only within the trusted circle"), for an agent without this model (`agent erzeugt keine embeddings dieses modells`), when empty or too large (`embedding-auftrag leer oder zu groß`), and chat for an agent with `retrieval.embed` (`agent erzeugt nur embeddings`). Tasks with `embed` are not streamed ([retrieval](retrieval.md) § 4).

`rerank` (optional) `{ "model", "query", "documents" }` asks for relevance scores instead of chat (skill `retrieval.rerank`, at most 64 documents and 1 MiB of text including the query); the result carries one score per document in `result.scores[]`, in the order of `documents`. A coordinator MUST send it only to agents that announce `rerank` with this model. A provider MUST refuse it with privacy class `public` or from a peer it does not trust (`reranking nur im vertrauten kreis`, "reranking only within the trusted circle"), for an agent without this model (`agent bewertet keine dokumente mit diesem modell`), when empty or too large (`reranking-auftrag leer oder zu groß`), together with `embed`, and chat for an agent with `retrieval.rerank` (`agent bewertet nur dokumente (reranking)`). Tasks with `rerank` are not streamed ([retrieval](retrieval.md) § 8.4).

`ocr` (optional) `{ "mime", "data" }` asks for the text of one image instead of chat (skill `vision.ocr`, formats as for `images`, at most 2.75 MiB); the result carries the text in `result.content`, which may be empty for a page without text, and `limits.max_tokens` is 4096. A coordinator MUST send it only to agents that announce `ocr`. A provider MUST refuse it with privacy class `public` or from a peer it does not trust (`ocr nur im vertrauten kreis`, "OCR only within the trusted circle"), for an agent without `vision.ocr` (`agent erkennt keinen text`, "agent does not recognise text"), for an empty or too large image or an unknown format (`bild zu groß oder in unbekanntem format`), together with `embed`, `rerank`, `audio` or `image_gen` (`ocr-auftrag mit weiterem auftrag zugleich`), and chat for an agent that only has `vision.ocr` (`agent erkennt nur text (ocr)`). An answer cut off at the token limit is a failure with the reason `token-limit erreicht` (§ 4.2 on `limits.max_tokens`). Tasks with `ocr` are not streamed ([OCR](ocr.md) § 5).

`speech` (optional) `{ "input", "voice", "format", "speed", "instructions", "language" }` asks for a text to be read aloud instead of chat (skill `audio.speech`, `input` at most 1,000 characters, `format` one of `mp3`, `opus`, `aac`, `flac`, `wav`, `pcm`, `language` as ISO 639-1 or empty); the result carries the audio in `result.audio` (`data` in Base64, `mime`, for PCM `sample_rate`), at most 2.75 MiB. A coordinator MUST send it only to agents that announce `voices`, with one of these voices. The privacy class applies as for chat text; a coordinator treats `reduced` as `trusted`, because placeholders would be read aloud. A provider MUST refuse it for an agent without `audio.speech` (`agent spricht nicht`, "agent does not speak"), for a voice the agent does not offer (`stimme unbekannt`), for an empty or too long text (`text leer oder zu lang`), for an unknown format or a speed outside 0 to 4 (`sprachauftrag ungültig`), together with `audio`, `ocr`, `embed`, `rerank` or `image_gen` (`sprachausgabe mit weiterem auftrag zugleich`), and chat for an agent that only has `audio.speech` (`agent spricht nur`). Audio cut off by the backend is a failure with the reason `token-limit erreicht`. Tasks with `speech` are not streamed ([speech output](speech.md) § 5).

`stream` (optional, missing = false) asks for intermediate results. The provider then sends `TASK_PROGRESS` with `{ "subtask_id", "status": "delta", "delta", "reasoning" }` while the model is working: `delta` is new text of the answer, `reasoning` new text of the model's thinking phase, both since the previous progress message. It SHOULD bundle them (the reference implementation sends at most one message every 100 ms or 16 KiB). The concatenated `delta` texts are a preview: what counts is the `TASK_RESULT`, its digest and the receipt. Providers that do not know `stream` send no progress, and the coordinator waits for the result as before. A coordinator MAY ask for `stream` without passing the text on, to see whether the provider has started; if no first text arrives in time, it sends the subtask to another candidate as well and cancels the slower one with `TASK_CANCEL` (hedged request, [cooperation](cooperation.md) § 4.4). A subtask cancelled before its result gets no receipt. Tasks with `audio` are not streamed. With `tools`, only text is streamed: tool calls MUST NOT appear in `TASK_PROGRESS`, they only come in the result, so that the requester can check them before passing them on (rule 6 of the [privacy classes](privacy-classes.md)).

`job` (optional) `{ "id", "epoch" }` names the asynchronous job and its lease epoch ([cooperation](cooperation.md) § 7.4). A provider MUST refuse a subtask whose epoch is lower than the highest it has seen for this job (reason `veraltete lease-epoche`, "stale lease epoch"); it remembers epochs for at least 6 hours.

`depth` counts the delegations so far (1 at the first receiver). A provider MUST refuse if `depth > max_depth`; a missing or zero `max_depth` counts as 1, not as unlimited (nodes up to 0.24 send 0 with embeddings, reranking, OCR and speech). Further delegations inherit equal or stricter limits and consume the same budget.

### 4.3 Result

As in the overall concept: `task_id`, `subtask_id`, `producer_peer`, `role`, `result {status, summary, content}`, `evidence[]`, `confidence {value, kind}`, `limitations[]`, `usage`. For tasks with tools, `result` additionally contains `tool_calls[]` (`id`, `type: "function"`, `function {name, arguments}`); `content` may then be empty. For image generation, `result.images[]` carries the images, for embeddings `result.vectors[]` the vectors, for reranking `result.scores[]` the scores, for speech output `result.audio` the audio; for OCR, `result.content` is the text of the page. `confidence.kind = "self-reported"` is not a calibrated probability; `evidence.digest` proves that something is unchanged, not that it is correct.

### 4.4 Receipt

Fields: `task_id`, `subtask_id`, `coordinator`, `provider`, `role`, `agent_id`, `model_family`, `status`, `finished_at`, `duration_ms`, `prompt_tokens`, `completion_tokens`, `result_digest`, `coordinator_sig`, `provider_sig`.
What is signed is `"swarmainet/receipt/v0.1\n" + JSON(receipt without signatures)`. The provider only countersigns if the digest and token counts match its work and `finished_at` lies between the acceptance of the subtask and now, with 5 minutes of tolerance for differing clocks; the coordinator may lower the token counts to plausible upper bounds, which the provider accepts ([credit](credit.md) § 2). Receipts are idempotent over (`task_id`, `subtask_id`, `provider`). If no matching receipt arrives, the provider keeps an own record signed only by itself; it counts only in its own accounts and is never sent ([credit](credit.md) § 8).

**Relay receipts** (planned, postponed; [credit](credit.md) § 6.2) use the same structure with three optional fields: `kind: "relay"`, `relay_seconds` (time of the reservation in the period) and `circuits` (relayed connections). `coordinator` is the client, `provider` the relay, `task_id` is `relay`, `subtask_id` names the period (`<network>/<start time>`), `finished_at` is its end, `status` is `ok`; tokens and digest stay empty. Receipts without these fields sign exactly as before, so older nodes keep verifying task receipts. Over `/swarmainet/relay-receipt/0.1` the client sends `{"receipt": …}` signed as coordinator; the relay answers `{"receipt": …}` with its signature added, or `{"error": "…"}`.

## 5. Flow of a subtask

```
Coordinator                         Provider
  TASK_PROPOSE  ───────────────────▶  checks privacy class, trust, deadline, depth, REM
               ◀───────────────────  TASK_ACCEPT (lease) | TASK_REJECT
               ◀───────────────────  TASK_PROGRESS*
               ◀───────────────────  TASK_RESULT | TASK_CANCEL
  TASK_RECEIPT (signed) ───────────▶ checks, countersigns
               ◀───────────────────  TASK_RECEIPT (signed by both)
```

The lease (`lease_expiry`) runs until the deadline of the subtask, at most 5 minutes for other peers and at most 30 minutes for trusted peers (slow reasoning models, `decompose`); without a deadline, 5 minutes. If the coordinator aborts, it sends `TASK_CANCEL` and resets the stream; the provider aborts the inference. If the stream ends before the result, the subtask counts as aborted.

## 6. States

`CREATED → DISCOVERING → OFFERED → ACCEPTED → RUNNING → REVIEWING → COMPLETED`;
`OFFERED → REJECTED`; from every non-terminal state `CANCELLED`, `EXPIRED`, `FAILED`.
A transition into the same state is allowed (idempotent repetition).

## 7. Provider acceptance rules (phase 1)

| Privacy class | trusted peer | other peer |
|---|---|---|
| `local` | refuse | refuse |
| `trusted` | accept* | refuse |
| `reduced` | accept* | only with `accept_public_tasks: true`*, minimised and pseudonymised by the coordinator ([privacy classes](privacy-classes.md), rule 9) |
| `public` | accept* | only with `accept_public_tasks: true`* |

\* provided the resource manager agrees. If it refuses for lack of capacity (reason `keine kapazität`, "no capacity"), the rate limit applies (`busy`) or the requester has exhausted its credit (`kredit ausgeschöpft`, [credit](credit.md) § 4), the coordinator tries other candidates and, if all are busy, retries with increasing intervals (1 s to 8 s, at most 2 minutes or until the deadline). The same applies, for at most 30 seconds, if every candidate was only busy or temporarily unavailable: not reachable, connection lost during the subtask, or the provider aborted because its backend failed or its resource manager needed the slot (`abbruch durch anbieter`, "aborted by provider", [own devices](own-devices.md) § 3); a node that is restarting is often back within seconds. Other refusals and errors are final. A peer is trusted if its key is listed under `trusted_peers`, if it is a participant of a private swarm (PSK) or if it is an admitted peer with role `member` or `issuer` in a [membership network](membership.md).
