# Run: canary tasks on hardware

**English** · [Deutsch](de/report-canary.md)

2 Dec 2026. A check of stage 6 of the [cooperation spec](../spec/cooperation.md#23-canary-tasks) with real models: do canaries go out during normal operation and get recorded, does what they say about a model match how it does on real tasks, and does casting by profile follow?

## Setup

- **Network:** a coordinator without a model of its own (`cooperation.selection: bandit`) and a provider as separate processes on one machine, in a private test network of their own. The provider offers five models:

  | Model | Server | Skills |
  |---|---|---|
  | Qwen3.8 Flash | vLLM, on another machine | `general`, `reasoning.math` |
  | llama3.1:8b | Ollama, on a third machine | `general` |
  | phi4-mini | Ollama, on a third machine | `general` |
  | gemma3:4b | Ollama, on a third machine | `general` |
  | mathstral:7b | Ollama, on a third machine | `reasoning.math` |

  No model states a `strength`; the profile starts the same for all of them.
- **Tasks:** 80 tasks one after the other, each with the pattern `draft_verify_synthesize`. Every second one is a word problem with a whole number as the solution (`reasoning.math`, worded differently from the canaries, German or English). The others are short general questions (`general`).
- **Casting:** the coordinator picks creator and verifier by profile.
- **Real tasks:** the draft of the creator comes from the trace, and its last number is compared with the solution.
- **Canary rate raised for the measurement:** `canary_rate` 0.25 and `canary_newcomer_rate` 0.5 instead of 0.05 and 0.2, so that enough canaries come together in 80 tasks.
- **Results:**
  - [`results-canary-tasks.jsonl`](results-canary-tasks.jsonl): tasks and steps.
  - [`results-canary.jsonl`](results-canary.jsonl): canaries, from the coordinator's log, peer IDs removed.
  - Script: [`scripts/canary_hw.py`](scripts/canary_hw.py).
  - Code state `7ba8dd3` plus one log line per canary.

## Results

All 80 tasks were answered, with a median of 9.5 s and 22 minutes in total. 49 canaries went out, and all of them were answered and recorded; none was left without a signal.

| Model | Creator: picked | Creator canaries right | Real word problems right | Verifier: picked | Verifier canaries right |
|---|---|---|---|---|---|
| Qwen3.8 Flash | 58 | **14/14** | **37/37** | 10 | **5/5** |
| mathstral:7b | 3 | 0/1 | 1/3 | 37 | 4/9 |
| llama3.1:8b | 6 | 1/3 | – | 6 | 1/3 |
| phi4-mini | 6 | 0/3 | – | 20 | 3/5 |
| gemma3:4b | 7 | 0/3 | – | 7 | 1/3 |

Real word problems only went to models with `reasoning.math`, so the general models have no comparison value.

Profile at the end (creators, Glicko-2):

| Model | Skill | r | RD | Matches |
|---|---|---|---|---|
| Qwen3.8 Flash | `reasoning.math` | 1941 | 130 | 14 |
| llama3.1:8b | `general` | 1421 | 190 | 3 |
| mathstral:7b | `reasoning.math` | 1325 | 248 | 1 |
| phi4-mini | `general` | 1216 | 190 | 3 |
| gemma3:4b | `general` | 1216 | 190 | 3 |

Creator picks of Flash per 20 tasks: 13, 12, 18, 15.

## What the results show

- **Canaries work in normal operation.** Their overhead is invisible in the run: they go out after the task and do not delay the answer.
- **Canaries and real tasks agree.**
  - Flash solved every canary and every real word problem.
  - mathstral was wrong in both most of the time.
  - The small general models got their calculations wrong in 8 of 9 canaries. Their errors were either off by a little (17,543 instead of 17,563) or answers that ignore the instruction to give only the number.
- **Casting follows the profile.** After the first canaries, Flash is the creator in most tasks; in the second half in 33 of 40.
  - The small models still get a chance now and then on general questions. With three canaries each they are still uncertain (RD 190), and the general questions give no other objective signal. Thompson sampling gives such agents their opportunities by design.
  - With more canaries this share shrinks further.
- **A weak verifier does no harm, because it is not trusted.**
  - On word problems, the verifier has to come from another family than the creator. When Flash drafts, mathstral is the only candidate, so it was picked 37 times.
  - On real tasks it called 12 of Flash's 37 correct drafts wrong.
  - Its verifier canaries show the same: it missed 4 of 6 wrong drafts and rejected 1 of 3 right ones. Its balanced hit rate is about 49 %, below the threshold of 60 %, so its verdicts do not move any rating.
  - Flash's rating rests only on canaries and was not pushed down by the false alarms.
  - Flash as verifier judged mathstral's three drafts right: it flagged the two wrong ones and accepted the correct one.

## Limits

- **Rate raised:** with the defaults (5 %, newcomers 20 %), the same number of canaries takes about five times as many tasks.
- **One run, few canaries per small model** (three to nine). The numbers show the direction, not exact rates.
- **No manipulation on hardware:** all models were honest. The manipulation tests (saboteur, false-alarm verifier) exist as simulation ([§ 10](../spec/cooperation.md#10-gate-and-measurement)).
- **Only arithmetic:** canaries check `general` and `reasoning.math`. Code needs the sandbox (phase 4).
- **Answers to canaries are not stored.** Only the number read from them is. A model that writes more than the number can be counted wrong because the last number in its text is not the result. This happened for some answers from phi4-mini (90 and 143 instead of five-digit results). That is consistent with the instruction “reply with the number only”, but it mixes arithmetic and following instructions.

## Conclusion

On hardware, canaries behave as specified: they go out at the configured rate, are recorded as an objective signal, and separate a strong model from weak ones within a few tasks. What they say matched the real tasks: 14/14 and 37/37 for Flash; mostly wrong for mathstral (0/1 canaries, 1/3 real). A weak verifier that is cast for lack of alternatives stays without influence on the ratings, thanks to the balanced hit rate.
