# Sandbox (phase 4)

**English** · [Deutsch](de/sandbox.md)

Status: **draft**; stage 1 implemented (`internal/sandbox` with the `bwrap` backend, used by `swarmainet bench`, code canaries and code checks), stage 3 implemented; stage 2 (WebAssembly) **postponed** (§ 8). Makes the “WebAssembly sandbox without network and file access, on Linux additionally in a container” of the [concept](../docs/concept.md) and the [threat model](threat-model.md) concrete.

Code from models runs today only in `swarmainet bench`, in a `bwrap` sandbox on Linux ([benchmark](benchmark.md)). Three things wait for a sandbox that every node has: **code canaries**, because canaries today only test arithmetic ([cooperation](cooperation.md) § 2.3, [canary report](../bench/report-canary.md)); **code checks as an objective signal** for the competence profile (cooperation § 2.2, rank 1); and **code checks and generators with code** in the [canary pool](benchmark-pool.md) (§ 3, § 8 stage 4).

**Goals**

1. Run untrusted Python code with tests on one's own node, without network, without access to the node's files, with limits for time, memory and output.
2. On every platform of the release matrix (Linux, macOS, Windows), without installing further programs. *Postponed with stage 2; today only Linux.*
3. A check that the checked code cannot fake: an answer that ends the process early or changes the tests must not count as passed.
4. One interface for `swarmainet bench`, canaries, the competence profile and the canary pool.

**Non-goals:** general computing for strangers in the first version (the tool node of the concept comes last, § 8); GPU access; native libraries such as numpy in the WebAssembly sandbox; protection against side channels (timing, cache) – the sandbox protects the node’s data and resources, not secrets in the same process.

## 1. Terms

| Term | Meaning |
|---|---|
| **Job** | one execution: code, input files, entry point, limits |
| **Runtime** | the interpreter that runs the code, e.g. CPython compiled to WebAssembly |
| **Backend** | how the runtime is isolated: WebAssembly (`wasm`), Linux namespaces (`bwrap`) or both |
| **Harness** | the fixed script that loads the code, calls it with the test inputs and reports the outputs |
| **Verdict** | passed or not; formed **outside** the sandbox (§ 5) |

## 2. Uses

| Use | Whose code runs | Since |
|---|---|---|
| `swarmainet bench`, code tasks | answers of own and trusted models | phase 1 (`bwrap`) |
| Code canaries | answers of foreign agents | stage 3 |
| Code checks in tasks (objective signal) | answers of creators, tests from the task | stage 3 |
| Generators with code | generators of subscribed collections | stage 4 |
| Tool node: running code for others | code of foreign requesters | stage 5 |

The first four run on the node that checks; the code comes from a model or a submitter and is always treated as untrusted. Only the tool node runs code on behalf of others and therefore needs credit and limits per peer (concept, phase 4).

## 3. Threats

| Threat | Countermeasure |
|---|---|
| Escape: reading or writing the node’s files, keys, configuration | WebAssembly: only preopened directories exist, the standard library read-only, a working directory per job; on Linux in addition namespaces (`bwrap`): only `/usr`, `/etc/alternatives` and the job directory visible |
| Network access, e.g. to the gateway on `localhost` | WebAssembly without socket imports; `bwrap` with its own network namespace |
| Exhausting the node (endless loop, memory, output, many files) | time limit via context, memory limit in pages, output and file size limited, one job at a time per core; exceeding a limit counts as failed |
| Faking the check (`os._exit(0)`, replacing `assert`, patching the tests) | the verdict is formed outside from the reported outputs; the expected values never enter the sandbox (§ 5) |
| Supply chain: a manipulated runtime | runtime pinned by SHA-256 in the code, checked on every start; source and licence recorded |
| Bugs in the WebAssembly runtime | on Linux both layers (WebAssembly inside `bwrap`); external audit before stage 5 |
| Results that contain instructions for models | outputs are data, as all results from peers (concept, prompt injection) |
| Non-determinism (clock, random numbers) misused to pass by chance | fixed seed and fixed clock for generators; tests with several inputs |

## 4. Design

### 4.1 Interface

A package `internal/sandbox` replaces the `bwrap` call in `internal/bench`:

- **Job:** language (first only `python`), files (name → content), command (harness and arguments), limits.
- **Limits:** wall time (default 10 s), CPU time (default as the wall time), memory (default 256 MiB), output (default 64 KiB for stdout and stderr each), size of the working directory (default 16 MiB).
- **Result:** exit code, stdout and stderr (truncated at the limit, marked as such), which limit was hit, duration.

The caller chooses nothing about isolation; the configuration does (§ 7).

### 4.2 WebAssembly backend

*Postponed (§ 8, stage 2); the following describes the plan.*

