# Glossar

[English](../glossary.md) · **Deutsch**

Begriffe aus Dokumentation und Spezifikation, nach Themen geordnet. Konfigurationsschlüssel und API-Namen stehen in `Code`; wo Code und Protokoll einen englischen Namen verwenden, steht er in Klammern. Einzelheiten in den verlinkten Dokumenten.

## 1. Netz und Verbindungen

| Begriff | Bedeutung |
|---|---|
| **Knoten** (node) | ein laufendes `swarmainet`-Programm: Gateway, Orchestrator, Ressourcenmanager und je Netz ein libp2p-Host. Er kann Modelle anbieten, Modelle anderer nutzen oder nur das Netz tragen (Helferknoten) |
| **Peer** | ein anderer Knoten, vom eigenen aus gesehen |
| **Peer-ID** | die Identität eines Knotens in einem Netz, abgeleitet aus seinem Ed25519-Schlüssel; jedes Netz kann einen eigenen Schlüssel haben, damit sich Teilnahmen nicht verknüpfen lassen ([P2P-Schicht](../../spec/de/p2p-layer.md) § 9) |
| **Netz-ID** (`network_id`) | Name eines Netzes, z. B. `swarmainet` für das offene Netz, `p-…` für ein privates, `m-…` für ein Mitgliedsnetz; kein Geheimnis |
| **Privates Netz** | eigene Geräte oder ein geschlossener Kreis mit gemeinsamem Schlüssel (**PSK**); jeder Teilnehmer ist vertraut ([Netzarten](networks.md)) |
| **Mitgliedsnetz** (Gruppennetz) | ein Gruppennetz mit Zertifikat je Knoten, Rollen und Widerruf einzelner (§ 2; [Mitgliedsnetze](../../spec/de/membership.md)) |
| **Offenes Netz** | das öffentliche Netz `swarmainet`; Fremde bekommen nur `public`-Aufträge und nur, wenn der Anbieter `accept_public_tasks` eingeschaltet hat |
| **Vertrauter Peer** | ein Peer aus `trusted_peers`, ein Teilnehmer des privaten Netzes oder ein zugelassenes `member`/`issuer` eines Mitgliedsnetzes; darf `trusted`-Aufträge bekommen |
| **Gateway** | die OpenAI-kompatible HTTP-Schnittstelle und Weboberfläche des Knotens, nur auf `127.0.0.1:7711` ([Nutzung](usage.md)) |
| **Helferknoten** (`node.helper`) | ein Knoten ohne Modelle, der nur das Netz trägt: Einstieg, DHT-Server, Relay; z. B. auf einem VPS ([P2P-Schicht](../../spec/de/p2p-layer.md) § 6.1) |
| **Brückenknoten** | ein Helfer im privaten Netz, der selbst nicht erreichbar ist, aber beide Seiten erreicht, z. B. eine VM hinter NAT mit VPN-Verbindung |
| **Relay** | ein Knoten, der den Verkehr zwischen zwei Knoten weiterleitet, die sich nicht direkt erreichen (Circuit Relay) |
| **Hole Punching** | Aufbau einer direkten Verbindung zwischen zwei Knoten hinter NAT, vermittelt über ein Relay |
| **DHT** | verteilte Hashtabelle (Kademlia), in der Knoten einander und die Verweise auf Fähigkeiten finden |
| **mDNS** | Erkennung im lokalen Netz ohne Konfiguration |
| **Peer-Cache** | die Peers, mit denen ein Knoten zuletzt verbunden war; ab dem zweiten Start der wichtigste Einstieg |
| **Einladung** | ein Link (`swarmainet invite`, `swarmainet join`) mit Adressen und auf Wunsch dem Netzschlüssel |
| **Startknoten, Bootstrap-Liste** | feste Einstiegsadressen mit Peer-ID |
| **DNS-Seed** (`dns_seeds`) | Einstiegsadressen in DNS-TXT-Einträgen; für das offene Netz `seed.ai-swarms.net` |
| **Tracker** | ein HTTPS-Adressbriefkasten, in dem Knoten ihre aktuellen Adressen hinterlegen und die anderer finden (`swarmainet tracker`) |
| **Peer-Austausch** (PEX) | Knoten erzählen einander von den Peers, mit denen sie verbunden sind, wie bei BitTorrent |

