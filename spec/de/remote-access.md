# Fernzugriff auf die OpenAI-API (Phase 4)

[English](../remote-access.md) · **Deutsch**

Status: **Entwurf**, Stufen 1 und 2 umgesetzt (§ 11: Fernadresse, Schlüssel, Rechte, `swarmainet client`, Einrichtung, Doku); TLS offen. Lässt Geräte, Container und Agenten im lokalen Netz die OpenAI-API eines Knotens nutzen, ohne einen eigenen Knoten zu betreiben, mit einem Schlüssel je Client. Die Verwaltung des Knotens bleibt auf localhost.

Bisher lauscht das Gateway nur auf `127.0.0.1:7711`: Nur Anwendungen auf demselben Rechner können den Schwarm nutzen. Bei vielen Geräten, Agenten in verschiedenen Containern und weiteren Projekten ist ein Knoten je Client nicht wartbar, erst recht nicht mit getrennten privaten, Gruppen- und öffentlichen Netzen. Stattdessen dient ein Knoten je Netzart als **Hub** für alle Clients im lokalen Netz.

**Ziele**

1. Anwendungen nutzen einen Hub mit einer URL und einem API-Schlüssel, wie jeden OpenAI-kompatiblen Server, ohne Änderung an der Anwendung.
2. Jeder Client hat einen eigenen Schlüssel, der sich einzeln widerrufen lässt, ohne Neustart.
3. Private, Gruppen- und öffentliche Netze bleiben getrennt: eine Instanz je Netzart, mit eigenen Clients.
4. Die Verwaltung (Status, Pause, Stopp, Kredit, Weboberfläche) bleibt nur von localhost erreichbar.
5. Standardmäßig aus; nur private Adressen des lokalen Netzes.

**Nicht-Ziele:** Zugriff aus dem Internet oder über eine Portfreigabe; Zugriff über ein VPN (§ 12); Benutzer und Kennwörter, Single Sign-on; Abrechnung zwischen Clients; eine Weboberfläche für entfernte Clients.

## 1. Begriffe

| Begriff | Bedeutung |
|---|---|
| Schwarmnetz | ein Netz des Schwarms auf libp2p-Ebene: ein eigenes privates Netz (Netzschlüssel, `p-…`), ein Mitgliedsnetz (Zertifikate, `m-…`) oder das offene Netz `swarmainet` ([P2P-Schicht](p2p-layer.md)); keine Netzwerkschnittstelle |
| Schnittstelle | eine Netzwerkschnittstelle des Rechners (z. B. `eth0`, `eth1`, `docker0`) mit ihren Adressen |
| Instanz | ein Knoten mit eigener Konfiguration, eigenem Datenverzeichnis, eigener Identität und eigenen Ports (`swarmainet setup -config …`) |
| Hub | eine Instanz mit eingeschaltetem Fernzugriff |
| Client | eine Anwendung, ein Gerät oder ein Container, die einen Hub nutzen; mit Name und Schlüssel |
| Client-Schlüssel | Geheimnis, mit dem sich ein Client ausweist; der Hub speichert nur dessen Hash |
| Verwaltungsadresse | `node.gateway`, immer auf localhost: OpenAI-API und Verwaltung |
| Fernadresse | `remote.listen`, eine private Adresse des lokalen Netzes: nur OpenAI-API, nur mit Schlüssel |

## 2. Eine Instanz je Netzart

1. Ein Hub MUSS zu genau einem Schwarmnetz gehören: `node.networks` MUSS leer sein, wenn `remote.enabled` gesetzt ist. Sonst verweigert der Knoten den Start. Ein Hub KANN auf mehreren Schnittstellen lauschen (§ 3).
2. Welches Schwarmnetz ein Client erreicht, entscheidet der Hub, den man ihm gibt; kein Header und kein Schlüssel kann in ein anderes Schwarmnetz wechseln.
3. Mehrere Hubs KÖNNEN auf einem Rechner laufen, jeder als eigene Instanz mit eigenen Ports, etwa ein privater und ein öffentlicher Hub auf demselben Server.
4. `swarmainet setup` richtet je Instanz ein Netz ein und bietet den Fernzugriff je Instanz an.

