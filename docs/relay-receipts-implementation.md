# Relay-Quittungen (Phase 4, Stufe 3) – Implementierung

## Status: ✅ Umgesetzt und abgesichert

Die Relay-Quittungen für den gegenseitigen Kredit ([spec/credit.md](../spec/credit.md) § 6.2) wurden implementiert und gegen die im Review identifizierten Schwachstellen abgesichert.

## Was wurde implementiert

### 1. Protokoll-Erweiterung
- Neues Protokoll: `/swarmainet/relay-receipt/0.1`
- Nachrichtentyp: `TASK_RECEIPT` mit festem `task_id: "relay"`
- Felder in der Quittung ([spec/protocol-v0.1.md](../spec/protocol-v0.1.md) § 4.4):
  - `kind: "relay"` – **maßgeblich** für eine Relay-Quittung, nicht die `task_id`
  - `task_id`: `"relay"`
  - `subtask_id`: `<netz>/<startzeit>` (RFC 3339 Nano)
  - `coordinator`: Client (der die Reservierung hält)
  - `provider`: Relay (das den Platz bereitstellt)
  - `relay_seconds`, `circuits` statt Tokens; `status: "ok"`
  - Keine Tokens und kein Digest
- Quittungen ohne `kind` werden wie bisher signiert: Ältere Knoten prüfen
  Auftragsquittungen unverändert weiter, und eine fremde Auftragsquittung mit
  gesetztem `task_id: "relay"` bleibt eine Auftragsquittung.

### 2. Client-Seite (relay_receipt.go)
- `relayAccount`: zählt Reservierungszeit und vermittelte Verbindungen pro
  Relay; Zeitraum beginnt mit der Reservierung (`begin()` in relay.go), eine
  Unterbrechung setzt ihn zurück
- `draft()/markPending()/commit()`: eine Quittung ist erst mit der
  Gegenzeichnung abgerechnet; schlägt sie fehl, bleibt die Zeit für den
  nächsten Versuch erhalten
- `sendRelayReceipt()`: schickt die Quittung, prüft die Antwort streng
  (Antwort des Relays signiert, beidseitig gültige Quittung, Felder stimmen
  mit der eigenen überein) und **speichert die gegengezeichnete Quittung
  selbst** – ohne das hätte nur das Relay Kredit (Review-Punkt: asymmetrischer
  Kredit)
- `relayReceiptLoop()`: stündlich und beim Aufgeben des Platzes
  (`closeRelayReceiptsOnce()` in `Close()`, vor dem Trennen der Verbindung)
- Nur im offenen Netz, und nur, wenn der Knoten selbst kein Relay anbietet

### 3. Relay-Seite (relay_receipt.go)
- `handleRelayReceipt()`: Empfang und Prüfung der Quittung
- **Maßgeblich ist `kind`**: `task_id` allein wird nicht geglaubt (Review-
  Punkt: Umgehung mit `task_id: "relay"` auf echten Aufträgen)
- **Umfassende Plausibilitätsprüfung**:
  - Absender = `coordinator`, `provider` = dieses Relay, Netz aus `subtask_id`
  - `relay_seconds` > 0 und höchstens zwei Stunden
  - `finished_at` nicht in der Zukunft, nicht vor dem Beginn
  - Beginn des Zeitraums in der eigenen Dienstzeit für diesen Kunden
    (`servedRelayFor`, gezählt vom Hop-Beobachter) – ohne je geleisteten
    Dienst wird nicht gegengezeichnet
  - Keine Tokens, kein Digest, `status: "ok"`
- Gegenzeichnung, Speicherung im Quittungsspeicher, strukturierte Fehlerantwort
- Ratenlimit von 10 Quittungen je Fenster und Peer; bei Überschreitung
  **Antwort mit Grund, dann reguläres Schließen des Streams** – kein Reset vor
  dem Schreiben (Review-Punkt: offene Streams nach dem Limit)

### 4. Zählung der vermittelten Verbindungen (relay_observe.go)
- libp2p bietet keinen Hook für Reservierungen und Vermittlungen; ein eigener
  Handler auf dem Hop-Protokoll liest die erste Nachricht der Anfrage mit
  (`RESERVE`: Beginn der Dienstzeit, `CONNECT`: Zielkunde zählt) und spielt
  sie dem eigentlichen Relay-Dienst unverändert vor (`replayedStream`)
- Der Beobachter sitzt nur auf dem Dienst, wenn Quittungen laufen
  (`opts.Receipts != nil`); ohne ihn bleibt circuitv2 unverbunden
