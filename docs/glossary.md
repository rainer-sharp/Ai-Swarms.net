# Glossary

**English** · [Deutsch](de/glossary.md)

Terms used in the documentation and the specification, grouped by topic. Configuration keys and API names are given in `code`; the linked documents contain the details.

## 1. Network and connections

| Term | Meaning |
|---|---|
| **Node** | a running `swarmainet` program: gateway, orchestrator, resource manager and one libp2p host per network. It can offer models, use the models of others, or only carry the network (helper node) |
| **Peer** | another node, seen from one's own node |
| **Peer ID** | the identity of a node in a network, derived from its Ed25519 key. Using a different key per network prevents peers from linking those identities by comparing peer IDs ([P2P layer](../spec/p2p-layer.md) § 9) |
| **Network ID** (`network_id`) | name of a network, e.g. `swarmainet` for the open network, `p-…` for a private one, `m-…` for a membership network; not a secret |
| **PSK** (pre-shared key) | shared secret that grants access to a private network. Removing one participant requires a new key for the remaining participants ([network types](networks.md)) |
| **Private network** | own devices or a closed circle with a shared key (**PSK**); every participant is trusted ([network types](networks.md)) |
| **Membership network** (group network) | a group network with a certificate per node, roles and individual revocation (§ 2; [membership](../spec/membership.md)) |
| **Open network** | the public network `swarmainet`. A provider with `accept_public_tasks` enabled may accept `public` tasks and minimised, pseudonymised `reduced` subtasks from untrusted peers ([privacy classes](../spec/privacy-classes.md)) |
| **Trusted peer** | a peer listed in `trusted_peers`, a participant of the private network, or an admitted `member`/`issuer` of a membership network; may receive `trusted` tasks |
| **Gateway** | the node's OpenAI-compatible HTTP interface and web UI, only on `127.0.0.1:7711` ([usage](usage.md)) |
| **Helper node** (`node.helper`) | a node without models that only carries the network: entry point, DHT server, relay; e.g. on a VPS ([P2P layer](../spec/p2p-layer.md) § 6.1) |
| **Bridge node** | a helper in a private network that is not reachable itself but reaches both sides, e.g. a VM behind NAT with a VPN connection |
| **Relay** | a node that forwards the traffic between two nodes that cannot reach each other directly (circuit relay) |
| **Hole punching** | establishing a direct connection between two nodes behind NAT, coordinated via a relay |
| **DHT** | distributed hash table (Kademlia) in which nodes find each other and the references to skills |
| **mDNS** | discovery in the local network without configuration |
| **Peer cache** | the peers a node was last connected to; the main entry from the second start on |
| **Invitation** | a link (`swarmainet invite`, `swarmainet join`) with addresses and, if requested, the network key |
| **Multiaddr** | structured peer address used in invitations and bootstrap lists. It can include an IP address or DNS name, transport, port and peer ID ([P2P layer](../spec/p2p-layer.md) § 2) |
| **Start node, bootstrap list** | fixed entry addresses with a peer ID |
| **DNS seed** (`dns_seeds`) | entry addresses in DNS TXT records; for the open network `seed.ai-swarms.net` |
| **Tracker** | an HTTPS mailbox in which nodes leave their current addresses and find those of others (`swarmainet tracker`) |
| **Peer exchange** (PEX) | nodes tell each other about the peers they are connected to, as in BitTorrent |

## 2. Membership networks

| Term | Meaning |
|---|---|
| **Root key** | the key from which a membership network’s ID is derived. It should be kept offline. It appoints and revokes issuers and may issue node certificates directly in small groups ([membership](../spec/membership.md) §§ 2–3) |
| **Issuer** (`issuer`) | a role that may admit members and helpers |
| **Member** (`member`) | an admitted node that is trusted and may give and take tasks |
| **Helper** (`helper`) | a role for nodes that carry the network without being able to read tasks |
| **Certificate** | a signed statement “peer ID X has role Y in network Z until …” |
| **Revocation list** | a signed list of revoked peer IDs published by an issuer or the root. When all nodes are online, it spreads within seconds ([membership](../spec/membership.md) § 7) |

## 3. Tasks and protocol

