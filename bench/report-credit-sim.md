# Simulation: mutual credit against free riders and Sybil identities

**English** · [Deutsch](de/report-credit-sim.md)

6 Dec 2026. The simulation part of the gate of the mutual credit ([credit](../spec/credit.md) § 9): do free riders and an attacker with ever new identities get only a limited share of the capacity, and do honest nodes keep their throughput?

## Setup

- **Code:** the real accounts and admission of the node (`internal/credit`: `Ledger`, `Gate`) with a simulated clock, one step per second. Test: `TestCreditSimulation` in [`internal/credit/sim_test.go`](../internal/credit/sim_test.go); the normal test run checks a 2-hour version, `SWARMAINET_CREDIT_SIM_OUT=<file>` runs the full one. Code state `1e4c96f` plus the revised admission.
- **Network:** 8 honest nodes, each with 2 foreign slots; every subtask takes 10 s and is worth 1 unit. Together, the honest nodes request 60 % of the capacity (Poisson), only from the other nodes. They do not trust each other, so the credit applies among them too (the worst case; trusted peers are exempt in practice).
- **Attackers,** each with requests beyond the capacity:
  - **Free riders:** 4 nodes with a fixed identity, each requesting 50 % of the capacity, providing nothing.
  - **Sybil:** one attacker with a new identity for every request, requesting 100 % of the capacity (about 138,000 identities per run).
- **Coordinator:** tries the providers in random order every second and gives up after 120 s; a refusal counts as busy.
- **Settings:** the defaults (`newcomer_units` 20, `growth` 2, `unchoke_share` 0.1, `half_life_d` 90).
- **Variants of the admission:**
  - **without credit**;
  - **first version** of stage 2: newcomer credit for every identity, unchoking for peers beyond their limit over `ceil(share · slots)` slots;
  - **budget only beyond the limit:** as the first version, but unchoking as a time budget;
  - **gate** (as implemented now): peers that have provided nothing to the provider yet and peers beyond their limit share a time budget, on average at most 10 % of the slot time, at the same time at most 10 % of the slots (rounded up) and one subtask per peer.
- **Runs:** 24 h simulated time per setup, 5 seeds, 50 runs. Results: [`results-credit-sim.jsonl`](results-credit-sim.jsonl) (one line per run).

## Results

Ranges over the 5 seeds. “Answered” is the share of their requests the honest nodes got answered within 120 s; “attackers” is the share of the whole slot time they used.

| Setup | Honest answered | Honest p95 wait | Attackers |
|---|---|---|---|
| honest only | 100 % | 0 s | – |
| free riders, without credit | 37.4–37.9 % | 113 s | 77.3–77.5 % |
| free riders, first version | 84.6–86.2 % | 104 s | 48.2–49.1 % |
| free riders, budget only beyond the limit | 99.6 % | 1–2 s | 10.5 % |
| **free riders, gate** | **99.99–100 %** | 3–4 s | **10.05 %** |
| Sybil, without credit | 61.1–61.6 % | 111 s | 63.1–63.3 % |
| Sybil, first version | 61.1–61.6 % | 111 s | 63.1–63.3 % |
| Sybil, budget only beyond the limit | 61.1–61.6 % | 111 s | 63.1–63.3 % |
| **Sybil, gate** | **100 %** | 3–4 s | **10.05 %** |
| honest only, gate | 100 % | 0 s | – |

The gate allows the attackers `unchoke_share` plus the starting budget, 10.07 % over 24 hours; honest nodes may lose at most 2 percentage points against “honest only”. Both are met in every run.

## What the results show

- **Without credit, whoever asks most gets most.** Four free riders took 77 % of the capacity, and the honest nodes got only 38 % of their requests answered.
- **The first version of stage 2 failed the gate twice.** Rounding up the unchoking slots gave peers beyond their limit one of two slots, half of the capacity: free riders still got 49 %. And a newcomer credit per identity does not limit an attacker who changes identities: every new identity starts with a full credit, so the Sybil attacker got exactly as much as without credit.
- **A time budget instead of slots fixes the first problem,** but not the second: with the budget only beyond the limit, free riders dropped to 10.5 % (the 0.5 % above 10 % is their newcomer credit), the Sybil attacker kept its 63 %.
- **The gate fixes both:** because peers that have provided nothing share the same budget, all attackers together get 10 % of the capacity, however many identities they create. The honest nodes got practically all their requests answered.
- **Honest nodes do not need the budget for long:** among honest nodes only, the gate answered 100 %. At the start every node is a stranger to every other; after the first subtask in each direction they serve each other freely.
- **The price for honest nodes is a short wait:** the 95th percentile rose from 0 to 3–4 s, because the attackers’ 10 % sometimes occupy a slot that an honest request wanted.

## Limits

- **A model, not a network:** uniform subtasks (10 s, 1 unit), no network latency, providers chosen at random, a new attempt every second (the coordinator waits 1 to 8 s). Results of subtasks play no role.
- **Honest nodes with constant demand** that do not trust each other. Fading (half-life 90 days) plays no role in 24 hours.
- **Attackers without a model.** An attacker that also provides gets credit like an honest node; that is intended (it then contributes).
- **10 % is a share per provider.** An attacker who reaches many providers gets 10 % of each; the gate limits the share of the capacity, not the absolute amount.
- **The hardware part of the gate** followed on three computers in the open test network ([hardware test](report-credit-hw.md)).

## Conclusion

The simulation found two flaws in the first version of the admission and confirmed the revised one: free riders and Sybil identities together get at most the unchoking share of 10 %, and honest nodes keep their throughput. The simulation part of the gate is met; the hardware part is met too ([hardware test](report-credit-hw.md)).
