# Canary pool (phase 4)

**English** · [Deutsch](de/benchmark-pool.md)

Status: **draft**. Built into the node so far: arithmetic and code canaries as fixed generators ([cooperation](cooperation.md) § 2.3); nothing of the shared pool. Makes the “benchmarks without a testing authority” of the [concept](../docs/concept.md) concrete for canaries: generators that every node can use to test foreign agents, without a testing authority.

**No own measurement sets.** An earlier version of this draft also wanted a pool of hard fixed tasks for measuring hypotheses 1 and 2, with the best single model at 30 to 70 %. The probe run of 3 and 4 Dec 2026 speaks against it: with four generators (arithmetic, dates, tables, string pipelines), the strongest model of the test setup solved every task up to level 8 (80 of 80 at levels 1–4, 50 of 50 at levels 5–8, files `*-gen-probe*` in [`bench/` at commit `060ec5e`](https://github.com/rainer-sharp/Ai-Swarms.net/tree/060ec5e4d9f93d7151a12930ff711e16094f1b01/bench), removed afterwards). Higher levels made the tasks longer (up to 26 000 tokens per task), not harder. Own tasks measure what the generator produces, not the quality of answers to real requests. The quality of answers therefore comes from:

- checks of real requests: code that brings its own input/output pairs ([cooperation](cooperation.md) § 2.5);
- verifier verdicts and user feedback ([cooperation](cooperation.md) § 2.2);
- for the [measurement plan](measurement-plan.md): existing, recognised benchmarks with a compatible licence, as HumanEval and GSM8K in round 1.

What remains is the part for which own tasks are suited: **canaries**. A canary does not rank strong models; it catches agents that are weak, broken or dishonest. The [code canary run](../bench/report-code-canary.md) shows this: the strong models solved 10 of 10, the small ones 5 of 10.

**Goals**

1. No one can prepare for a canary: every use creates a new task with a computed solution.
2. No testing authority: anyone can contribute generators; every node decides itself whose generators it uses.
3. One format for canaries and the competence profile; `swarmainet bench` can read the same format.
4. More skills than arithmetic and code, e.g. `facts`, `reasoning.math`, extraction from text.

**Non-goals:** own task sets that measure the quality of models or swarms; a public ranking of models; tasks that only a human can assess; personal or confidential data – everything in the pool is public.

## 1. Terms

| Term | Meaning |
|---|---|
| **Task** | a prompt with one or more parts, each with a check (§ 2); as in `bench/tasks-*.jsonl` |
| **Generator** | a template that produces a new task with its solution for every use (§ 3) |
| **Instance** | the task a generator produced for one use |
| **Submitter** | the key that signs generators; a person or a community, not a node |
| **Collection** | the signed, append-only list of generators of one submitter |
| **Subscription** | a node’s choice of the collections it uses |

## 2. Task format

The format of the existing sets stays ([benchmark](benchmark.md#mixed-task-set-hypothesis-2)): `id`, `prompt`, `parts` with `kind` and check, images embedded as Base64. New fields:

| Field | Meaning |
|---|---|
| `skills` | skills as in the capability announcement, e.g. `reasoning.math`, `code.python` |
| `lang` | language of the prompt |
| `license` | licence of the generator, by default CC BY 4.0 |
| `source` | `generated` with the generator’s hash |

Checks, as implemented in `swarmainet bench`:

| `kind` | Check | Objective signal |
|---|---|---|
| `number` | value equals `answer` (exact or with tolerance) | yes |
| `text` | value matches `pattern` | yes |
| `code` | input/output pairs in the sandbox, verdict outside ([sandbox](sandbox.md) § 5) | yes, where the sandbox runs |
| `image` | a vision model as judge | no: a model’s verdict, at most like a verifier verdict ([cooperation](cooperation.md) § 2.2) |

The **content address** of a generator is the SHA-256 of its canonical JSON (keys sorted, without whitespace).

## 3. Generators

Precomputed answers are the main attack on fixed tasks: whoever knows a task in advance has a strong model solve it once and later answers from a table. Canaries therefore come only from generators. A generator describes a family of tasks with parameters; every use draws new parameters and computes the solution, as the arithmetic and code canaries do today (cooperation § 2.3). Knowing the generator does not help to cheat, because the instance is new; it only helps if the model can actually solve the task.

- **Declarative** in the first version: parameters with ranges, a prompt with placeholders, the solution as an expression over the parameters (arithmetic, dates, units, string operations, sorting). No code from strangers is executed.
- **With code** only once the sandbox runs on every platform ([sandbox](sandbox.md) § 8): a generator as a small program, deterministic for a given seed, executed with a time and memory limit.
- **Difficulty:** strong models should solve a generator’s instances reliably. A generator is good if it separates working agents from weak, broken or dishonest ones; making it harder for strong models is not a goal. Parameters (number of steps, size of the input, edge cases) set how much an instance demands, for example so that small models still have a chance.
- The instance looks like an ordinary request; the generator’s name does not appear in it.

## 4. Collections and subscriptions

No pool is binding for everyone. Like the filter lists in the concept (moderation without a censor), every node chooses which submitters it trusts.

- A **collection** is an append-only list of signed records (Ed25519, as the identities): generator, withdrawal, correction. Each record names its predecessor by hash, so that the history cannot be changed unnoticed.
- `benchmark.collections` in the configuration lists the subscribed collections (submitter key and address). Without an entry, the node uses only its built-in generators, as today.
- **Distribution:** collections are small (a generator is a few KiB). Proposal: helpers keep copies and serve them via a protocol `/swarmainet/pool/0.1`; in addition, any HTTPS server can host a collection, like a tracker. The DHT only gets references to collections, in the reserved validator namespace `/swarmainet/` ([P2P layer](p2p-layer.md) § 4).
- The project maintains a collection of its own with the built-in generators, as a starting point and example.

## 5. Quality of generators

- **Wrong solutions:** if at least three strong models of different families agree on an answer that differs from the generator’s solution, the instance is marked as disputed and does not count as an objective signal. A generator with repeatedly disputed instances is suspended until the submitter corrects or withdraws it: either its solution is wrong or its prompt is ambiguous. Confirmed errors lower the submitter’s reputation **locally**, in the node that noticed them; there is no global reputation.
- **Separation:** a node can see from its own canaries whether a generator separates at all. If agents with a high rating and agents with a low one pass its instances equally often, it gives little signal.
- **Duplicates:** the same content address counts once, even if several collections contain it.

## 6. Use

| Purpose | What the node does |
|---|---|
| Canaries | creates an instance per canary for the skill under test (cooperation § 2.3) |
| Competence profile | objective signal of rank 1 (cooperation § 2.2); image judges count like a verifier verdict |
| `swarmainet bench` | can create a task set from generators, e.g. to test the canaries themselves; not for measuring quality |

## 7. Threats

| Threat | Countermeasure |
|---|---|
| Precomputed answers (table of known tasks) | canaries only from generators; every instance is new |
| Recognising canaries | instances look like ordinary requests; the generator’s name does not appear |
| Wrong solutions (poisoning the profile) | disputed instances do not count; local reputation of the submitter; subscription only to known submitters |
| Spam, many submitter keys (Sybil) | no automatic subscription; a node uses only collections it chose |
| Prompt injection in tasks | instances are requests like others: tool permissions (`allowed_tools`) and the review of results apply |
| Personal data, illegal content | the submitter is responsible; nodes can block single generators or whole collections |
| Code in generators | only declarative generators until the sandbox runs on every platform |

## 8. Implementation in stages

1. **Format and declarative generators:** the format of § 2 with content addresses; the built-in arithmetic and code canaries become the first generators; new generators for further skills (e.g. `facts`, `reasoning.math`).
2. **Signed collections:** records, `benchmark.collections`, checking the history.
3. **Distribution:** `/swarmainet/pool/0.1` on helpers, HTTPS mirrors, references in the DHT.
4. **Generators with code,** once the sandbox runs on every platform.

**Gate:** generators in at least three skills run as canaries on hardware and separate strong models from small ones and from an agent that is dishonest on purpose.

## 9. Open questions

1. **Expressions of declarative generators:** a small fixed language (arithmetic, dates, string functions) or an existing one (e.g. CEL)?
2. **Images and audio:** generators for images with known content exist as a script (`make_tasks_mix_images.py`); should they become part of the declarative format or stay programs for the sandbox?
3. **Measurement with existing benchmarks:** which benchmarks does the measurement plan use for round 2, and how does it deal with the fact that they may have been in the training data?
