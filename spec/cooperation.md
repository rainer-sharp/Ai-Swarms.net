# Self-organised cooperation (phase 3)

**English** · [Deutsch](de/cooperation.md)

Status: **draft**; stages 1 and 2 (competence profile, bandit, cascade; § 2, § 3, § 5, § 11) implemented on 21 Nov 2026. Latency loop implemented on 15 Dec 2026 (§ 4.3). Since 16 Dec 2026 learned selection is the default; the bandit chooses the pattern of a category only once there is enough feedback (§ 3.5), fed by signals from everyday use (§ 2.6).

So far the orchestrator decides by fixed rules: it takes the pattern from the configuration or the request and the verifier by family and `strength` (a self-declaration). Phase 3 replaces this with **measured experience**:

- A **competence profile** records how good each agent actually is at each skill (§ 2).
- A **bandit** chooses the recipe, i.e. pattern and casting of the roles, per task category (§ 3).
- **PI controllers** determine how much effort is used, e.g. how many reviews (§ 4).
- New **patterns** (cascade, decompose and distribute via a task graph) extend the choice (§ 5, § 6).
- A **lease** makes the coordination of a task failure-safe (§ 7).

**Gate phase 3** consists of the two hypotheses of the [measurement plan](measurement-plan.md); one of them has to hold: (1) at equal budget, the swarm delivers higher verified quality than the best single model, or it reliably recognises that a single model is sufficient; (2) a team of small specialists reaches the quality of a large generalist on mixed, multi-part tasks with clearly less hardware per device, or solves tasks that none of its members solves alone. If both are missed, the concept is revised before phase 4 (§ 10).

Principles that apply to everything below:

- **Local judgement:** every node keeps its own profile from its own experience. There is no global competence value.
- **Evidence before opinion:** objectively checkable signals (tests, exact solutions) weigh more than judgements of other models, and these more than self-declarations.
- **Hard limits stay hard:** privacy class, other nodes' resource policy, budgets and delegation depth cannot be overruled by any bandit or controller.
- **Creator and verifier from different model families**, as before.

## 1. Terms

| Term | Meaning |
|---|---|
| Agent | an offered model on a node, key `(peer_id, agent_id)` |
| Skill | entry of the taxonomy, e.g. `code.python`, `reasoning.math`, `general` |
| Task category | coarse class for bandit and controller: `code`, `math`, `facts`, `vision`, `planning`, `general`; derived from the skill |
| Recipe | pattern plus casting of the roles, described by families or competence levels, not by individual agents (§ 3.1) |
| Signal | measurement of the quality of a result: test, exact solution, verifier verdict, user feedback |
| Effort | number of participating models and review rounds of a task |

## 2. Competence profile

### 2.1 Model

For every agent it works with, each node keeps a rating per skill according to **Glicko-2**: value `r`, uncertainty `RD` and volatility `σ`. New agents start with high uncertainty; their starting value can be derived from `strength` (`r₀ = 1500 + 50·(strength−5)`), so that self-declarations only shape the beginning and are quickly overwritten by measurements. If the provider states a strength for the skill or its domain (`strengths`, [protocol](protocol-v0.1.md)), that one counts instead of the general one, also for choosing the verifier. Only the cheap first stage of the cascade (§ 5) keeps using the general strength, because there it stands for cost.

Glicko-2 instead of simple Elo, because it carries the uncertainty along. The bandit (§ 3) needs exactly this to distinguish between "bad" and "unknown".

Storage: `<data_dir>/profile.json`, local only, written atomically. Agents are keyed by peer ID and agent ID (own agents as `local/<agent>`); since every network has its own peer ID, agents of different networks are kept apart. Values of agents not observed for 90 days lose certainty (RD grows by σ per day, as provided for in Glicko-2, at most back to the starting value 350). The profile keeps at most 2,000 agents; beyond that, those not assessed for the longest time are dropped, own agents never.

### 2.2 Signals and weights

| Rank | Signal | Effect | Origin |
|---|---|---|---|
| 1 | **objective**: unit tests passed, exact solution hit | match against a fixed reference (win/loss) with full weight | benchmark (`swarmainet bench`), canary tasks (§ 2.3), code checks in tasks (§ 2.5) |
| 2 | **canary**: task with a known solution, inconspicuously interspersed | like objective | § 2.3 |
| 3 | **verifier verdict** of an agent of another family (`ok` / `issues`) | match with half weight; only if the verifier's own verifier rating is sufficient: at least 5 objectively checked verdicts and a **balanced hit rate** of at least 60 % – the mean of “error found” on wrong and “confirmed” on correct results, so that a verifier that always says the same never reaches it | every task with a verifier |
| 4 | **user feedback** on the final result (good / bad) | match with weight ¼ for all participating creators | gateway, § 8 |
| – | self-declaration (`strength`, `confidence`) | starting value only, never a signal | capability announcement |

Every match is played against a fixed reference (1500 ± 50); weights enter as fractions of a match. A rating thus says how often an agent succeeds in this skill, not how it compares to a particular other agent. A verifier verdict refers to the result it reviewed, i.e. the last successful creator step before it. Objective feedback on a step also counts for the verifiers that reviewed this step: `issues` on a correct result is a false alarm, `ok` on a wrong one a miss.

Pairwise comparisons ("A is better than B") from parallel patterns are counted as a match between the two agents if a signal of ranks 1–3 decides them.

**Against bias:**
- A verifier whose findings often turn out to be false alarms (an objective signal contradicts them) loses weight as a verifier. For this, the profile additionally keeps a **verifier rating** per agent (hit rate, false alarm rate), separate from its rating as a creator. Benchmark round 1 showed how necessary this is.
- Verifiers give their verdict before they see other verdicts (as before).
- An agent never rates itself; verifiers of the same family do not count.

### 2.3 Canary tasks

A node MAY occasionally test foreign agents with tasks of known solution, e.g. from the benchmark set. Canaries are public tasks (privacy class `public`) and look like ordinary subtasks.

- At most 5 % of the subtasks to an agent, more for new agents in the **newcomer phase** (until the RD threshold).
- Canaries consume foreign computing time: they count in the balance (receipts) like normal tasks, and a node SHOULD only send them to peers for which it computes itself or which it trusts.
- Shared generators from signed collections are phase 4 ([canary pool](benchmark-pool.md)); in phase 3 the generators built into the node are sufficient.

**Implementation (stage 6):** with `cooperation.selection: bandit`, the node follows its own tasks with canaries to the agents that worked on them: at most `cooperation.canary_rate` of the subtasks per agent and role (default 5 %), in the newcomer phase `canary_newcomer_rate` (default 20 %; creators until RD ≤ 150, verifiers until 5 checked verdicts), only to own and trusted agents. Creators get a calculation with a fresh random result, in the form of an ordinary request; verifiers get such a calculation with a draft that is wrong in half of the cases, with the same prompt and schema as a real review. The result enters the profile with full weight (creator: match; verifier: hit, false alarm, confirmation or miss), but not the bandit or the controllers. A failed canary gives no signal, nor does one that takes longer than `cooperation.canary_timeout_s` (default 180 s). Canaries test agents with `general` or `reasoning.math` by calculation and, where the sandbox runs ([sandbox](sandbox.md)), agents with `code.python` by a function `transform(s)` that applies two to four string operations; if both fit, the skill is drawn per canary. The node computes the expected outputs itself and checks the code with input/output pairs outside the sandbox (sandbox § 5); code verifiers get a draft that, in half of the cases, gives a wrong result for at least one input (a step missing, replaced or swapped). Code canaries checked on hardware on 4 Dec 2026 ([report](../bench/report-code-canary.md)): the strong models solved 10/10, the small ones 5/10.

### 2.4 Sharing ratings

