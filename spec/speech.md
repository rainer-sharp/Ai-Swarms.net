# Speech output (text to speech) through the swarm (phase 4)

**English** · [Deutsch](de/speech.md)

Status: **implemented** on 16 Dec 2026; acceptance met with one speech model on two providers; tested in Open WebUI on 18 Dec 2026, the same voice with two different models on 27 Dec 2026 (§ 8); measurements in § 7; discussion: [issue #9](https://github.com/rainer-sharp/Ai-Swarms.net/issues/9).

Speech output reads text aloud: answers in Open WebUI, notifications, a voice assistant. Speech models such as Qwen3-TTS, Kokoro or Piper cannot chat: they turn text into audio and nothing else. In the swarm they are a tool node, like transcription, OCR, embedding and reranking models. Together with transcription (`/v1/audio/transcriptions`), this makes a voice assistant whose parts may run on different computers: one hears, one thinks, one speaks.

**Goals**

1. `POST /v1/audio/speech` in the format of the OpenAI speech API, so that Open WebUI and other applications can have text read aloud through the swarm.
2. **The same voice** for everything that belongs together: all parts of a long text, and the sentences of one answer, which Open WebUI sends one at a time.
3. Long texts are split and spoken in parallel, so that they are ready sooner than from one provider.

Unlike OCR, the model is not interchangeable at will: another model speaks with another voice. Unlike embeddings, nothing breaks if it changes once; it only sounds wrong. The swarm therefore chooses the model, but keeps a choice once made (§ 4).

## 1. Skill and agents

1. Speech agents carry the skill `audio.speech`. It is a special skill like `audio.transcribe`: an agent that only has `audio.speech` gets no chat tasks.
2. In the node configuration: `skills: [audio.speech]` and `voices`, the voices the model offers; the first one is its default. There is no standard way to ask a server for its voices (vLLM-Omni has `GET /v1/audio/voices`, Speaches `GET /v1/audio/speech/voices`, OpenAI none), so they are listed. Optionally `speech_language: true` for servers that take a `language` field (vLLM-Omni); then the provider sets it (§ 2).
3. The client MAY name a model (`model`); then only agents with this name are used, and an unknown name gives 404 with the available names. The names of the OpenAI models (`tts-1`, `tts-1-hd`, `gpt-4o-mini-tts`), `swarmainet` and an empty field let the swarm choose: Open WebUI sends `tts-1` by default (§ 7).
4. No fingerprint: the same model with the same voice sounds the same on every provider; a different model sounds different, but the text is spoken correctly.

## 2. Request and answer

- **Request** as in the OpenAI API: `input` (at most 4,096 characters, as at OpenAI), `model` (§ 1.3), `voice`, optionally `response_format` (`mp3`, `opus`, `aac`, `flac`, `wav`, `pcm`; default `mp3` as at OpenAI, not `wav` as at vLLM-Omni: a seventh of the size, § 7), `speed` (0.25 to 4.0) and `instructions` (style, e.g. "calm and friendly"; passed on, servers that do not know it ignore it). Other fields are ignored.
- **Voice:** a voice the chosen model offers is used as it is. Any other name, including the OpenAI voices (`alloy`, `nova`, …) that Open WebUI sends by default, gets the default voice of the model instead of an error (vLLM-Omni answers `alloy` with 400, § 7). Optionally, the requesting node maps names to voices (`tasks.speech_voices`, e.g. `{alloy: vivian, onyx: ryan}`).
- **Language:** with `speech_language: true`, the provider sends `language` (`German`, `English`, otherwise `Auto`), detected from the text as for the language of answers. With `Auto`, three of ten voices of Qwen3-TTS spoke a German test sentence less clearly (§ 7).
- **Answer:** the audio itself, with the matching `Content-Type` (`audio/mpeg`, `audio/ogg`, `audio/aac`, `audio/flac`, `audio/wav`, `audio/pcm`; PCM as 16-bit mono with the sample rate of the model in `X-SwarmAiNet-Sample-Rate`). Since the body is binary, the information that other endpoints return in `swarmainet` comes in headers: `X-SwarmAiNet-Task-Id`, `X-SwarmAiNet-Model`, `X-SwarmAiNet-Voice`, `X-SwarmAiNet-Parts` and `X-SwarmAiNet-Agents` (the agents involved, comma-separated, each as `agent@peer` with the last eight characters of the peer ID, because providers of the same model often have the same agent ID).
- **Errors:** 400 for an empty text, more than 4,096 characters or an unknown format; 404 for an unknown model; 501 for a long text in `opus`, `aac` or `flac` on a node without `ffmpeg` (§ 3); 503 if no speech agent is reachable or all providers of the model fail, e.g. because their speech server is not running, with the reason in the message; 502 for other errors, such as parts that cannot be joined.

## 3. Splitting and distribution

- **Parts of at most 600 characters**, split at the end of a sentence (`.`, `!`, `?`, `;`, line break); a longer sentence at a comma, otherwise at a space. 600 characters give about 45 to 50 seconds of speech, as WAV about 2.3 MB, below the limit of a subtask (2.75 MiB), and far from the length at which Qwen3-TTS stops: with 3,425 characters in one request it spoke only 295 of 522 words (§ 7).
- **All parts of a request go to agents of the same model with the same voice** (§ 4), distributed by the same book as OCR pages and embeddings ([retrieval](retrieval.md) § 2): free slots and seconds per character across all requests, own agents first, at the end a second copy of a slow part if providers are free. 1,712 characters in three parts at the same time took 21.6 s instead of 65.8 s in one piece (§ 7).
- **If a provider fails**, its part goes to another agent of the same model. If there is none, the whole request fails: a text with a gap read aloud is worse than an error. Another model is never used for a single part.
- **Joining:** `pcm` is simply joined; `wav` is joined without its headers and given one new header; `mp3` frames are joined and, if `ffmpeg` is present, copied once into a new file (`-c copy`), because the length in the header of the first part is otherwise wrong (§ 7: shown as 120.5 s instead of 137.4 s; playback was correct). For `opus`, `aac` and `flac`, the parts are requested as `wav` and encoded once with `ffmpeg`; without `ffmpeg`, a text of more than one part gives 501 in these formats.
- **Cut off:** a provider whose backend reports a cut-off answer (`x-audio-truncated: true` at vLLM-Omni) counts the part as failed. With 600 characters this should not happen.
- **Deadline:** `tasks.deadline_s` for the first part and 30 s more for every further one.

## 4. The same voice

Open WebUI does not send an answer as a whole, but sentence by sentence (*Response splitting* by punctuation), each sentence in a request of its own. If the swarm chose the model anew each time, the voice could change in the middle of an answer, as soon as two different speech models are available.

1. The requesting node remembers, for each requested voice name (`voice`, after `tasks.speech_voices`), which model and voice it chose last. As long as an agent of this model is reachable, it keeps the choice; for one hour after the last use, then it chooses anew.
2. The first choice prefers own agents, then trusted ones, then the model with the most providers; for the same input the result is the same on every start.
3. If the model is no longer reachable, the node chooses another one and says so once in the log; the voice then changes, because there is no other way.
4. A named model (§ 1.3) needs no memory: it is used as named.

The same model with the same voice name is the same speaker on every provider: the voices of Qwen3-TTS (CustomVoice) are fixed in the model. Sentence by sentence, however, the sound varies: the prosody, the loudness and, audibly, the timbre change from request to request (the same sentence lasted 24.6 to 29.4 s, § 7; in Open WebUI the voice and loudness changed within an answer, § 8). A fixed `seed` does not help: it makes the same sentence repeatable byte for byte, but different sentences vary just as much (loudness 3.3 to 4.0 dB from sentence to sentence with and without `seed`). The node therefore sends no `seed` and does not adjust the loudness; an even sound within an answer needs the whole answer in one request or a model that keeps it.

## 5. Privacy and protocol

- **Privacy class as for chat text, `reduced` counts as `trusted`.** Unlike transcription and OCR, no voice, recording or photo leaves the node, only text, the same text a chat request would contain. So `public` is allowed if the request or `tasks.privacy_class` says so; the default `trusted` keeps everything with own and trusted devices. `reduced` cannot be applied: a placeholder such as `[PERSON_1]` would be read aloud. This deviates from the proposal in issue #9 (at most `trusted`); see § 9.
- **Voice cloning** (a reference recording of a person, the task `Base` of Qwen3-TTS) is not part of this draft. If it comes, the recording is personal data and goes at most to `trusted`, as for transcription ([privacy classes](privacy-classes.md) rule 7).
- New optional fields, compatible as in [protocol](protocol-v0.1.md) § 4.2:

| Field | Contents |
|---|---|
| `AgentInfo.voices` | the voices of an agent with `audio.speech`; only nodes that understand `ProposePayload.speech` announce it, and a coordinator sends speech tasks only to agents with this field. An older node that lists `audio.speech` as a free tag gets none |
| `ProposePayload.speech` | `{"input", "voice", "format", "speed", "instructions", "language"}` instead of `messages`; `input` at most 1,000 characters |
| `ResultBody.audio` | `{"mime": "…", "data": <base64>}`, for PCM also `sample_rate`; at most 2.75 MiB (`MaxAudioBytes`) |

- A provider MUST refuse: speech to an agent without `audio.speech` (`agent spricht nicht`, "agent does not speak"), chat to an agent that only has `audio.speech` (`agent spricht nur`), a voice that the agent does not offer (`stimme unbekannt`), an empty `input` or more than 1,000 characters (`text leer oder zu lang`), and a task that carries `speech` together with `audio`, `ocr`, `embed`, `rerank` or `image_gen` (`sprachausgabe mit weiterem auftrag zugleich`). `public` and `reduced` from strangers as for chat (`accept_public_tasks`). It sends the text to `/audio/speech` of its backend; an answer above `MaxAudioBytes` counts as failed. Speech tasks are not streamed.
- **Credit:** `prompt_tokens` as reported by the backend, otherwise characters divided by 4; `completion_tokens` as reported by the backend, otherwise 12.5 per second of audio (the codec rate of Qwen3-TTS, § 7).

## 6. Gateway, remote access and configuration

- `POST /v1/audio/speech` on the gateway and, with a client key, at the remote address ([remote access](remote-access.md) § 6).
- Not listed in `GET /v1/models`; status (`speech_models`, with voices and providers) and web interface show them, as for OCR.
- Configuration example (vLLM-Omni):

```yaml
backends:
  - name: tts
    url: http://127.0.0.1:8091/v1
    models:
      - name: Qwen/Qwen3-TTS-12Hz-1.7B-CustomVoice
        family: qwen3-tts
        skills: [audio.speech]
        voices: [vivian, serena, ryan, aiden, eric, dylan, ono_anna, sohee, uncle_fu]
        speech_language: true
        offer: true
```

- In Open WebUI: *Admin Settings → Audio*, text-to-speech engine *OpenAI*, API base URL `http://127.0.0.1:7711/v1` (or the remote address with a client key), any key, model `swarmainet` (or leave `tts-1`), voice e.g. `vivian`, *Response splitting* by punctuation.

## 7. Measurements

Measured on 16 Dec 2026 with Qwen3-TTS (`Qwen/Qwen3-TTS-12Hz-1.7B-CustomVoice`) in vLLM-Omni as a Docker container on a GPU server (GB10), called directly over the LAN. Test texts in German: a sentence (54 characters), a paragraph with a date, an amount and times (281), and a text of six sentences (570), repeated up to 3,425 characters. Checked was whether the text is spoken completely: the audio was transcribed again through the swarm (Nemotron Transcribe) and the words compared. This is a check of the function, not a rating of the voice quality.

| Measurement | Result |
|---|---|
| Speed | 0.44 to 0.46 s of computing per second of speech, from a sentence to 1,712 characters: a sentence (4.6 s of speech) in 2.1 s, the paragraph (24 s) in 10.6 s, 1,712 characters (149 s) in 65.8 s |
| Formats (paragraph, 26 s) | `wav` 48 KB/s (also without `response_format`), `mp3` 7.2 KB/s, `opus` 4.4 KB/s, `flac` 27 KB/s, `pcm` 48 KB/s; 24 kHz mono. Into 2.75 MiB fit about 60 s as WAV, about 6 min as MP3 |
| Length | up to 1,712 characters spoken completely; 3,425 characters stopped after 295 of 522 words, marked only in the header `x-audio-truncated: true` (3,185 output tokens; the model has a context of 4,096) |
| Completeness | sentence and texts without numbers: the same words when transcribed again (similarity 0.97 to 1.0). The paragraph with numbers: date, amount and times came back as digits or wrong ("1.234,46 Euro 45" for "1.234,56 Euro ist noch offen"); whether the speaking or the transcription failed could not be separated |
| Voices and language | all 10 voices spoke a German test sentence completely with `language: German`; with `Auto` three were less clear (similarity 0.81, 0.91, 0.94). Voices: `aiden`, `default`, `dylan`, `eric`, `ono_anna`, `ryan`, `serena`, `sohee`, `uncle_fu`, `vivian` |
| Repeatability | without `seed` the same sentence is different every time (4.24 and 4.40 s; the paragraph between 24.6 and 29.4 s); with `seed` byte for byte the same |
| Several requests at the same time | 4 sentences at once 2.3 s, 8 at once 4.5 s, all correct |
| Parallel parts | 1,712 characters as three parts at the same time: 21.6 s instead of 65.8 s; joined as MP3 complete (each part transcribed again with similarity 0.97 to 0.99) |
| Joining MP3 | two parts simply joined play correctly; `ffprobe` shows 120.5 s instead of 137.4 s for three parts until the file is copied once with `ffmpeg -c copy` |
| Streaming | `stream: true` with `pcm`: about 2 s of audio after 0.95 s, for a sentence as for the paragraph; without streaming the sentence took 1.8 s and the paragraph 11.4 s |
| Requests as from OpenAI clients | `model: tts-1` gives 404, `voice: alloy` gives 400; without `model` and `voice`, the server uses its own default. `speed` and `instructions` are accepted |

**Consequences for the draft:** parts of at most 600 characters (§ 3), MP3 as the default format (§ 2), unknown voices and the OpenAI names are mapped instead of refused (§ 2), `language` set by the provider (§ 2), and the choice of the model is kept across requests (§ 4).

## 8. Acceptance

**Met on 16 Dec 2026 with one speech model**; the same voice with two different models was checked on 27 Dec 2026 (below). Setup: two provider nodes on a VM, both with Qwen3-TTS (`Qwen/Qwen3-TTS-12Hz-1.7B-CustomVoice`) in vLLM-Omni on **the same** GPU server; the requesting node on the same VM; all trusting each other. Completeness was checked by transcribing the audio again through the swarm (Nemotron Transcribe).

| Requirement | Result |
|---|---|
| Tests: speech only to agents with `audio.speech` and to nodes that announce `voices`, speech-only agents get no chat, unknown voice refused by the provider and mapped by the coordinator, splitting at sentence ends, joining of `wav`, `pcm`, `mp3`, `opus`, `aac`, `flac`, failover of a part only within the model, the choice kept per voice name and renewed after an hour or when the model is gone, `reduced` stays with trusted devices, `public` also to strangers, remote access only with a key | `internal/orchestrator/speech_test.go`, `internal/node/speech_test.go`, `internal/gateway/speech_test.go`, `internal/backend/speech_test.go`, `internal/audio/speech_test.go`, `internal/config`, `internal/remote` |
| Same voice | two sentences as Open WebUI sends them (`tts-1`, `alloy`): both from the same model with the voice `vivian`. With two different models: see below |
| Complete | 3,825 characters of German text in 8 parts: 585 and 586 of 586 words when transcribed again, similarity 0.992 to 0.997, the differences single misheard words (“Lastkähnen”) |
| Faster when split | 35.9 s with two providers, 37.0 s with one, 122.7 s for the same 8 parts one after another directly. **Not met as planned (60 % of one provider)**: both providers share one GPU server, and one provider already speaks four parts at the same time. The gain comes from the parallel parts: 29 % of the time one after another |
| Failover | one provider stopped 8 s into the 3,825 characters: all 8 parts from the other provider of the same model, 38.3 s, the text complete (similarity 0.997) |
| Latency | one sentence (64 characters) 20 times directly and through the node: 6 ms more per request, after taking out the length of the audio, which varies by up to 1.5 s from request to request |
| Formats | 1,300 characters in 3 parts as `wav`, `opus`, `flac` and `pcm` (24 kHz in `X-SwarmAiNet-Sample-Rate`): all decode without errors |
| Errors | empty text and more than 4,096 characters 400, unknown model 404 with the available names, unknown format 400 |

**Open WebUI (18 Dec 2026):** Open WebUI 0.14.0 with the engine *OpenAI* for speech to text and text to speech, both at the remote address of a node with a client key, model `swarmainet`, voice `vivian`. Speech input: transcribed by Nemotron Transcribe through the swarm in 266 ms. Read aloud: an answer of 1,596 characters as 19 requests, one per sentence, sent one after another; all from the same model with the voice `vivian`, no errors, 66.6 s of computing for about 150 s of speech, the first sentence after 3.3 s. Heard: the voice and the loudness changed from sentence to sentence (see § 4), and abbreviations such as “354 n. Chr.” were read badly; the model does not expand them (as with numbers and amounts, § 7). Voice mode needs a secure origin in the browser (HTTPS or `localhost`) for the microphone.

**On the road (22 Dec 2026):** Open WebUI next to a node v0.24.0 on a notebook ([`deploy/openwebui`](../deploy/openwebui/README.md)), in a foreign Wi-Fi without a VPN, connected to the network at home only through the helper on a VPS: speech input and reading aloud worked, as did chat, image generation, OCR and document search.

**Two different speech models (27 Dec 2026):** three nodes on a VM that trust each other: one requesting without models, one provider with Qwen3-TTS on the GPU server, one with Piper (`speaches-ai/piper-de_DE-thorsten-medium`, voice `thorsten`) in Speaches 0.8.3 on the CPU of the VM. Requests as from Open WebUI (`tts-1`, one per sentence, MP3), all with the voice name `alloy` except for the controls. All 22 requests succeeded; the sample rate of every file (Piper 22.05 kHz, Qwen3-TTS 24 kHz) matched the model named in the response header.

| Step | Spoken by |
|---|---|
| only Piper in the network, 1 sentence | Piper |
| Qwen3-TTS joins; 6 sentences one after another, 4 at the same time | Piper, all 10 |
| control: new voice name | Qwen3-TTS, so without the memory (§ 4) the voice would have changed |
| Piper stopped, 3 sentences | Qwen3-TTS, one change in the log |
| Piper back, 1 sentence | Qwen3-TTS |
| Qwen3-TTS stopped, 2 sentences | Piper, one change in the log |
| Qwen3-TTS back, 3 sentences | Piper, all 3 |
| control: new voice name | Qwen3-TTS |

Not tested: a provider failing in the middle of a sentence, the hour after which the choice is made anew (unit tests only), and this setup with Open WebUI. Piper needed about 0.1 s per short sentence without a GPU, Qwen3-TTS 1 to 2 s.

**What the acceptance changed:** `X-SwarmAiNet-Agents` named the two providers as one, because both have the same agent ID; it now names agent and peer (§ 2).

## 9. Open questions

1. **`public` or at most `trusted`?** Issue #9 proposed at most `trusted`, as for transcription. The draft allows `public` because only text is sent. Against it: a text read aloud is often an answer from a private conversation, and the application does not tell the node which class that conversation had.
2. **Streaming:** the first audio after 0.95 s instead of after the whole text. For Open WebUI, which sends sentence by sentence, it hardly matters; for long texts and a voice assistant it does. The parts would then go back in order as they are ready (§ 3).
3. **Numbers, amounts and dates:** write them out before speaking (e.g. with a small language model), or leave that to the speech model?
4. **OpenAI voice names:** map `alloy`, `nova`, `onyx` … to voices of similar character by default, or only by configuration as in § 2?
5. **Speech in a chat request** (an answer as text and audio in one request, for a voice assistant without Open WebUI): later, once there is a client for it.
