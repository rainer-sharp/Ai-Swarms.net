#!/bin/sh
# SPDX-License-Identifier: AGPL-3.0-or-later
# Installiert oder aktualisiert AI-Swarms.net aus dem neuesten Release, ohne root
# und ohne Go (docs/installation.md). Prüft die Prüfsumme, legt das Programm nach
# ~/.local/bin und startet `swarmainet setup`. Ist schon ein Knoten eingerichtet,
# startet es nur dessen laufende Dienste mit der neuen Fassung neu.
#
#   curl -fsSL https://raw.githubusercontent.com/rainer-sharp/Ai-Swarms.net/main/install.sh | sh
#   … | sh -s -- -config ~/kredit-test/config.yaml     weitere Instanz neben einem Knoten
#
# Umgebung: SWARMAINET_VERSION (z. B. v0.13.0; Standard: neuestes Release),
# SWARMAINET_BIN (Standard: ~/.local/bin). Linux und macOS; Windows: ZIP aus dem
# Release laden und `swarmainet.exe setup` aufrufen.
set -eu

repo=rainer-sharp/Ai-Swarms.net
bin=${SWARMAINET_BIN:-$HOME/.local/bin}

fehler() {
	printf 'Fehler: %s\n' "$*" >&2
	exit 1
}

for t in curl tar uname mktemp; do
	command -v "$t" >/dev/null 2>&1 || fehler "$t fehlt"
done

case $(uname -s) in
Linux) os=linux ;;
Darwin) os=darwin ;;
*) fehler "System $(uname -s) wird von diesem Skript nicht unterstützt" ;;
esac
case $(uname -m) in
x86_64 | amd64) arch=amd64 ;;
aarch64 | arm64) arch=arm64 ;;
*) fehler "Prozessor $(uname -m) wird nicht unterstützt (nur amd64 und arm64)" ;;
esac

version=${SWARMAINET_VERSION:-}
if [ -z "$version" ]; then
	# /releases/latest leitet auf /releases/tag/<version> weiter.
	url=$(curl -fsSLI -o /dev/null -w '%{url_effective}' "https://github.com/$repo/releases/latest") ||
		fehler "neuestes Release nicht gefunden"
	version=${url##*/}
fi
case $version in
v[0-9]*) ;;
*) fehler "unerwartete Version: $version" ;;
esac

name="swarmainet_${version#v}_${os}_${arch}"
base="https://github.com/$repo/releases/download/$version"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT INT TERM

printf 'Lade AI-Swarms.net %s (%s/%s) …\n' "$version" "$os" "$arch"
curl -fsSL -o "$tmp/$name.tar.gz" "$base/$name.tar.gz" || fehler "Download von $name.tar.gz fehlgeschlagen"
curl -fsSL -o "$tmp/SHA256SUMS" "$base/SHA256SUMS" || fehler "Download von SHA256SUMS fehlgeschlagen"

want=$(awk -v f="$name.tar.gz" '$2 == f || $2 == "*" f { print $1 }' "$tmp/SHA256SUMS")
[ -n "$want" ] || fehler "$name.tar.gz fehlt in SHA256SUMS"
if command -v sha256sum >/dev/null 2>&1; then
	have=$(sha256sum "$tmp/$name.tar.gz" | awk '{ print $1 }')
else
	have=$(shasum -a 256 "$tmp/$name.tar.gz" | awk '{ print $1 }')
fi
[ "$have" = "$want" ] || fehler "Prüfsumme stimmt nicht (erwartet $want, erhalten $have)"
echo "Prüfsumme in Ordnung."

tar -xzf "$tmp/$name.tar.gz" -C "$tmp"
mkdir -p "$bin"
# Erst daneben ablegen, dann umbenennen: Ein laufender Knoten behält seine
# Fassung bis zum Neustart.
cp "$tmp/$name/swarmainet" "$bin/.swarmainet.neu"
chmod 755 "$bin/.swarmainet.neu"
mv -f "$bin/.swarmainet.neu" "$bin/swarmainet"
printf 'Installiert: %s (%s)\n' "$bin/swarmainet" "$("$bin/swarmainet" version)"

# Laufende Dienste, die dieses Programm starten, mit der neuen Fassung neu starten.
restarted=0
units="$HOME/.config/systemd/user"
hbin=$(printf '%s' "$bin" | sed "s#^$HOME#%h#")
if [ "$os" = linux ] && [ -d "$units" ] && command -v systemctl >/dev/null 2>&1; then
	for f in "$units"/swarmainet*.service; do
		[ -f "$f" ] || continue
		# Dienste aus setup nennen den Pfad ausgeschrieben, die Vorlage in
		# deploy/linux schreibt %h für das Heimatverzeichnis.
		grep -qF "ExecStart=$bin/swarmainet " "$f" || grep -qF "ExecStart=$hbin/swarmainet " "$f" || continue
		u=$(basename "$f" .service)
		if systemctl --user is-active --quiet "$u"; then
			systemctl --user restart "$u" && echo "Dienst $u neu gestartet." && restarted=1
		fi
	done
fi

if [ $# -eq 0 ] && [ -f "$HOME/.swarmainet/config.yaml" ]; then
	echo "Ein Knoten ist schon eingerichtet (~/.swarmainet/config.yaml)."
	[ $restarted = 1 ] || echo "Laufende Dienste: keine; starten mit: $bin/swarmainet setup"
	echo "Weitere Instanz: $bin/swarmainet setup -config ~/<verzeichnis>/config.yaml"
	exit 0
fi

# Die Fragen von setup kommen vom Terminal, auch wenn dieses Skript über eine
# Pipe läuft.
if [ -r /dev/tty ] && (: </dev/tty) 2>/dev/null; then
	rm -rf "$tmp"
	exec "$bin/swarmainet" setup "$@" </dev/tty
fi
echo "Kein Terminal für die Einrichtung; jetzt aufrufen: $bin/swarmainet setup $*"
