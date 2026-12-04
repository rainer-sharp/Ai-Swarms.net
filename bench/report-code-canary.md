# Run: code canaries on hardware

**English** · [Deutsch](de/report-code-canary.md)

4 Dec 2026. A check of the code canaries ([sandbox](../spec/sandbox.md) § 8 stage 3, [cooperation](../spec/cooperation.md#23-canary-tasks) § 2.3) with real models: do code canaries go out and get recorded, does the check in the sandbox work with real answers, and do they separate strong from weak models? Same setup as the [canary run](report-canary.md) of 2 Dec, with code instead of word problems.

## Setup

- **Network:** a coordinator without a model of its own (`cooperation.selection: bandit`) and a provider as separate processes on one machine, in a private test network of their own.
- **Two runs with two models each,** all on one machine, with the skills `code.python` and `general`:

  | Run | Model | Server |
  |---|---|---|
  | strong | Inkling-2-Mini (Q4_K_M) | llama.cpp |
  | strong | qwen3.8 | Ollama |
  | small | llama3.1:8b | Ollama |
  | small | gemma3:4b | Ollama |

- **Tasks:** 24 per run, one after the other, each with the pattern `draft_verify_synthesize`. Every second one is a short coding request (`code.python`, e.g. merging intervals, Roman numerals, flattening nested lists; German or English), the others are short general questions (`general`). The real coding requests are not graded: that would need running their code outside the sandbox.
- **Canaries:** for an agent with both skills, each canary draws between a calculation (`general`) and a code canary (`code.python`). A code canary asks for a function `transform(s)` that applies two to four string operations; the node computes the expected outputs itself and checks the function with 10 input/output pairs in the `bwrap` sandbox, the verdict formed outside ([sandbox](../spec/sandbox.md) § 5). Verifiers get a draft that in half of the cases gives a wrong result for at least one input.
- **Canary rate raised for the measurement:** `canary_rate` 0.5 and `canary_newcomer_rate` 1.0 instead of 0.05 and 0.2. `max_tokens` 6144, deadline 600 s per task; a canary may take at most 3 minutes (fixed in the node).
- **Results:**
  - [`results-code-canary-tasks.jsonl`](results-code-canary-tasks.jsonl): tasks and steps, field `run` = `strong` or `small`.
  - [`results-code-canary.jsonl`](results-code-canary.jsonl): canaries from the coordinator’s log, peer IDs removed.
  - Script: [`scripts/canary_hw.py`](scripts/canary_hw.py) with `--code`.
  - Code state `f09af8d`.

## Results

Both runs answered all 24 tasks: the strong one in 42 minutes (median 94 s per task), the small one in 5 minutes (median 10 s).

**Code canaries**

| Model | Creator right | Correct cases of wrong creators | Verifier right | Wrong drafts flagged | Right drafts accepted |
|---|---|---|---|---|---|
| qwen3.8 | **7/7** | – | **5/5** | 3/3 | 2/2 |
| Inkling-2-Mini | **3/3** | – | **5/5** | 2/2 | 3/3 |
| gemma3:4b | 4/6 | 3 and 4 of 10 | 1/2 | 1/1 | 0/1 |
| llama3.1:8b | 1/4 | 1, 1 and 2 of 10 | 4/4 | 3/3 | 1/1 |

**Calculation canaries (`general`), for comparison**

| Model | Creator right | Verifier right |
|---|---|---|
| qwen3.8 | 8/8 | 3/3 |
| Inkling-2-Mini | 5/5 | 4/4 |
| gemma3:4b | 0/6 | 3/4 |
| llama3.1:8b | 0/5 | 4/5 |

Canaries in total: 40 recorded in the strong run, 36 in the small one. One canary per run gave no signal: in the strong run a verifier canary to Inkling ran past the 3 minutes; in the small run gemma3:4b returned a verdict that was not valid JSON.

Profile at the end (creators, Glicko-2, start value 1500):

| Model | `code.python` r (matches) | `general` r (matches) |
|---|---|---|
| Inkling-2-Mini | 1784 (3) | 1836 (5) |
| qwen3.8 | 1762 (8) | 1884 (8) |
| gemma3:4b | 1596 (6) | 1196 (7) |
| llama3.1:8b | 1346 (4) | 1164 (5) |

The two runs had separate profiles, so the ratings compare models within a run, not across runs.

## What the results show

- **Code canaries work in normal operation.** All code canaries were answered within the time limit, and none failed because of the sandbox. The functions of the strong models passed all 10 cases every time.
- **They separate strong from weak models.**
  - The strong models solved all 10 code canaries.
  - Of the small models, gemma3:4b solved 4 of 6 and llama3.1:8b 1 of 4. Their wrong functions got 1 to 4 of 10 cases right: plausible code that fails on part of the inputs.
- **Code and calculation are different skills.** gemma3:4b gets no calculation canary right (0/6) but most code canaries (4/6); its `code.python` rating rose above the start value, its `general` rating fell to 1196. A profile per skill reflects this; a single score per model would not.
- **Verifiers mostly recognise wrong code drafts,** also the small ones: all wrong drafts were flagged. gemma3:4b also rejected the one right draft it saw, a false alarm.
- **Casting follows only slowly with 24 tasks.** In the strong run, qwen3.8 was the creator for 5 of 6 code requests in the second half (first half 3 of 6). In the small run, gemma3:4b was the creator for 4 of 6 code requests in the second half (first half 3 of 6). With so few tasks this is a direction, not a result.

## Limits

- **Rate raised:** with the defaults (5 %, newcomers 20 %), the same number of canaries takes five to ten times as many tasks.
- **Few canaries per model and skill** (two to eight). The numbers show the direction, not exact rates.
- **Only one family of code canaries:** chains of string operations. The strong models find them easy; canaries are meant to catch weak or dishonest agents, not to rank strong ones.
- **Real coding requests not graded:** the comparison between canaries and real tasks of the first canary run is missing here. It would need input/output pairs for the real requests as well.
- **Time limit fixed at 3 minutes:** for models that think long, one canary in 40 ran past it. A configurable limit would be better.
- **No manipulation on hardware:** all models were honest. That a dishonest answer (`os._exit(0)`, a modified harness) does not pass is covered by tests in `internal/sandbox`.

## Conclusion

Code canaries behave on hardware as specified: they go out at the configured rate, are checked in the sandbox with input/output pairs, enter the profile per skill, and separate the strong models (10/10) from the small ones (5/10). They also show what a profile per skill is for: a small model that fails at calculating can still write simple code.
