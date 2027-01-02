# Measurement plan: single model versus swarm

**English** · [Deutsch](de/measurement-plan.md)

Three hypotheses, each a reason for a swarm:

1. **Quality (hypothesis 1):** **at equal budget**, the swarm delivers higher verified quality than the best single node and than a fixed multi-model flow – or reliably recognises that a single model is sufficient.
2. **Specialists (hypothesis 2):** a team of **small specialists** reaches the quality of a large generalist on mixed, multi-part tasks with clearly less hardware per device, or solves tasks that none of its members solves alone ([section below](#hypothesis-2-team-of-small-specialists)).
3. **Different focuses (hypothesis 3, added on 2 Jan 2027):** two models of **similar strength with different focuses** together solve tasks that need both better than each of them alone – and better than two models with the same focus ([section below](#hypothesis-3-different-focuses)).

The gate of phase 3 is met if hypothesis 1 or hypothesis 2 holds; if both are missed, the concept is revised before phase 4.

**Decision of 6 Dec 2026: gate met** in the form “strong coordinator plus specialists” of hypothesis 2 (status [below](#hypothesis-2-team-of-small-specialists)). The swarm is thereby justified by coverage: a team solves tasks that no single model of the test setup solves. Not shown are hypothesis 1 and hypothesis 2 in its original form with small models only; both remain open and are not a precondition of phase 4.

## Task sets

| Category | Size | Assessment |
|---|---|---|
| Code | 30–100 | unit tests in a sandbox |
| Mathematics | 30–100 | exact solution |
| Fact checking | 30–100 | ground truth, assessed blind |
| Multimodal analysis | 30–100 | ground truth (once vision agents exist) |
| Open planning | 30–100 | blind pairwise comparison by models of other families + human |
| Mixed, multi-part (hypothesis 2) | 30–100 | per part: unit tests, exact value or pattern; solved if all parts are correct ([benchmark](benchmark.md#mixed-task-set-hypothesis-2)) |

Tasks are versioned and fixed by hash before the run (commit-reveal), so that no flow can be adjusted afterwards.

## Experiment stages

1. Three heterogeneous models solve all tasks individually (baseline: best single model per category).
2. Swarm with a fixed flow: draft + verifier + synthesis (`swarmainet/draft_verify_synthesize`). Comparison variants: independent solutions with synthesis (`swarmainet/parallel`) and additionally with review of the synthesis (`swarmainet/parallel_verify`).
3. A PI controller adjusts the number of reviews dynamically.
4. Several independent coordinators in the P2P network, with failure tests and simulated manipulated assessments.

## Equal budget

Budget = GPU seconds and tokens across all participating models. A single model may use the same budget for self-consistency (solving several times, majority/self-review); otherwise the comparison would be unfair.

## Hypothesis 2: team of small specialists

**Claim:** on mixed, multi-part tasks (code, calculation, facts, later images and audio in one request), a team of small specialists – each at most about 8 billion parameters and runnable on a device with at most 12 GB VRAM – is **not worse** than a large generalist (24 billion parameters or more on one device), or it solves tasks that none of its members solves alone.

**Setups,** each on the same task set:

| Setup | Flow |
|---|---|
| A · team | the specialists as a swarm with `swarmainet/decompose`: the planner splits, each part goes to the matching specialist |
| B · generalist | the large model alone (`swarmainet/single`, restricted to it with `X-SwarmAiNet-Agents`) |
| C · each specialist alone | every member alone on all tasks, to measure coverage |

**Metrics:** success rate (all parts correct) and success rate per part; **coverage** (tasks solved by A that no setup from C solves completely); peak VRAM of the largest participating device and the sum over all devices; GPU seconds, energy where measured, latency and tokens.

**Statistics:** paired comparison A against B on the same tasks. Hypothesis 2 holds if the lower bound of the 95 % bootstrap interval of the difference in success rate (A − B) lies above −5 percentage points while A needs at most half the VRAM per device, or if the coverage is significant (McNemar, A against the best setup from C).

**Prerequisites:** the task set (draft in [`bench/tasks-mix-draft.jsonl`](../bench/tasks-mix-draft.jsonl), setups in [`bench/plan-mix.yaml`](../bench/plan-mix.yaml); `swarmainet bench` assesses multi-part tasks per part), specialists of at least three model families without model switching. Results get better once the router and the planner use the competence profile ([cooperation](cooperation.md) § 10).

**Status (probe run, 29 Nov 2026):** for text, code and calculation missed with four specialists of 4B to 8B parameters: the team solved 0 to 3 of 10 tasks, Qwen 27B 7 ([report](../bench/report-mix-probe.md)). Coverage (run of 29 Nov 2026, 6 tasks with an image to generate): a team of Qwen3.8 Flash as coordinator, two small specialists and an image model solved 6 of 6, neither generalist one (McNemar p = 0.031); with `llama3.1:8b` as coordinator 1 of 6 ([report](../bench/report-mix-gen.md)). Full measurement (29 Nov 2026, 30 tasks with harder parts): with Flash as coordinator 27 of 30, neither generalist one (+90 percentage points [+77; +100], McNemar p = 1.5 · 10⁻⁸; three tasks aborted at the node’s deadline), with `llama3.1:8b` 2 of 30 ([report](../bench/report-mix-gen-full.md)). Coverage is thus shown for the form “strong coordinator plus specialists”; for a team of *small* models only, hypothesis 2 is not fulfilled, because the coordinator is not a small model.

## Hypothesis 3: different focuses

**Clarification of 2 Jan 2027.** Hypothesis 1 can be read as if any two models together were better than one. That was never the idea. The gain is expected from **different focuses at similar strength**: a programming model and a finance model that together write accounting software. Two programming models are expected to gain only little on a pure programming task.

**Claim:** on tasks that need two subject areas at once, a team of two models of similar strength with different focuses has a higher success rate than each of its members alone and than a team of two models with the same focus, at equal budget.

**Setups,** each on the same task set:

| Setup | Flow |
|---|---|
| A · different focuses | programming model and subject model, flow as in the [draft](domains.md) § 4 |
| B · each alone | each member alone, with self-review up to the same budget |
| C · same focus | two programming models with the same flow |
| D · documents only | the programming model alone with the same excerpts; only if the subject model in A works with documents ([draft](domains.md) § 5) |

C is needed because a second attempt alone already helps: without it, a gain of A could come from the repetition and not from the different focus. D shows whether the gain comes from the team or merely from the documents.

**Task set:** existing tasks by others, checkable by tests or exact values; no own ones. First candidate: SciCode-Verified, programming plus science ([draft](domains.md) § 7).

**Statistics:** paired comparison (McNemar) of A against the better setup from B and against C, and against D where D applies.

**Status:** setup A is not measured. Four trials concern B, C or the possible benefit of subject knowledge. The first two are round 1 ([report](../bench/report-r1.md)) and a trial of 31 Dec 2026 and 1 Jan 2027 with Qwen3.8 Flash and Muse-Glimmer 1.5 30B on 50 hard programming tasks from LiveCodeBench. Alone they solved 37 and 33; with a second attempt whenever the examples in the task failed, Flash reached 41 on its own, 42 with Muse for the second attempt, and Muse 39 on its own. These figures are put together from single answers, not from team runs. So the second attempt helped, the second model hardly did – as expected for the same focus.

**Trial run with SciCode-Verified (2 Jan 2027):** 20 randomly drawn problems with 102 scored steps. Qwen3.8 Flash writes the program each time; only the source of the scientific background changes. A problem counts as solved if all its steps pass the tests. One run each, reasoning effort medium.

| Background written by | Correct steps | Solved problems |
|---|---|---|
| nobody (Flash notes it itself while answering) | 76 of 102 | 8 of 20 |
| Flash, in a separate step | 75 of 102 | 8 of 20 |
| Muse-Glimmer 1.5 30B | 73 of 102 | 8 of 20 |
| the experts of the data set | 95 of 102 | 15 of 20 |

- **Correct knowledge helps a lot:** 8 problems were solved only with the experts' background, 1 only without (McNemar, p = 0.04); for the steps it is 20 to 1. This is an upper limit: the experts' texts often contain the finished formula and sometimes conventions that the test expects and nobody can know. Some of the errors without background were carelessness, not missing knowledge.
- **A second model without a focus of its own does not help:** with Muse's background compared to none, 3 problems each were solved in only one of the two runs. Muse's texts partly contained wrong or incomplete formulas. Muse is not a science model, so this comes closest to setup C and says nothing about A.
- **Limits:** 20 problems and one run show only large differences.

**Trial with automatically collected documents (2 Jan 2027):** stopped before the first solution run, so there are no figures for setup D. Question: do freely available documents supply the knowledge the experts' texts contain? For each step of the same 20 problems, Flash wrote up to 3 search queries; they led to 601 documents (340 from Wikipedia, 261 from arXiv). A keyword search (BM25) chose 5 excerpts per step, at most 12,000 characters. The excerpts were frozen before they were checked.

The 8 problems solved only with the experts' background were checked. Rule set in advance: stop if the excerpts lack the decisive knowledge for more than 5 of them. According to Flash as the checker it was missing for all 8; a more lenient check by hand, ignoring trivial points, still left 6.

- **Not found:** for some steps no suitable document turned up, for example on the Swift-Hohenberg equation.
- **Wrong passage chosen:** for two problems a suitable article was there, but the selection mostly took abstract, introduction and conclusion instead of the sections with the formulas.
- **Limits:** this says something about this simple search, not about documents in general. Embedding search, a reranker and a collection chosen by experts were not tried. Whether good excerpts would help, and whether `consult` would then beat a single call, remains open. A new attempt needs problems not used so far (44 of the 64 are left), because the gaps in these 20 are now known.

## Availability: failover between providers

Not a gate of phase 3, but a claim of the [README](../README.md#why-a-swarm): with several providers of the same ability, the swarm stays available when single providers fail.

**Claim:** if each of *k* providers of an ability is unavailable a share *u* of the time, independently of the others, the swarm answers at least the share 1 − *u*<sup>*k*</sup> of the requests – the limit that redundancy allows – while a single provider (*k* = 1) answers only about 1 − *u*. A provider that comes back is used again within 30 seconds.

**Outages,** spread over the run by a fixed, seeded schedule: node down (crash or stop, then restart), refusal by the resource manager, backend error, and crashes while a task is running, which occur on their own when a node goes down during a request.

**Setups:** *k* = 1, 2 and 3 providers of the same model, a coordinator without a model of its own, *u* = 0.2, requests with a deadline.

| Stage | Nodes and models | Requests per setup |
|---|---|---|
| Simulation | nodes in one process, test backends with a fixed latency; reproducible, repeatable in CI | ≥ 300 |
| Hardware | additional node instances on one machine, all with the same real model; outages by `kill -9`, `SIGTERM`, pause and a blocked backend | ≥ 100 |

**Metrics:** share of answered requests with a Wilson 95 % interval; latency (median, 95th percentile) with and without failover; failed attempts per request; time until a restarted provider is used again.

**Criterion:** met if, for *k* = 2 and 3, the lower bound of the 95 % interval of the answered share is at most 2 percentage points below 1 − *u*<sup>*k*</sup> (96 % and 99.2 % for *u* = 0.2), and every restarted provider is used again within 30 seconds.

**Status (1 Dec 2026):** simulation met (96.6 % [95.1; 97.7] with two, 99.2 % [98.4; 99.7] with three providers, back in use after at most 0.3 s). Hardware on one machine with Qwen3.8 Flash missed as formulated (92.7 % and 98.0 %), because the short schedule left all providers down at once more often than planned; while at least one was available, 98.6 % and 99.3 % were answered, back in use after at most 3.1 s ([report](../bench/report-failover.md)). Since the coordinator also retries when providers are only temporarily gone, the criterion is met in both stages: simulation 99.8 % and 100 %, hardware 100 % with two and three providers. Across sites (2 Dec 2026, a notebook on a mobile hotspot via relay, a model server and a VM): 98.0 % with the notebook alone, 100 % with two and three providers.

## Metrics

| Metric | Comparison | Source in the node |
|---|---|---|
| Success rate | swarm vs. best single model | test results |
| Verified correctness | share of verifiably supported statements | evidence in the result object |
| Error correlation | do independent models repeat the same errors? | individual solutions from stage 1 |
| Quality per effort | added value per GPU second, token, joule, euro | receipts (`duration_ms`, tokens) |
| Latency | time to a usable answer | `steps[].duration_ms` |
| Resilience | result despite a peer dropping out | failure test, `steps[].status` |
| Diversity | does a different kind of peer add measurable value? | ablation per family |
| Control stability | does the effort oscillate? | controller history (phase 3) |
| Privacy exposure | which data went to which identities? | receipts + privacy class |
| Barrier to participation | time and steps until the first contribution | user tests |

## Statistics

Per category a paired comparison (same tasks), McNemar test for success rates, bootstrap confidence intervals for quality per effort. An added value only counts once the 95 % interval does not contain zero.
