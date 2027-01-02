# Settings in the web UI (phase 4)

**English** · [Deutsch](de/settings.md)

Status: **draft**, stage 1 implemented (§ 9: protection of the management address). Part of the one-click client of phase 4 ([status](../docs/status.md)): the most frequent changes to a node are made in its web UI instead of in `config.yaml`, and the node restarts itself where a change needs it. The management stays on localhost.

Today, `swarmainet setup` writes the configuration once; every later change means editing YAML by hand and restarting the service, for example to raise `resources.hardware.max_parallel_jobs`, to add a speech model with its voices or to offer a model to the open network. Mistakes in indentation or key names only show at the next start, and then the node is down.

**Goals**

1. The frequent settings (§ 3) can be changed in the web UI, with the same checks as when loading the file.
2. `config.yaml` stays the only source: the web UI writes it, keeps its comments and never stores settings anywhere else.
3. Changes that the running node can take over apply at once; for all others, the web UI says that a restart is needed and offers it.
4. A wrong change never stops the node: it is refused before it is written.
5. No new way in from outside: only on the management address on localhost, protected against requests from foreign web pages (§ 6).

**Non-goals:** settings that define the identity or the network of the node (§ 3.3), editing from another computer, several users or roles, a desktop application, managing several instances in one page.

## 1. Terms

| Term | Meaning |
|---|---|
| Settings page | the part of the web UI on the management address (`node.gateway`, `127.0.0.1:7711`) that changes settings |
| Live setting | a setting the running node takes over without a restart |
| Restart setting | a setting that only takes effect after a restart of the node |
| Revision | SHA-256 of the content of `config.yaml` as last read or written by the node |

## 2. Writing the configuration

1. The node MUST write changes to the file it was started with (`-config`), and only there.
2. The node MUST keep comments, the order of keys and keys it does not change, as `swarmainet join` already does (`config.UpdateSection`); it extends this to nested keys and to entries of lists (backends, models, time windows).
3. Before writing, the node MUST check the result as it checks a file at start (`config.Load` on a temporary file next to it). If the check fails, the file stays unchanged and the page shows the message of the check at the field concerned.
4. Writing MUST be atomic: temporary file with mode `0600`, then rename.
5. Before the first change after a start, the node SHOULD keep the previous file as `config.yaml.bak`, so that a change can be undone by hand.
6. **Changes from outside:** every change carries the revision the page was loaded with. If the file was changed since then (by hand, by `setup` or by a second page), the node MUST refuse the change with `409` and the page MUST offer to reload. A change never silently overwrites another one.
7. A setting that came from the defaults and not from the file is written to the file only when it is changed.

## 3. What can be changed

### 3.1 Live settings

| Area | Keys | Takes effect |
|---|---|---|
| Offer | `resources.accept_public_tasks`, `resources.prioritize_own_use`, `resources.prioritize_own_devices`, `offer` per model | next request |
| Limits | `resources.hardware.max_parallel_jobs`, `gpu_util_mean_max`, `ram_reserve_gib`, `temperature_stop_c`, `vram_budget_gib`, `extra_power_max_w` | next admission check |
| Time | `resources.schedule.windows`, `gpu_minutes_per_day` | next admission check |
| Clients | remote access clients: add (key shown once, optionally as QR code), revoke ([remote access](remote-access.md) § 4) | within 5 s, as today |
| Requests | `tasks.pattern`, `tasks.privacy_class`, `tasks.deadline_s`, `tasks.speech_voices` | next request |

The resource manager MUST take over a new set of limits as a whole between two admission checks; running tasks keep the slot they have. An offer that is withdrawn affects new subtasks only.

### 3.2 Restart settings

| Area | Keys |
|---|---|
| Backends | add, change, remove: `name`, `url`, `api_key`, `timeout_s`, `preloaded` |
| Models | add, change, remove: `name`, `family`, `skills`, `context`, `strength`, `strengths`, `tools`, `vision`, `voices`, `speech_language` |
| Cooperation | `cooperation.selection`, `cooperation.router_agent`, `cooperation.canary_rate` |
| Feedback | `feedback.regenerate`; the URL of `feedback.openwebui` (its key only as a file path, § 5) |

1. **Adding a backend:** the page asks for the URL and, as `setup` does, reads the model list of the server (`/v1/models`, for Ollama also its details), proposes family, context and skills and lets the user choose the models. Every proposed value can be changed before saving.
2. Models with `audio.speech` MUST have `voices`; the page asks for them, because the server does not report them.
3. The page MUST list the restart settings changed since the start and offer a restart (§ 4).

### 3.3 Not in the web UI

Stay in `setup`, in the commands or in the file: identity and data directory, `node.gateway`, listen addresses and ports, networks, network keys and membership (`node.networks`, `invite`, `join`, `member`), `remote.enabled`, `remote.listen` and `remote.tls`, energy sources with their tokens, `node.relay_limits` and the helper role. They decide who can reach the node and which network it belongs to; a mistake there can cut off the node or open it, and the page that would correct it may then no longer be reachable. The page shows these values read-only and names the command that changes them.

## 4. Restart

1. **Linux and macOS:** the node closes the gateway and the P2P host in an orderly way, waits for running tasks up to 30 s, and then replaces itself with the same program and the same arguments (`exec`). Process ID, systemd unit and log stay the same.
2. **Windows:** the node starts the same program with the same arguments as a new process and ends itself once the new process has opened the management address. If the new process does not start within 30 s, the old one keeps running and the page shows the error.
3. Before the restart, the node MUST check the file once more (§ 2.3); if it is not valid, there is no restart.
4. If the node fails to start with the new configuration anyway, systemd or the scheduled task restarts it as today, and it fails again; the log names the cause, and `config.yaml.bak` (§ 2.5) is the way back. The page SHOULD point this out before the restart.
5. The page waits for the node to answer again and then reloads itself.

