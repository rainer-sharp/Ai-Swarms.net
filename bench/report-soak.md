# Endurance test: 24 hours with changing participants

**English** · [Deutsch](de/report-soak.md)

30/31 Dec 2026. Do memory, goroutines and files of a node stay bounded when new participants keep coming and going, and does it work without errors meanwhile? The quality of answers was not measured.

**Result:** stable operation without a crash, every chat request answered. The memory criterion was **not fully met**: the credit bonuses are never cleaned up while a node runs (about 11 MiB per day at one request per second). The other large items have an upper bound, which most of them had not reached after 24 hours.

## Setup

- **One computer** of the DGX Spark class, its own open test network on 127.0.0.1 without DNS seed and mDNS, code state after v0.26.0 with the bounds for coordinator and competence profile.
- **Permanent:** a coordinator without models and one fixed provider that trust each other. Both were measured.
- **Changing:** six providers at a time. Every 6 s one ended (alternately SIGTERM and `kill -9`) and a new one **with a new identity** took its place: 14,393 identities in 24 hours, 4,017 of them got work.
- **Artificial backend** with a fixed answer after about 0.2 s; no model and no GPU involved.
- **Load:** about one request per second to the coordinator (chat, every tenth an embedding), plus requests from the changing nodes themselves.
- **Measurement:** every minute memory, threads and open files from `/proc`; Go heap and goroutines via pprof, which exists only in a test build (build tag `soak`). Script: [`scripts/soak_hw.py`](scripts/soak_hw.py), data every 10 minutes: [`results-soak-hw.jsonl`](results-soak-hw.jsonl).

## Results

| Criterion | Result | Met |
|---|---|---|
| Goroutines and open files rise by less than 5 % in the last 12 h | 99 goroutines, 17 and 18 open files, unchanged (median per 2 h) | yes |
| At least 99 % answered, latency at the end not above the start | chat 77,761 of 77,761, embeddings 8,637 of 8,640, changing nodes 4,660 of 4,668; median 204 to 205 ms, unchanged | yes |
| No crash, `profile.json` and peer cache bounded | no crash, no error in the log; `profile.json` at most 87 KB, peer cache at most 2 KB | yes |
| Every rise in memory belongs to receipts, replay protection or DHT entries | no: the credit bonuses rise as well | **no** |

- **Failed embeddings:** all three in the first 30 seconds, before the coordinator knew the provider's embedding model.
- **Failed requests of changing nodes:** all eight after about 26 s with a closed connection. This matches the end of the asking node itself, which lived for about 36 s; it was not proven one by one.
- **Waiting for vanished providers:** 172 of the 4,668 requests of changing nodes (3.7 %) took about 15 s, probably because they had chosen a provider that had just ended and the hedged request starts after 15 s at the earliest. The coordinator's own requests, almost all served by the fixed provider, took at most 350 ms.

### Memory

| | 2 h | 6 h | 12 h | 18 h | 24 h |
|---|---|---|---|---|---|
| Coordinator, RSS (MiB) | 60 | 109 | 150 | 179 | 197 |
| Coordinator, heap (MiB) | 12 | 38 | 59 | 85 | 100 |
| Fixed provider, RSS (MiB) | 49 | 76 | 105 | 120 | 142 |
| Fixed provider, heap (MiB) | 8 | 26 | 52 | 67 | 86 |

Origin according to the heap profiles, in MiB (sampled, so accurate to about 1 MiB; each allocation is assigned by its call path):

| | Coordinator 12 h → 24 h | Provider 12 h → 24 h | Bound |
|---|---|---|---|
| Receipts | 26.7 → 49.6 | 19.2 → 39.5 | `credit.max_receipts`, 100,000 (pruned at 110,000); 86,400 reached |
| DHT entries and peer addresses | 9.0 → 17.2 | 10.1 → 21.1 | expire after 48 h and 24 h at the latest |
| Replay protection | 14.2 → 10.2 | 13.8 → 15.3 | 100,000 entries |
| **Credit bonuses** | **5.4 → 11.2** | – | **none until the restart** |
| Credit accounts | – | 0 → 0.5 | none until the restart |
| Competence profile | 1.5 → 1.0 | – | 2,000 agents |
| Other | 8.1 → 12.6 | 10.1 → 18.6 | see below |

- **Credit bonuses** (`internal/credit`): the node remembers every receipt for its own tasks and every bonus so that a later assessment can still be booked. If the receipt store drops old receipts, these entries stay. The journal `credit-bonus.jsonl` (1.7 MB after 24 h) is never shortened either, not even at the start. *Fixed after this run:* bonuses, journal and accounts are now cleaned up together with the receipts; the run was not repeated.
- **Credit accounts:** one entry per peer the node ever exchanged work with, likewise kept until the restart. Far smaller.
- **Other** is mainly text from decoded messages. It fits the receipts, which keep such text, but the profile does not prove it.
- **Files:** `receipts.jsonl` grew to 61 MB and is bounded like the receipts. The coordinator's log grew by 16 MB per day; the node does not rotate it itself.

## Limits

- **24 hours are too short for the plateau:** receipts would have reached their maximum after about 30 hours, DHT entries after 48. That memory stops rising then follows from the bounds in the code, not from this measurement.
- All nodes ran on one computer: no NAT, no relay, no change of site.
- One request per second for days is far more than a private node sees; the growth per day is accordingly smaller there.
