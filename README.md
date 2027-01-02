<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="logos/png/ai-swarms-net-dark.png">
    <img src="logos/png/ai-swarms-net-light.png" width="620" alt="AI-Swarms.net">
  </picture>
</h1>

**English** · [Deutsch](de/README.md)

<p align="center">
  <a href="https://github.com/rainer-sharp/Ai-Swarms.net/releases/latest"><img alt="Release" src="https://img.shields.io/github/v/release/rainer-sharp/Ai-Swarms.net"></a>
  <a href="LICENSE"><img alt="License: AGPL-3.0" src="https://img.shields.io/badge/license-AGPL--3.0-blue"></a>
  <img alt="Linux, macOS, Windows" src="https://img.shields.io/badge/platform-Linux%20%7C%20macOS%20%7C%20Windows-lightgrey">
</p>

**Why does this project even exist?**
The idea arose following a lengthy discussion during an AI training course about the use of AI in our own projects and within companies to improve processes.
There, we had an in-depth discussion about the risks of relying on large providers and their models. You’re completely at the mercy of these providers, both in terms of availability and the behavior of the models. But if you want to remain competitive, you’ll have to use AI in the future.

This kept me up all night, and it occurred to me that the opposite of something big might be something small—and that there’s such a thing as “swarm intelligence.”
This gave rise to the idea for this project and the following hypotheses:
* A swarm of small specialists can perform the tasks of models from large providers.
* If one member of the swarm fails or is temporarily unavailable, others can take over its task.
* Models of similar strength but with different focuses can achieve more together than each on its own – for example, one that programs well and one that knows finance, when building accounting software. Two equally good coding models, by contrast, will gain little from each other.

I’ve already been able to verify the first and second points through testing with my limited resources.
As for the third point, I’ve been unable to conduct tests because I lack the necessary resources. Although everything has been implemented for this purpose, I haven’t been able to provide proof. I would greatly appreciate any help with this.


**Local language models form a team – across computers, sites and people.** AI-Swarms.net connects the computers on which you run models – with Ollama, llama.cpp, vLLM or LM Studio – into a swarm: your devices at home and in the office, the machines of a club or team, or anyone in the open network. One node per site or member is enough: further computers join as model servers, and devices, containers and agents use the node with a key of their own. The nodes find each other over the internet, also behind NAT and without open ports. For each request your node assembles a team from the models of all nodes: one model drafts, a model from a different family reviews, and revisions happen only if flaws are found. Your applications talk to the swarm as if it were a single OpenAI endpoint – no cloud, no central server.

<p align="center"><img src="docs/overview.svg" width="900" alt="Applications use one OpenAI endpoint; nodes at several sites and of a group form a team of models, peer to peer"></p>

**Try it** on a computer with a model server such as Ollama, on Linux or macOS – one command installs the latest release and sets up a node in a short dialogue; it finds your models on its own:

```sh
curl -fsSL https://raw.githubusercontent.com/rainer-sharp/Ai-Swarms.net/main/install.sh | sh
```