| Term | Meaning |
|---|---|
| **Request** | what an application sends to the gateway, e.g. a chat request with a model name `swarmainet/<pattern>` |
| **Task, subtask** | a task is the processing of one request; it consists of subtasks, each sent to one agent ([protocol](../spec/protocol-v0.1.md) § 5) |
| **Requester** | the node or application that places a task |
| **Coordinator** | the node that distributes a task: today the node whose gateway received the request, or a trusted peer for asynchronous jobs |
| **Provider** | the node that executes a subtask with one of its models |
| **Agent** | an offered model on a node, identified by `(peer_id, agent_id)` |
| **Backend** | the inference server behind an agent, with an OpenAI-compatible API (Ollama, llama.cpp, vLLM …) |
| **Model family** | the origin of a model (e.g. `qwen`, `llama`); creator and verifier come from different families |
| **Strength** (`strength`, `strengths`) | the operator's own estimate of a model from 1 to 10, in general and per skill or domain; only the starting point of the competence profile |
| **Skill** | an entry of the taxonomy, e.g. `general`, `code.python`, `code.csharp`, `reasoning.math`, `domain.finance`, `audio.transcribe` |
| **Modality** | type of input an agent supports, such as text or images. An agent configured with `vision: true` advertises the `image` modality ([protocol](../spec/protocol-v0.1.md) § 4.2) |
| **Capability** | a signed advertisement of a node's agents, skills and free slots, valid for 5 minutes |
| **Privacy class** | who may see a task: `local` (agents on the requesting node only), `trusted` (own and trusted agents), `reduced` (untrusted agents see only a minimised, pseudonymised subtask), `public` (any peer may see it) ([privacy classes](../spec/privacy-classes.md)) |
| **Minimisation** | for `reduced`, a local or trusted model turns the request into a self-contained task with only the information the untrusted agent needs ([privacy classes](../spec/privacy-classes.md), rule 9) |
| **Pseudonymisation** | for `reduced`, the coordinator replaces recognised personal data with placeholders before sending a subtask to an untrusted agent and restores the original terms in the answer. Model-based recognition can miss personal data ([privacy classes](../spec/privacy-classes.md), rule 9) |
| **Tool call** (function calling) | a structured request by a model for the client application to run a tool and return its result. `tools: true` marks a model as supporting tool calls. `allowed_tools` controls which tools models on a network may see ([usage](usage.md#coding-agents-and-tools)) |
| **Resource manager** (REM) | decides whether the node takes on foreign work: slots, time windows, GPU minutes, energy, temperature, own use first |
| **Slot** | one subtask that may run on the node at the same time (`max_parallel_jobs`) |
| **Receipt** | a record of a subtask signed by coordinator and provider: who, what, status, tokens; the basis of the mutual credit ([protocol](../spec/protocol-v0.1.md) § 4.4) |
| **Job** | an asynchronous task with a job ID that the requester fetches later ([cooperation](../spec/cooperation.md) § 7) |
| **Lease, epoch** | a renewable lease gives the coordinator time to run a job. If it expires and a substitute takes over, the substitute increments the epoch. A provider rejects subtasks from older epochs once it has seen a newer epoch ([cooperation](../spec/cooperation.md) § 7.4) |
| **Substitute coordinator, checkpoint** | a trusted peer selected on request for a job. It receives a checkpoint containing the task in plain text and, for `decompose`, the plan and completed partial results. After takeover it resumes `decompose` from the checkpoint and restarts other patterns ([cooperation](../spec/cooperation.md) § 7.4) |

## 4. Roles and patterns

| Term | Meaning |
|---|---|
| **Role** | what a model does in a task; the same node can have different roles in different tasks ([concept](concept.md#roles-and-cooperation-patterns)) |
| **Creator** (specialist) | writes a draft or solves a subtask |
| **Verifier** | reviews a result and gives a verdict (`ok` or `issues`) |
| **Synthesiser** | merges drafts or revises a draft after a review |
| **Planner** | splits a task into a task graph (`decompose`) |
| **Router** | decides whether a request is answered directly or in the swarm |
| **Pattern** | how models work together on a task: `single`, `draft_verify_synthesize`, `parallel`, `parallel_verify`, `cascade`, `decompose` ([usage](usage.md)) |
| **Cascade** (`cascade`) | a cheap model first; only if a verifier finds flaws does the best other model solve the task anew |
| **Task graph** (`decompose`) | the task split into subtasks with dependencies, independent parts run in parallel |
| **Recipe, casting** | a recipe is a pattern plus the casting of its roles; casting chooses the agent for each role ([cooperation](../spec/cooperation.md) § 3) |
| **Effort** | number of models and review rounds a task uses |

## 5. Cooperation and competence

| Term | Meaning |
|---|---|
| **Competence profile** | the node's own rating of every agent per skill, from its own observations ([cooperation](../spec/cooperation.md) § 2) |
| **Glicko-2, r, RD** | the rating method of the profile: value `r` (start 1500) and uncertainty `RD`; uncertain agents get chances in proportion to their uncertainty |
| **Signal** | a measurement of a result's quality: a check, an exact solution, a verifier verdict, user feedback; objective signals count most |
| **Bandit** (`cooperation.selection: bandit`) | chooses the pattern by Thompson sampling: the cheapest one whose expected success rate reaches the target of the task category |
| **Task category** | coarse class for bandit and controllers: `code`, `math`, `general` …, derived from the skill |
| **Controller, θ** | PI controllers keep the success rate at its target by setting the minimum effort, and the error rate of the cascade by setting its threshold `θ` |
| **Canary task** | a task with a known solution that a node occasionally sends to test an agent; it looks like an ordinary subtask ([cooperation](../spec/cooperation.md) § 2.3) |
| **Newcomer phase** | while an agent is still uncertain, it gets more canaries |
| **Canary pool, generator** | a generator produces a fresh task with its solution for every use; signed collections of generators can be shared ([canary pool](../spec/benchmark-pool.md)) |

## 6. Checks and sandbox

| Term | Meaning |
|---|---|
| **Code check** (`swarmainet.checks`) | hidden input/output pairs that a request gives to its coordinator; every draft is run against them and the result enters the profile ([cooperation](../spec/cooperation.md) § 2.5) |
| **Sandbox** | runs foreign code without network and file access, with limits for time, memory and output; today with `bwrap` on Linux ([sandbox](../spec/sandbox.md)) |
| **Harness** | the fixed script that calls the code with the test inputs; the verdict is formed outside the sandbox |

## 7. Credit and incentives

| Term | Meaning |
|---|---|
| **Mutual credit** | every node keeps an account per peer and serves strangers only as far as they have given something back; no currency, no global balance ([credit](../spec/credit.md)) |
| **Unit** | the measure of work in a receipt: 1000 generated tokens, read tokens count a quarter; failed work counts zero |
| **Account, balance** | units received from a peer minus units given to it; negative means the peer has taken more than it gave |
| **Fading** (`half_life_d`) | old work loses half its value after the configured number of days (default: 90) |
| **Credit limit** | how far a peer’s balance may fall below zero: newcomer credit plus the work the peer has contributed, multiplied by `growth` (default: 2), capped at `max_units` |
| **Newcomer credit** (`newcomer_units`) | the head start of a peer that has contributed work: its limit lies this much above its contribution multiplied by `growth` (default: 20 units). A peer that has not contributed anything yet gets work only via unchoking |
| **Unchoking** | a time budget (default 10 % of the slot time) shared by all peers that have contributed nothing yet or are beyond their limit, so that newcomers can show what they can do and new identities gain nothing |
| **Bonus** | a local factor on the units of a receipt, set by the node that received the work: × 1.5 for a checked result, a rare skill or a confirmed verifier verdict, × 0.5 for a failed check, together × 0.5 to × 2 ([credit](../spec/credit.md) § 6.1) |
| **Exempt** | peers the credit limit never applies to: trusted peers, private networks, members (unless `credit.members`) |
| **Clearing** | settling debts along a cycle of peers that trust each other (later stage) |

## 8. Threats

| Term | Meaning |
|---|---|
| **Free rider** | a node that only requests and never provides |
| **Sybil** | an attacker who creates many identities, e.g. to be treated as a newcomer again and again ([threat model](../spec/threat-model.md)) |
