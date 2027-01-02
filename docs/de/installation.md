# Installation und erster Start

[English](../installation.md) · **Deutsch**

## Voraussetzungen

- **Ein Inferenz-Server mit OpenAI-kompatibler API** auf jedem Gerät, das Modelle beisteuert: Ollama, llama.cpp, vLLM, LM Studio oder MLX. Geräte ohne eigene Modelle können trotzdem Aufträge stellen oder das Netz tragen.
- **Go 1.27** nur zum Bauen aus den Quellen (Version siehe `go.mod`); ab Version 0.4.0 gibt es [fertige Programmdateien](#fertige-programmdateien).
- Linux ist das Hauptsystem. macOS sollte laufen, ist aber nicht geprüft. Unter Windows wurden Einrichtung, ein Knoten im offenen Netz und ein public-Auftrag an einen fremden Anbieter auf einer VM getestet, eigene Modelle noch nicht.

## Schnellstart

Unter Linux und macOS installiert ein Befehl das neueste Release und richtet den Knoten ein, ohne root und ohne Go:

```sh
curl -fsSL https://raw.githubusercontent.com/rainer-sharp/Ai-Swarms.net/main/install.sh | sh
```

[`install.sh`](../../install.sh) lädt das Archiv für das System, prüft die Signatur von `SHA256SUMS` (ab Version 0.25.0, mit `ssh-keygen`, siehe [signierte Releases](#signierte-releases)) und das Archiv gegen `SHA256SUMS`, legt das Programm nach `~/.local/bin` und startet `swarmainet setup`. `setup` stellt einige Fragen:

1. **Netz:** das offene Netz, ein eigenes privates Netz oder ein Einladungslink (privates Netz, Gruppennetz oder offenes Netz mit Einstieg).
2. **Modelle:** Es sucht Ollama, llama.cpp, LM Studio und vLLM auf ihren üblichen Ports, zeigt deren Modelle und fragt, welche der Knoten nutzt; weitere Server im LAN lassen sich per URL ergänzen. Bei Ollama übernimmt es auch Kontextlänge und ob ein Modell Werkzeuge und Bilder beherrscht. Ohne Modelle stellt der Knoten nur Aufträge und trägt das Netz mit.
3. **Anbieten:** ob der Knoten für andere rechnet – im offenen Netz auch für Fremde (`accept_public_tasks`) – und ob nur werktags nachts und am Wochenende oder immer. Die RAM-Reserve, die ein fremder Auftrag frei lassen muss, bevor er auf diesem Rechner ein Modell lädt, wird ein Viertel des Arbeitsspeichers (2 bis 16 GiB); vLLM und Server auf anderen Rechnern sind ausgenommen.
4. **Eigene Anfragen im offenen Netz:** wohin Ihre Anfragen gehen dürfen (`tasks.privacy_class`): ohne eigenes Modell voreingestellt `public` – Fremde antworten und sehen den Inhalt –, mit eigenem Modell `reduced` – Fremde sehen nur eine gekürzte, pseudonymisierte Aufgabe. Wer nein sagt, behält `trusted`; dann antworten nur eigene und vertraute Knoten.
5. **Fernzugriff:** ob Geräte, Container und Agenten im lokalen Netz den Knoten mit einem eigenen Schlüssel nutzen dürfen ([Nutzung](usage.md#fernzugriff-aus-dem-lokalen-netz)); standardmäßig aus.
6. **Start:** unter Linux als systemd-Benutzerdienst, unter Windows als geplante Aufgabe ([unten](#windows)), beide starten mit dem Rechner; sonst nennt es den Startbefehl.

Danach wartet es auf die erste Verbindung und zeigt Peer-ID, Netz und den OpenAI-Endpunkt. Belegte Ports (ein anderer Knoten auf demselben Rechner) meidet es von selbst: `swarmainet setup -config ~/test/config.yaml` richtet eine weitere Instanz neben einem vorhandenen Knoten ein, mit eigenen Ports, Schlüsseln und dem Dienst `swarmainet-test` (über das Installationsskript: `… | sh -s -- -config ~/test/config.yaml`). Eine vorhandene Konfiguration bleibt unverändert; `setup` richtet dann nur Programm und Dienst ein.

**Aktualisieren:** denselben Befehl erneut ausführen. Ist schon ein Knoten eingerichtet, ersetzt das Skript nur das Programm und startet die laufenden Dienste, die es nutzen, neu.

`setup` geht auch mit einem heruntergeladenen oder selbst gebauten Programm (`./swarmainet setup`); es bietet dann an, das Programm nach `~/.local/bin` zu kopieren, damit der Dienst eine feste Fassung startet. Alle Einstellungen bleiben danach in der Konfigurationsdatei zugänglich ([unten](#die-wichtigsten-einstellungen)).

### Windows

In der PowerShell (Windows PowerShell 5.1 oder PowerShell 7):

```powershell
irm https://raw.githubusercontent.com/rainer-sharp/Ai-Swarms.net/main/install.ps1 | iex
```

[`install.ps1`](../../install.ps1) lädt das Windows-Archiv, prüft die Signatur von `SHA256SUMS` (ab Version 0.25.0, mit `ssh-keygen` aus dem OpenSSH-Client von Windows, siehe [signierte Releases](#signierte-releases)) und das Archiv gegen `SHA256SUMS`, legt das Programm nach `%LOCALAPPDATA%\Programs\AI-Swarms.net`, trägt diesen Ordner in den `PATH` des Benutzers ein und startet `swarmainet setup`. Die Installation selbst braucht keine Administratorrechte.

- **Start mit dem Rechner:** Statt eines systemd-Dienstes legt `setup` eine geplante Aufgabe im Ordner `\AI-Swarms.net\` der Aufgabenplanung an. Sie startet den Knoten beim Hochfahren, als Ihr Benutzer ohne gespeichertes Kennwort und ohne Fenster, und startet ihn neu, wenn er ausfällt. Eine Firewall-Regel erlaubt eingehende Verbindungen in privaten und Domänennetzen, nicht in öffentlichen. Aufgabe und Regel brauchen eine Bestätigung der Benutzerkontensteuerung; ohne sie nennt `setup` stattdessen den Startbefehl.
- **Protokoll:** Die Aufgabe schreibt nach `swarmainet.log` neben der Konfiguration (`run -log DATEI`; ab 10 MiB verschiebt ein Start die alte Datei nach `.1`). Mitlesen mit `Get-Content -Encoding UTF8 -Wait -Tail 20 "$HOME\.swarmainet\swarmainet.log"`.
- **Weitere Instanz:** `& ([scriptblock]::Create((irm https://raw.githubusercontent.com/rainer-sharp/Ai-Swarms.net/main/install.ps1))) -Config "$HOME\test\config.yaml"` oder `swarmainet setup -config "$HOME\test\config.yaml"`.
- **Aktualisieren:** das Installationsskript erneut ausführen. Es benennt das laufende Programm in `swarmainet.exe.old` um (Windows erlaubt kein Ersetzen), installiert das neue und startet laufende Aufgaben nach einer Bestätigung der Benutzerkontensteuerung neu.
- **Entfernen:** in einer PowerShell als Administrator `Unregister-ScheduledTask -TaskPath '\AI-Swarms.net\' -TaskName swarmainet` und `Remove-NetFirewallRule -DisplayName 'AI-Swarms.net (swarmainet)'`; danach den Programmordner und `.swarmainet` im Benutzerordner löschen.

Getestet auf einer Windows-VM mit Windows PowerShell 5.1: Einrichtung mit der geplanten Aufgabe, ein Benutzerordner mit Leerzeichen im Namen, Start beim Hochfahren ohne Anmeldung, die Verbindung ins offene Netz, Aktualisieren eines laufenden Knotens mit `install.ps1` und der `PATH`.

## Fertige Programmdateien

Ab Version 0.4.0 enthält jedes [Release](https://github.com/rainer-sharp/Ai-Swarms.net/releases) Archive für Linux, macOS und Windows, je für `amd64` und `arm64` (`arm64` etwa für einen Raspberry Pi 4 oder 5 mit 64-Bit-System oder einen Mac mit Apple-Chip). Jedes Archiv enthält das Programm, die Lizenzen, `README.md`, `CHANGELOG.md` und `config.example.yaml`. Unter Linux:

```sh
v=0.4.0
curl -LO https://github.com/rainer-sharp/Ai-Swarms.net/releases/download/v$v/swarmainet_${v}_linux_amd64.tar.gz
curl -LO https://github.com/rainer-sharp/Ai-Swarms.net/releases/download/v$v/SHA256SUMS
sha256sum -c SHA256SUMS --ignore-missing
tar -xzf swarmainet_${v}_linux_amd64.tar.gz
install -m 755 swarmainet_${v}_linux_amd64/swarmainet ~/.local/bin/
swarmainet version
```

- **macOS:** Die Archive heißen `…_darwin_arm64.tar.gz` (Apple-Chip) oder `…_darwin_amd64.tar.gz` (Intel); prüfen mit `shasum -a 256 -c SHA256SUMS --ignore-missing`. Das Programm ist nicht signiert; macOS blockiert es, bis die Quarantäne-Markierung entfernt ist: `xattr -d com.apple.quarantine swarmainet`.
- **Windows:** ein ZIP-Archiv mit `swarmainet.exe`; prüfen mit `Get-FileHash swarmainet_….zip` in der PowerShell und Vergleich mit `SHA256SUMS`. SmartScreen warnt unter Umständen vor einem unbekannten Herausgeber.
- **Signatur:** ab Version 0.25.0, siehe [signierte Releases](#signierte-releases).
- **Reproduzierbar:** Die Archive baut [`scripts/build-release.sh`](../../scripts/build-release.sh) auf GitHub. Wer den Tag auscheckt und das Skript mit der Go-Version aus `go.mod` ausführt, sollte byte-gleiche Archive erhalten.

`swarmainet version` zeigt die Version; ein laufender Knoten nennt sie auch in `swarmainet status` und beim Start. Ein eigener Build nennt stattdessen den Git-Commit (`dev-1a2b3c4d`).

### Signierte Releases

Ab Version 0.25.0 enthält jedes Release `SHA256SUMS.sig`, eine SSH-Signatur von `SHA256SUMS` (Ed25519, Namensraum `swarmainet-release`). Der Maintainer erstellt sie auf seinem eigenen Rechner, nachdem er die Archive nachgebaut und Byte für Byte mit denen auf GitHub verglichen hat ([`scripts/sign-release.sh`](../../scripts/sign-release.sh)); der private Schlüssel liegt nie bei GitHub. Bis zur Signatur bleibt ein neues Release ein Entwurf, sodass `/releases/latest` immer auf ein signiertes zeigt.

`install.sh` und `install.ps1` enthalten den öffentlichen Schlüssel und installieren ein Release ab 0.25.0 nicht, wenn seine Signatur fehlt oder ungültig ist; ältere Releases installieren sie nach der Prüfung der Prüfsumme mit einem Hinweis. Sie brauchen `ssh-keygen` (OpenSSH 8.1 oder neuer): unter Linux im Paket `openssh-client`, unter macOS und Windows 10/11 ist es schon da (unter Windows unter *Einstellungen > System > Optionale Features > OpenSSH-Client*, falls es entfernt wurde).

Von Hand prüfen, neben der heruntergeladenen `SHA256SUMS`:

```sh
curl -LO https://github.com/rainer-sharp/Ai-Swarms.net/releases/download/v$v/SHA256SUMS.sig
curl -fsSL https://raw.githubusercontent.com/rainer-sharp/Ai-Swarms.net/main/install.sh |
  awk '/^ssh-ed25519 / { print "swarmainet-release namespaces=\"swarmainet-release\" " $0 }' > allowed_signers
ssh-keygen -Y verify -f allowed_signers -I swarmainet-release -n swarmainet-release -s SHA256SUMS.sig < SHA256SUMS
```

Die Antwort nennt den Fingerabdruck des Schlüssels: `SHA256:uI9WLnPpo7KPVcOdlfMEEfnLZDWHGn6x0SFP5GZH+D4`. Den Schlüssel in `allowed_signers` allein zeigt `grep -o 'ssh-ed25519 [^ ]*' allowed_signers | ssh-keygen -l -f -`.

**Getestet am 22.12.2026** mit 0.25.0: `install.sh` auf drei Linux-Rechnern (amd64 und arm64), jeweils mit „Signatur in Ordnung.“ und neu gestarteten Diensten; eine Signatur mit fremdem Schlüssel und veränderte Prüfsummen wurden abgelehnt. `install.ps1` unter Windows ist mit einem signierten Release noch nicht getestet.

**Wogegen die Signatur schützt:** gegen auf GitHub ausgetauschte Release-Dateien und gegen einen manipulierten Release-Workflow, denn der kann nicht signieren. Nicht gegen ein manipuliertes `install.sh` auf `main`, das einen anderen Schlüssel enthalten könnte. Wer das bemerken will, behält `allowed_signers` von der ersten Installation und prüft spätere Releases damit: Ein geänderter Schlüssel fällt dann auf.

## Aus den Quellen bauen

```sh
git clone https://github.com/rainer-sharp/Ai-Swarms.net.git
cd Ai-Swarms.net
go build -o swarmainet ./cmd/swarmainet
go test ./...          # optional
```

Oder ohne Klonen, direkt nach `~/go/bin`:

```sh
go install github.com/rainer-sharp/Ai-Swarms.net/cmd/swarmainet@latest
```

Unter Ubuntu ohne installiertes Go erledigt [`deploy/linux/gruppe-beitreten.sh`](../../deploy/linux/de/README.md#knoten-für-ein-gruppennetz-einrichten) die Installation von Go mit, allerdings nur für den Beitritt zu einem Gruppennetz.

## Ersten Knoten von Hand einrichten

Statt mit `swarmainet setup` Schritt für Schritt:

```sh
./swarmainet init               # legt ~/.swarmainet/config.yaml, Schlüssel und ein eigenes privates Netz an
$EDITOR ~/.swarmainet/config.yaml
./swarmainet run
```

Danach steht die OpenAI-kompatible API unter `http://127.0.0.1:7711/v1` bereit, und unter `http://127.0.0.1:7711` erscheint eine Status-Seite. Wie man sie nutzt, steht in [Nutzung](usage.md).

> **Hinweis:** `init` richtet ein **eigenes privates Netz** ein (Kennung `p-…`, Schlüssel in `~/.swarmainet/p-….key`). Weitere eigene Geräte kommen per [Einladung](networks.md#einladungen) dazu. Wer stattdessen einem anderen Netz beitreten will, ruft `swarmainet join '<link>'` auf, bevor der Knoten zum ersten Mal läuft; das neue private Netz weicht dann. Für das **offene Netz** `swarmainet init -open`: Andere Teilnehmer sehen dann Peer-ID und öffentliche Adresse des Knotens; fremde Aufträge nimmt er erst an, wenn Sie das ausdrücklich einschalten.

## Die wichtigsten Einstellungen

Ein vollständiges, kommentiertes Beispiel ist [`config.example.yaml`](../../config.example.yaml); alle Netzschlüssel stehen in [Konfiguration](configuration.md).

1. **Modelle eintragen:** Unter `backends[].models` die Modelle mit Familie (`family`), Fähigkeiten (`skills`) und Stärke (`strength`, 1–10; `strengths` für Fähigkeiten, in denen das Modell besser oder schlechter ist) eintragen. Für einen Prüfer braucht der Schwarm mindestens zwei **verschiedene Modellfamilien**, etwa `qwen` und `llama`.
2. **Modelle anbieten:** `node.provide: true` und bei den Modellen `offer: true` setzen, wenn das Gerät für andere rechnen soll.
3. **Vertrauen herstellen:** Wie sich Geräte gegenseitig vertrauen, hängt von der Netzart ab, siehe [Netzarten](networks.md).
4. **Geräte finden:** Im LAN finden sich die Geräte per mDNS. Sonst unter `node.static_peers` eine Adresse aus `swarmainet status` eintragen. Erfolgreich verbundene Peers merkt sich der Knoten in `~/.swarmainet/peers-<network_id>.json` und wählt sie nach einem Neustart zuerst an.
5. **Zeitfenster beachten:** In der Standardkonfiguration nimmt ein Knoten fremde Aufträge nur werktags von 22 bis 7 Uhr und am Wochenende an. Zum Ausprobieren `resources.schedule.windows: []` setzen.
6. **Werkzeuge:** Modelle, die Werkzeug-Aufrufe beherrschen, mit `tools: true` kennzeichnen. Sie bedienen dann Coding-Agenten, siehe [Nutzung](usage.md#coding-agenten-und-werkzeuge).

Der Ressourcenmanager unter `resources` begrenzt, wie viel ein Knoten für andere rechnet: parallele Aufträge, GPU-Auslastung und -Minuten, Temperatur, RAM-Reserve und optional Überschuss aus einer PV-Anlage über Home Assistant. Eigene Anfragen haben immer Vorrang.

## Dauerbetrieb

- **Linux:** `swarmainet setup` richtet den systemd-Benutzerdienst ein; von Hand siehe [`deploy/linux/`](../../deploy/linux/de/README.md).
- **Docker:** für Helferknoten ohne Modelle, siehe [Netzarten – Helfer mit Docker](networks.md#helferknoten-mit-docker). Für ein Gateway, das lange Aufnahmen teilt oder PDFs liest, die Image-Variante mit `ffmpeg` und `poppler-utils`: `docker build --target tools -t swarmainet:tools .` ([Transkription](usage.md#transkription), [OCR](usage.md#texterkennung-ocr)); der frühere Name `--target audio` baut dasselbe.
- **Raspberry Pi** als Helfer hinter einer Portfreigabe: [`deploy/raspberry-pi/`](../../deploy/raspberry-pi/de/README.md).
- **VPS** mit Startknoten und Helfer: [`deploy/vps/`](../../deploy/vps/de/README.md).

## Aktualisieren

Mit dem Installationsskript: erneut ausführen ([Schnellstart](#schnellstart)). Sonst: Programm ersetzen oder neu bauen und den Knoten neu starten. Konfiguration und Schlüssel unter `~/.swarmainet/` bleiben erhalten. Das Protokoll ist noch in Version 0.1; zwischen Entwicklungsständen kann es inkompatible Änderungen geben, deshalb sollten alle Knoten eines Netzes auf demselben Stand sein.
