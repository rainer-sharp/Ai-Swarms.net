# Run: code checks in tasks on hardware

**English** · [Deutsch](de/report-checks.md)

6 Dec 2026. A check of the code checks in tasks ([cooperation](../spec/cooperation.md) § 2.5, stage 1) with real models: do the hidden input/output pairs work in normal operation, do they separate a strong creator from weak ones, and does casting follow?

## Setup

- **Network:** a coordinator without a model of its own (`cooperation.selection: bandit`, canaries off, so that only the checks and the verifier verdicts feed the profile) and a provider as separate processes on one machine, in a private test network of their own.
- **Models,** all with the skills `code.python` and `general`, on one machine:

  | Model | Server |
  |---|---|
  | Inkling-2-Mini (Q4_K_M) | llama.cpp |
  | gemma3:4b | Ollama |
  | llama3.1:8b | Ollama |

- **Tasks:** 14 coding tasks (intervals, Roman numerals, palindromes, flattening, second largest value, Caesar cipher, chunks, run-length encoding, durations, brackets, n-th prime, word frequencies, spiral order, Luhn check; German or English) with 3 to 6 hidden cases each, 70 in total, including edge cases and expected exceptions. Every task ran once with `parallel` (three drafts and a synthesis) and once with `draft_verify_synthesize`, 28 requests in total. `max_tokens` 6144, deadline 600 s.
- **Cases** go only to the coordinator in the body (`swarmainet.checks`); the prompt asks for the function and nothing else. The script checks every case against a reference solution before the run (`--selftest`).
- **Results:** [`results-checks.jsonl`](results-checks.jsonl) (one line per request: steps with role, agent, verdict and `check`; no texts, no peer IDs). Script: [`scripts/checks_hw.py`](scripts/checks_hw.py). Code state `c4377f4`.

## Results

All 28 requests were answered, in 26 minutes (median 48 s per request: `parallel` 60 s, `draft_verify_synthesize` 36 s).

**Final answers:** 27 of 28 passed all cases (`parallel` 14/14, `draft_verify_synthesize` 13/14).

**Creators** (every checked step):

| Model | Drafts passed | Syntheses passed | Wrong drafts: cases right |
|---|---|---|---|
| Inkling-2-Mini | **23/23** | 20/20 | – |
| gemma3:4b | 14/17 | 1/1 | 2 of 6, 5 of 6, 5 of 6 |
| llama3.1:8b | 11/16 | – | 4 of 5, 4 of 6, 4 of 5, 2 of 3, 3 of 6 |

**Verifiers** (`draft_verify_synthesize`), verdict against the check of the reviewed draft:

| Model | Wrong draft flagged | False alarm | Right draft accepted | Wrong draft missed |
|---|---|---|---|---|
| Inkling-2-Mini | – | 1 | 1 | – |
| gemma3:4b | – | 3 | 1 | – |
| llama3.1:8b | 0 | 3 | 4 | 1 |

**Casting** in `draft_verify_synthesize`: in the first half of the run, Inkling was the creator for 3 of 7 requests, gemma3:4b for 3, llama3.1:8b for 1; in the second half Inkling for 6 of 7, llama3.1:8b for 1, gemma3:4b for none.

Profile at the end (`code.python`, Glicko-2, start value 1500):

| Model | r | RD | matches |
|---|---|---|---|
| Inkling-2-Mini | 2058 | 106 | 43 |
| gemma3:4b | 1750 | 106 | 18 |
| llama3.1:8b | 1628 | 95 | 16 |

## What the results show

- **The checks work in normal operation.** Every draft and every synthesis was checked in the sandbox, without errors or limits hit; the models only saw the prompt.
- **They separate the strong creator from the weak ones, also where a verifier cannot.** Inkling passed all 43 checked steps, gemma3:4b 15 of 18, llama3.1:8b 11 of 16. The wrong drafts were plausible code that fails at edge cases (`parse_duration` with empty input, Luhn with a non-digit, ties in word frequencies).
- **Casting follows.** Within 28 requests, the creator in `draft_verify_synthesize` moved to Inkling (3 of 7 in the first half, 6 of 7 in the second); its rating rose to 2058, the small models stayed clearly below.
- **The small verifiers are of no use here.** llama3.1:8b and gemma3:4b judged in 0.3 to 2.5 s, Inkling in 27 to 36 s. Of 8 `issues` verdicts, 7 were false alarms on drafts that passed; the only wrong draft that reached a verifier (`luhn` by gemma3:4b, 5 of 6 cases) was accepted by llama3.1:8b. This is the only final answer that failed, and the answer said so (“antwort besteht 5 von 6 prüffällen”). The checks now record such verdicts objectively: false alarms and misses enter the verifier statistics.
- **The false alarms did no harm:** each led to a revision by Inkling that still passed. They cost time: requests with a revision took 55 s in the median, those without 8 s (partly because the small models draft faster).
- **A failure falls back correctly:** once (`spiral`, `parallel`) the synthesis of Inkling stopped at the token limit after 160 s; gemma3:4b took over the synthesis and passed.

## Limits

- **One run, one strong model.** With only one strong creator, `parallel` always had at least one passing draft, and the synthesis never made a passing draft worse or repaired a failing one; whether choosing the passing draft (stage 2) pays off cannot be seen here.
- **Syntheses count as creator matches.** Inkling did most syntheses, so its 43 matches include 20 syntheses that mostly adopt a draft.
- **Few verifier verdicts per model** (2 to 8) and only one wrong draft reviewed: the verifier statistics show a direction, not rates.
- **Tasks written for this run,** with a reference solution each; they are typical requests, not a benchmark.
- **Sandbox only on Linux** (`bwrap`); without a sandbox the node answers without checks (`unavailable`).

## Conclusion

Code checks in tasks behave on hardware as specified: the cases stay with the coordinator, every draft is checked in the sandbox, the result enters the profile, and casting moves to the creator whose code passes. They also expose what verifier verdicts alone would not: here the small verifiers raised mostly false alarms and missed the one real error. An objective check of real requests is a stronger signal for the competence profile than a verifier's opinion.