In phase 3 the profile stays local. `TRUST_ATTESTATION` (selectively shared experience, weighted with one's own trust in the sender) is provided for, but only to be implemented once manipulation tests (§ 10, stage 4) show that local learning alone is too slow.

### 2.5 Code checks in tasks

Status: **stage 1 implemented.** Makes the objective signal of rank 1 available in normal operation, not only in `swarmainet bench` and canaries: a request brings its own input/output pairs, and the coordinator checks the code of every creator in the sandbox ([sandbox](sandbox.md) § 5).

**Request:** an extension of the body of `/v1/chat/completions` and `/v1/jobs`, because cases do not fit into a header:

```json
"swarmainet": {"checks": {"entry": "merge_intervals", "cases": [
  {"args": [[[1, 3], [2, 6]]], "expect": [[1, 6]]},
  {"args": [[]], "expect": []}
]}}
```

The format of the cases is that of the sandbox (`args`, `expect` or `raises`). `entry` is a Python identifier; 1 to 100 cases and at most 256 KiB; the skill is set to `code.python` if the request does not name one. Invalid cases, and cases together with `tools`, are rejected with 400.

**Flow in the coordinator:**

1. The cases **stay with the coordinator.** Creators and verifiers see only the prompt, as before; what the user writes there as an example is their own decision. Hidden cases cannot be learned or targeted by a foreign agent. A job with cases is only accepted if this node coordinates it (no `X-SwarmAiNet-Coordinator` of another peer); a substitute coordinator that takes over continues without checks.
2. After every successful creator step (creator or synthesis), the coordinator takes the code from the result (longest Python block) and checks it with `sandbox.CheckIO`. The result goes into the step as `steps[].check`. With `decompose`, sub-tasks only solve parts, so only the final answer is checked.
3. **Profile:** every checked step counts as an objective signal of rank 1 (weight 1) for its creator in the requested skill, and decides the verdicts of the verifiers that reviewed this step (hit, false alarm, miss), as objective feedback does. With `decompose`, the check of the final answer counts for the synthesis. A failed check lowers the trust in a verifier that said `ok` only through its verifier rating, not at once.
4. **Answer:** the final answer is checked too (`swarmainet.check`). If it fails, `limitations` says how many cases it passed and, if a draft passed all of them, which step; choosing the passing draft instead is stage 2.
5. **Without a sandbox** the checks are skipped, the answer says so (`check.status: "unavailable"` and a limitation), and the request is otherwise answered normally; code never runs outside the sandbox.

`check` in steps and answer:

| Field | Meaning |
|---|---|
| `status` | `passed`, `failed`, `unavailable` (no sandbox on this node) or `error` (the check did not run, e.g. deadline expired); only `passed` and `failed` enter the profile |
| `cases`, `correct` | number of cases and of cases passed |
| `limit` | the sandbox limit that was hit (`time`, `memory`, `output`, `files`), if any; `code`: the extracted code is longer than 64 KiB and was not run, the answer counts as failed |

**On hardware (6 Dec 2026):** 28 coding requests with 70 hidden cases, Inkling-2-Mini, gemma3:4b and llama3.1:8b. Inkling passed all 43 checked steps, the small models 15 of 18 and 11 of 16; within the run, the creator in `draft_verify_synthesize` moved to Inkling (3 of 7, then 6 of 7). The small verifiers raised 7 false alarms and missed the only wrong draft they saw; that was the only final answer that failed, and it said so ([report](../bench/report-checks.md)).

**Not covered:** tests that a model writes itself. They are not objective (a model checks itself with its own understanding of the task) and count at most like a verifier verdict.

**Stages:**

1. ✅ Request field, checks of creator steps and of the final answer, objective signal in the profile, `check` in steps and answer.
2. With patterns that produce several drafts (`parallel`, `parallel_verify`): the passing draft wins; if the final answer fails, the passing draft is returned instead.
3. Repair: a failing creator gets one more attempt with the number of failed cases, without inputs or expected values.

**Decided questions (stage 1):**

1. A node checks cases only for its own requests, not for foreign coordinators of asynchronous jobs (§ 7): it does not run code on behalf of others (sandbox, tool node only with credit and audit).
2. A failed check lowers the trust in a verifier that said `ok` only through the verifier rating (§ 2.2), as for other objective feedback.

### 2.6 Signals from everyday use

Status: **implemented** on 16 Dec 2026; tested with Open WebUI 0.14.0 through its API (chat through the swarm, a chat saved as the browser saves it, a rating with the snapshot of the chat): thumbs down and up reached the right task within 2 s, a regenerated request counted as "bad". The bandit learns about patterns only from feedback on final results (§ 3.2). In everyday use it hardly ever arrives: on one node of the reference setup, 1,136 general and 112 maths requests had no feedback at all, code only from benchmark runs. Three sources need nothing from the application:

1. **Regenerated answer:** if the same conversation (role, text and images of all messages) arrives again within 10 minutes, as with "Regenerate" in Open WebUI, the previous answer counts as user feedback "bad" (weight ¼). Not for requests with tools, asynchronous jobs, code checks, trace and media. Every answer counts at most once. Switched off with `feedback.regenerate: false`.
2. **Ratings from Open WebUI:** with `feedback.openwebui` (`url`, `api_key_file` with the API key of an admin account, `interval_s`, default 60), the node reads the ratings (thumbs) from `GET /api/v1/evaluations/feedbacks/all/export` and matches them by the text of the rated answer: a checksum of the final answer without the thinking section (`<details type="reasoning">`, `<think>`) and without differences in white space. Thumbs up and down count as user feedback (weight ¼), each rating once; a changed rating does not count a second time. Answers of other models do not match and are ignored. Only answers among the last 1,024 tasks of the node can be matched, so ratings of answers from before a restart are lost.
3. **Code checks of the final answer:** if a request brings code checks (§ 2.5) and the step that delivered the answer (e.g. the synthesis) was not checked itself, the check of the final answer counts for the bandit with full weight.

Not yet: further applications (they can use `POST /v1/feedback` with the task ID); implicit positive signals (a conversation continuing says little, because users also continue after bad answers).

## 3. Selection: bandit over recipes

### 3.1 Recipes

A recipe describes pattern and roles abstractly:

```
single(spec=best)
draft_verify(spec=best, verifier=other_family)
parallel(n=3, families=different) + synth(local)
parallel_verify(n=3) + synth + verifier
cascade(stage1=cheap, stage2=best, threshold=θ)
decompose(planner=local) + subtasks each with their own recipe
```

Only at execution are the roles cast with concrete agents: the creator by profile (§ 2), the verifier by verifier rating and family diversity. This keeps the recipe space small (in the order of 10 per category), even if there are many agents.

### 3.2 Selection

1. **Hard filters:** modality, privacy class, available agents and families, budget and deadline of the request. Recipes that cannot be cast with these drop out.
2. **Thompson sampling per task category:** for each recipe, the node keeps a beta distribution over the success rate (signals of ranks 1–4, weighted as in § 2.2) and the mean effort in tokens. It chooses the **cheapest recipe whose sampled success rate reaches the target value `q*` of the category**; if none reaches the target, the one with the highest sampled rate.
3. **Exploration:** a small share (default 5 %) goes to recipes or castings with new agents, so that they get ratings at all.
4. **The user's choice wins:** if the request explicitly asks for a pattern (`swarmainet/<pattern>` or header), it is used; the bandit still learns from the result.

The previous rule-based selection becomes the **prior knowledge** of the bandit and the fallback as long as there is too little data.

**Implementation (stage 2):** recipes are the patterns `single`, `cascade`, `draft_verify_synthesize`, `parallel`, `parallel_verify`; they are cast by profile (Thompson sampling): among agents equally suited for the skill and not busy, the creator is the one with the highest draw from N(r, RD) of its Glicko-2 rating, the verifier the one with the highest draw from Beta over its correct and wrong verdicts, with prior knowledge from `strength` worth three verdicts. Well-rated agents usually come first, uncertain and new ones get chances in proportion to their uncertainty, so no fixed exploration share is needed for casting. Planner and synthesis stay with the strongest model (§ 6); the cascade uses the ratings as in § 5. A pattern counts as feasible if the admitted agents can fill it: everything except `single` needs two model families. Per task category (derived from the skill: `code` and `code.*` → code, `reasoning.math` → math, otherwise general …) and pattern, the node keeps Beta(1+α, 1+β) over the success rate, α and β being the weighted successes and failures of **final results** (objective feedback weight 1, user feedback ¼; intermediate steps only feed the competence profile). The pattern from `tasks.pattern` gets one success as prior knowledge. Costs are the mean tokens per task once at least 3 tasks have been observed, before that rough values from benchmark round 1. Default target values: code 0.9, math 0.95, otherwise 0.85; exploration 5 %. The answer states who chose the pattern (`selected_by`: `request`, `rules`, `bandit`).

### 3.3 Delimitation

The bandit chooses discretely *what* is used. How much effort within a recipe (review rounds, number of parallel models) is determined by the controller (§ 4). A PID controller for selection is explicitly not intended.

### 3.4 Router: recognising the kind of task

The kind of task (`skill`) of a request determines casting, review instructions, competence profile and the category of bandit and controllers. A wrong assignment therefore also distorts everything the node learns.

**Rules (implemented):** the coordinator assigns the last user message by keywords and patterns in German and English to `code` (with the language if recognisable), `reasoning.math` or `general`. Languages: `code.python`, `go`, `cpp`, `c`, `csharp`, `rust`, `java`, `javascript`, `typescript`, `kotlin`, `swift`, `php`, `ruby`, `shell`, `sql`; a name in the text counts before typical syntax. If nobody offers the language by name, the search in the open network also looks for `code`. A subject area such as finance is recognised in addition ([subject areas](domains.md) § 3). Unambiguous signs decide alone, ambiguous words only together with others; in doubt, `general` applies. If the request names a skill, that one applies. Examples and minimum rates: `internal/orchestrator/testdata/route.jsonl`, `TestRouteExamples`.

**Router model (implemented, opt-in):** what the rules do not recognise ends up as `general`. Only there does the coordinator ask a small model.

1. **Switching on:** `cooperation.router_agent: <agent_id>` names the model; without an entry the rules alone apply. The node does not pick one itself, because with some backends a call evicts the model currently loaded.
2. **When:** only if the rules yield `general` and the request carries neither a skill nor the pattern `decompose`, check cases, a recording, an image or image generation. If it restricts the agents (`X-SwarmAiNet-Agents`), the router model must be among them. If the rules recognise `code` or `reasoning.math`, the call is omitted.
3. **Who:** the model MUST be the node's own or, except with `local`, that of a trusted peer. Foreign nodes never get a request for classification, not even with `public`.
4. **Input:** the last user message, at most 2,000 characters, marked as data. Injected text can at most cause a wrong kind of task, because:
5. **Output:** JSON with exactly one value out of `code`, `math`, `general`. Anything else counts as `general`. If a subject model is available, a second field for the area is added ([subject areas](domains.md) § 3). The programming language is still determined by the rules.
6. **Deadline:** 2 s. If it expires or the call fails, `general` applies and the request continues without further delay. The call itself continues in the background for up to 60 s, so that a backend just loading the model finishes loading; until then the node does not ask again. After three failures in a row the router pauses for 5 minutes. Only an answer in time resets the count; a refusal because of load does not count.
7. **Once per task:** the search for providers via the DHT and the selection MUST use the same result.
8. **Visible:** the answer names `routed_by` (`request`, `rules`, `model`); the call appears as a step with role `router`, and the thinking section names the kind of task unless it is `general`. It counts as own use and not against the budget of the task.

**Measurement (13 Dec 2026):** correctly assigned requests; the small models ran in Ollama on another computer in the same network.

| Examples | old rules | new rules | `gemma3:4b` | `phi4-mini` | `llama3.1:8b` |
|---|---|---|---|---|---|
| own, German and English (102) | 44 | 101 | 98 | 100 | 100 |
| written by Qwen3.8 Flash, German (90) | 46 | 87 | 79 | 87 | 90 |
| **written by Qwen3.8 Flash, English (45)** | 20 | **38** | – | 43 | **45** |
| GSM8K, question only (40) | 2 | 39 | 40 | 40 | 40 |
| HumanEval, description only (40) | 11 | 40 | 40 | 39 | 39 |
| Time, median / P90 | – | – | 0.19 / 0.20 s | 0.09 / 0.14 s | 0.15 / 0.21 s |

Only the English row by Flash stayed unseen while the rules were adjusted; the other figures of the new rules are therefore too favourable. The first call, for which Ollama loads the model, took 3 to 10 s. Limits: small sets, clear cases, the kind of task assigned by Flash itself, and for the own examples the rules also have to get the programming language right. `phi4-mini` repeatedly took letters and emails for code; the new rules took no general request of these sets for code or maths.

**Acceptance:** on new, previously unseen examples, rules and model together are better than the rules alone, take at most 2 % of the general requests for code or maths, and 90 % of the calls stay below 0.5 s.

**Met on 13 Dec 2026** with `llama3.1:8b` on 190 new examples that Flash wrote after rules and instructions were fixed:

| Kind of task | rules alone | rules and model |
|---|---|---|
| Code (30) | 28 | 30 |
| Maths (30) | 23 | 30 |
| general (130) | 130 | 129 (0.8 % wrong) |

The model was asked 139 times, always with a usable answer, in a median of 0.16 s and at most 0.18 s. The error: the request to translate a sentence from a customer email counted as code. Measured with the model loaded. **Limit found on the running node:** if the server keeps only one model loaded, router model and answering model evict each other; the router then exceeds the deadline, and the rules apply.

**Subject questions taken for code or maths (2 Jan 2027):** the word “code” alone is not enough any more next to a clear subject area or in phrases such as “CPT code” or “Civil Code”, and a subject question with figures (“how high is the input tax deduction …”) only counts as maths if a calculation is written out or asked for. Measured on 144 examples by Flash that were not looked at before: subject questions right in 40 instead of 33 of 48, code 41 of 48 and general requests 24 of 24 as before. Maths first fell from 17 to 16 of 24; after a correction made afterwards it is 17 again. Seven of the eight subject questions still wrong count as code because of the word “code” or “script” without a recognised area.

**Later:** classify short follow-up questions (“now shorter”) with the previous message; further kinds of task as soon as there are models for them; estimate whether a single model is enough or a team is worthwhile. Measurements for the latter are still missing.

### 3.5 Learned selection as default

Status: **implemented** on 16 Dec 2026 (roadmap step 5 in the [concept](../docs/concept.md#roadmap)). `cooperation.selection: bandit` is the default; `rules` keeps the previous behaviour.

Without feedback, Thompson sampling would draw from Beta(1, 1) for every pattern and choose almost at random (§ 3.2). Therefore the bandit only chooses the pattern of a category once it has evidence there:

1. **Evidence:** the weighted feedback on final results of the category over all patterns (objective 1, user ¼; § 2.2, § 2.6) reaches `cooperation.min_feedback` (default 20, i.e. 20 objective or 80 user ratings).
2. **Below:** the rule pattern `tasks.pattern` applies (`selected_by: rules`), without exploration. If the latency loop or the deadline rule exclude it, or the agents cannot fill it (only one model family), the bandit takes the pattern with the most effort they allow.
3. **Above:** selection as in § 3.2, including exploration.
4. **At once, also without evidence:** casting of creator and verifier by competence profile (§ 3.1), the planner with competence profile (§ 6.3), the latency loop (§ 4.3) and canaries (§ 2.3); they learn from canaries and verifier verdicts, not from feedback on final results.
5. **Cascade as default** follows from it: the bandit chooses `cascade` in a category as soon as it reaches the quality target there at lower cost. There is no separate switch.

Effect on load: canaries are on with the bandit and send up to 5 % extra subtasks (newcomers 20 %) to own and trusted agents; `cooperation.canary_rate: 0` switches them off.

## 4. Controlling the effort

### 4.1 Control loops

| Control loop | Actual value | Target | Manipulated variable |
|---|---|---|---|
| Quality (outer) | filtered success rate per category | `q*`, e.g. 0.9 | effort budget: number of models, review rounds |
| Cascade | error rate of the cheap stage | e.g. ≤ 5 % | confidence threshold `θ` for escalation |
| Latency | p90 response time per category | e.g. 20 s | thinking of verifier, synthesiser and planner, maximum effort (§ 4.3); hedged request after a time limit for the first token (§ 4.4); later parallelism |
| Own load | swarm load on your own hardware | strictest limit of the resource policy | accepted jobs, slots (as in the REM so far) |

### 4.2 Control law and rules

PI controller per category:

```
u_k = u_0 + K_p·e_k + K_i·Σ e_j·Δt,   e_k = q* − q̄_k
```

- **PI instead of PID:** the quality measurement is noisy and comes with dead time.
- **Smoothing:** `q̄` as EWMA (default α = 0.1) over the signals of the category.
- **Dead band:** within ±0.02 around the target, no adjustment is made.
- **Anti-windup:** at the limit (minimum or maximum effort, no peers available), integration stops.
- **Integer manipulated variable:** `u` is mapped to whole numbers of models or review rounds, with hysteresis and a cool-down (default 20 tasks) between two changes.
- **Against oscillations in the network:** small gains, random jitter, multiplicative decrease and additive increase (AIMD).
- The controller can **never overrule the resource policy of other nodes**; "no capacity" is a limit, not a control error.

Targets and controller parameters per category are configurable (`cooperation.targets`). Their calibration is an open question (§ 12).

**Implementation (stage 3):** two of the four loops, each per category, only with `cooperation.selection: bandit`, state in the competence profile (`controls` in `GET /api/profile`):

- **Quality:** the actual value is the success rate of the final results from feedback (objective with full weight, user feedback with ¼), smoothed with α = 0.1. The manipulated variable is a **minimum effort** for the bandit, in levels 0 to 3 (`single` 0; `cascade` and `parallel` 1; `draft_verify_synthesize` 2; `parallel_verify` 3); at level 0 there is no constraint. Gains `K_p` = 2, `K_i` = 0.05, `u_0` = 0; the effort rises from 0.02 below the target and only falls from 0.05 above it, so that no limit cycle arises when no level hits the target exactly. Level changes need a hysteresis of 0.15 and a cool-down of 20 feedbacks. In addition, the controller remembers the success rate per level: it does not step down to a level that recently missed the target, and only probes it again after 1000 feedbacks.
- **Cascade:** the actual value is the error rate of cascades that were not escalated (feedback on the final result), the target `cascade_error` (default 0.05), the manipulated variable `θ` between 0 and 0.95, starting at 0 (criterion 3 off). Gains `K_p` = 0.5, `K_i` = 0.05, dead band ±0.02.
- **Not yet:** AIMD and jitter against oscillations in the network. Simulations with artificial agents of known quality are in `internal/profile/control_test.go`: the quality loop settles at the cheapest level that reaches the target, the cascade loop holds the error rate at 5 % (without `θ`, 11 % in the simulation).

### 4.3 Latency loop

Status: **implemented** on 15 Dec 2026, acceptance below; discussion: [issue #12](https://github.com/rainer-sharp/Ai-Swarms.net/issues/12). The loop keeps the p90 response time of a category at `cooperation.targets.<category>.latency_p90_s`. Without such a target it is off, and nothing changes.

**Measurement (15 Dec 2026):** one node with three models: Qwen3.8 Flash (reasoning model, vLLM on a GPU server), `llama3.1:8b` and `gemma3:4b` (Ollama on a second GPU server). 8 tasks (3 general, 3 code, 2 maths, German and English) with each of the five patterns, two rounds, one request at a time, without streaming; times in seconds from request to final answer.

| Pattern | Median | p90 | Max | Median code | Median general | Median maths |
|---|---|---|---|---|---|---|
| `single` | 3.3 | 16.9 | 17.4 | 5.7 | 2.2 | 2.7 |
| `cascade` | 15.7 | 208.2 | 225.5 | 42.5 | 15.7 | 6.3 |
| `draft_verify_synthesize` | 25.5 | 100.1 | 117.2 | 69.4 | 27.9 | 7.1 |
| `parallel` | 19.0 | 170.1 | 187.1 | 79.7 | 11.7 | 11.5 |
| `parallel_verify` | 24.3 | 163.3 | 273.0 | 128.3 | 18.3 | 11.3 |

| Step | Median | p90 | Output tokens (median) |
|---|---|---|---|
| Flash as creator | 4.4 | 17.5 | 206 |
| Flash as verifier | 12.4 | 52.7 | 432 |
| Flash as synthesiser | 22.7 | 76.6 | 916 (longest: 7,711 tokens, 211 s) |
| `llama3.1:8b` as verifier | 1.2 | 2.9 | 47 |
| `gemma3:4b`, `llama3.1:8b` as creators | 5.2–5.4 | 14.8–17.4 | 155–234 |

- 79 % of the total time was Flash as verifier or synthesiser. Flash produces 37 to 42 tokens per second; most of the output tokens are its thinking.
- The same task with the same pattern took a median of 1.29 times as long in one round as in the other, at most 5 times.
- The cascade escalated in 8 of 16 tasks; then cheap model, verifier and best model run one after another.
- **Flash as verifier with and without thinking**, called directly (`chat_template_kwargs.enable_thinking: false`), the same draft twice each: with thinking 19.9 and 45.3 s (737 and 1,628 tokens), without 0.9 and 0.4 s (28 and 17 tokens), each time with the same verdict `ok`. The draft was correct and easy; how good the verdict is without thinking for flawed drafts was not measured.

**Conclusion:** the response time does not come from waiting for providers, but from the thinking of a reasoning model in the roles verifier and synthesiser and from the number of steps that run one after another. The manipulated variables named in § 4.1 so far, parallelism and fallback timeout, only help against queues and stragglers. The loop therefore first uses thinking and effort; hedging follows later.

**Speed levels** per category, integer, 0 to 5:

| Level | Effect |
|---|---|
| 0 | none |
| 1 | verifier without thinking |
| 2 | in addition synthesiser and planner without thinking |
| 3 | maximum effort 2 (no `parallel_verify`) |
| 4 | maximum effort 1 (`single`, `cascade`, `parallel`) |
| 5 | only `single` |

Rules:

1. **Actual value:** the time from request to final answer of every own task of the category, also without feedback; p90 of the tasks since the last change of level, at most the last 50. The loop acts from 10 tasks on; after a change the window starts anew, so that it shows the new level and not the old one. Not counted: tasks with tools (their duration depends on the application's loop), `decompose`, asynchronous jobs and canaries, which have deadlines of their own.
2. **Control law:** PI as in § 4.2 on the relative error `e = (p90 − target) / target`. The level rises when p90 is above the target and falls only when p90 is below 0.7 times the target, so that it does not swing between two levels. Hysteresis 0.15, cool-down 10 tasks between two changes, anti-windup at 0 and 5, `K_p` = 1, `K_i` = 0.1. The node remembers the last p90 per level: it does not step down to a level that was above the target in the last 200 tasks; after that it tries it again for at least 10 tasks.
3. **Quality comes first:** the minimum effort of the quality loop always wins over the maximum effort of levels 3 to 5; of these levels, only the thinking part then applies. The node keeps the success rate per speed level from feedback, decaying so that about the last 50 count. A level counts as missed only if, from 10 feedbacks on, even the upper bound of the one-sided 95 % interval lies below `q*` − 0.02; the loop then leaves it and does not enter it for the next 1000 feedbacks, even if the response time stays above the target. (A plain moving average blocked levels with 95 % success in the simulation, because it dropped by chance.)
4. **Deadline of the request:** independently of the loop, the bandit drops patterns whose measured p90 in this category (the last 50 tasks with this pattern, from 10 on) is longer than the time left until the deadline of the request, as long as another pattern remains.
5. **Without thinking** is a request to the provider, new optional field `limits.thinking: "off"`. The provider translates it for its backend: vLLM and llama.cpp `chat_template_kwargs.enable_thinking: false`; gpt-oss `reasoning_effort: low`. Through Ollama's OpenAI API, neither `think: false` nor `reasoning_effort: none` switched off thinking for Qwen3-VL ([OCR](ocr.md) § 7); such backends simply stay slower. Providers of older versions ignore the field. Creators always think as usual: their answer is the result.
6. **Hard limits stay:** the loop changes neither privacy class nor casting rules and never overrides the resource policy of other nodes. Every level reduces load, none adds any.
7. **Switching on:** only with `cooperation.selection: bandit` and a `latency_p90_s` for the category; `quality` may then be left out (default).
8. **Visible:** state in `GET /api/profile` (`controls.<category>.latency` with `level`, `p90`, `window`, `levels`); the answer names the level in `speed_level`, steps without thinking carry `thinking: "off"` in `steps[]`, and the thinking section says so.

**Later:** hedging of slow steps after a delay set by the loop, for networks with queues (extra load at most 10 %, only free agents); for providers that stay silent there is the hedged request (§ 4.4); the number of models in `parallel`; time to the first visible text for streamed answers.

**Acceptance: met on 15 Dec 2026**, except for the number of changes of level at the start of the general measurement window. Setup as in the measurement above, with `cooperation.selection: bandit` and the targets general 20 s and code 60 s; 400 tasks one after another, without feedback (the bandit therefore chose patterns freely within the limits).

| Requirement | Result |
|---|---|
| Simulation: lowest sufficient level, quality first, at most one change per 50 tasks once settled, deadline rule; thinking only for verifier, synthesiser and planner; the field reaches the provider's backend | `internal/profile/latency_test.go` (five seeds), `internal/orchestrator/latency_test.go`, `internal/node/latency_test.go`, `internal/backend/thinking_test.go` |
| General, p90 of tasks 51–150 at most 20 % above 20 s | **21.1 s** (level 0 in the start-up: 43.5 s); the loop went up level by level to 5 (only `single`), median 5.1 s |
| Code, p90 of tasks 51–150 at most 20 % above 60 s | **42.1 s** (level 0: 97 s), settled at level 2, median 18.1 s |
| At most one change of level per 50 tasks | code: none in 125 tasks. General: **3 in tasks 51–150** (the last step up to 5 at task 55, then a probe of level 4 and back); after that none in 75 tasks |
| Quality without thinking | Flash as verifier on 16 drafts, 8 of them with known flaws (wrong start value, wrong loop bound, `set` loses the order, `MAX` instead of `SUM`, factually wrong explanations): without thinking 8 of 8 flaws found and 7 of 8 correct drafts accepted, median 1.5 s; with thinking 8 of 8 and 4 of 8, median 7.0 s. Few cases; no loss visible |
| Errors | none of the 400 tasks failed; Flash as verifier or synthesiser without thinking 4.3 s in the median (158 steps), with thinking 36.7 s (23 steps) |

**Limits found:**

- **Creators always think.** At level 5 only `single` is left, and the reasoning model still thinks as creator: one escalated creator took 235 s on its own. The general target was therefore only just reached; a lower target cannot be reached with this model.
- **Bare `code` counted as general:** the router names the skill `code` without a language when it recognises none (SQL, Bash, Go in the measurement); such tasks counted for the general category. Fixed with the acceptance: `code` and `code.*` count as code, also for bandit and quality loop.

**Acceptance criteria** (as drafted):

- **Simulation** with artificial agents of known duration and quality (as `internal/profile/control_test.go`): the loop settles at the lowest level that reaches the target; it never goes below the quality target; at most one change of level per 50 tasks once settled; the deadline rule.
- **Hardware**, setup as in the measurement, targets general 20 s and code 60 s: after 50 tasks per category, p90 over the next 100 tasks at most 20 % above the target, at most one change of level per 50 tasks; canaries and verifier verdicts on drafts with known flaws show whether the quality holds without thinking.

**Open questions:**

1. Instead of switching off thinking: cast the fastest suitable verifier of another family? `llama3.1:8b` took 1.2 s as verifier; whether its verdicts are as good, the verifier rating (§ 2.2) shows.
2. For streamed answers the user sees the thinking section at once; is the time to the first visible text the better actual value there?
3. Default targets per category, or no default and the loop only on request?

### 4.4 Hedged request

Status: **implemented** on 16 Dec 2026, acceptance below; discussion: [issue #13](https://github.com/rainer-sharp/Ai-Swarms.net/issues/13).

A provider that has accepted a subtask but stays silent, because it has to load its model first or because the laptop it runs on went to sleep, would otherwise hold up the step until the deadline of the task (`tasks.deadline_s`), and with it every later step of the pattern. Failover (protocol § 5) only covers providers that refuse, cannot be reached, lose the connection or report an error.

Rules:

1. **Sign of life:** for chat steps the coordinator always asks the provider for progress (`stream`, [protocol](protocol-v0.1.md) § 4.2), also when the application does not stream. The first text of the answer or of the model's thinking counts as the first token, so that a reasoning model is not taken for a silent one. A provider that sends no progress (older version, backend without streaming) gives its first sign of life with the result.
2. **Time limit:** as long as fewer than 5 measurements exist for the agent, `tasks.first_token_timeout_s` (default 20 s; 0 switches hedged requests off). After that, 3 × the p90 of its last 20 times to the first token, at least 15 s; the measurements are stored in the competence profile (§ 2) and survive a restart; those of an agent that was not measured for 30 days are dropped at the start, because its model, server or computer may have changed. Always at most half the time left until the deadline; below 0.1 s there is no hedged request.
3. **Hedged request:** if no first token has arrived by then, the coordinator sends the same subtask to the next candidate in its list. The first attempt with text wins, the other is cancelled with `TASK_CANCEL`. If the winner fails afterwards, the coordinator continues with the remaining candidates as before. At most one hedged request per step.
4. **Same rules:** the hedged request only goes to candidates that may take the step anyway (privacy class, trust, minimisation and pseudonymisation with `reduced`). The application only sees the text of the winner.
5. **Costs:** the hedged request takes no extra place in `max_subtasks`. The cancelled attempt gets no receipt and no credit; it appears in `steps[]` with `status: "cancelled"` and counts in the competence profile neither as success nor as failure.
6. **Not for** steps with tools (a pure tool call sends no text before the result and would look silent), transcription, image generation, embeddings, reranking, OCR and speech output (their parts have spare copies of their own).
7. **Visible:** the log names `kein erstes token, ersatzanfrage` and `ersatzanfrage: anderer versuch schneller, abgebrochen`; in a streamed answer the heading of the step names the hedged request.

**Acceptance criteria:**

- Unit tests (`internal/orchestrator/hedge_test.go`): the hedged request starts after the time limit, the faster attempt wins, the other is cancelled, the budget is not charged; none when the first answer is fast, with `first_token_timeout_s: 0` or with tools; a provider without progress counts with its result; streamed, the application only sees the winner; if the winner fails, the next candidate follows. Time limit from measurements and deadline.
- Network test (`internal/node/hedge_test.go`): three nodes, one provider accepts and stays silent; the answer comes from the other after the time limit, only it gets a receipt.
- **Hardware:** two providers, one with the model unloaded; a step that lands on the cold provider finishes within time limit plus warm answer time instead of load time.

**Acceptance: met on 16 Dec 2026.** Three test nodes on one machine, the coordinator without models of its own; provider 1 with `llama3.1:8b`, provider 2 with `gemma3:4b`, both in Ollama on a GPU server; pattern `single` with both agents allowed, provider 1 as first candidate. Before each run, `llama3.1:8b` was unloaded (`keep_alive: 0`); `gemma3:4b` stayed loaded.

| Case | Without hedged request | With hedged request |
|---|---|---|
| Model unloaded, time limit 1 s | 3.1–3.2 s (2 runs; loading took about 3 s) | **1.1–1.2 s** (4 runs) |
| Model unloaded, time limit 3 s | as above | 3.1–3.2 s (2 of 3 runs), 7.1 s in the first, in which the warm provider itself took 4.1 s; no gain, because loading took as long as the time limit |
| Provider frozen (`SIGSTOP`, like a laptop gone to sleep), time limit 1 s | **36.1 s** until the connection counted as lost, then the other provider | **1.1 s** (2 runs) |
| Both models loaded | – | no hedged request, 0.1–0.3 s (3 runs) |
| Streamed request | – | the application only received the text of the winner; the cancelled attempt is in `steps[]` as `cancelled` |

**Findings:**

- Ollama keeps loading the model after the cancellation, so the next request finds it loaded.
- A frozen provider without hedged requests held up the step for 36 s, not until the deadline: then the connection counted as lost. With the first default of 60 s for `first_token_timeout_s`, that case would not have been caught by the hedged request but by the connection loss; the default is therefore 20 s. A warm model usually sent its first token in less than 2 s.
- `gemma3:4b` took 11.8 s to load the first time, from disk; `llama3.1:8b` came from the page cache in about 3 s. How long a cold start takes therefore depends on whether the model file is still cached.

**Open questions:** should a provider report a cheap status "loading", so that the coordinator can tell a cold start from a stalled node? Announcing loaded models: § 4.5.

### 4.5 Preferring loaded models

Status: **implemented** (`internal/backend/loaded.go`, `internal/node/loaded.go`, `internal/orchestrator/loaded.go`), hardware test passed on 2026-12-27; discussion: [issue #13](https://github.com/rainer-sharp/Ai-Swarms.net/issues/13).

The hedged request (§ 4.4) only helps after its time limit, usually 15 to 20 s. If the coordinator knows beforehand that one provider has the model loaded and another does not, it can ask the right one straight away.

**Principle:** quality first. Whether a model is loaded decides only between providers of the **same model**, where the answer is equally good. It never makes a weaker model overtake a better one; otherwise the model that happens to be loaded would be chosen again and again, stay loaded because of that, and the others would never get a chance to be measured.

Rules:

1. **Announcement:** new optional field `loaded` in `AgentInfo` ([protocol](protocol-v0.1.md) § 4.1): `true` loaded, `false` not loaded, missing = unknown. Older nodes ignore it and count as unknown.
2. **Only to trusted peers:** whether a model is loaded shows whether the computer was used in the last few minutes, and so whether somebody is at home. Strangers in the open network get the announcement without the field.
3. **Source at the provider:** the node asks its server when an announcement is fetched, at most every 10 s, with a time limit of 1 s; an own request asks its own servers in the same way before it starts and does not wait once it is cancelled. A server that knows none of these requests is asked again after 10 minutes. The requests do not load a model.

   | Server | Request | Loaded |
   |---|---|---|
   | any, with `preloaded: true` | none | always |
   | Ollama | `GET /api/ps` | the model is listed and stays loaded for at least another 60 s (`expires_at`) |
   | llama.cpp as router | `GET /models` | `status.value` is `loaded` |
   | vLLM | `GET /v1/models` | the model is listed with `owned_by: vllm` |
   | others, or no answer | – | unknown |

   After each task the state is asked again, because the task may have loaded a model and displaced another.
4. **Order:** the candidates are sorted as before (suitability, load, profile). Then, among agents of the same model with the same suitability that are not busy, loaded ones move ahead of unknown ones, and unknown ones ahead of those not loaded. They only swap places among each other; the places of other models stay. For planner and synthesis, own models count as better suited, as before, so an own model that is not loaded stays ahead of a loaded one elsewhere. This is a second pass and not another criterion of the sorting, because "only within the same model" is not a consistent order over all agents.
5. **Own observation:** announcements are up to a minute old. An agent that has just sent a first token counts as loaded until its next announcement.
6. **Hedged request:** it goes to the first remaining candidate that is neither reported as not loaded nor busy, also of another model, and only if there is none to the next one as before. A copy to a second provider that has to load as well would gain nothing.
7. **Not binding:** `loaded` is a self-report. A provider that lies gets more tasks of this model, but no better rating; if it stays silent, the hedged request takes over.
8. **Visible:** `loaded` per agent in `GET /api/status`.

**Not included:** loading models in advance, moving tasks to keep a model loaded, and the parts of embeddings, reranking, OCR and speech output, which are distributed separately.

**Acceptance criteria:**

- Unit tests: each source with recorded answers of the servers, including a model name without `:latest`, an unload time that is about to pass, and a server that does not answer; the order of rule 4 with two models and four providers, a busy loaded provider stays behind; the choice of rule 6; strangers get no `loaded`.
- Network test: an older node without the field and a new one work together.
- Hardware: two providers with the same model in Ollama, one of them unloaded. Of 20 requests, none goes to the unloaded provider while the loaded one is free; the median time to the first token is at most 0.2 s above that of the loaded provider alone.

**Hardware test (2026-12-27):** coordinator without a model of its own, provider A with Ollama on a computer with a GPU, provider B with Ollama on a computer without one, both with `gemma3:4b`; pattern `single`, answers of at most 12 tokens.

| Run | Requests to A / B | Time to the first token, median | longest |
|---|---|---|---|
| only A, loaded | 20 / – | 0.053 s | 0.07 s |
| A loaded, B not | 20 / 0 | 0.052 s | 0.07 s |
| the same with a coordinator of version 0.25.0 | 4 / 4 | 0.179 s | 3.40 s |
| B loaded, A not | 0 / 8 | 0.293 s | 0.30 s |

Both criteria are met; in the runs with the new coordinator, the model that was not loaded stayed unloaded. The last row shows the price of the rule: a slower computer that has the model loaded goes ahead of a faster one that has not. Not tested on hardware: the llama.cpp router and vLLM as the server of a provider, and the choice of a hedged request.

**Open questions:**

1. **Different models:** should a loaded model win against one that is not loaded if both are rated almost equally? Proposal: not in the first version; first measure how often hedged requests occur because of loading.
2. **Strangers:** should providers in the open network with `preloaded: true` announce `loaded` to everyone? It says nothing about usage there. Proposal: later, if needed.
3. **LM Studio** and other servers with a request of their own: add when somebody uses them.

## 5. Pattern: cascade

New pattern `cascade`: first a cheap model solves the task (lowest expected cost with a sufficient rating). If the result is uncertain, the coordinator escalates to the best available model. "Uncertain" means, in this order:

1. a verifier of another family reports flaws, or
2. for `reasoning.math`, the result computed by the verifier itself deviates, or
3. the self-declared `confidence` is below `θ` (weakest criterion, only in combination).

`θ` is set by the cascade controller (§ 4.1). According to the concept, the cascade is the future default for most requests, because it only uses effort where it is needed.

**Implementation (stage 2):** available as the pattern `cascade` (model name `swarmainet/cascade`, or chosen by the bandit). Stage 1 is the candidate with the best matching skill, without a measured rating below 1650 (about 75 % success), with the lowest `strength` as an approximation of lower cost. If the verifier of another family reports flaws (in maths only with a deviating result), the best other model by measured rating, otherwise by `strength`, solves the task anew; the answer then carries `escalated: true`. **Stage 3** adds criterion 3: if the verifier reports `ok` with a `confidence` below `θ`, the coordinator escalates as well and says so in the thinking phase. The criterion uses the verifier's confidence, so it only applies in combination with the review; a missing confidence (0) does not count as uncertain.

## 6. Pattern: decompose and distribute (task graph)

### 6.1 Graph

For multi-part tasks, a **planner** (preferably local, because it sees the whole picture) creates a directed acyclic graph of subtasks:

```json
{
  "nodes": [
    { "id": "a", "skill": "code.python", "prompt": "…", "deps": [] },
    { "id": "b", "skill": "code.review", "prompt": "…", "deps": ["a"] },
    { "id": "c", "skill": "general",     "prompt": "…", "deps": ["a", "b"] }
  ],
  "synthesis": "…"
}
```

- The coordinator checks the graph: acyclic, at most `max_subtasks` nodes, only known skills, prompts within the size limit. Invalid graphs fall back to a simpler recipe.
- Subtasks without open dependencies run in parallel, each with its own recipe chosen by the bandit.
- Results of predecessors go into the prompts of successors as **data**, in delimiters as before (privacy classes rule 5).
- All subtasks share the budget of the task (tokens, deadline, subtasks) and inherit privacy class and delegation depth.
- A **synthesiser** (preferably local) merges the results at the end.

### 6.2 Errors

If a subtask fails after the usual fallback attempts, its successors are not executed. The synthesiser receives what is available and names the gap under `limitations`.

**Implementation (stage 4):** pattern `decompose`, only on explicit request (model name `swarmainet/decompose` or `tasks.pattern: decompose`). The bandit does not choose it yet, because its benefit is unmeasured.

- **Planner:** chosen like the synthesiser (own models first, skill `general`, then by `strength`, not rotating by load like specialists), not by the best specialist skill, because it sees the whole conversation. It receives the skills of the admitted agents. If decomposing does not pay off, it returns exactly one subtask, and the task runs without decomposition with the pattern from `tasks.pattern` (`draft_verify_synthesize` if that is `decompose` itself).
- **Checks:** unique ids (unusual characters or more than 16 characters are replaced), known predecessors, no cycles, prompts up to 8 KiB; unknown skills become `general`, because small models invent skills. At most 6 subtasks and at most (`max_subtasks` − 2) / 2: planner and synthesis cost one subtask each, a subtask with review about two. An invalid plan or a failed planner leads to the answer without decomposition, with a note under `limitations`.
- **Execution:** in waves, all subtasks whose predecessors are done run in parallel. Each runs as a sub-task with its own pattern (bandit for the skill of the subtask, otherwise the rule pattern); all share budget, deadline and privacy class. A subtask receives its prompt and the results of its predecessors in `<ergebnis>` delimiters as a single user message. With `reduced`, it is pseudonymised for foreign agents on its own; no shortening is needed, because the prompt is already self-contained.
- **Images:** a vision model (the strongest own one) first describes the content of the images as text: visible text verbatim, numbers with labels, tables, every value of a chart. The images are then replaced by this text (in `<bildinhalt>` delimiters, as data), and planner, subtasks and synthesis work without images, so that specialists without vision can use the values.
- **Image generation:** if an admitted agent offers `image.generate`, the planner may create a subtask with this skill; its prompt is only the image description. It runs as an image request at an image model (with `reduced` in the trusted circle). The synthesis gets a placeholder (“Bild 1”), and the coordinator appends the images to the answer as Markdown images with data URLs, so that chat clients show them; lines in code blocks that refer to an image (“Bild 1”) are removed from the collected answer, because small synthesis models otherwise put the placeholder into code. Images are not part of a checkpoint; after a takeover, such subtasks run again.
- **Not decomposed:** requests with tools.
- **Synthesis:** the synthesiser is told to take over code from the results completely and unchanged. If a definition (or, without one, the first line) of a code block from a subtask is missing in the synthesis anyway, the coordinator appends the block unchanged and notes it under `limitations`; small synthesis models like to replace code with a description.
- **Structured output:** wherever a subtask expects JSON (plan, verdict, shortening, name recognition), the node also sends the schema to its backend as `response_format`, so that Ollama, vLLM and llama.cpp enforce valid JSON; the skills of the plan are a fixed choice in the schema. A backend that rejects `response_format` (400 or 422) gets the request again without it and from then on only the hint in the prompt.
- **Answer:** `graph` lists the subtasks (`id`, `skill`, `deps`, `pattern`, `status` `ok`, `failed` or `skipped`; without texts). Steps carry `node` and `skill`, so that the competence profile rates them in the skill of the subtask and a verifier only judges steps of its own subtask.

Tested on hardware with one model (Qwen3.8 via vLLM): the planner split a three-part request into code, review of the code and an explanation, and left a simple question undivided. Not yet: selection by the bandit, nested decomposition, mixed modalities.

### 6.3 Planner with competence profile

**Reason:** the competence profile (§ 2) measures how good every agent is at every skill, but decomposition hardly used it:

- The planner saw only the names of the skills. It did not know whether the specialist for `code.python` is better than itself, and handed parts to weaker models too.
- In casting, an agent that claims a skill always came before a generalist. The rating only decided among equally suited agents (§ 3.2). So a claim counted for more than a measurement.

According to the measurements so far, decomposing pays off when the coordinator lacks an ability. For pure text tasks it cost time without better quality ([status](../docs/status.md)). The planner therefore should only hand over what another model has been proven to do better, or what it cannot do itself.

**Rules (implemented, with `cooperation.selection: bandit`):**

1. **The yardstick** is the model that the planner step asks first (strongest own one, § 6.2). For every skill, the coordinator compares it with the admitted agents:

   | Level | Condition |
   |---|---|
   | `missing` | the yardstick does not have the skill (today `image.generate`) |
   | `better` | another agent is reliably better: its `r − RD` is above `r + RD` of the yardstick |
   | `not_better` | the yardstick and all agents that claim the skill are measured, and none is reliably better |
   | `unknown` | everything else, i.e. too little data |

   An agent counts as measured from three games in the skill. If they are missing, the most frequently measured skill of the same domain counts (`code.python` for `code`); for subject areas never a sibling (`domain.medicine` for `domain.finance`, [subject areas](domains.md) § 2). `strength` does not count, because it is a claim.
2. **The planner learns nothing from the profile.** As before, it sees only the names of the skills. The draft wanted to tell it the levels; the test below speaks against that. So nothing from the local profile (§ 9) reaches a foreign planner either.
3. **Check by the coordinator:** if every subtask has the skill `general` or the level `not_better`, decomposing gains nothing. The task then runs without it, with a note in the thinking phase.
4. **Combining:** if only some parts are worth handing over, the coordinator combines the others into one subtask. If they all have the same skill, it is kept, otherwise `general` applies. If this would create a cycle or exceed 8 KiB, the plan stays as it is.
5. **Casting:** an agent measured as reliably better comes before one that merely claims the skill; the condition is the same as for `better`. This applies to creators in every pattern, not only to decomposition. Without data, today's order stays. Skills a model must have (`image.generate`, `audio.transcribe`) are excluded, and so is the cascade, which deliberately starts with a cheap model (§ 5).
6. **Limit:** the planner gets at most half of the remaining time of the task and at most 16,384 output tokens, or fewer if `tasks.max_tokens` (default 8,192) or the request says so. The draft had a smaller limit for models without a thinking phase, but the node does not know which models have one. Without a usable plan, the task runs without decomposition. This limit applies with `rules` too.
7. **Visible:** `graph[]` names the level of every subtask in `fit`.
8. **Data for generalists:** a generalist also gets canaries (§ 2.3) in calculation and Python code if another agent claims these skills. Otherwise it would hardly ever be measured there, because the specialist gets the tasks, and the level would stay `unknown`.
9. **Switching on:** with `cooperation.selection: bandit`, without a switch of its own. `decompose` still runs only on request.

**Why the planner does not see the levels (13 Dec 2026):** in a preliminary test with twelve requests of our own, Qwen3.8 Flash followed them, `llama3.1:8b` did not. That is why checking and combining by the coordinator were added, and they made the levels in the instruction superfluous. Compared on the same 48 requests, written by Flash, both times with the coordinator:

| Instruction | Flash: matching plans | Flash: output tokens, median / P90 / maximum | `llama3.1:8b`: matching plans |
|---|---|---|---|
| with levels | 44/48 | 591 / 1,998 / 6,141 | 18/48 |
| **without levels** | **44/48** | **478 / 1,354 / 2,808** | **27/48** |

The four deviations of Flash concerned the same requests in both cases. They already contained the requested function in finished form, and Flash planned only the calculation.

**Acceptance: met on 13 Dec 2026.** “Matching” means: after checking and combining, exactly those parts are handed over that are missing or that another model does better, and the rest stays in at most one subtask.

| Requirement | Result |
|---|---|
| With `selection: rules`, planner and casting do not change | existing tests passed; new are only the limit (point 6) and the replacement of unusual ids |
| Simulation: after learning, at least 90 % with the better agent | 100 % in all ten runs (`TestLearnedCasting`), signal from canaries only |
| Strong planner: at least 95 % matching decisions on at least 40 new requests | Flash 48/48 |
| Small planner: no useless decomposition is left | `llama3.1:8b` 0; 26/48 were matching |
| The team with Flash still solves the six tasks with an image | 6/6, all 18 parts correct |

Flash wrote the 48 requests of the acceptance after the rules were fixed; unlike in the comparison before, they were not allowed to contain a finished function. For the six tasks, the specialists were preset as weaker in the profile. Flash therefore handed over only the image and solved code and calculation itself in one step, with four instead of six steps per task. This did not make it faster: 135 s in the median instead of 104 s in the [first run](../bench/report-mix-gen.md), with only one run and a different load on the server.

**Conclusion:** a strong planner is still necessary. The coordinator prevents useless decompositions, but it cannot recognise parts that a small planner assigns to the wrong skill.

**Limits:** ratings of different agents come from different tasks. An agent that only got easy ones looks too good; the distance by both uncertainties softens this but does not remove it. If the coordinator combines code and a calculation into `general`, the profile learns nothing about `code` or `reasoning.math` from it. If several parts are independent and several equally good models are free, decomposing could save time despite point 4; that belongs to the latency loop (§ 4).

## 7. Lease coordinator

### 7.1 Purpose

Today, the node whose gateway receives the request coordinates, and the result goes back to the caller synchronously. If it fails, the task is lost. That is acceptable for short requests, but not for long tasks (task graph, many reviews) or for nodes without their own models that want to hand off coordination, like the notebook in the hardware test.

Phase 3 therefore introduces **asynchronous tasks** and a **lease**.

### 7.2 Flow

1. The requester sends the task to a **coordinator** (itself or a trusted peer that offers coordination) and receives a **job ID**.
2. The coordinator holds a **lease** with an expiry time (default 60 s) and renews it as long as it is working.
3. It stores **checkpoints**: graph, completed partial results, consumed budget. They go to exactly one **substitute coordinator**, named by the requester or chosen by the coordinator among the trusted peers. The checkpoint contains prompts and partial results; the substitute MUST therefore satisfy the same privacy class as the task (`trusted` only to trusted peers, `local` never).
4. If the lease expires without being renewed, **the substitute takes over**: it increments the lease epoch, continues at the last checkpoint and renews the lease itself.
5. The requester queries the result via the job ID, at the coordinator or at the substitute.

### 7.3 Duplicate execution

- Every lease has an **epoch**. Subtasks carry it in the payload; providers refuse subtasks of an older epoch as soon as they have seen a newer one.
- Subtasks are idempotent over `(task_id, subtask_id)`; partial results already acknowledged are not requested again (receipts are already idempotent, protocol § 4.4).
- A coordinator that returns after an interruption and sees a newer epoch aborts (`TASK_CANCEL` to its open subtasks).

### 7.4 Implementation (stage 5)

Implemented: asynchronous tasks, coordinated by your own node or by a trusted peer, with an optional substitute coordinator that takes over after a failure (steps 1 to 5 of § 7.2, epoch from § 7.3).

- **Gateway:** `POST /v1/jobs` accepts a request in the format of the chat API and responds immediately with 202 and the job ID. `GET /v1/jobs/{id}` returns status (`running`, `done`, `failed`, `canceled`) and, when done, the answer in the format of the chat API under `result`; `GET /v1/jobs` lists the own jobs. `DELETE /v1/jobs/{id}` cancels a running job, also at the coordinator, and deletes a finished one. The header `X-SwarmAiNet-Coordinator: <peer-id>` names the coordinating peer; without it, your own node coordinates.
- **Protocol `/swarmainet/job/0.1`:** one message per stream and one answer. `JOB_SUBMIT` (`job_id`, `request`: messages, pattern, privacy class, skill, `domain` (optional, [subject areas](domains.md) § 3; older nodes ignore it), agents, tools, `max_tokens`, `max_subtasks`, `deadline`, `pseudonymize_terms`, `trace`), `JOB_STATUS` (query with `job_id`) and `JOB_CANCEL`; the coordinator answers with `JOB_STATUS` while the job runs and with `JOB_RESULT` (`status`, `error`, `content`, `tool_calls`, `answer`: the metadata of the answer) once it is finished. A refusal comes as `JOB_STATUS` with `status: rejected` and the reason.
- **Who coordinates for whom:** only for peers it trusts, and only with `cooperation.coordinate_for_others: true`; the requester only sends to peers it trusts. The coordinator sees the task in plain text and applies the privacy class from **its own** view: `trusted` then means its trusted circle. In a private network both are the same; with `trusted_peers` they can differ, so only choose coordinators whose trusted circle you accept. `local` never leaves the node. Each requester only sees its own jobs.
- **Limits:** at most 4 jobs for others at the same time, 2 per peer. Deadline `tasks.job_deadline_s` (default one hour); the coordinator also caps the requester's deadline to its own.
- **Storage:** `jobs.json` in the data directory (permissions 0600, contains answers). Finished jobs stay retrievable for 24 hours, at most 200. A job without substitute that the node itself was coordinating when it stopped counts as failed after the restart; a coordinator that no longer knows a job reports it as unknown, and the requester marks it as failed.
- **Substitute coordinator, opt-in per job:** the header `X-SwarmAiNet-Substitute` names a peer or `auto` (the coordinator chooses among the peers it trusts, not the requester). Without it, there is no substitute, because a checkpoint contains the task in plain text. The substitute needs `coordinate_for_others` and MUST trust the requester, otherwise it refuses (the requester could not fetch the result there). It holds at most 8 checkpoints; `local` never gets one.
- **Protocol `/swarmainet/lease/0.1`:** `LEASE_CHECKPOINT` (job ID, requester, epoch, expiry, the task as in `JOB_SUBMIT`, for `decompose` plan and results of finished subtasks), `LEASE_RENEW` (new expiry) and `LEASE_RESULT` (the final status; the substitute then drops task and partial results, keeps the result for 24 hours and no longer takes over); the substitute answers with `LEASE_ACK` (`ok`, `taken_over`, `epoch`). The lease lasts 60 s, the coordinator renews it every 20 s and sends a new checkpoint instead when there is one; the substitute checks every 5 s. If the substitute is not reachable, the coordinator tries another one (with `auto`) or the same one again.
- **Takeover:** if the lease expires, the substitute increments the epoch and runs the task itself, for `decompose` from the plan of the checkpoint without the finished subtasks; other patterns start anew. Every subtask of a job with a substitute carries `job: {id, epoch}`; a provider refuses subtasks of an older epoch once it has seen a newer one (`veraltete lease-epoche`, "stale lease epoch"). A coordinator that is still running learns of the takeover at its next renewal, aborts and from then on refers requests to the substitute. Until then, both may work in parallel; the epoch only stops subtasks at providers that have already seen the new one, the coordinator's own models are not affected. After a takeover there is no further substitute.
- **Requester:** it learns the substitute from the coordinator's answers (`substitute`) and asks there when the coordinator does not answer or no longer knows the job. A node that is shut down does not report a result to the substitute, so that it takes over; after the restart, its own jobs refer to the substitute.
- **Not implemented:** idempotence over `(task_id, subtask_id)` (§ 7.3); unfinished subtasks run again at the substitute. Finer checkpoints than per subtask of `decompose`.

## 8. Protocol and interfaces

New messages and fields (versioning as before: new optional payload fields are compatible):

| Message / field | Purpose |
|---|---|
| `TASK_BID` (so far "from phase 3") | optional bid before acceptance: free capacity, expected runtime; the coordinator can ask several providers and take the cheapest |
| `VERIFY_REQUEST` (so far "from phase 3") | separate message for reviews instead of `TASK_PROPOSE` with `role: verifier` |
| Protocol `/swarmainet/job/0.1` | asynchronous tasks: `JOB_SUBMIT`, `JOB_STATUS`, `JOB_RESULT`, `JOB_CANCEL` (implemented, § 7.4) |
| Protocol `/swarmainet/lease/0.1` | `LEASE_CHECKPOINT`, `LEASE_RENEW`, `LEASE_RESULT` (coordinator → substitute), `LEASE_ACK` (implemented, § 7.4) |
| `ProposePayload.job` | `{id, epoch}`: job and lease epoch of a subtask (§ 7.3, implemented) |
| `limits.thinking` | `"off"`: answer without thinking, for verifier, synthesiser and planner on speed levels 1 and 2 (§ 4.3, implemented) |
| `TRUST_ATTESTATION` | still deferred (§ 2.4) |

Gateway:

- `POST /v1/feedback` with `{ "task_id": …, "good": true|false, "objective": false, "step": <index> }`: feedback on a task of your own. Without `objective` it is user feedback (§ 2.2, rank 4, weight ¼), with `objective: true` a checked result (rank 1, full weight), as sent by `swarmainet bench run`. `step` refers to an entry in `steps[]` of the answer; without it, the final result counts. The task must be among the last 1024 of this node; each step accepts one feedback. Responses: 204, 404 (unknown task), 409 (already given), 400 (invalid step, e.g. a verifier). Implemented in stage 1.
- With `cooperation.selection: bandit`, the model name `swarmainet` selects via the bandit (implemented in stage 2); `swarmainet/<pattern>` still forces a pattern.
- `GET /api/profile`: competence profile and controller state per category (diagnostics, "control stability" in the measurement plan). Stage 1 shows the profile: rating per agent and skill (`r`, `rd`, `sigma`, `games`) and verifier statistics (`hit`, `false_alarm`, `correct_ok`, `miss`); stage 2 adds the bandit statistics per category and pattern (`recipes`: `alpha`, `beta`, `tasks`, `tokens`); stage 3 the controllers (`controls`: per category `quality` with `level` and `levels`, `cascade` with `θ` in `output`). `first_token` shows the measured times to the first token per agent (§ 4.4: `samples`, `p90` in seconds from 5 measurements on, `at`).

Configuration (draft; implemented so far: `selection`, `exploration`, `min_feedback`, `targets` with `quality`, `latency_p90_s` and `cascade_error` per category, `coordinate_for_others`, `feedback`):

```yaml
cooperation:
  selection: bandit              # bandit (default) | rules (previous behaviour)
  min_feedback: 20               # weighted feedback per category before the bandit chooses the pattern (§ 3.5)
  exploration: 0.05
  targets:                       # targets per category
    code:  { quality: 0.9, latency_p90_s: 60 }
    math:  { quality: 0.95 }
    general: { quality: 0.85, latency_p90_s: 20, cascade_error: 0.05 }
  canary_share: 0.05
  coordinate_for_others: false   # offer coordination for trusted peers (§ 7)
feedback:                        # signals from everyday use (§ 2.6)
  regenerate: true               # the same conversation again within 10 min: previous answer counts as bad
  openwebui:                     # read ratings from Open WebUI (optional)
    url: http://127.0.0.1:3000
    api_key_file: ~/.swarmainet/openwebui.key   # API key of an admin account
```

## 9. Privacy

- Profiles, recipe statistics and controller state are local and contain no prompts, only categories, agents and result signals.
- Checkpoints of a task (§ 7) contain prompts and partial results and are subject to the privacy class of the task.
- Asynchronous tasks (§ 7.4): the coordinator sees the task in plain text and keeps the answer for 24 hours in `jobs.json` (0600); the requester keeps its own jobs there as well. A substitute holds checkpoints only in memory and drops task and partial results as soon as the result arrives.
- Canaries are public tasks without any relation to user data.

## 10. Gate and measurement

The gate is the core hypothesis (measurement plan). It is tested with the experiment stages of the measurement plan:

| Stage | Contents | Precondition |
|---|---|---|
| 1–2 | single models and fixed patterns | benchmark round 1 (done, ceiling effect) |
| 3 | bandit and PI controller against fixed patterns and against the best single model with self-consistency at equal budget | implementation of § 2–5, harder tasks, **at least three different model families without model switching** |
| 4 | several coordinators, failure of a coordinator, simulated manipulated ratings (an agent deliberately delivers bad results or false alarms) | implementation of § 6–7 |

Metrics in addition to the measurement plan: convergence of the bandit (how many tasks until a stable choice), control stability (oscillation of the effort), share of exploration, time to detect a manipulating agent.

**Manipulation tests (simulation, stage 6):** artificial agents, casting by profile, canaries at 5 % (newcomers 20 %) as the only objective signal, five seeds of 1,500 tasks each (`internal/profile/manipulation_test.go`). A creator that claims `strength` 9 but is right only 10 % of the time was detected after 6 to 85 tasks – from then on it got at most 10 % of the tasks in every window of 50 – and got 15 to 42 of 1,500 tasks in total. A verifier that claims `strength` 9 but always reports `issues` never became trusted, so its verdicts never moved a rating; as verifier it was pushed back after 82 to 495 tasks. The first version of the rule (60 % plain hit rate) let such a verifier become trusted by chance; hence the balanced hit rate (§ 2.2).

**Canaries on hardware (2 Dec 2026):** 80 tasks with five real models (Qwen3.8 Flash on vLLM, four small models on Ollama), canary rate raised to 25 % (newcomers 50 %). All 49 canaries were answered and recorded. They matched the real word problems: Flash 14/14 canaries and 37/37 real tasks, mathstral 0/1 and 1/3. Flash was the creator in 33 of the last 40 tasks. mathstral, cast as verifier for lack of another family, raised 12 false alarms on real tasks but stayed below the trust threshold, so they did not lower Flash's rating ([report](../bench/report-canary.md)).

**Gate met** (decision of 6 Dec 2026) in the form “strong coordinator plus specialists” of hypothesis 2 ([measurement plan](measurement-plan.md)); stage 3 and hypothesis 1 remain open.

**Note on the status:** with the models currently available (two families without model switching), stage 3 is not meaningful. The mechanisms can still be built and tested with simulations (artificial agents with known quality); measuring the gate follows as soon as more diverse models are available.

**Hypothesis 2 (team of small specialists)** is measured with its own setups (measurement plan, [hypothesis 2](measurement-plan.md#hypothesis-2-team-of-small-specialists)): the specialists with `decompose` against a large generalist and against each specialist alone, on mixed, multi-part tasks ([draft](../bench/tasks-mix-draft.jsonl)). Small specialists of different families are easier to come by than large models, so this measurement also eases the lack of diversity. For it to work well, two things are still missing: a router that assigns more than code, maths and `general` (so far a heuristic), and a planner that sees the competence profile of the agents and not only the names of their skills.

## 11. Implementation in stages

1. ✅ **Competence profile and signals:** Glicko-2 per agent and skill, verifier rating, signals from benchmark, verifier verdict and `POST /v1/feedback`; display via `GET /api/profile`. Testable with artificial agents of known quality. Implemented in `internal/profile`; prior knowledge from `strength`, verifier verdicts per step (`steps[].verdict`). Not yet: pairwise comparisons from parallel patterns.
2. ✅ **Bandit over recipes** with today's selection as prior knowledge, and the pattern **cascade**. Implemented with fixed rules for "uncertain" (§ 5); creators and verifiers cast by profile (§ 3.2); opt-in via `cooperation.selection: bandit`, the default since 16 Dec 2026 with a minimum of feedback per category (§ 3.5).
3. ✅ **PI controller** for the review effort per category, and the controller for `θ` with criterion 3 of the cascade (§ 4.2, § 5). Latency loop implemented (§ 4.3).
4. ✅ **Task graph:** planner, decompose and distribute, synthesis. Pattern `decompose`, only on request (§ 6). Not yet: selection by the bandit, nested decomposition.
5. ✅ **Asynchronous tasks and lease coordinator**, failure tests (§ 7.4): failure and return of the coordinator over three nodes in tests, failure on hardware with real lease times. Not yet: idempotence over subtask IDs.
6. ✅ **Canary tasks** and manipulation tests (§ 2.3, § 10): canaries for creators and verifiers, manipulation tests as simulation, canaries checked on hardware with real models; verifier trust by balanced hit rate. Code canaries implemented with the sandbox (phase 4) and checked on hardware. Not yet: manipulation tests on hardware.

Every stage can be switched off with `cooperation.selection: rules`, so that the previous behaviour is kept for comparison.

## 12. Open questions

1. **Calibration:** how are targets and controller parameters per category determined? Proposal: starting values from the benchmark, then adjust during stage 3.
2. **Verifiers without ground truth:** in everyday use an objective signal is usually missing. How much may the verifier verdict alone shift the profile without verifier misjudgements becoming entrenched?
3. **Recipe space:** which recipes belong in the starting set per category, and when is a new recipe added?
4. **Coordination for others:** may a node also coordinate for untrusted peers (open network)? It then sees the whole picture of foreign tasks.
5. From the overall concept: from when on is an additional peer worthwhile for quality reasons and not only for capacity?
