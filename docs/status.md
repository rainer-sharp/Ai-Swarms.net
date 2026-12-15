# Development status

**English** · [Deutsch](de/status.md)

AI-Swarms.net is a **prototype under active development**. The network layer is more mature than the collaboration of the models: by default, selection follows fixed rules; learned selection from competence profiles (bandit) is available as opt-in. Today the swarm is worthwhile as a **pool of distributed hardware and abilities**: it can do more than any single machine, and when a node fails it moves to others. That it gives better answers than the best single model has not been shown.

## What is shown and what is open

| Advantage | Evidence |
|---|---|
| **Combining models when one machine is not enough** | **Measured.** A strong coordinator on one machine with small specialists and an image model on another solved 27 of 30 tasks with code, calculation and an image; Qwen 27B and Qwen3.8 Flash alone none (McNemar p = 1.5 · 10⁻⁸, [report](../bench/report-mix-gen-full.md)). On a single machine the models would not have fitted into memory together. Likewise, a transcription model on one node serves all nodes. Limit: the coordinator has to be strong; with an 8B coordinator, 2 of 30. |
| **Reliability** | **Measured.** With each provider unavailable 20 % of the time, the swarm answered 99.8 % of the requests with two providers of the same model and 100 % with three, against 90 % with one (simulation, deadline 5 s); on hardware all requests with one to three providers, but during an outage a single provider took 10 s in the median and two only 0.7 s. A restarted provider was used again within seconds ([report](../bench/report-failover.md); simulation, confirmed on one machine with a real model). A failed peer does not block a task; refusals and backend errors lead to another model; after a helper fails, the nodes reconnect on their own; a replacement coordinator takes over asynchronous tasks. Confirmed across sites with a notebook on a mobile network reached via relay: 100 % with two and three providers. Not measured: common causes (power, shared backend). A chain of several models also has more points of failure: in the full run, the team lost three tasks at the node’s deadline. |
| **Splitting and distributing tasks** | **Works; pays off in two cases.** When the parts need different abilities (see above), and when they run in parallel – a 57-minute recording in seven chunks in 143 s. For pure text tasks, splitting costs time (median 170 s instead of 16 s) and tokens without better quality. |
| **Privacy** | **Tested on hardware.** Release classes keep confidential tasks local, also across sites. `reduced` shortens and pseudonymises for foreign nodes; tested across sites with a foreign node on a VPS. Fixed values (email, IBAN, phone) arrive replaced; names only as far as the recognition model finds them (see known gaps). |
| **Models with different strengths (text, code, calculation)** | **Not shown.** Round 1: no significant difference, 3 to 8 times the tokens; probe run: small specialists clearly behind Qwen 27B. Today’s generalists are already good in every discipline (Qwen 27B got 5 of 60 code and calculation parts wrong), so there is little for a team to make up for. A proof would need tasks on which the best single model often fails, models with truly different weaknesses and several hundred tasks. Own generated tasks do not provide this: in the probe run of December 2026 the strongest model solved all of them up to the hardest level. Measurement uses existing, recognised benchmarks and checks of real requests ([cooperation](../spec/cooperation.md) § 2.5). |

## Phases

