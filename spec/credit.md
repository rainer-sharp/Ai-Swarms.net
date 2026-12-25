# Mutual credit (phase 4)

**English** · [Deutsch](de/credit.md)

Status: **draft**, stages 1 and 2 implemented (accounts and display; admission with credit limit and unchoking, on by default), stage 3 in part (bonuses; relay receipts for the time of a slot). Makes the incentives of the [concept](../docs/concept.md#trust-incentives-and-sybil-protection) concrete: every node keeps an account per peer and serves foreign peers only as far as they have given something back, without a currency, a global balance or a central authority.

Today a provider with `accept_public_tasks` serves every foreign peer within its resource limits (slots, time windows, GPU minutes). Whoever only requests and never provides costs the others computing time without limit, and new identities cost nothing ([threat model](threat-model.md): free riders, Sybil). The data for a settlement already exists: since phase 1, every subtask produces a receipt signed by coordinator and provider (`internal/receipt`), and `GET /api/status` shows given and received work per peer.

**Goals**

1. A foreign peer that only takes gets only a small, limited share of a provider's capacity.
2. Whoever contributes gets more in return, from the same peers, without anyone having to trust a third party.
3. Newcomers can get started: a small credit and a share of capacity for strangers.
4. No global state: every node computes its accounts from its own receipts and decides alone.
5. Own and trusted devices are not restricted; accounts are kept there only for display.

**Non-goals:** a currency or token, prices, payments between people; a global ranking of nodes; enforcement beyond refusing work.

## 1. Terms

| Term | Meaning |
|---|---|
| **Unit** | the measure of work in a receipt (§ 2) |
| **Account** | a node's balance with one peer: units the peer gave minus units it received (§ 3) |
| **Credit limit** | how far a peer's balance with me may fall below zero before I refuse further work (§ 4) |
| **Unchoking** | serving peers without credit (strangers and peers beyond their limit) anyway, from a shared time budget (§ 5) |
| **Clearing** | settling balances along a cycle of peers that trust each other (§ 7) |

## 2. Units

A unit is computed from what both sides signed in the receipt; nothing else counts.

- **Basis:** `units = (completion_tokens + prompt_tokens / 4) / 1000`. Generating tokens costs more than reading them; the factor ¼ is a rough average over local models and is the same for everyone.
- **Only successful work:** receipts with status `failed` count zero.
- **No weighting by model size** in the first version: the coordinator cannot check which model really answered. A provider that offers a small model as a large one is caught by the competence profile, not by the account.
- **Plausibility:** the coordinator writes the receipt and signs first ([protocol](protocol-v0.1.md) § 4.4). It takes over the token counts reported by the provider only up to upper bounds that both sides can compute from the subtask: `completion_tokens` at most the `max_tokens` of the subtask (not for transcriptions, which have their own limit), `prompt_tokens` at most the bytes of the subtask as JSON plus 1024. Above that it writes the bound; the provider countersigns either the reported or the capped counts. The length of the result is not a usable bound: the coordinator usually does not see the reasoning of a thinking model, which counts towards `completion_tokens`.

Bonuses (§ 6) multiply units; they are local decisions of the node that receives the work and are not signed by the provider.

## 3. Accounts

Every node computes its accounts from its own receipt store:

```
balance(me, P) = units received from P  −  units given to P   (+ bonuses I granted P)
```

- *Given:* receipts where I was the provider and P the coordinator. *Received:* receipts where P was the provider and I the coordinator. A negative balance means that P has received more from me than it gave.
- The account belongs to the **identity** (peer ID), not to the network. A node that takes part in several networks with its own key per network (P2P layer § 9) has separate accounts there; that is intended, so that open and private participation cannot be linked.
- Old work fades: a unit loses half of its value after `credit.half_life_d` days (default 90), so that a peer cannot live forever on early contributions and the store does not need to keep everything.
- Receipts are only kept locally (`receipts.jsonl`); accounts are never published.
- The store does not grow without bound: receipts older than `credit.receipt_retention_d` days are dropped (default: eight half-lives, 720 days with `half_life_d` 90; after that a receipt counts for less than 0.4 % of its value; without fading there is no age limit), and above `credit.max_receipts` (default 100,000) the oldest are dropped. The node prunes at the start and once a day, and when the maximum is exceeded by a tenth; it then rewrites the file atomically. A running node keeps dropped receipts in its accounts until the next start.
- When loading, the node only takes receipts signed by both sides, each once. Invalid lines and an incomplete end of the file (for example after a crash while writing) are saved to `receipts.jsonl.damaged` and removed from the store.

## 4. Credit limit and admission

When a foreign peer P asks for work, the provider checks, before the resource manager (REM):

```
admit if  given_by(P) > 0  and  balance(me, P) > −limit(P)
otherwise only via unchoking (§ 5)
limit(P) = min(credit.max_units, credit.newcomer_units + credit.growth · given_by(P))
```

`given_by(P)` is the units P has provided to me (faded as in § 3). A peer that has worked for me may therefore owe me more; the newcomer credit is its head start beyond that. A peer that has never provided anything to me gets work only via unchoking, however many identities it has.

- **Who is exempt:** own agents, `trusted_peers` and members of a private network (PSK) are never refused because of their account. In membership networks the default is the same; `credit.members: true` subjects members to the limit as well (e.g. large groups).
- **Refusal:** a refused subtask counts like a busy provider (`ErrBusy` at the coordinator): the coordinator tries another candidate and does not rate the provider as failed. The refusal names the reason (`kredit ausgeschöpft`), but not the balance.
- **Running work** is not interrupted when a limit is reached during a task; the check applies to the next subtask.
- **Default values:** `newcomer_units` 20 (roughly 20 short answers), `growth` 2, `max_units` 2000; `credit.enforce: false` only shows the accounts.

## 5. Newcomers and unchoking

Without help, a new node could never get work done in the open network: it has no credit with anyone, and it can only earn credit if someone gives it tasks.

1. **Unchoking:** peers that have not provided anything to me yet and peers beyond their limit share a time budget: on average at most `credit.unchoke_share` (default 10 %) of the slot time, at the same time at most that share of the slots (rounded up, at least one), at most one subtask per peer at a time, in order of arrival. The budget refills continuously and saves up for at most 10 minutes; a subtask is charged with its running time when it ends. All strangers together thus get a fixed share, however many identities they create ([simulation](../bench/report-credit-sim.md)). Like optimistic unchoking in BitTorrent, this lets new nodes show what they can do.
2. **Newcomer credit** (§ 4): once a peer has provided something, its limit starts at `newcomer_units` above twice its contribution.
3. **Earning by work:** a new node with a model earns credit by serving others; canary tasks and reviews also produce receipts (proof of useful work, concept).

## 6. Rewards

The concept asks for rewards by contribution instead of by volume. Two kinds: **bonuses** weight the receipts of subtasks by the quality of the work, and **relay receipts** credit relays for keeping nodes reachable.

### 6.1 Bonuses

Bonuses are local factors on the units of a receipt, set by the node that received the work (the coordinator). They are not signed by the provider and are not sent to anyone; a provider only notices that a node serves it more generously.

| Bonus | When | Factor |
|---|---|---|
| quality | the result passed an objective check (canary, code check of [cooperation](cooperation.md) § 2.5, feedback with `objective`), or a verifier that is reliable in this skill (cooperation § 2.2) judged it `ok` | × 1.5 |
| rarity | at the time of the task, at most two providers known to the coordinator offered the skill, the provider already has a rating in this skill in the competence profile, and the result has no negative signal (no failed objective check, no `issues` of a reliable verifier) | × 1.5 |
| verifier | an objective check later confirmed the verdict (a hit, or a correct `ok`) | × 1.5 |
| failed check | the result failed an objective check | × 0.5 |

1. Only receipts of foreign providers get bonuses; trusted peers are exempt from the credit anyway (§ 4).
2. Factors of one receipt multiply; the product MUST stay between × 0.5 and × 2. Each bonus counts at most once per receipt.
3. Signals may arrive long after the receipt (feedback, code checks of a job). The node books the difference at the time of the receipt, so a late bonus fades like the work itself (§ 3).
4. Being adopted as the final answer earns nothing: with the pattern `single` that would apply to almost every answer and only raise all units (§ 10, question 6).
5. The node keeps its bonuses in a local journal next to the receipts, so the accounts survive a restart.

### 6.2 Relay receipts

Relays (P2P layer § 6) keep nodes behind NAT reachable. What they contribute is not bytes: relayed connections are limited to a few MiB and minutes and mostly serve to set up a direct connection by hole punching (§ 10, question 4). A relay receipt therefore counts **the time of a reservation** and **the relayed connections**:

`units = seconds / 86400 + 0.01 · circuits`

– one unit per day of a held relay slot, a hundredth per relayed connection.

1. **Only in the open network.** Private and membership networks keep relaying among their participants without accounting.
2. The node that holds the reservation (client) is the coordinator of the receipt, the relay its provider: the relay provided the work. The receipt is a [receipt](protocol-v0.1.md) § 4.4 with `kind: relay`, `relay_seconds` and `circuits` instead of tokens.
3. **Period:** the client sends a receipt for the elapsed time about every hour while it holds the reservation, and when it gives it up; one receipt covers at most two hours. Without an answer it repeats the receipt unchanged; if the relay refuses, the time of this receipt is dropped.
4. **Plausibility:** both sides know the reservation. The client counts the time it held the slot and the relayed connections it saw; the relay countersigns only if the reservation existed in this time and the client does not claim more connections than the relay relayed. A client may claim less. Periods MUST NOT overlap; the relay answers a repeated receipt with the countersignature it already gave.
5. **Enforcement:** a relay MAY refuse to renew the reservation of a client that supports relay receipts but has not acknowledged more than two hours of its reservation. Clients that do not know the protocol yet are not refused, so that older nodes keep working. The refusal must leave a client a way back: unacknowledged time counts only within an uninterrupted reservation, otherwise a client that was offline would stay locked out.

## 7. Clearing over third parties (later stage)

Accounts are bilateral. If A works for B, B for C and C for A, every node is in credit with one peer and in debt with another, although each has contributed. Clearing settles such cycles:

1. A node finds a cycle in which every pair trusts each other (each is in the other's `trusted_peers` or in a common membership network) and each owes the next.
2. Every participant signs a *clearing record* for the smallest debt on the cycle: “A’s debt to B is reduced by x units”, with the IDs of all participants and an expiry.
3. Only when all signatures are present does each node book the record; otherwise nothing changes. Own records of a provider without the coordinator's signature (§ 8) do not count for clearing.

Strangers are never part of a cycle: clearing transfers trust, and the concept requires that trust come from one's own experience and from peers one trusts. Clearing is optional and comes after the bilateral accounts have been measured.

## 8. Threats

| Threat | Countermeasure |
|---|---|
| Free riders (only requesting) | credit limit per peer; beyond it only unchoking |
| Many new identities (Sybil) to get newcomer credit again and again | peers that have provided nothing share one time budget (unchoking), so new identities gain nothing; in the simulation a Sybil attacker with a new identity per request got 10 % of the capacity instead of 64 % |
| Fake receipts between two own identities | accounts count only one's own receipts; units with third parties never transfer without clearing among trusting peers |
| Inflated token counts by the provider | the coordinator signs the receipt and caps the counts at `max_tokens` and the size of the subtask (§ 2) |
| Coordinator does not sign the receipt to avoid debt | the result goes out before the receipt (protocol § 4.4), so the provider books the work from its own record even without a signature: its account is its own view. If no receipt arrives within 30 s, or one that does not match its work (digest, token counts, `finished_at`) or is not validly signed, the provider stores an own record signed only by itself (without `coordinator_sig`, tokens at the plausible upper bounds of § 2, `finished_at` its own time) and books it like a receipt. The account shows these records separately (`own_records`), so that the operator can see which peers do not acknowledge. Signatures matter only for clearing (§ 7) |
| Working badly but much (spam answers) | units only for successful work, malus for failed checks, the competence profile chooses others |
| Linking identities through accounts | accounts stay local and per identity; clearing only among peers that trust each other |
| Refusal as a covert denial of service | refusals count as busy, not as failures; the coordinator tries others |

## 9. Implementation in stages

1. ✅ **Accounts and display:** units, fading, `balance` and `limit` per peer from the receipt store, one set of accounts per own identity (network); `GET /api/credit` and the web UI show them, with `exempt` for trusted peers and `over_limit` for peers beyond their limit. Settings `credit.half_life_d`, `newcomer_units`, `growth`, `max_units`. No refusals yet: measuring what accounts would look like in the open network.
2. ✅ **Admission:** credit check before the REM for foreign peers (`internal/credit`, accounts kept up to date with every receipt), unchoking as a time budget shared by strangers and peers beyond their limit (revised after the simulation, § 5); refusal `kredit ausgeschöpft`, which the coordinator treats as busy; token counts capped at the coordinator (§ 2). Settings `credit.enforce` (default on), `unchoke_share`, `members`.
3. **Rewards:** ✅ bonuses for quality, rarity and verifiers and a deduction for failed checks, from the competence profile and the checks (§ 6.1); ✅ relay receipts by reservation time (§ 6.2, [implementation](../docs/relay-receipts-implementation.md)), hardware test pending; ⏸ counting relayed connections at the client (`circuits` is sent as 0) and refusal of renewal for clients that do not acknowledge (rule 5).
4. **Clearing** among trusting peers.

**Gate:** in a simulation with honest nodes, free riders and Sybil identities, free riders and Sybil identities get at most `unchoke_share` of the capacity (plus the initial budget) and honest nodes get at most 2 percentage points fewer of their requests answered than without attackers (✅ [simulation](../bench/report-credit-sim.md)); on hardware with at least three nodes in the open test network, a peer that only requests is limited, and one that also provides is served (✅ [hardware test](../bench/report-credit-hw.md)).

## 10. Questions (all decided)

1. ~~**Units**~~ – *decided:* no factor per model class. The coordinator cannot check which model answered, so a factor would reward claiming a large model. Quality pays off through the competence profile and the quality bonus (§ 6), not through the token count.
2. ~~**Newcomer credit and Sybil**~~ – *decided, revised after the simulation:* the first decision gave every unknown peer a newcomer credit of its own; in the simulation that did not limit a Sybil attacker at all. Unknown peers now share the unchoking budget (§ 5); the newcomer credit is the head start of peers that have provided something. A guarantee by a trusted peer may come later.
3. ~~**Membership networks**~~ – *decided:* no limit among members by default; `credit.members: true` subjects members to the limit (large groups). The setting comes with stage 2.
4. ~~**Relay receipts**~~ – *decided, revised before stage 3:* the first decision counted bytes per circuit. Relayed connections are limited to a few MiB and minutes (they mostly set up hole punching), so at 1 GiB per unit a circuit would be worth at most 0.008 units; libp2p also does not count bytes per peer. Relays are credited by the time of a reservation and the number of relayed connections instead, acknowledged about every hour (§ 6.2).
5. ~~**Display**~~ – *decided:* a user sees their own accounts, as in stage 1, only via localhost (`GET /api/credit`, web UI). This hardly invites gaming: accounts stay local, and a refusal does not name the balance.
6. ~~**Quality bonus**~~ – *decided:* only for checked results (objective check or `ok` of a reliable verifier), not for being adopted as the final answer, which with `single` applies to almost every answer.
7. ~~**Rarity bonus**~~ – *decided:* skills are self-declared, so rarity alone would invite claiming rare skills. It counts only if the provider already has a rating in the skill and the result has no negative signal.
