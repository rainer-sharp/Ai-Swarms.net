# Glossar

[English](../glossary.md) · **Deutsch**

Begriffe aus Dokumentation und Spezifikation, nach Themen geordnet. Konfigurationsschlüssel und API-Namen stehen in `Code`; wo Code und Protokoll einen englischen Namen verwenden, steht er in Klammern. Einzelheiten in den verlinkten Dokumenten.

## 1. Netz und Verbindungen

| Begriff | Bedeutung |
|---|---|
| **Knoten** (node) | ein laufendes `swarmainet`-Programm: Gateway, Orchestrator, Ressourcenmanager und je Netz ein libp2p-Host. Er kann Modelle anbieten, Modelle anderer nutzen oder nur das Netz tragen (Helferknoten) |
| **Peer** | ein anderer Knoten, vom eigenen aus gesehen |
| **Peer-ID** | die aus dem Ed25519-Schlüssel abgeleitete Identität eines Knotens. Mit einem eigenen Schlüssel je Netz können Peers die Identitäten nicht durch einen Vergleich der Peer-IDs verknüpfen ([P2P-Schicht](../../spec/de/p2p-layer.md) § 9) |
| **Netz-ID** (`network_id`) | Name eines Netzes, z. B. `swarmainet` für das offene Netz, `p-…` für ein privates, `m-…` für ein Mitgliedsnetz; kein Geheimnis |
| **PSK** (*Pre-Shared Key*) | gemeinsamer geheimer Schlüssel für den Zugang zu einem privaten Netz. Um einen Teilnehmer auszuschließen, brauchen die übrigen Teilnehmer einen neuen Schlüssel ([Netzarten](networks.md)) |
| **Privates Netz** | eigene Geräte oder ein geschlossener Kreis mit gemeinsamem Schlüssel (**PSK**); jeder Teilnehmer ist vertraut ([Netzarten](networks.md)) |
| **Mitgliedsnetz** (Gruppennetz) | ein Gruppennetz mit Zertifikat je Knoten, Rollen und Widerruf einzelner (§ 2; [Mitgliedsnetze](../../spec/de/membership.md)) |
| **Offenes Netz** | das öffentliche Netz `swarmainet`. Mit aktiviertem `accept_public_tasks` kann ein Anbieter von fremden Peers `public`-Aufträge und minimierte, pseudonymisierte `reduced`-Teilaufträge annehmen ([Freigabeklassen](../../spec/de/privacy-classes.md)) |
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
| **Multiaddr** | strukturiertes Adressformat für Peers in Einladungen und Bootstrap-Listen. Eine Multiaddr kann IP-Adresse oder DNS-Namen, Transportprotokoll, Port und Peer-ID enthalten ([P2P-Schicht](../../spec/de/p2p-layer.md) § 2) |
| **Startknoten, Bootstrap-Liste** | feste Einstiegsadressen mit Peer-ID |
| **DNS-Seed** (`dns_seeds`) | Einstiegsadressen in DNS-TXT-Einträgen; für das offene Netz `seed.ai-swarms.net` |
| **Tracker** | ein HTTPS-Adressbriefkasten, in dem Knoten ihre aktuellen Adressen hinterlegen und die anderer finden (`swarmainet tracker`) |
| **Peer-Austausch** (PEX) | Knoten erzählen einander von den Peers, mit denen sie verbunden sind, wie bei BitTorrent |

## 2. Mitgliedsnetze