## 2. Mitgliedsnetze

| Begriff | Bedeutung |
|---|---|
| **Wurzelschlüssel** | der Schlüssel, aus dem die ID eines Mitgliedsnetzes abgeleitet ist; offline verwahrt, ernennt oder widerruft nur Aussteller |
| **Aussteller** (`issuer`) | Rolle, die Mitglieder und Helfer zulassen darf |
| **Mitglied** (`member`) | ein zugelassener Knoten, der vertraut ist und Aufträge geben und annehmen darf |
| **Helfer** (`helper`) | Rolle für Knoten, die das Netz tragen, ohne Aufträge lesen zu können |
| **Zertifikat** | eine signierte Aussage „Peer-ID X hat Rolle Y in Netz Z bis …“ |
| **Sperrliste** | eine signierte Liste je Aussteller mit den nicht mehr gültigen Zertifikaten; verbreitet sich in Sekunden |

## 3. Aufträge und Protokoll

| Begriff | Bedeutung |
|---|---|
| **Anfrage** (request) | was eine Anwendung an das Gateway schickt, z. B. eine Chat-Anfrage mit dem Modellnamen `swarmainet/<muster>` |
| **Auftrag, Teilauftrag** (task, subtask) | ein Auftrag ist die Bearbeitung einer Anfrage; er besteht aus Teilaufträgen, die je an einen Agenten gehen ([Protokoll](../../spec/de/protocol-v0.1.md) § 5) |
| **Auftraggeber** (requester) | der Knoten oder die Anwendung, die einen Auftrag erteilt |
| **Koordinator** (coordinator) | der Knoten, der einen Auftrag verteilt: heute der Knoten, dessen Gateway die Anfrage bekam, oder bei asynchronen Jobs ein vertrauter Peer |
| **Anbieter** (provider) | der Knoten, der einen Teilauftrag mit einem seiner Modelle ausführt |
| **Agent** | ein angebotenes Modell auf einem Knoten, bezeichnet durch `(peer_id, agent_id)` |
| **Backend** | der Inferenzserver hinter einem Agenten, mit OpenAI-kompatibler API (Ollama, llama.cpp, vLLM …) |
| **Modellfamilie** | die Herkunft eines Modells (z. B. `qwen`, `llama`); Ersteller und Prüfer kommen aus verschiedenen Familien |
| **Stärke** (`strength`) | die eigene Einschätzung eines Modells durch den Betreiber von 1 bis 10; nur der Startpunkt des Kompetenzprofils |
| **Fähigkeit** (skill) | ein Eintrag der Taxonomie, z. B. `general`, `code.python`, `reasoning.math`, `audio.transcribe` |
| **Fähigkeitsanzeige** (capability) | eine signierte Anzeige der Agenten, Fähigkeiten und freien Slots eines Knotens, 5 Minuten gültig |
| **Freigabeklasse** (privacy class) | wer einen Auftrag sehen darf: `local` (nur eigene Geräte), `trusted` (vertraute Peers), `reduced` (Fremde nur eine gekürzte, pseudonymisierte Fassung), `public` (alle) ([Freigabeklassen](../../spec/de/privacy-classes.md)) |
| **Pseudonymisierung** | bei `reduced` werden personenbezogene Daten (E-Mail, IBAN, Telefon, Namen) durch Platzhalter ersetzt, bevor der Auftrag den vertrauten Kreis verlässt |
| **Ressourcenmanager** (REM) | entscheidet, ob der Knoten fremde Arbeit übernimmt: Slots, Zeitfenster, GPU-Minuten, Energie, Temperatur, eigene Nutzung zuerst |
| **Slot** | ein Teilauftrag, der zugleich auf dem Knoten laufen darf (`max_parallel_jobs`) |
| **Quittung** (receipt) | ein von Koordinator und Anbieter signierter Beleg über einen Teilauftrag: wer, was, Status, Tokens; Grundlage des gegenseitigen Kredits ([Protokoll](../../spec/de/protocol-v0.1.md) § 4.4) |
| **Job** | ein asynchroner Auftrag mit Job-ID, dessen Ergebnis der Auftraggeber später abholt ([Kooperation](../../spec/de/cooperation.md) § 7) |
| **Lease, Epoche** | der Koordinator eines Jobs hält einen Lease, den er laufend verlängert; läuft er ab, übernimmt der Ersatzkoordinator und erhöht die Epoche, damit alte Teilaufträge abgelehnt werden |
| **Ersatzkoordinator, Prüfpunkt** | der vertraute Peer, der den Stand des Jobs (Prüfpunkt) bekommt und ihn nach einem Ausfall fortsetzt |

