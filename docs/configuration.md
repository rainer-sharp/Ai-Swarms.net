# Configuration

**English** · [Deutsch](de/configuration.md)

The configuration lives in `~/.swarmainet/config.yaml` (create it with `swarmainet init`, use another file with `-config PATH`). A complete, commented example with all sections is [`config.example.yaml`](../config.example.yaml):

| Section | Contents |
|---|---|
| `node` | Addresses, gateway, network, trust, reachability (table below) |
| `backends` | Inference servers and their models: `family`, `skills` ([names](#skills-of-a-model-skills)), `context`, `strength` (1–10), `strengths` (different strength per skill or domain, e.g. `{code: 8, code.csharp: 5}`; the most specific entry applies, otherwise `strength`); a model with a subject area gets e.g. `skills: [general, domain.finance]`, `tools`, `vision` (understands images), `offer`; `timeout_s`: time limit of a single call to this backend (default 600), more for slow reasoning models; `preloaded: true` for servers that keep their models loaded permanently (e.g. vLLM), so that the RAM reserve does not block tasks to them; models that only transcribe (`audio.transcribe`), generate images (`image.generate`) compute embeddings (`retrieval.embed`), rerank documents (`retrieval.rerank`) or recognise text (`vision.ocr`) carry only this skill; `ocr_prompt`: instruction sent with the image to an OCR model (DeepSeek-OCR needs `Free OCR.`); speech models (`audio.speech`) carry `voices`, their voices with the default first, and optionally `speech_language: true` for servers that take the field `language` (vLLM-Omni) ([usage](usage.md#speech-output)) |
| `remote` | Remote access to the OpenAI API from the local network (off by default): `enabled`, `listen` (private addresses with port, or `private:PORT` for all private addresses of the computer). Only `/v1`, only with a key per client (`swarmainet client add NAME`); management stays on `node.gateway`. Only with a single swarm network (`node.networks` empty). Optional TLS: `tls` `off` (default), `auto` (own certificate authority `remote-ca.pem` in the data directory) or `files` with `tls_cert` and `tls_key`. ([remote access](../spec/remote-access.md)) |
| `resources` | Resource manager: parallel tasks (`hardware.max_parallel_jobs`, default 1; tasks from your own other devices count as foreign too, see [networks](networks.md#own-devices-count-as-foreign), but displace those of others with `prioritize_own_devices`, default `true`; across several instances on one computer with `yield_lock`, a common file, and `yield: true` in the instance that gives way), GPU limits, temperature, RAM reserve (`ram_reserve_gib`, default 16, `swarmainet setup` sets a quarter of the RAM, 2 to 16; not for `preloaded` backends and servers on other computers), additional VRAM and GPU power of foreign tasks (`vram_budget_gib`, `extra_power_max_w`, default 0 = off; above them, foreign tasks are aborted and similar ones refused for an hour; only measurable with `nvidia-smi`), time windows, GPU minutes per day (`schedule.gpu_minutes_per_day`, 0 = no limit; the time of running tasks counts, parallel tasks each count in full; once the limit is reached, no new foreign tasks are accepted, running ones finish), energy (PV surplus, electricity price via Home Assistant) |
| `tasks` | Default pattern, default privacy class, token limit `max_tokens` (default 8192, applies when a request names none; the provider lowers it to fit the model's `context`), deadlines (`deadline_s`, default 300; `decompose_deadline_s` for the pattern `decompose`, whose planner, subtasks and synthesis run one after another, default 900; `job_deadline_s` for [asynchronous jobs](usage.md#asynchronous-jobs), default 3600), subtasks; `pseudonymize_terms`: own terms (names, projects, customers) that are always replaced for foreign nodes with `reduced` ([usage](usage.md#optional-headers)); `image_ocr`: read images in chat with an OCR model first, `fallback` (default: only if no model that may take the request understands images), `always` (text in addition to the image) or `never` ([usage](usage.md#text-recognition-ocr)); `speech_voices`: voice names that applications send, mapped to voices of your speech models, e.g. `{alloy: vivian}` ([usage](usage.md#speech-output)); `first_token_timeout_s`: how long a step waits for the first token of a provider before the same subtask also goes to the next candidate, as long as there are fewer than 5 measurements for this provider; they survive a restart (default 20, 0 = off; [cooperation](../spec/cooperation.md) § 4.4) |
| `cooperation` | How the pattern is chosen when a request names none (table below) |
| `credit` | Mutual credit: accounts per peer from the receipts and the credit limit for foreign peers (table below) |
| `feedback` | Feedback from everyday use for learned selection ([cooperation](../spec/cooperation.md) § 2.6): `regenerate` (default `true`): if the same conversation arrives again within 10 minutes, as with "Regenerate" in Open WebUI, the previous answer counts as bad; `openwebui`: read the ratings (thumbs) from Open WebUI, with `url`, `api_key_file` (file with the API key of an admin account) and `interval_s` (default 60) ([usage](usage.md#feedback-and-competence-profile)) |

Secrets do not belong in the file: the Home Assistant token comes from an environment variable (`token_env`), network keys are kept in separate files with permissions 0600.

## Inference servers and models (`backends[].…`)

| Key | Default | Meaning |
|---|---|---|
| `name` | – | Own name of the server; with the model it forms the agent ID, e.g. `ollama/llama3.1:8b` |
| `url` | `http://127.0.0.1:11434/v1` | Address of the OpenAI-compatible API, usually ending in `/v1` |
| `api_key` | empty | Key for this server, sent as a bearer token. It stands in the file in plain text, so keep the file readable only for yourself |
| `timeout_s`, `preloaded` | `600`, `false` | see the table above |
| `models[].name` | – | Name of the model exactly as the server lists it |
| `models[].family` | guessed from the name | Model family; creators and verifiers should come from different families |
| `models[].context` | – | Context length in tokens |
| `models[].offer` | `false` | Also offer the model to others; additionally needs `provide` in the network |
| `models[].tools`, `models[].vision` | `false` | The model can call tools, understands images |

`skills` is explained in the next section, the other keys in the table above.

## Skills of a model (`skills`)

`skills` states what a model is suited for. If the entry is missing, `general` applies. The names:

| Skill | For |
|---|---|
| `general` | everything without a special kind; fallback for code, maths and subject areas |
| `code` | programming in any language |
| `code.<language>` | one language. Recognised in requests: `python`, `go`, `cpp`, `c`, `csharp`, `rust`, `java`, `javascript`, `typescript`, `kotlin`, `swift`, `php`, `ruby`, `shell`, `sql` |
| `code.review` | reviewing code. Never recognised automatically; used when a request names it or the planner of `decompose` chooses it |
| `reasoning.math` | maths and calculations |
| `domain.<area>` | a subject area: `domain.finance`, `domain.law`, `domain.medicine`, `domain.engineering`, `domain.science`. Own names are possible, but are not recognised automatically ([subject areas](../spec/domains.md)) |
| `audio.transcribe`, `audio.speech`, `image.generate`, `retrieval.embed`, `retrieval.rerank`, `vision.ocr` | special skills: only for models that do nothing else ([usage](usage.md)) |

How well a model fits a request:

| Entry of the model | Request `code.python` | Request `code` (no language recognised) | Request `domain.law` |
|---|---|---|---|
| `code.python` | exact | related | – |
| `code` | related | exact | – |
| `code.go` | related | related | – |
| `domain.law` | – | – | exact |
| `domain.finance` | – | – | – |
| `general` | fallback | fallback | fallback |

- Models without a fit are only considered if no model fits. Among those that fit, strength and measured results count too.
- For programming in general, `code` is enough: `skills: [general, code]`. Name languages in addition if the model is particularly good at them: `skills: [general, code, code.python]`.
- There are **no wildcards**: write `code`, not `code.*`. At the start, the node warns about unknown names in `skills` and `strengths`, e.g. `domain.laws` (“gemeint ist wohl domain.law”), and points out own subject areas and languages that the router does not recognise. It starts anyway.
- `domain` alone fits no subject area; always name the area.
- `strengths` takes the same names; the most specific entry applies. With `strengths: {code: 7, code.go: 4}`, 7 applies to all programming and 4 to Go.
- These names describe the **model**. Which skill a request gets is decided by its text ([cooperation](../spec/cooperation.md) § 3.4) or by the header `X-SwarmAiNet-Skill` ([usage](usage.md#optional-headers)).

## When foreign tasks may run (`resources.…`)

These limits apply to tasks of other nodes, including your own other devices; your own requests on this node always run. All limits apply at the same time, and the strictest decides.

| Key | Default | Meaning |
|---|---|---|
| `prioritize_own_use` | `true` | As soon as you use the node yourself, running foreign tasks are aborted and new ones refused |
| `prioritize_own_devices`, `yield_lock`, `yield` | `true`, empty, `false` | Priority of your own devices, see the table at the top |
| `accept_public_tasks` | `false` | Accept tasks of the classes `public` and `reduced` from strangers in the open network |
| `hardware.max_parallel_jobs` | `1` | Foreign tasks at the same time |
| `hardware.gpu_util_mean_max` | `60` | No new foreign tasks from this mean GPU load in percent; `0`: no limit |
| `hardware.gpu_window_s` | `120` | Seconds over which the GPU load is averaged |
| `hardware.temperature_stop_c` | `85` | From this GPU temperature in °C, no new foreign tasks, and running ones are aborted; `0`: no limit |
| `hardware.ram_reserve_gib`, `hardware.vram_budget_gib`, `hardware.extra_power_max_w` | `16`, `0`, `0` | Memory and power limits, see the table at the top |
| `schedule.windows` | Mon–Fri 22:00–07:00, Sat and Sun all day | Time windows for foreign tasks, each with `days` (`mon` to `sun`), `from` and `to` (local time, `"24:00"` allowed). If `to` is before `from`, the window ends on the next day. `[]`: always |
| `schedule.gpu_minutes_per_day` | `180` | GPU minutes per day, see the table at the top |

**Energy (`resources.energy.…`):** ties foreign tasks to PV surplus or the electricity price. The readings come from Home Assistant and do not leave the node.

| Key | Default | Meaning |
|---|---|---|
| `mode` | `off` | `off`; `pv_only`: only with PV surplus; `price_only`: only up to the price limit; `pv_preferred`: one of the two is enough |
| `source` | `home_assistant` | Source of the readings; there is no other at present |
| `home_assistant` | – | `url` (default `http://homeassistant.local:8123`), `token_env`: environment variable with the token (default `HA_TOKEN`), and the names of the sensors: `grid_export` (feed-in in W, positive = surplus), `battery_soc` (battery in percent, optional), `price` (EUR/kWh). `pv_only` and `pv_preferred` need `grid_export`, `price_only` needs only `price`; for `pv_preferred`, `price` is optional, without it only the surplus counts |
| `reserve_w` | `150` | This much of the surplus is always left over |
| `start_above_w`, `start_stable_s` | `500`, `300` | Switch on when the surplus after the reserve stays at or above this value for this many seconds |
| `stop_below_w`, `stop_stable_s` | `250`, `120` | Switch off when it stays below this value for this many seconds; must not be above `start_above_w` |
| `battery_soc_min` | `50` | No foreign tasks below this battery level in percent, in every mode except `off` |
| `price_max_eur_kwh` | `0.18` | Price limit in EUR/kWh |
| `stale_readings` | `no_new_jobs` | Without current readings: `no_new_jobs` accepts nothing, `ignore` carries on without the energy limit |
| `reading_max_age_s` | `120` | Readings count as out of date after this many seconds |

If a sensor cannot be read, the log contains one warning with the key, the sensor and the reason (for example an invalid token or an unknown sensor), and one line when it answers again. This also applies to optional sensors: without a reading from `battery_soc`, the minimum battery level does not apply.

## Own requests (`tasks.…`)

The table at the top explains the other keys.

| Key | Default | Meaning |
|---|---|---|
| `pattern` | `draft_verify_synthesize` | Pattern when neither the request names one nor the bandit chooses: `single`, `parallel`, `draft_verify_synthesize`, `parallel_verify`, `cascade` or `decompose` ([usage](usage.md#model-names-how-the-swarm-works)) |
| `privacy_class` | `trusted` | Privacy class when a request names none: `local`, `trusted`, `reduced` or `public` ([privacy classes](../spec/privacy-classes.md)) |
| `max_subtasks` | `8` | At most this many subtasks per request, including verifying and repeated attempts; `0`: no limit. With `decompose`, planner and synthesis cost one each and every part about two, so 8 allows three parts |

## Choosing the pattern (`cooperation.…`)

| Key | Default | Meaning |
|---|---|---|
| `selection` | `bandit` | `bandit`: the node casts creators and verifiers from its competence profile and chooses the pattern per task category once it has enough feedback there (`min_feedback`), before that `tasks.pattern` applies ([cooperation](../spec/cooperation.md) § 3, § 3.5); `rules`: always `tasks.pattern`, no canaries (behaviour up to 0.22); with `decompose`, only parts are handed over that another model is proven to do better or that the planning model cannot do itself (§ 6.3). A request with `swarmainet/<pattern>` always gets that pattern |
| `router_agent` | empty | Agent ID of a small model, e.g. `ollama/llama3.1:8b`, that classifies requests (code, maths, general; with a subject model also the subject area) the keyword rules do not recognise. Only your own models or those of trusted peers; if it does not answer within 2 s, the rules apply. The model should stay loaded: if the server keeps only one model at a time, the router and the answering model keep evicting each other (with Ollama, `OLLAMA_MAX_LOADED_MODELS` of 2 or more) ([cooperation](../spec/cooperation.md) § 3.4) |
| `coordinate_for_others` | `false` | Coordinate [asynchronous jobs](usage.md#asynchronous-jobs) of trusted peers and hold their checkpoints as substitute coordinator; this node then sees their jobs in plain text |
| `min_feedback` | `20` | Weighted feedback on final results per category (objective 1, user ¼) before the bandit chooses the pattern there and explores; feedback comes from `POST /v1/feedback`, code checks and the `feedback` signals ([cooperation](../spec/cooperation.md) § 3.5) |
| `exploration` | `0.05` | Share of random choice among the feasible patterns (0 to 0.5), only in categories with enough feedback |
| `canary_rate` | `0.05` | With `bandit`: share of subtasks per agent followed by a canary task with a known solution, only to own and trusted agents; `0` switches canaries off ([cooperation](../spec/cooperation.md) § 2.3) |
| `canary_newcomer_rate` | `0.2` | The same for agents in the newcomer phase |
| `canary_timeout_s` | `180` | How long a canary may take in seconds; after that it gives no signal. Models that think long may need more |
| `targets` | code 0.9, math 0.95, otherwise 0.85 | Targets per category, e.g. `code: { quality: 0.9, cascade_error: 0.05 }`. With `bandit`, controllers keep the success rate at `quality` (by setting a minimum effort) and the error rate of the cheap stage of the cascade at `cascade_error` (default 0.05, by setting the threshold `θ`) ([cooperation](../spec/cooperation.md) § 4.2); `latency_p90_s` (seconds, e.g. `general: { latency_p90_s: 20 }`) switches on the latency loop for the category: it keeps the p90 response time near this value by letting verifier, synthesiser and planner answer without thinking and, if that is not enough, by limiting the effort; the quality target always comes first ([cooperation](../spec/cooperation.md) § 4.3). `quality` may be left out; then the default applies |

## Mutual credit (`credit.…`)

Accounts per peer from the signed receipts ([credit](../spec/credit.md)), shown at `GET /api/credit` and in the web UI. A foreign peer that has not provided anything to this node yet, or whose balance has fallen to its credit limit, gets work only via unchoking; the subtask is refused with `kredit ausgeschöpft` (“credit exhausted”), which its coordinator treats like a busy provider. Trusted peers, participants of a private network and members of a membership network are never refused.

| Key | Default | Meaning |
|---|---|---|
| `enforce` | `true` | Apply the credit limit; `false`: only show the accounts |
| `half_life_d` | `90` | After this many days, work counts only half; `0`: no fading |
| `newcomer_units` | `20` | Head start of a peer that has provided something: its limit is this much above twice its contribution; one unit is 1000 generated tokens, read tokens count a quarter |
| `growth` | `2` | Additional credit per unit the peer has provided |
| `max_units` | `2000` | Highest credit limit |
| `unchoke_share` | `0.1` | Share of the slot time (`resources.hardware.max_parallel_jobs`) that peers which have not provided anything yet and peers beyond their limit share; at the same time at most this share of the slots (rounded up, at least one), one subtask per peer; `0`: such peers get no work |
| `members` | `false` | Also apply the limit to members of a membership network (large groups) |
| `receipt_retention_d` | `0` | Days that receipts are kept; `0`: eight half-lives (720 days with `half_life_d` 90), without fading no age limit |
| `max_receipts` | `100000` | At most this many receipts; above it the oldest are dropped; `0`: no limit |

## Network keys (`node.…`)

| Key | Default | Meaning |
|---|---|---|
| `data_dir` | `~/.swarmainet` | Directory for keys, receipts and state (files below) |
| `listen` | 4711 TCP/QUIC, IPv4 and IPv6 | Listen addresses; `[]` means outgoing only, reachable via relays |
| `gateway` | `127.0.0.1:7711` | OpenAI API and status page, localhost only |
| `network_id` | `swarmainet` | Network ID; `swarmainet` is the open network |
| `network_key_file` | – | Key file of a private network (PSK) |
| `membership` | – | Makes a network a membership network: `root`, optionally `cert_file` |
| `mdns` | `true` | Find other nodes on the LAN automatically |
| `static_peers` | `[]` | Permanently connected addresses |
| `bootstrap` | `[]` | Entry addresses, dialled while the node has no peers, no DHT partners or, behind NAT, no relay slot (`join` adds them) |
| `trackers` | `[]` | HTTPS address mailboxes |
| `trusted_peers` | `[]` | Peer IDs that may receive confidential tasks and all tools. In the open network they also count as own devices: their tasks displace those of strangers here (`resources.prioritize_own_devices`), also if the entry is a friend's |
| `provide` | `false` | Offer your own models in the network |
| `allowed_tools` | PSK all, otherwise none | Tools that models of this network may see |
| `pex` | `true` | Peer exchange with connected nodes |
| `relay_service` | `auto` | Relay connections of others: `auto` in the open network when publicly reachable, `true` always (helper), `false` never |
| `relay_limits` | – | Relay limits: `reservations`, `circuits_per_peer`, `data_mib`, `duration_s`; per relayed connection 8 MiB and 10 minutes by default. Helpers of a private network that carry recordings or long answers for members on the road need more, e.g. `{data_mib: 64, duration_s: 1800}` (`deploy/vps/private.yaml`) |
| `helper` | `false` | Only carry the network (relay, DHT server), no models, no tasks |
| `dht_server` | `auto` | `auto`: open network when publicly reachable, private with its own listen address or as a relay; `true`/`false` to force |
| `dns_seeds` | open: `seed.ai-swarms.net` | Domains with `_dnsaddr` records for entry; `[none]` disables. Also applies to the networks under `networks` unless they specify their own; membership networks use none |
| `announce` | `[]` | Additionally announced addresses without `/p2p`, e.g. `/dns4/swarm.example.de/tcp/4711` behind a port forwarding |
| `announce_private` | `false` | Publish internal addresses in the open network too (test networks only) |
| `port_mapping` | `false` | Request a port forwarding from the router via UPnP/NAT-PMP; status under `networks[].port_mapping` |
| `networks` | – | Further networks, each with its own port and `identity: separate` (default) or `shared`; see [Network types](networks.md#several-networks-at-once) |

In an entry under `networks`, `network_id` and `listen` are needed. Without their own value, `provide`, `accept_public_tasks`, `mdns`, `pex`, `relay_service`, `dht_server`, `announce_private`, `port_mapping` and, except in membership networks, `dns_seeds` take the value of the first network; `relay_limits` always comes from there. **Not** taken over are `network_key_file`, `membership`, `bootstrap`, `trackers`, `static_peers`, `trusted_peers`, `announce` and `allowed_tools`.

## Files under `~/.swarmainet/`

| File | Contents |
|---|---|
| `config.yaml` | Configuration |
| `identity.key` | The node's private key, determines the peer ID |
| `*.key` | Network keys of private networks |
| `peers-<network_id>.json` | Most recently connected peers |
| `jobs.json` | Asynchronous jobs and their answers, kept for 24 hours |
| `profile.json` | Competence profile of the agents (see [usage](usage.md#feedback-and-competence-profile)) |
| `gateway.token` | Token of the running node for changing management requests (pause, resume, stop, connect, ping); new at every start, see [web UI settings](../spec/settings.md) § 6 |
| Files per membership network | Certificate, revocation lists, on an issuer its key and the register of open invitations |

Never pass on key files and do not put them in a repository. Whoever has `identity.key` appears under your peer ID.