- **Runtime:** CPython for WASI (`wasm32-wasip1`), tier 2 platform of CPython since 3.13; about 16 MB compressed, 44 MB unpacked with the standard library.
- **Engine:** [wazero](https://wazero.io), WebAssembly in pure Go without cgo, for all platforms of the release matrix; compiled modules are cached on disk.
- **Files:** the standard library mounted read-only, the job directory as the only writable directory; no other directory is preopened.
- **No network:** WASI preview 1 can only use sockets that the host passes in; the sandbox passes none.
- **Limits:** memory via the maximum number of pages, time by closing the module when the context ends; output via limited writers.
- **Getting the runtime:** `swarmainet sandbox install` downloads a fixed version and checks its SHA-256; without the runtime, the node offers no code checks (no fallback to unsandboxed execution).

### 4.3 Container backend (Linux)

The existing `bwrap` sandbox: only `/usr` and `/etc/alternatives` read-only (on Debian the latter holds links to libraries under `/usr`; without them numpy, for example, does not load), its own `/tmp`, the job directory, all namespaces separated, no environment, limits via `prlimit`. On Linux, the WebAssembly runtime itself runs inside it (two layers), as long as `bwrap` is available; otherwise the WebAssembly layer alone. In addition, `seccomp` and a cgroup for memory and CPU are to be checked (§ 9).

### 4.4 Native Python for measurements

For measurements with tasks that need libraries (e.g. BigCodeBench: pandas, numpy, matplotlib), the system Python runs in the container backend, without WebAssembly. Only for `swarmainet bench` with own and trusted models, never for canaries or foreign requests.

## 5. Check that cannot be faked

Today the harness runs solution and tests in the same Python process and counts exit code 0 as passed. An answer with `import os; os._exit(0)` would pass every test. For measurements with own models that is acceptable, for canaries against foreign agents it is not.

1. The task carries **test inputs and expected outputs** separately. Only the inputs enter the sandbox.
2. The harness calls the entry point with each input and writes the outputs as JSON lines (value, or type of the exception) to stdout.
3. The node compares them outside with the expected outputs. Missing, superfluous or malformed lines count as failed; so does exceeding a limit.

The solution can thus end the process or change the harness, but it cannot know which outputs are expected. Tests in the form `check(f)` with `assert` stay allowed for `swarmainet bench` with own models; canaries and objective signals use only input/output pairs. Generators (canary pool § 3) produce such pairs directly.

**Implementation (`sandbox.CheckIO`):** a case is `{"args": [...], "expect": <value>}` or `{"args": [...], "raises": "<type name>"}`, values in JSON (tuples arrive as lists). The harness swallows the solution’s own output (`print`) and writes one line per case with a control character as prefix, `{"i": <number>, "value" | "raises" | "unserializable"}`. The node requires exactly one line per case; duplicate, missing or unreadable lines count as failed. Numbers are compared exactly as fractions (`2` equals `2.0`, long integers digit by digit). In `swarmainet bench`, a code part with `cases` instead of `tests` is checked this way.

## 6. Determinism

Generators with code must produce the same task for the same seed. Their jobs therefore get a fixed clock (WASI `clock_time_get` returns a fixed time), a seed as argument and no other source of randomness than the one derived from it. For checking answers this is not needed, but it does no harm.

## 7. Configuration

```yaml
sandbox:
  backend: auto      # auto | wasm | bwrap | off
  runtime: ""        # path of the WebAssembly runtime; empty: the one installed by `sandbox install`
  max_parallel: 0    # simultaneous jobs; 0: number of cores minus one
```

`auto` chooses WebAssembly inside `bwrap` on Linux, otherwise WebAssembly alone (with stage 2; today the sandbox is always `bwrap` and is not configurable); `off` disables code checks, and the node then announces no skill whose check needs the sandbox.

## 8. Implementation in stages

1. ✅ **Package `internal/sandbox`** with the `bwrap` backend from `internal/bench`; tests for every limit (time, memory, output, files) and for escape attempts (network, reading files outside, writing to the standard library); `swarmainet bench` uses it. Files enter via file descriptors into a size-limited tmpfs, so that no directory of the computer is mounted writable; the network test runs against a listener of the test on `127.0.0.1` and fails with “connection refused”, because the sandbox has only its own empty loopback.
2. ⏸ **WebAssembly backend** (postponed, decision of 6 Dec 2026): wazero, CPython for WASI, `swarmainet sandbox install`, the same tests as stage 1, measurement of the speed against native Python. Reason: the sandbox only serves internal measurements – code canaries with `cooperation.selection: bandit`, code checks via `swarmainet.checks`, `swarmainet bench`. Ordinary requests through the OpenAI interface (Open WebUI, coding agents and other clients) never run code on the node, and on Linux `bwrap` is enough for the measurements. Without a sandbox (macOS, Windows), a node answers as usual, only without code canaries and code checks. If a coordinator without a sandbox needs checks later, handing them to a trusted Linux node with `bwrap` (tool node, stage 5) is the first option, before WebAssembly.
3. **Unfakeable check (§ 5)** with input/output pairs (✅ implemented); code canaries (✅ implemented, cooperation § 2.3, checked on hardware: [report](../bench/report-code-canary.md)) and code checks in tasks as an objective signal (✅ stage 1 implemented, cooperation § 2.5).
4. **Generators with code** in the canary pool, with fixed clock and seed (§ 6).
5. **Tool node:** running code for others, only with credit and limits per peer, only after an external audit (threat model, “sandbox audit”).

**Gate:** stage 1 and 3 on Linux (macOS and Windows only with stage 2); all escape and limit tests pass; code canaries checked on hardware with real models, as the arithmetic canaries ([canary report](../bench/report-canary.md)).

## 9. Open questions

1. **CPython under wazero:** does it run completely, and how much slower is it than native Python? Not probed; postponed with stage 2.
2. **Distribution of the runtime** (with stage 2): download on demand (`sandbox install`) or as part of the release archives? 44 MB unpacked is larger than the program itself. CPython’s licence (PSF) allows redistribution; the notice has to be included.
3. **Pure-Python packages:** should tasks be able to name packages from a fixed list that is installed into the runtime’s read-only directory?
4. **Further languages:** JavaScript, e.g. with QuickJS for WASI, and others only on demand, each with its own pinned runtime.
5. **Container layer beyond `bwrap`:** `seccomp` filter and cgroup limits, or is `bwrap` with `prlimit` enough when WebAssembly is the inner layer? Stage 1 does not yet limit the number of processes: a fork bomb only ends with the time limit. `RLIMIT_NPROC` counts all processes of the user and is therefore unsuitable; a cgroup with `pids.max` would fit.
