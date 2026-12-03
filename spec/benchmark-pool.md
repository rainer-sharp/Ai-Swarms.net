# Benchmark pool (phase 4)

**English** · [Deutsch](de/benchmark-pool.md)

Status: **draft**, nothing implemented. Makes the “benchmarks without a testing authority” of the [concept](../docs/concept.md) concrete and replaces the local task sets of phase 3 ([cooperation](cooperation.md) § 2.3).

Two things are missing today. The **measurement** of hypotheses 1 and 2 ([measurement plan](measurement-plan.md)) needs several hundred tasks on which the best single model often fails; the sets in [`bench/`](../bench/README.md) have 30 to 80, and round 1 hit a ceiling effect. The **competence profile** needs objective signals beyond arithmetic; canaries today only test calculation, with a set that every node writes itself. A shared pool is to serve both.

**Goals**

1. A shared, growing set of tasks whose solutions are checked automatically, several hundred per category.
2. Hard tasks: the pool measures how often strong models fail and retires tasks that all of them solve.
3. No one can prepare for a task: fixed tasks stay secret until they are used, canaries are generated anew for every use.
4. No testing authority: anyone can contribute; every node decides itself whose tasks it uses.
5. One format for `swarmainet bench`, canaries and the competence profile.

**Non-goals:** a public ranking of models; tasks that only a human can assess (open planning stays in the measurement plan); personal or confidential data – everything in the pool is public.

## 1. Terms

| Term | Meaning |
|---|---|
| **Task** | a prompt with one or more parts, each with a check (§ 2); as today in `bench/tasks-*.jsonl` |
| **Generator** | a template that produces a new task with its solution for every use (§ 3) |
| **Submitter** | the key that signs tasks and generators; a person or a community, not a node |
| **Commitment** | the published hash of a fixed task and its check, before the task itself is known |
| **Reveal** | publishing task and check after use |
| **Collection** | the signed, append-only list of commitments, reveals and generators of one submitter |
| **Subscription** | a node’s choice of the collections it uses |

## 2. Task format