| Phase | Contents | Status |
|---|---|---|
| 0 · Specification | Protocol, privacy classes, threat model, measurement plan | Draft v0.1 in [`spec/`](../spec/README.md) |
| 1 · Local swarm | mDNS, static peers, OpenAI backends, resource manager, patterns, load balancing, model strength, receipts | **completed**, tested on real hardware: 3 devices, 3 model families, Ollama, llama.cpp and vLLM |
| 2 · P2P layer | DHT, entry sources, AutoNAT, hole punching, relay; private, membership and open networks, also simultaneously | **private network, membership network and open network confirmed on hardware across two sites** |
| 3 · Self-organised cooperation | Competence profile, bandit, PI controller, task graph, lease coordinator | Specification draft: [`spec/cooperation.md`](../spec/cooperation.md); **stages 1 to 6 implemented** (competence profile, bandit over patterns as opt-in, cascade, PI controllers for effort and `θ`, tested with simulations; task graph `decompose` on request; stage 5: asynchronous jobs, also coordinated by a trusted peer, with a substitute coordinator that takes over after a failure; stage 6: canary tasks for creators and verifiers, manipulation tests in simulation, canaries checked on hardware ([report](../bench/report-canary.md))). **Gate met** (decision of 6 Dec 2026) in the form “strong coordinator plus specialists” of hypothesis 2: 27 of 30 mixed tasks against 0 of 30 for both generalists ([measurement plan](../spec/measurement-plan.md#hypothesis-2-team-of-small-specialists)). Not shown: a team of small models only (2 of 30) and hypothesis 1 |
| 4 · Open test network | One-click client, credit, sandbox, canary pool | in progress: mutual credit stages 1 and 2 implemented (accounts, admission with credit limit and unchoking), stage 3 in part (bonuses for quality, rarity and verifiers, deduction for failed checks; relay receipts postponed, [`spec/credit.md`](../spec/credit.md)); its gate met: in the simulation free riders and Sybil identities get 10 % of the capacity and honest nodes keep their throughput ([report](../bench/report-credit-sim.md)), and on hardware with three nodes in the open test network a peer that only requests is limited to the unchoking share while one that provided before is served freely ([report](../bench/report-credit-hw.md)); sandbox stages 1 and 3 (`bwrap` on Linux; WebAssembly for other platforms postponed, [`spec/sandbox.md`](../spec/sandbox.md)); code checks in tasks ([cooperation](../spec/cooperation.md) § 2.5); canary pool as a draft. setup in one step (`swarmainet setup`, `install.sh`) as the first part of the one-click client. setup on Windows with a scheduled task (`install.ps1`), tested on a Windows VM; remote access to the OpenAI API from the local network with a key per client, gate met on hardware ([remote access](../spec/remote-access.md) § 11). Open: macOS service, graphical interface |

## Testing on hardware

- **Local swarm:** *"Two models per task, a peer failure does not block"* – covered by `internal/node/node_test.go` and confirmed in operation with three devices, including fallback on refusals and backend errors.
- **Private network across sites:** a notebook on a mobile network (CGNAT) and a VM behind a FritzBox without port forwarding found each other via a helper on another connection. A task ran via the relay, and after the helper failed all nodes reconnected on their own. Details: [`spec/p2p-layer.md`](../spec/p2p-layer.md) § 14.
- **Membership network across sites:** issuer in the home network, helper on a VPS, new member on a mobile router. Joining by invitation and a task via the relay succeeded; a revoked member lost its admission after 0.4 s. Details: [`spec/membership.md`](../spec/membership.md) § 11.
- **Open network across sites:** a VM behind a FritzBox and a notebook on a mobile network found each other solely via the DNS seed and a start node on a VPS, without an invitation. A public task ran, a confidential one stayed on the notebook. Hole punching over IPv6/QUIC succeeded, the connection ran directly. Foreign models only saw the tools allowed with `allowed_tools`. Details: [`spec/p2p-layer.md`](../spec/p2p-layer.md) § 15.
- **Tools:** Open WebUI with Open Terminal via the swarm, tool calls and streaming.

## Benchmark

Round 1 (80 tasks from HumanEval and GSM8K, [report](../bench/report-r1.md)): the swarm hardly does harm but costs 3 to 8 times the tokens. The tasks were too easy for the best single model, no difference is significant. Round 2 with harder tasks and more diverse models is pending.

Hypothesis 2 (team of small specialists), probe run of 29 Nov 2026 ([report](../bench/report-mix-probe.md)): with four specialists of 4B to 8B parameters, the team solved 0 to 3 of 10 mixed tasks (code, calculation, facts), Qwen 27B alone 7. For such tasks a team of small models does not replace a large one. Coverage, run of 29 Nov 2026 ([report](../bench/report-mix-gen.md)): with Qwen3.8 Flash as coordinator, two small specialists and an image model, the team solved all 6 tasks with an image to generate, neither generalist one (McNemar p = 0.031); with an 8B coordinator only 1. The full set of 30 tasks with harder parts confirms it ([report](../bench/report-mix-gen-full.md)): the team with Flash as coordinator solved 27 of 30, without a mistake in any assessed part, neither generalist one (+90 percentage points, 95 % interval +77 to +100; McNemar p = 1.5 · 10⁻⁸); the three remaining tasks hit the node’s 300 s deadline. With an 8B coordinator 2 of 30. The coordinator has to be strong.

## Known gaps

**Collaboration of the models**

- The router classifies requests by keywords in German and English (38 of 45 unseen examples correct); a small model of your own for unclear cases can be switched on with `cooperation.router_agent` ([cooperation](../spec/cooperation.md) § 3.4). With `cooperation.selection: bandit` (opt-in), the bandit chooses the pattern and the competence profile casts creators and verifiers; planner and synthesis still go to the strongest model, but with `decompose` the profile decides which parts are worth handing over ([cooperation](../spec/cooperation.md) § 6.3). Without the opt-in, fixed rules apply.
- Privacy class `reduced` shortens and pseudonymises for foreign nodes, but both are done by a model: shortening can lose something needed, and recognising names is not complete. Tested on hardware with two nodes on one computer (history with nine personal details, none reached the foreign node) and across sites: a coordinator on a VM with Llama 3.1 8B for shortening and recognition sent a history with name, address, date of birth, insurance number, email, phone and IBAN of a patient and the name of her doctor to a foreign node on a VPS, which recorded everything it received. The test found two gaps that are now fixed (only part of an email address replaced; the surname alone after the full name was recognised). After that, in four runs email, IBAN, phone, address, date of birth and the patient's name never arrived; the doctor's name arrived in full or in part in three runs, because the 8B model did not mark it or only as “Dr. Albers”. Recognition is therefore only as complete as the model behind it.
- Streaming shows the answer live only where no further review follows; with review, the draft streams into the thinking phase.
- Images in requests only as embedded data URLs and only to models with `vision: true`; tested on hardware with a foreign node and Qwen3.8-Flash. Audio only as a transcription (`/v1/audio/transcriptions`, only up to `trusted`); the gateway splits long recordings into overlapping pieces with `ffmpeg`. Tested on hardware: a 57-minute recording in a single request, seven pieces from the VM via a node with Nemotron-Transcribe in 143 s, without doubled or lost words at the seams. The pieces run in parallel, but the gain depends on how many providers are free; with only one model, they run one after another.
- Embeddings (`/v1/embeddings`) only for models the application names, never chosen by the swarm; tested on hardware with `nomic-embed-text` on two providers and Open WebUI ([retrieval](../spec/retrieval.md) § 6). Reranking is a draft ([retrieval](../spec/retrieval.md) § 8).

**Resources**

- `vram_budget_gib` and `extra_power_max_w` (off by default) count what foreign tasks use beyond the value without them; they can only be measured via `nvidia-smi` and do not apply without it (also not for VRAM on machines with unified memory). Own use during a foreign task counts too. GPU measurement only via `nvidia-smi` (ROCm and macOS to follow).
- Energy source only Home Assistant (REST, read-only); MQTT and Modbus/SunSpec to follow.

**Network**

- Not yet tested on hardware: the bridge node via VPN, macOS as a platform, own models on Windows (setup, a node in the open network and a public task tested on a VM), membership networks in continuous operation over weeks.
- In the hardware test, hole punching succeeded over IPv6/QUIC but not over IPv4 behind mobile CGNAT or over TCP; there, connections between sites run permanently via a helper.
- Port forwarding only via UPnP and NAT-PMP for IPv4, not via PCP; IPv6 forwardings must be set manually in the router. `port_mapping` has only been tested with a fake NAT.
- WebTransport/WebSocket over port 443 are missing; in networks that only allow web traffic, a node cannot get out.
- `invite` needs a running node. A phone can read the link from the screen with `-qr`, or from an image with `-qr-png`; to another device without a camera it still has to be transferred another way (e.g. by mailing it to yourself).
- Members of a private network (PSK) cannot be removed individually; membership networks exist for that.
- The built-in DNS seed `seed.ai-swarms.net` currently lists only one start node; the concept envisages several independent operators.

**Distribution**

- Prebuilt binaries from version 0.4.0, but not signed; macOS has not been tested on hardware yet, Windows only for setup, a node in the open network and tasks.
- Protocol at version 0.1, incompatible changes are possible.
