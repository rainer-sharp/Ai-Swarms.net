# Run: availability when providers fail

**English** · [Deutsch](de/report-failover.md)

1 Dec 2026. The measurement for the claim in the [measurement plan](../spec/measurement-plan.md#availability-failover-between-providers): if each of *k* providers of an ability is unavailable a share *u* of the time, does the swarm answer the share 1 − *u*<sup>*k*</sup> that redundancy allows, and is a provider that comes back used again quickly?

## Setup

- **Outages:** each provider fails independently of the others according to a fixed schedule with seed 1, *u* = 0.2 planned (exponentially distributed periods, mean 4:1 up to down). Kinds in turn: node gone (crash or stop, then restart with the same identity and port), refusal by the resource manager (pause), backend error. Crashes during a running task occur on their own.
- **Requests** at a fixed rate, independent of how long earlier requests take, each with a deadline; the coordinator has no model of its own and may only use the *k* providers (`X-SwarmAiNet-Agents`). Answered means: an answer within the deadline.
- **Simulation:** nodes in one process, test backends with 300 ms latency; 120 s per setup, a request every 150 ms (800 per setup), deadline 5 s. [`internal/node/failover_test.go`](../internal/node/failover_test.go), runs with `SWARMAINET_FAILOVER_OUT=<dir>`.
- **Hardware:** a coordinator and *k* providers as separate processes on one machine, in a test network of their own; all providers offer the same Qwen3.8 Flash (vLLM, on another machine), each through a proxy that can be blocked. Outages by `kill -9`, `SIGTERM`, pause via the API and blocked backend; 300 s per setup, a request every 2 s (150 per setup), deadline 60 s. [`scripts/failover_hw.py`](scripts/failover_hw.py).
- Results: [`results-failover-sim.jsonl`](results-failover-sim.jsonl), [`results-failover-hw.jsonl`](results-failover-hw.jsonl) (peer IDs replaced). Code state `b037172` plus the measurement code.

## Results

| Stage | *k* | Requests | Answered | 95 % | Target 1 − *u*<sup>*k*</sup> | Time with all *k* gone | Answered while at least one was available | Latency median / P95 (ms) | Back in use after restart (median / max) |
|---|---|---|---|---|---|---|---|---|---|
| Simulation | 1 | 800 | 79.1 % | [76.2; 81.8] | 80.0 % | 22.1 % | 94.4 % | 302 / 303 | 0.1 / 0.1 s |
| Simulation | 2 | 800 | **96.6 %** | [95.1; 97.7] | 96.0 % | 3.0 % | 99.0 % | 302 / 303 | 0.1 / 0.1 s |
| Simulation | 3 | 800 | **99.2 %** | [98.4; 99.7] | 99.2 % | 0.5 % | 99.5 % | 302 / 303 | 0.1 / 0.3 s |
| Hardware | 1 | 150 | 84.0 % | [77.3; 89.0] | 80.0 % | 22.7 % | 99.1 % | 687 / 1,265 | 0.8 / 1.5 s |
| Hardware | 2 | 150 | 92.7 % | [87.3; 95.9] | 96.0 % | 6.0 % | 98.6 % | 639 / 1,012 | 1.1 / 1.7 s |
| Hardware | 3 | 150 | 98.0 % | [94.3; 99.3] | 99.2 % | 1.3 % | 99.3 % | 692 / 950 | 1.6 / 3.1 s |

“Time with all *k* gone” is the share of requests that started while all providers were down according to the schedule; the planned value is *u*<sup>*k*</sup> (20 %, 4 %, 0.8 %). Latency is that of answered requests without an outage at the start.

## What the results show

- **With a second and third provider, availability rises as far as redundancy allows.** In the simulation the swarm reaches exactly the target: 96.6 % with two, 99.2 % with three providers, against 79 % with one. Failing over costs no noticeable time: with an outage at the start, the median latency stays at 302 ms, the 95th percentile at about two backend calls (604 ms).
- **On hardware, almost all lost requests fall into times when all providers were gone at once.** While at least one provider was available, the swarm answered 98.6 to 99.3 % of the requests. With only 15 to 22 outages per setup, the schedule had more overlap than planned (6.0 % instead of 4 % for two providers), so the answered share stays below the target.
- **A provider that comes back is used again within seconds:** in the simulation after 0.1 to 0.3 s, on hardware after 0.8 to 3.1 s (start of the process, connection, announcement, first task).
- **What is still lost while a provider is available:** requests whose provider fails *during* the task, when no other one is free at that moment; and, with a single provider, requests during a node outage – the coordinator only waits for a provider that refuses, not for one that is gone. With one provider on hardware, refusals were bridged by waiting (hence 84 % and a median of 18 s for answers during an outage), node outages were not.

## Conclusion

**Simulation: criterion met.** For two and three providers, the lower bound of the 95 % interval (95.1 % and 98.4 %) lies less than 2 percentage points below the target (96 % and 99.2 %), and every restarted provider was used again within 0.3 s.

**Hardware: criterion missed as formulated.** The lower bounds (87.3 % and 94.3 %) lie further below the target. The cause is the short run, not the failover: the schedule left all providers down at once more often than planned, and when at least one was available the swarm answered 98.6 % and 99.3 %. The rejoin criterion (30 s) is met with at most 3.1 s.

The claim of the README is thus supported: **with several providers of the same ability, the swarm stays available as far as redundancy allows.** It does not make a single provider more reliable. After the improvement described below, the swarm also bridges short outages by waiting, and redundancy keeps the answers fast.

**Limits:** one seed, one machine for all nodes on hardware (no network between sites), a fast model with short answers; outages are independent of each other, which a power cut or a common backend would not be. A longer hardware run (e.g. 30 minutes per setup) would narrow the intervals.

## After the improvement: retry when providers are gone

The run showed two gaps: with a single provider, the coordinator did not wait for one that had just gone, and a task whose provider crashed while it ran was lost if no other one was free at that moment. Since then, the coordinator also waits briefly and tries again when every candidate was only busy *or temporarily unavailable* (not reachable, connection lost during the task, backend error at the provider), for at most 30 seconds or until the deadline. Both runs were repeated unchanged (same schedule, same seed). Results: [`results-failover-sim-retry.jsonl`](results-failover-sim-retry.jsonl), [`results-failover-hw-retry.jsonl`](results-failover-hw-retry.jsonl).

| Stage | *k* | Answered before | Answered after | 95 % after | Latency with an outage at the start, median / P95 (after) | Back in use (max) |
|---|---|---|---|---|---|---|
| Simulation (deadline 5 s) | 1 | 79.1 % | **90.4 %** | [88.1; 92.2] | 1.8 / 4.5 s | 0.1 s |
| Simulation | 2 | 96.6 % | **99.8 %** | [99.1; 99.9] | 0.3 / 1.9 s | 0.2 s |
| Simulation | 3 | 99.2 % | **100 %** | [99.5; 100] | 0.3 / 0.6 s | 0.3 s |
| Hardware (deadline 60 s) | 1 | 84.0 % | **100 %** | [97.5; 100] | 10.4 / 50.2 s | 0.7 s |
| Hardware | 2 | 92.7 % | **100 %** | [97.5; 100] | 0.7 / 9.9 s | 1.7 s |
| Hardware | 3 | 98.0 % | **100 %** | [97.5; 100] | 0.7 / 2.5 s | 3.1 s |

- **The answered share now lies above the limit 1 − *u*<sup>*k*</sup>,** because the coordinator bridges short outages within the deadline, even when all providers are down at once: with two providers in the simulation, all 24 requests that started in such a moment were answered, on hardware all 9.
- **Redundancy now shows in the latency.** On hardware, with a deadline of 60 s, even a single provider answered every request – but during an outage the answer took 10 s in the median and up to 50 s. With two providers it took 0.7 s in the median, with three 0.7 s and at most 2.5 s in 95 % of the cases.
- **The criterion of the measurement plan is now met in both stages:** the lower bounds (simulation 99.1 % and 99.5 %, hardware 97.5 % each) lie above the targets of 96 % and 99.2 % minus 2 percentage points, and every restarted provider was used again within 3.1 s.
