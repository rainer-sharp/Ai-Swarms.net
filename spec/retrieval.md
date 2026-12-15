# Embeddings through the swarm (phase 4)

**English** · [Deutsch](de/retrieval.md)

Status: **implemented** on 15 Dec 2026, acceptance met (§ 6). Discussion: [issue #7](https://github.com/rainer-sharp/Ai-Swarms.net/issues/7). Reranking (issue #8) is to follow in this document.

An embedding model turns a text into a vector, so that similar texts get similar vectors. Applications such as Open WebUI use it for document search (RAG): they split documents into pieces, store their vectors and, for a question, look for the pieces with the nearest vectors. Embedding models are small and also run on weak hardware. One model on one node is meant to serve all nodes of a network.

**Goals**

1. `POST /v1/embeddings` in the OpenAI format, so that applications only need a URL and a model name.
2. **The same model, always.** Vectors of different models are not comparable. An index built with one model becomes useless if a single request is answered by another one. A switch to another model MUST never happen silently, not even on failure.
3. Documents stay in the trusted circle.

## 1. Skill and model identity

1. Embedding models carry the skill `retrieval.embed` and only this one. Like `image.generate`, it is a skill a model must have: such an agent gets no chat tasks, and only it gets embedding tasks.
2. **Name:** the model name as its server reports it (`nomic-embed-text:latest`), without the name of the backend. Applications choose the model by this name.
3. **Fingerprint:** at start, the providing node computes the vector of a fixed test text and announces its length and the first 32 values, rounded to four decimal places, in its capability (`AgentInfo.embed`: `{"model", "dims", "probe"}`).
4. **Same model** means: same name, same length, and cosine similarity of the two test vectors of at least 0.999. The same model on another server or another computer passes this test; another quantisation or version usually does not.
5. **Reference:** for every name, the node remembers the fingerprint it saw first (`<data_dir>/embed-models.json`). An agent with the same name and a different fingerprint is never used for this name; the node logs this once. Deleting the file accepts a new reference, for example after a deliberate update of the model; afterwards, the index in the application has to be rebuilt.

Measured on 15 Dec 2026 with `nomic-embed-text` in Ollama: two calls returned identical vectors (768 values). The same model on a GPU and, on another computer, on a CPU gave test vectors with a cosine similarity of 0.999998 (largest deviation of a value 0.0003); the test vector of another text differed with 0.51.

## 2. Request and answer

- **Input:** `input` as a string or a list of strings, `model` as above, optionally `encoding_format` (`float` or `base64`) and `dimensions` (passed on only if the server supports it). Token lists as input are refused with 400.
- **`model`:** the name of an embedding model. `swarmainet` and pattern names are refused with 400, because the swarm would otherwise choose the model and could change it later. An unknown name gives 404 with the list of available names.
- **Answer:** as in OpenAI: `data[]` with `index` and `embedding` in the order of the input, `model`, `usage.prompt_tokens`. In addition `swarmainet` with the agents involved, as for transcription.
- **Batches:** the node splits large requests into subtasks of at most 256 texts, 1 MiB of text and as many vectors as fit into a message. It sends each part to the provider of the same model that will probably finish it first: it keeps track across all requests of how many parts are running at each provider and how many seconds per text it needs, and sends a provider at most as many parts at a time as it has free slots (own models: two). Parts that a provider refuses as busy would wait with growing pauses; a busy fast provider is preferred to a free slow one if it will still be done earlier. If a provider fails, it counts as failed for this request and its part goes to another. If nothing is left to start and a part takes more than twice as long as the finished ones in the median, another free provider calculates it a second time; the first result counts, the other copy is cancelled. If no provider is left, the whole request fails, because an index with gaps is worse than a clear error.
- **Too long:** a text with clearly more tokens than the context of the model (estimated at four characters per token) is refused with 400; what is only just too long is refused by the model server. Splitting documents is the task of the application.
- `GET /v1/models` does not list embedding models, because chat clients would offer them as chat models. The names are in `GET /api/status` and in the web interface.

## 3. Privacy

- At most `trusted`, as for transcription: documents are often personal or confidential. With `public`, the request is refused with 400; `reduced` counts as `trusted`, because a pseudonymised text gives a different vector and so a wrong search.
- Embedding tasks go only to own and trusted agents. In the open network, there is no search for providers.

## 4. Protocol

New optional fields, compatible as in [protocol](protocol-v0.1.md) § 4.2:

| Field | Contents |
|---|---|
| `AgentInfo.embed` | `{"model": "…", "dims": 768, "probe": [32 values]}`; only agents with `retrieval.embed` |
| `ProposePayload.embed` | `{"model": "…", "inputs": ["…"], "dimensions": 0}` instead of `messages` |
| `ResultBody.vectors` | one vector per input as Base64 of 32-bit floats (little endian); in the JSON as long as the text |

A coordinator MUST send embedding tasks only to agents that announce `embed`. Older nodes do not know the field and would treat the task as an empty chat.

A provider checks: skill `retrieval.embed`, name as announced, at most 256 texts and 1 MiB, privacy class not `public`, requester trusted. The vectors are counted in receipts and credit by `prompt_tokens`, like other work.

## 5. Gateway and remote access

- `POST /v1/embeddings` on the gateway and, with a client key, at the remote address ([remote access](remote-access.md) § 6).
- Status and web interface show the embedding models with name, length and providers.

## 6. Acceptance

**Met on 15 Dec 2026.** Setup: one provider node on a VM with `nomic-embed-text` in Ollama on a GPU server, a second on the same VM with the same model in Ollama on its CPU, the requesting node on a third computer; all three in one private network, connected over the LAN.

| Requirement | Result |
|---|---|
| Tests: order across subtasks, failover only to the same model, another fingerprint never used, `public` refused, no embedding tasks to older peers, remote access only with a key | `internal/orchestrator/embed_test.go`, `internal/node/embed_test.go`, `internal/gateway/embed_test.go`, `internal/remote` |
| Vectors as with a direct call (cosine ≥ 0.9999) | 833 pieces of text: minimum 1.0 with one provider; 0.99999 with both, because some parts came from the CPU |
| Open WebUI 0.14 with a document via a node: same hits as directly | two fresh instances, one via the swarm and one directly at Ollama: for 8 of 8 questions the same 5 hits in the same order; the answer with sources from Qwen3.8 Flash was correct in both |
| Failover with two providers of the same model | the GPU provider stopped during a batch of 2,400 texts: all 2,400 vectors, the CPU provider took over its parts |
| Another model gives a clear error | unknown name: 404 with the available names; same name with another fingerprint: error naming the fingerprint (tests) |
| 1,000 pieces at most 20 % slower than directly, one provider | 833 pieces (the documentation of the project, about 600 characters each): 5.0 to 5.1 s instead of 4.7 to 4.8 s directly, +5 to +9 %; with the slow CPU provider in addition the same |

**What the measurements changed:** the draft sent all parts in parallel to all providers. With one provider with one slot, three of four parts were refused as busy and waited: 10 to 11 s instead of 5 s. Distributing by free slots brought it to 5.1 s. With the slow CPU provider in addition, the batch waited for the part that was running there: 20 to 25 s; since the second copy, 5.1 s. Open WebUI sends every piece of text as a request of its own and many at the same time; with a distribution per request, uploading the document took 32 s instead of 4 s directly, with the book across all requests 2.0 s as directly.

## 7. Open questions

1. Should the node be able to rebuild the vectors for a new model itself? No for now: the index lives in the application.
2. Large `dims` (e.g. 4,096) and many texts make results large; is 256 texts per subtask too many then? The provider can split further if the message limit of 4 MiB would be exceeded.
