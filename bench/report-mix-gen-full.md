# Run: full task set with image generation (hypothesis 2, coverage)

**English** · [Deutsch](de/report-mix-gen-full.md)

29 Nov 2026. The measurement with the full task set: 30 tasks, one sample per task. It repeats the [run with 6 tasks](report-mix-gen.md) with 24 more tasks whose code, calculation and image parts are harder. Question as in [hypothesis 2](../spec/measurement-plan.md#hypothesis-2-team-of-small-specialists): does a team solve tasks that none of its members, and no large generalist, solves alone?

## Setup

- **Tasks:** [`tasks-mix-gen.jsonl`](tasks-mix-gen.jsonl) (SHA-256 `caf66816…`), 30 tasks with 3 parts each: a Python function (unit tests), a calculation (exact value) and an image to generate. The order of the parts rotates. The first 6 tasks are the draft; the other 24 ask for algorithms with edge cases (interval merging, bracket checks, spiral order, Luhn check), multi-step calculations (compound interest, population decline, sums with conditions) and images with several conditions (“exactly three red apples on a white plate”). Created and checked against reference solutions by [`scripts/make_tasks_mix_gen.py`](scripts/make_tasks_mix_gen.py).
- **Assessment:** as in the first run; Qwen3.8 Flash as judge answers YES/NO per image.
- **Plan:** [`plan-mix-gen-full.yaml`](plan-mix-gen-full.yaml), `max_tokens: 32768`. Results: [`results-mix-gen-full.jsonl`](results-mix-gen-full.jsonl) (images removed, only size and SHA-256 kept; peer IDs and backend addresses replaced). Code state `6e3ea2b`.
- **Setups:** as in the first run – Qwen3.8-27B and Qwen3.8 Flash each alone (B); the team with `llama3.1:8b` as coordinator and the team with Flash as coordinator, each with `qwen2.5-coder:7b`, `mathstral:7b` and Z-Image-Turbo (A). The 27B ran first and alone and was unloaded afterwards, so that the specialists and the image model had the memory of their machine to themselves.

## Results

| Run | Solved | Parts correct | Code | Number | Image | Errors | Tokens per solved task | Median s | Δ vs 27B (95 %) | only 27B / only run | p (McNemar) |
|---|---|---|---|---|---|---|---|---|---|---|---|
| generalist Qwen 27B | 0/30 | 55/90 | 27/30 | 28/30 | 0/30 | 0 | – | 16 | reference | – | – |
| generalist Qwen3.8 Flash | 0/30 | 54/81 | 27/27 | 27/27 | 0/27 | 3 | – | 292 | ±0 pp | 0 / 0 | 1.0 |
| team, coordinator `llama3.1:8b` | 2/30 | 49/90 | 9/30 | 13/30 | 27/30 | 0 | 85,900 | 39 | +6.7 pp [0; +16.7] | 0 / 2 | 0.50 |
| **team, coordinator Flash** | **27/30** | **81/81** | 27/27 | 27/27 | 27/27 | 3 | 7,600 | 170 | **+90 pp [+76.7; +100]** | **0 / 27** | **1.5 · 10⁻⁸** |

Errors are aborts without an answer; they count as not solved, and their parts are not assessed (hence 27 instead of 30 parts per kind).

## What the answers show

- **The generalists solve code and calculation almost completely, but no image part.** They write “I cannot generate images” or offer PIL code instead of an image. Qwen 27B gets 5 of the 60 code and calculation parts wrong: three functions fail the tests (interval merging, spiral order, matrix multiplication), and two calculations are off (sum of the multiples of 3 or 5 up to 1000 without the 1000 itself: 233,168 instead of 234,168; the population after 4 years: 44,128 instead of 44,265).
- **The team with Flash as coordinator makes no mistake in any assessed part.** All 27 answered tasks are solved, including all 27 images – also those with several conditions. The division of labour costs no quality: the specialists’ code and numbers come through the synthesis unchanged.
- **The team with a small coordinator fails at the synthesis, as before.** The images arrive (27 of 30; one missing because the plan of `llama3.1:8b` was invalid, two rejected by the judge: “exactly three red apples” and “a snowman with a carrot nose and a black hat”), but only 9 of 30 code and 13 of 30 calculation parts are correct. The synthesis mixes code with calculations (`A = initial * (1 + rate)^(years)`), pads it with PIL code for the image and loses answer lines. In 15 of 30 answers it again put image references into code blocks, which the orchestrator removed.
- **Cost:** the team with Flash needs 7,600 tokens per solved task, a ninth of the small team. It is slower than the 27B (median 170 s instead of 16 s): planner, specialists, image model and synthesis run one after another, and the specialists share a machine.

### The six aborts

All six are limits of the test setup, not wrong answers:

- **Team with Flash** (`gen/20`, `gen/21`, `gen/28`): aborted after exactly 300 s, the default deadline of a task on the node (`tasks.deadline_s`). The other tasks of this run took 79 to 299 s.
- **Flash alone:** twice (`gen/05`, `gen/18`) the fixed 10-minute timeout of the backend client struck while Flash was still thinking; once (`gen/11`) vLLM returned an empty answer.

Each side loses three tasks this way; even if the team’s three were counted as solved by the 27B, the result would remain clear (27 to 3, p < 10⁻⁵).

## Conclusion

The full measurement confirms the run with 6 tasks: **a strong coordinator with small specialists and an image model solves 27 of 30 tasks that neither generalist solves**, and no task that the 27B solves is lost. The interval of the lead (+77 to +100 percentage points) is far from zero. The advantage comes from coverage – the image – and it is free: the team makes no mistake in code and calculation, the 27B makes five.

As before, this is the form of hypothesis 2 the swarm delivers today: **“strong coordinator plus specialists for abilities it lacks”**. With small models only, the team stays weak (2/30). The claim of the measurement plan – a team of *small* specialists – is not fulfilled, because the coordinator is not a small model.

**Limits:** one sample per task; Flash is coordinator and judge of the images at the same time (it only judges images it did not create). The setup C of the measurement plan – each specialist alone – was not measured; that none of them solves a task alone follows from the tasks (the language models cannot generate images, the image model cannot write code). The six aborts could be repeated with higher limits (`bench run -retry-errors`).