- Die Vermittlung zählt dem Kunden, der den Platz hatte (bei zwei eigenen
  Kunden dem Ziel); `servedAccountOf` führt die Konten der Kunden, das eigene
  Konto des Relays kommt nie in Betracht

### 5. Integration
- `Node`: `relayAccounts`, `relayServed`, `relayLastSeen`, `relayReceiptLimit`
- Handler registriert in `New()` für offene Netze
- Relay-Accounts entstehen bei der Reservierung (relay.go) **und** beim
  Beobachten der Hop-Anfrage (relay_observe.go), damit beide Seiten dieselbe
  Dienstzeit zählen

### 6. Einheiten und Speicher (credit.go, receipt.go)
- `Units()` erkennt Relay-Quittungen **am Feld `kind`**:
  `relay_seconds/86400 + 0.01·circuits`
- Speicher-Schlüssel für Relay-Quittungen:
  `task_id/subtask_id/provider/coordinator/seq` – die zweistufige
  Fortschrittsnummer `seq` gehört **nicht** zur Signatur (sonst wäre die
  Antwort des Relays nicht mehr überprüfbar) und hält die Schlüssel
  auseinander, wenn zwei Kunden in derselben Sekunde denselben Zeitraum
  quittieren (idempotent für die Wiederholung, eindeutig für die nächste)

## Tests

`internal/p2p/relay_receipt_test.go` deckt ab: beidseitiges Speichern,
Kredit in beide Richtungen, Einheiten, Validierung (13 Unterfälle),
Umgehung mit `task_id: "relay"`, ohne Reservierung, zwei Kunden in derselben
Sekunde, Zeiten, Fehlschlag behält die Zeit, Lücke zählt nicht, Antwort des
Relays wird geprüft, Beginn des Zeitraums, Höchstwert zwei Stunden,
Ratenlimit. Zusätzlich die Probe-Tests `zz_probe_test.go` und
`zz_probe2_test.go` aus dem Review. Alle bestehenden Tests laufen weiter.

## Behobene Schwachstellen aus dem Review

1. **Kredit-Umgehung mit `task_id: "relay"`** ✅ – maßgeblich ist `kind`;
   eine fremde Auftragsquittung wird nie als Relay-Quittung gegengezeichnet,
   und ohne je geleisteten Dienst (Reservierung/Vermittlung) zeichnet das
   Relay nicht gegen.
2. **Vorab gegengezeichnete Null-Quittungen** ✅ – Gegenzeichnung nur bei
   plausibler Dauer, plausiblem Abschluss und eigener Dienstzeit zum
   genannten Beginn.
3. **Einheiten-Berechnung** ✅ – `Units()` rechnet nach `kind`, nicht nach
   Tokens; `relay_seconds` und `circuits` zählen.
4. **Asymmetrischer Kredit** ✅ – der Client speichert die gegengezeichnete
   Quittung selbst; das Konto des Relays beim Client steigt.
5. **Offene Streams nach dem Ratenlimit** ✅ – Fehlerantwort wird geschrieben,
   der Stream danach regulär geschlossen; kein Reset vor dem Schreiben.
6. **Schlüssel-Kollision** ✅ – `coordinator` und `seq` im Speicherschlüssel.

## Bekannte Einschränkungen

1. **Keine verweigerte Verlängerung**: spec/credit.md § 6.2 Regel 5 (Relay
   darf die Verlängerung verweigern, wenn ein Client über zwei Stunden nicht
   quittiert) ist noch nicht umgesetzt.
2. **Kein Konfigurationsintervall**: Intervall und Höchstwert sind fest
   (stündlich, zwei Stunden).

## Verwendung

Die Relay-Quittungen laufen automatisch im Hintergrund, sobald:
- der Knoten ein offenes Netz nutzt,
- der Knoten eine Relay-Reservierung hält,
- der Knoten selbst kein Relay anbietet.

## Dateien

- `internal/p2p/relay_receipt.go`: Konten, Client und Relay
- `internal/p2p/relay_observe.go`: Hop-Beobachter für Zeit und Verbindungen
- `internal/p2p/relay_receipt_test.go`, `zz_probe_test.go`, `zz_probe2_test.go`: Tests
- `internal/p2p/node.go`: Integration in `New()` und `Close()`
- `internal/p2p/relay.go`: Konto bei der Reservierung
- `internal/credit/credit.go`: Einheiten-Berechnung
- `internal/receipt/receipt.go`: Felder `kind`/`relay_seconds`/`circuits`, `seq`, Schlüssel
- `internal/protocol/envelope.go`: Protokoll `/swarmainet/relay-receipt/0.1`
