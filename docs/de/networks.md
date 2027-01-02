# Netzarten

[English](../networks.md) · **Deutsch**

AI-Swarms.net kennt drei Arten von Netzen. Ein Knoten kann mehreren gleichzeitig angehören.

| | Privates Netz | Mitgliedsnetz | Offenes Netz |
|---|---|---|---|
| Für | eigene Geräte | Gruppen, Vereine, Firmen | alle |
| Zugang | gemeinsamer Schlüssel (PSK) | Zertifikat je Knoten | frei |
| Einzelne entfernen | nein, nur neuer Schlüssel für alle | ja, per Sperrliste in Sekunden | – |
| Vertrauen | alle Mitglieder | zugelassene Mitglieder, nicht Helfer | niemand außer `trusted_peers` |
| Werkzeuge ohne Liste | alle | keine | keine |
| Über Standorte hinweg | mit eigenem Helfer | mit eigenem Helfer, der nichts mitliest | über fremde Relays und DHT |
| Erprobt auf Hardware | ja | ja, zwei Standorte | ja, zwei Standorte |
| Netz-Kennung | frei, z. B. `p-3fa91c07` | `m-…` aus dem Wurzelschlüssel | `swarmainet` |

## Privates Netz: eigene Geräte

Alle Geräte mit demselben Schlüssel bilden ein abgeschlossenes Netz und gelten als vertraut. Wer den Schlüssel nicht hat, kommt nicht einmal durch den Verbindungsaufbau. `swarmainet init` richtet ein solches Netz standardmäßig ein, mit zufälliger Kennung `p-…` und frischem Schlüssel; weitere Geräte kommen per [Einladung](#einladungen) dazu.

Von Hand, etwa für eine bestehende Konfiguration:

```sh
swarmainet psk ~/.swarmainet/swarm.key
```

Die Datei auf alle Geräte kopieren und unter `node.network_key_file` eintragen; eine eigene Netz-Kennung (`node.network_id`, z. B. `p-3fa91c07`) trennt das Netz von anderen. Einfacher geht es per [Einladung](#einladungen). Private Netze laufen nur über TCP, weil libp2p den Schlüssel für QUIC nicht unterstützt.

Alternativ lassen sich einzelne Geräte ohne gemeinsames Netz vertrauen: ihre Peer-IDs unter `node.trusted_peers` eintragen.

### Einladungen

```sh
swarmainet invite -with-key [-peer <adresse>] [-net <netz>] [-qr] [-qr-png <datei>]   # auf einem laufenden Knoten
swarmainet join '<link>'                                      # auf dem neuen Gerät
```

`invite` nimmt die Adressen des laufenden Knotens (ohne Loopback; im offenen Netz nur öffentliche, mit `-lan` auch lokale), mit `-peer` weitere, etwa die eines Helfers, dazu die konfigurierten Tracker. `-with-key` bettet den Netzschlüssel ein: **Wer den Link hat, ist Mitglied.** Den Link deshalb nur vertraulich weitergeben. Ohne Schlüssel im Link gibt man ihn bei `join -key DATEI` an. Mit `-qr` erscheint der Link zusätzlich als QR-Code im Terminal, etwa um ihn mit dem Telefon abzulesen; mit `-qr-png DATEI` wird er als QR-Code in ein neues PNG-Bild geschrieben, etwa um ihn auf einem anderen Bildschirm zu zeigen oder auszudrucken. Mit Schlüssel gilt für Code und Bild dasselbe wie für den Link: den Code nicht fotografieren und nach dem Übertragen vom Telefon löschen, das Bild nur vertraulich weitergeben und nach dem Beitritt überall löschen.

`join` legt die Konfiguration bei Bedarf an, speichert den Schlüssel als `~/.swarmainet/<network_id>.key` (Rechte 0600), trägt Adressen unter `node.bootstrap` und Tracker unter `node.trackers` ein und erhält die Kommentare in der Datei. Gehört der Knoten schon zu einem Netz, kommt das neue unter `node.networks` mit dem nächsten freien Port dazu. Das von `init` angelegte private Netz wird stattdessen ersetzt, solange der Knoten noch nie lief und keine Einstiegsadressen hat.

### Mehrere Standorte

Ein privates Netz kann wegen des Schlüssels keine fremden Relays nutzen. Liegen die Geräte an verschiedenen Standorten hinter NAT, braucht es **einen eigenen Helferknoten**, den alle Seiten erreichen:

- **Helfer im Internet:** ein Helferknoten auf einem Server mit öffentlicher Adresse, z. B. per [Docker](#helferknoten-mit-docker). Alle Standorte verbinden sich ausgehend zu ihm. Anleitung für einen VPS mit Firewall und DNS: [`deploy/vps/`](../../deploy/vps/de/README.md).
- **Helfer hinter einer Portfreigabe:** etwa ein Raspberry Pi hinter einer FritzBox und einem zweiten Router, vom Heimnetz abgeschottet, erreichbar über einen DNS-Namen. Schritt-für-Schritt-Anleitung: [`deploy/raspberry-pi/`](../../deploy/raspberry-pi/de/README.md).
- **Brückenknoten:** ein Knoten an einer Stelle, die beide Seiten **von sich aus** erreichen, z. B. eine VM mit VPN zum anderen Standort. Er muss selbst nicht erreichbar sein, kein Port wird geöffnet. Dort `node.helper: true` (nur Relay und DHT-Server, ohne Modelle) oder `node.relay_service: true` (zusätzlich zu eigenen Modellen) setzen und unter `node.static_peers` je mindestens einen Knoten beider Seiten eintragen.

Die übrigen Knoten reservieren beim Helfer automatisch einen Relay-Platz, finden die andere Seite über den Peer-Austausch und erreichen sie über ihn. Sobald ein direkter Weg möglich ist, ersetzt der Knoten die Relay-Verbindung durch eine direkte. Abgelaufene Relay-Verbindungen baut jeder Knoten von selbst neu auf (standardmäßig nach 10 min bzw. 8 MiB; ein Helfer eines privaten Netzes hebt das mit `node.relay_limits` an, etwa für Aufnahmen, siehe [`deploy/vps/private.yaml`](../../deploy/vps/private.yaml)). Ein einzelner Helfer ist ein Single Point of Failure zwischen den Standorten; ein zweiter behebt das.

### Eigene Geräte zählen als fremd

Für den Ressourcenmanager ist jeder Auftrag, der von einem anderen Knoten kommt, ein Fremdauftrag, auch einer vom eigenen Notebook im eigenen privaten Netz. Er durchläuft dieselben Grenzen unter `resources` wie ein Auftrag eines Fremden, in dieser Reihenfolge:

1. **Eigene Nutzung hat Vorrang** (`prioritize_own_use`, Standard `true`): Solange der Knoten selbst eine Anfrage beantwortet, etwa aus einem Open WebUI auf demselben Rechner, sagt er Aufträgen der anderen Geräte ab.
2. **Slots** (`hardware.max_parallel_jobs`, Standard **1**): höchstens so viele fremde Teilaufträge gleichzeitig. Alles darüber wird mit „keine freien slots“ abgelehnt; der anfragende Knoten schickt es kurz darauf erneut, es klappt also, aber langsamer.
3. **Zeitfenster, GPU-Minuten, GPU-Auslastung, Temperatur, RAM-Reserve** (`schedule.windows`, `schedule.gpu_minutes_per_day`, `hardware.gpu_util_mean_max` …): In der Standardkonfiguration nimmt ein Knoten fremde Aufträge nur werktags von 22 bis 7 Uhr und am Wochenende an.

**Vorrang vor Fremden** (`prioritize_own_devices`, Standard `true`): Findet ein Auftrag eines eigenen Geräts keinen freien Slot, weil ein Fremder oder ein Gruppenmitglied ihn belegt, bricht der Knoten dessen Auftrag ab und nimmt den des eigenen Geräts an. Eigene Geräte sind alle Knoten eines privaten Netzes und im offenen Netz die Peers in `trusted_peers`. Die übrigen Grenzen gelten weiter, und lehnt eine davon ab, wird niemand abgebrochen.

Laufen privates und offenes Netz als getrennte Instanzen auf demselben Rechner, bekommen beide dasselbe `yield_lock` und die offene zusätzlich `yield: true`. Dann verdrängen Aufträge der eigenen Geräte und eigene Nutzung in der privaten Instanz auch Fremde in der offenen ([Spezifikation](../../spec/de/own-devices.md) § 7):

```yaml
# config.yaml der privaten Instanz
resources:
  yield_lock: ~/.swarmainet/priority.lock
# config.yaml der offenen Instanz
resources:
  yield_lock: ~/.swarmainet/priority.lock
  yield: true
```

Die Standardwerte schützen einen Rechner, der auch Fremde bedient. Ein Knoten, der nur die eigenen Geräte bedient, verträgt meist mehr: Server wie vLLM bearbeiten viele Anfragen gleichzeitig, und Ollama oder llama-swap reihen weitere selbst ein. Vorlesen Satz für Satz, OCR mit mehreren Seiten oder mehrere Geräte gleichzeitig warten dann nicht mehr auf den einen Slot. Für den Knoten des privaten Netzes auf einem solchen Server etwa:

```yaml
resources:
  prioritize_own_use: false   # nur, wenn alle Anfragen von eigenen Geräten kommen
  hardware:
    max_parallel_jobs: 4
  schedule:
    windows: []               # keine Zeitfenster: eigene Geräte jederzeit
```

Die RAM-Reserve gilt weiter: Ein Fremdauftrag lässt den Knoten kein großes Modell laden, wenn der Speicher knapp ist. Solche Einstellungen gehören nur in die Konfiguration des privaten Netzes; ein Knoten im offenen Netz oder einem Gruppennetz hat seine eigene Konfiguration und behält seine eigenen Grenzen ([mehrere Netze](#mehrere-netze-gleichzeitig)).

## Mitgliedsnetz: Gruppen und Firmen

Ein Mitgliedsnetz ersetzt den gemeinsamen Schlüssel durch ein **Zertifikat je Knoten**. Einzelne lassen sich aufnehmen und entfernen, ohne die übrigen anzufassen, und ein Helfer im Internet trägt das Netz, ohne Aufträge zu sehen oder anzunehmen. Es braucht keine Zertifizierungsstelle und keinen zentralen Server. Spezifikation: [`spec/de/membership.md`](../../spec/de/membership.md).

```sh
swarmainet network create                      # Wurzelschlüssel, danach offline lagern
swarmainet member request -net m-…             # auf dem künftigen Aussteller
swarmainet member issue -net m-… -role issuer <peer-id>
swarmainet member install -root <schlüssel> DATEI

swarmainet run                                 # der Aussteller muss für Einladungen laufen
swarmainet member invite -net m-… [-qr] [-qr-png <datei>]   # Link: einmalig, höchstens 24 Stunden
swarmainet join '<link>'                       # auf dem neuen Knoten
```

Unter Ubuntu nimmt [`deploy/linux/gruppe-beitreten.sh`](../../deploy/linux/de/README.md#knoten-für-ein-gruppennetz-einrichten) einem neuen Mitglied alle Schritte nach dem `git clone` ab, einschließlich der Installation von Go.

**Rollen:** `issuer` nimmt auf, `member` gibt und bekommt Aufträge, `helper` trägt nur das Netz. Einen Helfer lädt man mit `member invite -role helper` ein. Ein Einladungslink gilt nur einmal und nennt den Aussteller; das Einmal-Token geht nur an ihn, nicht an den Helfer.

**Entfernen:** `swarmainet member revoke -net m-… <peer-id|name>` beim Aussteller. Der laufende Knoten verteilt die Sperrliste binnen Sekunden, alle trennen den Gesperrten, und laufende Aufträge von ihm brechen ab. Wer gerade nicht erreichbar ist, erfährt es bei der nächsten Verbindung. Die Wurzel sperrt vom Wechseldatenträger aus mit `member revoke -root-key DATEI …`, danach auf einem laufenden Knoten `member import-crl`.

**Laufzeit:** Mitglieder und Helfer gelten 30 Tage und verlängern sich ab der Hälfte selbst, wenn ein Aussteller erreichbar ist. Ein Aussteller muss also mindestens alle 15 Tage online sein, und zwar gleichzeitig mit dem Mitglied. Aussteller-Zertifikate (365 Tage) erneuert die Wurzel von Hand; `swarmainet status` warnt 7 Tage vorher.

**Grenzen:** Mitgliedsnetze laufen ohne DHT, Tracker und DNS-Seeds und sind für bis zu etwa 64 Knoten gedacht. Sie brauchen eine richtig gehende Uhr, weil Zertifikate ablaufen.

## Offenes Netz

Ohne Netzschlüssel und ohne Mitgliedschaft ist ein Knoten im offenen Netz (`network_id: swarmainet`); so richtet ihn `swarmainet init -open` ein, ebenso der Beitritt per Einladung ins offene Netz. Dort ist kein fremder Peer vertraut:

- Aufträge mit `X-SwarmAiNet-Privacy: public` dürfen an fremde Knoten gehen, `trusted` und `reduced` nur an `trusted_peers`.
- Fremde Aufträge nimmt ein Knoten nur mit `resources.accept_public_tasks: true` an.
- Fremde Modelle sehen nur Werkzeuge aus `allowed_tools`, ohne Liste keine.
- Fehlen für einen `public`-Auftrag passende Anbieter, sucht der Koordinator sie über die DHT.

**Schutz im offenen Netz:**

- **AutoNAT** prüft die eigene Erreichbarkeit (`reachability` im Status, je Adressfamilie unter `reachability_by_family`). Nicht erreichbare Knoten reservieren Relay-Plätze, erreichbare werden automatisch DHT-Server.
- **Keine internen Adressen** (LAN, Loopback) in Identify, DHT, Peer-Austausch und Tracker. Für ein Testnetz im LAN hebt `node.announce_private: true` das auf.
- **Ratenlimits** für fremde Peers: 10 Aufträge je Minute und Peer, 60 insgesamt; je 6 Fähigkeits- und Peer-Austausch-Abrufe je Minute und Peer.
- **Diversitätsfilter** der DHT-Routing-Tabelle gegen Eclipse-Angriffe.
- **Relay automatisch:** Öffentlich erreichbare Knoten leiten Verbindungen anderer weiter (`node.relay_service: auto`, mit sparsamen Grenzen, abschaltbar mit `false`). So trägt sich das Netz wie bei BitTorrent selbst, auch wenn der Startknoten wegfällt.
- **Einstieg über DNS-Seeds:** Ein neuer Knoten ohne Peers fragt den eingebauten Seed `seed.ai-swarms.net` (TXT-Einträge unter `_dnsaddr.seed.ai-swarms.net`) nach Einstiegsknoten; danach tragen Peer-Cache, Peer-Austausch und DHT. Er fragt erneut, wenn seine DHT-Routing-Tabelle leer wird oder er hinter NAT keinen Relay-Platz hat, etwa nach einem Ausfall des Startknotens. Eigene Seeds mit `node.dns_seeds`, abschalten mit `[none]`.
- **Portfreigabe per UPnP/NAT-PMP** (`node.port_mapping: true`, Opt-in) macht einen Knoten hinter einem Heimrouter erreichbar, ohne den Router von Hand einzustellen. Die Freigaben laufen nach dem Ende des Knotens binnen einer Minute aus. Bei der FritzBox muss für das Gerät „Selbstständige Portfreigaben erlauben“ gesetzt sein; damit kann allerdings jedes Programm auf diesem Gerät Ports öffnen. Bei DS-Lite und CGNAT hilft es nicht.

### Der öffentliche Startknoten

Damit ein neuer Knoten das offene Netz findet, ohne dass jemand eine Adresse einträgt, betreibt das Projekt unter `seed.ai-swarms.net` einen Startknoten auf einem kleinen VPS ([Einrichtung](../../deploy/vps/de/README.md)). Er ist ein Knoten wie jeder andere, nur mit festen Aufgaben:

- **Was er tut:** Er nennt neuen Knoten Einstiegsknoten (DNS-Seed), antwortet in der DHT und leitet für Knoten hinter NAT Verbindungen weiter, bis sie sich direkt verbinden können (Hole Punching). Jede weitergeleitete Verbindung ist auf 10 Minuten und 8 MiB begrenzt.
- **Was er nicht tut:** Er betreibt keine Modelle, nimmt keine Aufträge an und koordiniert nichts. Anfragen und Antworten laufen direkt zwischen den beteiligten Knoten.
- **Was er sieht:** wie jeder Knoten, welche Peer-IDs und Adressen sich mit ihm verbinden und wie viel Verkehr er weiterleitet. Weitergeleiteten Verkehr kann er nicht lesen, weil die Knoten ihre Verbindung Ende zu Ende verschlüsseln. Er sieht weder Anfragen noch Antworten.
- **Wenn er ausfällt:** Knoten, die schon verbunden waren, bleiben es über Peer-Cache, Peer-Austausch und DHT; erreichbare Knoten leiten selbst für andere weiter (`node.relay_service: auto`). Nur ein Knoten, der zum allerersten Mal startet, braucht ihn – oder stattdessen einen Einladungslink mit Einstiegsadresse von einem öffentlich erreichbaren Knoten des offenen Netzes (`swarmainet invite`, dann `swarmainet join '<link>'` oder der Link in `setup`).
- **Unabhängig vom Projekt:** Jeder kann auf dieselbe Weise einen eigenen Startknoten betreiben und ihn mit `node.dns_seeds` oder als `node.bootstrap` eintragen. Je mehr Knoten öffentlich erreichbar sind, desto weniger hängt das Netz an diesem einen ([spec/p2p-layer.md](../../spec/de/p2p-layer.md) § 6.1).

### Eigenen DNS-Seed betreiben

Ein DNS-Seed ist ein öffentlich erreichbarer Knoten des offenen Netzes plus DNS-Einträge, die ihn nennen. Üblich ist ein Helfer: Er trägt das Netz, betreibt aber keine Modelle und nimmt keine Aufträge an. Jeder weitere Seed macht den Einstieg unabhängiger vom Startknoten des Projekts.

**Voraussetzungen:** ein Server mit fester öffentlicher IPv4- oder IPv6-Adresse, ein offener Port (TCP, für QUIC auch UDP) und eine Domain, deren DNS-Einträge du ändern kannst. Eine GPU ist nicht nötig.

**1. Konfiguration.** Vorlage ist [`deploy/vps/open.yaml`](../../deploy/vps/open.yaml), mit eigenem Namen und ohne `dns_seeds: [none]`: Diese Zeile ist nur für den Startknoten des Projekts gedacht. Dein Seed soll das übrige Netz selbst über den eingebauten Seed finden.

```yaml
node:
  data_dir: /data                  # ohne Docker z. B. ~/.swarmainet
  listen:
    - /ip4/0.0.0.0/tcp/4712
    - /ip4/0.0.0.0/udp/4712/quic-v1
    - /ip6/::/tcp/4712
    - /ip6/::/udp/4712/quic-v1
  announce:                        # öffentlicher Name des Servers
    - /dns/seed.example.org/tcp/4712
    - /dns/seed.example.org/udp/4712/quic-v1
  gateway: 127.0.0.1:7712          # nur lokal
  network_id: swarmainet           # offenes Netz, ohne Schlüssel
  mdns: false
  helper: true                     # Relay und DHT-Server, keine Modelle, keine Aufträge
  relay_limits:
    reservations: 128              # Vorgabe: 32

backends: []
```

**2. Starten.** Server, Firewall und Docker richtest du nach der [VPS-Anleitung](../../deploy/vps/de/README.md) ein (Abschnitte 1, 2 und 4); gebraucht wird nur der Container `seed`. Ohne Docker: Programm installieren ([Installation](installation.md)), die Konfiguration als `~/.swarmainet/config.yaml` ablegen und mit `swarmainet run` oder als [systemd-Dienst](../../deploy/linux/de/README.md) starten. `setup` bietet keinen Helfer-Modus an.

**3. DNS-Einträge.** Die Peer-ID zeigt `swarmainet status` im Feld `peer_id`:

```
seed.example.org.            300  IN  A     <IPv4 des Servers>
seed.example.org.            300  IN  AAAA  <IPv6 des Servers>
_dnsaddr.seed.example.org.   300  IN  TXT   "dnsaddr=/dns/seed.example.org/tcp/4712/p2p/<Peer-ID>"
_dnsaddr.seed.example.org.   300  IN  TXT   "dnsaddr=/dns/seed.example.org/udp/4712/quic-v1/p2p/<Peer-ID>"
```

Den A- oder AAAA-Eintrag weglassen, wenn der Server keine solche Adresse hat. Ein Seed darf auch mehrere Knoten nennen, jeden mit eigenen TXT-Einträgen. Die Peer-ID hängt an `identity.key` im Datenverzeichnis: Diese Datei sichern, sonst passen die Einträge nach einem Umzug nicht mehr.

**4. Prüfen.**

- `dig +short TXT _dnsaddr.seed.example.org` zeigt die Einträge.
- `swarmainet status` auf dem Server zeigt `relay_service: true`, unter `dht` den `mode: server` und nach einiger Zeit `reachability: public`.
- Von einem anderen Knoten im offenen Netz: `swarmainet ping /dns/seed.example.org/tcp/4712/p2p/<Peer-ID>`.

**Nutzen.** Andere Knoten tragen die Domain ein, **ohne** das Präfix `_dnsaddr.`, das der Knoten selbst ergänzt. Eine eigene Liste ersetzt den eingebauten Seed, deshalb ihn mit angeben:

```yaml
node:
  dns_seeds:
    - seed.ai-swarms.net
    - seed.example.org
```

Solange ein Knoten einen Einstieg braucht, fragt er alle eingetragenen Seeds ab und wählt je Seed bis zu 8 zufällig ausgewählte Knoten an. Fällt ein Seed aus, genügen die anderen. Die Einträge sind nur ein Hinweis: Die Peer-ID wird beim Verbinden geprüft, und ein Seed hat keine Sonderrechte.

**Was der Betreiber sieht:** dasselbe wie beim [Startknoten des Projekts](#der-öffentliche-startknoten), also Peer-IDs, Adressen, Verbindungszeiten und weitergeleitete Mengen, aber keine Prompts und keine Antworten. Als DHT-Server speichert er außerdem einen Teil der Verweise, welcher Peer welche Fähigkeiten anbietet, und sieht die Suche danach. Das kann auch jeder andere öffentlich erreichbare Knoten des offenen Netzes sehen.

**Seed teilen:** Tragen Sie ihn in [GitHub Discussions → Ankündigungen](https://github.com/rainer-sharp/Ai-Swarms.net/discussions/categories/announcements) ein, damit andere ihn finden und nutzen können. Ein kurzer Beitrag mit der Seed-Domain und optional der globalen Region genügt.

## Mehrere Netze gleichzeitig

Weitere Netze stehen unter `node.networks`, je mit eigenem Port, eigener DHT und standardmäßig eigener Peer-ID (`identity: separate`), damit die Teilnahme an einem privaten Netz im offenen nicht erkennbar ist. Backends, Ressourcenmanager und Quittungen sind gemeinsam; `provide`, `accept_public_tasks`, `dns_seeds` u. a. gelten je Netz und übernehmen ohne Angabe die Werte des ersten; `trackers`, `trusted_peers`, `allowed_tools` u. a. sind je Netz einzutragen ([Liste](configuration.md#netz-schlüssel-node)). Aufträge der Klassen `trusted` und `reduced` gehen nur an Peers privater Netze, Mitgliedsnetze oder an `trusted_peers`; `public` darf in jedes Netz. Beispiel in [`config.example.yaml`](../../config.example.yaml); `ping` und `invite` wählen das Netz mit `-net`.

## Wie Knoten sich finden

Ein Knoten findet andere über Peer-Cache, mDNS, Einladung, `bootstrap`-Adressen und Tracker; danach tragen Peer-Austausch (`node.pex`) und eine Kademlia-DHT je Netz (nicht in Mitgliedsnetzen). Verbunden wird direkt, per Hole Punching oder über ein Relay. Kein Knoten braucht dafür einen offenen Port, solange es irgendwo einen erreichbaren Helfer gibt. Spezifikation: [`spec/de/p2p-layer.md`](../../spec/de/p2p-layer.md).

### IPv6 und DS-Lite

Knoten lauschen standardmäßig auch auf IPv6 (`/ip6/::/tcp/4711`, im offenen Netz zusätzlich QUIC). Öffentliche IPv6-Adressen werden bekannt gegeben, ULA- und Link-Local-Adressen nur im privaten Netz.

**Hinter DS-Lite oder CGNAT** teilt sich der Anschluss eine IPv4-Adresse mit anderen; per IPv4 ist ein Knoten dann von außen nie erreichbar, auch nicht mit Portfreigabe oder UPnP. Er funktioniert trotzdem: Ausgehend erreicht er Helfer, Relays und DHT über IPv4 und IPv6, und über einen Relay-Platz ist er für alle erreichbar. Zwischen zwei IPv6-fähigen Standorten gelingt Hole Punching meist, weil IPv6 keine Ports umschreibt; auf Hardware mit QUIC bestätigt. Ohne Relay erreichbar wird ein Knoten hinter DS-Lite nur über IPv6, mit einer IPv6-Freigabe für Port 4711 in der Firewall des Routers. `swarmainet status` zeigt das unter `reachability_by_family` (z. B. `ip4: private`, `ip6: public`), und `hints` erklärt es.

**Datenschutz:** Bildet das Betriebssystem die IPv6-Adresse aus der MAC-Adresse (EUI-64, erkennbar an `ff:fe` in der Mitte), ist sie im offenen Netz eine dauerhafte Gerätekennung. Unter NetworkManager hilft `ipv6.addr-gen-mode stable-privacy`.

### Tracker

`swarmainet tracker` betreibt einen Adressbriefkasten für Knoten ohne feste Adressen. Standard ist `127.0.0.1:7720` hinter einem TLS-Reverse-Proxy (`-trust-proxy` übernimmt dann die Absender-IP); mit `-tls-cert`/`-tls-key` lauscht er selbst per HTTPS. Einträge liegen nur im Speicher und laufen nach einer Stunde ab. Knoten mit `node.trackers: [https://…]` hinterlegen dort alle 20 Minuten ihre Adressen und holen die anderer ab, solange sie wenige Peers haben. Im privaten Netz ist alles verschlüsselt: Der Tracker sieht weder Netz-Kennung noch Mitglieder oder Adressen. Knoten akzeptieren Tracker nur per HTTPS (`http` nur für localhost).

## Helferknoten mit Docker

Ein Helferknoten trägt das Netz (Einstieg, DHT-Server, Relay), braucht keine GPU und eignet sich für einen Server mit öffentlicher Adresse. Vorlage: [`deploy/docker/`](../../deploy/docker/compose.yaml).

```sh
cd deploy/docker
mkdir data && cp helper.yaml data/config.yaml     # Netz-Kennung eintragen
cp ~/.swarmainet/swarm.key data/swarm.key         # Schlüssel des privaten Netzes
sudo chown -R 65532:65532 data                    # Container läuft als nonroot
docker compose up -d --build
docker compose exec helper swarmainet status -config /data/config.yaml
docker compose exec helper swarmainet invite -config /data/config.yaml -with-key
```

Der Container nutzt das Host-Netz (`network_mode: host`), damit Erreichbarkeit und IPv6 stimmen; eingehend muss nur 4711/tcp offen sein (offenes Netz zusätzlich 4712/tcp+udp, siehe Vorlage). Optional läuft ein Tracker mit: `docker compose --profile tracker up -d`. Statt eines Verzeichnisses geht auch ein benanntes Volume. Das Image allein: `docker build -t swarmainet .`

Für den Helfer eines Mitgliedsnetzes siehe [`deploy/vps/`](../../deploy/vps/de/README.md), Abschnitt zum Gruppennetz.
