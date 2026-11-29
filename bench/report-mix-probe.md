# Probe run: team of small specialists (hypothesis 2)

**English** · [Deutsch](de/report-mix-probe.md)

29 Nov 2026. A probe run, not the measurement: 10 tasks from the draft task set, one sample per task. It checks whether the setups of [hypothesis 2](../spec/measurement-plan.md#hypothesis-2-team-of-small-specialists) work together and where the team stands.

## Setup

- **Tasks:** [`tasks-mix-draft.jsonl`](tasks-mix-draft.jsonl) (SHA-256 `0919af45…`), 10 mixed tasks with 3 parts each (code, calculation, facts), assessed per part; solved if all parts are correct. Results: [`results-mix-probe.jsonl`](results-mix-probe.jsonl), plan: [`plan-mix.yaml`](plan-mix.yaml).
- **B · generalists:** Qwen3.8-27B (Q4, llama.cpp) and Qwen3.8 Flash (vLLM), each alone.
- **C · specialists alone** (Ollama, all loaded at the same time, context 16K): `qwen2.5-coder:7b` (code), `llama3.1:8b` (general, strength 5), `phi4-mini` (general), `gemma3:4b` (general, images), `mathstral:7b` (maths).
- **A · team:** these specialists as a swarm, with `decompose` (planner, subtasks, synthesis) and, for comparison, with draft and review without decomposition.
- The direct runs ran once; the team runs ran in two versions: first with planner and synthesis assigned in rotation by load and `phi4-mini` as maths specialist (`-reihum`), then, after the fixes below, with planner and synthesis by strength and `mathstral` as maths specialist.

## Results

| Run | Solved | Parts correct | Code | Number | Text | Tokens per solved task |
|---|---|---|---|---|---|---|
| generalist Qwen 27B | **7/10** | 26/30 | 10/11 | 12/14 | 4/5 | 800 |
| generalist Qwen3.8 Flash | **8/10** | 24/24 ¹ | 9/9 | 12/12 | 3/3 | 2,600 |
| coder alone | 3/10 | 21/30 | 9/11 | 8/14 | 4/5 | 1,350 |
| gemma3:4b alone | 2/10 | 17/30 | 10/11 | 5/14 | 2/5 | 3,000 |
| llama3.1:8b alone | 1/10 | 11/30 | 8/11 | 3/14 | 0/5 | 4,500 |
| phi4-mini alone | 0/10 | 12/30 | 6/11 | 3/14 | 3/5 | – |
| mathstral:7b alone | 0/10 | 6/30 | 2/11 | 4/14 | 0/5 | – |
| team `decompose` (rotation) | 2/10 | 14/30 | 6/11 | 5/14 | 3/5 | 25,900 |
| team `decompose` (by strength) | **0/10** | 13/30 | 6/11 | 6/14 | 1/5 | – |
| team draft + review (rotation) | 1/10 | 14/30 | 3/11 | 9/14 | 2/5 | 19,100 |
| team draft + review (by strength) | 3/10 | 18/30 | 5/11 | 10/14 | 3/5 | 4,400 |

¹ Two tasks of Flash ended at the token limit (8192) because of long thinking; they have no assessed parts.

Against Qwen 27B, the team with `decompose` is clearly worse (−70 percentage points, McNemar p = 0.016); coverage is 0, no task is solved only by the team.

## What went wrong, and what was fixed

The probe runs uncovered errors that were fixed before the last run:

- **Budget of the synthesis:** with `max_subtasks: 8`, planner and subtasks used up the budget, the synthesis was missing and the results came back unconnected. The last subtask is now reserved for the synthesis.
- **Invalid JSON from small planners:** the schema is now also sent as `response_format`, so that Ollama, vLLM and llama.cpp enforce valid JSON; skills are a fixed choice.
- **Synthesis drops code:** it is told to keep code unchanged, and missing code blocks are appended.
- **Planner and synthesis at the weakest model:** they were assigned in rotation by load; they now go to the strongest own model (here `llama3.1:8b`).
- **Assessment:** lines `Answer <n>:` that small models put into the code block are removed before the tests.

The team did not get better with this. Looking at the answers:

- **The specialists deliver wrong content.** `mathstral` does not calculate better than the others here (VAT 280.95 instead of 276, fuel 39.93 instead of 39.78) and hardly keeps to the answer format.
- **Synthesis by an 8B model spoils correct parts:** it shifts the numbering (“Answer 2: pear” for text part 3), replaces functions with stubs and adds unrelated steps.
- **Every hand-over costs:** planner → subtask → synthesis are three places where small models lose information. The team without decomposition does better than `decompose`, but only as well as the coder alone, at three times the tokens.

## Conclusion

For text, code and calculation, a team of 4B to 8B models does not replace a 27B generalist with this setup; hypothesis 2 is clearly missed there. Limits: only 10 easy tasks, one sample, default settings of the models.

What remains open is **coverage**: tasks with images and speech, which the 27B cannot handle at all, while the team can (`gemma3:4b` sees images, Nemotron Transcribe transcribes). The next step is a task set with such parts ([benchmark](../spec/benchmark.md#mixed-task-set-hypothesis-2)).
