# Network types

**English** · [Deutsch](de/networks.md)

AI-Swarms.net knows three kinds of networks. A node can belong to several at once.

| | Private network | Membership network | Open network |
|---|---|---|---|
| For | your own devices | groups, clubs, companies | everyone |
| Access | shared key (PSK) | certificate per node | free |
| Remove individuals | no, only a new key for everyone | yes, via revocation list within seconds | – |
| Trust | all members | admitted members, not helpers | nobody except `trusted_peers` |
| Tools without a list | all | none | none |
| Across sites | with your own helper | with your own helper that cannot read along | via foreign relays and DHT |
| Tested on hardware | yes | yes, two sites | yes, two sites |
| Network ID | free, e.g. `p-3fa91c07` | `m-…` derived from the root key | `swarmainet` |

## Private network: own devices

All devices with the same key form a closed network and are considered trusted. Whoever does not have the key does not even get through the connection handshake. `swarmainet init` sets up such a network by default, with a random ID `p-…` and a fresh key; further devices join it via an [invitation](#invitations).

By hand, e.g. for an existing configuration:

```sh
swarmainet psk ~/.swarmainet/swarm.key
```

Copy the file to all devices and enter it under `node.network_key_file`; a network ID of its own (`node.network_id`, e.g. `p-3fa91c07`) separates the network from others. It is easier via an [invitation](#invitations). Private networks run over TCP only, because libp2p does not support the key for QUIC.

Alternatively, individual devices can be trusted without a shared network: enter their peer IDs under `node.trusted_peers`.

### Invitations

```sh
swarmainet invite -with-key [-peer <address>] [-net <network>] [-qr] [-qr-png <file>]   # on a running node
swarmainet join '<link>'                                         # on the new device
```

`invite` takes the addresses of the running node (without loopback; in the open network only public ones, with `-lan` also local ones), with `-peer` further ones, e.g. those of a helper, plus the configured trackers. `-with-key` embeds the network key: **whoever has the link is a member.** So only pass the link on confidentially. Without the key in the link, it is given to `join -key FILE`. With `-qr`, the link additionally appears as a QR code in the terminal, e.g. to read it with a phone; with `-qr-png FILE` it is written as a QR code to a new PNG image, e.g. to show it on another screen or to print it. With a key, the same applies to the code and the image as to the link: do not photograph the code, delete it from the phone after the transfer, pass the image on only confidentially and delete it everywhere after joining.

`join` creates the configuration if needed, stores the key as `~/.swarmainet/<network_id>.key` (permissions 0600), enters addresses under `node.bootstrap` and trackers under `node.trackers` and keeps the comments in the file. If the node already belongs to a network, the new one is added under `node.networks` with the next free port. The private network created by `init` is replaced instead, as long as the node has never run and has no entry addresses.

### Several sites

Because of the key, a private network cannot use foreign relays. If the devices are at different sites behind NAT, it needs **a helper node of its own** that all sides can reach:

- **Helper on the internet:** a helper node on a server with a public address, e.g. via [Docker](#helper-nodes-with-docker). All sites connect to it outgoing. Guide for a VPS with firewall and DNS: [`deploy/vps/`](../deploy/vps/README.md).
- **Helper behind a port forwarding:** e.g. a Raspberry Pi behind a FritzBox and a second router, isolated from the home network, reachable via a DNS name. Step-by-step guide: [`deploy/raspberry-pi/`](../deploy/raspberry-pi/README.md).
- **Bridge node:** a node at a place that both sides can reach **on their own**, e.g. a VM with a VPN to the other site. It does not need to be reachable itself, no port is opened. There set `node.helper: true` (only relay and DHT server, without models) or `node.relay_service: true` (in addition to its own models) and enter at least one node of each side under `node.static_peers`.

The other nodes automatically reserve a relay slot at the helper, find the other side via peer exchange and reach it through the helper. As soon as a direct path is possible, the node replaces the relay connection with a direct one. Every node re-establishes expired relay connections on its own (by default after 10 min or 8 MiB; a helper of a private network raises this with `node.relay_limits`, e.g. for recordings, see [`deploy/vps/private.yaml`](../deploy/vps/private.yaml)). A single helper is a single point of failure between the sites; a second one fixes that.

### Own devices count as foreign

For the resource manager, every task that comes from another node is a foreign task, also one from your own notebook in your own private network. It goes through the same limits under `resources` as a task from a stranger, in this order:

1. **Own use takes priority** (`prioritize_own_use`, default `true`): while the node itself answers a request, e.g. from an Open WebUI on the same computer, it refuses tasks from your other devices.
2. **Slots** (`hardware.max_parallel_jobs`, default **1**): at most this many foreign subtasks at a time. Everything beyond is refused with "keine freien slots" (no free slots); the requesting node sends it again a little later, so it works, but slower.
3. **Time windows, GPU minutes, GPU utilisation, temperature, RAM reserve** (`schedule.windows`, `schedule.gpu_minutes_per_day`, `hardware.gpu_util_mean_max` …): in the default configuration, foreign tasks are only accepted on weekdays from 22:00 to 07:00 and at weekends.

**Priority over strangers** (`prioritize_own_devices`, default `true`): if a task from an own device finds no free slot because a stranger or a group member holds it, the node aborts that task and takes the one from the own device. Own devices are all nodes of a private network and, in the open network, the peers in `trusted_peers`. The other limits still apply, and nobody is aborted if one of them refuses.

If the private and the open network run as separate instances on the same computer, give both the same `yield_lock` and set `yield: true` in the open one. Then tasks from own devices and own use in the private instance also displace strangers in the open one ([specification](../spec/own-devices.md) § 7):

```yaml
# config.yaml of the private instance
resources:
  yield_lock: ~/.swarmainet/priority.lock
# config.yaml of the open instance
resources:
  yield_lock: ~/.swarmainet/priority.lock
  yield: true
```

The defaults protect a computer that also serves strangers. A node that only serves your own devices can usually take more: servers such as vLLM process many requests at the same time, and Ollama or llama-swap queue additional ones themselves. Reading an answer aloud sentence by sentence, OCR with several pages or several devices at once then no longer wait for the one slot. For the node of the private network on such a server, for example:

```yaml
resources:
  prioritize_own_use: false   # only if all requests come from your own devices
  hardware:
    max_parallel_jobs: 4
  schedule:
    windows: []               # no time windows: own devices at any time
```

The RAM reserve still applies: a foreign task does not make the node load a large model when memory is short. Settings like these belong only in the configuration of the private network; a node in the open network or a group network has its own configuration and keeps its own limits ([several networks](#several-networks-at-once)).

## Membership network: groups and companies

A membership network replaces the shared key with a **certificate per node**. Individuals can be admitted and removed without touching the others, and a helper on the internet carries the network without seeing or accepting tasks. It needs neither a certificate authority nor a central server. Specification: [`spec/membership.md`](../spec/membership.md).

```sh
swarmainet network create                      # root key, then store it offline
swarmainet member request -net m-…             # on the future issuer
swarmainet member issue -net m-… -role issuer <peer-id>
swarmainet member install -root <key> FILE

swarmainet run                                 # the issuer must be running for invitations
swarmainet member invite -net m-… [-qr] [-qr-png <file>]   # link: single use, at most 24 hours
swarmainet join '<link>'                       # on the new node
```

On Ubuntu, [`deploy/linux/gruppe-beitreten.sh`](../deploy/linux/README.md#setting-up-a-node-for-a-group-network) takes care of all steps after `git clone` for a new member, including installing Go.

**Roles:** `issuer` admits, `member` gives and receives tasks, `helper` only carries the network. A helper is invited with `member invite -role helper`. An invitation link is valid once and names the issuer; the one-time token only goes to the issuer, not to the helper.

**Removing:** `swarmainet member revoke -net m-… <peer-id|name>` on the issuer. The running node distributes the revocation list within seconds, everyone disconnects the revoked node, and running tasks from it are aborted. Whoever is not reachable at the moment learns about it at the next connection. The root revokes from a removable medium with `member revoke -root-key FILE …`, followed by `member import-crl` on a running node.

**Validity:** members and helpers are valid for 30 days and renew themselves from half of that time on if an issuer is reachable. An issuer therefore has to be online at least every 15 days, at the same time as the member. Issuer certificates (365 days) are renewed by the root manually; `swarmainet status` warns 7 days in advance.

**Limits:** membership networks run without DHT, trackers and DNS seeds and are meant for up to about 64 nodes. They need a correct clock, because certificates expire.

## Open network

Without a network key and without membership, a node is in the open network (`network_id: swarmainet`); `swarmainet init -open` sets this up, as does joining an invitation into the open network. No foreign peer is trusted there:

- Tasks with `X-SwarmAiNet-Privacy: public` may go to foreign nodes, `trusted` and `reduced` only to `trusted_peers`.
- A node only accepts foreign tasks with `resources.accept_public_tasks: true`.
- Foreign models only see tools from `allowed_tools`, none without a list.
- If suitable providers are missing for a `public` task, the coordinator searches for them via the DHT.

**Protection in the open network:**

- **AutoNAT** checks the node's own reachability (`reachability` in the status, per address family under `reachability_by_family`). Unreachable nodes reserve relay slots, reachable ones automatically become DHT servers.
- **No internal addresses** (LAN, loopback) in identify, DHT, peer exchange and tracker. For a test network on the LAN, `node.announce_private: true` lifts this.
- **Rate limits** for foreign peers: 10 tasks per minute and peer, 60 in total; 6 capability and peer exchange requests each per minute and peer.
- **Diversity filter** of the DHT routing table against eclipse attacks.
- **Relay automatically:** publicly reachable nodes relay connections of others (`node.relay_service: auto`, with conservative limits, can be disabled with `false`). This way the network carries itself like BitTorrent, even if the start node goes away.
- **Entry via DNS seeds:** a new node without peers asks the built-in seed `seed.ai-swarms.net` (TXT records under `_dnsaddr.seed.ai-swarms.net`) for entry nodes; after that, peer cache, peer exchange and DHT carry it. It asks again if its DHT routing table becomes empty or it has no relay slot behind NAT, e.g. after the start node was down. Own seeds with `node.dns_seeds`, disable with `[none]`.
- **Port forwarding via UPnP/NAT-PMP** (`node.port_mapping: true`, opt-in) makes a node behind a home router reachable without configuring the router manually. The forwardings expire within a minute after the node ends. On a FritzBox, "Allow automatic port forwarding" must be set for the device; that, however, allows every program on this device to open ports. It does not help with DS-Lite and CGNAT.

### The public start node

So that a new node finds the open network without any address being entered, the project runs a start node at `seed.ai-swarms.net` on a small VPS ([setup](../deploy/vps/README.md)). It is a node like any other, only with fixed tasks:

- **What it does:** it names entry nodes to new nodes (DNS seed), answers in the DHT and relays connections for nodes behind NAT until they can connect directly (hole punching). Each relayed connection is limited to 10 minutes and 8 MiB.
- **What it does not do:** it runs no models, accepts no tasks and coordinates nothing. Requests and answers go directly between the nodes involved.
- **What it sees:** like any node, which peer IDs and addresses connect to it and how much traffic it relays. It cannot read relayed traffic, because the nodes encrypt their connection end to end. It sees neither prompts nor answers.
- **If it is down:** nodes that were connected before stay connected via peer cache, peer exchange and DHT; reachable nodes relay for others themselves (`node.relay_service: auto`). Only a node starting for the very first time needs it, or instead an invitation link with an entry point from a publicly reachable node of the open network (`swarmainet invite`, then `swarmainet join '<link>'` or the link in `setup`).
- **Independent of the project:** anyone can run a start node of their own in the same way and enter it with `node.dns_seeds` or as `node.bootstrap`. The more nodes are publicly reachable, the less the network depends on this one ([spec/p2p-layer.md](../spec/p2p-layer.md) § 6.1).

### Running your own DNS seed

A DNS seed is a publicly reachable node of the open network plus DNS records that name it. Usually this is a helper: it carries the network, but runs no models and accepts no tasks. Every additional seed makes the entry less dependent on the project's start node.

**Requirements:** a server with a fixed public IPv4 or IPv6 address, one open port (TCP, and UDP for QUIC) and a domain whose DNS records you can edit. A GPU is not needed.

**1. Configuration.** The template is [`deploy/vps/open.yaml`](../deploy/vps/open.yaml), with your own name and without `dns_seeds: [none]`: that line is only meant for the project's start node. Your seed should itself find the rest of the network via the built-in seed.

```yaml
node:
  data_dir: /data                  # without Docker e.g. ~/.swarmainet
  listen:
    - /ip4/0.0.0.0/tcp/4712
    - /ip4/0.0.0.0/udp/4712/quic-v1
    - /ip6/::/tcp/4712
    - /ip6/::/udp/4712/quic-v1
  announce:                        # public name of the server
    - /dns/seed.example.org/tcp/4712
    - /dns/seed.example.org/udp/4712/quic-v1
  gateway: 127.0.0.1:7712          # local only
  network_id: swarmainet           # open network, without a key
  mdns: false
  helper: true                     # relay and DHT server, no models, no tasks
  relay_limits:
    reservations: 128              # default: 32

backends: []
```

**2. Starting.** Setting up the server, firewall and Docker is described in the [VPS guide](../deploy/vps/README.md) (sections 1, 2 and 4); only the container `seed` is needed. Without Docker: install the program ([installation](installation.md)), save the configuration as `~/.swarmainet/config.yaml` and start it with `swarmainet run` or as a [systemd service](../deploy/linux/README.md). `setup` does not offer a helper mode.

**3. DNS records.** The peer ID is shown by `swarmainet status` in the field `peer_id`:

```
seed.example.org.            300  IN  A     <IPv4 of the server>
seed.example.org.            300  IN  AAAA  <IPv6 of the server>
_dnsaddr.seed.example.org.   300  IN  TXT   "dnsaddr=/dns/seed.example.org/tcp/4712/p2p/<peer ID>"
_dnsaddr.seed.example.org.   300  IN  TXT   "dnsaddr=/dns/seed.example.org/udp/4712/quic-v1/p2p/<peer ID>"
```

Omit the A or AAAA record if the server does not have that kind of address. A seed may also name several nodes, each with its own TXT records. The peer ID depends on `identity.key` in the data directory: back this file up, otherwise the records no longer match after a move.

**4. Checking.**

- `dig +short TXT _dnsaddr.seed.example.org` shows the records.
- `swarmainet status` on the server shows `relay_service: true`, under `dht` the `mode: server` and, after some time, `reachability: public`.
- From another node in the open network: `swarmainet ping /dns/seed.example.org/tcp/4712/p2p/<peer ID>`.

**Using it.** Other nodes enter the domain, **without** the prefix `_dnsaddr.`, which the node adds itself. An own list replaces the built-in seed, so name it as well:

```yaml
node:
  dns_seeds:
    - seed.ai-swarms.net
    - seed.example.org
```

As long as a node needs an entry point, it asks all seeds listed and dials up to 8 randomly chosen nodes from each. If one seed is down, the others are enough. The records are only a hint: the peer ID is checked when connecting, and a seed has no special rights.

**What the operator sees:** the same as with the [project's start node](#the-public-start-node), i.e. peer IDs, addresses, connection times and relayed volume, but no prompts or answers. As a DHT server it also stores part of the references to which peer offers which skills, and sees searches for them. Any publicly reachable node of the open network can see this too.

**Sharing your seed:** Post it in [GitHub Discussions → Announcements](https://github.com/rainer-sharp/Ai-Swarms.net/discussions/categories/announcements) so others can find and use it. A short post with the seed domain and optionally the global region is enough.

## Several networks at once

Further networks are listed under `node.networks`, each with its own port, its own DHT and by default its own peer ID (`identity: separate`), so that participation in a private network cannot be recognised in the open one. Backends, resource manager and receipts are shared; `provide`, `accept_public_tasks`, `dns_seeds` and others apply per network and take the values of the first one if not specified; `trackers`, `trusted_peers`, `allowed_tools` and others have to be entered per network ([list](configuration.md#network-keys-node)). Tasks of the classes `trusted` and `reduced` only go to peers of private networks, membership networks or to `trusted_peers`; `public` may go into any network. Example in [`config.example.yaml`](../config.example.yaml); `ping` and `invite` choose the network with `-net`.

## How nodes find each other

A node finds others via peer cache, mDNS, invitation, `bootstrap` addresses and trackers; after that, peer exchange (`node.pex`) and a Kademlia DHT per network (not in membership networks) carry it. Connections are made directly, via hole punching or via a relay. No node needs an open port for this as long as there is a reachable helper somewhere. Specification: [`spec/p2p-layer.md`](../spec/p2p-layer.md).

### IPv6 and DS-Lite

By default, nodes also listen on IPv6 (`/ip6/::/tcp/4711`, in the open network additionally QUIC). Public IPv6 addresses are announced, ULA and link-local addresses only in the private network.

**Behind DS-Lite or CGNAT**, the connection shares an IPv4 address with others; via IPv4 a node is then never reachable from outside, not even with port forwarding or UPnP. It still works: outgoing it reaches helpers, relays and DHT via IPv4 and IPv6, and via a relay slot it is reachable for everyone. Between two IPv6-capable sites, hole punching usually succeeds because IPv6 does not rewrite ports; this was confirmed on hardware with QUIC. A node behind DS-Lite only becomes reachable without a relay via IPv6, with an IPv6 forwarding for port 4711 in the router's firewall. `swarmainet status` shows this under `reachability_by_family` (e.g. `ip4: private`, `ip6: public`), and `hints` explains it.

**Privacy:** if the operating system derives the IPv6 address from the MAC address (EUI-64, recognisable by `ff:fe` in the middle), it is a permanent device identifier in the open network. With NetworkManager, `ipv6.addr-gen-mode stable-privacy` helps.

### Tracker

`swarmainet tracker` runs an address mailbox for nodes without fixed addresses. The default is `127.0.0.1:7720` behind a TLS reverse proxy (`-trust-proxy` then takes the sender IP from it); with `-tls-cert`/`-tls-key` it listens via HTTPS itself. Records are kept in memory only and expire after an hour. Nodes with `node.trackers: [https://…]` deposit their addresses there every 20 minutes and fetch those of others as long as they have few peers. In a private network everything is encrypted: the tracker sees neither the network ID nor members or addresses. Nodes only accept trackers via HTTPS (`http` only for localhost).

## Helper nodes with Docker

A helper node carries the network (entry, DHT server, relay), needs no GPU and is suitable for a server with a public address. Template: [`deploy/docker/`](../deploy/docker/compose.yaml).

```sh
cd deploy/docker
mkdir data && cp helper.yaml data/config.yaml     # enter the network ID
cp ~/.swarmainet/swarm.key data/swarm.key         # key of the private network
sudo chown -R 65532:65532 data                    # the container runs as nonroot
docker compose up -d --build
docker compose exec helper swarmainet status -config /data/config.yaml
docker compose exec helper swarmainet invite -config /data/config.yaml -with-key
```

The container uses host networking (`network_mode: host`) so that reachability and IPv6 are correct; incoming, only 4711/tcp needs to be open (open network additionally 4712/tcp+udp, see template). Optionally a tracker runs alongside: `docker compose --profile tracker up -d`. A named volume works instead of a directory too. The image alone: `docker build -t swarmainet .`

For the helper of a membership network, see [`deploy/vps/`](../deploy/vps/README.md), section on the group network.
