# Installation and first start

**English** · [Deutsch](de/installation.md)

## Requirements

- **An inference server with an OpenAI-compatible API** on every device that contributes models: Ollama, llama.cpp, vLLM, LM Studio or MLX. Devices without their own models can still submit tasks or carry the network.
- **Go 1.27** only for building from source (version see `go.mod`); from version 0.4.0, [prebuilt binaries](#prebuilt-binaries) are available.
- Linux is the main platform. macOS should work but has not been tested. On Windows, setup, a node in the open network and a public task to a foreign provider were tested on a VM, but not yet own models.

## Quick start

On Linux and macOS, one command installs the latest release and sets up the node, without root and without Go:

```sh
curl -fsSL https://raw.githubusercontent.com/rainer-sharp/Ai-Swarms.net/main/install.sh | sh
```

[`install.sh`](../install.sh) downloads the archive for the system, checks the signature of `SHA256SUMS` (from version 0.25.0, with `ssh-keygen`, see [signed releases](#signed-releases)) and the archive against `SHA256SUMS`, puts the program into `~/.local/bin` and starts `swarmainet setup`. `setup` asks a few questions:

1. **Network:** the open network, an own private network, or an invitation link (private network, group network or open network with an entry point).
2. **Models:** it looks for Ollama, llama.cpp, LM Studio and vLLM on their usual ports, lists their models and asks which to use; further servers in the LAN can be added by URL. With Ollama it also takes over context length and whether a model handles tools and images. Without models, the node only submits tasks and carries the network.
3. **Offering:** whether the node computes for others – in the open network for strangers too (`accept_public_tasks`) – and whether only on weekday nights and weekends or always. The RAM reserve, which a foreign task must leave free before it loads a model on this computer, becomes a quarter of the RAM (2 to 16 GiB); vLLM and servers on other computers are exempt.
4. **Own requests in the open network:** where your requests may go (`tasks.privacy_class`): without an own model `public` by default – strangers answer and see the content –, with an own model `reduced` – strangers only see a shortened, pseudonymised task. Saying no keeps `trusted`; then only your own and trusted nodes answer.
5. **Remote access:** whether devices, containers and agents in the local network may use the node with a key of their own ([usage](usage.md#remote-access-from-the-local-network)); off by default.
6. **Start:** on Linux as a systemd user service, on Windows as a scheduled task ([below](#windows)), both starting with the computer; otherwise it shows the start command.

Afterwards it waits for the first connection and shows peer ID, network and the OpenAI endpoint. Taken ports (another node on the same computer) are avoided automatically: `swarmainet setup -config ~/test/config.yaml` sets up a further instance next to an existing node, with its own ports, keys and service `swarmainet-test` (via the installer: `… | sh -s -- -config ~/test/config.yaml`). An existing configuration stays unchanged; `setup` then only sets up program and service.

**Updating:** run the same command again. If a node is already set up, the script only replaces the program and restarts the running services that use it.

`setup` also works with a downloaded or self-built program (`./swarmainet setup`); it then offers to copy the program to `~/.local/bin`, so the service starts a fixed version. All settings remain available afterwards in the configuration file ([below](#the-most-important-settings)).

### Windows

In PowerShell (Windows PowerShell 5.1 or PowerShell 7):

```powershell
irm https://raw.githubusercontent.com/rainer-sharp/Ai-Swarms.net/main/install.ps1 | iex
```

[`install.ps1`](../install.ps1) downloads the Windows archive, checks the signature of `SHA256SUMS` (from version 0.25.0, with `ssh-keygen` from the OpenSSH client of Windows, see [signed releases](#signed-releases)) and the archive against `SHA256SUMS`, puts the program into `%LOCALAPPDATA%\Programs\AI-Swarms.net`, adds that folder to the user's `PATH` and starts `swarmainet setup`. The installation itself needs no administrator rights.

- **Start with the computer:** instead of a systemd service, `setup` creates a scheduled task in the folder `\AI-Swarms.net\` of the Task Scheduler. It starts the node at boot, as your user without a stored password and without a window, and restarts it if it fails. A firewall rule allows incoming connections in private and domain networks, not in public ones. Task and rule need one confirmation of User Account Control; without it, `setup` shows the start command instead.
- **Log:** the task writes to `swarmainet.log` next to the configuration (`run -log FILE`; from 10 MiB, a start moves the old file to `.1`). Follow it with `Get-Content -Encoding UTF8 -Wait -Tail 20 "$HOME\.swarmainet\swarmainet.log"`.
- **Further instance:** `& ([scriptblock]::Create((irm https://raw.githubusercontent.com/rainer-sharp/Ai-Swarms.net/main/install.ps1))) -Config "$HOME\test\config.yaml"`, or `swarmainet setup -config "$HOME\test\config.yaml"`.
- **Updating:** run the installer again. It renames the running program to `swarmainet.exe.old` (Windows does not allow replacing it), installs the new one and restarts running tasks after a confirmation of User Account Control.
- **Removing:** in a PowerShell as administrator `Unregister-ScheduledTask -TaskPath '\AI-Swarms.net\' -TaskName swarmainet` and `Remove-NetFirewallRule -DisplayName 'AI-Swarms.net (swarmainet)'`; then delete the program folder and `.swarmainet` in your user folder.

Tested on a Windows VM with Windows PowerShell 5.1: setup with the scheduled task, a user folder with a space in its name, start at boot without logging in, the connection to the open network, updating a running node with `install.ps1` and the `PATH`.

## Prebuilt binaries

From version 0.4.0, every [release](https://github.com/rainer-sharp/Ai-Swarms.net/releases) contains archives for Linux, macOS and Windows, each for `amd64` and `arm64` (`arm64`, for example, for a Raspberry Pi 4 or 5 with a 64-bit system or a Mac with Apple silicon). Each archive contains the program, the licences, `README.md`, `CHANGELOG.md` and `config.example.yaml`. On Linux:

```sh
v=0.4.0
curl -LO https://github.com/rainer-sharp/Ai-Swarms.net/releases/download/v$v/swarmainet_${v}_linux_amd64.tar.gz
curl -LO https://github.com/rainer-sharp/Ai-Swarms.net/releases/download/v$v/SHA256SUMS
sha256sum -c SHA256SUMS --ignore-missing
tar -xzf swarmainet_${v}_linux_amd64.tar.gz
install -m 755 swarmainet_${v}_linux_amd64/swarmainet ~/.local/bin/
swarmainet version
```

- **macOS:** the archives are named `…_darwin_arm64.tar.gz` (Apple silicon) or `…_darwin_amd64.tar.gz` (Intel); check with `shasum -a 256 -c SHA256SUMS --ignore-missing`. The program is not signed; macOS blocks it until the quarantine flag is removed: `xattr -d com.apple.quarantine swarmainet`.
- **Windows:** a ZIP archive with `swarmainet.exe`; check with `Get-FileHash swarmainet_….zip` in PowerShell and compare with `SHA256SUMS`. SmartScreen may warn about an unknown publisher.
- **Signature:** from version 0.25.0, see [signed releases](#signed-releases).
- **Reproducible:** the archives are built by [`scripts/build-release.sh`](../scripts/build-release.sh) on GitHub. Checking out the tag and running the script with the Go version from `go.mod` should produce byte-identical archives.

`swarmainet version` shows the version; a running node also reports it in `swarmainet status` and at start-up. A build of your own reports the Git commit instead (`dev-1a2b3c4d`).

### Signed releases

From version 0.25.0, every release contains `SHA256SUMS.sig`, an SSH signature of `SHA256SUMS` (Ed25519, namespace `swarmainet-release`). The maintainer creates it on their own computer after rebuilding the archives and comparing them byte for byte with those on GitHub ([`scripts/sign-release.sh`](../scripts/sign-release.sh)); the private key is never on GitHub. Until it is signed, a new release stays a draft, so `/releases/latest` always points to a signed one.

`install.sh` and `install.ps1` contain the public key and refuse to install a release from 0.25.0 on whose signature is missing or invalid; older releases are installed with a note after the checksum check. They need `ssh-keygen` (OpenSSH 8.1 or later): on Linux in the package `openssh-client`, on macOS and Windows 10/11 it is already there (on Windows under *Settings > System > Optional features > OpenSSH Client*, if it has been removed).

Checking by hand, next to the downloaded `SHA256SUMS`:

```sh
curl -LO https://github.com/rainer-sharp/Ai-Swarms.net/releases/download/v$v/SHA256SUMS.sig
curl -fsSL https://raw.githubusercontent.com/rainer-sharp/Ai-Swarms.net/main/install.sh |
  awk '/^ssh-ed25519 / { print "swarmainet-release namespaces=\"swarmainet-release\" " $0 }' > allowed_signers
ssh-keygen -Y verify -f allowed_signers -I swarmainet-release -n swarmainet-release -s SHA256SUMS.sig < SHA256SUMS
```

The answer names the fingerprint of the key: `SHA256:uI9WLnPpo7KPVcOdlfMEEfnLZDWHGn6x0SFP5GZH+D4`. The key in `allowed_signers` alone shows it with `grep -o 'ssh-ed25519 [^ ]*' allowed_signers | ssh-keygen -l -f -`.

**Tested on 22 Dec 2026** with 0.25.0: `install.sh` on three Linux computers (amd64 and arm64), each with “Signatur in Ordnung.” (signature OK) and the running services restarted; a signature with a foreign key and changed checksums were refused. `install.ps1` on Windows is not yet tested with a signed release.

**What the signature protects against:** release files replaced on GitHub, and a manipulated release workflow, because it cannot sign. It does not protect against a manipulated `install.sh` on `main`, which could carry another key. Whoever wants to notice that keeps `allowed_signers` from the first installation and uses it for later checks: a changed key then shows.

## Building from source

```sh
git clone https://github.com/rainer-sharp/Ai-Swarms.net.git
cd Ai-Swarms.net
go build -o swarmainet ./cmd/swarmainet
go test ./...          # optional
```

Or without cloning, directly into `~/go/bin`:

```sh
go install github.com/rainer-sharp/Ai-Swarms.net/cmd/swarmainet@latest
```

On Ubuntu without Go installed, [`deploy/linux/gruppe-beitreten.sh`](../deploy/linux/README.md#setting-up-a-node-for-a-group-network) also installs Go, but only for joining a group network.

## Setting up the first node by hand

Instead of `swarmainet setup`, step by step:

```sh
./swarmainet init               # creates ~/.swarmainet/config.yaml, keys and a private network of your own
$EDITOR ~/.swarmainet/config.yaml
./swarmainet run
```

The OpenAI-compatible API is then available at `http://127.0.0.1:7711/v1`, and a status page appears at `http://127.0.0.1:7711`. How to use it is described in [Usage](usage.md).

> **Note:** `init` sets up a **private network of your own** (ID `p-…`, key in `~/.swarmainet/p-….key`). Further own devices join via an [invitation](networks.md#invitations). If you want to join another network instead, run `swarmainet join '<link>'` before the node runs for the first time; the new private network then gives way. For the **open network**, use `swarmainet init -open`: other participants then see the node's peer ID and public address; it only accepts foreign tasks once you explicitly enable that.

## The most important settings

A complete, commented example is [`config.example.yaml`](../config.example.yaml); all network keys are listed in [Configuration](configuration.md).

1. **Add models:** under `backends[].models`, add the models with family (`family`), skills (`skills`) and strength (`strength`, 1–10; `strengths` for skills in which the model is better or worse). For a verifier, the swarm needs at least two **different model families**, e.g. `qwen` and `llama`.
2. **Offer models:** set `node.provide: true` and `offer: true` on the models if the device should compute for others.
3. **Establish trust:** how devices trust each other depends on the network type, see [Network types](networks.md).
4. **Find devices:** on the LAN, devices find each other via mDNS. Otherwise add an address from `swarmainet status` under `node.static_peers`. The node remembers successfully connected peers in `~/.swarmainet/peers-<network_id>.json` and dials them first after a restart.
5. **Mind the time windows:** in the default configuration, a node only accepts foreign tasks on weekdays from 22:00 to 07:00 and at weekends. To try things out, set `resources.schedule.windows: []`.
6. **Tools:** mark models that can handle tool calls with `tools: true`. They then serve coding agents, see [Usage](usage.md#coding-agents-and-tools).

The resource manager under `resources` limits how much a node computes for others: parallel tasks, GPU utilisation and minutes, temperature, RAM reserve and optionally surplus from a solar (PV) system via Home Assistant. Your own requests always take priority.

## Continuous operation

- **Linux:** `swarmainet setup` sets up the systemd user service; by hand, see [`deploy/linux/`](../deploy/linux/README.md).
- **Docker:** for helper nodes without models, see [Network types – helper nodes with Docker](networks.md#helper-nodes-with-docker). For a gateway that splits long recordings or reads PDFs, the image variant with `ffmpeg` and `poppler-utils`: `docker build --target tools -t swarmainet:tools .` ([transcription](usage.md#transcription), [OCR](usage.md#text-recognition-ocr)); the former name `--target audio` builds the same.
- **Raspberry Pi** as a helper behind a port forwarding: [`deploy/raspberry-pi/`](../deploy/raspberry-pi/README.md).
- **VPS** with start node and helper: [`deploy/vps/`](../deploy/vps/README.md).

## Updating

With the installer: run it again ([quick start](#quick-start)). Otherwise: replace or rebuild the program and restart the node. Configuration and keys under `~/.swarmainet/` are kept. The protocol is still at version 0.1; there may be incompatible changes between development states, so all nodes of a network should run the same version.
