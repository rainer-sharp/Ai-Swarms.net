# Document search through the swarm: embeddings and reranking (phase 4)

**English** · [Deutsch](de/retrieval.md)

Status: embeddings (§ 1–7) **implemented** on 15 Dec 2026, acceptance met (§ 6); discussion: [issue #7](https://github.com/rainer-sharp/Ai-Swarms.net/issues/7). Reranking (§ 8) **implemented** on 15 Dec 2026, acceptance met (§ 8.6); discussion: [issue #8](https://github.com/rainer-sharp/Ai-Swarms.net/issues/8).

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

## 8. Reranking

Status: **implemented** on 15 Dec 2026, acceptance met (§ 8.6). Discussion: [issue #8](https://github.com/rainer-sharp/Ai-Swarms.net/issues/8).

The vector search of § 1–7 finds pieces of text that are *similar* to the question, not necessarily the ones that *answer* it. A reranking model (cross-encoder) reads the question and one piece of text together and gives a relevance score. Applications such as Open WebUI let the vector search find some 10 to 50 candidates, have them scored by the reranker and give only the best few to the language model. Reranking models are as small as embedding models (e.g. Qwen3-Reranker-0.6B, bge-reranker-v2-m3).

Unlike embeddings, reranking lies on the path of every question: the application waits for it before the language model starts. So what counts here is latency, not throughput.

### 8.1 Request format

There is no OpenAI standard. The common servers and Open WebUI use the same format, which goes back to Cohere and Jina:

| | llama.cpp (`--reranking`) | vLLM | Infinity | Open WebUI (external reranker) |
|---|---|---|---|---|
| Path | `/v1/rerank`, also `/rerank` | `/v1/rerank`, `/rerank` | `/rerank` | configurable, default `…/v1/rerank` |
| Request | `model`, `query`, `documents[]`, `top_n` | the same | the same | sends `model`, `query`, `documents`, `top_n` = number of documents |
| Answer | `results[]` with `index`, `relevance_score` | the same | the same | reads `results[].index` and `relevance_score` |

Text Embeddings Inference (TEI) uses `/rerank` with `query` and `texts` and answers with a list of `index` and `score`; Ollama has no reranking API. Both are not supported in the first step.

The node therefore offers **`POST /v1/rerank`** in this format:

- **Request:** `model` (required, see § 8.2), `query`, `documents` as a list of strings, optionally `top_n` and `return_documents`. Documents as objects (`{"text": …}`) are accepted and reduced to their text.
- **Answer:** `results[]` with `index` (position in `documents`) and `relevance_score`, sorted by score, highest first, at most `top_n`; with `return_documents` also `document: {"text": …}`. In addition `model`, `usage.prompt_tokens` if the server reports it, and `swarmainet` with the agents involved.
- The scores are passed on as the model server gives them. Their scale depends on the model; applications that cut off by a threshold (Open WebUI: *relevance threshold*) have to set it for the model.

### 8.2 Skill and model identity

1. Reranking models carry the skill `retrieval.rerank` and only this one; like `retrieval.embed`, an agent with it gets no chat tasks.
2. **The client names the model**, as for embeddings. Reasons: a score threshold in the application only fits one model, and the scores of the parts of a split request (§ 8.3) can only be compared if they come from the same model. `swarmainet` gives 400, an unknown name 404 with the available names.
3. **Fingerprint:** at start, the providing node has a fixed test question with four fixed test documents scored and announces the four scores (`AgentInfo.rerank`: `{"model", "probe"}`). **Same model** means: same name and no score deviating by more than 1 % of the range of the four scores. This also keeps the order of all documents whose scores clearly differ; two almost equal scores (e.g. both near 0) may swap places on other hardware. The thresholds are to be confirmed by measurement (§ 8.6), as in § 1 for embeddings.
4. **Reference** as in § 1.5, in `<data_dir>/rerank-models.json`.

### 8.3 Distribution and failover

- A request with up to 64 documents goes undivided to **one** provider: Open WebUI usually sends far fewer, and splitting costs more time than it saves. Larger requests are split into parts of at most 64 documents and 1 MiB of text; every part carries the query. This works because a cross-encoder scores every pair on its own: the score of a document does not depend on the others.
- The provider is chosen by the same book as for embeddings (§ 2): free slots and seconds per document across all requests; own agents first. If a provider fails, it counts as failed for this request and its part goes to another provider of the same model. There is no second copy of slow parts: requests are short, and a second copy would double the load of every question.
- The node merges the scores, sorts them and cuts off at `top_n`. Providers always return all scores of their part; the documents are not sent back.
- **Too long:** the query and a document together must fit into the context of the model, estimated at four characters per token. Clearly longer ones are refused with 400 and are not cut off silently, because a cut-off document gets a wrong score. llama.cpp does not cut off either: beyond its context it answers 400 itself (`exceed_context_size_error`).

Measured on 15 Dec 2026 with Qwen3-Reranker-0.6B (Q8_0) in llama.cpp on a GPU server, called directly over the LAN:

| Question | Result |
|---|---|
| Scale of the scores | 0 to 1 (e.g. 0.9998 for the answer, 0.00002 for an unrelated text) |
| Same request twice | identical scores |
| Score independent of the other documents | 20 documents at once, in two halves and in reverse order: identical scores, so splitting is safe |
| Latency, documents of 1,000 characters | 5 documents 0.09 s, 20 documents 0.35 s (about 17 ms each), 60 documents 0.80 s |
| Several requests at the same time (`parallel = 1`) | the server queues them: 4 requests of 20 documents finish after 0.35 to 1.35 s; none is refused |
| Pair longer than the context | 400 from the server with the number of tokens; nothing is cut off. A pair of 20,000 characters had 5,274 tokens (3.8 characters per token) |
| `top_n`, documents as objects | supported; `return_documents` is ignored, so the node adds the texts itself |

### 8.4 Privacy and protocol

- At most `trusted`, as in § 3: the documents are excerpts from the user's files, the query is their question. `reduced` counts as `trusted`.
- New optional fields, as in § 4:

| Field | Contents |
|---|---|
| `AgentInfo.rerank` | `{"model": "…", "probe": [4 scores]}`; only agents with `retrieval.rerank` |
| `ProposePayload.rerank` | `{"model": "…", "query": "…", "documents": ["…"]}` instead of `messages` |
| `ResultBody.scores` | one score per document of the part, in its order |

- A provider checks as in § 4: skill, name as announced, at most 64 documents and 1 MiB, privacy class not `public`, requester trusted. Credit by `prompt_tokens` if the server reports them, otherwise estimated from the length.

### 8.5 Gateway, remote access and configuration

- `POST /v1/rerank` on the gateway and, with a client key, at the remote address; `/rerank` without `/v1` is not offered, because remote access only allows `/v1`.
- Not listed in `GET /v1/models`; status (`rerank_models`) and web interface show name and providers, as for embeddings.
- In the node configuration, a reranking model is a model of a backend whose server offers `<url>/rerank` next to the OpenAI API (`url` ending in `/v1`), with `skills: [retrieval.rerank]` and its `context`. llama.cpp needs `--reranking` (in a router preset `reranking = true`, and no speculative decoding: `spec-type = none` if the common section sets one) and a model converted as a reranker, e.g. `ggml-org/Qwen3-Reranker-0.6B-Q8_0-GGUF`. If the probe at start fails, the agent is not offered and the node tries again every minute, as for embeddings.
- In Open WebUI: *Admin Settings → Documents*, reranking engine *External*, URL `http://127.0.0.1:7711/v1/rerank` (or the remote address), any key or the client key, as model the name from the web interface.

### 8.6 Acceptance

**Met on 15 Dec 2026**, except for the fingerprint on a CPU. Setup: two provider nodes on a VM, both with Qwen3-Reranker-0.6B (Q8_0) in llama.cpp on a GPU server; the requesting node and Open WebUI 0.14 on a third computer; all in one private network, connected over the LAN.

| Requirement | Result |
|---|---|
| Tests: order and `top_n` across parts, failover only to the same model, another fingerprint never used, `public` refused, no reranking tasks to older peers, remote access only with a key | `internal/orchestrator/rerank_test.go`, `internal/node/rerank_test.go`, `internal/gateway/rerank_test.go`, `internal/protocol/rerank_test.go`, `internal/remote` |
| Scores as with a direct call | 8 questions with 20 documents each: same order for 8 of 8, identical scores; 150 documents in 3 parts: same order as directly |
| Fingerprint | both providers gave identical test scores. **Open:** the same model on a CPU; the second server for it could not be started in the test. Another model with the same name: refused with an error naming the fingerprint (tests) |
| Open WebUI with reranking via a node | two fresh instances with hybrid search, one with the reranker via the node and one directly: for 8 of 8 questions the same 5 hits in the same order with the same scores; the answer with sources from Qwen3.8 Flash was correct in both |
| Failover | the first provider stopped during 40 s of requests: 122 requests, none failed; the one that met the stopped provider took 0.62 s |
| Latency | 20 documents of 1,000 characters: 0.356 s instead of 0.351 s directly, +5 ms in the median of 25; 5 documents +6 ms; a search in Open WebUI 0.44 s via the node, 0.45 s directly |
| Errors | `swarmainet` 400, unknown name 404 with the available names, empty list 400, a document longer than the context 400 before anything is sent |

**What the measurements changed:** when the provider was stopped, every request first took 30 s: a part sent to a provider that can no longer be reached waited with growing pauses for it to come back, as for chat, until the directory dropped it. The parts of embeddings and reranking now return at once and go to another provider of the same model. This also applies to embeddings (§ 2).

### 8.7 Open questions

1. Should `swarmainet` as model let the swarm choose a reranker? For a single request this would be harmless, because no index depends on it; but the threshold in the application would no longer fit. For now no.
2. Should the swarm use reranking itself, e.g. when it searches documents for a tool? Only once there is such a tool.
3. Support TEI's format (`texts`, `score`) as a backend? Only if someone needs it.
