# Changelog

**English** · [Deutsch](de/CHANGELOG.md)

All notable changes to AI-Swarms.net. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/); versions follow [Semantic Versioning](https://semver.org/) with the usual caveat for 0.x: incompatible changes are still possible between minor versions.

## [Unreleased]

## [0.27.0] – 2027-01-02

The router now recognises subject areas and more programming languages: a question about taxes, law or medicine goes to a model entered for it, and the strength of a model can be stated per skill. With `reduced`, passwords and keys no longer reach foreign nodes if they can be recognised as such. Several stores that grew without limit in long-running nodes are now bounded; a 24-hour endurance test helped to find them. The documentation now describes every configuration key. The protocol stays at version 0.1; nodes with 0.27.0 and 0.13.x to 0.26.0 work together.

### Upgrade notes

- **Nothing has to be changed:** existing configurations stay valid. Look at the log after the first start: it names skills with a typo.
- **Ratings per language start anew:** for languages the router now tells apart, such as C#, Java or SQL, agents start from their `strength`; until now their results counted under `code`.
- **Several networks:** the documentation wrongly said that `trackers` and `allowed_tools` under `node.networks` are taken over from the first network. They have to be entered per network; the behaviour has not changed. ([configuration](docs/configuration.md#network-keys-node))
- **Going back to an older version:** versions up to 0.26.0 do not know the key `strengths` and do not start with it; remove it from `config.yaml` first.

### Added

- **`reduced`: passwords and keys are replaced:** foreign nodes now get `[SECRET_1]` instead of private keys, access keys with a known form (among others OpenAI, Anthropic, GitHub, AWS, Google, Slack, JWT) and values the text names as a password or key (`password=…`, “my password is …”, JSON fields), also where the same password stands elsewhere without its name. Until now only credentials in URLs were recognised. A password that nothing marks as one is still not found; what must not leave the trusted circle belongs in `trusted`. ([privacy classes](spec/privacy-classes.md), rule 9)
- **Strength per skill:** `strengths` refines `strength` per skill or domain, e.g. `strengths: {code: 8, code.csharp: 5}`; the most specific entry applies. It counts for choosing the verifier and as the starting value of the competence profile; measured results replace it as before. Existing configurations stay valid. Older nodes ignore the new field of the announcement and keep using `strength`. Before going back to an older version, remove `strengths` from `config.yaml`. ([protocol](spec/protocol-v0.1.md))
- **More programming languages:** the router now tells apart C, C#, Java, JavaScript, TypeScript, Kotlin, Swift, PHP, Ruby, shell and SQL in addition to Python, Go, C++ and Rust, so the competence profile rates each on its own. Ratings so far collected under `code` are kept but no longer count for requests whose language is now recognised when casting; the agents start there from their `strength`. ([cooperation](spec/cooperation.md) § 3.4)
- **Subject areas are recognised:** a question about taxes, law, medicine, engineering or science now goes to a model with this area (`skills: [general, domain.finance]`), if one is available; otherwise nothing changes. The client can name the area with `X-SwarmAiNet-Domain` or switch recognition off with `none`; the answer shows it as `domain`. With a router model set, it also determines the area. An area only claimed by a foreign node does not count without measured results. ([subject areas](spec/domains.md) § 3)
- **Warning for unknown skills:** at the start, the node warns about unknown names in `skills` and `strengths`, such as `domain.laws` or `code.*`, and suggests the likely name; own subject areas stay allowed. All configuration keys are now described in the documentation, above all those for resources and energy. ([configuration](docs/configuration.md))

### Fixed

- **GPU minutes per day count running tasks:** `schedule.gpu_minutes_per_day` only saw finished tasks, so a node accepted new ones although those still running had already used up the limit. Their time now counts continuously, also in `GET /api/status`, and is saved every minute, so a crash loses at most the last minute. Running tasks are not aborted at the limit. A task running past midnight only counts towards the new day with the time after midnight. If `gpu-usage.json` is damaged or unreadable, the node warns instead of silently starting at zero. ([configuration](docs/configuration.md))
- **Memory in long-running nodes:** the coordinator kept an entry for every provider it had ever used. It now keeps at most the 2,000 most recently used ones; entries with running subtasks always stay. The competence profile (`profile.json`) likewise keeps at most 2,000 agents and drops those not assessed for the longest time, own agents never; before, it grew with every assessed agent and was rewritten in full with every task. ([cooperation](spec/cooperation.md) § 2.1)
- **Credit bonuses are cleaned up with their receipts:** the node remembered every receipt of its own tasks for the bonuses until the restart and never shortened the journal `credit-bonus.jsonl`; it also kept a credit account for every peer it had ever exchanged work with. All three now go when the receipt store drops the receipts. Found in a [24-hour endurance test](bench/report-soak.md) with changing participants. ([credit](spec/credit.md) § 6.1)
- **Exaggerated strength is limited:** a foreign node could announce a `strength` above 10 and thus get a starting value that measurements would hardly have caught up with. Values from other nodes are now limited to 1–10. ([threat model](spec/threat-model.md))
- **numpy in the sandbox:** on Debian and Ubuntu with the system’s numpy, programs using it failed in the `bwrap` sandbox, because a link to a library under `/etc/alternatives` was missing. Correct solutions were thus counted as wrong, also in `swarmainet bench`; earlier measurements of code tasks on such computers may be too low. The directory is now visible read-only, nothing else of `/etc`. ([sandbox](spec/sandbox.md) § 4.3)
- **Subject areas are separate:** a model with `domain.medicine` counted as almost as suitable for `domain.finance` as a finance model, because only the part before the dot was compared; its measurements counted there as well. Now only the same area or a refinement (`domain.finance.tax`) is related. Other skills are unchanged: `code.java` still helps for `code.csharp`. ([subject areas](spec/domains.md) § 2)
- **Subject questions no longer count as code or maths so easily:** a question about a billing, building or legal “code”, or one with figures such as an amount or a dose, went to a programming or maths model, and the verifier only compared a result. Such questions are now general requests or go to a subject model. ([cooperation](spec/cooperation.md) § 3.4)
- **`price_only` without a PV system:** `resources.energy.mode: price_only` needed the sensor `grid_export` and otherwise accepted no foreign tasks. Now `price` is enough. ([configuration](docs/configuration.md))
- **Home Assistant errors are visible:** an invalid token, an unknown sensor or an unreachable server only appeared in the verbose log. Now there is one warning per sensor with the reason, and one line when it answers again. ([configuration](docs/configuration.md))

## [0.26.0] – 2026-12-28

Whoever shares a computer with strangers no longer has to wait on it: tasks from own devices now displace those of others, also across separate instances on the same computer. Among several providers of the same model, the coordinator prefers one that has it loaded already, and what it has learned about response times survives a restart. A task aborted by its provider is tried again instead of failing. The protocol stays at version 0.1; nodes with 0.26.0 and 0.13.x to 0.25.0 work together.

### Upgrade notes

- **`trusted_peers` in the open network now have priority:** tasks from these peers displace those of strangers if no slot is free, also if the entry is a friend's. `resources.prioritize_own_devices: false` restores the previous behaviour. ([networks](docs/networks.md#own-devices-count-as-foreign))
- **Several instances on one computer** only take each other into account once `resources.yield_lock` is set in both and `resources.yield: true` in the one that gives way; without it, nothing changes.
- **Going back to an older version:** versions up to 0.25.0 do not know the keys `prioritize_own_devices`, `yield_lock` and `yield` and refuse to start with them; remove them from `config.yaml` first.

### Added

- **Loaded models preferred:** providers tell trusted peers which of their models are loaded (asked from Ollama, llama.cpp as router and vLLM; `preloaded: true` counts as loaded). Among several providers of the same model, the coordinator asks one that has it loaded, and a hedged request avoids providers that would have to load first. A loaded weaker model never overtakes a better one. Strangers in the open network do not get this information. `GET /api/status` shows it as `loaded` per agent. Works together with older versions, which simply count as unknown. ([cooperation](spec/cooperation.md) § 4.5, [protocol](spec/protocol-v0.1.md) § 4.1)
- **Priority for own devices:** if a task from an own device finds no free slot, the node aborts a task from a stranger or a group member and takes it, strangers first and the most recently started first. Own devices are the nodes of a private network and, in the open network, the peers in `trusted_peers`. All other limits stay in force; only the GPU load of foreign tasks no longer locks own devices out. On by default, off with `resources.prioritize_own_devices: false`. For separate instances on one computer, name the same file under `resources.yield_lock` in both and set `resources.yield: true` in the one that gives way: own use and tasks from own devices in one then also displace strangers in the other. `GET /api/status` shows the running tasks per level under `resources.foreign_levels`. ([own devices](spec/own-devices.md))
- **Guide for your own DNS seed:** how to run a start node of the open network, with configuration, DNS records and checks. ([networks](docs/networks.md#running-your-own-dns-seed))

### Changed

- **Hedged requests keep their measurements:** the times to the first token per provider, from which the node derives how long it waits before a hedged request, are now stored in the competence profile (`profile.json`) and survive a restart. Measurements of a provider not seen for 30 days are dropped. `GET /api/profile` shows them under `first_token`. ([cooperation](spec/cooperation.md) § 4.4)

### Fixed

- **Abort by the provider is no longer final:** if a provider aborted a subtask because its operator needed the models, the coordinator went to the next candidate, but failed the step if there was none, and the attempt used up a place in `max_subtasks`. It now waits and tries again, as when a backend fails. ([protocol](spec/protocol-v0.1.md) § 7)

## [0.25.0] – 2026-12-22

Releases are now signed: from this version on, `install.sh` and `install.ps1` check an SSH signature of the checksums against the key of the maintainer and refuse a release without a valid one. The receipt store no longer grows without bound and survives a crash while writing; work done for a coordinator that sends no receipt is booked from the provider's own record. Go and the dependencies are at the versions `govulncheck` asked for. In addition, unknown patterns and missing speech models now get clear error codes, and the P2P layer, the node key and PDF rendering have tests for their checks. The protocol stays at version 0.1; nodes with 0.25.0 and 0.13.x to 0.24.0 work together.

### Security

- **Dependencies and Go updated:** Go 1.27.5 (also in the `Dockerfile`), `pion/dtls/v3` 3.1.16, `golang.org/x/net` 0.65.0, `golang.org/x/crypto` 0.62.0, `golang.org/x/text` 0.45.0 and OpenTelemetry 1.48.0 are at or above the fixed versions `govulncheck` named for 0.24.0 (among them GO-2026-7069, GO-2026-7052 and several in the standard library). GO-2024-3218 in `go-libp2p-kad-dht` has no fix yet; the DHT is only active in the open network. A new CI workflow runs `govulncheck` on every change and weekly and fails on reached vulnerabilities for which a fixed version exists.

### Upgrade notes

- **Installation needs `ssh-keygen`:** `install.sh` and `install.ps1` check the signature with `ssh-keygen` (OpenSSH 8.1 or later). On Linux it is in the package `openssh-client`; on macOS and Windows 10/11 it is already there. Without it, the installation stops with a note. ([installation](docs/installation.md#signed-releases))
- **Speech output answers `503`** instead of `502` if no speech model is available; applications that react to `502` should also treat `503` as temporary.
- **Receipts are pruned at the first start:** receipts older than `credit.receipt_retention_d` (default 720 days) are dropped, as are invalid and duplicate lines, and `receipts.jsonl` is then rewritten; invalid lines and an incomplete end of the file are saved to `receipts.jsonl.damaged`. Providers only countersign receipts whose `finished_at` is at most 5 minutes off their own clock, so keep the clocks of nodes synchronised (NTP).

### Added

- **Retention for receipts:** the receipt store no longer grows without bound. Receipts older than `credit.receipt_retention_d` days are dropped (default: eight half-lives of the credit, 720 days; after that a receipt counts for less than 0.4 %), and above `credit.max_receipts` (default 100,000) the oldest are dropped. The node prunes at the start, once a day and when the maximum is exceeded by a tenth, and then rewrites `receipts.jsonl` atomically. Until now, a node that serves the open network for months kept every receipt in memory and on disk. ([credit](spec/credit.md) § 3, [configuration](docs/configuration.md#mutual-credit-credit))
- **Own records shown separately:** accounts in `GET /api/credit` and the web UI show how many subtasks the provider booked from its own record because the peer sent no matching receipt (`own_records`); `GET /api/status` has the total as `receipts_own` and per peer `own` in `ledger`. ([usage](docs/usage.md), [credit](spec/credit.md) § 8)
- **Signed releases:** from 0.25.0, every release carries `SHA256SUMS.sig`, an SSH signature (Ed25519) of the checksums, created by the maintainer offline after rebuilding the archives and comparing them with GitHub's (`scripts/sign-release.sh`). `install.sh` and `install.ps1` check it with `ssh-keygen` and refuse a release from 0.25.0 on without a valid signature; until signed, a new release stays a draft. Until now, the checksums came from the same place as the archives and only protected against broken downloads. ([installation](docs/installation.md#signed-releases), [contributing](CONTRIBUTING.md#releases))

### Changed

- **Speech output: 503 if no speech model is available:** `/v1/audio/speech` now answers `503 Service Unavailable` instead of `502 Bad Gateway` if no speech model is reachable or all providers of the model fail, e.g. because the speech server behind them is not running; the message names the model and the last error. Open WebUI only shows the status text, and “Bad Gateway” looked like a fault of the node. ([speech output](spec/speech.md) § 2)

### Fixed

- **Unknown pattern refused:** a model name with a pattern that does not exist, such as `swarmainet/paralell`, now gets `400` with the allowed patterns, for chat and `/v1/jobs`; until now the request failed with `502`.
- **Delegation depth without `max_depth`:** a provider treats a missing or zero `max_depth` as 1 instead of unlimited, as the protocol requires; coordinators now always send it. Nodes up to 0.24 send 0 with embeddings, reranking, OCR and speech and keep working. ([protocol](spec/protocol-v0.1.md) § 4.2)
- **Code checks with very long code:** code longer than 64 KiB is no longer run in the sandbox; the answer counts as failed with `limit: code`. ([cooperation](spec/cooperation.md) § 2.5)
- **Slot free sooner when the coordinator leaves:** if the coordinator closed the connection after the result without sending a receipt, the provider still waited 30 s for it and kept the slot. It now books its own record at once and frees the slot.
- **Work counts without a receipt:** if a coordinator sent no receipt after the result, or one that did not match the work, the provider booked nothing, and the coordinator got the work without debt. The provider now stores an own record signed only by itself, with the token counts at the plausible upper bounds, and books it in its account; it does not count for clearing. This is what the threat model already described. ([credit](spec/credit.md) § 8)
- **Plausible completion time in receipts:** a provider only countersigns a receipt if its `finished_at` lies between the acceptance of the subtask and now, with 5 minutes of tolerance for differing clocks. Until now, a coordinator could date a receipt years into the future, so that it would never expire in the receipt store. ([protocol](spec/protocol-v0.1.md) § 4.4)
- **Receipts survive a crash while writing:** if the node stopped in the middle of writing a receipt (power loss, full disk), the incomplete line stayed at the end of `receipts.jsonl`, the next receipt was appended to it, and both were lost at the next start; the credit then counted less work than was done. The node now saves an incomplete end of the file to `receipts.jsonl.damaged` and cuts it off before writing again, and a failed write no longer leaves half a line. When loading, it only takes receipts signed by both sides, each once, so that a receipt duplicated in the file is no longer counted twice in the credit; skipped lines are logged with their line number.

## [0.24.0] – 2026-12-19

The management of a node is now protected against web pages open in the operator's browser: until now, such a page could pause or stop the node or make it connect to a peer. Own scripts that call the management need a token from now on (see the upgrade notes). In addition, an example shows Open WebUI next to a node, using chat, speech, images, OCR and document search through the swarm, and a draft specifies settings in the web UI. The protocol stays at version 0.1; nodes with 0.24.0 and 0.13.x to 0.23.1 work together.

### Security

- **Management address protected against foreign web pages (CSRF):** a web page open in the browser of the operator could send simple `POST` requests to `127.0.0.1:7711` and so pause or stop the node or make it connect to a peer; it could not read the answer. Changing requests to `/api/` now have to be JSON, come from the node's own page or from no browser, and carry a token that the node creates at every start (`X-SwarmAiNet-Token`, file `gateway.token` in the data directory). The web UI and the commands `pause`, `resume`, `stop` and `ping` send it themselves; the OpenAI API under `/v1` is unchanged. ([web UI settings](spec/settings.md) § 6)

### Upgrade notes

- **Own scripts** that call `/api/pause`, `/api/resume`, `/api/stop`, `/api/connect` or `/api/ping` need `Content-Type: application/json` and the header `X-SwarmAiNet-Token` with the content of `<data_dir>/gateway.token`; otherwise they get `403`. Commands of an older version get `403` from an updated node; update the program file and the running node together, as `install.sh` does.

### Added

- **Open WebUI next to a node:** `deploy/openwebui/compose.yaml` runs Open WebUI on the same computer as a node, for example a laptop without models of its own, with chat, speech input and output, image generation, OCR and document search through the swarm; the usage guide lists the settings of every service, tested with Open WebUI 0.14.0. ([Open WebUI](deploy/openwebui/README.md), [usage](docs/usage.md#open-webui))
- **Draft: settings in the web UI:** frequent settings changed in the web UI on localhost and written back to `config.yaml` with its comments, live where possible, otherwise a restart from the page; stage 1 is the protection above. ([web UI settings](spec/settings.md))
- **Own devices count as foreign:** the network guide explains why requests from your own other devices are subject to the resource limits of the providing node, and how to raise `max_parallel_jobs` for a server that only serves your own devices. ([network types](docs/networks.md#own-devices-count-as-foreign))

## [0.23.1] – 2026-12-17

The helper of a private network on a VPS now carries recordings and long answers for members on the road: in a test, an application in a Docker container used a notebook node for transcription and evaluation instead of fixed servers, and longer recordings could exceed the previous relay limit of 8 MiB per connection. The program itself is unchanged; only the template for the VPS helper and the documentation are new. The protocol stays at version 0.1; nodes with 0.23.1 and 0.13.x to 0.23.0 work together.

### Changed

- **VPS helper of the private network:** the template `deploy/vps/private.yaml` raises the relay limits to 64 MiB and 30 minutes per connection (`node.relay_limits`, previously 8 MiB / 10 minutes), so that recordings for transcription and long answers also get through from on the road. Existing installations: add the line to `data-private/config.yaml` and restart the container.

## [0.23.0] – 2026-12-16

The node now learns by default which models and patterns work: the competence profile casts creators and verifiers from the start, and once enough feedback has come in for a kind of task, the node also chooses the pattern there, for example the cheaper cascade where it is good enough. Feedback now also comes without extra work, from "Regenerate" and, if you like, from the thumbs in Open WebUI. The protocol stays at version 0.1; nodes with 0.23.0 and 0.13.x to 0.22.0 work together, and existing configurations keep working.

### Added

- **Feedback from everyday use:** if the same conversation arrives again within 10 minutes, as with "Regenerate" in Open WebUI, the previous answer counts as user feedback "bad" (`feedback.regenerate`, on by default). With `feedback.openwebui` (URL and the API key of an admin account), the node reads the thumbs from Open WebUI and matches them to its answers by their text. Code checks of a request now also count for the pattern when the synthesis delivered the answer. ([cooperation](spec/cooperation.md) § 2.6, [usage](docs/usage.md#feedback-and-competence-profile))

### Changed

- **Learned selection is the default** (`cooperation.selection: bandit`): the competence profile casts creators and verifiers, canaries check the agents, and the planner and the latency loop use the profile. The bandit only chooses the pattern of a kind of task once 20 weighted pieces of feedback have come in there (`cooperation.min_feedback`); before that, `tasks.pattern` applies as before, without exploration. Where the cascade reaches the quality target at lower cost, the bandit then chooses it. `cooperation.selection: rules` keeps the previous behaviour. ([cooperation](spec/cooperation.md) § 3.5)

### Fixed

- **Feedback on a step after a hedged request:** the competence profile left out cancelled attempts, so the index in `steps[]` given with `POST /v1/feedback` or by code checks could point to the wrong step. Cancelled attempts now stay in the list and only count as neither success nor failure.

### Upgrade notes

- **Learned selection is now on** unless your configuration sets `cooperation.selection`. Creators and verifiers are cast by the competence profile, and canaries send up to 5 % extra subtasks (20 % for newcomers) to your own and trusted agents; `cooperation.canary_rate: 0` switches them off, `cooperation.selection: rules` restores the previous behaviour completely. The pattern stays `tasks.pattern` until a kind of task has 20 weighted pieces of feedback.
- **A node with only one model family** now answers with `single` instead of `draft_verify_synthesize`, because a verifier of another family is missing; `cooperation.selection: rules` keeps the old pattern.
- **"Regenerate" counts as feedback:** the same conversation within 10 minutes marks the previous answer as bad. Applications that send identical requests on purpose can switch this off with `feedback.regenerate: false`.
- **Ratings from Open WebUI** need an API key of an admin account (`feedback.openwebui`); only answers among the last 1,024 tasks of the node are matched.

## [0.22.0] – 2026-12-16

The swarm can now read text aloud: speech models such as Qwen3-TTS on one node serve all nodes of your network through `/v1/audio/speech`, for example for Open WebUI, and long texts are spoken by several providers at the same time. A provider that accepts a step but stays silent, because it is still loading its model or its laptop went to sleep, no longer holds up the answer: after 20 s without a first token, the next candidate gets the same step. The protocol stays at version 0.1; nodes with 0.22.0 and 0.13.x to 0.21.0 work together, and existing configurations keep working without changes.

### Added

- **Speech output through the swarm:** `POST /v1/audio/speech` in the format of the OpenAI speech API, also through remote access. Speech models such as Qwen3-TTS carry the skill `audio.speech` and their `voices` and get no chat tasks. Long texts are split at sentence ends, spoken at the same time by providers of the same model and joined in the requested format (`mp3` by default); if a provider fails, another provider of the same model takes over. The node keeps its choice of model and voice per voice name, so that the voice does not change in the middle of an answer that Open WebUI sends sentence by sentence; `tasks.speech_voices` maps names such as `alloy` to voices of your models. Speech output follows the privacy class like chat text, `reduced` counts as `trusted`. Tested with Qwen3-TTS in vLLM-Omni on two providers: 3,825 characters of German text complete in 36 s instead of 123 s one after another, 6 ms more per sentence than directly. ([speech output](spec/speech.md), [usage](docs/usage.md#speech-output))
- **Hedged request for silent providers:** if a provider accepts a step but sends no first token within a time limit, e.g. because it is still loading its model or its laptop went to sleep, the same subtask also goes to the next candidate; the first one with text wins, the other is cancelled and gets no receipt. The time limit is `tasks.first_token_timeout_s` (default 20 s, 0 = off) until the node has measured the provider, then three times its usual time to the first token. Not for steps with tools. Cancelled attempts appear in `steps[]` as `cancelled` and do not count in the competence profile. Tested with Ollama: with a time limit of 1 s, an unloaded model cost 1.1 s instead of 3.1 s and a frozen provider 1.1 s instead of 36 s. ([cooperation](spec/cooperation.md) § 4.4, [issue #13](https://github.com/rainer-sharp/Ai-Swarms.net/issues/13))

### Changed

- **Container image variant `tools`:** the variant with `ffmpeg` now also contains `poppler-utils` and fonts, so a gateway in a container can read PDFs for OCR; build it with `docker build --target tools -t swarmainet:tools .` (about 260 MB). The former name `--target audio` builds the same. ([installation](docs/installation.md), [usage](docs/usage.md#text-recognition-ocr))

### Upgrade notes

- **Speech output** only uses providers on 0.22.0; nodes with older versions do not announce voices. Update the nodes that run speech models, and list the voices of each speech model under `voices`, the default voice first; a model with `audio.speech` without `voices` stops the node at start.
- **Opus, AAC and FLAC** for texts longer than one part need `ffmpeg` on the node with the gateway (container image variant `tools`); without it such requests give 501. MP3, WAV and PCM work without it.
- **Hedged requests are on by default** (`tasks.first_token_timeout_s: 20`). Chat steps now always ask providers for progress, also when the application does not stream. Set the key to `0` to keep the previous behaviour.

## [0.21.0] – 2026-12-16

Embedding, reranking and OCR models on one node now serve all nodes of your network, so document search in Open WebUI can run entirely through the swarm. With learned selection switched on, the node also keeps response times near a target: the verifier and synthesis answer without thinking first, before the effort is cut. The protocol stays at version 0.1; nodes with 0.21.0 and 0.13.x to 0.20.0 work together, and existing configurations keep working without changes.

### Added

- **Embeddings through the swarm:** `POST /v1/embeddings` in the OpenAI format, also through remote access. An embedding model on one node serves all nodes of your network, e.g. for document search in Open WebUI. The application names the model; a fingerprint ensures that a request never goes to another model with the same name, because its vectors would not fit the existing index. Large batches are split and distributed by free slots and speed of the providers; if a provider fails, the others take over. At most `trusted`. Tested with Open WebUI: same hits as with a direct connection, 5 to 9 % slower than directly for a batch. ([retrieval](spec/retrieval.md), [usage](docs/usage.md#embeddings))
- **Reranking through the swarm:** `POST /v1/rerank` in the format of llama.cpp, vLLM and the external reranker of Open WebUI, also through remote access. A reranking model on one node sorts the search hits of document search for all nodes of your network. As for embeddings, the application names the model and a fingerprint ensures that a request never goes to another model with the same name. Up to 64 documents go undivided to one provider; if a provider fails, another one takes over at once. At most `trusted`. Tested with Qwen3-Reranker in llama.cpp and Open WebUI: same hits as with a direct connection, 5 ms more. ([retrieval](spec/retrieval.md) § 8, [usage](docs/usage.md#reranking))
- **Text recognition (OCR) through the swarm:** `POST /v1/ocr` for images and PDFs in the format of the Mistral OCR API, which Open WebUI uses as a content extraction engine, also through remote access. OCR models such as GLM-OCR carry the skill `vision.ocr` and get no chat tasks. The node renders PDFs page by page with `pdftoppm` and distributes the pages to all OCR providers of your network; if one fails, another takes over. In chat, images are read by an OCR model first if no model that may take the request understands images (`tasks.image_ocr`: `fallback`, `always`, `never`), so that text models can answer questions about an invoice or a scan. At most `trusted`, also for public requests. Tested with GLM-OCR in Ollama and Open WebUI: 20 scanned pages with the same text as directly, 23 ms more per page. ([OCR](spec/ocr.md), [usage](docs/usage.md#text-recognition-ocr))
- **Latency control:** with `cooperation.selection: bandit` and `cooperation.targets.<category>.latency_p90_s`, the node keeps the p90 response time of the category near the target. It first lets the verifier answer without thinking, then synthesis and planner, and only then limits the effort down to `single`; the quality target always comes first, and a request's deadline excludes patterns that are measured to be too slow. New protocol field `limits.thinking`. Tested with Qwen3.8 Flash, `llama3.1:8b` and `gemma3:4b`: p90 for general requests from 43.5 to 21.1 s (target 20 s), for code from 97 to 42 s (target 60 s); the verifier without thinking found all known flaws in a small check. ([cooperation](spec/cooperation.md) § 4.3, [usage](docs/usage.md#feedback-and-competence-profile))
- **Planner with competence profile:** with `cooperation.selection: bandit`, `decompose` hands over only parts that another model is proven to do better or that the planning model cannot do itself. The coordinator checks the plan against the competence profile: it drops decompositions that gain nothing and combines the remaining parts into one subtask. The planner itself learns nothing from the profile, so neither does a foreign one. `graph[]` in the answer names the assessment in `fit`. ([cooperation](spec/cooperation.md) § 6.3)

### Changed

- **Plans of small models:** subtask names with unusual characters or more than 16 characters no longer make a plan invalid; they are replaced.
- **Measured before claimed:** with `cooperation.selection: bandit`, a model measured as reliably better comes before one that merely claims the skill in its configuration, in every pattern except the cascade. To obtain the data, general models also get canary tasks in calculation and Python code if another model claims these skills.
- **Limit for the planner:** it gets at most half of the remaining time of a task and at most 16,384 output tokens. Small models sometimes wrote endlessly, and there was no time left for the answer.

### Fixed

- **Code without a recognised language:** the router names such requests `code`; bandit, quality loop and latency loop counted them as `general`. They now count as code.

### Upgrade notes

- **Embeddings, reranking and OCR** only use providers on 0.21.0; nodes with older versions do not announce such models. Update the nodes that run these models.
- **PDFs for OCR** need `pdftoppm` and `pdfinfo` (package `poppler-utils`) on the node with the gateway; without them, only images work and PDFs give 501. The container images do not contain them.
- **`latency_p90_s` now takes effect:** the key was reserved until now. If it is set in `cooperation.targets` and `cooperation.selection` is `bandit`, the node now lets roles answer without thinking and limits the effort when the category is too slow. Remove the key to keep the previous behaviour.
- **Providers on older versions** ignore `limits.thinking` and keep thinking; the latency loop measures them as slower.

## [0.20.0] – 2026-12-13

The swarm now recognises code and maths in English requests as well and sends them to the models that are good at them; before, the rules knew almost only German keywords. Optionally, a small model of your own classifies the requests the rules do not recognise. The protocol stays at version 0.1; nodes with 0.20.0 and 0.13.x to 0.19.x work together, and existing configurations keep working without changes.

### Added

- **Router model (opt-in):** with `cooperation.router_agent`, a small model of your own or of a trusted peer classifies requests the keyword rules do not recognise as code or maths. The router never asks foreign nodes. If the model does not answer within 2 s, the rules apply. The answer names in `routed_by` who determined the kind of task. With `llama3.1:8b`, 189 of 190 new examples were classified correctly, with the rules alone 181; a call takes about 0.16 s. ([cooperation](spec/cooperation.md) § 3.4)
- **Documentation of the public start node:** what `seed.ai-swarms.net` does, what it sees (no prompts or answers), what happens if it is down and how to run one of your own; linked from the README. ([network types](docs/networks.md#the-public-start-node))

### Fixed

- **Search for image models in the open network:** for a public image generation, the node searched for general models instead of image models. Search and selection now use the same kind of task.
- **Recognising code and maths in English requests:** the router knew almost only German keywords, so “write a program” or “what is the derivative” were treated as general questions and did not go to the code or maths model. Dates such as `2026-12-13`, times and phone numbers, by contrast, counted as a calculation. The rules now cover both languages; of 45 English examples not used for adjusting them, they assign 38 correctly instead of 20.
- **`install.sh` restarts services from the template too:** it only recognised systemd user services whose `ExecStart` names the program with the full path, as `swarmainet setup` writes it. Services set up from the template in `deploy/linux`, which writes `%h/.local/bin/swarmainet`, kept running with the old version and the script reported “no running services”.

### Upgrade notes

- **English code and maths requests** may now be answered by a different model than before: the code or maths model instead of a general one. Nothing needs to be configured.
- **Before switching on the router model:** the model server has to keep the router model loaded next to the answering model. If Ollama keeps only one model loaded, the two evict each other, the router answers too late and the rules apply. `OLLAMA_MAX_LOADED_MODELS=2` or a separate model server helps, at the cost of more memory.

## [0.19.1] – 2026-12-08

A new node in the open network without an own model now gets answers right away, also from Open WebUI: `swarmainet setup` asks where own requests may go instead of keeping every request on own and trusted devices. The protocol stays at version 0.1; nodes with 0.19.1 and 0.13.x to 0.19.0 work together.

### Fixed

- **First request in the open network:** a new node in the open network without an own model kept the default privacy class `trusted` and answered every request with error 400, also in Open WebUI, where no header can be set. `swarmainet setup` now asks for the open network where own requests may go: without an own model `public` by default, with one `reduced`; saying no keeps `trusted`. The error explains the setting `tasks.privacy_class` and is in English for an English request. Tested with a fresh node in the open network: answer from a public provider in 2.5 s. ([installation](docs/installation.md#quick-start))

### Upgrade notes

- **Existing nodes in the open network** keep their privacy class. If a node without an own model answers every request with error 400, set `tasks.privacy_class: public` in its configuration and restart it – but only if what you ask may be seen by strangers.

## [0.19.0] – 2026-12-08

The swarm now answers in the language of the question: an English request gets English findings from the verifier, an English answer and English headings in the thinking phase, a German one stays German. Before, parts of answers to English questions came back in German, because the instructions to the models are German. The README now shows what the swarm is about at first glance: an overview of nodes across sites and groups and an animated terminal demo of a real run over two nodes. The protocol stays at version 0.1; nodes with 0.19.0 and 0.13.x to 0.18.x work together, and existing configurations keep working without changes.

### Changed

- **README:** a new first screen with an overview graphic (one node per site or member, other computers as model servers, connected over the internet without a central server), the installation in one command and an animated demo of a real request: draft on one node, review on another with the flaws it found, revision.

### Fixed

- **Answers in the language of the request:** the instructions to verifier, synthesiser, planner, minimisation and image reading are in German and did not say which language to answer in. On an English question, verifier findings and parts of the final answer often came back in German. The node now detects the language of the last user message (English or German, otherwise “the language of the task”) and names it in every instruction; image prompts for image generation stay in English. Tested with an English and a German request: answer and findings in the language of the question.
- **Headings in the thinking phase in the language of the request:** for an English request the steps are now called “Draft”, “Review”, “Revision”, “Synthesis” and so on, and notes such as “Verdict: flaws”, “Subtask a: done” and the separator after a discarded version are in English too; otherwise everything stays German. Limitations in the field `swarmainet.limitations` and the logs stay German.
- **English instructions for verifier and synthesis:** for an English request, they now get their instructions in English. A small model still wrote “Offene Risiken” at the end of an English answer, because it followed the German wording despite the language note.

## [0.18.0] – 2026-12-08

In the mutual credit, checked work now counts more than many tokens: a node raises the account of a foreign provider whose result passed an objective check, came from a rare skill or whose verifier verdict was confirmed, and lowers it for a failed check. The bonuses are local, so nobody can claim them. Relay receipts are specified but postponed until relays of others run in the open network. The protocol stays at version 0.1; nodes with 0.18.0 and 0.13.x to 0.17.x work together, and existing configurations keep working without changes.

### Added

- **Mutual credit, stage 3: bonuses** ([credit](spec/credit.md) § 6.1): checked work counts more. A result of a foreign provider that passed an objective check (canary, code checks, feedback with `objective`) or got `ok` from a reliable verifier, work in a rare skill (at most two known providers, already rated, no negative signal) and a verifier verdict confirmed later raise the units of its receipt by half; a failed check halves them; together × 0.5 to × 2. Bonuses are local, booked at the time of the receipt so that they fade with it, and kept in a journal (`credit-bonus.jsonl`) next to the receipts. `GET /api/credit` counts them under `bonuses`. Relay receipts are specified but postponed until relays of others run in the open network. ([usage](docs/usage.md))

## [0.17.0] – 2026-12-08

Remote access can now be encrypted: a hub that devices, containers and agents use from the local network optionally speaks HTTPS, with a certificate authority of its own that `swarmainet setup` creates and that can certify nothing but private addresses and the hub's name, or with a certificate of your own. Tested on hardware with Open WebUI in Docker. TLS is off by default; existing hubs keep working unchanged. The protocol stays at version 0.1; nodes with 0.17.0 and 0.13.x to 0.16.x work together.

### Added

- **Optional TLS for remote access** ([remote access](spec/remote-access.md) § 8): `remote.tls: auto` creates a certificate authority of its own on the hub (`remote-ca.pem`) and serves only HTTPS (TLS 1.2 or newer) with a certificate for all addresses of the hub, reissued when an address is added. Name constraints keep the certificate authority from certifying anything but private addresses and the hub's name, never names on the internet. `remote.tls: files` uses a certificate of your own (`tls_cert`, `tls_key`) and picks up renewed files within a minute. `swarmainet setup` asks for it, also for a hub whose remote access is already on, and shows file and fingerprint; the status shows the mode. Off by default. Tested on hardware with Open WebUI in Docker on the hub (trusting the certificate authority through `SSL_CERT_FILE`, see usage). ([usage](docs/usage.md#remote-access-from-the-local-network))

### Upgrade notes

- **Switching a running hub to TLS:** `swarmainet setup` offers it for a hub whose remote access is already on; port, clients and keys stay. Every client then has to use `https://` and trust `remote-ca.pem` of the hub once; for Open WebUI in Docker see [usage](docs/usage.md#remote-access-from-the-local-network). With TLS, the hub accepts no plain HTTP any more.

## [0.16.0] – 2026-12-08

The swarm can now be used from the whole local network: a node becomes a hub that devices, containers and agents reach with a key of their own, without running a node each. Only the OpenAI API is reachable from the network; the management stays on localhost. Private, group and public networks stay separate, one hub per network type. Tested on hardware with Open WebUI in Docker and a second computer. The protocol stays at version 0.1; nodes with 0.16.0 and 0.13.x to 0.15.x work together.

### Added

- **Remote access to the OpenAI API** ([remote access](spec/remote-access.md)): devices, containers and agents in the local network use the OpenAI API of a hub with a key per client instead of running a node each. `remote.enabled` and `remote.listen` (only private addresses, `private:PORT` for all of them, e.g. LAN and Docker bridge); `swarmainet client add|list|revoke` creates keys (shown once, only the hash stored) and revokes them without a restart. Only `/v1` is reachable, the management stays on `node.gateway`; privacy class and parallel requests per client, jobs bound to their client, blocking after 10 failed attempts. A hub belongs to exactly one swarm network: private, group and public run as separate instances. `swarmainet setup` asks for it, also for an existing configuration, and creates the first client; addresses that appear later (e.g. the Docker bridge) are picked up within 30 s. Without TLS for now. Tested on hardware: Open WebUI in Docker on the hub and a second computer in the LAN, each with its own key; a revoked key was refused after 0.8 s. ([usage](docs/usage.md#remote-access-from-the-local-network), [configuration](docs/configuration.md))

### Upgrade notes

- **Remote access is off by default;** existing configurations keep working unchanged. `swarmainet setup` offers it also for an existing configuration and then changes only the section `remote:`.
- **A hub belongs to exactly one swarm network:** with `remote.enabled`, `node.networks` must be empty, otherwise the node does not start. A node in several networks keeps working without remote access.
- **Firewall:** on Linux, the port of the remote address may need to be opened (e.g. with `ufw`, see [usage](docs/usage.md#remote-access-from-the-local-network)); on Windows, the rule created by `setup` covers it.

## [0.15.1] – 2026-12-07

Updating a node on Windows now works reliably: after an update, the node starts again instead of staying off until the next boot, and errors that end a node without a console land in its log file. The protocol stays at version 0.1; nodes with 0.15.1 and 0.13.x to 0.15.0 work together.

### Fixed

- **Windows: restart after an update:** `install.ps1` stopped the running task and started it again at once. The old node, ending in an orderly way, still held its ports for a few seconds after the task counted as ended, so the new one could not start, and the node stayed off until the next boot. The installer and `swarmainet setup` now wait until the old process has exited (after 30 s they end it), start the task and check a few seconds later that it is still running. Tested on a Windows VM.
- **Errors in the log file:** with `-log`, a command that ends with an error now also writes the error to the log; a scheduled task has no console where it would appear.
- **Windows: reading the log:** the command that `setup` shows reads the log as UTF-8 (`Get-Content -Encoding UTF8`); Windows PowerShell 5.1 otherwise showed umlauts wrongly.

## [0.15.0] – 2026-12-07

AI-Swarms.net can now be set up on Windows in one step, too: a PowerShell command installs the latest release, and `swarmainet setup` makes the node start with the computer as a scheduled task, without logging in and without a window. Tested on a Windows VM, including a task to a foreign provider in the open network. The protocol stays at version 0.1; nodes with 0.15.0 and 0.13.x or 0.14.x work together, and existing configurations keep working without changes.

### Added

- **Setup on Windows** (one-click client): [`install.ps1`](install.ps1) installs the latest release from PowerShell without administrator rights, checks it against `SHA256SUMS`, adds the program to the user's `PATH` and starts `swarmainet setup`. There, `setup` creates a scheduled task instead of a systemd service: it starts the node at boot as the user, without a stored password and without a window, with a firewall rule for private and domain networks, after one confirmation of User Account Control; started without the installer, it adds the program folder to the `PATH` itself. The console shows umlauts correctly (UTF-8). Tested on a Windows VM: start at boot without logging in, updating a running node, paths with spaces, a public task to a foreign provider in the open network. ([installation](docs/installation.md#windows))
- **Log to a file:** `swarmainet run -log FILE` appends the log to a file instead of the console, for services without one; from 10 MiB, a start moves the old file to `FILE.1`.

### Fixed

- **Umlauts in Windows PowerShell 5.1:** the gateway's JSON responses now name their character set (`application/json; charset=utf-8`). Without it, `Invoke-RestMethod` in Windows PowerShell 5.1 read the UTF-8 answer as ISO-8859-1 and showed „gewÃ¤hlt“ instead of „gewählt“. Streaming (`text/event-stream`) is UTF-8 by definition and unchanged.

### Upgrade notes

- **`install.ps1` is new with this release;** on Windows it installs from 0.15.0 on. A node set up by hand before keeps running as it was; `swarmainet setup` adds the scheduled task to an existing configuration without changing it.
- **Clients that compare the content type exactly** now receive `application/json; charset=utf-8` instead of `application/json` for JSON responses of the gateway.

## [0.14.1] – 2026-12-07

The RAM reserve no longer keeps nodes from computing for others when their model runs on another computer, and `swarmainet setup` sizes it by the computer's memory instead of requiring 16 GiB free everywhere. In addition, the mutual credit has passed its hardware test: with the simulation, the gate of credit stages 1 and 2 is met. The protocol stays at version 0.1; nodes with 0.14.1, 0.14.0 and 0.13.x work together.

### Added

- **Hardware test of the credit:** three nodes in the open test network, set up with `swarmainet setup`: a peer that has only requested got the provider's unchoking share (about 101 s of slot time in 15 minutes, below the bound of 149 s) and was refused twice with `kredit ausgeschöpft`; a peer that had provided before was served freely (39 of 42 requests, no credit refusal). With the simulation, the gate of credit stages 1 and 2 is met. ([report](bench/report-credit-hw.md))

### Changed

- **RAM reserve only where models load:** `resources.hardware.ram_reserve_gib` protects against a foreign task loading a model on this computer. It no longer applies to backends on other computers (recognised by the URL: not localhost and not an address of this computer; a name that cannot be resolved counts as local), just as for `preloaded`. Before, 16 GiB free were required even if the model ran on a separate AI server, and nodes with less free memory accepted no foreign tasks at all.
- **`swarmainet setup` sizes the RAM reserve:** a quarter of the RAM, 2 to 16 GiB, instead of 16 GiB on every computer; a server on the vLLM port is marked `preloaded`. ([configuration](docs/configuration.md))

## [0.14.0] – 2026-12-07

A node can now be set up in one step: on Linux and macOS, one command installs the latest release and asks a few questions – network, models, offering – and on Linux the node then runs as a service that starts with the computer. It is the first part of the one-click client of phase 4. The protocol stays at version 0.1, so nodes with 0.14.0 and 0.13.x work together; existing configurations keep working without changes.

### Added

- **Setup in one step** (first part of the one-click client): `swarmainet setup` sets up a node in a short dialogue – network (open, own private network or invitation link), models (finds Ollama, llama.cpp, LM Studio and vLLM on their usual ports; with Ollama also context length, tools and images), offering (in the open network also for strangers, on weekday nights and weekends or always), program in `~/.local/bin`, systemd user service on Linux – and shows peer ID and connections once the node runs. Taken ports are avoided, so `-config` sets up a further instance next to an existing node. The new [`install.sh`](install.sh) installs the latest release on Linux and macOS without root and Go, checks it against `SHA256SUMS` and starts `setup`; run again, it updates the program and restarts the running services. ([installation](docs/installation.md#quick-start))

### Fixed

- **Joining a private network after `init -open`:** the configuration kept the QUIC addresses of the open network, which private networks do not support; `join` now keeps only the TCP addresses.

### Upgrade notes

- **Installer for existing nodes:** `install.sh` puts the program into `~/.local/bin` and restarts only systemd user services whose `ExecStart` starts exactly that program; nodes started otherwise (terminal, Docker, other path) keep running with the old version until you restart them. With `~/.swarmainet/config.yaml` present, it does not start `setup`.
- **`install.sh` comes from the `main` branch and installs the latest release;** a particular version with `SWARMAINET_VERSION=v0.14.0`.

## [0.13.0] – 2026-12-07

Phase 3 is complete, and phase 4 begins. In the open network, a provider now serves strangers only in proportion to what they give back (mutual credit): peers that have contributed nothing share a tenth of its slot time, however many identities they create; a simulation with free riders and a Sybil attacker confirms this. Requests can bring hidden test cases for code, which the coordinator checks in a sandbox and records in the competence profile, and code canaries test coding agents the same way. The protocol stays at version 0.1, so nodes with 0.13.0 and 0.12.x work together (see upgrade notes). Existing configurations keep working without changes; the credit limit is on by default.

### Added

- **Mutual credit, stages 1 and 2** ([credit](spec/credit.md)): every node computes an account per peer from its signed receipts – units from tokens (1000 generated tokens, read tokens count a quarter), old work fades with a half-life of 90 days – and shows the accounts at `GET /api/credit` and in the web UI. A foreign peer is served freely only once it has given something back and stays within its credit limit (20 units above twice its contribution). Peers that have given nothing yet and peers beyond their limit share a time budget (unchoking: 10 % of the slot time, at the same time at most 10 % of the slots, one subtask per peer), so new identities gain nothing. The refusal `kredit ausgeschöpft` names no balance, and coordinators treat it like a busy provider. Trusted peers, private networks and members of a membership network are exempt. The coordinator caps the token counts of a receipt at `max_tokens` and the size of the subtask. New settings `credit.enforce` (default on), `half_life_d`, `newcomer_units`, `growth`, `max_units`, `unchoke_share`, `members`. ([configuration](docs/configuration.md))
- **Simulation of the credit:** with the real accounts and admission, 24 hours, 5 seeds: free riders and a Sybil attacker with a new identity per request get 10 % of the capacity instead of 63 to 77 % without credit, and honest nodes get 99.99 to 100 % of their requests answered. The simulation also caught two flaws in a first version of the admission. ([report](bench/report-credit-sim.md))
- **Code checks in tasks** ([cooperation](spec/cooperation.md) § 2.5): a request can bring input/output pairs in the body (`swarmainet.checks`). The coordinator keeps them to itself, checks the code of every draft and of the final answer in the sandbox, reports the result in `steps[].check` and `check`, and records it as an objective signal in the profile, for creators and for the verifiers that reviewed them. Only for requests that this node coordinates; without a sandbox the answer says `unavailable`. On hardware, Inkling-2-Mini passed all 43 checked steps, gemma3:4b and llama3.1:8b 15 of 18 and 11 of 16; casting moved to Inkling within the run, and the small verifiers raised 7 false alarms and missed the one wrong draft. ([usage](docs/usage.md#checking-code), [report](bench/report-checks.md))
- **Sandbox for untrusted code** ([sandbox](spec/sandbox.md)): a package `internal/sandbox` runs Python code in `bwrap` on Linux with limits for wall time, CPU time, memory, output and file size, and reports which limit was hit. Files enter a size-limited tmpfs instead of a directory of the computer. Tests check every limit and escape attempts (network, files and environment of the computer, writing to `/usr`). The verdict is formed outside the sandbox from input/output pairs, so an answer that ends the process with exit code 0 or changes the harness does not pass; `swarmainet bench` accepts such pairs as `cases`. The sandbox only serves internal measurements (code checks, code canaries, `swarmainet bench`); a WebAssembly sandbox for macOS and Windows is postponed.
- **Code canaries:** where the sandbox runs, canaries also test agents with `code.python`: creators write a function that applies two to four string operations and are checked with input/output pairs; verifiers judge a draft that is wrong in half of the cases. On hardware, Inkling-2-Mini and qwen3.8 solved 10 of 10, llama3.1:8b and gemma3:4b 5 of 10; verifiers flagged all wrong drafts. ([cooperation](spec/cooperation.md) § 2.3, [report](bench/report-code-canary.md))
- **Time limit for canaries configurable:** `cooperation.canary_timeout_s` (default 180 s, as before). ([configuration](docs/configuration.md))
- **QR code as an image:** `swarmainet invite -qr-png FILE` and `swarmainet member invite -qr-png FILE` additionally write the invitation link as a QR code to a new PNG image, e.g. to show it on another screen or to print it. The file is readable only by its owner, and an existing file is not overwritten. ([networks](docs/networks.md))
- **Glossary:** terms from network, tasks, roles and patterns, cooperation, checks and credit, each with a link to the defining document. ([glossary](docs/glossary.md))
- **Draft of the canary pool (phase 4):** canaries from generators that create a new task with a computed solution for every use, so that precomputed answers do not help; every node chooses itself whose signed collections of generators it uses. No own task sets for measuring quality: in a probe run, the strongest model of the test setup solved all generated tasks up to the hardest level, so measurements use existing, recognised benchmarks and checks of real requests. ([canary pool](spec/benchmark-pool.md))

### Changed

- **Gate of phase 3 met:** decided on 6 Dec 2026 in the form “strong coordinator plus specialists” of hypothesis 2 (27 of 30 mixed tasks against 0 of 30 for both generalists). A team of small models only and hypothesis 1 remain open. ([status](docs/status.md), [measurement plan](spec/measurement-plan.md))

### Fixed

- **`swarmainet bench`, code in multi-part tasks:** a second code block with an example call in the interpreter (lines starting with `>>>`) made a correct solution fail, because all blocks were run together. Such blocks are now left out; doctests inside a function stay.
- **`swarmainet bench`, numbers:** answers were compared as floating-point numbers, so from about 16 digits on two different results could count as equal. Numbers are now compared exactly, also in the majority vote over several attempts.

### Upgrade notes

- **The credit limit is on by default.** It only affects nodes that accept public tasks (`accept_public_tasks`) and only foreign peers: peers that have not provided anything to your node yet share 10 % of its slot time. Own devices, `trusted_peers`, private networks and membership networks are not affected. `credit.enforce: false` keeps the old behaviour and only shows the accounts; `credit.unchoke_share` changes the share.
- **Mixed versions:** a coordinator with 0.12.x treats the refusal `kredit ausgeschöpft` as final for that provider and tries the next one instead of waiting. A provider with 0.12.x does not countersign a receipt whose token counts a 0.13.0 coordinator capped; that only happens if the reported counts exceed `max_tokens` or the size of the subtask.
- **Code checks and code canaries need Linux with `bwrap`;** on other systems the node answers as usual, only without them.

## [0.12.1] – 2026-12-03

The privacy class `reduced` was tested across sites for the first time, with a foreign node on a VPS that recorded everything it received. The test found two gaps through which personal data reached foreign nodes, and both are closed: email addresses, IBANs and phone numbers are now always replaced whole, and the parts of a recognised name are replaced too. Names are still only protected as far as the recognition model finds them. The protocol stays at version 0.1, so nodes with 0.12.1 and 0.12.0 work together. Existing configurations keep working without changes.

### Added

- **`reduced` tested across sites:** a coordinator on a VM sent a history with personal details to a foreign node on a VPS at another site, which recorded everything it received. ([status](docs/status.md))

### Fixed

- **`reduced`: email addresses, IBANs and phone numbers are replaced whole:** if the recognition model marked part of such a value as a name or place (for example the domain of an email address), only that part was replaced and the rest went to foreign nodes (`k.wendel@[LOCATION_1]`). The fixed rules now apply before the recognised names.
- **`reduced`: parts of a person's name are replaced too:** if the model recognised “Katharina Wendel”, “Frau Wendel” still went to foreign nodes. For a name of several parts, every part with at least three letters is now replaced separately; titles and forms of address such as Dr. or Frau stay. ([privacy classes](spec/privacy-classes.md), rule 9)

### Upgrade notes

- The fixes take effect on the node that coordinates a request with `reduced`; providers do not need to update. Because name parts count separately, the thinking phase now reports more replaced terms than before.

## [0.12.0] – 2026-12-03

Besides GPU utilisation, RAM reserve and temperature, a node can now also cap the additional VRAM and GPU power that foreign tasks may use. Both limits are off by default. An error message after a missed deadline now also names why no candidate was available. The protocol stays at version 0.1 without new fields, so nodes with 0.12.0 and 0.11.0 work together. Existing configurations keep working without changes.

### Added

- **Limits for additional VRAM and GPU power:** `resources.hardware.vram_budget_gib` and `extra_power_max_w` are now enforced. They count what foreign tasks use beyond the value measured without them (GPU power averaged over `gpu_window_s`, summed over all GPUs). Above a limit, running foreign tasks are aborted, and for an hour the node refuses foreign tasks that would exceed it again, based on what one needed. Without a measurement (no `nvidia-smi`, VRAM on unified memory) a limit does not apply; the log says so once, and `swarmainet status` lists it under `unmeasurable` and shows the current additional load. ([configuration](docs/configuration.md))

### Changed

- The defaults of `vram_budget_gib` and `extra_power_max_w` are now 0 (off) instead of 24 GiB and 180 W, which were never enforced; existing nodes keep their behaviour unless they set the limits themselves.
- `swarmainet status` (resources): GPU power is now the sum over all GPUs.

### Fixed

- When the deadline ran out while a task was waiting for a busy or unreachable agent, the error only said `context deadline exceeded`; it now also names the last reason (busy, unavailable).

### Upgrade notes

- A configuration that sets `vram_budget_gib` or `extra_power_max_w` explicitly now gets them enforced; set them to 0 to keep the previous behaviour.

## [0.11.0] – 2026-12-02

The competence profile now checks itself: with `cooperation.selection: bandit`, the node now and then sends tasks with a known solution to the agents that worked for it, and the result counts as an objective signal. In simulation, a creator that overstated its strength was pushed aside after a few dozen tasks, and a verifier that always objects never gained influence; on hardware, canaries matched real tasks (Qwen3.8 Flash 14/14 and 37/37, small models mostly wrong). The privacy class `reduced` now covers the whole subtask including tools and schema, name recognition is checked strictly, and a damaged state file no longer lifts an emergency stop. Availability was also confirmed across sites. The protocol stays at version 0.1 without new fields, so nodes with 0.11.0 and 0.10.0 work together. Existing configurations keep working without changes.

### Added

- **Canary tasks and manipulation tests (cooperation stage 6):** with `cooperation.selection: bandit`, the node now and then sends tasks with a known solution to agents that worked on its tasks – calculations for creators, drafts that are right or wrong for verifiers – at most `cooperation.canary_rate` (default 5 %) per agent and role, 20 % for newcomers, only to own and trusted agents. The result is an objective signal for the competence profile. In simulations, a creator that claims to be strong but is mostly wrong was detected after 6 to 85 tasks; a verifier that only gives false alarms never gained weight. ([cooperation](spec/cooperation.md) § 2.3, § 10)
- **Availability across sites:** script `bench/scripts/failover_sites.py` runs the availability measurement with providers on several machines and a common outage schedule. With a notebook on a mobile network (reached via relay), a model server and a VM, two and three providers answered all requests, the notebook alone 98 %. ([report](bench/report-failover.md#across-sites))
- **Canaries on hardware:** script `bench/scripts/canary_hw.py` runs a private test network with bandit casting and real models and compares canaries with real word problems; the node logs one line per canary. With Qwen3.8 Flash and four small Ollama models, canaries and real tasks agreed (Flash 14/14 and 37/37) ([report](bench/report-canary.md)).

### Changed

- A verifier's verdicts now count once its **balanced hit rate** (mean of “error found” on wrong and “confirmed” on correct results) reaches 60 % over at least 5 checked verdicts; previously the plain hit rate, which a verifier that always reports `issues` could reach by chance. ([cooperation](spec/cooperation.md) § 2.2)

### Fixed

- **`reduced` covers the whole subtask:** for foreign agents, tool definitions (descriptions, `enum`, defaults …) and the response schema are now pseudonymised too, not only messages; only their frame (keys, types, tool names, `required`, formats) stays. Tool arguments and JSON tool results are processed as JSON, so escaped characters such as `M\u00fcller` are found and replaced, and arguments come back as valid JSON even if an original contains quotes. Invalid JSON in arguments, tools or schema keeps the subtask away from strangers. Name recognition also sees the texts of tool definitions and arguments.
- **Name recognition is checked strictly:** an answer without the `entities` list, or with an entry missing `text` or `kind` or with an unknown kind, counts as failed recognition (strangers get nothing); previously it counted as “no names found”. Long texts are split at line or word boundaries, never inside a UTF-8 character, with an overlap so that a name at a boundary stands complete in one section.
- **State file checked at start:** a `control.json` with valid JSON that records neither pause nor emergency stop (or contains unknown fields) was read as a release; since `resume` deletes the file, such content is now treated like an unreadable file and the node starts in emergency stop.

### Upgrade notes

- Canaries only run with `cooperation.selection: bandit` and only go to own and trusted agents; they use the providers' computing time and appear in receipts like normal tasks. `cooperation.canary_rate: 0` turns them off.
- With `reduced`, name recognition is now checked strictly: a weak own model that answers outside the schema means strangers get nothing for that request. Use an own or trusted model that answers in JSON reliably.
- With `reduced` and tools, foreign agents now see tool descriptions and enums with placeholders; tool and parameter names stay unchanged. Subtasks with invalid JSON in tool arguments stay in the trusted circle.
- A `control.json` in the data directory that records neither pause nor emergency stop now makes the node start in emergency stop; `swarmainet resume` lifts it and deletes the file.

## [0.10.0] – 2026-12-02

The swarm now stays available when providers fail, and it is measured: with each provider unavailable a fifth of the time, two providers of the same model answered 99.8 % of the requests and three all of them; a provider that comes back is used again within seconds. For this, the coordinator now also retries when providers are only temporarily gone. Slow models and long tasks with `decompose` get adjustable time limits, and with `cooperation.selection: bandit` the competence profile casts creators and verifiers. The protocol stays at version 0.1; the new field is optional, so nodes with 0.10.0 and 0.9.0 work together. Existing configurations keep working without changes.

### Added

- **Agents cast by competence profile:** with `cooperation.selection: bandit`, the competence profile now also decides who does the work: among equally suited agents that are not busy, creators are chosen by a draw from their Glicko-2 rating and verifiers by a draw from their hit rate (Thompson sampling). Well-rated agents usually come first, new and uncertain ones get chances. Planner and synthesis stay with the strongest model; without the opt-in, fixed rules apply as before. ([cooperation](spec/cooperation.md) § 3.2)
- **Time limits for slow models:** `timeout_s` per backend sets the time limit of a single call (default 600 s as before); `tasks.decompose_deadline_s` gives tasks with `decompose` their own deadline (default 900 s instead of 300 s), because planner, subtasks and synthesis run one after another. `swarmainet bench` accepts `timeout_s` per run. ([configuration](docs/configuration.md))
- **`preloaded` per backend:** for servers that keep their models loaded (e.g. vLLM), the RAM reserve (`ram_reserve_gib`) no longer blocks tasks; it protects against loading a model, which does not happen there. On machines with unified memory, the loaded model otherwise eats into the reserve. ([configuration](docs/configuration.md))
- **Reason of a refusal for trusted peers:** if a provider's resource manager refuses a subtask, a trusted requester now learns why (new optional field `detail` in `TASK_REJECT`, e.g. “ram-reserve unterschritten”); strangers still only see “keine kapazität”. ([protocol](spec/protocol-v0.1.md) § 4)
- **Availability measured:** with each provider unavailable 20 % of the time, the swarm answered 96.6 % of the requests with two providers and 99.2 % with three, against 79 % with one; a restarted provider is used again within seconds. Simulation with nodes in one process (`internal/node/failover_test.go`) and a hardware script (`bench/scripts/failover_hw.py`). ([report](bench/report-failover.md), [measurement plan](spec/measurement-plan.md#availability-failover-between-providers))

### Changed

- **Retry when providers are gone:** if no candidate could be reached or every one failed during the subtask (connection lost, crash, backend error at the provider) or was busy, the coordinator now waits briefly and tries again, for at most 30 seconds or until the deadline – as it already did when all were busy. A single provider that is restarting, or a task whose provider crashed while it ran, no longer fails right away. Such attempts do not count against `max_subtasks`. In the availability measurement, two providers then answered 99.8 % instead of 96.6 % of the requests, three 100 % instead of 99.2 %. ([protocol](spec/protocol-v0.1.md) § 7, [report](bench/report-failover.md#after-the-improvement-retry-when-providers-are-gone))
- A provider now keeps a subtask of a trusted peer running until its deadline, at most 30 minutes; previously every subtask ended after 5 minutes. For other peers it stays at 5 minutes. ([protocol](spec/protocol-v0.1.md) § 5)

### Upgrade notes

- Tasks with `decompose` now have 900 s instead of 300 s by default; set `tasks.decompose_deadline_s` to change this.
- The retry when providers are gone works with providers of any version. Longer subtasks for trusted peers (up to 30 minutes) and the reason of a refusal (`detail`) need 0.10.0 on the provider.
- On a machine with unified memory whose models stay loaded (e.g. vLLM on a DGX Spark), set `preloaded: true` on that backend or lower `ram_reserve_gib`; otherwise the reserve can refuse every task.
- Casting by profile only applies with `cooperation.selection: bandit`; with the default `rules`, agents are chosen as before.

## [0.9.0] – 2026-11-30

The swarm can now generate images and use them in decomposed tasks: a model with the skill `image.generate` on any node of your own network answers `/v1/images/generations`, and `decompose` hands image parts of a task to it. With this, the second hypothesis of phase 3 was measured: a strong coordinator with small specialists and an image model on another machine solved 27 of 30 tasks that neither large generalist solved. AI-Swarms.net is now a community project under AGPL-3.0-or-later with DCO. The protocol stays at version 0.1; the new fields are optional, so nodes with 0.9.0 and 0.8.0 work together. Existing configurations keep working without changes.

### Added

- **Second hypothesis for phase 3:** besides quality at equal budget, the measurement plan now also checks whether a team of small specialists reaches the quality of a large generalist on mixed, multi-part tasks with less hardware, or solves tasks none of its members solves alone; the gate of phase 3 is met if one of the two holds. Draft of a task set with 10 mixed tasks (`bench/tasks-mix-draft.jsonl`); `swarmainet bench` assesses such multi-part tasks per part and reports parts per kind and coverage; plan with the setups (`bench/plan-mix.yaml`). ([measurement plan](spec/measurement-plan.md#hypothesis-2-team-of-small-specialists), [benchmark](spec/benchmark.md#mixed-task-set-hypothesis-2))
- **Image generation:** `POST /v1/images/generations` (OpenAI format, also for Open WebUI) has images generated by a model with the new skill `image.generate`, e.g. Z-Image behind llama-swap, also on another node. Image models never receive chat requests and language models never receive image requests; `reduced` stays in the trusted circle. New optional protocol fields `image_gen` in subtasks and `images` in results. ([usage](docs/usage.md#image-generation), [protocol](spec/protocol-v0.1.md) § 4.2)
- **`decompose` with image generation:** with an image model available, the planner can create a subtask that generates an image; the images are appended to the answer as Markdown images. `swarmainet bench` assesses such parts with a vision model as judge (`judge` in the plan); draft task set with image generation. The planner carries requirements of the task (programming language, function names, rounding) into the subtasks; the synthesis keeps the numbering of the task's parts. ([cooperation](spec/cooperation.md) § 6, [benchmark](spec/benchmark.md#mixed-task-set-hypothesis-2))
- **Coverage with image generation (hypothesis 2):** a team of Qwen3.8 Flash as coordinator, two small specialists and an image model solved 6 of 6 tasks with an image to generate, Qwen 27B and Flash alone none (McNemar p = 0.031); with an 8B coordinator 1 of 6. ([report](bench/report-mix-gen.md)) With the full set of 30 tasks and harder parts: 27 of 30 with Flash as coordinator and no mistake in any assessed part, neither generalist one (+90 percentage points, McNemar p = 1.5 · 10⁻⁸); with the 8B coordinator 2 of 30. ([report](bench/report-mix-gen-full.md))
- **Probe run of hypothesis 2:** with four specialists of 4B to 8B parameters, the team solved 0 to 3 of 10 mixed tasks, Qwen 27B alone 7; for text, code and calculation, a team of small models does not replace a large one. ([report](bench/report-mix-probe.md))
- **`decompose` with images:** a vision model first describes the images as text, then planner, specialists and synthesis work with it, also those without vision. Draft task set with images for measuring coverage, and `swarmainet bench` sends images along. ([cooperation](spec/cooperation.md) § 6, [benchmark](spec/benchmark.md#mixed-task-set-hypothesis-2))
- **Logos:** wordmark and emblem in light and dark variants as SVG and PNG, favicons and the generator scripts, under CC BY 4.0. ([logos](logos/README.md))

### Changed

- **License:** AI-Swarms.net is a community project. The code is now licensed under the GNU AGPL-3.0-**or-later** (previously AGPL-3.0-only); the commercial license is dropped. Instead of the contributor agreement (CLA), contributions confirm the [Developer Certificate of Origin](DCO) with a `Signed-off-by` line. The documentation stays under CC BY 4.0. ([LICENSING.md](LICENSING.md))
- Where a model has to answer in JSON (plan, verdict, shortening, name recognition), the node now also sends the schema as `response_format`; Ollama, vLLM and llama.cpp then enforce valid JSON, which small models often failed to produce. Backends that reject it get the request again without it. ([cooperation](spec/cooperation.md) § 6)
- `decompose`: the synthesis is told to keep code from the subtasks unchanged; if it still drops a code block, the node appends it unchanged.

### Fixed

- Planner and synthesis (`decompose`, `parallel`, revisions) were distributed by load in rotation like specialists, so they often went to the weakest model; they now go to the strongest own model with the matching skill, like verifiers.
- `decompose`: the subtasks could use up the whole budget (`max_subtasks`, default 8), so that no subtask was left for the synthesis and the results came back unconnected; the last subtask is now reserved for the synthesis.
- An Ollama model configured without a tag (e.g. `phi4-mini`) is now found as available; Ollama lists it as `phi4-mini:latest`.

### Upgrade notes

- Image generation needs 0.9.0 on the requesting node and on the node with the image model; enter the image model with `skills: [image.generate]` only ([usage](docs/usage.md#image-generation)). Nodes with 0.8.0 never receive image tasks, because they offer no model with this skill.
- `response_format` is sent automatically; if a backend rejects it, the node repeats the request without it. Nothing to configure.
- Contributions from now on need a `Signed-off-by` line (`git commit -s`) instead of the CLA.

## [0.8.0] – 2026-11-26

Long tasks can now run in the background: a job is submitted, the result fetched later, also from a trusted node that coordinates while your own device is offline, and a substitute coordinator takes over if the coordinator fails. With this, stages 1 to 5 of phase 3 are implemented. The protocol stays at version 0.1; there are two new protocols and an optional field in subtasks, so nodes with 0.8.0 and 0.7.0 work together. Existing configurations keep working without changes.

### Added

- **Asynchronous jobs (cooperation stage 5):** `POST /v1/jobs` accepts a chat request and responds immediately with a job ID; `GET /v1/jobs/{id}` returns status and, when done, the answer, `DELETE` cancels or deletes. With the header `X-SwarmAiNet-Coordinator`, a trusted node with `cooperation.coordinate_for_others: true` coordinates the job, so the requester may go offline in the meantime (new protocol `/swarmainet/job/0.1`). Finished jobs stay retrievable for 24 hours, also after a restart. ([usage](docs/usage.md#asynchronous-jobs), [cooperation](spec/cooperation.md) § 7.4)
- **Substitute coordinator (lease):** with `X-SwarmAiNet-Substitute: <peer-id>` or `auto`, a second trusted node holds checkpoints of a job (the task, with `decompose` also finished subtasks) and takes over when the coordinator stops renewing its lease for 60 seconds; the requester then fetches the result there. Providers refuse subtasks of an older lease epoch, so that a coordinator that returns does not work twice. New protocol `/swarmainet/lease/0.1` and optional field `job` in subtasks. ([cooperation](spec/cooperation.md) § 7.4, [protocol](spec/protocol-v0.1.md) § 4.2)

### Changed

- The project is now called **AI-Swarms.net** everywhere, like its domain and repository (previously "SwarmAiNet"). Only the display name changes: program `swarmainet`, model names `swarmainet/…`, headers `X-SwarmAiNet-…`, the directory `~/.swarmainet` and the protocols stay as they are.

### Upgrade notes

- Jobs are an addition to the API (`/v1/jobs`); chat requests and Open WebUI work as before. The node now keeps `jobs.json` in its data directory.
- Requester, coordinator and substitute all need 0.8.0. A node only coordinates or holds checkpoints for others with `cooperation.coordinate_for_others: true`; it then sees their jobs in plain text.
- Providers with 0.7.0 or older ignore the lease epoch of subtasks; the protection against double execution after a takeover only works with providers on 0.8.0.

## [0.7.0] – 2026-11-24

A planner can now split multi-part tasks into a graph of subtasks that different models work on (pattern `decompose`), and reasoning models get more room: the default token limit rises from 2048 to 8192. The protocol stays at version 0.1 without new fields: nodes with 0.7.0 and 0.6.0 work together. Existing configurations keep working without changes.

### Added

- **Task graph (cooperation stage 4):** new pattern `decompose` (model name `swarmainet/decompose`). A planner, preferably your own model, splits a multi-part task into subtasks with dependencies; independent ones run in parallel, each with its own pattern, and a synthesis merges the results. If a subtask fails, its successors are skipped and the gap is named. If there is nothing to split, or the plan is invalid, the task runs without decomposition. The answer lists the subtasks under `graph`. Only on request for now; the bandit does not choose it. ([cooperation](spec/cooperation.md) § 6, [usage](docs/usage.md#model-names-how-the-swarm-works))

### Changed

- The default for `tasks.max_tokens` is now 8192 instead of 2048: reasoning models with long histories (e.g. Open WebUI with tools) used up 2048 tokens by thinking alone. The provider lowers the limit so that input and answer fit into the model's `context`. ([configuration](docs/configuration.md))
- If a model uses up `max_tokens` without an answer, the provider now reports `token-limit erreicht` (token limit reached) instead of `ausführung fehlgeschlagen` (execution failed), and the gateway adds how to fix it. ([protocol](spec/protocol-v0.1.md) § 4.2, [usage](docs/usage.md#diagnostics))

### Upgrade notes

- Without `tasks.max_tokens` in the configuration, the new default 8192 applies; a value set explicitly (e.g. the former example value 2048) stays and should be raised for reasoning models. Answers may now take longer and use more GPU time.
- The reason `token-limit erreicht` comes from the provider: models on nodes with 0.6.0 or older still report only `ausführung fehlgeschlagen`.
- `decompose` needs no configuration. It costs one subtask each for planner and synthesis plus the subtasks themselves; with the default `tasks.max_subtasks: 8`, the planner may use at most 3 subtasks, with 14 the maximum of 6.

## [0.6.0] – 2026-11-24

Requests may now contain images, and with `reduced`, foreign nodes only receive a shortened task instead of the whole conversation. With the bandit, two controllers adjust the review effort to the targets. The protocol stays at version 0.1 and only gains the optional field `images`: nodes with 0.6.0 and 0.5.0 work together. Existing configurations keep working without changes.

### Added

- **Images in requests:** chat messages may contain images as `image_url` parts with an embedded data URL (PNG, JPEG, WebP, GIF, together at most 2.75 MiB), as Open WebUI sends them. They only go to models with the new setting `vision: true`, also as verifier or synthesiser; the backend receives them in the OpenAI format. With `reduced`, requests with images stay in the trusted circle, because an image cannot be pseudonymised. New optional protocol field `images` in the messages; providers with older versions never announce the modality `image` and therefore never receive images. ([usage](docs/usage.md#coding-agents-and-tools), [privacy classes](spec/privacy-classes.md) rule 10, [protocol](spec/protocol-v0.1.md) § 4.2)
- **Minimisation for `reduced`:** if a request contains a history or system instructions, an own or trusted model first rewrites the last request as a self-contained task with only what is needed; foreign nodes, also as verifier or synthesiser, receive this task, pseudonymised, instead of the conversation. Without it, nothing goes to strangers. With tools, the history stays complete. ([privacy classes](spec/privacy-classes.md) rule 9)
- **Controllers for the effort (cooperation stage 3):** with `cooperation.selection: bandit`, a PI controller per task category keeps the success rate at the target `quality` by setting a minimum effort for the bandit, and a second one keeps the error rate of the cheap stage of the cascade at the new target `cascade_error` (default 0.05) via a confidence threshold `θ`: if the verifier reports `ok` with a confidence below `θ`, the cascade escalates. Both learn from feedback on the final result; their state is shown in `GET /api/profile` under `controls` and survives restarts. Tested with simulations, not yet with real models. ([cooperation](spec/cooperation.md) § 4.2, § 5)
- **Container image with `ffmpeg`:** `docker build --target audio` builds a variant (Alpine, about 230 MB instead of 50 MB) for a gateway that splits long recordings. ([installation](docs/installation.md#continuous-operation))

### Changed

- With `reduced`, placeholders are numbered from 1 within each subtask: a foreign agent no longer sees from `[PERSON_2]` that the request mentions another person.
- If the request restricts the choice to agents (`X-SwarmAiNet-Agents`) that the privacy class excludes, the gateway now responds with 400 and the reason instead of 502.

### Upgrade notes

- Images only go to models marked `vision: true`; add it in `backends[].models` for models that understand images. A model on another node receives images only once that node runs 0.6.0, and the node whose gateway receives the request needs 0.6.0 as well.
- With `reduced`, requests with a history or system instructions now cost one more model call on your own or a trusted model (shortening), but only when a foreign agent takes part.
- The controllers only act with `cooperation.selection: bandit` and start without constraints (`θ` = 0, no minimum effort); they need feedback via `POST /v1/feedback` to learn.
- For a container gateway that splits long recordings, build the image with `--target audio`.

## [0.5.0] – 2026-11-23

Foreign nodes can now help with personal requests too: with the privacy class `reduced`, they only see placeholders instead of names, addresses and account numbers. Pause and emergency stop now survive a restart. The protocol stays at version 0.1: nodes with 0.5.0 and 0.4.0 work together. Existing configurations keep working without changes.

### Added

- **Privacy class `reduced` with pseudonymisation:** foreign nodes now also receive `reduced` requests, but only with placeholders such as `[PERSON_1]` or `[EMAIL_1]` instead of names, organisations, places, email addresses, phone numbers, IBANs, card numbers, IP addresses and credentials in URLs; answers come back with the originals, also when streaming. Names are recognised by an own or trusted model, plus the new list `tasks.pseudonymize_terms`; without recognition, nothing goes to strangers. Own and trusted nodes still see the original; audio stays in the trusted circle. Providers accept `reduced` from strangers with `accept_public_tasks`, as for `public`; providers with older versions keep refusing. ([privacy classes](spec/privacy-classes.md) rule 9, [usage](docs/usage.md#optional-headers))

### Changed

- **Pause and emergency stop survive a restart:** `swarmainet pause` and `stop` are stored in `~/.swarmainet/control.json` and keep applying after a restart, e.g. when systemd restarts the service, until `swarmainet resume`. The start-up log and the first hint in `swarmainet status` say so, with the time since when. An unreadable control file leads to an emergency stop rather than being ignored. If the state cannot be saved, it still applies at once, but the command reports an error because it will not survive a restart. ([usage](docs/usage.md#commands))

### Fixed

- Firewall hints in `swarmainet status` and `swarmainet ping` name the ports the node actually uses (e.g. `4711/tcp and 4711/udp`) instead of always `4711/tcp`.

### Upgrade notes

- Strangers only receive `reduced` requests once they run 0.5.0 and have `accept_public_tasks` enabled; until then, such requests stay with own and trusted nodes, as before. The coordinating node needs 0.5.0 as well, plus an own or trusted model that recognises names; without one, nothing goes to strangers.
- Pseudonymisation costs one additional model call per request, but only when a foreign agent actually takes part. What must not leave the trusted circle under any circumstances belongs to `trusted`: models can miss names, and indirect hints such as roles or unusual details stay in the text.
- After updating, a node that was paused or stopped before the update starts running normally; from then on, `pause` and `stop` persist until `swarmainet resume`.

## [0.4.0] – 2026-11-23

Answers now stream, also from models on other nodes and with tools, and every release comes with ready-to-run programs for Linux, macOS and Windows. The protocol stays at version 0.1 and only gains optional fields: nodes with 0.4.0 and 0.3.0 work together. Existing configurations keep working without changes.

### Added

- **Streaming:** with `stream: true`, the answer arrives piece by piece, also from models on other nodes. Unreviewed text (draft, verdict, the model's thinking) goes into `delta.reasoning_content`, which Open WebUI shows as a collapsed thinking phase; `delta.content` only carries text after which no review follows. If the verifier finds no flaws, the reviewed draft follows as one block. With tools, the text streams live and the tool calls follow complete at the end, after the check against the allowed tools. New optional protocol fields: `stream` in the subtask and `delta`/`reasoning` in `TASK_PROGRESS`; providers with older versions answer as one block. ([usage](docs/usage.md#streaming), [protocol](spec/protocol-v0.1.md) § 4.2)
- **Prebuilt binaries:** every release from 0.4.0 contains archives for Linux, macOS and Windows (amd64 and arm64) with `SHA256SUMS`, built reproducibly by a GitHub workflow on every tag `v*` (`scripts/build-release.sh`). ([installation](docs/installation.md#prebuilt-binaries))
- **`swarmainet version`**; a running node also reports its version in `swarmainet status` and at start-up. Container images take it via the build argument `VERSION`.

### Upgrade notes

- A model on another node streams only once that node runs 0.4.0; until then its answer arrives as one block, as before. The node whose gateway receives the request needs 0.4.0 as well.
- Clients that ignore `delta.reasoning_content` do not see drafts and verdicts; they receive the answer once it starts. Open WebUI shows them as a collapsed thinking phase.
- Container images built yourself report `dev` as their version unless the version is passed in: `SWARMAINET_VERSION=$(git describe --tags --always) docker compose build`.

## [0.3.0] – 2026-11-22

Phase 3 begins: every node keeps a competence profile and can choose the pattern by bandit; recordings can be transcribed through the swarm. The protocol stays at version 0.1 and only gains the optional field `audio`: nodes with 0.3.0 and 0.2.0 work together, but only a node with 0.3.0 can provide transcription. Existing configurations keep working without changes; the new section `cooperation` is optional.

### Added

- **Transcription:** `POST /v1/audio/transcriptions` in the format of the OpenAI API has a recording transcribed by a model with the skill `audio.transcribe`, also on another node (new optional field `audio` in the subtask, at most 2.75 MiB). Audio only goes up to privacy class `trusted`; coordinator and provider both enforce this. If a backend has no `/audio/transcriptions` (e.g. vLLM with Nemotron-Transcribe), the node sends the recording via the chat as `audio_url` with thinking disabled, and removes model control tags from the transcript. Recordings over 2.75 MiB (up to 512 MiB) are split by the gateway with `ffmpeg` into overlapping pieces of 10 minutes, transcribed in parallel and joined at the longest common word sequence in each overlap. ([usage](docs/usage.md#transcription), [protocol](spec/protocol-v0.1.md) § 4.2)
- **Competence profile** (phase 3, stage 1): every node rates the agents it works with per skill (Glicko-2) and keeps a verifier statistic of hits, false alarms and misses. Verdicts of proven verifiers count as signals; feedback via `POST /v1/feedback`, display via `GET /api/profile`, storage in `~/.swarmainet/profile.json`. `swarmainet bench run` sends its assessments as objective feedback. The selection of agents does not use the profile yet. ([usage](docs/usage.md#feedback-and-competence-profile), [cooperation](spec/cooperation.md) § 2)
- `steps[].verdict` in the answer shows each verifier's verdict.
- **Pattern `cascade`** (`swarmainet/cascade`, also allowed for `tasks.pattern`): a cheap model first, review by a different family; only if flaws are found does the best other model by measured rating solve the task anew (`escalated: true`).
- **Bandit over patterns** (phase 3, stage 2, opt-in via `cooperation.selection: bandit`): for requests without a pattern, the node chooses per task category by Thompson sampling the cheapest pattern expected to reach the quality target, learning from feedback on final results. Default remains `rules`. The answer states who chose the pattern (`selected_by`). ([configuration](docs/configuration.md#choosing-the-pattern-cooperation), [cooperation](spec/cooperation.md) § 3, § 5)

### Changed

- **Agents without a matching skill** only serve as a fallback if no agent fits at all; agents with only audio skills never receive text tasks, and text generalists (`general`) never receive audio.

### Fixed

- **Reconnecting after a short disconnect:** two trusted nodes used to redial each other at the same moment. Over TCP with port reuse, this produced a simultaneous open in which the handshake failed on both sides, and both then blocked each other for several seconds (dial backoff); a task in that window failed although both were reachable. Now only the side with the smaller peer ID redials immediately, the other after 2 to 3 seconds if still needed, and a task that hits a dial backoff clears it and dials once more. ([protocol](spec/protocol-v0.1.md) § 4.1)

### Upgrade notes

- For transcription, the node with the model needs 0.3.0, as does the node whose gateway receives the recording. To split recordings over 2.75 MiB, that gateway node also needs `ffmpeg` and `ffprobe` (Debian/Ubuntu: `apt install ffmpeg`).
- On first start, the node creates `~/.swarmainet/profile.json` for the competence profile. The pattern choice only changes with `cooperation.selection: bandit`.
- The fix for reconnecting only takes full effect once both sides of a connection run 0.3.0.

## [0.2.0] – 2026-11-21

The protocol is unchanged (version 0.1): nodes with 0.2.0 and 0.1.0 work together. Existing configurations keep working without changes.

### Changed

- **`swarmainet init` now sets up a private network of your own** with a random ID `p-…` and a fresh key, instead of joining the open network. Nobody becomes visible to strangers without wanting to. The previous behaviour is available with `swarmainet init -open`. ([network types](docs/networks.md#private-network-own-devices))
- **`swarmainet join` replaces the private network created by `init`** as long as the node has never run and has no entry addresses, instead of adding a second network next to it. Networks that are already in use stay untouched.
- **Entry nodes and DNS seeds are dialled again** when the DHT routing table is empty or a node behind NAT has no relay slot, not only when no peer at all is connected. Two nodes behind NAT that only knew each other after the start node failed used to remain an island that new nodes could not find; now they reconnect to the start node within seconds of its return. Failed entry attempts are only logged at INFO level while no peer is connected. ([P2P layer](spec/p2p-layer.md) § 2)
- **`dns_seeds` also applies to the networks under `node.networks`** unless they specify their own; membership networks never ask a seed.
- **Clearer message when the privacy class excludes all agents:** for `trusted`, `reduced` or `local` without suitable agents, the error states the reason and the way out (`X-SwarmAiNet-Privacy: public`), and the gateway responds with **400** instead of 502.
- **Documentation in English and German:** the English version is now the main one; German versions are in `de/` subfolders with the same file names. Documentation files were renamed to English names, e.g. `docs/netze.md` → `docs/networks.md` (German: `docs/de/networks.md`), `spec/p2p-schicht.md` → `spec/p2p-layer.md`. Links to the old paths no longer work.
- **Overall concept** brought up to date as Markdown in both languages ([concept](docs/concept.md)), with new graphics; the original of 14 Oct 2026 is archived as a PDF.

### Added

- **QR code for invitations:** `swarmainet invite -qr` and `swarmainet member invite -qr` additionally show the link as a QR code in the terminal (new dependency `rsc.io/qr`, BSD licence).
- **Hardware test of the open network** across two sites ([P2P layer](spec/p2p-layer.md) § 15): entry solely via the DNS seed, a public task between a home network and a mobile network, hole punching over IPv6/QUIC, failure of the start node, tool rights for strangers.

### Upgrade notes

- If your own private network still uses the ID `swarmainet` (the name of the open network), rename it to an ID of its own, e.g. `p-…`, on all nodes at the same time ([P2P layer](spec/p2p-layer.md) § 1).
- Nodes behind NAT benefit from the reconnection fix only once they run 0.2.0; start nodes and helpers are not affected by it.

## [0.1.0] – 2026-11-17

First public version: local swarm (phase 1) and P2P layer with private networks and membership networks, tested on hardware across two sites.

[0.27.0]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.26.0...v0.27.0
[0.26.0]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.25.0...v0.26.0
[0.25.0]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.24.0...v0.25.0
[0.24.0]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.23.1...v0.24.0
[0.23.1]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.23.0...v0.23.1
[0.23.0]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.22.0...v0.23.0
[0.22.0]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.21.0...v0.22.0
[0.21.0]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.20.0...v0.21.0
[0.20.0]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.19.1...v0.20.0
[0.19.1]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.19.0...v0.19.1
[0.19.0]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.18.0...v0.19.0
[0.18.0]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.17.0...v0.18.0
[0.17.0]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.16.0...v0.17.0
[0.16.0]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.15.1...v0.16.0
[0.15.1]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.15.0...v0.15.1
[0.15.0]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.14.1...v0.15.0
[0.14.1]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.14.0...v0.14.1
[0.14.0]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.13.0...v0.14.0
[0.13.0]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.12.1...v0.13.0
[0.12.1]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.12.0...v0.12.1
[0.12.0]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.11.0...v0.12.0
[0.11.0]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.10.0...v0.11.0
[0.10.0]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.9.0...v0.10.0
[0.9.0]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.8.0...v0.9.0
[0.8.0]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.7.0...v0.8.0
[0.7.0]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.6.0...v0.7.0
[0.6.0]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/rainer-sharp/Ai-Swarms.net/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/rainer-sharp/Ai-Swarms.net/releases/tag/v0.1.0
