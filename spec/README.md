# Specification (phase 0)

**English** · [Deutsch](de/README.md)

Versioned, language-independent specification of AI-Swarms.net. It is based on the [overall concept](../docs/concept.md).

| Document | Contents |
|---|---|
| [protocol-v0.1.md](protocol-v0.1.md) | Identity, transport, envelope, messages, flow, states |
| [p2p-layer.md](p2p-layer.md) | Phase 2: private and open networks, network entry, reachability, DHT, relay, results on hardware |
| [membership.md](membership.md) | Draft: membership networks for groups and companies, certificates instead of a network key, roles, revocation |
| [cooperation.md](cooperation.md) | Phase 3 (draft): competence profile, bandit over recipes, PI controller, cascade, task graph, lease coordinator |
| [domains.md](domains.md) | Draft: subject areas such as finance, law or medicine: naming, recognition, and how a subject model and a programming model share a task; a subject model may also be a model plus a document collection |
| [privacy-classes.md](privacy-classes.md) | Who may see which data |
| [threat-model.md](threat-model.md) | Attackers, attacks, countermeasures, implementation status |
| [measurement-plan.md](measurement-plan.md) | Single model versus swarm at equal budget |
| [benchmark.md](benchmark.md) | First benchmark round: setup, tasks, procedure, result, open questions |
| [benchmark-pool.md](benchmark-pool.md) | Phase 4 (draft): canary pool without a testing authority: generators that create a new task with a computed solution for every canary; no own measurement sets |
| [sandbox.md](sandbox.md) | Phase 4 (draft): running untrusted code for code checks and canaries in a `bwrap` sandbox (WebAssembly postponed), a check that cannot be faked |
| [remote-access.md](remote-access.md) | Phase 4 (draft): remote access to the OpenAI API of a hub from the local network, a key per client, one instance per network type, management stays on localhost |
| [own-devices.md](own-devices.md) | Phase 4 (implemented): tasks from own devices go ahead of tasks from others: levels, displacement, retry at the aborted coordinator, priority across instances on one computer |
| [settings.md](settings.md) | Phase 4 (draft): settings in the web UI on localhost, written back to `config.yaml` with its comments, live where possible, otherwise a restart from the page; protection of the management address against foreign web pages |
| [retrieval.md](retrieval.md) | Phase 4: document search through the swarm: embeddings and reranking (`/v1/embeddings`, `/v1/rerank`, both implemented), always the same model with a fingerprint, at most `trusted` |
| [ocr.md](ocr.md) | Phase 4: text recognition through the swarm (implemented): `/v1/ocr` for images and PDFs in the format of the Mistral OCR API, one page per part, OCR as a step in chat, skill `vision.ocr`, at most `trusted` |
| [speech.md](speech.md) | Phase 4: speech output through the swarm (implemented): `/v1/audio/speech` in the OpenAI format, long texts split at sentence ends and spoken in parallel, the same model and voice kept across requests, skill `audio.speech` |
| [credit.md](credit.md) | Phase 4 (draft): mutual credit, accounts per peer from receipts, credit limits, unchoking for newcomers, rewards, clearing among trusting peers |

The specification exists in English and German ([`de/`](de/README.md)); both versions have the same section numbers. The normative keywords are MUST, SHOULD and MAY (German: MUSS, SOLL, KANN).

**Versioning:** `MAJOR.MINOR`. Incompatible changes increase the protocol ID (`/swarmainet/<version>`). New optional payload fields are compatible. A second, independent implementation (e.g. in Rust) is to check the specification for interoperability.

**License:** the specification is licensed under [CC BY 4.0](../LICENSE-DOCS). Independent implementations of the protocol are expressly welcome.

**Gate phase 0:** specification versioned, test cases and threat model available. The test cases are Go tests next to the code (`go test ./...`).
