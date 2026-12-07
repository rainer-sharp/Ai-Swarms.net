<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="logos/png/ai-swarms-net-dark.png">
    <img src="logos/png/ai-swarms-net-light.png" width="620" alt="AI-Swarms.net">
  </picture>
</h1>

**English** · [Deutsch](de/README.md)

**An LLM swarm: local language models form a team.** AI-Swarms.net connects the computers on which you run models with Ollama, llama.cpp, vLLM or LM Studio into a swarm. For each request it assembles a team: one model drafts, a model from a different family reviews, and revisions happen only if flaws are found. Your applications talk to the swarm as if it were a single OpenAI endpoint.

> **LLM swarm, not agent swarm.** “AI swarm” usually means a framework in which one program steers several agents – roles with their own prompts and tools, often all on the same cloud model. AI-Swarms.net works one level below that: the members of the swarm are the language models themselves, running on different computers and model servers, which find each other over a peer-to-peer network. Agents and applications use the swarm like a single model; a coding agent works with it as with any OpenAI-compatible API. Nor does the swarm split one model across machines: each model runs whole on its own computer.

> **Status: in active development and running on real hardware.** The local swarm as well as private networks, group networks and the open network work across multiple sites. Protocol version 0.1; incompatible changes are still possible. What is measured and what is still open: [Status](docs/status.md).

> The documentation and specification are available in English and German: each German version sits under the same file name in a `de/` subfolder, starting with [de/README.md](de/README.md).

## Why a swarm

- **No single point of failure:** there is no central server and no single provider. Requests go directly between the nodes; if a node or model fails or refuses, the swarm hands the request to another that offers the same ability, and after an outage the nodes reconnect on their own. The more nodes, the more alternatives: in a measurement with each provider unavailable a fifth of the time and a deadline of 5 s, one provider answered 90 % of the requests, two of the same model 99.8 %, three all ([report](bench/report-failover.md)).
- **More than one machine can hold:** the swarm combines models that do not fit into the memory of one computer together. In a measurement, a strong model on one machine with small specialists and an image model on another solved 27 of 30 tasks with code, calculation and an image; the large models alone solved none ([report](bench/report-mix-gen-full.md)).
- **Privacy by design:** your models run on your own hardware, not in a cloud. For each request you decide who may see it: only your own devices, your trusted circle, strangers only in shortened and pseudonymised form, or everyone. The default is the trusted circle; nothing goes public unless you allow it.
- **Splitting and distributing work:** a task is split into parts that the matching models work on, in parallel where possible – e.g. a 57-minute recording transcribed in seven pieces in under three minutes.

What has not been shown yet: whether a team of chat models gives better answers than the best single model for text, code and calculation. That needs larger tests with many participants ([status](docs/status.md#what-is-shown-and-what-is-open)).

## What it does

- **One endpoint for all models:** OpenAI-compatible API at `http://127.0.0.1:7711/v1` for Open WebUI, IDEs and coding agents, including tool calls.
- **Collaboration by pattern:** best specialist, several models in parallel with synthesis, or a draft reviewed by a different model family. The response shows which model contributed what.
- **Three kinds of network:**
  - **Private network** for your own devices, closed off with a shared key.
  - **Group network** for clubs, teams and companies: a certificate per node, members admitted via invitation link and removed individually within seconds, without a central server.
  - **Open network** for everyone, with restricted rights for strangers.
- **Across sites:** nodes behind NAT, CGNAT or DS-Lite find each other without open ports, directly, via hole punching or through a helper.
- **Your data stays with you:** for each request you decide who may see it (local only, trusted devices, public). You decide per network which tools foreign models get to see.
- **Your hardware stays yours:** your own requests take priority. A node only computes for others if you switch it on, and only within time windows, under GPU and temperature limits, or when there is surplus solar power.

## Quick start

Requirements: a running inference server with an OpenAI-compatible API, e.g. Ollama. On Linux and macOS, one command installs the latest release and sets up the node – network, models, offering, service – in a short dialogue ([installation](docs/installation.md#quick-start)):

```sh
curl -fsSL https://raw.githubusercontent.com/rainer-sharp/Ai-Swarms.net/main/install.sh | sh
```

On Windows, in PowerShell: `irm https://raw.githubusercontent.com/rainer-sharp/Ai-Swarms.net/main/install.ps1 | iex` ([installation](docs/installation.md#windows)).

By hand instead: [releases](https://github.com/rainer-sharp/Ai-Swarms.net/releases) contain the program ready to run for Linux, macOS and Windows ([installation](docs/installation.md#prebuilt-binaries)); building it yourself needs Go 1.27:

```sh
git clone https://github.com/rainer-sharp/Ai-Swarms.net.git
cd Ai-Swarms.net
go build -o swarmainet ./cmd/swarmainet

./swarmainet setup                   # dialogue as above; or step by step:
./swarmainet init                    # creates ~/.swarmainet/config.yaml and a private network of your own
$EDITOR ~/.swarmainet/config.yaml    # add your models under backends
./swarmainet run
```

An example of the `backends` section with two model families is in [`config.example.yaml`](config.example.yaml). Then:

```sh
curl -s http://127.0.0.1:7711/v1/chat/completions -H 'Content-Type: application/json' \
  -d '{"model":"swarmainet","messages":[{"role":"user","content":"What is a prime sieve?"}]}'
```

Or in Open WebUI, enter the URL `http://127.0.0.1:7711/v1` under *Settings → Connections* and select the model `swarmainet`.

> `init` sets up a **private network of your own** with a fresh key: only your devices that you invite can see the node. For the open network, run `swarmainet init -open` instead; there the node is visible to others with its peer ID and address, but accepts no foreign tasks until you enable that ([network types](docs/networks.md)).

**Connecting more devices:** on a running node, run `swarmainet invite -with-key`, and on the new device `swarmainet join '<link>'`. On a LAN the devices then find each other on their own; for multiple sites see [Network types](docs/networks.md#several-sites).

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

## Security

AI-Swarms.net has not been audited. Share confidential content only with your own devices or members of a group network. In the open network, foreign nodes see whatever you send as `public`. Please do not report vulnerabilities publicly; follow the process described in [SECURITY.md](SECURITY.md).

## Contributing

Bug reports, measurements with other models and experience from other networks are welcome, see [CONTRIBUTING.md](CONTRIBUTING.md). Contributions are welcome under the project's licenses, with a sign-off under the [Developer Certificate of Origin](DCO).

## License

AI-Swarms.net is a community project and free software under the [GNU AGPL-3.0-or-later](LICENSE). Anyone who modifies and distributes it, or offers it as a network service, must disclose the source code.

The documentation and specification are licensed under [CC BY 4.0](LICENSE-DOCS); for the distinction see [LICENSING.md](LICENSING.md).

The benchmark tasks in `bench/` are taken from HumanEval and GSM8K (© OpenAI, MIT).