Getrennte Instanzen halten einen Fehler oder einen Angriff im öffentlichen Netz von den privaten Daten fern, weil Prozess, Schlüssel, Quittungen und Zwischenspeicher getrennt sind.

## 3. Adressen

```yaml
remote:
  enabled: false              # standardmäßig aus
  listen: [private:7712]      # oder ausdrückliche Adressen, z. B. [192.168.1.20:7712, 172.17.0.1:7712]
  tls_cert: ""                # optional, § 8
  tls_key: ""
```

1. Jeder Eintrag in `remote.listen` MUSS ein IP-Literal mit Port sein oder `private:PORT`. `private:PORT` steht für jede private Adresse aller Schnittstellen des Rechners beim Start des Knotens, etwa `eth0` im LAN, `eth1` in einem zweiten LAN und `docker0` zugleich; eine Liste von Adressen wählt einzelne Schnittstellen.
2. Private Adressen sind IPv4 `10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16` und IPv6 `fc00::/7` (ULA). Jede andere Adresse – Loopback, unbestimmt (`0.0.0.0`, `::`), link-lokal, öffentlich, CGNAT – MUSS beim Laden der Konfiguration abgelehnt werden, mit einer Meldung, die die Adresse nennt.
3. Die Docker-Brücke (z. B. `172.17.0.1`) ist eine private Adresse: Container auf demselben Rechner erreichen den Hub dort.
4. Fehlt eine Adresse beim Start auf dem Rechner, SOLL der Knoten ohne sie starten und eine Warnung protokollieren; die Verwaltungsadresse MUSS verfügbar bleiben. Adressen, die später erscheinen (etwa die Docker-Brücke, wenn Docker nach dem Knoten startet), SOLL er übernehmen (umgesetzt: alle 30 s).
5. Die Fernadresse DARF NICHT die Verwaltungsadresse oder deren Port sein.

## 4. Clients und Schlüssel

1. Ein Schlüssel hat die Form `sk-swarm-` gefolgt von 32 Zufallsbytes in base64url (43 Zeichen). Das Präfix `sk-` lässt Clients, die das Format von OpenAI-Schlüsseln prüfen, ihn annehmen.
2. Der Hub speichert je Client: Name, SHA-256-Hash des Schlüssels, Freigabeklasse (§ 5), `max_parallel`, Anlagezeit. Datei `clients.json` im Datenverzeichnis, nur für den Besitzer lesbar; nur `swarmainet client` schreibt sie, der laufende Knoten liest sie nur. Die Nutzung (Anfragen, letzte Nutzung) zeigt der Status (§ 7.4). Der Schlüssel selbst DARF NICHT gespeichert werden und wird beim Anlegen einmal angezeigt.
3. Namen MÜSSEN je Hub eindeutig sein (`[a-z0-9-]{1,32}`).
4. Der Hub MUSS Änderungen an `clients.json` ohne Neustart übernehmen, spätestens nach 5 s (umgesetzt: höchstens einmal je Sekunde geprüft, bei der nächsten Anfrage); ein widerrufener Schlüssel MUSS ab dann abgelehnt werden, auch für Anfragen, die währenddessen eintreffen.
5. Befehle, auf dem Hub ausgeführt:

```sh
swarmainet client add NAME [-privacy KLASSE] [-parallel N] [-qr]   # legt einen Schlüssel an, zeigt ihn einmal
swarmainet client list                                             # Namen, Klasse, letzte Nutzung, Anfragen
swarmainet client revoke NAME
```

## 5. Authentifizierung und Rechte

