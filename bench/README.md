# Benchmark

**English** · [Deutsch](de/README.md)

Tasks and run plans for the benchmark from [`spec/benchmark.md`](../spec/benchmark.md).

| File | Contents |
|---|---|
| `tasks-r1.jsonl` | Round 1: 40 code tasks (HumanEval/0, /4, … /156) and 40 maths tasks (GSM8K test 0, 33, … 1287) |
| `plan-r1.yaml` | Runs for the test setup (vLLM on `host-a`, llama.cpp and Ollama on `host-b`) |
| `results-r1.jsonl` | Results, one line per run and task (created during the run) |
| `report-r1.md` | Report and assessment of round 1 (17 Oct 2026) |
| `tasks-mix-draft.jsonl` | Draft for hypothesis 2 (team of small specialists): 10 mixed tasks with 3 parts each ([format](../spec/benchmark.md#mixed-task-set-hypothesis-2)) |
| `plan-mix.yaml` | Setups A (team with `decompose`), B (large generalists) and C (each specialist alone) for hypothesis 2 |
| `results-mix-probe.jsonl`, `report-mix-probe.md` | Probe run of hypothesis 2 (29 Nov 2026): the team of small specialists falls clearly behind the 27B generalist |
| `tasks-mix-gen-draft.jsonl`, `plan-mix-gen.yaml` | Draft for coverage with image generation: 6 tasks with a part that asks for an image, checked by a vision model as judge; created by `scripts/make_tasks_mix_gen.py` |
| `tasks-mix-gen.jsonl`, `plan-mix-gen-full.yaml` | Full set for coverage with image generation: 30 tasks, the draft plus 24 with harder code, calculation and image parts |
| `results-mix-gen.jsonl`, `report-mix-gen.md`, `img/mix-gen-images.jpg` | Run with image generation (29 Nov 2026): the team with Flash as coordinator solves 6 of 6, the generalists none |
| `results-mix-gen-full.jsonl`, `report-mix-gen-full.md` | Full set with image generation (29 Nov 2026): the team with Flash as coordinator solves 27 of 30, the generalists none |
| `results-failover-sim.jsonl`, `results-failover-hw.jsonl`, `results-failover-*-retry.jsonl`, `results-failover-sites.jsonl`, `report-failover.md`, `scripts/failover_hw.py`, `scripts/failover_sites.py` | Availability when providers fail (1/2 Dec 2026): two providers answer 96.6 %, three 99.2 %, one 79 %; with retry 99.8 %, 100 % and 90 % |
| `results-canary.jsonl`, `results-canary-tasks.jsonl`, `report-canary.md`, `scripts/canary_hw.py` | Canary tasks on hardware (2 Dec 2026): Qwen3.8 Flash solved 14/14 canaries and 37/37 real word problems, the small models mostly failed both; a weak verifier stayed without influence |
| `results-code-canary.jsonl`, `results-code-canary-tasks.jsonl`, `report-code-canary.md`, `scripts/canary_hw.py --code` | Code canaries on hardware (4 Dec 2026): Inkling-2-Mini and qwen3.8 solved 10/10 code canaries, llama3.1:8b and gemma3:4b 5/10; gemma3:4b fails at calculating but writes simple code |
| `results-checks.jsonl`, `report-checks.md`, `scripts/checks_hw.py` | Code checks in tasks on hardware (6 Dec 2026): Inkling-2-Mini passed all 43 checked steps, gemma3:4b 15/18, llama3.1:8b 11/16; casting moved to Inkling, the small verifiers raised 7 false alarms and missed the one wrong draft |
| `results-credit-hw.jsonl`, `report-credit-hw.md` | Hardware test of the mutual credit (7 Dec 2026), three nodes in the open test network: a peer that only requests gets the unchoking share (about 101 s of slot time in 15 minutes, 2 refusals `kredit ausgeschöpft`), a peer that provided before is served freely (39 of 42 requests, no credit refusal) |
| `results-credit-sim.jsonl`, `report-credit-sim.md` | Simulation of the mutual credit (6 Dec 2026): free riders and a Sybil attacker get 10 % of the capacity instead of up to 77 %, honest nodes keep 99.99–100 % of their requests; the first version of the admission failed and was revised |
| `results-soak-hw.jsonl`, `report-soak.md`, `scripts/soak_hw.py` | Endurance test (30/31 Dec 2026): 24 hours with 14,393 changing identities, no crash, all 77,761 chat requests answered; the credit bonuses are not cleaned up while a node runs |
| `tasks-mix-images-draft.jsonl`, `plan-mix-images.yaml` | Draft for coverage: 6 mixed tasks with a generated image each, created by `scripts/make_tasks_mix_images.py` |

## Procedure

```sh
./swarmainet bench hash bench/tasks-r1.jsonl          # SHA-256 must match tasks_sha256 in the plan
./swarmainet bench run -limit 1 bench/plan-r1.yaml    # trial run: one task per type for each run
./swarmainet bench run bench/plan-r1.yaml             # full run, overnight
./swarmainet bench report bench/results-r1.jsonl      # evaluation as Markdown
```

- The run is **resumable**: existing results are skipped. `-retry-errors` re-runs tasks that failed, `-only run1,run2` restricts to individual runs.
- If the SHA-256 of the task set does not match `tasks_sha256` in the plan, `bench run` refuses to run (commit-reveal).
- Swarm runs need a running node on the VM and the peers with the models named in `agents`.
- The plans call the two compute servers of the test setup `host-a` (vLLM) and `host-b` (llama.cpp, Ollama, llama-swap). Map these names to your servers in `/etc/hosts` or replace them in a copy of the plan.
- `timeout_s` per run limits a single request (default 600 s for `direct`, 1800 s for `swarm`). For `decompose`, the node's `tasks.decompose_deadline_s` applies as well.
- `reasoning_effort` per run (`direct` only) sets the model's thinking level, for example `low`, `medium` or `xhigh`; the value goes to the backend unchanged. Without it the model's default applies, which for some models is the highest level and can use up `max_tokens` before an answer comes.

## Assessment

- **Code:** the code from the answer runs with the hidden HumanEval tests in a sandbox (`bwrap`): only `/usr` readable, no network, no environment variables, 1 GiB memory, 10 s CPU, 20 s total time.
- **Mathematics:** the number from the last line `Answer: …` (otherwise the last number in the text) must exactly match the GSM8K solution.
- **Intermediate steps** (swarm runs): the run requests the texts of all steps with `X-SwarmAiNet-Trace: 1` and assesses drafts, partial solutions and syntheses like a final answer (`step_solved`). From this the report computes hit rate and false alarms of the verifier as well as the effect of revision and synthesis. The results file thereby grows to several MB.
- **Self-consistency** (`samples > 1`): mathematics by majority vote; code takes the first attempt that passes the examples from the docstring, otherwise the first attempt. 21 of the 40 code tasks have no usable examples (17 without, 4 with faulty examples in HumanEval).

## Licenses

The tasks come from [HumanEval](https://github.com/openai/human-eval) and [GSM8K](https://github.com/openai/grade-school-math), both © OpenAI under the MIT license (`LICENSE-human-eval`, `LICENSE-gsm8k`). The prompts have been extended with an answer instruction.
