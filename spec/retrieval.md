# Embeddings through the swarm (phase 4)

**English** · [Deutsch](de/retrieval.md)

Status: **draft** of 15 Dec 2026, not implemented. Discussion: [issue #7](https://github.com/rainer-sharp/Ai-Swarms.net/issues/7). Reranking (issue #8) is to follow in this document.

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

Measured on 15 Dec 2026: `nomic-embed-text` in Ollama returned identical vectors (768 values) for the same text in two calls.

## 2. Request and answer

- **Input:** `input` as a string or a list of strings, `model` as above, optionally `encoding_format` (`float` or `base64`) and `dimensions` (passed on only if the server supports it). Token lists as input are refused with 400.
- **`model`:** the name of an embedding model. `swarmainet` and pattern names are refused with 400, because the swarm would otherwise choose the model and could change it later. An unknown name gives 404 with the list of available names.
- **Answer:** as in OpenAI: `data[]` with `index` and `embedding` in the order of the input, `model`, `usage.prompt_tokens`. In addition `swarmainet` with the agents involved, as for transcription.
- **Batches:** the gateway splits large requests into subtasks of at most 256 texts and 1 MiB of text and sends them in parallel to all providers of the same model. One subtask that fails after all failover attempts fails the whole request, because an index with gaps is worse than a clear error.
- **Too long:** a text longer than the context of the model is refused with 400. Splitting documents is the task of the application.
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

1. Tests: order of the vectors across subtasks, failover only to the same model, an agent with the same name and another fingerprint is never used, `public` refused, older peers without `embed` get no embedding tasks, remote access only with a key.
2. On hardware: the vectors through the swarm match those of a direct call (cosine similarity at least 0.9999).
3. Open WebUI with a document collection via a node: upload, search and answer work; the hits are the same as with a direct connection to the model.
4. Failover: with two providers of the same model, a request keeps working when one fails during a batch; with a provider of another model, it fails with a clear error instead.
5. A batch of 1,000 pieces of text takes at most 20 % longer than directly at the server of the model, with one provider in the local network.

## 7. Open questions

1. Should the node be able to rebuild the vectors for a new model itself? No for now: the index lives in the application.
2. Large `dims` (e.g. 4,096) and many texts make results large; is 256 texts per subtask too many then? The provider can split further if the message limit of 4 MiB would be exceeded.