1. Jede Anfrage an eine Fernadresse MUSS `Authorization: Bearer <schlüssel>` tragen. Ohne gültigen Schlüssel antwortet der Hub mit `401` im Fehlerformat von OpenAI, ohne zu verraten, ob der Client existiert.
2. Der Hub vergleicht den Hash des Schlüssels in konstanter Zeit.
3. **Freigabeklasse je Client:** Die Klasse eines Clients ist die offenste Klasse, die er nutzen darf (Reihenfolge von geschlossen nach offen: `local`, `trusted`, `reduced`, `public`); Standard `trusted`. Ohne Header `X-SwarmAiNet-Privacy` bekommt die Anfrage die Klasse des Clients. Ein Header KANN eine geschlossenere Klasse wählen; eine offenere MUSS mit `403` abgelehnt werden.
4. **Parallele Anfragen:** höchstens `max_parallel` Anfragen eines Clients zugleich (Standard 4); darüber `429`.
5. **Asynchrone Aufträge:** Ein Auftrag (Job), der mit einem Schlüssel angelegt wurde, gehört diesem Client. Andere Clients DÜRFEN ihn NICHT lesen, auf ihn warten oder ihn abbrechen (`404`); die Verwaltungsadresse sieht alle Aufträge.

## 6. Endpunkte

| An der Fernadresse erreichbar | Nur an der Verwaltungsadresse |
|---|---|
| `GET /v1/models`, `POST /v1/chat/completions`, `POST /v1/audio/transcriptions`, `POST /v1/images/generations`, `/v1/jobs` (§ 5.5), `POST /v1/feedback` | `/` (Weboberfläche), `/api/*` (Status, Pause, Fortsetzen, Stopp, Verbinden, Ping, Profil, Kredit) |

