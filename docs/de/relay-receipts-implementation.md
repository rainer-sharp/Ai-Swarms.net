# Relay-Quittungen (Phase 4, Stufe 3) – Implementierung

Wie die Relay-Quittungen des gegenseitigen Kredits ([Kredit](../../spec/de/credit.md) § 6.2, [Protokoll](../../spec/de/protocol-v0.1.md) § 4.4) gebaut sind. Getestet in einem Prozess mit echten Reservierungen und vorgestellter Uhr; **noch nicht getestet** auf Hardware und über mehrere Stunden echter Zeit.

Sie laufen im offenen Netz von selbst: Ein Knoten mit Relay-Platz quittiert, ein Knoten, der vermittelt (`relay_service: true` oder `auto`, sobald er öffentlich erreichbar ist), zeichnet gegen. In privaten und Mitgliedsnetzen gibt es keine.

## Client (`internal/p2p/relay_receipt.go`)

- `relayAccount` zählt die Zeit eines ununterbrochenen Platzes. Eine Verlängerung lässt die Zählung laufen; eine Trennung beendet Platz und Konto, weil auch circuitv2 die Reservierung dann löscht.
- Etwa stündlich und beim Beenden des Knotens schickt der Client eine Quittung über die noch nicht quittierte Zeit, je Quittung höchstens zwei Stunden.
- Ohne Antwort bleibt die Quittung offen und wird **unverändert** wiederholt. Hatte das Relay sie gebucht und nur die Antwort ging verloren, erkennt es sie wieder, und beide Seiten buchen dasselbe.
- Lehnt das Relay ab, verfällt die Zeit dieser Quittung, und die Zählung beginnt neu. Das Relay kennt den Zeitraum nicht, etwa nach einem Neustart, und jede Wiederholung scheiterte genauso.
- Von der Antwort zählt nur die Signatur des Relays, und nur unter der eigenen Quittung.

## Relay (`relay_receipt.go`, `relay_observe.go`)

- circuitv2 meldet nicht, wem es einen Platz gab. Eine Hülle um den Host (`hopObserver`) fängt den Handler des Hop-Protokolls ab und liest je Stream die erste Anfrage und die erste Antwort mit. Gezählt wird nur, was der Dienst erteilt hat; vermittelte Daten werden nicht behalten.
- `relayClient` hält fest, was das Relay über einen Client beobachtet hat: Beginn und Ende des Platzes, bis wann quittiert ist, die letzte Quittung, vermittelte Verbindungen. Höchstens 1024 Clients; der, dessen Platz am längsten vorbei ist, weicht.
- Es zeichnet nur gegen, wenn Absender, Relay, Netz, Dauer und Zeitraum passen, der Zeitraum im beobachteten Platz liegt (5 Minuten Spielraum für Uhren), nicht vor dem Ende des zuletzt quittierten beginnt und nicht mehr Verbindungen nennt, als vermittelt wurden.
- Höchstens 10 Quittungen je Minute und Peer. Jede Ablehnung nennt ihren Grund.

## Quittungen und Kredit

- Maßgeblich ist `kind: "relay"`, nicht die frei gewählte `task_id`. Ein Anbieter lehnt Auftragsquittungen mit `kind`, `relay_seconds` oder `circuits` ab (`receiptMatches` in `task.go`); sonst könnte ein Koordinator Arbeit als Relay-Zeit buchen lassen.
- Einheiten: `relay_seconds / 86400 + 0,01 · circuits` (`credit.Units`).
- Im Speicher haben Relay-Quittungen einen eigenen Schlüsselbereich, zu dem der Client gehört.

## Einschränkungen

1. Der Client zählt vermittelte Verbindungen noch nicht und sendet `circuits` als 0; gutgeschrieben wird vorerst nur die Zeit.
2. Die verweigerte Verlängerung (Regel 5, KANN) ist nicht umgesetzt. Eine erste Fassung sperrte ehrliche Clients dauerhaft aus: ohne Platz keine Quittung, ohne Quittung kein Platz.
3. Reißt die Verbindung ab, geht dem Relay die Zeit seit der letzten Quittung verloren (meist unter einer Stunde).
4. Weichen die Uhren von Client und Relay um mehr als 5 Minuten ab, lehnt das Relay ab.
5. Takt und Höchstdauer sind fest.