## 4. Rollen und Muster

| Begriff | Bedeutung |
|---|---|
| **Rolle** | was ein Modell in einem Auftrag tut; derselbe Knoten kann in verschiedenen Aufträgen verschiedene Rollen haben ([Konzept](concept.md#rollen-und-kooperationsmuster)) |
| **Ersteller** (Spezialist) | schreibt einen Entwurf oder löst einen Teilauftrag |
| **Prüfer** (verifier) | prüft ein Ergebnis und gibt ein Urteil ab (`ok` oder `issues`) |
| **Synthesizer** | führt Entwürfe zusammen oder überarbeitet einen Entwurf nach einer Prüfung |
| **Planer** | zerlegt einen Auftrag in einen Aufgabengraphen (`decompose`) |
| **Router** | entscheidet, ob eine Anfrage direkt oder im Schwarm beantwortet wird |
| **Muster** (pattern) | wie Modelle an einem Auftrag zusammenarbeiten: `single`, `draft_verify_synthesize`, `parallel`, `parallel_verify`, `cascade`, `decompose` ([Nutzung](usage.md)) |
| **Kaskade** (`cascade`) | erst ein günstiges Modell; nur wenn ein Prüfer Mängel findet, löst das beste andere Modell den Auftrag neu |
| **Aufgabengraph** (`decompose`) | der in Teilaufträge mit Abhängigkeiten zerlegte Auftrag; unabhängige Teile laufen parallel |
| **Rezept, Besetzung** | ein Rezept ist ein Muster samt Besetzung seiner Rollen; die Besetzung wählt den Agenten je Rolle ([Kooperation](../../spec/de/cooperation.md) § 3) |
| **Aufwand** | Zahl der Modelle und Prüfrunden, die ein Auftrag nutzt |

## 5. Kooperation und Kompetenz

| Begriff | Bedeutung |
|---|---|
| **Kompetenzprofil** | die eigene Bewertung jedes Agenten je Fähigkeit aus eigenen Beobachtungen ([Kooperation](../../spec/de/cooperation.md) § 2) |
| **Glicko-2, r, RD** | das Bewertungsverfahren des Profils: Wert `r` (Start 1500) und Unsicherheit `RD`; unsichere Agenten bekommen Chancen im Verhältnis zu ihrer Unsicherheit |
| **Signal** | eine Messung der Qualität eines Ergebnisses: Prüfung, exakte Lösung, Prüferurteil, Nutzerrückmeldung; objektive Signale zählen am meisten |
| **Bandit** (`cooperation.selection: bandit`) | wählt das Muster per Thompson Sampling: das günstigste, dessen erwartete Erfolgsquote den Sollwert der Aufgabenkategorie erreicht |
| **Aufgabenkategorie** | grobe Klasse für Bandit und Regler: `code`, `math`, `general` …, abgeleitet aus der Fähigkeit |
| **Regler, θ** | PI-Regler halten die Erfolgsquote am Sollwert, indem sie den Mindestaufwand setzen, und die Fehlerquote der Kaskade über deren Schwelle `θ` |
| **Kanarienaufgabe** | eine Aufgabe mit bekannter Lösung, die ein Knoten gelegentlich schickt, um einen Agenten zu prüfen; sie sieht aus wie ein gewöhnlicher Teilauftrag ([Kooperation](../../spec/de/cooperation.md) § 2.3) |
| **Neulingsphase** | solange ein Agent noch unsicher bewertet ist, bekommt er mehr Kanarien |
| **Kanarien-Pool, Generator** | ein Generator erzeugt bei jeder Nutzung eine frische Aufgabe samt Lösung; signierte Sammlungen von Generatoren lassen sich teilen ([Kanarien-Pool](../../spec/de/benchmark-pool.md)) |

## 6. Prüfungen und Sandbox

| Begriff | Bedeutung |
|---|---|
| **Code-Prüfung** (`swarmainet.checks`) | verdeckte Paare aus Eingabe und Ausgabe, die eine Anfrage ihrem Koordinator mitgibt; jeder Entwurf wird damit geprüft, und das Ergebnis geht ins Profil ([Kooperation](../../spec/de/cooperation.md) § 2.5) |
| **Sandbox** | führt fremden Code ohne Netz- und Dateizugriff aus, mit Grenzen für Zeit, Speicher und Ausgabe; heute mit `bwrap` unter Linux ([Sandbox](../../spec/de/sandbox.md)) |
| **Harness** | das feste Skript, das den Code mit den Testeingaben aufruft; das Urteil entsteht außerhalb der Sandbox |

## 7. Kredit und Anreize

| Begriff | Bedeutung |
|---|---|
| **Gegenseitiger Kredit** | jeder Knoten führt ein Konto je Peer und bedient Fremde nur so weit, wie sie etwas zurückgegeben haben; ohne Währung und ohne globalen Kontostand ([Kredit](../../spec/de/credit.md)) |
| **Einheit** (unit) | das Maß der Arbeit in einer Quittung: 1000 erzeugte Tokens, gelesene zählen ein Viertel; fehlgeschlagene Arbeit zählt nicht |
| **Konto, Stand** (account, balance) | vom Peer erhaltene minus für ihn geleistete Einheiten; negativ heißt, der Peer hat mehr genommen als gegeben |
| **Verblassen** (`half_life_d`) | alte Arbeit verliert nach 90 Tagen die Hälfte ihres Werts |
| **Kreditgrenze** | wie weit der Stand eines Peers unter null fallen darf: Neulingskredit plus das Doppelte dessen, was der Peer geleistet hat (`growth`), höchstens `max_units` |
| **Neulingskredit** (`newcomer_units`) | der kleine Kredit, den jeder unbekannte Peer bekommt (20 Einheiten) |
| **Unchoking** | ein kleiner Anteil der fremden Slots für Peers jenseits ihrer Grenze, damit Neulinge zeigen können, was sie können |
| **Ausgenommen** (exempt) | Peers, die die Kreditgrenze nie trifft: vertraute Peers, private Netze, Mitglieder (außer bei `credit.members`) |
| **Verrechnung** (clearing) | Ausgleich von Schulden entlang eines Kreises einander vertrauender Peers (spätere Stufe) |

## 8. Bedrohungen

| Begriff | Bedeutung |
|---|---|
| **Trittbrettfahrer** | ein Knoten, der nur anfragt und nie etwas anbietet |
| **Sybil** | ein Angreifer, der viele Identitäten anlegt, z. B. um immer wieder Neulingskredit zu bekommen ([Bedrohungsmodell](../../spec/de/threat-model.md)) |