## 5. Secrets

1. `GET` answers of the settings API MUST NOT contain secrets: `api_key` of backends appears only as “set” or “not set”.
2. A secret can only be replaced or removed, never read back. An empty field when saving means “unchanged”.
3. Secrets that the configuration already keeps out of the file (`token_env`, `api_key_file`) stay outside: the page only shows the name of the variable or the path.
4. Client keys of remote access are shown once when they are created, as by `swarmainet client add`.

## 6. Protection

The settings page changes what the node offers to others and where it sends requests. Today the management address only checks that a request comes from localhost and carries a local `Host` header. A web page in the user's browser can still send simple `POST` requests to `127.0.0.1:7711` (a form or `fetch` with `no-cors`); it cannot read the answer, but the action happens. For settings that is not enough.

1. Every changing request (`POST`, `PUT`, `PATCH`, `DELETE`) to `/api/` on the management address, including the existing ones (`/api/pause`, `/api/resume`, `/api/stop`, `/api/connect`, `/api/ping`), MUST:
   - carry `Content-Type: application/json`, which a foreign page cannot send without a preflight that the gateway does not answer;
   - if the browser sends `Origin`, have the origin of the management address; if it sends `Sec-Fetch-Site`, have the value `same-origin` or `none`;
   - carry the header `X-SwarmAiNet-Token` with a random value that the node creates at every start and puts only into the page it serves itself.
2. Requests without a browser send no `Origin`. The commands `swarmainet pause`, `resume` and `stop` and own scripts read the token from the file `gateway.token` in the data directory, readable only by the owner.
3. The settings API sends no CORS headers.
4. The OpenAI API under `/v1` stays usable without a token for applications on the same computer; it changes no settings.
5. Every change is logged with the keys changed, never with values of secrets.
6. **Several users on one computer:** every local user can reach `127.0.0.1`. The token file is readable only by the owner, but the page that contains the token is served to every local process. On computers shared with others, `node.web_settings: false` switches the settings page off; the status page stays.

## 7. API

All endpoints only on the management address, all answers JSON.

| Endpoint | Purpose |
|---|---|
| `GET /api/settings` | current values of § 3.1 and § 3.2, read-only values of § 3.3, revision, list of restart settings changed since the start |
| `PATCH /api/settings` | changes: `{"revision": "…", "set": {"resources.hardware.max_parallel_jobs": 4, …}}`; answer: new revision, which changes are live and which need a restart; `400` with the field and the message of the check, `409` if the revision is outdated |
| `POST /api/settings/discover` | `{"url": "…", "api_key": "…"}` reads the model list of a server for § 3.2.1 |
| `POST /api/settings/backends`, `PUT`/`DELETE /api/settings/backends/{name}` | add, change, remove a backend with its models |
| `POST /api/settings/clients`, `DELETE /api/settings/clients/{name}` | add (answer contains the key once) and revoke clients |
| `POST /api/restart` | restart (§ 4) |

## 8. Threats

| Threat | Countermeasure |
|---|---|
| A foreign web page changes settings through the browser (CSRF) | JSON only, check of `Origin` and `Sec-Fetch-Site`, token per start (§ 6.1) |
| DNS rebinding | check of the `Host` header as today; token (§ 6.1) |
| Access from the network | settings only on the management address on localhost; not reachable through remote access ([remote access](remote-access.md) § 6) |
| A wrong value stops the node | check before writing (§ 2.3) and before the restart (§ 4.3); network and addresses not editable (§ 3.3) |
| A change overwrites a manual edit | revision, `409` (§ 2.6) |
| Secrets leak through the page or the log | write-only (§ 5), logging without values (§ 6.5) |
| Another local user changes settings | token file only for the owner; `node.web_settings: false` on shared computers (§ 6.6) |

## 9. Implementation in stages

1. ✅ **Protection of the management address** (§ 6) for the existing endpoints, independent of the settings page: JSON, origin and token per start for changing requests to `/api/`; `gateway.token` for the commands; tests for every rule.
2. **Writing and live settings:** nested comment-preserving updates, revision, backup; § 3.1 in the web UI, including remote access clients; the resource manager takes over new limits.
3. **Restart settings and restart:** backends and models with discovery (§ 3.2.1), restart (§ 4) on Linux, macOS and Windows.
4. **Documentation:** usage, configuration, both languages.

**Gate:** on a node set up with `setup`, without editing `config.yaml` by hand: `max_parallel_jobs` is raised and the next admission check uses the new value without a restart; a new Ollama backend is added through discovery, and after a restart from the page its model is announced in the network; comments of the file are kept; a change after an edit by hand is refused with `409`; a `POST` to `/api/stop` and to `/api/settings` from a page of another origin in the browser is refused; a `max_parallel_jobs` of `0` or a model with `audio.speech` without voices is refused with the message of the check and the file stays unchanged.

## 10. Open questions

1. **Backends live:** should added models be announced without a restart? The node would have to rebuild agents, the competence profile and the announcements at runtime; the restart is simpler and loses only running tasks.
2. **Undo:** keep more than one backup, with a list of changes in the page?
3. **macOS service:** the restart replaces the process with `exec`; that only helps once there is a service under macOS ([status](../docs/status.md)).
4. **Setup in the browser:** could the first setup (`swarmainet setup`) also run in the web UI later, for users who do not want a terminal? Not in this version: before setup there is no configuration and no running node.
