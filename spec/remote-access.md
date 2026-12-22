# Remote access to the OpenAI API (phase 4)

**English** · [Deutsch](de/remote-access.md)

Status: **draft**, stages 1 to 3 implemented (§ 11: remote address, keys, rights, `swarmainet client`, setup, documentation, optional TLS). Lets devices, containers and agents in the local network use a node's OpenAI API without running a node of their own, with a key per client. The management of the node stays on localhost.

Until now the gateway listens only on `127.0.0.1:7711`: only applications on the same computer can use the swarm. With many devices, agents in different containers and further projects, a node per client cannot be maintained, all the less with separate private, group and public networks. Instead, one node per network type serves as a **hub** for all clients in the local network.

**Goals**

1. Applications use a hub with a URL and an API key, as with any OpenAI-compatible server, without changes to the application.
2. Every client has its own key that can be revoked on its own, without a restart.
3. Private, group and public networks stay separate: one instance per network type, with its own clients.
4. The management (status, pause, stop, credit, web UI) stays reachable from localhost only.
5. Off by default; only private addresses of the local network.

**Non-goals:** access from the internet or through port forwarding; access over a VPN (§ 12); users and passwords, single sign-on; billing between clients; a web UI for remote clients.

## 1. Terms

| Term | Meaning |
|---|---|
| Swarm network | a network of the swarm on the libp2p level: an own private network (network key, `p-…`), a membership network (certificates, `m-…`) or the open network `swarmainet` ([P2P layer](p2p-layer.md)); not a network interface |
| Interface | a network interface of the computer (e.g. `eth0`, `eth1`, `docker0`) with its addresses |
| Instance | a node with its own configuration, data directory, identity and ports (`swarmainet setup -config …`) |
| Hub | an instance with remote access switched on |
| Client | an application, a device or a container that uses a hub; it has a name and a key |
| Client key | secret with which a client authenticates itself; the hub stores only its hash |
| Management address | `node.gateway`, always on localhost: OpenAI API and management |
| Remote address | `remote.listen`, a private address of the local network: OpenAI API only, only with a key |

## 2. One instance per network type

1. A hub MUST belong to exactly one swarm network: `node.networks` MUST be empty if `remote.enabled` is set. The node refuses to start otherwise. A hub MAY listen on several interfaces (§ 3).
2. Which swarm network a client reaches is decided by the hub it is given; no header and no key can switch to another swarm network.
3. Several hubs MAY run on one computer, each as its own instance with its own ports, e.g. a private and a public hub on the same server.
4. `swarmainet setup` sets up one network per instance and offers remote access per instance.

Separate instances keep an error or an attack in the public network away from the private data, because process, keys, receipts and caches are separate.

## 3. Addresses

```yaml
remote:
  enabled: false              # default off
  listen: [private:7712]      # or explicit addresses, e.g. [192.168.1.20:7712, 172.17.0.1:7712]
  tls: off                    # off | auto | files, § 8
  tls_cert: ""                # only with files
  tls_key: ""
```

1. Every entry of `remote.listen` MUST be an IP literal with port, or `private:PORT`. `private:PORT` stands for every private address of all interfaces of the computer at the start of the node, e.g. `eth0` in the LAN, `eth1` in a second LAN and `docker0` together; a list of addresses chooses single interfaces.
2. Private addresses are IPv4 `10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16` and IPv6 `fc00::/7` (ULA). Every other address – loopback, unspecified (`0.0.0.0`, `::`), link-local, public, CGNAT – MUST be refused when the configuration is loaded, with a message naming the address.
3. The Docker bridge (e.g. `172.17.0.1`) is a private address: containers on the same computer reach the hub there.
4. If an address is missing on the computer at start, the node SHOULD start without it and log a warning; the management address MUST remain available. Addresses that appear later (e.g. the Docker bridge when Docker starts after the node) SHOULD be picked up (implemented: every 30 s).
5. The remote address MUST NOT be the management address or its port.

## 4. Clients and keys

