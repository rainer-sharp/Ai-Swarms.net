#!/usr/bin/env bash
# SPDX-License-Identifier: AGPL-3.0-or-later
# Signiert die SHA256SUMS eines Releases mit dem Release-Schlüssel des
# Maintainers und veröffentlicht den Entwurf, den der Release-Workflow
# angelegt hat (CONTRIBUTING.md, Releases). Der private Schlüssel bleibt auf
# diesem Rechner; install.sh und install.ps1 prüfen die Signatur mit dem
# öffentlichen Teil, der in ihnen steht.
#
#   scripts/sign-release.sh init        Schlüssel erzeugen und in install.sh/install.ps1 eintragen
#   scripts/sign-release.sh v0.25.0     nachbauen, mit GitHub vergleichen, signieren, hochladen, veröffentlichen
#
# Für die Signatur muss der Tag ausgecheckt sein (git checkout v0.25.0). Das
# Skript baut die Archive mit scripts/build-release.sh nach und signiert nur,
# wenn SHA256SUMS Byte für Byte mit der auf GitHub übereinstimmt; so bestätigt
# die Signatur den eigenen Nachbau, nicht nur, was GitHub gebaut hat.
# --ohne-nachbau signiert die SHA256SUMS von GitHub ohne diesen Vergleich.
#
# Umgebung: SWARMAINET_SIGNING_KEY (Standard: ~/.config/swarmainet-release/release_ed25519)
set -euo pipefail

ns=swarmainet-release # Namensraum der Signatur, muss zu install.sh und install.ps1 passen
key=${SWARMAINET_SIGNING_KEY:-$HOME/.config/swarmainet-release/release_ed25519}

fehler() {
	printf 'Fehler: %s\n' "$*" >&2
	exit 1
}

cd "$(git rev-parse --show-toplevel)"
for t in ssh-keygen gh awk cmp; do
	command -v "$t" >/dev/null 2>&1 || fehler "$t fehlt"
done

# keys FILE: öffentliche Release-Schlüssel zwischen den Markern in FILE.
keys() {
	awk '/release-keys-begin/ { on = 1; next } /release-keys-end/ { on = 0 } on && /^ssh-ed25519 / { print }' "$1"
}

# setkeys FILE: trägt den Schlüssel aus $key.pub zusätzlich zu den
# vorhandenen zwischen den Markern ein (mehrere erlauben einen Wechsel).
setkeys() {
	if keys "$1" | grep -qF "$(core "$key.pub")"; then
		return
	fi
	awk -v pub="$(cat "$key.pub")" '
		/release-keys-end/ { print pub }
		{ print }
	' "$1" > "$1.neu"
	# Inhalt zurückschreiben statt umbenennen: Rechte (install.sh ausführbar) bleiben.
	cat "$1.neu" > "$1"
	rm -f "$1.neu"
}

# core FILE: Schlüsseltyp und Schlüssel ohne Kommentar.
core() { awk '{ print $1 " " $2; exit }' "$1"; }

# allowed KEYS OUT: allowed_signers-Datei für ssh-keygen -Y verify.
allowed() {
	printf '%s\n' "$1" | awk -v ns="$ns" '/^ssh-ed25519 / { print ns " namespaces=\"" ns "\" " $0 }' > "$2"
	[ -s "$2" ] || fehler "kein Release-Schlüssel eingetragen (scripts/sign-release.sh init)"
}

if [ "${1:-}" = init ]; then
	if [ ! -f "$key" ]; then
		mkdir -p "$(dirname "$key")"
		chmod 700 "$(dirname "$key")"
		echo "Erzeuge den Release-Schlüssel $key (Passphrase empfohlen) …"
		ssh-keygen -q -t ed25519 -C "AI-Swarms.net release" -f "$key"
	fi
	setkeys install.sh
	setkeys install.ps1
	echo "Öffentlicher Schlüssel eingetragen in install.sh und install.ps1:"
	cat "$key.pub"
	echo "Fingerabdruck: $(ssh-keygen -l -f "$key.pub")"
	echo "Jetzt install.sh und install.ps1 committen und pushen, bevor das erste signierte Release erscheint."
	echo "Den privaten Schlüssel sichern (offline); ohne ihn lassen sich keine Releases mehr signieren."
	exit 0
fi

version=${1:?Aufruf: scripts/sign-release.sh init | vX.Y.Z [--ohne-nachbau]}
rebuild=1
[ "${2:-}" = --ohne-nachbau ] && rebuild=0
[[ $version =~ ^v[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]] || fehler "ungültige Version: $version"
[ -f "$key" ] || fehler "Release-Schlüssel $key fehlt (scripts/sign-release.sh init)"

# install.sh auf main ist, was Nutzer ausführen: Der Schlüssel muss dort stehen.
git fetch -q origin main
pub=$(core "$key.pub")
for f in install.sh install.ps1; do
	git show "origin/main:$f" > /dev/null 2>&1 || fehler "$f auf origin/main nicht lesbar"
	git show "origin/main:$f" | grep -qF "$pub" ||
		fehler "der öffentliche Schlüssel steht nicht in $f auf origin/main; erst scripts/sign-release.sh init, committen, pushen"
done

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT INT TERM

echo "Lade SHA256SUMS von $version …"
gh release download "$version" --pattern SHA256SUMS --dir "$tmp" || fehler "SHA256SUMS von $version nicht gefunden"

if [ "$rebuild" = 1 ]; then
	[ "$(git describe --tags --exact-match 2>/dev/null)" = "$version" ] ||
		fehler "erst den Tag auschecken (git checkout $version), oder --ohne-nachbau"
	[ -z "$(git status --porcelain)" ] || fehler "Arbeitsbaum nicht sauber; der Nachbau muss dem Tag entsprechen"
	want=$(awk '/^go / { print "go" $2 }' go.mod)
	have=$(go env GOVERSION)
	[ "$have" = "$want" ] || fehler "Go-Version $have, der Release-Workflow baut mit $want; der Nachbau wäre nicht gleich"
	echo "Baue $version nach …"
	scripts/build-release.sh "$version" > /dev/null
	cmp -s dist/SHA256SUMS "$tmp/SHA256SUMS" || {
		diff dist/SHA256SUMS "$tmp/SHA256SUMS" >&2 || true
		fehler "der Nachbau stimmt nicht mit den Archiven auf GitHub überein; nicht signiert"
	}
	echo "Nachbau stimmt mit GitHub überein."
fi

ssh-keygen -q -Y sign -f "$key" -n "$ns" "$tmp/SHA256SUMS"
# Gegenprobe wie install.sh: mit den Schlüsseln aus install.sh auf main.
allowed "$(git show origin/main:install.sh | keys /dev/stdin)" "$tmp/allowed_signers"
ssh-keygen -Y verify -f "$tmp/allowed_signers" -I "$ns" -n "$ns" -s "$tmp/SHA256SUMS.sig" < "$tmp/SHA256SUMS" > /dev/null ||
	fehler "Gegenprobe der Signatur gescheitert"

gh release upload "$version" "$tmp/SHA256SUMS.sig" --clobber
echo "SHA256SUMS.sig hochgeladen."
if [ "$(gh release view "$version" --json isDraft --jq .isDraft)" = true ]; then
	printf 'Release %s jetzt veröffentlichen? [j/N] ' "$version"
	read -r ok
	if [ "$ok" = j ] || [ "$ok" = J ]; then
		gh release edit "$version" --draft=false > /dev/null
		echo "Veröffentlicht."
	else
		echo "Bleibt Entwurf; veröffentlichen mit: gh release edit $version --draft=false"
	fi
fi