On Windows, in PowerShell: `irm https://raw.githubusercontent.com/rainer-sharp/Ai-Swarms.net/main/install.ps1 | iex`. Then point Open WebUI, your IDE or any OpenAI client at `http://127.0.0.1:7711/v1` and choose the model `swarmainet`. More in the [quick start](#quick-start).

<p align="center"><img src="docs/demo.svg" width="900" alt="A real request: draft by llama3.1:8b on node A, review by Qwen3.8-Flash on node B with two flaws found, revision on node A, then the answer"></p>

> **Status:** a prototype in active development, running on real hardware across several sites, with measurements instead of promises. Protocol version 0.1; incompatible changes are still possible. What is measured and what is still open: [status](docs/status.md).

## Why a swarm

<p align="center"><img src="docs/assets/AI-Swarms-Werbeanimation-EN.gif" width="800" alt="What happens during an outage: with one provider, everything stops; in the swarm, single nodes go offline and other routes take over. Measured: 1 provider 90 %, 2 providers 99.8 %, 3 providers 100 % of the requests answered"></p>

- **No single point of failure:** there is no central server and no single provider. Requests go directly between the nodes; if a node or model fails or refuses, the swarm hands the request to another that offers the same ability, and after an outage the nodes reconnect on their own. The more nodes, the more alternatives: in a measurement with each provider unavailable a fifth of the time and a deadline of 5 s, one provider answered 90 % of the requests, two of the same model 99.8 %, three all ([report](bench/report-failover.md)).
- **More than one machine can hold:** the swarm combines models that do not fit into the memory of one computer together. In a measurement, a strong model on one machine with small specialists and an image model on another solved 27 of 30 tasks with code, calculation and an image; the large models alone solved none ([report](bench/report-mix-gen-full.md)).
- **Privacy by design:** your models run on your own hardware, not in a cloud. For each request you decide who may see it: only your own devices, your trusted circle, strangers only in shortened and pseudonymised form, or everyone. The default is the trusted circle; nothing goes public unless you allow it.
- **Models configured in one place:** applications only know the address of their node and the model `swarmainet`. Which servers and models exist is set once, on the node that offers them. Add a server or swap a model, and Open WebUI, IDEs, agents and your own programs keep working unchanged – at home, and on the road through your private network without a VPN. For example, a program that sent its recordings to a fixed transcription server now sends them to its node, and the swarm picks the model.
- **Splitting and distributing work:** a task is split into parts that the matching models work on, in parallel where possible – e.g. a 57-minute recording transcribed in seven pieces in under three minutes.

What has not been shown yet: whether chat models with different focuses, such as programming and finance, give better answers together than the best of them alone. Two models with the same focus are not expected to gain much, and measurements so far agree. A proof needs models with truly different focuses and larger tests ([status](docs/status.md#what-is-shown-and-what-is-open)).

**An LLM swarm, not an agent swarm.** “AI swarm” usually means a framework in which one program steers several agents – roles with their own prompts and tools, often all on the same cloud model. AI-Swarms.net works one level below: the members of the swarm are the language models themselves, on different computers and model servers that find each other over a peer-to-peer network. Agents and applications use the swarm like a single model. Nor does the swarm split one model across machines: each model runs whole on its own computer.

## What it does

<p align="center"><img src="docs/assets/openwebui-image-demo.gif" width="800" alt="Open WebUI with the model swarmainet: a prompt for a butterfly on a garden table with a tea set, the swarm generates the image, then a peacock butterfly on the saucer; waiting times sped up"></p>

- **One endpoint for all models:** OpenAI-compatible API at `http://127.0.0.1:7711/v1` for Open WebUI, IDEs and coding agents, including tool calls.
- **One hub for the whole local network:** other devices, containers and agents use a node with a key of their own each, optionally over TLS, without running a node themselves ([remote access](docs/usage.md#remote-access-from-the-local-network)).
- **Collaboration by pattern:** best specialist, several models in parallel with synthesis, or a draft reviewed by a different model family. The response shows which model contributed what.
- **Three kinds of network:**
  - **Private network** for your own devices, closed off with a shared key.
  - **Group network** for clubs, teams and companies: a certificate per node, members admitted via invitation link and removed individually within seconds, without a central server.
  - **Open network** for everyone, with restricted rights for strangers.
- **Across sites:** nodes behind NAT, CGNAT or DS-Lite find each other without open ports, directly, via hole punching or through a helper.
- **Your data stays with you:** for each request you decide who may see it (local only, trusted devices, public). You decide per network which tools foreign models get to see.
- **Your hardware stays yours:** your own requests take priority. A node only computes for others if you switch it on, and only within time windows, under GPU and temperature limits, or when there is surplus solar power.
- **Fair in the open network:** strangers are served in proportion to what they give back, and checked work counts more than many tokens; free riders and fake identities get at most a tenth of the capacity, measured in a simulation and on hardware ([credit](spec/credit.md)).

## Quick start

Requirements: a running inference server with an OpenAI-compatible API, e.g. Ollama. On Linux and macOS, one command installs the latest release and sets up the node – network, models, offering, remote access, service – in a short dialogue ([installation](docs/installation.md#quick-start)):

```sh
curl -fsSL https://raw.githubusercontent.com/rainer-sharp/Ai-Swarms.net/main/install.sh | sh
```

On Windows, in PowerShell: `irm https://raw.githubusercontent.com/rainer-sharp/Ai-Swarms.net/main/install.ps1 | iex` ([installation](docs/installation.md#windows)). Prebuilt archives for Linux, macOS and Windows are in the [releases](https://github.com/rainer-sharp/Ai-Swarms.net/releases); building from source and setting up step by step: [installation](docs/installation.md).

When the node runs, test it:

```sh
curl -s http://127.0.0.1:7711/v1/chat/completions -H 'Content-Type: application/json' \
  -d '{"model":"swarmainet","messages":[{"role":"user","content":"What is a prime sieve?"}]}'
```

Or in Open WebUI, enter the URL `http://127.0.0.1:7711/v1` under *Settings → Connections* and select the model `swarmainet`. The answer shows which models worked on it.

- **Which network:** `setup` offers the open network, a **private network of your own** or an invitation link. In a private network, only your devices that you invite can see the node; in the open network it is visible to others with its peer ID and address, but accepts no foreign tasks until you enable that ([network types](docs/networks.md)).
- **Start node of the project:** a new node finds the open network via `seed.ai-swarms.net`. This start node only helps with finding and connecting: it runs no models, sees no prompts or answers, and nodes that are connected keep working without it. What it does, what it sees and what happens if it is down: [the public start node](docs/networks.md#the-public-start-node).
- **More devices:** on a running node, run `swarmainet invite -with-key`, and on the new device choose the invitation link in `setup` (or `swarmainet join '<link>'`). On a LAN the devices then find each other on their own; for multiple sites see [network types](docs/networks.md#several-sites).
- **Devices and containers without a node of their own:** allow remote access in `setup` and give each application its own key ([usage](docs/usage.md#remote-access-from-the-local-network)).

## Documentation

| | |
|---|---|
| [Installation](docs/installation.md) | Building, setup, continuous operation on Linux and Docker |
| [Usage](docs/usage.md) | Model names and patterns, Open WebUI, coding agents, commands, diagnostics |
| [Network types](docs/networks.md) | Private network, group network, open network, multiple sites, helpers |
| [Configuration](docs/configuration.md) | All keys and files |
| [Status](docs/status.md) | What has been tested, what is missing |
| [Concept](docs/concept.md) | Vision, decisions, roles, trust, roadmap |
| [Glossary](docs/glossary.md) | Terms from network, tasks, cooperation and credit |
| [Specification](spec/README.md) | Protocol, network layer, security model |
| [Changelog](CHANGELOG.md) | Changes per version |

All documents exist in English and German; each German version has the same file name in a `de/` subfolder, starting with [de/README.md](de/README.md).

## Security

AI-Swarms.net has not been audited. Share confidential content only with your own devices or members of a group network. In the open network, foreign nodes see whatever you send as `public`. Please do not report vulnerabilities publicly; follow the process described in [SECURITY.md](SECURITY.md).

## Contributing

Bug reports, measurements with other models and experience from other networks are welcome, see [CONTRIBUTING.md](CONTRIBUTING.md). Contributions are welcome under the project's licenses, with a sign-off under the [Developer Certificate of Origin](DCO).

### Help make the network more resilient

The open network currently relies on a single DNS seed (`seed.ai-swarms.net`) for new nodes to find their way in. If you'd like to help make the network more decentralized and resilient, you can operate your own seed – it's a simple helper node that only relays connections and participates in the DHT, no GPU required. A small VPS is enough.

**How to contribute:**
1. Set up a helper node on a server with a public IP
2. Configure it as a DNS seed (see [docs/networks.md#running-your-own-dns-seed](docs/networks.md#running-your-own-dns-seed))
3. Share your seed in [GitHub Discussions → Announcements](https://github.com/rainer-sharp/Ai-Swarms.net/discussions/categories/announcements)

**Configuration example:**
```yaml
node:
  network_id: swarmainet
  helper: true
  announce: true
  providers: []
```

Users can then configure multiple seeds for redundancy:
```yaml
node:
  dns_seeds:
    - "_dnsaddr.seed.ai-swarms.net"
    - "_dnsaddr.seed.your-community.org"
```

The more publicly reachable nodes there are, the less the network depends on any single operator. Full guide: [docs/networks.md#running-your-own-dns-seed](docs/networks.md#running-your-own-dns-seed).

## License

AI-Swarms.net is a community project and free software under the [GNU AGPL-3.0-or-later](LICENSE). Anyone who modifies and distributes it, or offers it as a network service, must disclose the source code.

The documentation and specification are licensed under [CC BY 4.0](LICENSE-DOCS); for the distinction see [LICENSING.md](LICENSING.md).

The benchmark tasks in `bench/` are taken from HumanEval and GSM8K (© OpenAI, MIT).