| Begriff | Bedeutung |
|---|---|
| **Wurzelschlüssel** | der Schlüssel, aus dem die ID eines Mitgliedsnetzes abgeleitet wird. Er soll offline bleiben. Mit ihm lassen sich Aussteller ernennen und widerrufen. Kleine Gruppen können damit Knotenzertifikate direkt ausstellen ([Mitgliedsnetze](../../spec/de/membership.md) §§ 2–3) |
| **Aussteller** (`issuer`) | Rolle, die Mitglieder und Helfer zulassen darf |
| **Mitglied** (`member`) | ein zugelassener Knoten, der vertraut ist und Aufträge geben und annehmen darf |
| **Helfer** (`helper`) | Rolle für Knoten, die das Netz tragen, ohne Aufträge lesen zu können |
| **Zertifikat** | eine signierte Aussage „Peer-ID X hat Rolle Y in Netz Z bis …“ |
| **Sperrliste** | eine vom Aussteller oder von der Wurzel signierte Liste gesperrter Peer-IDs. Sind alle Knoten online, verbreitet sie sich in Sekunden ([Mitgliedsnetze](../../spec/de/membership.md) § 7) |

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
| **Stärke** (`strength`, `strengths`) | die eigene Einschätzung eines Modells durch den Betreiber von 1 bis 10, allgemein und je Fähigkeit oder Bereich; nur der Startpunkt des Kompetenzprofils |
| **Fähigkeit** (skill) | ein Eintrag der Taxonomie, z. B. `general`, `code.python`, `code.csharp`, `reasoning.math`, `domain.finance`, `audio.transcribe` |
| **Modalität** (modality) | Art der Eingabe, die ein Agent verarbeiten kann, etwa Text oder Bilder. Ein Agent mit `vision: true` meldet die Modalität `image` ([Protokoll](../../spec/de/protocol-v0.1.md) § 4.2) |
| **Fähigkeitsanzeige** (capability) | eine signierte Anzeige der Agenten, Fähigkeiten und freien Slots eines Knotens, 5 Minuten gültig |
| **Freigabeklasse** (privacy class) | wer einen Auftrag sehen darf: `local` (nur Agenten auf dem anfragenden Knoten), `trusted` (eigene und vertraute Agenten), `reduced` (fremde Agenten sehen nur einen minimierten, pseudonymisierten Teilauftrag), `public` (jeder Peer darf ihn sehen) ([Freigabeklassen](../../spec/de/privacy-classes.md)) |
| **Minimierung** (minimisation) | bei `reduced` formuliert ein lokales oder vertrautes Modell die Anfrage als eigenständige Aufgabe mit den Informationen, die der fremde Agent dafür braucht ([Freigabeklassen](../../spec/de/privacy-classes.md), Regel 9) |
| **Pseudonymisierung** | bei `reduced` ersetzt der Koordinator erkannte personenbezogene Daten durch Platzhalter, bevor er einen Teilauftrag an einen fremden Agenten sendet. In der Antwort setzt er die Originale wieder ein. Die modellgestützte Erkennung kann personenbezogene Daten übersehen ([Freigabeklassen](../../spec/de/privacy-classes.md), Regel 9) |
| **Werkzeugaufruf** (Function Calling) | strukturierte Aufforderung eines Modells an die Client-Anwendung, ein Werkzeug auszuführen und das Ergebnis zurückzugeben. `tools: true` kennzeichnet Modelle, die Werkzeugaufrufe unterstützen. `allowed_tools` legt fest, welche Werkzeuge die Modelle eines Netzes sehen dürfen ([Nutzung](usage.md#coding-agenten-und-werkzeuge)) |
| **Ressourcenmanager** (REM) | entscheidet, ob der Knoten fremde Arbeit übernimmt: Slots, Zeitfenster, GPU-Minuten, Energie, Temperatur, eigene Nutzung zuerst |
| **Slot** | ein Teilauftrag, der zugleich auf dem Knoten laufen darf (`max_parallel_jobs`) |
| **Quittung** (receipt) | ein von Koordinator und Anbieter signierter Beleg über einen Teilauftrag: wer, was, Status, Tokens; Grundlage des gegenseitigen Kredits ([Protokoll](../../spec/de/protocol-v0.1.md) § 4.4) |
| **Job** | ein asynchroner Auftrag mit Job-ID, dessen Ergebnis der Auftraggeber später abholt ([Kooperation](../../spec/de/cooperation.md) § 7) |
| **Lease, Epoche** | der Lease gibt dem Koordinator ein verlängerbares Zeitfenster, in dem er den Job ausführt. Läuft er ab und übernimmt ein Ersatzkoordinator, erhöht dieser die Epoche. Ein Anbieter weist Teilaufträge älterer Epochen ab, sobald er eine neuere Epoche gesehen hat ([Kooperation](../../spec/de/cooperation.md) § 7.4) |
| **Ersatzkoordinator, Prüfpunkt** | ein vertrauter Peer, der auf Wunsch für einen Job ausgewählt wird. Er erhält einen Prüfpunkt mit dem Auftrag im Klartext und bei `decompose` auch mit dem Plan und den fertigen Teilergebnissen. Nach der Übernahme setzt er `decompose` am Prüfpunkt fort und startet andere Muster neu ([Kooperation](../../spec/de/cooperation.md) § 7.4) |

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
| **Verblassen** (`half_life_d`) | alte Arbeit verliert nach der eingestellten Zahl von Tagen die Hälfte ihres Werts (Standard: 90 Tage) |
| **Kreditgrenze** | wie weit der Kontostand eines Peers unter null fallen darf: Neulingskredit plus die bisherige Leistung des Peers multipliziert mit `growth` (Standard: 2), insgesamt höchstens `max_units` |
| **Neulingskredit** (`newcomer_units`) | der Vorschuss eines Peers, der schon Arbeit geleistet hat: seine Grenze liegt so viel über seiner Leistung multipliziert mit `growth` (Standard: 20 Einheiten). Ein Peer, der noch nichts geleistet hat, bekommt Arbeit nur über Unchoking |
| **Unchoking** | ein Zeitbudget (Standard 10 % der Slot-Zeit), das sich alle Peers teilen, die noch nichts geleistet haben oder jenseits ihrer Grenze sind, damit Neulinge zeigen können, was sie können, und neue Identitäten nichts bringen |
| **Bonus** | ein lokaler Faktor auf die Einheiten einer Quittung, gesetzt vom Knoten, der die Arbeit bekommen hat: × 1,5 für ein geprüftes Ergebnis, eine seltene Fähigkeit oder ein bestätigtes Prüferurteil, × 0,5 für eine gescheiterte Prüfung, zusammen × 0,5 bis × 2 ([Kredit](../../spec/de/credit.md) § 6.1) |
| **Ausgenommen** (exempt) | Peers, die die Kreditgrenze nie trifft: vertraute Peers, private Netze, Mitglieder (außer bei `credit.members`) |
| **Verrechnung** (clearing) | Ausgleich von Schulden entlang eines Kreises einander vertrauender Peers (spätere Stufe) |

## 8. Bedrohungen

| Begriff | Bedeutung |
|---|---|
| **Trittbrettfahrer** | ein Knoten, der nur anfragt und nie etwas anbietet |
| **Sybil** | ein Angreifer, der viele Identitäten anlegt, z. B. um immer wieder als Neuling behandelt zu werden ([Bedrohungsmodell](../../spec/de/threat-model.md)) |
