# Priority for own devices (phase 4)

**English** · [Deutsch](de/own-devices.md)

Status: stage 1 **implemented** (`internal/rem/manager.go`, `internal/p2p`), stage 2 **implemented** (`internal/rem/yield.go`); hardware tests of both passed on 2026-12-28; discussion: [issue #19](https://github.com/rainer-sharp/Ai-Swarms.net/issues/19).

A node aborts foreign tasks as soon as it needs its models itself (`resources.prioritize_own_use`). That only covers requests that go through the node itself. A task from the operator's own laptop comes from another node, so the resource manager treats it like one from a stranger ([networks](../docs/networks.md#own-devices-count-as-foreign)). If a stranger's task holds the only slot (`hardware.max_parallel_jobs`, default 1), the laptop is refused with `keine freien slots` ("no free slots") and has to wait on its own computer.

**Goals**

1. Tasks from own devices go ahead of tasks from others, without the operator having to reserve slots.
2. The limits of the operator stay in force; only the slot is freed.
3. The aborted stranger does not lose the task, only time.

**Already possible today:** an application that uses the node through [remote access](remote-access.md) with a key counts as own use and already has priority. This draft is for devices that run a node of their own.

## 1. Levels

| Level | Who | Displaces |
|---|---|---|
| 1 own use | requests through this node, also by remote access | all tasks of other nodes (as before, `prioritize_own_use`) |
| 2 own device | peers of a private network (PSK); in the open network peers in `trusted_peers` | level 3 |
| 3 others | members of a membership network, strangers | nothing |

1. Members of a membership network are trusted, but they are other people; `trusted_peers` has no effect there, as before.
2. The level follows from the network and the authenticated peer ID, never from a statement in the task. It therefore needs no new field in the protocol.
3. Whoever enters a friend in `trusted_peers` gives them this priority as well. `docs/configuration.md` has to say so.

## 2. Displacement

1. If a task from an own device finds no free slot, the node first checks all other limits as if the slot were free: pause and stop, own use, time windows, GPU minutes, GPU utilisation, temperature, RAM reserve, extra load, energy. Only if none of them refuses does it abort a task. Nobody is aborted for a task that is then refused.
2. It aborts exactly as many tasks of level 3 as needed, strangers before members, and among these the most recently started first, because the least work is lost there.
3. Tasks of own devices never abort each other. If only they hold the slots, the new one is refused as before and tries again.
4. The aborted task gives up its slot at once; the new one does not wait until the model server has stopped. For a short time both may be running; own use behaves the same way today.
5. With `max_parallel_jobs: 0` there is nothing to displace.
6. Choosing, aborting and occupying happen under one lock, so that two own devices do not displace the same task.

**GPU utilisation:** `gpu_util_mean_max` (default 60 %) is a mean over `gpu_window_s` (default 120 s) and includes the load of foreign tasks. A stranger's task that has been running for a while pushes it above the limit, and the own device would be refused although the slot could be freed. For tasks from own devices, the node therefore only averages the samples without a foreign task; with fewer than three such samples in the window, this limit does not apply, because a single one can still show the load of a task that has just ended. For all others the limit stays as it is. The temperature limit and `ram_reserve_gib` stay unchanged for everyone.

## 3. The aborted coordinator

1. The provider sends `TASK_CANCEL` with the reason `abbruch durch anbieter` ("aborted by provider"), as with own use. It does not say who caused it.
2. **Change at the coordinator:** today it treats this reason as final. It goes on to the next candidate, but if there is none, the whole step fails, and the aborted attempt uses up a place in `max_subtasks`. In future the reason counts as temporarily unavailable, like a failed backend: the attempt returns its place, and if no other candidate is left, the coordinator tries again after about a second. If the provider then refuses with `keine kapazität` because the own device is still computing, the usual waiting time for busy providers applies, at most 2 minutes or until the deadline ([protocol](protocol-v0.1.md) § 7). This also corrects the case of own use, and it applies to every abort by the resource manager (temperature, emergency stop), because the reason does not tell them apart.
3. The abort does not change the rating: the competence profile only rates verdicts and feedback on successful steps. It stays visible in `steps[]` as `failed`.
4. There is no receipt and no credit for aborted work, as before. The time counts towards the GPU minutes and the unchoking budget ([credit](credit.md) § 5), because it was used.

Older coordinators treat the abort as final, as they already do with own use.

## 4. Announcement

`slots_now` towards an own device also counts the slots held by level 3. Otherwise it would see the node as busy and ask it last. If another limit applies, the value stays 0. Everyone else sees the free slots as before. The own device cannot tell from the number whether a slot is free or would be freed.

## 5. Configuration and display

```yaml
resources:
  prioritize_own_devices: true   # tasks from own devices displace tasks from others
```

Default `true`: with only own devices in the network nothing changes, because there is nobody to displace. `GET /api/status` shows the number of running tasks per level (`resources.foreign_levels` with `own_devices`, `members`, `strangers`); the log names a displacement with both peers (`fremdauftrag verdrängt`).

## 6. Threats

| Attack | Countermeasure |
|---|---|
| A stranger pretends to be an own device | the level depends on the peer ID authenticated by the transport and on the key of the private network |
| A compromised own device keeps displacing strangers | it can already use the node anyway; remove it from `trusted_peers` or change the key |
| A stranger infers from aborts when the operator is active | already possible today with own use; the reason stays general |

## 7. Several instances on one computer

Private, group and open network run as separate instances, each with a resource manager of its own. Without further settings, an instance does not see that another one is computing, and a task through the private network does not displace a stranger in the open one. The instances of one operator can therefore name a common file:

```yaml
# instance of the private network          # instance of the open network
resources:                                 # resources:
  yield_lock: ~/.swarmainet/priority.lock  #   yield_lock: ~/.swarmainet/priority.lock
                                           #   yield: true
```

1. **Priority:** an instance without `yield` holds a shared lock of the operating system on `yield_lock` while it runs own use (with `prioritize_own_use`) or a task from an own device (with `prioritize_own_devices`).
2. **Yielding:** an instance with `yield: true` tests this lock four times per second. While another one holds it, it aborts its tasks of level 3 and accepts no new ones, both as in § 3. It stays that way for another 5 s after the lock was last seen: between the steps of a task the lock is free for a moment, and otherwise a stranger's task would start there each time, only to be aborted.
3. Tasks from own devices at the yielding instance keep running, because own devices do not displace each other (§ 2, rule 3).
4. **The other direction:** while a yielding instance runs tasks of level 3, it holds a lock on a second file, `yield_lock` with the suffix `.foreign`. The instance with priority leaves out samples taken during that time when it averages the GPU utilisation for own devices (§ 2). Otherwise it would see a busy GPU without knowing why, refuse the own device and so never lock the first file.
5. A yielding instance never locks the first file itself; its own use therefore has no priority in the others. If there is no order between two instances, both can yield to a third.
6. If a process crashes, the operating system releases its locks. If the file cannot be created or locked at the start, the node does not start.
7. Both files are empty, without peer ID or network. Towards the network the reason of a refusal is the same as for own use, so that nobody learns of the other instance. `GET /api/status` on localhost shows `yielding`.

**Limits:** the file must lie on a local file system that all instances can write to (containers need a common volume), and the instances must run on the same computer; the lock says nothing about a model server elsewhere. Strangers may notice that two peer IDs become busy at the same time; whoever wants to rule that out leaves `yield_lock` unset. The baseline for `vram_budget_gib` and `extra_power_max_w` of the instance with priority still includes what the other instance uses.

## 8. Implementation in stages

| Stage | Contents |
|---|---|
| 1 | levels, displacement, GPU utilisation, retry at the coordinator, `slots_now`, configuration, display |
| 2 | common lock files for several instances (§ 7) |

**Acceptance criteria, stage 1**

- Unit tests (`internal/rem`): one slot held by a stranger, an own device is accepted and the stranger aborted; the other way round the stranger is refused; with a free slot nothing is aborted; with several strangers the most recent one goes, a member only after them; own devices do not displace each other; outside the time windows the own device is refused **and the stranger keeps running**; GPU utilisation of 100 % caused by a foreign task does not block an own device, without a foreign task it does.
- Network tests (`internal/node`): the aborted coordinator moves to a second provider; with only one provider it gets its answer after the own device has finished, provided that is within 2 minutes and the deadline; `max_subtasks` is not charged; members abort nothing; `slots_now` differs between own device and stranger.
- Hardware: a provider in the open network with one slot, a stranger with a long answer, a laptop in `trusted_peers`. The laptop gets its first token at most 2 s later than from the idle provider with the model loaded.

**Acceptance criteria, stage 2**

- Unit tests (`internal/rem/yield_test.go`): an own device or own use at the instance with priority aborts strangers and members at the yielding one, own devices there keep running; new ones are refused until 5 s after the end; a member or stranger at the instance with priority locks nothing; foreign load at the yielding instance does not lock out an own device; several testing instances do not take each other for a lock; after a crash the lock is gone.
- Network test (`internal/node`): laptop at the private instance, stranger at the open one; the stranger is aborted and gets its answer afterwards.
- Hardware: as in stage 1, but with two instances on the provider's computer; at most 2 s more to the first token.

**Hardware test of stage 1 (2026-12-28):** provider with Qwen3.8 Flash in vLLM on a GPU server, one slot, separate test network without a start node; stranger and own device (in `trusted_peers`) as two nodes without models on another computer in the LAN. The stranger asked for a very long answer, the own device for a short one.

| Case | Time to the first token of the own device |
|---|---|
| provider idle | 0.052 s (median of 6, at most 0.057 s) |
| slot held by the stranger, displaced | 0.145 s (median of 5, at most 0.162 s) |
| the same after 42 s of the stranger's load, mean GPU utilisation 72 % with a limit of 60 % | 0.158 s |
| slot held by the stranger, all nodes with version 0.25.0 | none after 35 s, then stopped; the stranger was still running |

The criterion (at most 2 s more) is met. The displaced stranger, with this provider as its only one, tried again and got its complete answer after 14.7 s in total. The GPU utilisation limit still applies to strangers: after a longer load, the provider refuses them until the mean has dropped, also one that was just displaced. The provider was a vLLM server, which computes several requests at once; with a server that works on one request at a time, the own device additionally waits until the aborted request has ended. Not tested on hardware: members of a membership network, several slots, and nodes at different sites.

**Hardware test of stage 2 (2026-12-28):** same computers and model, but two instances on the GPU server, one with priority for the own device and one with `yield: true` for the stranger, each in a test network of its own.

| Case | Result |
|---|---|
| both instances idle | first token of the own device after 0.053 s (median of 6, at most 0.054 s) |
| stranger computing at the yielding instance | first token after 0.21 s (median of 6, at most 0.24 s); the stranger was aborted every time |
| the same after 64 s of the stranger's load, mean GPU utilisation 67 % with a limit of 60 % | first token after 0.17 s |
| the same without `yield_lock`, mean 74 % | own device refused because of the GPU utilisation, no token within 8 s; the stranger kept running |
| request through the gateway of the instance with priority (own use) | stranger aborted |
| instance with priority killed (`SIGKILL`) while holding the lock | the yielding instance was free again after 5 s |

The criterion (at most 2 s more) is met. In one run the stranger was allowed to finish: it was aborted, refused during the 5 s afterwards and then got its answer. The own device does not wait for the abort here, because the instance with priority has a free slot and vLLM computes several requests at once; with a server that works on one request at a time, up to 0.25 s for the test of the lock are added, plus the time until the aborted request has ended. The GPU utilisation limit of the yielding instance was off, so that it did not refuse the stranger first. Not tested on hardware: Windows and macOS, containers, more than two instances.

## 9. Decisions and open questions

1. **Stage 2 now or later?** Decided: stage 1 first. Stage 2 followed.
2. **Almost finished tasks:** should a stranger's task be allowed to finish if it only needs a few more seconds? Implemented: no. The provider does not know how long an answer will be, and the own device would wait on a guess.
3. **Direct use of the model server:** requests sent straight to Ollama stay invisible to the node, apart from the GPU utilisation. Proposal: a separate issue.
