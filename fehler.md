# Relay-Quittungen: Fehler und Plan zur Behebung

Stand 25.12.2026: **Punkte 1–12 umgesetzt**, offen ist nur der Hardwaretest (unten).
Regel 5 (verweigerte Verlängerung) ist wie empfohlen weggelassen und in der Spezifikation als offen vermerkt.
Der Branch `Relay_Phase4` wird erst übernommen, wenn genügend offene Seeds zur Verfügung stehen.
Hinweis: Der Commit `98227ea` allein enthält noch die `kind`-Umgehung.

## Schritt 1: Kritisch, in dieser Reihenfolge
- [x] **1. Keine echte Reservierung wird gezählt.** `respStatus()` in `relay_observe.go` liest die Längenangabe (Varint) falsch und erkennt „OK“ nie. Folge: Das Relay lehnt jede echte Quittung ab. Lösung: `binary.Uvarint` oder den Delimited-Reader von libp2p verwenden.
- [x] **2. Regel 5 sperrt ehrliche Clients dauerhaft aus.** Betroffen: Rückkehr nach über 2 Stunden Pause oder eine ausgefallene Quittung. Ohne Platz schickt der Client keine Quittung, ohne Quittung bekommt er keinen Platz. Heute verdeckt Fehler 1 das; **nie 1 ohne 2 ausliefern.** Lösung: nur unquittierte Zeit einer laufenden Reservierung zählen, nach Ablauf oder Trennung neu beginnen. Alternativ Regel 5 (KANN) vorerst weglassen; das empfehle ich.
- [x] **3. Das Relay behält alle vermittelten Daten im Speicher.** `replayedStream.Write` sammelt jedes Byte: 6 MiB vermittelt, 6,5 MiB mehr Heap, dazu ein Data Race. Lösung: nur die erste Antwort mitschreiben, dann aufhören, mit Mutex.

## Schritt 2: Falsche Buchungen
- [x] **4. Verlorene Antwort.** Nach einer 2-Stunden-Quittung hängt der Client endlos fest („zeitraum schon quittiert“). Nach einer 1-Stunden-Quittung buchte das Relay 2 h, der Client 3 h. Lösung: Wiederholung mit unverändertem Beginn und Ende; das Relay schickt die gespeicherte Quittung erneut.
- [x] **5. Relay-Neustart.** Verbindet sich der Client sofort wieder, wiederholt er endlos einen Zeitraum, den das Relay nicht mehr kennt. Lösung: bei endgültiger Ablehnung den Zeitraum verwerfen und neu beginnen.
- [x] **6. Überlappung.** 70 Minuten Dienst ergaben 300 quittierte Minuten. Lösung: Der Beginn darf nicht vor dem Ende der letzten Quittung liegen.
- [x] **7. Lücke zählt mit.** `begin()` setzt nach einem Fehlschlag auf `lastClaimed` zurück (10 Stunden im Test). Lösung: immer bei jetzt beginnen.

## Schritt 3: Stabilität
- [x] **8. Data Race im Modus `auto`.** `ensureAutoRelay` schreibt `n.relay`, `RelayService()` und andere lesen ohne Sperre. Lösung: atomarer Zeiger oder gemeinsamer Mutex.
- [x] **9. `relayKnows` wächst unbegrenzt** (5000 Einträge im Test), `relayAcked` hat laut Code ebenfalls keine Grenze. Lösung: ein begrenzter Datensatz je Kunde statt vier Tabellen.

## Schritt 4: Tests und Doku
- [x] **10. Tests ohne Abkürzung.** `ageRelayService` trägt die Dienstzeit künstlich ein und verdeckte so Fehler 1. Mindestens ein Test muss Reservierung, Zählung und Quittung echt durchlaufen; Regel 5 über `sendRelayReceipts` prüfen, nicht direkt.
- [x] **11. Doku berichtigen (EN und DE).** CHANGELOG, Status und `credit.md` melden Stufe 3 als umgesetzt; `circuits` wird aber immer als 0 gesendet.
- [x] **12. Aufräumen.** `zz_probe*_test.go` übernehmen oder entfernen. Optional: Hülle um den Host statt nachgestellter Protokollverhandlung, `seq` streichen.

## Bestätigt behoben
- Umgehung über `kind` und `task_id`, Zeitverlust bei Verlängerung, erfundene Verbindungszahlen, Beobachter in privaten Netzen.

## Abnahme
- [x] Ganze Suite grün, `internal/p2p` mit `-race`; die Prüffälle 40–50 stecken in `relay_receipt_test.go`.
- [ ] Danach Hardwaretest über mehrere Stunden mit Trennung, Client-Pause und Relay-Neustart (bisher nicht getestet).