1. A key has the form `sk-swarm-` followed by 32 random bytes in base64url (43 characters). The prefix `sk-` lets clients that check the format of OpenAI keys accept it.
2. The hub stores per client: name, SHA-256 hash of the key, privacy class (§ 5), `max_parallel`, creation time. File `clients.json` in the data directory, readable only by the owner; only `swarmainet client` writes it, the running node only reads it. Use (requests, last use) is shown in the status (§ 7.4). The key itself MUST NOT be stored and is shown once when it is created.
3. Names MUST be unique per hub (`[a-z0-9-]{1,32}`).
4. The hub MUST take over changes of `clients.json` without a restart, at the latest after 5 s (implemented: checked at most once per second, on the next request); a revoked key MUST be refused from then on, including requests that arrive while it is running.
5. Commands, run on the hub:

```sh
swarmainet client add NAME [-privacy CLASS] [-parallel N] [-qr]   # creates a key, shows it once
swarmainet client list                                            # names, class, last use, requests
swarmainet client revoke NAME
```

## 5. Authentication and rights

1. Every request to a remote address MUST carry `Authorization: Bearer <key>`. Without a valid key the hub answers `401` in the OpenAI error format, without saying whether the client exists.
2. The hub compares the hash of the key in constant time.
3. **Privacy class per client:** a client's class is the most open class it may use (order from closed to open: `local`, `trusted`, `reduced`, `public`); default `trusted`. Without the header `X-SwarmAiNet-Privacy`, the request gets the client's class. A header MAY choose a more closed class; a more open class MUST be refused with `403`.
4. **Parallel requests:** at most `max_parallel` requests of a client at the same time (default 4); beyond that `429`.
5. **Asynchronous tasks:** a job created with a key belongs to that client. Other clients MUST NOT read, wait for or cancel it (`404`); the management address sees all jobs.

## 6. Endpoints

| Reachable at the remote address | Only at the management address |
|---|---|
| `GET /v1/models`, `POST /v1/chat/completions`, `POST /v1/audio/transcriptions`, `POST /v1/embeddings`, `POST /v1/rerank`, `POST /v1/ocr`, `POST /v1/images/generations`, `/v1/jobs` (§ 5.5), `POST /v1/feedback` | `/` (web UI), `/api/*` (status, pause, resume, stop, connect, ping, profile, credit) |