1. Jeder Pfad, der nicht in der linken Spalte steht, MUSS an der Fernadresse mit `404` antworten, auch mit gültigem Schlüssel.
2. Die Header aus der [Nutzung](../../docs/de/usage.md#optionale-header) gelten unverändert; `X-SwarmAiNet-Privacy` ist durch § 5.3 begrenzt.
3. Die Fernadresse sendet keine CORS-Header: Webseiten im Browser können sie nicht aufrufen. Webanwendungen wie Open WebUI rufen die API von ihrem Server aus auf und sind nicht betroffen.

## 7. Schutz

1. **Schlüssel raten:** Ein Schlüssel hat 256 Bit. Zusätzlich antwortet der Hub nach 10 Fehlversuchen von einer Adresse innerhalb einer Minute dieser Adresse 5 Minuten lang mit `429`.
2. **Grenzen:** Die bestehenden Grenzen des Gateways (Größe der Anfrage, Bilder, Audio) gelten unverändert.
3. **Protokoll:** Anfragen werden mit dem Namen des Clients protokolliert, nie mit Inhalt oder Schlüssel.
4. **Status:** `GET /api/status` (nur Verwaltungsadresse) nennt die Fernadressen und je Client die letzte Nutzung sowie die Zahl der Anfragen und Fehlversuche.
5. **DNS-Rebinding:** Die Verwaltungsadresse behält ihre Prüfung von Absender und `Host`-Header. Die Fernadresse braucht keine `Host`-Prüfung: Ohne Schlüssel wird eine Anfrage abgelehnt, und ein Browser schickt den Schlüssel nicht an einen fremden Ursprung.

## 8. Verschlüsselung

1. Ohne `tls_cert` und `tls_key` spricht die Fernadresse einfaches HTTP: Anfragen, Antworten und der Schlüssel gehen im Klartext durch das lokale Netz. `setup` und das Startprotokoll MÜSSEN darauf hinweisen.
2. Mit Zertifikat und Schlüssel im PEM-Format spricht die Fernadresse nur HTTPS (TLS 1.2 oder neuer).
3. In Netzen, die andere mitnutzen (Gast-WLAN, Wohngemeinschaft, Büro), SOLL ein Zertifikat genutzt werden oder der Fernzugriff aus bleiben.

## 9. Einrichtung

`swarmainet setup` fragt je Instanz, bevor der Knoten startet, auch bei einer vorhandenen Konfiguration: „Zugriff aus dem lokalen Netz mit Schlüssel erlauben?“ (Standard nein). Wenn ja:

1. Es zeigt die privaten Adressen des Rechners und schlägt `private:PORT` mit dem nächsten freien Port nach der Verwaltungsadresse vor;
2. es legt den ersten Client an (Name erfragt, Standard `standard`) und zeigt URL und Schlüssel einmal, auf Wunsch als QR-Code;
3. es weist auf § 8.1 hin.

Unter Windows deckt die Firewall-Regel der geplanten Aufgabe auch die Fernadresse ab (private und Domänennetze).

## 10. Bedrohungen

| Bedrohung | Gegenmaßnahme |
|---|---|
| Schlüssel wird bekannt (Protokoll einer Anwendung, Container-Image, Bildschirmfoto) | ein Schlüssel je Client, ohne Neustart widerrufbar (§ 4.4); auf dem Hub nur der Hash |
| Mithören im lokalen Netz | TLS (§ 8); Fernzugriff aus in geteilten Netzen |
| Schlüssel raten | 256 Bit, Sperre nach Fehlversuchen (§ 7.1) |
| Fernadresse versehentlich öffentlich | nur private Adressen, beim Laden abgelehnt (§ 3.2); kein Platzhalter |
| Verwaltung aus dem Netz | Verwaltung nur auf localhost (§ 6) |
| Client nutzt offenere Netze als erlaubt | ein Netz je Hub (§ 2); Freigabeklasse je Client (§ 5.3) |
| Client liest die Aufträge eines anderen | Aufträge an den Client gebunden (§ 5.5) |
| Ein Client blockiert den Hub | `max_parallel` (§ 5.4); der Ressourcenmanager schützt wie bisher die eigene Nutzung |
| Webseite im Browser ruft den Hub auf | kein CORS (§ 6.3), kein Schlüssel ohne die Anwendung |

## 11. Umsetzung in Stufen

1. ✅ **Fernadresse und Schlüssel:** `remote.*`, `clients.json`, `swarmainet client`, Authentifizierung, Rechte, Filter der Endpunkte, Sperre nach Fehlversuchen, Status; Tests für jede Regel.
2. ✅ **Einrichtung und Doku:** Frage in `setup`, auch bei vorhandener Konfiguration; Firewall-Regel unter Windows (die bestehende Regel für das Programm deckt sie ab); Doku von Nutzung und Konfiguration.
3. **TLS** (§ 8.2).

**Gate:** In einem Test mit einem privaten Hub arbeiten Open WebUI in einem Docker-Container auf dem Hub und eine Anwendung auf einem zweiten Rechner im lokalen Netz mit je eigenem Schlüssel; ein widerrufener Schlüssel wird innerhalb von 5 s abgelehnt; `/api/*` und die Weboberfläche sind über die Fernadresse nicht erreichbar; eine öffentliche Adresse in `remote.listen` wird beim Laden abgelehnt.

✅ **Auf Hardware erfüllt (8.12.2026):** Ein privater Hub auf einem Rechner der DGX-Spark-Klasse mit eigenem Modell, eingerichtet mit `swarmainet setup`, lauschte auf allen seinen privaten Adressen (LAN, mehrere Docker- und Compose-Netze, IPv6-ULA). Open WebUI in einem Docker-Container auf dem Hub nutzte ihn mit eigenem Schlüssel. Ein zweiter Rechner im LAN nutzte ihn mit einem anderen Schlüssel: `/v1/models` und ein Chat, den das Modell des Hubs beantwortete, gelangen, `/api/status`, `/api/stop` und die Weboberfläche antworteten `404`, ohne Schlüssel `401`, und der Verwaltungsport war aus dem LAN nicht erreichbar. Nach `swarmainet client revoke` wurde der Schlüssel nach 0,8 s abgelehnt. Das Ablehnen öffentlicher Adressen decken Tests ab.

## 12. Offene Fragen

1. **VPN:** Sollen Adressen eines VPN (etwa Tailscale, `100.64.0.0/10`) erlaubt werden, damit Clients unterwegs den Hub erreichen? In der ersten Fassung nicht (nur lokales Netz).
2. **Budgets je Client:** Grenzen für Tokens oder Aufträge je Tag zusätzlich zu `max_parallel`?
3. **Client-Zertifikate** statt Schlüsseln (mTLS) für Anwendungen, die das unterstützen?
