# Contributing

**English** · [Deutsch](de/CONTRIBUTING.md)

Thank you for your interest. AI-Swarms.net is in active development; the following are especially helpful:

- **Bug reports** with the output of `swarmainet status`, the log (`-v`) and a description of the network (network type, NAT, IPv6). Please redact peer IDs, addresses and invitation links first.
- **Experience from other networks:** other routers, mobile networks, DS-Lite, corporate networks, Windows and macOS.
- **Measurements** with other models following [`spec/measurement-plan.md`](spec/measurement-plan.md) and [`bench/`](bench/README.md).

Questions and ideas are welcome in [Discussions](https://github.com/rainer-sharp/Ai-Swarms.net/discussions); bugs and concrete feature requests go to [issues](https://github.com/rainer-sharp/Ai-Swarms.net/issues/new/choose). For larger changes, please open an issue or a discussion first so we can agree on the approach. Everyone taking part follows the [Code of Conduct](CODE_OF_CONDUCT.md).

## Build and test

```sh
go build -o swarmainet ./cmd/swarmainet
go vet ./...
go test -race ./...
```

The tests start several nodes in the same process and need neither a network nor models. `internal/node` takes about a minute.

## Releases

For maintainers: complete the version's section in `CHANGELOG.md` and `de/CHANGELOG.md`, then push an annotated tag:

```sh
git tag -a v0.4.0 -m "AI-Swarms.net 0.4.0"
git push origin v0.4.0
```

The [release workflow](.github/workflows/release.yml) then tests, builds the archives for all platforms with [`scripts/build-release.sh`](scripts/build-release.sh) and attaches them with `SHA256SUMS` to the GitHub release; it takes the release text from the changelog. A new release is created as a draft; if the release already exists, only the files are added (and an existing `SHA256SUMS.sig` is removed, because it no longer fits). The script also runs locally (`scripts/build-release.sh v0.4.0` writes to `dist/`).

Then sign and publish on your own computer, with the tag checked out and the Go version from `go.mod`:

```sh
git checkout v0.4.0
scripts/sign-release.sh v0.4.0
```

The script rebuilds the archives, signs `SHA256SUMS` only if it is byte-identical with the one on GitHub, checks the signature with the key from `install.sh` on `main`, uploads `SHA256SUMS.sig` and, after a question, publishes the draft. `install.sh` and `install.ps1` refuse unsigned releases from 0.25.0 on. Once, before the first signed release: `scripts/sign-release.sh init` creates the key (`~/.config/swarmainet-release/release_ed25519`, with a passphrase) and enters the public key in `install.sh` and `install.ps1`; commit and push both. Keep a backup of the private key offline; for a new key, run `init` again with `SWARMAINET_SIGNING_KEY` pointing to it: the old key stays entered until you remove it.

## Conventions

- **Language:** identifiers in code, configuration keys and values, protocol and API names in English (e.g. `node.trusted_peers`, `tasks.pattern: draft_verify_synthesize`). Log messages, user-facing texts and code comments in German. The documentation exists in English and German: the English version sits at the main path, the German one under the same file name in the `de/` subfolder next to it (e.g. `docs/networks.md` and `docs/de/networks.md`). Please change both versions, or mention in the pull request that the other one still needs updating.
- **Protocol:** check changes to `internal/protocol` and to the libp2p protocols against [`spec/`](spec/README.md) and update the specification in the same pull request.
- **Security:** the gateway listens on localhost only; that stays so. Every new check (admission, rights, signatures) gets a test that fails when the check is removed.
- **Dependencies:** sparingly; justify new dependencies in the pull request, see below for licensing.
- **Formatting:** `gofmt`.

## License and sign-off

AI-Swarms.net is a community project under the [GNU AGPL-3.0-or-later](LICENSE); there is no commercial license. Contributions are licensed under the same terms: code under AGPL-3.0-or-later, documentation (`docs/`, `spec/`, guides) under [CC BY 4.0](LICENSE-DOCS). You keep your copyright. Details: [LICENSING.md](LICENSING.md).

Every commit carries a `Signed-off-by` line with your name and email address. With it, you confirm the [Developer Certificate of Origin](DCO): that you wrote the contribution yourself or may contribute it under the project's license. `git commit -s` adds the line automatically:

```
Signed-off-by: Jane Doe <jane@example.org>
```

New source files start with:

```go
// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.
```

New dependencies must be compatible with the AGPL-3.0, e.g. MIT, BSD, ISC, Apache-2.0, MPL-2.0, GPL-3.0 or AGPL-3.0.
