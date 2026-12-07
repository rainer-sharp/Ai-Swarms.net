# Gegenseitiger Kredit (Phase 4)

[English](../credit.md) · **Deutsch**

Stand: **Entwurf**, Stufen 1 und 2 umgesetzt (Konten und Anzeige; Zulassung mit Kreditgrenze und Unchoking, standardmäßig an). Macht die Anreize des [Konzepts](../../docs/de/concept.md#vertrauen-anreize-und-sybil-schutz) konkret: Jeder Knoten führt ein Konto je Peer und bedient fremde Peers nur so weit, wie sie etwas zurückgegeben haben, ohne Währung, ohne globalen Kontostand und ohne zentrale Stelle.

Heute bedient ein Anbieter mit `accept_public_tasks` jeden fremden Peer im Rahmen seiner Ressourcengrenzen (Slots, Zeitfenster, GPU-Minuten). Wer nur anfragt und nie anbietet, kostet die anderen unbegrenzt Rechenzeit, und neue Identitäten kosten nichts ([Bedrohungsmodell](threat-model.md): Trittbrettfahrer, Sybil). Die Daten für eine Verrechnung gibt es schon: Seit Phase 1 erzeugt jeder Teilauftrag eine von Koordinator und Anbieter signierte Quittung (`internal/receipt`), und `GET /api/status` zeigt geleistete und empfangene Arbeit je Peer.

**Ziele**

1. Ein fremder Peer, der nur nimmt, bekommt nur einen kleinen, begrenzten Teil der Kapazität eines Anbieters.
2. Wer beiträgt, bekommt mehr zurück, von denselben Peers, ohne dass jemand einem Dritten vertrauen muss.
3. Neulinge können anfangen: ein kleiner Kredit und ein Anteil der Kapazität für Fremde.
4. Kein globaler Zustand: Jeder Knoten berechnet seine Konten aus seinen eigenen Quittungen und entscheidet allein.
5. Eigene und vertraute Geräte werden nicht beschränkt; Konten werden dort nur zur Anzeige geführt.

**Nicht-Ziele:** eine Währung oder ein Token, Preise, Zahlungen zwischen Menschen; eine globale Rangliste der Knoten; Durchsetzung über das Ablehnen von Arbeit hinaus.

## 1. Begriffe

| Begriff | Bedeutung |
|---|---|
| **Einheit** | das Maß für Arbeit in einer Quittung (§ 2) |
| **Konto** | der Stand eines Peers bei einem Knoten: vom Peer geleistete minus von ihm empfangene Einheiten (§ 3) |
| **Kreditgrenze** | wie weit der Stand eines Peers bei mir unter null fallen darf, bevor ich weitere Arbeit ablehne (§ 4) |
| **Unchoking** | Peers ohne Kredit (Fremde und Peers jenseits ihrer Grenze) trotzdem bedienen, aus einem gemeinsamen Zeitbudget (§ 5) |
| **Verrechnung** | Ausgleich von Ständen entlang eines Kreises von Peers, die einander vertrauen (§ 7) |

## 2. Einheiten

Eine Einheit wird aus dem berechnet, was beide Seiten in der Quittung signiert haben; sonst zählt nichts.

- **Grundlage:** `einheiten = (completion_tokens + prompt_tokens / 4) / 1000`. Tokens zu erzeugen kostet mehr, als sie zu lesen; der Faktor ¼ ist ein grober Mittelwert über lokale Modelle und für alle gleich.
- **Nur erfolgreiche Arbeit:** Quittungen mit Status `failed` zählen null.
- **Keine Gewichtung nach Modellgröße** in der ersten Fassung: Der Koordinator kann nicht prüfen, welches Modell wirklich geantwortet hat. Einen Anbieter, der ein kleines Modell als großes ausgibt, erkennt das Kompetenzprofil, nicht das Konto.
- **Plausibilität:** Der Koordinator schreibt die Quittung und signiert zuerst ([Protokoll](protocol-v0.1.md) § 4.4). Die vom Anbieter gemeldeten Tokenzahlen übernimmt er nur bis zu Obergrenzen, die beide Seiten aus dem Teilauftrag berechnen können: `completion_tokens` höchstens das `max_tokens` des Teilauftrags (nicht bei Abschriften, die eine eigene Grenze haben), `prompt_tokens` höchstens die Bytes des Teilauftrags als JSON plus 1024. Darüber schreibt er die Grenze; der Anbieter zeichnet die gemeldeten oder die gekappten Zahlen gegen. Die Länge des Ergebnisses taugt nicht als Grenze: Die Denkphase eines denkenden Modells, die zu `completion_tokens` zählt, sieht der Koordinator meist nicht.

Boni (§ 6) vervielfachen Einheiten; sie sind lokale Entscheidungen des Knotens, der die Arbeit bekommt, und werden vom Anbieter nicht signiert.

## 3. Konten

Jeder Knoten berechnet seine Konten aus seinem eigenen Quittungsspeicher:

```
stand(ich, P) = von P empfangene Einheiten  −  an P geleistete Einheiten   (+ Boni, die ich P gewährt habe)
```

- *Geleistet:* Quittungen, in denen ich Anbieter und P Koordinator war. *Empfangen:* Quittungen, in denen P Anbieter und ich Koordinator war. Ein negativer Stand heißt, dass P von mir mehr bekommen als gegeben hat.
- Das Konto gehört zur **Identität** (Peer-ID), nicht zum Netz. Ein Knoten, der mit eigenem Schlüssel je Netz an mehreren Netzen teilnimmt (P2P-Schicht § 9), hat dort getrennte Konten; das ist gewollt, damit sich offene und private Teilnahme nicht verknüpfen lassen.
- Alte Arbeit verblasst: Eine Einheit verliert nach `credit.half_life_d` Tagen (Standard 90) die Hälfte ihres Werts, damit ein Peer nicht ewig von frühen Beiträgen lebt und der Speicher nicht alles behalten muss.
- Quittungen liegen nur lokal (`receipts.jsonl`); Konten werden nie veröffentlicht.

## 4. Kreditgrenze und Zulassung

Fragt ein fremder Peer P nach Arbeit, prüft der Anbieter vor dem Ressourcenmanager (REM):

```
zulassen, wenn  geleistet_von(P) > 0  und  stand(ich, P) > −grenze(P)
sonst nur über Unchoking (§ 5)
grenze(P) = min(credit.max_units, credit.newcomer_units + credit.growth · geleistet_von(P))
```

`geleistet_von(P)` sind die Einheiten, die P für mich erbracht hat (verblasst wie in § 3). Ein Peer, der für mich gearbeitet hat, darf mir also mehr schulden; der Neulingskredit ist sein Vorschuss darüber hinaus. Ein Peer, der für mich noch nichts geleistet hat, bekommt Arbeit nur über Unchoking, gleich wie viele Identitäten er hat.

- **Ausgenommen:** eigene Agenten, `trusted_peers` und Mitglieder eines privaten Netzes (PSK) werden nie wegen ihres Kontos abgelehnt. In Mitgliedsnetzen gilt standardmäßig dasselbe; `credit.members: true` unterwirft auch Mitglieder der Grenze (z. B. große Gruppen).
- **Ablehnung:** Ein abgelehnter Teilauftrag zählt wie ein ausgelasteter Anbieter (`ErrBusy` beim Koordinator): Der Koordinator versucht einen anderen Kandidaten und wertet den Anbieter nicht als gescheitert. Die Ablehnung nennt den Grund (`kredit ausgeschöpft`), aber nicht den Stand.
- **Laufende Arbeit** wird nicht abgebrochen, wenn eine Grenze während eines Auftrags erreicht wird; die Prüfung gilt für den nächsten Teilauftrag.
- **Standardwerte:** `newcomer_units` 20 (etwa 20 kurze Antworten), `growth` 2, `max_units` 2000; `credit.enforce: false` zeigt die Konten nur an.

## 5. Neulinge und Unchoking

Ohne Hilfe bekäme ein neuer Knoten im offenen Netz nie Arbeit erledigt: Er hat bei niemandem Kredit und kann Kredit nur verdienen, wenn ihm jemand Aufträge gibt.

1. **Unchoking:** Peers, die für mich noch nichts geleistet haben, und Peers jenseits ihrer Grenze teilen sich ein Zeitbudget: im Mittel höchstens `credit.unchoke_share` (Standard 10 %) der Slot-Zeit, zugleich höchstens dieser Anteil der Slots (aufgerundet, mindestens einer), höchstens ein Teilauftrag je Peer zugleich, in der Reihenfolge des Eintreffens. Das Budget füllt sich laufend auf und spart höchstens 10 Minuten an; ein Teilauftrag wird bei seinem Ende mit seiner Laufzeit abgebucht. Alle Fremden zusammen bekommen so einen festen Anteil, gleich wie viele Identitäten sie anlegen ([Simulation](../../bench/de/report-credit-sim.md)). Wie das optimistische Unchoking bei BitTorrent lässt das neue Knoten zeigen, was sie können.
2. **Neulingskredit** (§ 4): Sobald ein Peer etwas geleistet hat, beginnt seine Grenze `newcomer_units` über dem Doppelten seiner Leistung.
3. **Verdienen durch Arbeit:** Ein neuer Knoten mit Modell verdient Kredit, indem er andere bedient; auch Kanarienaufgaben und Prüfungen erzeugen Quittungen (Nachweis nützlicher Arbeit, Konzept).

## 6. Belohnungen

Das Konzept verlangt Belohnung nach Beitrag statt nach Menge. Sie sind lokale Faktoren auf die Einheiten einer Quittung, gewährt vom Knoten, der die Arbeit bekommen hat:

| Bonus | Wann | Faktor (Vorschlag) |
|---|---|---|
| Qualität | das Ergebnis bestand eine objektive Prüfung (Kanarie, Code-Prüfung aus Kooperation § 2.5, Rückmeldung mit `objective`) oder wurde als Endantwort übernommen | × 1,5 |
| Seltenheit | die Fähigkeit boten zu dem Zeitpunkt höchstens zwei dem Koordinator bekannte Anbieter an | × 1,5 |
| Prüfer | ein Prüferurteil, das eine objektive Prüfung später bestätigt hat (Treffer oder zutreffendes `ok`) | × 1,5 |
| gescheiterte Prüfung | das Ergebnis fiel bei einer objektiven Prüfung durch | × 0,5 |

Zusammen nie mehr als × 2. Weil sie lokal sind, kann ein Anbieter sie nicht einfordern; er merkt nur, dass ein Knoten ihn großzügiger bedient.

**Relays** (P2P-Schicht § 6) erzeugen heute keine Quittungen. Vorschlag: Relay und der Knoten, der es genutzt hat, signieren am Ende einer Verbindung, bei langen Verbindungen auch regelmäßig (§ 10), eine *Relay-Quittung* mit Bytes und Dauer; 1 GiB zählt als 1 Einheit. Nur für Relays im offenen Netz; private Netze vermitteln unter Mitgliedern weiter ohne Abrechnung.

## 7. Verrechnung über Dritte (spätere Stufe)

Konten sind zweiseitig. Arbeitet A für B, B für C und C für A, steht jeder Knoten bei einem Peer im Plus und bei einem anderen im Minus, obwohl jeder beigetragen hat. Die Verrechnung gleicht solche Kreise aus:

1. Ein Knoten findet einen Kreis, in dem jedes Paar einander vertraut (jeder steht in den `trusted_peers` des anderen oder in einem gemeinsamen Mitgliedsnetz) und jeder dem nächsten schuldet.
2. Jeder Beteiligte signiert einen *Verrechnungsbeleg* über die kleinste Schuld im Kreis: „Die Schuld von A bei B sinkt um x Einheiten“, mit den IDs aller Beteiligten und einem Ablaufzeitpunkt.
3. Erst wenn alle Signaturen vorliegen, bucht jeder Knoten den Beleg; sonst ändert sich nichts.

Fremde sind nie Teil eines Kreises: Verrechnung überträgt Vertrauen, und das Konzept verlangt, dass Vertrauen aus eigener Erfahrung und von Peers kommt, denen man vertraut. Die Verrechnung ist optional und kommt, nachdem die zweiseitigen Konten gemessen sind.

## 8. Bedrohungen

| Bedrohung | Gegenmaßnahme |
|---|---|
| Trittbrettfahrer (nur anfragen) | Kreditgrenze je Peer; darüber nur Unchoking |
| Viele neue Identitäten (Sybil), um immer wieder Neulingskredit zu bekommen | Peers, die nichts geleistet haben, teilen sich ein Zeitbudget (Unchoking), neue Identitäten bringen also nichts; in der Simulation bekam ein Sybil-Angreifer mit neuer Identität je Anfrage 10 % der Kapazität statt 64 % |
| Gefälschte Quittungen zwischen zwei eigenen Identitäten | Konten zählen nur eigene Quittungen; Einheiten bei Dritten werden nie übertragen, außer durch Verrechnung unter einander vertrauenden Peers |
| Überhöhte Tokenzahlen durch den Anbieter | der Koordinator schreibt und signiert die Quittung und kappt die Zahlen bei `max_tokens` und der Größe des Teilauftrags (§ 2) |
| Koordinator signiert die Quittung nicht, um keine Schuld zu haben | das Ergebnis geht vor der Quittung hinaus (Protokoll § 4.4), deshalb bucht der Anbieter die Arbeit aus seiner eigenen Aufzeichnung auch ohne Signatur: Sein Konto ist seine eigene Sicht. Signaturen zählen nur für die Verrechnung (§ 7) |
| Schlecht, aber viel arbeiten (Spam-Antworten) | Einheiten nur für erfolgreiche Arbeit, Abzug für gescheiterte Prüfungen, das Kompetenzprofil wählt andere |
| Identitäten über Konten verknüpfen | Konten bleiben lokal und je Identität; Verrechnung nur unter Peers, die einander vertrauen |
| Ablehnung als verdeckter Denial of Service | Ablehnungen zählen als ausgelastet, nicht als Fehlschlag; der Koordinator versucht andere |

## 9. Umsetzung in Stufen

1. ✅ **Konten und Anzeige:** Einheiten, Verblassen, `stand` und `grenze` je Peer aus dem Quittungsspeicher, Konten je eigener Identität (Netz); `GET /api/credit` und die Weboberfläche zeigen sie, mit `exempt` für vertraute Peers und `over_limit` für Peers jenseits ihrer Grenze. Einstellungen `credit.half_life_d`, `newcomer_units`, `growth`, `max_units`. Noch keine Ablehnungen: messen, wie Konten im offenen Netz aussähen.
2. ✅ **Zulassung:** Kreditprüfung vor dem REM für fremde Peers (`internal/credit`, Konten mit jeder Quittung fortgeschrieben), Unchoking als Zeitbudget für Fremde und Peers jenseits ihrer Grenze (nach der Simulation überarbeitet, § 5); Ablehnung `kredit ausgeschöpft`, die der Koordinator wie ausgelastet behandelt; Tokenzahlen beim Koordinator gekappt (§ 2). Einstellungen `credit.enforce` (standardmäßig an), `unchoke_share`, `members`.
3. **Belohnungen:** Boni für Qualität, Seltenheit und Prüfer aus Kompetenzprofil und Prüfungen; Relay-Quittungen.
4. **Verrechnung** unter einander vertrauenden Peers.

**Gate:** In einer Simulation mit ehrlichen Knoten, Trittbrettfahrern und Sybil-Identitäten bekommen Trittbrettfahrer und Sybil-Identitäten höchstens `unchoke_share` der Kapazität (plus das Startguthaben des Budgets), und ehrliche Knoten bekommen höchstens 2 Prozentpunkte weniger ihrer Anfragen beantwortet als ohne Angreifer (✅ [Simulation](../../bench/de/report-credit-sim.md)); auf Hardware mit mindestens drei Knoten im offenen Testnetz wird ein Peer, der nur anfragt, begrenzt, und einer, der auch anbietet, bedient (✅ [Hardware-Test](../../bench/de/report-credit-hw.md)).

## 10. Fragen (alle entschieden)

1. ~~**Einheiten**~~ – *entschieden:* kein Faktor je Modellklasse. Der Koordinator kann nicht prüfen, welches Modell geantwortet hat; ein Faktor würde belohnen, ein großes Modell zu behaupten. Qualität zahlt sich über das Kompetenzprofil und den Qualitätsbonus (§ 6) aus, nicht über die Tokenzahl.
2. ~~**Neulingskredit und Sybil**~~ – *entschieden, nach der Simulation überarbeitet:* Die erste Entscheidung gab jedem unbekannten Peer einen eigenen Neulingskredit; in der Simulation begrenzte das einen Sybil-Angreifer gar nicht. Unbekannte Peers teilen sich jetzt das Unchoking-Budget (§ 5); der Neulingskredit ist der Vorschuss von Peers, die etwas geleistet haben. Eine Bürgschaft durch einen vertrauten Peer kann später dazukommen.
3. ~~**Mitgliedsnetze**~~ – *entschieden:* standardmäßig keine Grenze unter Mitgliedern; `credit.members: true` unterwirft Mitglieder der Grenze (große Gruppen). Die Einstellung kommt mit Stufe 2.
4. ~~**Relay-Quittungen**~~ – *entschieden:* eine Quittung am Ende einer Verbindung und bei langen Verbindungen zusätzlich regelmäßig (etwa alle 15 Minuten oder 256 MiB), damit ein Relay nicht die ganze Arbeit verliert, wenn eine lange Verbindung abbricht. Kommt mit Stufe 3.
5. ~~**Anzeige**~~ – *entschieden:* Ein Nutzer sieht seine eigenen Konten wie in Stufe 1, nur über localhost (`GET /api/credit`, Weboberfläche). Das lädt kaum zum Ausnutzen ein: Die Konten bleiben lokal, und eine Ablehnung nennt den Stand nicht.