The format of the existing sets stays ([benchmark](benchmark.md#mixed-task-set-hypothesis-2)): `id`, `prompt`, `parts` with `kind` and check, images embedded as Base64. New fields:

| Field | Meaning |
|---|---|
| `category` | `code`, `math`, `facts`, `multimodal`, `mixed` (measurement plan) |
| `skills` | skills as in the capability announcement, e.g. `reasoning.math`, `code.python` |
| `lang` | language of the prompt |
| `license` | licence of the task, by default CC BY 4.0; tasks from other benchmarks only with a compatible licence (as `bench/LICENSE-gsm8k`) |
| `source` | `own`, `generated` (with the generator’s hash) or the name of a dataset |

Checks, as implemented in `swarmainet bench`:

| `kind` | Check | Objective signal |
|---|---|---|
| `number` | value equals `answer` (tolerance) | yes |
| `text` | value matches `pattern` | yes |
| `code` | hidden tests in the sandbox | yes, only once the sandbox of phase 4 exists |
| `image` | a vision model as judge | no: a model’s verdict, at most like a verifier verdict ([cooperation](cooperation.md) § 2.2) |

The **content address** of a task is the SHA-256 of its canonical JSON (keys sorted, without whitespace). The check is a separate object with its own hash, so that the task can be used before its solution is revealed.

## 3. Two kinds of task

Precomputed answers are the main attack: whoever knows a task in advance has a strong model solve it once and later answers from a table. The pool therefore distinguishes how a task is used.

### 3.1 Fixed tasks (measurement)

For measurement runs with own and trusted models, where the question is whether a model has seen the task in training and whether the set was adjusted after the run.

1. **Commit:** the submitter publishes the hash of the task and the hash of its check (with a random salt), with category and skills, but without the text.
2. **Use:** whoever runs a measurement gets the tasks directly from the submitter or from the collection once it is released for runs, and fixes the set by hash in the plan before the run (measurement plan, “Task sets”).
3. **Reveal:** after the run, task, check and salt become public. Anyone can check them against the commitment.
4. **Retired:** a revealed task is not used for new measurements, because it may get into training data from now on. It stays in the archive, so that published results remain reproducible.

Fixed tasks are not canaries in the open network: during use, every participant sees the text.

### 3.2 Generators (canaries)

For objective signals about foreign agents. A generator describes a family of tasks with parameters; every use draws new parameters and computes the solution, as the arithmetic canaries do today (cooperation § 2.3). Knowing the generator does not help to cheat, because the instance is new; it only helps if the model can actually solve the task.

- **Declarative** in the first version: parameters with ranges, a prompt with placeholders, the solution as an expression over the parameters (arithmetic, dates, units, string operations, sorting). No code from strangers is executed.
- **With code** only once the sandbox of phase 4 exists: a generator as a small program, deterministic for a given seed, executed with a time and memory limit.
- **Difficulty** as a parameter (number of steps, size of the input, edge cases), so that a generator can produce tasks at which strong models fail – and the solution is still computed exactly, without a model.
- The instance looks like an ordinary request; the generator’s name does not appear in it.

## 4. Collections and subscriptions

No pool is binding for everyone. Like the filter lists in the concept (moderation without a censor), every node chooses which submitters it trusts.

- A **collection** is an append-only list of signed records (Ed25519, as the identities): commitment, reveal, generator, retirement, correction. Each record names its predecessor by hash, so that the history cannot be changed unnoticed.
- `benchmark.collections` in the configuration lists the subscribed collections (submitter key and address). Without an entry, the node uses only its local set, as today.
- **Distribution:** collections are small (tasks without images are a few KiB). Proposal: helpers keep copies and serve them via a protocol `/swarmainet/pool/0.1`; in addition, any HTTPS server can host a collection, like a tracker. The DHT only gets references to collections, in the reserved validator namespace `/swarmainet/` ([P2P layer](p2p-layer.md) § 4).
- The project maintains a collection of its own with the existing sets (round 1, mixed tasks), as a starting point and example.

## 5. Quality and difficulty

- **Difficulty** of a task: share of failed attempts by strong models, per model family, from the results that nodes report back voluntarily (§ 6) or from own runs. Target for measurements: the best single model solves 30 to 70 % (benchmark, round 2).
- **Ceiling:** tasks that every strong family solves are retired for measurements; generators get harder parameters.
- **Wrong reference solutions:** if at least three strong models of different families agree on an answer that differs from the reference, the task is marked as disputed and no longer counts as an objective signal until the submitter corrects or withdraws it. Confirmed errors lower the submitter’s reputation **locally**, in the node that noticed them; there is no global reputation.
- **Duplicates:** the same content address counts once, even if several collections contain it.

## 6. Use

| Purpose | Kind | What the node does |
|---|---|---|
| Measurement (`swarmainet bench`) | fixed tasks | draws a sample by category and difficulty from the subscribed collections, fixes it by hash in the plan, reveals the run’s tasks afterwards if it is the submitter |
| Canaries | generators | creates an instance per canary for the skill under test (cooperation § 2.3); this also covers `facts` and, with the sandbox, `code` |
| Competence profile | both | objective signal of rank 1 (cooperation § 2.2); image judges count like a verifier verdict |
| Feedback to the pool | – | optional and off by default: anonymised success rates per task and model family, so that difficulty becomes measurable |

## 7. Threats

| Threat | Countermeasure |
|---|---|
| Precomputed answers (table of known tasks) | canaries only from generators; fixed tasks only for measurements with own and trusted models |
| Memorisation through training | commit-reveal; revealed tasks are retired for measurements |
| Adjusting the set after the run | set fixed by hash before the run |
| Wrong reference solutions (poisoning the profile) | disputed tasks do not count; local reputation of the submitter; subscription only to known submitters |
| Spam, many submitter keys (Sybil) | no automatic subscription; a node uses only collections it chose |
| Prompt injection in tasks | tasks are public requests like others: tool permissions (`allowed_tools`) and the review of results apply |
| Personal data, illegal content | the submitter is responsible; nodes can block single tasks or whole collections |
| Licence violations (copied benchmarks) | `license` field; the project’s collection only takes tasks with a compatible licence |
| Feedback reveals usage | feedback off by default, without peer IDs, only aggregated per model family |

## 8. Implementation in stages

1. **Local pool:** the format of § 2 with content addresses; `swarmainet bench` reads tasks from a local collection; the existing sets in `bench/` are converted into the project’s collection.
2. **Generators (declarative):** canaries from generators for `reasoning.math` and `facts`; difficulty as a parameter; the current arithmetic canaries become the first generator.
3. **Signed collections:** records, commit-reveal for fixed tasks, `benchmark.collections`, checking the history.
4. **Distribution:** `/swarmainet/pool/0.1` on helpers, HTTPS mirrors, references in the DHT.
5. **Code:** code checks and generators with code, once the sandbox exists.

**Gate:** at least 300 tasks in at least three categories, on which the best single model of the test setup reaches 30 to 70 %; round 2 of hypothesis 1 run on them.

## 9. Open questions

1. **Where do hard tasks come from?** Proposal: mainly generators with code-computed solutions, filtered for difficulty against the strongest model available; in addition own tasks and licensed datasets. Tasks written by a model only after checking by models of three families.
2. **Expressions of declarative generators:** a small fixed language (arithmetic, dates, string functions) or an existing one (e.g. CEL)?
3. **Epochs:** should fixed tasks be released for measurements only in time windows, so that several groups measure on the same unrevealed set?
4. **Feedback:** is anonymised feedback per model family enough to measure difficulty, without making the pool a tracking instrument?
5. **Images and audio:** generators for images with known content exist as a script (`make_tasks_mix_images.py`); should they become part of the declarative format or stay programs for the sandbox?
