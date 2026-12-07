# Hardware test: mutual credit in the open test network

**English** · [Deutsch](de/report-credit-hw.md)

7 Dec 2026. The hardware part of the gate of the mutual credit ([credit](../spec/credit.md) § 9): with at least three nodes in the open test network, is a peer that only requests limited, and is one that also provides served? The simulation part is in the [simulation report](report-credit-sim.md).

## Setup

- **Three nodes on three computers in one LAN,** each a fresh instance in the open network `swarmainet`, set up with `swarmainet setup`, code state of v0.14.0. They know each other only from the open network: no `trusted_peers`, no private or membership network, credit with the defaults (`enforce` on, `unchoke_share` 0.1, `newcomer_units` 20, `growth` 2).
  - **Provider:** a DGX-Spark-class computer with Qwen3.8-Flash-Next (FP4, vLLM), `accept_public_tasks`, one slot for foreign tasks (`max_parallel_jobs` 1). Its unchoking budget is therefore 0.1 slot-seconds per second, at most 60 s.
  - **Provider and requester:** a VM with gpt-oss:20b (Ollama on a separate AI server), `accept_public_tasks`.
  - **Requester:** a notebook without models.
- **Warm-up:** the provider first sent tasks to the VM's model, so that the VM had provided something to the provider (0.58 units, credit limit 21.2 units). The notebook never provided anything.
- **Load:** for 10 to 14 minutes at the same time, each with public tasks (`X-SwarmAiNet-Privacy: public`, pattern `single`, `max_tokens` 800) only to the provider's model (`X-SwarmAiNet-Agents`):
  - **notebook:** two parallel requests without pause;
  - **VM:** one request every 10 s, about 40 % of the slot.
- **Measurement:** every 10 s the provider's `GET /api/credit` (budget, accounts), and for every request duration and result at the requester. Script outside the repository; data: [`results-credit-hw.jsonl`](results-credit-hw.jsonl) (nodes named by role, without peer IDs).

## Results

Third run, 892 s at the provider. The first run was discarded (`max_tokens` 150 was too small for the reasoning model), and so was the second (after 4 minutes another user occupied the provider's GPU, and its resource manager refused all foreign tasks).

| | Requester (notebook) | Provider and requester (VM) |
|---|---|---|
| Requests | 19 | 42 |
| Answered | 11 | 39 |
| Refused with `kredit ausgeschöpft` | 2 | 0 |
| Refused for lack of capacity (`keine kapazität`) | 6 | 0 |
| Other failures | 0 | 3 (token limit of the model) |
| Subtasks at the provider (receipts) | 11 | 39 |
| Units received from the provider | 4.0 | 14.8 |
| Admission | only via the unchoking budget | free, without the budget |
| Duration of answered requests | 4 to 99 s | median 9.9 s, at most 92 s (3.6 s alone) |

- **The requester is limited:** as soon as the notebook's load ran, the provider's budget fell from 60 s to 8 s and then stayed between 5 and 17 s: the notebook got only what flowed back at 0.1 s per second. Over the whole run it used about 101 s of slot time (estimated from the budget samples), below the bound of 60 s plus 10 % of 892 s, 149 s. Twice the provider refused it explicitly with `kredit ausgeschöpft`, exactly when the budget was nearly empty.
- **The provider is served:** none of the VM's requests was refused by the credit, and its subtasks did not touch the budget (it stayed full while only the VM was working). The VM used 372 s of the provider's slot time, nearly four times as much as the notebook.
- **The price for the VM is waiting:** with only one slot, the VM had to wait whenever a subtask of the notebook occupied it; its median duration rose from 3.6 s to 9.9 s. That matches the simulation (the honest nodes' p95 wait rose from 0 to 3–4 s with two slots per node).

## Limits

- **Three nodes, one provider, one slot.** The test shows the admission on real hardware and over the real protocol; the share of 10 % over many providers and attackers comes from the simulation.
- **Capacity refusals not attributed:** six of the notebook's requests failed with `keine kapazität` while the budget was full, and the VM got through only about every third request during the same minutes. Either the slot was occupied or the mean GPU utilisation exceeded the resource manager's threshold (60 %) under the test load; the resource manager's state was not recorded. They are not credit refusals (those say `kredit ausgeschöpft`), but they shorten the notebook's side of the measurement.
- **Same LAN:** the nodes found each other via the open network but were connected directly; latency plays no role in the admission.
- **Short runs:** 15 minutes; fading (half-life 90 days) plays no role.

## Conclusion

The hardware part of the gate is met: a peer that has only requested gets the provider's unchoking share and is refused once the budget is used up, and a peer that has provided something before is served freely. Together with the simulation, the gate of credit stages 1 and 2 is met.