1. Every path that is not in the left column MUST answer `404` at the remote address, also with a valid key.
2. The headers of the [usage](../docs/usage.md#optional-headers) apply unchanged; `X-SwarmAiNet-Privacy` is limited by § 5.3.
3. The remote address sends no CORS headers: web pages in a browser cannot call it. Web applications such as Open WebUI call the API from their server and are not affected.

## 7. Protection

1. **Guessing keys:** a key has 256 bits. In addition, after 10 failed attempts from one address within a minute, the hub answers that address with `429` for 5 minutes.
2. **Limits:** the existing limits of the gateway (request size, images, audio) apply unchanged.
3. **Log:** requests are logged with the client name, never with content or key.
4. **Status:** `GET /api/status` (management address only) lists the remote addresses and per client the last use and the number of requests and failed attempts.
5. **DNS rebinding:** the management address keeps its check of the sender and the `Host` header. The remote address needs no `Host` check: without a key, a request is refused, and a browser does not send the key to a foreign origin.
6. **No reverse proxy in front of the management address:** `127.0.0.1:7711` has no keys, no `max_parallel` and no rate limit for `/v1`, because only programs on the same computer reach it. A reverse proxy on the same computer that forwards this port (with `Host: 127.0.0.1` or `localhost`) would open `/v1` to everyone who reaches the proxy, without these limits; the management under `/api/` would still need the token ([settings](settings.md) § 6). Access from other devices is only through the remote address; for HTTPS it has its own TLS (§ 8).

## 8. Encryption

TLS is optional. `remote.tls` chooses one of three modes:

| `remote.tls` | Remote address speaks |
|---|---|
| `off` (default) | plain HTTP |
| `auto` | HTTPS with a certificate from the hub's own certificate authority (§ 8.4) |
| `files` | HTTPS with the certificate `tls_cert` and its key `tls_key` (PEM, with chain) |

1. With `off`, requests, answers and the key cross the local network in the clear. `setup` and the start log MUST point this out.
2. With `auto` or `files`, the remote address speaks only HTTPS, TLS 1.2 or newer; a plain HTTP request is refused.
3. In networks that others share (guest WLAN, shared flat, office) TLS SHOULD be used, or remote access SHOULD stay off.
4. **`auto`:** at the first start, the hub creates a certificate authority of its own (`remote-ca.pem`, key `remote-ca.key` readable only by the owner, ECDSA P-256, valid ten years). It MUST only be able to certify private addresses (§ 3.2) and the computer's name: critical name constraints, no intermediate authorities. Even with its key, nobody can create a certificate for a name or address on the internet with it; what remains is the risk that someone with the key impersonates another private address of the local network (e.g. a router) towards clients that trust it, which is why the key never leaves the hub. From it, the hub issues a certificate for all addresses it listens on and its name, at every start and whenever an address is added (valid 397 days). Clients trust `remote-ca.pem` once; `setup` and the start log show file and SHA-256 fingerprint.
5. **`files`:** for a certificate of one's own, e.g. from an own certificate authority or obtained by ACME for a name that points to the hub. The hub takes over renewed files without a restart, at the latest after one minute; unreadable files leave the previous certificate in place.

## 9. Setup

`swarmainet setup` asks per instance, before the node starts, also for an existing configuration: “Allow access from the local network with a key?” (default no). If yes:

1. it shows the private addresses of the computer and proposes `private:PORT` with the next free port after the management address;
2. it creates the first client (name asked, default `standard`) and shows URL and key once, optionally as a QR code;
3. it asks whether connections are encrypted (`tls: auto`, default no); with TLS it creates the certificate authority at once and shows file and fingerprint, without TLS it points out § 8.1.

If remote access is already on without TLS, `setup` offers to switch TLS on (`tls: auto`); port and clients stay, the clients have to switch to `https://` and trust the certificate authority.

On Windows, the firewall rule of the scheduled task also covers the remote address (private and domain networks).

## 10. Threats

| Threat | Countermeasure |
|---|---|
| Key gets known (log of an application, container image, screenshot) | one key per client, revocable without a restart (§ 4.4); hash only on the hub |
| Eavesdropping in the local network | optional TLS (§ 8); remote access off in shared networks |
| Trusted own certificate authority misused | name constraints: never names or addresses on the internet, only private addresses and the hub's name (§ 8.4); key only readable by the owner, never leaves the hub |
| Guessing keys | 256 bits, blocking after failed attempts (§ 7.1) |
| Remote address accidentally public | only private addresses, refused when loading (§ 3.2); no wildcard |
| Management from the network | management only on localhost (§ 6) |
| Client uses more open networks than allowed | one network per hub (§ 2); privacy class per client (§ 5.3) |
| Client reads the jobs of another | jobs bound to the client (§ 5.5) |
| A client blocks the hub | `max_parallel` (§ 5.4); the resource manager protects own use as before |
| Browser page calls the hub | no CORS (§ 6.3), no key without the application |

## 11. Implementation in stages

1. ✅ **Remote address and keys:** `remote.*`, `clients.json`, `swarmainet client`, authentication, rights, endpoint filter, failed-attempt blocking, status; tests for every rule.
2. ✅ **Setup and documentation:** question in `setup`, also for an existing configuration; firewall rule on Windows (the existing rule for the program covers it); documentation of usage and configuration.
3. ✅ **TLS** (§ 8): optional, `auto` with an own certificate authority with name constraints, `files` with renewal without a restart; question in `setup`.

**Gate:** in a test with a private hub, Open WebUI in a Docker container on the hub and an application on a second computer in the local network both work with their own keys; a revoked key is refused within 5 s; `/api/*` and the web UI cannot be reached through the remote address; a public address in `remote.listen` is refused when loading.

✅ **Met on hardware (8 Dec 2026):** a private hub on a DGX-Spark-class computer with its own model, set up with `swarmainet setup`, listened on all its private addresses (LAN, several Docker and Compose networks, IPv6 ULA). Open WebUI in a Docker container on the hub used it with its own key. A second computer in the LAN used it with another key: `/v1/models` and a chat answered by the hub's model succeeded, `/api/status`, `/api/stop` and the web UI answered `404`, without a key `401`, and the management port could not be reached from the LAN. After `swarmainet client revoke`, the key was refused after 0.8 s. Refusing public addresses is covered by tests.

## 12. Open questions

1. **VPN:** should addresses of a VPN (e.g. Tailscale, `100.64.0.0/10`) be allowed, so that clients on the move reach the hub? Not in the first version (only the local network).
2. **Budgets per client:** limits for tokens or tasks per day in addition to `max_parallel`?
3. **Client certificates** instead of keys (mTLS) for applications that support them?
