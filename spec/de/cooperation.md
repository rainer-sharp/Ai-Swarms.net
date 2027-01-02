# Selbstorganisierte Kooperation (Phase 3)

[English](../cooperation.md) · **Deutsch**

Status: **Entwurf**; Stufen 1 und 2 (Kompetenzprofil, Bandit, Kaskade; § 2, § 3, § 5, § 11) am 21.11.2026 umgesetzt. Latenz-Regler am 15.12.2026 umgesetzt (§ 4.3). Seit 16.12.2026 ist die gelernte Auswahl Standard; das Muster einer Kategorie wählt der Bandit erst, wenn genug Rückmeldungen vorliegen (§ 3.5), gespeist aus Signalen aus dem Alltag (§ 2.6).

Bisher entscheidet der Orchestrator nach festen Regeln: Er nimmt das Muster aus der Konfiguration oder der Anfrage und den Prüfer nach Familie und `strength` (eine Selbstauskunft). Phase 3 ersetzt das durch **gemessene Erfahrung**:

- Ein **Kompetenzprofil** hält fest, wie gut jeder Agent in jeder Fähigkeit tatsächlich ist (§ 2).
- Ein **Bandit** wählt je Aufgabenkategorie das Rezept, also Muster und Besetzung der Rollen (§ 3).
- **PI-Regler** bestimmen, wie viel Aufwand eingesetzt wird, etwa wie viele Prüfungen (§ 4).
- Neue **Muster** (Kaskade, Zerlegen und Verteilen über einen Task-Graph) erweitern die Auswahl (§ 5, § 6).
- Ein **Lease** macht die Koordination eines Auftrags ausfallsicher (§ 7).

**Gate Phase 3** sind die beiden Hypothesen aus dem [Messplan](measurement-plan.md); eine davon muss zutreffen: (1) Der Schwarm liefert bei gleichem Budget eine höhere geprüfte Qualität als das beste Einzelmodell, oder er erkennt zuverlässig, dass ein Einzelmodell genügt; (2) ein Team kleiner Spezialisten erreicht bei gemischten, mehrteiligen Aufgaben die Qualität eines großen Generalisten mit deutlich weniger Hardware je Gerät, oder es löst Aufgaben, die keins seiner Mitglieder allein löst. Werden beide verfehlt, wird das Konzept vor Phase 4 überarbeitet (§ 10).

Grundsätze, die für alles Folgende gelten:

- **Lokales Urteil:** Jeder Knoten führt sein eigenes Profil aus eigenen Erfahrungen. Es gibt keinen globalen Kompetenzwert.
- **Evidenz vor Meinung:** Objektiv prüfbare Signale (Tests, exakte Lösungen) wiegen mehr als Urteile anderer Modelle, und diese mehr als Selbstauskünfte.
- **Harte Grenzen bleiben hart:** Freigabeklasse, Ressourcen-Policy anderer Knoten, Budgets und Delegationstiefe kann kein Bandit und kein Regler überstimmen.
- **Ersteller und Prüfer aus verschiedenen Modellfamilien**, wie bisher.

## 1. Begriffe

| Begriff | Bedeutung |
|---|---|
| Agent | ein angebotenes Modell auf einem Knoten, Schlüssel `(peer_id, agent_id)` |
| Fähigkeit (skill) | Eintrag der Taxonomie, z. B. `code.python`, `reasoning.math`, `general` |
| Aufgabenkategorie | grobe Klasse für Bandit und Regler: `code`, `math`, `facts`, `vision`, `planning`, `general`; aus der Fähigkeit abgeleitet |
| Rezept | Muster plus Besetzung der Rollen, beschrieben über Familien bzw. Kompetenzstufen, nicht über einzelne Agenten (§ 3.1) |
| Signal | Messung der Qualität eines Ergebnisses: Test, exakte Lösung, Prüferurteil, Nutzerfeedback |
| Aufwand | Zahl der beteiligten Modelle und Prüfrunden eines Auftrags |

## 2. Kompetenzprofil

### 2.1 Modell

Jeder Knoten führt für jeden Agenten, mit dem er arbeitet, je Fähigkeit eine Bewertung nach **Glicko-2**: Wert `r`, Unsicherheit `RD` und Volatilität `σ`. Neue Agenten beginnen mit hoher Unsicherheit; ihr Startwert kann aus `strength` abgeleitet werden (`r₀ = 1500 + 50·(strength−5)`), damit Selbstauskünfte nur den Anfang prägen und durch Messungen schnell überschrieben werden. Gibt der Anbieter eine Stärke für die Fähigkeit oder ihren Bereich an (`strengths`, [Protokoll](protocol-v0.1.md)), zählt sie statt der allgemeinen, auch bei der Wahl des Prüfers. Nur die günstige erste Stufe der Kaskade (§ 5) nutzt weiter die allgemeine Stärke, weil sie dort für die Kosten steht.

Glicko-2 statt einfachem Elo, weil es die Unsicherheit mitführt. Der Bandit (§ 3) braucht genau diese, um zwischen „schlecht“ und „unbekannt“ zu unterscheiden.

Ablage: `<data_dir>/profile.json`, nur lokal, atomar geschrieben. Agenten werden nach Peer-ID und Agent-ID geführt (eigene als `local/<agent>`); weil jedes Netz eine eigene Peer-ID hat, bleiben Agenten verschiedener Netze getrennt. Werte von Agenten, die 90 Tage nicht beobachtet wurden, verlieren an Sicherheit (RD wächst wie in Glicko-2 vorgesehen um σ je Tag, höchstens bis zum Startwert 350). Das Profil behält höchstens 2.000 Agenten; darüber fallen die am längsten nicht beurteilten weg, eigene nie.

### 2.2 Signale und Gewichte

| Rang | Signal | Wirkung | Herkunft |
|---|---|---|---|
| 1 | **objektiv**: Unit-Tests bestanden, exakte Lösung getroffen | Partie gegen eine feste Referenz (Sieg/Niederlage) mit vollem Gewicht | Benchmark (`swarmainet bench`), Canary-Aufgaben (§ 2.3), Code-Prüfung in Aufträgen (§ 2.5) |
| 2 | **Canary**: Aufgabe mit bekannter Lösung, unauffällig eingestreut | wie objektiv | § 2.3 |
| 3 | **Prüferurteil** eines Agenten anderer Familie (`ok` / `issues`) | Partie mit halbem Gewicht; nur wenn die Prüferbewertung des Prüfers ausreicht: mindestens 5 objektiv überprüfte Urteile und eine **ausgewogene Trefferquote** von mindestens 60 % – der Mittelwert aus „Fehler erkannt“ bei falschen und „bestätigt“ bei richtigen Ergebnissen, damit ein Prüfer, der immer dasselbe sagt, sie nie erreicht | jeder Auftrag mit Prüfer |
| 4 | **Nutzerfeedback** zum Endergebnis (gut / schlecht) | Partie mit Gewicht ¼ für alle beteiligten Ersteller | Gateway, § 8 |
| – | Selbstauskunft (`strength`, `confidence`) | nur Startwert, nie ein Signal | Fähigkeitsanzeige |

Jede Partie wird gegen eine feste Referenz (1500 ± 50) gespielt; Gewichte gehen als Bruchteile einer Partie ein. Eine Bewertung sagt damit, wie oft ein Agent in dieser Fähigkeit Erfolg hat, nicht wie er im Vergleich zu einem bestimmten anderen Agenten abschneidet. Ein Prüferurteil bezieht sich auf das Ergebnis, das er geprüft hat, also den letzten erfolgreichen Erstellerschritt davor. Objektives Feedback zu einem Schritt zählt auch für die Prüfer dieses Schritts: `issues` bei richtigem Ergebnis ist ein Fehlalarm, `ok` bei falschem ein übersehener Fehler.

Paarvergleiche („A ist besser als B“) aus parallelen Mustern werden als Partie zwischen den beiden Agenten gewertet, wenn ein Signal der Ränge 1–3 sie entscheidet.

**Gegen Verzerrung:**
- Ein Prüfer, dessen Mängelbefunde sich oft als Fehlalarm erweisen (objektives Signal widerspricht), verliert Gewicht als Prüfer. Dafür führt das Profil je Agent zusätzlich eine **Prüferbewertung** (Trefferquote, Fehlalarmquote), getrennt von seiner Bewertung als Ersteller. Benchmark Runde 1 hat gezeigt, wie nötig das ist.
- Prüfer geben ihr Urteil ab, bevor sie andere Urteile sehen (wie bisher).
- Ein Agent bewertet nie sich selbst; Prüfer derselben Familie zählen nicht.

### 2.3 Canary-Aufgaben

Ein Knoten KANN fremde Agenten gelegentlich mit Aufgaben bekannter Lösung prüfen, etwa aus dem Benchmark-Satz. Canaries sind öffentliche Aufgaben (Freigabeklasse `public`) und sehen aus wie gewöhnliche Teilaufträge.

- Höchstens 5 % der Teilaufträge an einen Agenten, bei neuen Agenten in der **Neulingsphase** mehr (bis zur RD-Schwelle).
- Canaries verbrauchen fremde Rechenzeit: Sie zählen in der Bilanz (Quittungen) wie normale Aufträge, und ein Knoten SOLL sie nur an Peers schicken, für die er auch selbst rechnet oder die er vertraut.
- Gemeinsame Generatoren aus signierten Sammlungen sind Phase 4 ([Kanarien-Pool](benchmark-pool.md)); in Phase 3 reichen die im Knoten eingebauten Generatoren.

**Umsetzung (Stufe 6):** Mit `cooperation.selection: bandit` schickt der Knoten eigenen Aufträgen Kanarienaufgaben an die beteiligten Agenten hinterher: höchstens `cooperation.canary_rate` der Teilaufträge je Agent und Rolle (Standard 5 %), in der Neulingsphase `canary_newcomer_rate` (Standard 20 %; Ersteller bis RD ≤ 150, Prüfer bis 5 überprüfte Urteile), nur an eigene und vertraute Agenten. Ersteller bekommen eine Rechenaufgabe mit frisch gewürfeltem Ergebnis in der Form einer gewöhnlichen Anfrage; Prüfer eine solche Aufgabe mit einem Entwurf, der in der Hälfte der Fälle falsch ist, mit derselben Aufforderung und demselben Schema wie bei einer echten Prüfung. Das Ergebnis geht mit vollem Gewicht ins Profil (Ersteller: Partie; Prüfer: Treffer, Fehlalarm, Bestätigung oder Übersehen), aber nicht in Bandit und Regler. Eine gescheiterte Kanarie ergibt kein Signal, ebenso eine, die länger als `cooperation.canary_timeout_s` dauert (Standard 180 s). Kanarien prüfen Agenten mit `general` oder `reasoning.math` mit einer Rechnung und, wo die Sandbox läuft ([Sandbox](sandbox.md)), Agenten mit `code.python` mit einer Funktion `transform(s)`, die zwei bis vier Umformungen einer Zeichenkette anwendet; passt beides, wird die Fähigkeit je Kanarie gelost. Die erwarteten Ausgaben berechnet der Knoten selbst und prüft den Code über Paare aus Eingabe und Ausgabe außerhalb der Sandbox (Sandbox § 5); Code-Prüfer bekommen einen Entwurf, der in der Hälfte der Fälle bei mindestens einer Eingabe falsch rechnet (ein Schritt fehlt, ist ersetzt oder vertauscht). Code-Kanarien am 4.12.2026 auf Hardware geprüft ([Bericht](../../bench/de/report-code-canary.md)): Die starken Modelle lösten 10/10, die kleinen 5/10.

### 2.4 Teilen von Bewertungen

In Phase 3 bleibt das Profil lokal. `TRUST_ATTESTATION` (selektiv geteilte Erfahrungen, gewichtet mit dem eigenen Vertrauen in den Absender) ist vorgesehen, aber erst umzusetzen, wenn Manipulationstests (§ 10, Stufe 4) zeigen, dass lokales Lernen allein zu langsam ist.

### 2.5 Code-Prüfung in Aufträgen

Stand: **Stufe 1 umgesetzt.** Macht das objektive Signal von Rang 1 im normalen Betrieb verfügbar, nicht nur in `swarmainet bench` und bei Kanarien: Eine Anfrage bringt ihre eigenen Paare aus Eingabe und Ausgabe mit, und der Koordinator prüft den Code jedes Erstellers in der Sandbox ([Sandbox](sandbox.md) § 5).

**Anfrage:** eine Erweiterung im Body von `/v1/chat/completions` und `/v1/jobs`, weil Prüffälle nicht in einen Header passen:

```json
"swarmainet": {"checks": {"entry": "merge_intervals", "cases": [
  {"args": [[[1, 3], [2, 6]]], "expect": [[1, 6]]},
  {"args": [[]], "expect": []}
]}}
```

Das Format der Fälle ist das der Sandbox (`args`, `expect` oder `raises`). `entry` ist ein Python-Bezeichner; 1 bis 100 Fälle und höchstens 256 KiB; die Fähigkeit wird `code.python`, wenn die Anfrage keine nennt. Ungültige Fälle und Fälle zusammen mit `tools` werden mit 400 abgelehnt.

**Ablauf im Koordinator:**

1. Die Fälle **bleiben beim Koordinator.** Ersteller und Prüfer sehen wie bisher nur den Prompt; was der Nutzer dort als Beispiel schreibt, entscheidet er selbst. Verdeckte Fälle kann ein fremder Agent weder lernen noch gezielt bedienen. Ein Auftrag mit Prüffällen wird nur angenommen, wenn dieser Knoten ihn koordiniert (kein `X-SwarmAiNet-Coordinator` eines anderen Peers); ein Ersatzkoordinator, der übernimmt, macht ohne Prüfung weiter.
2. Nach jedem erfolgreichen Ersteller-Schritt (Ersteller oder Synthese) nimmt der Koordinator den Code aus dem Ergebnis (längster Python-Block) und prüft ihn mit `sandbox.CheckIO`. Das Ergebnis kommt als `steps[].check` in den Schritt. Bei `decompose` lösen Teilaufgaben nur Teile, deshalb wird nur die endgültige Antwort geprüft.
3. **Profil:** Jeder geprüfte Schritt zählt als objektives Signal von Rang 1 (Gewicht 1) für seinen Ersteller in der verlangten Fähigkeit und entscheidet die Urteile der Prüfer, die diesen Schritt geprüft haben (Treffer, Fehlalarm, Übersehen), wie eine objektive Rückmeldung. Bei `decompose` zählt die Prüfung der endgültigen Antwort für die Synthese. Eine gescheiterte Prüfung senkt das Vertrauen in einen Prüfer, der `ok` sagte, nur über seine Prüferbewertung, nicht sofort.
4. **Antwort:** Auch die endgültige Antwort wird geprüft (`swarmainet.check`). Scheitert sie, sagt `limitations`, wie viele Fälle sie bestand und, falls ein Entwurf alle bestand, welcher Schritt; stattdessen den bestandenen Entwurf zu wählen, ist Stufe 2.
5. **Ohne Sandbox** entfallen die Prüfungen, die Antwort sagt das (`check.status: "unavailable"` und eine Einschränkung), und die Anfrage wird sonst normal beantwortet; Code läuft nie außerhalb der Sandbox.

`check` in Schritten und Antwort:

| Feld | Bedeutung |
|---|---|
| `status` | `passed`, `failed`, `unavailable` (keine Sandbox auf diesem Knoten) oder `error` (Prüfung lief nicht, z. B. Frist abgelaufen); nur `passed` und `failed` gehen ins Profil |
| `cases`, `correct` | Zahl der Fälle und der bestandenen Fälle |
| `limit` | die erreichte Grenze der Sandbox (`time`, `memory`, `output`, `files`), falls eine griff; `code`: der herausgezogene Code ist länger als 64 KiB und lief nicht, die Antwort gilt als nicht bestanden |

**Auf Hardware (6.12.2026):** 28 Code-Anfragen mit 70 verdeckten Fällen, Inkling-2-Mini, gemma3:4b und llama3.1:8b. Inkling bestand alle 43 geprüften Schritte, die kleinen Modelle 15 von 18 und 11 von 16; im Lauf wanderte der Ersteller bei `draft_verify_synthesize` zu Inkling (3 von 7, dann 6 von 7). Die kleinen Prüfer lösten 7 Fehlalarme aus und übersahen den einzigen falschen Entwurf, den sie sahen; das war die einzige Endantwort, die scheiterte, und sie sagte es ([Bericht](../../bench/de/report-checks.md)).

**Nicht abgedeckt:** Tests, die ein Modell selbst schreibt. Sie sind nicht objektiv (ein Modell prüft sich mit seinem eigenen Verständnis der Aufgabe) und zählen höchstens wie ein Prüferurteil.

**Stufen:**

1. ✅ Feld in der Anfrage, Prüfung der Ersteller-Schritte und der endgültigen Antwort, objektives Signal im Profil, `check` in Schritten und Antwort.
2. Bei Mustern mit mehreren Entwürfen (`parallel`, `parallel_verify`): Der bestandene Entwurf gewinnt; scheitert die endgültige Antwort, kommt stattdessen der bestandene Entwurf zurück.
3. Reparatur: Ein scheiternder Ersteller bekommt einen weiteren Versuch mit der Zahl der gescheiterten Fälle, ohne Eingaben oder erwartete Werte.

**Entschiedene Fragen (Stufe 1):**

1. Ein Knoten prüft Fälle nur für eigene Anfragen, nicht für fremde Koordinatoren asynchroner Aufträge (§ 7): Er führt keinen Code im Auftrag anderer aus (Sandbox, Werkzeug-Knoten erst mit Kredit und Audit).
2. Eine gescheiterte Prüfung senkt das Vertrauen in einen Prüfer, der `ok` sagte, nur über die Prüferbewertung (§ 2.2), wie bei anderen objektiven Rückmeldungen.

### 2.6 Signale aus dem Alltag

Stand: **umgesetzt** am 16.12.2026; mit Open WebUI 0.14.0 über dessen API getestet (Chat über den Schwarm, ein Chat so gespeichert, wie der Browser ihn speichert, eine Bewertung mit dem Schnappschuss des Chats): Daumen runter und hoch kamen binnen 2 s beim richtigen Auftrag an, eine neu generierte Anfrage zählte als „schlecht“. Der Bandit lernt über Muster nur aus Rückmeldungen zu Endergebnissen (§ 3.2). Im Alltag kommen sie kaum an: Auf einem Knoten des Referenzaufbaus hatten 1.136 allgemeine und 112 Mathe-Anfragen gar keine Rückmeldung, Code nur aus Benchmark-Läufen. Drei Quellen brauchen nichts von der Anwendung:

1. **Neu generierte Antwort:** Kommt dieselbe Unterhaltung (Rolle, Text und Bilder aller Nachrichten) binnen 10 Minuten noch einmal, wie bei „Neu generieren“ in Open WebUI, gilt die vorige Antwort als Nutzer-Rückmeldung „schlecht“ (Gewicht ¼). Nicht bei Anfragen mit Werkzeugen, asynchronen Aufträgen, Code-Prüfung, Trace und Medien. Jede Antwort zählt höchstens einmal. Abschalten mit `feedback.regenerate: false`.
2. **Bewertungen aus Open WebUI:** Mit `feedback.openwebui` (`url`, `api_key_file` mit dem API-Schlüssel eines Admin-Kontos, `interval_s`, Vorgabe 60) liest der Knoten die Bewertungen (Daumen) aus `GET /api/v1/evaluations/feedbacks/all/export` und ordnet sie über den Text der bewerteten Antwort zu: eine Prüfsumme der Endantwort ohne den Denkbereich (`<details type="reasoning">`, `<think>`) und ohne Unterschiede im Leerraum. Daumen hoch und runter zählen als Nutzer-Rückmeldung (Gewicht ¼), jede Bewertung einmal; eine geänderte Bewertung zählt nicht ein zweites Mal. Antworten anderer Modelle passen zu keinem Auftrag und bleiben unbeachtet. Zuordnen lassen sich nur Antworten unter den letzten 1.024 Aufträgen des Knotens; Bewertungen von Antworten vor einem Neustart gehen verloren.
3. **Code-Prüfung der Endantwort:** Bringt eine Anfrage Prüffälle mit (§ 2.5) und wurde der Schritt, der die Antwort lieferte (etwa die Synthese), nicht selbst geprüft, zählt die Prüfung der Endantwort mit vollem Gewicht für den Bandit.

Noch nicht: weitere Anwendungen (sie können `POST /v1/feedback` mit der Auftrags-ID nutzen); stille positive Signale (eine fortgesetzte Unterhaltung sagt wenig, denn Nutzer schreiben auch nach schlechten Antworten weiter).

## 3. Auswahl: Bandit über Rezepte

### 3.1 Rezepte

Ein Rezept beschreibt Muster und Rollen abstrakt:

```
single(spec=bester)
draft_verify(spec=bester, verifier=andere_familie)
parallel(n=3, families=verschieden) + synth(lokal)
parallel_verify(n=3) + synth + verifier
cascade(stufe1=günstig, stufe2=bester, schwelle=θ)
decompose(planner=lokal) + Teilaufgaben je eigenes Rezept
```

Erst beim Ausführen werden die Rollen mit konkreten Agenten besetzt: der Ersteller nach Profil (§ 2), der Prüfer nach Prüferbewertung und Familienvielfalt. So bleibt der Rezeptraum klein (Größenordnung 10 je Kategorie), auch wenn es viele Agenten gibt.

### 3.2 Auswahl

1. **Harte Filter:** Modalität, Freigabeklasse, verfügbare Agenten und Familien, Budget und Deadline der Anfrage. Rezepte, die sich damit nicht besetzen lassen, fallen weg.
2. **Thompson Sampling je Aufgabenkategorie:** Für jedes Rezept führt der Knoten eine Beta-Verteilung über die Erfolgsquote (Signal der Ränge 1–4, gewichtet wie § 2.2) und den mittleren Aufwand in Tokens. Gewählt wird das **günstigste Rezept, dessen gezogene Erfolgsquote den Sollwert `q*` der Kategorie erreicht**; erreicht keines den Sollwert, das mit der höchsten gezogenen Quote.
3. **Exploration:** Ein kleiner Anteil (Standard 5 %) geht an Rezepte bzw. Besetzungen mit neuen Agenten, damit sie überhaupt Bewertungen bekommen.
4. **Vorgabe des Nutzers gewinnt:** Fordert die Anfrage ein Muster ausdrücklich an (`swarmainet/<muster>` oder Header), wird es genommen; der Bandit lernt trotzdem aus dem Ergebnis.

Die bisherige regelbasierte Auswahl wird zum **Vorwissen** (Prior) des Bandits und zum Rückfall, solange zu wenig Daten vorliegen.

**Umsetzung (Stufe 2):** Rezepte sind die Muster `single`, `cascade`, `draft_verify_synthesize`, `parallel`, `parallel_verify`; besetzt werden sie nach Profil (Thompson Sampling): Unter Agenten, die für die Fähigkeit gleich geeignet und nicht ausgelastet sind, wird Ersteller, wer die höchste Ziehung aus N(r, RD) seiner Glicko-2-Bewertung hat, Prüfer, wer die höchste Ziehung aus Beta über seine richtigen und falschen Urteile hat, mit Vorwissen aus `strength` im Umfang von drei Urteilen. Gut bewertete Agenten kommen meist zuerst, unsichere und neue erhalten Gelegenheiten im Verhältnis zu ihrer Unsicherheit; einen festen Erkundungsanteil braucht die Besetzung deshalb nicht. Planer und Synthese bleiben beim stärksten Modell (§ 6); die Kaskade nutzt die Bewertungen wie in § 5. Ein Muster gilt als besetzbar, wenn die zugelassenen Agenten es füllen können: Alles außer `single` braucht zwei Modellfamilien. Je Aufgabenkategorie (aus der Fähigkeit abgeleitet: `code` und `code.*` → code, `reasoning.math` → math, sonst general …) und Muster führt der Knoten Beta(1+α, 1+β) über die Erfolgsquote, mit α und β als gewichteten Erfolgen und Misserfolgen der **Endergebnisse** (objektives Feedback Gewicht 1, Nutzerfeedback ¼; Zwischenschritte gehen nur ins Kompetenzprofil). Das Muster aus `tasks.pattern` bekommt einen Erfolg als Vorwissen. Kosten sind die mittleren Tokens je Auftrag, sobald mindestens 3 Aufträge beobachtet sind, vorher grobe Werte aus Benchmark Runde 1. Sollwerte standardmäßig: code 0,9, math 0,95, sonst 0,85; Erkundung 5 %. Die Antwort nennt, wer das Muster gewählt hat (`selected_by`: `request`, `rules`, `bandit`).

### 3.3 Abgrenzung

Der Bandit wählt diskret, *womit* gearbeitet wird. Wie viel Aufwand innerhalb eines Rezepts (Prüfrunden, Zahl paralleler Modelle) bestimmt der Regler (§ 4). Ein PID-Regler für die Auswahl ist ausdrücklich nicht vorgesehen.

### 3.4 Router: Aufgabenart erkennen

Die Aufgabenart (`skill`) einer Anfrage bestimmt Besetzung, Prüfanweisung, Kompetenzprofil und die Kategorie von Bandit und Reglern. Eine falsche Zuordnung verfälscht also auch alles, was der Knoten lernt.

**Regeln (umgesetzt):** Der Koordinator ordnet die letzte Nutzernachricht nach Stichwörtern und Mustern in Deutsch und Englisch `code` (mit Sprache, wenn erkennbar), `reasoning.math` oder `general` zu. Sprachen: `code.python`, `go`, `cpp`, `c`, `csharp`, `rust`, `java`, `javascript`, `typescript`, `kotlin`, `swift`, `php`, `ruby`, `shell`, `sql`; ein Name im Text zählt vor der typischen Schreibweise. Bietet niemand die Sprache einzeln an, sucht der Koordinator im offenen Netz auch nach `code`. Ein Fachgebiet wie Finanzen erkennt er zusätzlich ([Fachgebiete](domains.md) § 3). Eindeutige Zeichen entscheiden allein, mehrdeutige Wörter nur zusammen mit anderen; im Zweifel gilt `general`. Nennt die Anfrage eine Fähigkeit, gilt diese. Beispiele und Mindestquoten: `internal/orchestrator/testdata/route.jsonl`, `TestRouteExamples`.

**Router-Modell (umgesetzt, Opt-in):** Was die Regeln nicht erkennen, landet bei `general`. Nur dort fragt der Koordinator ein kleines Modell.

1. **Einschalten:** `cooperation.router_agent: <agent_id>` nennt das Modell; ohne Eintrag bleibt es bei den Regeln. Der Knoten wählt nicht selbst eines aus, weil ein Aufruf bei manchen Backends das gerade geladene Modell verdrängt.
2. **Wann:** nur wenn die Regeln `general` ergeben und die Anfrage weder Fähigkeit noch Muster `decompose`, Prüffälle, Aufnahme, Bild oder Bilderzeugung mitbringt. Beschränkt sie die Agenten (`X-SwarmAiNet-Agents`), muss das Router-Modell dabei sein. Erkennen die Regeln `code` oder `reasoning.math`, entfällt der Aufruf.
3. **Wer:** Das Modell MUSS ein eigenes sein oder, außer bei `local`, das eines vertrauten Peers. Fremde Knoten bekommen nie eine Anfrage zum Einordnen, auch nicht bei `public`.
4. **Eingabe:** die letzte Nutzernachricht, höchstens 2.000 Zeichen, als Daten gekennzeichnet. Ein eingeschleuster Text kann höchstens eine falsche Aufgabenart bewirken, denn:
5. **Ausgabe:** JSON mit genau einem Wert aus `code`, `math`, `general`. Alles andere zählt als `general`. Ist ein Fachmodell erreichbar, kommt ein zweites Feld für das Gebiet dazu ([Fachgebiete](domains.md) § 3). Die Programmiersprache bestimmen weiter die Regeln.
6. **Frist:** 2 s. Läuft sie ab oder scheitert der Aufruf, gilt `general`, und die Anfrage geht ohne weitere Verzögerung weiter. Der Aufruf selbst läuft bis zu 60 s im Hintergrund weiter, damit ein Backend, das das Modell gerade lädt, das Laden beendet; so lange fragt der Knoten nicht erneut. Nach drei Fehlschlägen in Folge pausiert der Router 5 Minuten. Nur eine pünktliche Antwort setzt die Zählung zurück, eine Absage wegen Auslastung zählt nicht.
7. **Einmal je Auftrag:** Suche nach Anbietern über die DHT und Auswahl MÜSSEN dasselbe Ergebnis verwenden.
8. **Sichtbar:** Die Antwort nennt `routed_by` (`request`, `rules`, `model`); der Aufruf erscheint als Schritt mit Rolle `router`, und der Denkbereich nennt die Aufgabenart, wenn sie nicht `general` ist. Er zählt als eigene Nutzung und nicht gegen das Budget des Auftrags.

**Messung (13.12.2026):** richtig zugeordnete Anfragen; die kleinen Modelle liefen in Ollama auf einem anderen Rechner im selben Netz.

| Beispiele | Regeln alt | Regeln neu | `gemma3:4b` | `phi4-mini` | `llama3.1:8b` |
|---|---|---|---|---|---|
| eigene, Deutsch und Englisch (102) | 44 | 101 | 98 | 100 | 100 |
| von Qwen3.8 Flash geschrieben, Deutsch (90) | 46 | 87 | 79 | 87 | 90 |
| **von Qwen3.8 Flash geschrieben, Englisch (45)** | 20 | **38** | – | 43 | **45** |
| GSM8K, nur die Frage (40) | 2 | 39 | 40 | 40 | 40 |
| HumanEval, nur die Beschreibung (40) | 11 | 40 | 40 | 39 | 39 |
| Zeit, Median / P90 | – | – | 0,19 / 0,20 s | 0,09 / 0,14 s | 0,15 / 0,21 s |

Nur die englische Reihe von Flash blieb beim Anpassen der Regeln ungesehen; die übrigen Zahlen der neuen Regeln sind deshalb zu günstig. Der erste Aufruf, bei dem Ollama das Modell lädt, dauerte 3 bis 10 s. Grenzen: kleine Mengen, klare Fälle, Aufgabenart von Flash selbst vergeben, bei den eigenen Beispielen zählt für die Regeln auch die Programmiersprache. `phi4-mini` hielt Briefe und E-Mails mehrmals für Code; keine allgemeine Anfrage der Reihen hielten die neuen Regeln für Code oder Mathe.

**Abnahme:** Regeln und Modell zusammen sind auf neuen, vorher ungesehenen Beispielen besser als die Regeln allein, halten höchstens 2 % der allgemeinen Anfragen für Code oder Mathe, und 90 % der Aufrufe bleiben unter 0,5 s.

**Erfüllt am 13.12.2026** mit `llama3.1:8b` an 190 neuen Beispielen, die Flash nach dem Festlegen von Regeln und Anweisung schrieb:

| Aufgabenart | Regeln allein | Regeln und Modell |
|---|---|---|
| Code (30) | 28 | 30 |
| Mathe (30) | 23 | 30 |
| allgemein (130) | 130 | 129 (0,8 % falsch) |

Das Modell wurde 139-mal gefragt, immer mit brauchbarer Antwort, im Median in 0,16 s und höchstens in 0,18 s. Der Fehler: die Bitte, einen Satz aus einer Kundenmail zu übersetzen, galt als Code. Gemessen mit geladenem Modell. **Grenze aus dem Versuch am laufenden Knoten:** Hält der Server nur ein Modell geladen, verdrängen sich Router-Modell und antwortendes Modell; der Router überschreitet dann die Frist, und es bleibt bei den Regeln.

**Fachfragen, die als Code oder Mathe galten (2.1.2027):** Das Wort „Code“ allein genügt neben einem klaren Fachgebiet und in Wendungen wie „CPT-Code“ oder „Civil Code“ nicht mehr, und eine Fachfrage mit Zahlen („Wie hoch ist der Vorsteuerabzug …“) gilt nur noch als Mathe, wenn eine Rechnung dasteht oder verlangt ist. Gemessen an 144 vorher nicht angesehenen Beispielen von Flash: Fachfragen richtig in 40 statt 33 von 48 Fällen, Code 41 von 48 und allgemeine Anfragen 24 von 24 wie zuvor. Mathe fiel zuerst von 17 auf 16 von 24; nach einer nachträglichen Korrektur sind es wieder 17. Sieben der acht weiter falschen Fachfragen gelten wegen des Wortes „Code“ oder „Skript“ ohne erkanntes Gebiet als Code.

**Später:** kurze Folgefragen („und jetzt kürzer“) mit der vorigen Nachricht einordnen; weitere Aufgabenarten, sobald es dafür Modelle gibt; abschätzen, ob ein einzelnes Modell genügt oder ein Team lohnt. Für Letzteres fehlen noch Messdaten.

### 3.5 Gelernte Auswahl als Standard

Stand: **umgesetzt** am 16.12.2026 (Roadmap-Schritt 5 im [Konzept](../../docs/de/concept.md#roadmap)). `cooperation.selection: bandit` ist Standard; `rules` behält das bisherige Verhalten.

Ohne Rückmeldungen zöge Thompson Sampling für jedes Muster aus Beta(1, 1) und wählte fast zufällig (§ 3.2). Deshalb wählt der Bandit das Muster einer Kategorie erst, wenn er dort Belege hat:

1. **Beleg:** Die gewichteten Rückmeldungen zu Endergebnissen der Kategorie über alle Muster (objektiv 1, Nutzer ¼; § 2.2, § 2.6) erreichen `cooperation.min_feedback` (Vorgabe 20, also 20 objektive oder 80 Nutzer-Bewertungen).
2. **Darunter** gilt das Regelmuster `tasks.pattern` (`selected_by: rules`), ohne Erkundung. Schließen Latenz-Regler oder Fristregel es aus oder können die Agenten es nicht besetzen (nur eine Modellfamilie), nimmt der Bandit das Muster mit dem meisten Aufwand, das sie zulassen.
3. **Darüber** wählt er wie in § 3.2, mit Erkundung.
4. **Sofort, auch ohne Beleg,** wirken die Besetzung von Ersteller und Prüfer nach Kompetenzprofil (§ 3.1), der Planer mit Kompetenzprofil (§ 6.3), der Latenz-Regler (§ 4.3) und die Kanarien (§ 2.3); sie lernen aus Kanarien und Prüferurteilen, nicht aus Rückmeldungen zu Endergebnissen.
5. **Kaskade als Standard** ergibt sich daraus: Der Bandit wählt `cascade` in einer Kategorie, sobald sie dort den Qualitäts-Sollwert günstiger erreicht. Einen eigenen Schalter gibt es nicht.

Wirkung auf die Last: Mit dem Bandit sind Kanarien an und schicken bis zu 5 % zusätzliche Teilaufträge (Neulinge 20 %) an eigene und vertraute Agenten; `cooperation.canary_rate: 0` schaltet sie ab.

## 4. Regelung des Aufwands

### 4.1 Regelkreise

| Regelkreis | Ist | Soll | Stellgröße |
|---|---|---|---|
| Qualität (außen) | gefilterte Erfolgsquote je Kategorie | `q*`, z. B. 0,9 | Aufwandsbudget: Zahl der Modelle, Prüfrunden |
| Kaskade | Fehlerquote der günstigen Stufe | z. B. ≤ 5 % | Konfidenzschwelle `θ` für die Eskalation |
| Latenz | p90-Antwortzeit je Kategorie | z. B. 20 s | Nachdenken von Prüfer, Synthese und Planer, Höchstaufwand (§ 4.3); Ersatzanfrage nach einem Zeitlimit für das erste Token (§ 4.4); später Parallelität |
| Eigene Last | Schwarmlast auf der eigenen Hardware | strengste Grenze der Ressourcen-Policy | angenommene Jobs, Slots (wie bisher im REM) |

### 4.2 Regelgesetz und Regeln

PI-Regler je Kategorie:

```
u_k = u_0 + K_p·e_k + K_i·Σ e_j·Δt,   e_k = q* − q̄_k
```

- **PI statt PID:** Die Qualitätsmessung ist verrauscht und kommt mit Totzeit.
- **Glättung:** `q̄` als EWMA (Standard α = 0,1) über die Signale der Kategorie.
- **Totband:** Innerhalb von ±0,02 um den Sollwert wird nicht nachgestellt.
- **Anti-Windup:** In der Begrenzung (minimaler bzw. maximaler Aufwand, keine Peers verfügbar) wird nicht weiter integriert.
- **Ganzzahlige Stellgröße:** `u` wird auf ganze Zahlen von Modellen bzw. Prüfrunden abgebildet, mit Hysterese und einer Abklingzeit (Standard 20 Aufträge) zwischen zwei Änderungen.
- **Gegen Schwingungen im Netz:** kleine Verstärkungen, Zufallsjitter, Absenken multiplikativ und Erhöhen additiv (AIMD).
- Der Regler kann **die Ressourcen-Policy anderer Knoten nie überstimmen**; „keine Kapazität“ ist eine Begrenzung, kein Regelfehler.

Sollwerte und Reglerparameter je Kategorie sind konfigurierbar (`cooperation.targets`). Ihre Kalibrierung ist eine offene Frage (§ 12).

**Umsetzung (Stufe 3):** zwei der vier Regelkreise, je Kategorie, nur mit `cooperation.selection: bandit`, Zustand im Kompetenzprofil (`controls` in `GET /api/profile`):

- **Qualität:** Ist ist die Erfolgsquote der Endergebnisse aus Rückmeldungen (objektiv mit vollem Gewicht, Nutzerfeedback mit ¼), geglättet mit α = 0,1. Stellgröße ist ein **Mindestaufwand** für den Bandit in Stufen 0 bis 3 (`single` 0; `cascade` und `parallel` 1; `draft_verify_synthesize` 2; `parallel_verify` 3); bei Stufe 0 gibt es keine Vorgabe. Verstärkungen `K_p` = 2, `K_i` = 0,05, `u_0` = 0; der Aufwand steigt ab 0,02 unter dem Sollwert und fällt erst ab 0,05 darüber, damit kein Grenzzyklus entsteht, wenn keine Stufe den Sollwert genau trifft. Stufenwechsel brauchen eine Hysterese von 0,15 und eine Abklingzeit von 20 Rückmeldungen. Zusätzlich merkt sich der Regler die Quote je Stufe: Auf eine Stufe, die den Sollwert vor kurzem verfehlt hat, geht er nicht zurück; er probiert sie erst nach 1000 Rückmeldungen wieder.
- **Kaskade:** Ist ist die Fehlerquote nicht eskalierter Kaskaden (Rückmeldung zum Endergebnis), Sollwert `cascade_error` (Standard 0,05), Stellgröße `θ` zwischen 0 und 0,95, Start bei 0 (Kriterium 3 aus). Verstärkungen `K_p` = 0,5, `K_i` = 0,05, Totzone ±0,02.
- **Noch nicht:** AIMD und Zufallsversatz gegen Schwingungen im Netz. Simulationen mit künstlichen Agenten bekannter Qualität stehen in `internal/profile/control_test.go`: Der Qualitätsregler pendelt sich auf der günstigsten Stufe ein, die den Sollwert erreicht; der Kaskadenregler hält die Fehlerquote bei 5 % (ohne `θ` in der Simulation 11 %).

### 4.3 Latenz-Regler

Status: **umgesetzt** am 15.12.2026, Abnahme unten; Diskussion: [Issue #12](https://github.com/rainer-sharp/Ai-Swarms.net/issues/12). Der Regelkreis hält die p90-Antwortzeit einer Kategorie bei `cooperation.targets.<kategorie>.latency_p90_s`. Ohne solchen Sollwert ist er aus, und nichts ändert sich.

**Messung (15.12.2026):** ein Knoten mit drei Modellen: Qwen3.8 Flash (Reasoning-Modell, vLLM auf einem GPU-Server), `llama3.1:8b` und `gemma3:4b` (Ollama auf einem zweiten GPU-Server). 8 Aufgaben (3 allgemein, 3 Code, 2 Mathe, deutsch und englisch) mit jedem der fünf Muster, zwei Runden, eine Anfrage nach der anderen, ohne Streaming; Zeiten in Sekunden von der Anfrage bis zur Endantwort.

| Muster | Median | p90 | Max | Median Code | Median allgemein | Median Mathe |
|---|---|---|---|---|---|---|
| `single` | 3,3 | 16,9 | 17,4 | 5,7 | 2,2 | 2,7 |
| `cascade` | 15,7 | 208,2 | 225,5 | 42,5 | 15,7 | 6,3 |
| `draft_verify_synthesize` | 25,5 | 100,1 | 117,2 | 69,4 | 27,9 | 7,1 |
| `parallel` | 19,0 | 170,1 | 187,1 | 79,7 | 11,7 | 11,5 |
| `parallel_verify` | 24,3 | 163,3 | 273,0 | 128,3 | 18,3 | 11,3 |

| Schritt | Median | p90 | Ausgabe-Tokens (Median) |
|---|---|---|---|
| Flash als Ersteller | 4,4 | 17,5 | 206 |
| Flash als Prüfer | 12,4 | 52,7 | 432 |
| Flash als Synthese | 22,7 | 76,6 | 916 (längste: 7.711 Tokens, 211 s) |
| `llama3.1:8b` als Prüfer | 1,2 | 2,9 | 47 |
| `gemma3:4b`, `llama3.1:8b` als Ersteller | 5,2–5,4 | 14,8–17,4 | 155–234 |

- 79 % der Gesamtzeit entfielen auf Flash als Prüfer oder Synthese. Flash erzeugt 37 bis 42 Tokens je Sekunde; die meisten Ausgabe-Tokens sind sein Nachdenken.
- Dieselbe Aufgabe mit demselben Muster dauerte in einer Runde im Median 1,29-mal so lange wie in der anderen, höchstens 5-mal.
- Die Kaskade eskalierte bei 8 von 16 Aufgaben; dann laufen günstiges Modell, Prüfer und bestes Modell nacheinander.
- **Flash als Prüfer mit und ohne Nachdenken**, direkt aufgerufen (`chat_template_kwargs.enable_thinking: false`), derselbe Entwurf je zweimal: mit Nachdenken 19,9 und 45,3 s (737 und 1.628 Tokens), ohne 0,9 und 0,4 s (28 und 17 Tokens), jedes Mal mit demselben Urteil `ok`. Der Entwurf war richtig und einfach; wie gut das Urteil ohne Nachdenken bei fehlerhaften Entwürfen ist, wurde nicht gemessen.

**Folgerung:** Die Antwortzeit entsteht nicht durch Warten auf Anbieter, sondern durch das Nachdenken eines Reasoning-Modells in den Rollen Prüfer und Synthese und durch die Zahl der Schritte, die nacheinander laufen. Die bisher in § 4.1 genannten Stellgrößen, Parallelität und Fallback-Timeout, helfen nur gegen Warteschlangen und Nachzügler. Der Regelkreis nutzt deshalb zuerst Nachdenken und Aufwand; Hedging folgt später.

**Tempostufen** je Kategorie, ganzzahlig, 0 bis 5:

| Stufe | Wirkung |
|---|---|
| 0 | keine |
| 1 | Prüfer ohne Nachdenken |
| 2 | zusätzlich Synthese und Planer ohne Nachdenken |
| 3 | höchstens Aufwand 2 (kein `parallel_verify`) |
| 4 | höchstens Aufwand 1 (`single`, `cascade`, `parallel`) |
| 5 | nur `single` |

Regeln:

1. **Ist-Größe:** die Zeit von der Anfrage bis zur Endantwort jedes eigenen Auftrags der Kategorie, auch ohne Rückmeldung; p90 der Aufträge seit dem letzten Stufenwechsel, höchstens der letzten 50. Der Regler greift ab 10 Aufträgen; nach einem Wechsel beginnt das Fenster neu, damit es die neue Stufe zeigt und nicht die alte. Nicht gezählt: Aufträge mit Werkzeugen (ihre Dauer hängt vom Kreislauf der Anwendung ab), `decompose`, asynchrone Aufträge und Kanarien, die eigene Fristen haben.
2. **Regelgesetz:** PI wie in § 4.2 auf den relativen Fehler `e = (p90 − Soll) / Soll`. Die Stufe steigt, wenn p90 über dem Sollwert liegt, und fällt erst, wenn p90 unter dem 0,7-Fachen des Sollwerts liegt, damit sie nicht zwischen zwei Stufen pendelt. Hysterese 0,15, Abklingzeit 10 Aufträge zwischen zwei Änderungen, Anti-Windup bei 0 und 5, `K_p` = 1, `K_i` = 0,1. Der Knoten merkt sich den letzten p90 je Stufe: Er geht nicht auf eine Stufe zurück, die in den letzten 200 Aufträgen über dem Sollwert lag; danach probiert er sie für mindestens 10 Aufträge erneut.
3. **Qualität geht vor:** Der Mindestaufwand des Qualitätsreglers gewinnt immer gegen den Höchstaufwand der Stufen 3 bis 5; von diesen Stufen gilt dann nur der Teil zum Nachdenken. Der Knoten führt aus Rückmeldungen die Erfolgsquote je Tempostufe, abklingend, so dass etwa die letzten 50 zählen. Eine Stufe gilt erst als verfehlt, wenn ab 10 Rückmeldungen auch die obere Grenze des einseitigen 95-%-Intervalls unter `q*` − 0,02 liegt; der Regelkreis verlässt sie dann und betritt sie für die nächsten 1000 Rückmeldungen nicht, auch wenn die Antwortzeit über dem Sollwert bleibt. (Ein einfacher gleitender Mittelwert sperrte in der Simulation Stufen mit 95 % Erfolg, weil er zufällig absackte.)
4. **Frist der Anfrage:** Unabhängig vom Regelkreis lässt der Bandit Muster weg, deren gemessener p90 in dieser Kategorie (die letzten 50 Aufträge mit diesem Muster, ab 10) länger ist als die Zeit bis zur Frist der Anfrage, solange ein anderes Muster bleibt.
5. **Ohne Nachdenken** ist eine Bitte an den Anbieter, neues optionales Feld `limits.thinking: "off"`. Der Anbieter übersetzt sie für sein Backend: vLLM und llama.cpp `chat_template_kwargs.enable_thinking: false`; gpt-oss `reasoning_effort: low`. Über die OpenAI-API von Ollama schalteten weder `think: false` noch `reasoning_effort: none` das Nachdenken von Qwen3-VL ab ([OCR](ocr.md) § 7); solche Backends bleiben einfach langsamer. Anbieter älterer Versionen übergehen das Feld. Ersteller denken immer wie gewohnt: Ihre Antwort ist das Ergebnis.
6. **Harte Grenzen bleiben:** Der Regelkreis ändert weder Freigabeklasse noch Besetzungsregeln und setzt sich nie über die Ressourcen-Policy anderer Knoten hinweg. Jede Stufe senkt die Last, keine erhöht sie.
7. **Einschalten:** nur mit `cooperation.selection: bandit` und einem `latency_p90_s` für die Kategorie; `quality` darf dann fehlen (Vorgabe).
8. **Sichtbar:** Zustand in `GET /api/profile` (`controls.<kategorie>.latency` mit `level`, `p90`, `window`, `levels`); die Antwort nennt die Stufe in `speed_level`, Schritte ohne Nachdenken tragen `thinking: "off"` in `steps[]`, und der Denkbereich sagt es.

**Später:** Hedging langsamer Schritte nach einer Verzögerung, die der Regelkreis einstellt, für Netze mit Warteschlangen (Mehrlast höchstens 10 %, nur freie Agenten); für Anbieter, die stumm bleiben, gibt es die Ersatzanfrage (§ 4.4); die Zahl der Modelle bei `parallel`; die Zeit bis zum ersten sichtbaren Text bei gestreamten Antworten.

**Abnahme: erfüllt am 15.12.2026**, bis auf die Zahl der Stufenwechsel am Anfang des Messfensters bei allgemeinen Aufgaben. Aufbau wie bei der Messung oben, mit `cooperation.selection: bandit` und den Sollwerten allgemein 20 s und Code 60 s; 400 Aufträge nacheinander, ohne Rückmeldungen (der Bandit wählte die Muster deshalb frei innerhalb der Grenzen).

| Anforderung | Ergebnis |
|---|---|
| Simulation: niedrigste ausreichende Stufe, Qualität zuerst, eingeschwungen höchstens ein Wechsel je 50 Aufträge, Fristregel; Nachdenken nur bei Prüfer, Synthese und Planer; das Feld erreicht das Backend des Anbieters | `internal/profile/latency_test.go` (fünf Startwerte), `internal/orchestrator/latency_test.go`, `internal/node/latency_test.go`, `internal/backend/thinking_test.go` |
| Allgemein, p90 der Aufträge 51–150 höchstens 20 % über 20 s | **21,1 s** (Stufe 0 im Anlauf: 43,5 s); der Regler stieg Stufe für Stufe bis 5 (nur `single`), Median 5,1 s |
| Code, p90 der Aufträge 51–150 höchstens 20 % über 60 s | **42,1 s** (Stufe 0: 97 s), eingependelt auf Stufe 2, Median 18,1 s |
| Höchstens ein Stufenwechsel je 50 Aufträge | Code: keiner in 125 Aufträgen. Allgemein: **3 in den Aufträgen 51–150** (der letzte Schritt hinauf auf 5 bei Auftrag 55, dann eine Probe von Stufe 4 und zurück); danach keiner in 75 Aufträgen |
| Qualität ohne Nachdenken | Flash als Prüfer zu 16 Entwürfen, 8 davon mit bekannten Fehlern (falscher Startwert, falsche Schleifengrenze, `set` verliert die Reihenfolge, `MAX` statt `SUM`, sachlich falsche Erklärungen): ohne Nachdenken 8 von 8 Fehlern gefunden und 7 von 8 richtigen Entwürfen angenommen, Median 1,5 s; mit Nachdenken 8 von 8 und 4 von 8, Median 7,0 s. Wenige Fälle; ein Verlust ist nicht zu sehen |
| Fehler | keiner der 400 Aufträge scheiterte; Flash als Prüfer oder Synthese ohne Nachdenken 4,3 s im Median (158 Schritte), mit Nachdenken 36,7 s (23 Schritte) |

**Gefundene Grenzen:**

- **Ersteller denken immer.** Auf Stufe 5 bleibt nur `single`, und das Reasoning-Modell denkt als Ersteller weiter: Ein eskalierter Ersteller brauchte allein 235 s. Der allgemeine Sollwert wurde deshalb nur knapp erreicht; ein niedrigerer ist mit diesem Modell nicht zu schaffen.
- **`code` ohne Sprache zählte als allgemein:** Der Router nennt die Fähigkeit `code` ohne Sprache, wenn er keine erkennt (SQL, Bash, Go in der Messung); solche Aufträge zählten für die Kategorie general. Mit der Abnahme behoben: `code` und `code.*` zählen als Code, auch für Bandit und Qualitätsregler.

**Abnahmekriterien** (wie im Entwurf):

- **Simulation** mit künstlichen Agenten bekannter Dauer und Qualität (wie `internal/profile/control_test.go`): Der Regelkreis pendelt sich auf der niedrigsten Stufe ein, die den Sollwert erreicht; er unterschreitet nie den Qualitäts-Sollwert; eingeschwungen höchstens ein Stufenwechsel je 50 Aufträge; die Fristregel.
- **Hardware**, Aufbau wie bei der Messung, Sollwerte allgemein 20 s und Code 60 s: nach 50 Aufträgen je Kategorie p90 über die nächsten 100 Aufträge höchstens 20 % über dem Sollwert, höchstens ein Stufenwechsel je 50 Aufträge; Kanarien und Prüferurteile zu Entwürfen mit bekannten Fehlern zeigen, ob die Qualität ohne Nachdenken hält.

**Offene Fragen:**

1. Statt das Nachdenken abzuschalten: den schnellsten geeigneten Prüfer einer anderen Familie besetzen? `llama3.1:8b` brauchte als Prüfer 1,2 s; ob seine Urteile so gut sind, zeigt die Prüferbewertung (§ 2.2).
2. Bei gestreamten Antworten sieht der Nutzer den Denkbereich sofort; ist dort die Zeit bis zum ersten sichtbaren Text die bessere Ist-Größe?
3. Vorgabe-Sollwerte je Kategorie, oder keine Vorgabe und der Regelkreis nur auf Wunsch?

### 4.4 Ersatzanfrage

Stand: **umgesetzt** am 16.12.2026, Abnahme unten; Diskussion: [Issue #13](https://github.com/rainer-sharp/Ai-Swarms.net/issues/13).

Ein Anbieter, der einen Teilauftrag angenommen hat, aber stumm bleibt, weil er sein Modell erst laden muss oder weil der Laptop, auf dem er läuft, eingeschlafen ist, hielte sonst den Schritt bis zur Frist des Auftrags auf (`tasks.deadline_s`) und mit ihm alle späteren Schritte des Musters. Das Ausweichen (Protokoll § 5) greift nur bei Anbietern, die ablehnen, nicht erreichbar sind, die Verbindung verlieren oder einen Fehler melden.

Regeln:

1. **Lebenszeichen:** Bei Chat-Schritten fordert der Koordinator beim Anbieter immer Zwischenstände an (`stream`, [Protokoll](protocol-v0.1.md) § 4.2), auch wenn die Anwendung nicht streamt. Der erste Text der Antwort oder des Nachdenkens des Modells gilt als erstes Token, damit ein Reasoning-Modell nicht für stumm gehalten wird. Ein Anbieter ohne Zwischenstände (ältere Version, Backend ohne Streaming) gibt sein erstes Lebenszeichen mit dem Ergebnis.
2. **Zeitlimit:** Solange für den Agenten weniger als 5 Messungen vorliegen, `tasks.first_token_timeout_s` (Vorgabe 20 s; 0 schaltet Ersatzanfragen ab). Danach das Dreifache des p90 seiner letzten 20 Zeiten bis zum ersten Token, mindestens 15 s; die Messungen stehen im Kompetenzprofil (§ 2) und überdauern einen Neustart; die eines Agenten, der 30 Tage nicht gemessen wurde, verfallen beim Start, weil Modell, Server oder Rechner inzwischen andere sein können. Immer höchstens die halbe Restzeit bis zur Frist; unter 0,1 s gibt es keine Ersatzanfrage.
3. **Ersatzanfrage:** Ist bis dahin kein erstes Token gekommen, schickt der Koordinator denselben Teilauftrag an den nächsten Kandidaten seiner Liste. Der erste Versuch mit Text gewinnt, der andere wird mit `TASK_CANCEL` abgebrochen. Scheitert der Gewinner danach, geht es wie bisher mit den übrigen Kandidaten weiter. Höchstens eine Ersatzanfrage je Schritt.
4. **Gleiche Regeln:** Die Ersatzanfrage geht nur an Kandidaten, die den Schritt ohnehin nehmen dürften (Freigabeklasse, Vertrauen, Minimierung und Pseudonymisierung bei `reduced`). Die Anwendung sieht nur den Text des Gewinners.
5. **Kosten:** Die Ersatzanfrage belegt keinen zusätzlichen Platz in `max_subtasks`. Der abgebrochene Versuch bekommt keine Quittung und keinen Kredit; er steht in `steps[]` mit `status: "cancelled"` und zählt im Kompetenzprofil weder als Erfolg noch als Fehlschlag.
6. **Nicht bei** Schritten mit Werkzeugen (ein reiner Werkzeug-Aufruf schickt vor dem Ergebnis keinen Text und sähe stumm aus), Transkription, Bilderzeugung, Embeddings, Reranking, OCR und Sprachausgabe (deren Teile haben eigene Ersatzkopien).
7. **Sichtbar:** Das Log nennt `kein erstes token, ersatzanfrage` und `ersatzanfrage: anderer versuch schneller, abgebrochen`; in einer gestreamten Antwort nennt die Überschrift des Schritts die Ersatzanfrage.

**Abnahmekriterien:**

- Unit-Tests (`internal/orchestrator/hedge_test.go`): Die Ersatzanfrage startet nach dem Zeitlimit, der schnellere Versuch gewinnt, der andere wird abgebrochen, das Budget wird nicht belastet; keine, wenn die erste Antwort schnell kommt, mit `first_token_timeout_s: 0` oder mit Werkzeugen; ein Anbieter ohne Zwischenstände zählt mit seinem Ergebnis; gestreamt sieht die Anwendung nur den Gewinner; scheitert der Gewinner, folgt der nächste Kandidat. Zeitlimit aus Messungen und Frist.
- Netztest (`internal/node/hedge_test.go`): drei Knoten, ein Anbieter nimmt an und bleibt stumm; die Antwort kommt nach dem Zeitlimit vom anderen, nur er bekommt eine Quittung.
- **Hardware:** zwei Anbieter, einer davon mit entladenem Modell; ein Schritt, der beim kalten Anbieter landet, ist nach Zeitlimit plus warmer Antwortzeit fertig statt nach der Ladezeit.

**Abnahme: erfüllt am 16.12.2026.** Drei Testknoten auf einem Rechner, der Koordinator ohne eigene Modelle; Anbieter 1 mit `llama3.1:8b`, Anbieter 2 mit `gemma3:4b`, beide in Ollama auf einem GPU-Server; Muster `single` mit beiden Agenten zugelassen, Anbieter 1 als erster Kandidat. Vor jedem Lauf wurde `llama3.1:8b` entladen (`keep_alive: 0`); `gemma3:4b` blieb geladen.

| Fall | Ohne Ersatzanfrage | Mit Ersatzanfrage |
|---|---|---|
| Modell entladen, Zeitlimit 1 s | 3,1–3,2 s (2 Läufe; das Laden dauerte etwa 3 s) | **1,1–1,2 s** (4 Läufe) |
| Modell entladen, Zeitlimit 3 s | wie oben | 3,1–3,2 s (2 von 3 Läufen), 7,1 s im ersten, in dem der warme Anbieter selbst 4,1 s brauchte; kein Gewinn, weil das Laden so lange dauerte wie das Zeitlimit |
| Anbieter eingefroren (`SIGSTOP`, wie ein eingeschlafener Laptop), Zeitlimit 1 s | **36,1 s**, bis die Verbindung als verloren galt, dann der andere Anbieter | **1,1 s** (2 Läufe) |
| Beide Modelle geladen | – | keine Ersatzanfrage, 0,1–0,3 s (3 Läufe) |
| Gestreamte Anfrage | – | die Anwendung bekam nur den Text des Gewinners; der abgebrochene Versuch steht in `steps[]` als `cancelled` |

**Befunde:**

- Ollama lädt das Modell nach dem Abbruch weiter, die nächste Anfrage findet es also geladen vor.
- Ein eingefrorener Anbieter hielt den Schritt ohne Ersatzanfrage 36 s auf, nicht bis zur Frist: Dann galt die Verbindung als verloren. Mit der ersten Vorgabe von 60 s für `first_token_timeout_s` hätte diesen Fall nicht die Ersatzanfrage, sondern der Verbindungsverlust gefangen; die Vorgabe ist deshalb 20 s. Ein warmes Modell schickte sein erstes Token meist in weniger als 2 s.
- `gemma3:4b` brauchte beim ersten Laden von der Platte 11,8 s, `llama3.1:8b` kam in etwa 3 s aus dem Seitencache. Wie lange ein Kaltstart dauert, hängt also davon ab, ob die Modelldatei noch im Cache liegt.

**Offene Fragen:** Soll ein Anbieter einen günstigen Status „lädt“ melden, damit der Koordinator einen Kaltstart von einem hängenden Knoten unterscheiden kann? Geladene Modelle melden: § 4.5.

### 4.5 Geladene Modelle bevorzugen

Stand: **umgesetzt** (`internal/backend/loaded.go`, `internal/node/loaded.go`, `internal/orchestrator/loaded.go`), Hardwaretest am 27.12.2026 bestanden; Diskussion: [Issue #13](https://github.com/rainer-sharp/Ai-Swarms.net/issues/13).

Die Ersatzanfrage (§ 4.4) hilft erst nach ihrem Zeitlimit, meist 15 bis 20 s. Weiß der Koordinator vorher, dass ein Anbieter das Modell geladen hat und ein anderer nicht, kann er gleich den richtigen fragen.

**Grundsatz:** Qualität geht vor. Ob ein Modell geladen ist, entscheidet nur zwischen Anbietern **desselben Modells**, bei denen die Antwort gleich gut ist. Ein schwächeres Modell überholt damit nie ein besseres; sonst würde das zufällig geladene Modell immer wieder gewählt, bliebe deshalb geladen, und die anderen würden nie gemessen.

Regeln:

1. **Ankündigung:** neues optionales Feld `loaded` in `AgentInfo` ([Protokoll](protocol-v0.1.md) § 4.1): `true` geladen, `false` nicht geladen, fehlend = unbekannt. Ältere Knoten übergehen es und gelten als unbekannt.
2. **Nur an vertraute Peers:** Ob ein Modell geladen ist, zeigt, ob der Rechner in den letzten Minuten benutzt wurde, und damit, ob jemand zu Hause ist. Fremde im offenen Netz bekommen die Ankündigung ohne das Feld.
3. **Quelle beim Anbieter:** Der Knoten fragt seinen Server, wenn eine Ankündigung abgeholt wird, höchstens alle 10 s und mit 1 s Zeitgrenze; eine eigene Anfrage fragt vor dem Start genauso die eigenen Server und wartet nicht mehr, sobald sie abgebrochen ist. Ein Server, der keine dieser Abfragen kennt, wird erst nach 10 Minuten wieder gefragt. Die Abfragen laden kein Modell.

   | Server | Abfrage | Geladen |
   |---|---|---|
   | jeder, mit `preloaded: true` | keine | immer |
   | Ollama | `GET /api/ps` | das Modell steht in der Liste und bleibt noch mindestens 60 s geladen (`expires_at`) |
   | llama.cpp als Router | `GET /models` | `status.value` ist `loaded` |
   | vLLM | `GET /v1/models` | das Modell steht mit `owned_by: vllm` in der Liste |
   | andere, oder keine Antwort | – | unbekannt |

   Nach jedem Auftrag wird neu gefragt, denn er kann ein Modell geladen und ein anderes verdrängt haben.
4. **Reihenfolge:** Die Kandidaten werden sortiert wie bisher (Eignung, Auslastung, Profil). Danach rücken unter Agenten desselben Modells mit gleicher Eignung, die nicht ausgelastet sind, geladene vor unbekannte und unbekannte vor nicht geladene. Sie tauschen nur untereinander die Plätze; die Plätze anderer Modelle bleiben. Bei Planer und Synthese gelten eigene Modelle wie bisher als besser geeignet, ein eigenes nicht geladenes bleibt also vor einem geladenen anderswo. Das ist ein zweiter Durchgang und kein weiteres Sortierkriterium, weil „nur innerhalb desselben Modells“ keine widerspruchsfreie Ordnung über alle Agenten ergibt.
5. **Eigene Beobachtung:** Ankündigungen sind bis zu einer Minute alt. Ein Agent, der gerade ein erstes Token geschickt hat, gilt bis zu seiner nächsten Ankündigung als geladen.
6. **Ersatzanfrage:** Sie geht an den ersten verbleibenden Kandidaten, der weder als nicht geladen gemeldet noch ausgelastet ist, auch eines anderen Modells, und nur wenn es keinen gibt, wie bisher an den nächsten. Eine Kopie an einen zweiten Anbieter, der ebenfalls laden muss, brächte nichts.
7. **Nicht verbindlich:** `loaded` ist eine Selbstauskunft. Ein Anbieter, der lügt, bekommt mehr Aufträge dieses Modells, aber keine bessere Bewertung; bleibt er stumm, greift die Ersatzanfrage.
8. **Sichtbar:** `loaded` je Agent in `GET /api/status`.

**Nicht enthalten:** Modelle vorsorglich laden, Aufträge verschieben, damit ein Modell geladen bleibt, und die Teile von Embeddings, Reranking, OCR und Sprachausgabe, die eigens verteilt werden.

**Abnahmekriterien:**

- Unit-Tests: jede Quelle mit aufgezeichneten Antworten der Server, auch ein Modellname ohne `:latest`, ein gleich ablaufender Entladezeitpunkt und ein Server, der nicht antwortet; die Reihenfolge aus Regel 4 mit zwei Modellen und vier Anbietern, ein ausgelasteter geladener Anbieter bleibt hinten; die Wahl aus Regel 6; Fremde bekommen kein `loaded`.
- Netztest: Ein älterer Knoten ohne das Feld und ein neuer arbeiten zusammen.
- Hardware: zwei Anbieter mit demselben Modell in Ollama, einer davon entladen. Von 20 Anfragen geht keine an den entladenen Anbieter, solange der geladene frei ist; die Zeit bis zum ersten Token liegt im Median höchstens 0,2 s über der des geladenen Anbieters allein.

**Hardwaretest (27.12.2026):** Koordinator ohne eigenes Modell, Anbieter A mit Ollama auf einem Rechner mit GPU, Anbieter B mit Ollama auf einem Rechner ohne, beide mit `gemma3:4b`; Muster `single`, Antworten mit höchstens 12 Token.

| Lauf | Anfragen an A / B | Zeit bis zum ersten Token, Median | längste |
|---|---|---|---|
| nur A, geladen | 20 / – | 0,053 s | 0,07 s |
| A geladen, B nicht | 20 / 0 | 0,052 s | 0,07 s |
| dasselbe mit einem Koordinator der Version 0.25.0 | 4 / 4 | 0,179 s | 3,40 s |
| B geladen, A nicht | 0 / 8 | 0,293 s | 0,30 s |

Beide Kriterien sind erfüllt; in den Läufen mit dem neuen Koordinator blieb das nicht geladene Modell entladen. Die letzte Zeile zeigt den Preis der Regel: Ein langsamerer Rechner, der das Modell geladen hat, kommt vor einem schnelleren, der es nicht geladen hat. Nicht auf Hardware getestet: der llama.cpp-Router und vLLM als Server eines Anbieters sowie die Wahl der Ersatzanfrage.

**Offene Fragen:**

1. **Verschiedene Modelle:** Soll ein geladenes Modell gegen ein nicht geladenes gewinnen, wenn beide fast gleich bewertet sind? Vorschlag: nicht in der ersten Fassung; zuerst messen, wie oft Ersatzanfragen wegen des Ladens vorkommen.
2. **Fremde:** Sollen Anbieter im offenen Netz mit `preloaded: true` allen `loaded` melden? Über die Nutzung sagt es dort nichts. Vorschlag: später, bei Bedarf.
3. **LM Studio** und andere Server mit eigener Abfrage: ergänzen, wenn jemand sie nutzt.

## 5. Muster: Kaskade

Neues Muster `cascade`: Zuerst löst ein günstiges Modell (kleinste erwartete Kosten bei ausreichender Bewertung). Ist das Ergebnis unsicher, eskaliert der Koordinator an das beste verfügbare Modell. „Unsicher“ heißt in dieser Reihenfolge:

1. ein Prüfer anderer Familie meldet Mängel, oder
2. bei `reasoning.math` weicht das vom Prüfer selbst berechnete Ergebnis ab, oder
3. die Selbstauskunft `confidence` liegt unter `θ` (schwächstes Kriterium, nur in Kombination).

`θ` stellt der Kaskaden-Regler (§ 4.1). Die Kaskade ist laut Konzept der künftige Standard für den Großteil der Anfragen, weil sie Aufwand nur dort einsetzt, wo er nötig ist.

**Umsetzung (Stufe 2):** verfügbar als Muster `cascade` (Modellname `swarmainet/cascade` oder vom Bandit gewählt). Stufe 1 ist der Kandidat mit der passendsten Fähigkeit, ohne gemessene Bewertung unter 1650 (etwa 75 % Erfolg), mit der kleinsten `strength` als Näherung für geringere Kosten. Meldet der Prüfer einer anderen Familie Mängel (bei Mathe nur mit abweichendem Ergebnis), löst das nach gemessener Bewertung, sonst nach `strength` beste andere Modell neu; die Antwort trägt dann `escalated: true`. **Stufe 3** ergänzt Kriterium 3: Meldet der Prüfer `ok` mit einer `confidence` unter `θ`, eskaliert der Koordinator ebenfalls und sagt es in der Denkphase. Das Kriterium nutzt die Konfidenz des Prüfers und gilt damit nur im Verbund mit der Prüfung; eine fehlende Konfidenz (0) zählt nicht als unsicher.

## 6. Muster: Zerlegen und Verteilen (Task-Graph)

### 6.1 Graph

Für mehrteilige Aufgaben erstellt ein **Planer** (bevorzugt lokal, weil er das Gesamtbild sieht) einen gerichteten, kreisfreien Graphen von Teilaufgaben:

```json
{
  "nodes": [
    { "id": "a", "skill": "code.python", "prompt": "…", "deps": [] },
    { "id": "b", "skill": "code.review", "prompt": "…", "deps": ["a"] },
    { "id": "c", "skill": "general",     "prompt": "…", "deps": ["a", "b"] }
  ],
  "synthesis": "…"
}
```

- Der Koordinator prüft den Graphen: kreisfrei, höchstens `max_subtasks` Knoten, nur bekannte Fähigkeiten, Prompts innerhalb der Größenbegrenzung. Ungültige Graphen fallen auf ein einfacheres Rezept zurück.
- Teilaufgaben ohne offene Abhängigkeiten laufen parallel, jede mit eigenem, vom Bandit gewähltem Rezept.
- Ergebnisse von Vorgängern gehen als **Daten** in die Prompts der Nachfolger, in Begrenzern wie bisher (Freigabeklassen Regel 5).
- Alle Teilaufgaben teilen sich das Budget des Auftrags (Tokens, Deadline, Teilaufträge) und erben Freigabeklasse und Delegationstiefe.
- Ein **Synthesizer** (bevorzugt lokal) führt die Ergebnisse am Ende zusammen.

### 6.2 Fehler

Scheitert eine Teilaufgabe nach den üblichen Ausweichversuchen, werden ihre Nachfolger nicht ausgeführt. Der Synthesizer erhält, was vorliegt, und nennt die Lücke unter `limitations`.

**Umsetzung (Stufe 4):** Muster `decompose`, nur auf ausdrücklichen Wunsch (Modellname `swarmainet/decompose` oder `tasks.pattern: decompose`). Der Bandit wählt es noch nicht, weil sein Nutzen ungemessen ist.

- **Planer:** gewählt wie der Synthesizer (eigene Modelle zuerst, Fähigkeit `general`, dann nach `strength`, nicht reihum nach Auslastung wie Spezialisten), nicht nach der besten Fachfähigkeit, denn er sieht das ganze Gespräch. Er bekommt die Fähigkeiten der zugelassenen Agenten. Lohnt keine Zerlegung, liefert er genau eine Teilaufgabe, und der Auftrag läuft ohne Zerlegung mit dem Muster aus `tasks.pattern` (`draft_verify_synthesize`, wenn das selbst `decompose` ist).
- **Prüfung:** eindeutige ids (mit unüblichen Zeichen oder mehr als 16 Zeichen werden sie ersetzt), bekannte Vorgänger, keine Kreise, Prompts bis 8 KiB; unbekannte Fähigkeiten werden zu `general`, weil kleine Modelle gern welche erfinden. Höchstens 6 Teilaufgaben und höchstens (`max_subtasks` − 2) / 2: Planer und Synthese kosten je einen Teilauftrag, eine Teilaufgabe mit Prüfung etwa zwei. Ein ungültiger Plan oder ein gescheiterter Planer führt zur Antwort ohne Zerlegung, mit Hinweis unter `limitations`.
- **Ausführung:** in Wellen, alle Teilaufgaben, deren Vorgänger fertig sind, laufen parallel. Jede läuft als Unterauftrag mit eigenem Muster (Bandit für die Fähigkeit der Teilaufgabe, sonst das Muster nach Regel); alle teilen sich Budget, Frist und Freigabeklasse. Eine Teilaufgabe bekommt ihren Prompt und die Ergebnisse ihrer Vorgänger in `<ergebnis>`-Begrenzern als eine einzige Nutzer-Nachricht. Bei `reduced` wird sie für fremde Agenten eigens pseudonymisiert; eine Kürzung ist nicht nötig, weil der Prompt schon in sich geschlossen ist.
- **Bilder:** Ein Bildmodell (das stärkste eigene) erfasst zuerst den Inhalt der Bilder als Text: sichtbaren Text wörtlich, Zahlen mit Beschriftung, Tabellen, jeden Wert eines Diagramms. Die Bilder werden dann durch diesen Text ersetzt (in `<bildinhalt>`-Begrenzern, als Daten), und Planer, Teilaufgaben und Synthese arbeiten ohne Bilder, damit auch Spezialisten ohne Bildverständnis mit den Werten arbeiten können.
- **Bilderzeugung:** Bietet ein zugelassener Agent `image.generate` an, darf der Planer eine Teilaufgabe mit dieser Fähigkeit anlegen; ihr Prompt ist nur die Bildbeschreibung. Sie läuft als Bildauftrag bei einem Bildmodell (bei `reduced` im vertrauten Kreis). Die Synthese bekommt einen Platzhalter („Bild 1“), und der Koordinator hängt die Bilder als Markdown-Bilder mit data-URL an die Antwort, damit Chat-Clients sie anzeigen; Zeilen in Code-Blöcken, die auf ein Bild verweisen („Bild 1“), entfernt er aus der gesammelten Antwort, weil kleine Synthese-Modelle den Platzhalter sonst in den Code schreiben. Bilder gehören nicht in den Prüfpunkt; nach einer Übernahme laufen solche Teilaufgaben neu.
- **Nicht zerlegt:** Anfragen mit Werkzeugen.
- **Synthese:** Der Synthesizer soll Code aus den Ergebnissen vollständig und unverändert übernehmen. Fehlt trotzdem die Definition (oder, ohne eine, die erste Zeile) eines Code-Blocks einer Teilaufgabe in der Synthese, hängt der Koordinator den Block unverändert an und vermerkt das unter `limitations`; kleine Synthese-Modelle ersetzen Code gern durch eine Beschreibung.
- **Strukturierte Ausgabe:** Wo ein Teilauftrag JSON erwartet (Plan, Urteil, Kürzung, Namenserkennung), schickt der Knoten das Schema zusätzlich als `response_format` an sein Backend, damit Ollama, vLLM und llama.cpp gültiges JSON erzwingen; die Fähigkeiten des Plans sind im Schema eine feste Auswahl. Ein Backend, das `response_format` ablehnt (400 oder 422), bekommt die Anfrage ohne erneut und danach nur noch den Hinweis im Prompt.
- **Antwort:** `graph` nennt die Teilaufgaben (`id`, `skill`, `deps`, `pattern`, `status` `ok`, `failed` oder `skipped`; ohne Texte). Schritte tragen `node` und `skill`, damit das Kompetenzprofil sie in der Fähigkeit der Teilaufgabe wertet und ein Prüfer nur Schritte seiner eigenen Teilaufgabe beurteilt.

Auf Hardware mit einem Modell geprüft (Qwen3.8 über vLLM): Der Planer zerlegte eine dreiteilige Anfrage in Code, Prüfung des Codes und eine Erklärung und ließ eine einfache Frage unzerlegt. Noch nicht: Wahl durch den Bandit, verschachtelte Zerlegung, gemischte Modalitäten.

### 6.3 Planer mit Kompetenzprofil

**Anlass:** Das Kompetenzprofil (§ 2) misst, wie gut jeder Agent in jeder Fähigkeit ist, beim Zerlegen spielte das aber kaum eine Rolle:

- Der Planer sah nur die Namen der Fähigkeiten. Er wusste nicht, ob der Spezialist für `code.python` besser ist als er selbst, und gab Teile auch an schwächere Modelle ab.
- Bei der Besetzung kam ein Agent, der eine Fähigkeit selbst angibt, immer vor einem Generalisten. Die Bewertung entschied nur unter gleich geeigneten (§ 3.2). Eine Selbstauskunft wog also mehr als eine Messung.

Zerlegen lohnt sich nach den bisherigen Messungen, wenn dem Koordinator eine Fähigkeit fehlt. Bei reinen Textaufgaben kostete es Zeit, ohne bessere Qualität ([Stand](../../docs/de/status.md)). Der Planer soll deshalb nur abgeben, was ein anderer nachweislich besser kann oder was er selbst nicht kann.

**Regeln (umgesetzt, mit `cooperation.selection: bandit`):**

1. **Maßstab** ist das Modell, das der Planer-Schritt zuerst fragt (stärkstes eigenes, § 6.2). Der Koordinator vergleicht es je Fähigkeit mit den zugelassenen Agenten:

   | Stufe | Bedingung |
   |---|---|
   | `missing` | Der Maßstab kann die Fähigkeit nicht (heute `image.generate`) |
   | `better` | Ein anderer Agent ist gesichert besser: `r − RD` liegt über `r + RD` des Maßstabs |
   | `not_better` | Der Maßstab und alle Agenten, die die Fähigkeit angeben, sind gemessen, und keiner ist gesichert besser |
   | `unknown` | alles andere, also zu wenig Messdaten |

   Als gemessen gilt ein Agent ab drei Partien in der Fähigkeit. Fehlen sie, zählt die am häufigsten gemessene Fähigkeit desselben Bereichs (`code.python` für `code`), bei Fachgebieten nie ein Nachbargebiet (`domain.medicine` für `domain.finance`, [Fachgebiete](domains.md) § 2). `strength` zählt nicht, weil es eine Selbstauskunft ist.
2. **Der Planer erfährt nichts aus dem Profil.** Er sieht wie bisher nur die Namen der Fähigkeiten. Der Entwurf wollte ihm die Stufen mitteilen, dagegen spricht der Versuch weiter unten. Auch ein fremder Planer bekommt so nichts aus dem lokalen Profil (§ 9).
3. **Prüfung durch den Koordinator:** Haben alle Teilaufgaben die Fähigkeit `general` oder die Stufe `not_better`, bringt die Zerlegung nichts. Der Auftrag läuft dann ohne sie, mit Hinweis im Denkbereich.
4. **Zusammenfassen:** Lohnt sich nur ein Teil der Teilaufgaben, fasst der Koordinator die übrigen zu einer zusammen. Haben sie alle dieselbe Fähigkeit, bleibt diese, sonst gilt `general`. Entstünde dabei ein Kreis oder ein Text über 8 KiB, bleibt der Plan, wie er ist.
5. **Besetzung:** Ein gesichert besser gemessener Agent kommt vor einem, der die Fähigkeit nur angibt; die Bedingung ist dieselbe wie bei `better`. Das gilt für Ersteller in jedem Muster, nicht nur beim Zerlegen. Ohne Messdaten bleibt die heutige Reihenfolge. Ausgenommen sind Fähigkeiten, die ein Modell haben muss (`image.generate`, `audio.transcribe`), und die Kaskade, die absichtlich mit einem günstigen Modell beginnt (§ 5).
6. **Begrenzung:** Der Planer bekommt höchstens die Hälfte der verbleibenden Zeit des Auftrags und höchstens 16.384 Ausgabe-Tokens, weniger, wenn `tasks.max_tokens` (Standard 8.192) oder die Anfrage es so festlegt. Der Entwurf sah für Modelle ohne Denkphase eine kleinere Grenze vor, der Knoten weiß aber nicht, welche Modelle eine haben. Ohne brauchbaren Plan läuft der Auftrag ohne Zerlegung. Diese Begrenzung gilt auch mit `rules`.
7. **Sichtbar:** `graph[]` nennt je Teilaufgabe die Stufe in `fit`.
8. **Messdaten für Generalisten:** Ein Generalist bekommt Kanarien (§ 2.3) auch im Rechnen und in Python-Code, wenn ein anderer Agent diese Fähigkeiten angibt. Sonst würde er dort kaum je gemessen, weil der Spezialist die Aufgaben bekommt, und die Stufe bliebe `unknown`.
9. **Einschalten:** mit `cooperation.selection: bandit`, ohne eigenen Schalter. `decompose` läuft weiter nur auf Wunsch.

**Warum der Planer die Stufen nicht sieht (13.12.2026):** In einem Vorversuch mit zwölf eigenen Anfragen richtete sich Qwen3.8 Flash nach ihnen, `llama3.1:8b` nicht. Deshalb kamen Prüfung und Zusammenfassen durch den Koordinator dazu, und damit wurden die Stufen in der Anweisung überflüssig. Verglichen an denselben 48 Anfragen, die Flash geschrieben hatte, beide Male mit Koordinator:

| Anweisung | Flash: passende Pläne | Flash: Ausgabe-Tokens, Median / P90 / höchstens | `llama3.1:8b`: passende Pläne |
|---|---|---|---|
| mit Stufen | 44/48 | 591 / 1.998 / 6.141 | 18/48 |
| **ohne Stufen** | **44/48** | **478 / 1.354 / 2.808** | **27/48** |

Die vier Abweichungen von Flash betrafen in beiden Fällen dieselben Anfragen. Sie enthielten die verlangte Funktion schon fertig, und Flash plante nur die Rechnung.

**Abnahme: erfüllt am 13.12.2026.** „Passend“ heißt: Nach Prüfung und Zusammenfassen gehen genau die Teile weg, die fehlen oder die ein anderer besser kann, und der Rest bleibt in höchstens einer Teilaufgabe.

| Vorgabe | Ergebnis |
|---|---|
| Mit `selection: rules` ändern sich Planer und Besetzung nicht | bestehende Tests bestanden; neu sind nur die Begrenzung (Punkt 6) und das Ersetzen unüblicher ids |
| Simulation: nach dem Lernen mindestens 90 % beim besseren Agenten | 100 % in allen zehn Läufen (`TestLearnedCasting`), Signal nur aus Kanarien |
| Starker Planer: mindestens 95 % passende Entscheidungen bei mindestens 40 neuen Anfragen | Flash 48/48 |
| Kleiner Planer: keine nutzlose Zerlegung bleibt übrig | `llama3.1:8b` 0; passend waren 26/48 |
| Die sechs Aufgaben mit Bild löst das Team mit Flash weiterhin | 6/6, alle 18 Teile richtig |

Die 48 Anfragen der Abnahme schrieb Flash nach dem Festlegen der Regeln; anders als im Vergleich davor durften sie keine fertige Funktion enthalten. Bei den sechs Aufgaben waren die Spezialisten im Profil als schwächer vorgegeben. Flash gab daher nur das Bild ab und löste Code und Rechnung in einem Schritt selbst, mit vier statt sechs Schritten je Auftrag. Schneller wurde es dadurch nicht: im Median 135 s statt 104 s im [ersten Lauf](../../bench/de/report-mix-gen.md), bei nur einem Lauf und anderer Last auf dem Server.

**Folgerung:** Ein starker Planer ist weiter nötig. Der Koordinator verhindert nutzlose Zerlegungen, aber falsch zugeordnete Teile eines kleinen Planers kann er nicht erkennen.

**Grenzen:** Bewertungen verschiedener Agenten stammen aus verschiedenen Aufgaben. Wer nur leichte bekam, steht zu gut da; der Abstand um beide Unsicherheiten mildert das, behebt es aber nicht. Fasst der Koordinator Code und Rechnung zu `general` zusammen, lernt das Profil daraus nichts über `code` oder `reasoning.math`. Sind mehrere Teile unabhängig und mehrere gleich gute Modelle frei, könnte das Zerlegen trotz Punkt 4 Zeit sparen; das gehört zum Latenz-Regler (§ 4).

## 7. Lease-Koordinator

### 7.1 Zweck

Heute koordiniert der Knoten, an dessen Gateway die Anfrage kommt, und das Ergebnis geht synchron an den Aufrufer zurück. Fällt er aus, ist der Auftrag verloren. Das ist für kurze Anfragen tragbar, nicht aber für lange Aufträge (Task-Graph, viele Prüfungen) oder für Knoten ohne eigene Modelle, die die Koordination abgeben wollen, wie das Notebook im Hardwaretest.

Phase 3 führt deshalb **asynchrone Aufträge** und einen **Lease** ein.

### 7.2 Ablauf

1. Der Auftraggeber schickt den Auftrag an einen **Koordinator** (er selbst oder ein vertrauter Peer, der Koordination anbietet) und erhält eine **Job-ID**.
2. Der Koordinator hält einen **Lease** mit Ablaufzeit (Standard 60 s) und erneuert ihn, solange er arbeitet.
3. Er legt **Prüfpunkte** ab: Graph, erledigte Teilergebnisse, verbrauchtes Budget. Sie gehen an genau einen **Ersatzkoordinator**, den der Auftraggeber benennt oder der Koordinator unter den vertrauten Peers wählt. Der Prüfpunkt enthält Prompts und Teilergebnisse; der Ersatz MUSS deshalb dieselbe Freigabeklasse erfüllen wie der Auftrag (`trusted` nur an vertraute Peers, `local` nie).
4. Läuft der Lease ab, ohne erneuert zu werden, **übernimmt der Ersatz**: Er erhöht die Lease-Epoche, macht beim letzten Prüfpunkt weiter und erneuert den Lease selbst.
5. Der Auftraggeber fragt das Ergebnis über die Job-ID ab, beim Koordinator oder beim Ersatz.

### 7.3 Doppelte Ausführung

- Jeder Lease hat eine **Epoche**. Teilaufträge tragen sie in der Payload; Anbieter lehnen Teilaufträge einer älteren Epoche ab, sobald sie eine neuere gesehen haben.
- Teilaufträge sind über `(task_id, subtask_id)` idempotent; bereits quittierte Teilergebnisse werden nicht neu angefordert (Quittungen sind schon idempotent, Protokoll § 4.4).
- Ein Koordinator, der nach einer Unterbrechung zurückkehrt und eine neuere Epoche sieht, bricht ab (`TASK_CANCEL` an seine offenen Teilaufträge).

### 7.4 Umsetzung (Stufe 5)

Umgesetzt: asynchrone Aufträge, koordiniert vom eigenen Knoten oder von einem vertrauten Peer, mit einem optionalen Ersatzkoordinator, der nach einem Ausfall übernimmt (Schritte 1 bis 5 aus § 7.2, Epoche aus § 7.3).

- **Gateway:** `POST /v1/jobs` nimmt eine Anfrage im Format der Chat-API an und antwortet sofort mit 202 und der Auftragskennung. `GET /v1/jobs/{id}` liefert den Zustand (`running`, `done`, `failed`, `canceled`) und, wenn fertig, unter `result` die Antwort im Format der Chat-API; `GET /v1/jobs` listet die eigenen Aufträge. `DELETE /v1/jobs/{id}` bricht einen laufenden Auftrag ab, auch beim Koordinator, und löscht einen abgeschlossenen. Der Header `X-SwarmAiNet-Coordinator: <peer-id>` nennt den koordinierenden Peer; ohne ihn koordiniert der eigene Knoten.
- **Protokoll `/swarmainet/job/0.1`:** eine Nachricht je Stream und eine Antwort. `JOB_SUBMIT` (`job_id`, `request`: Nachrichten, Muster, Freigabeklasse, Fähigkeit, `domain` (optional, [Fachgebiete](domains.md) § 3; ältere Knoten übergehen es), Agenten, Werkzeuge, `max_tokens`, `max_subtasks`, `deadline`, `pseudonymize_terms`, `trace`), `JOB_STATUS` (Abfrage mit `job_id`) und `JOB_CANCEL`; der Koordinator antwortet mit `JOB_STATUS`, solange der Auftrag läuft, und mit `JOB_RESULT` (`status`, `error`, `content`, `tool_calls`, `answer`: die Metadaten der Antwort), sobald er abgeschlossen ist. Eine Ablehnung kommt als `JOB_STATUS` mit `status: rejected` und dem Grund.
- **Wer für wen koordiniert:** nur für Peers, denen er vertraut, und nur mit `cooperation.coordinate_for_others: true`; der Auftraggeber schickt nur an Peers, denen er vertraut. Der Koordinator sieht den Auftrag im Klartext und wendet die Freigabeklasse aus **seiner** Sicht an: `trusted` heißt dann sein vertrauter Kreis. Im privaten Netz ist beides dasselbe; mit `trusted_peers` kann es sich unterscheiden, deshalb nur Koordinatoren wählen, deren vertrauten Kreis man akzeptiert. `local` verlässt den Knoten nie. Jeder Auftraggeber sieht nur seine eigenen Aufträge.
- **Grenzen:** höchstens 4 Aufträge für andere gleichzeitig, 2 je Peer. Frist `tasks.job_deadline_s` (Standard eine Stunde); der Koordinator begrenzt auch die Frist des Auftraggebers auf seine eigene.
- **Speicher:** `jobs.json` im Datenverzeichnis (Rechte 0600, enthält Antworten). Abgeschlossene Aufträge bleiben 24 Stunden abrufbar, höchstens 200. Ein Auftrag ohne Ersatz, den der Knoten selbst koordinierte, als er beendet wurde, gilt nach dem Neustart als gescheitert; ein Koordinator, der einen Auftrag nicht mehr kennt, meldet ihn als unbekannt, und der Auftraggeber vermerkt ihn als gescheitert.
- **Ersatzkoordinator, Opt-in je Auftrag:** Der Header `X-SwarmAiNet-Substitute` nennt einen Peer oder `auto` (der Koordinator wählt unter den Peers, denen er vertraut, nicht den Auftraggeber). Ohne ihn gibt es keinen Ersatz, denn ein Prüfpunkt enthält den Auftrag im Klartext. Der Ersatz braucht `coordinate_for_others` und MUSS dem Auftraggeber vertrauen, sonst lehnt er ab (der Auftraggeber könnte das Ergebnis dort nicht abholen). Er hält höchstens 8 Prüfpunkte; `local` bekommt nie einen.
- **Protokoll `/swarmainet/lease/0.1`:** `LEASE_CHECKPOINT` (Auftragskennung, Auftraggeber, Epoche, Ablauf, der Auftrag wie bei `JOB_SUBMIT`, bei `decompose` Plan und Ergebnisse fertiger Teilaufgaben), `LEASE_RENEW` (neuer Ablauf) und `LEASE_RESULT` (der Endzustand; der Ersatz verwirft dann Auftrag und Teilergebnisse, hält das Ergebnis 24 Stunden und übernimmt nicht mehr); der Ersatz antwortet mit `LEASE_ACK` (`ok`, `taken_over`, `epoch`). Der Lease gilt 60 s, der Koordinator verlängert alle 20 s und schickt stattdessen einen neuen Prüfpunkt, wenn es einen gibt; der Ersatz prüft alle 5 s. Ist der Ersatz nicht erreichbar, versucht der Koordinator einen anderen (bei `auto`) oder denselben erneut.
- **Übernahme:** Läuft der Lease ab, erhöht der Ersatz die Epoche und führt den Auftrag selbst aus, bei `decompose` ab dem Plan des Prüfpunkts ohne die fertigen Teilaufgaben; andere Muster beginnen neu. Jeder Teilauftrag eines Auftrags mit Ersatz trägt `job: {id, epoch}`; ein Anbieter lehnt Teilaufträge einer älteren Epoche ab, sobald er eine neuere gesehen hat (`veraltete lease-epoche`). Ein Koordinator, der noch läuft, erfährt bei der nächsten Verlängerung von der Übernahme, bricht ab und verweist Anfragen ab dann an den Ersatz. Bis dahin können beide parallel arbeiten; die Epoche stoppt nur Teilaufträge bei Anbietern, die die neue schon gesehen haben, nicht die eigenen Modelle des Koordinators. Nach einer Übernahme gibt es keinen weiteren Ersatz.
- **Auftraggeber:** Er erfährt den Ersatz aus den Antworten des Koordinators (`substitute`) und fragt dort nach, wenn der Koordinator nicht antwortet oder den Auftrag nicht mehr kennt. Ein Knoten, der beendet wird, meldet dem Ersatz kein Ergebnis, damit er übernimmt; nach dem Neustart verweisen seine eigenen Aufträge auf den Ersatz.
- **Nicht umgesetzt:** Idempotenz über `(task_id, subtask_id)` (§ 7.3); unfertige Teilaufträge laufen beim Ersatz erneut. Feinere Prüfpunkte als je Teilaufgabe von `decompose`.

## 8. Protokoll und Schnittstellen

Neue Nachrichten und Felder (Versionierung wie bisher: neue optionale Payload-Felder sind kompatibel):

| Nachricht / Feld | Zweck |
|---|---|
| `TASK_BID` (bisher „ab Phase 3“) | optionales Gebot vor der Annahme: freie Kapazität, erwartete Laufzeit; der Koordinator kann mehrere Anbieter anfragen und den günstigsten nehmen |
| `VERIFY_REQUEST` (bisher „ab Phase 3“) | eigene Nachricht für Prüfungen statt `TASK_PROPOSE` mit `role: verifier` |
| Protokoll `/swarmainet/job/0.1` | asynchrone Aufträge: `JOB_SUBMIT`, `JOB_STATUS`, `JOB_RESULT`, `JOB_CANCEL` (umgesetzt, § 7.4) |
| Protokoll `/swarmainet/lease/0.1` | `LEASE_CHECKPOINT`, `LEASE_RENEW`, `LEASE_RESULT` (Koordinator → Ersatz), `LEASE_ACK` (umgesetzt, § 7.4) |
| `ProposePayload.job` | `{id, epoch}`: Auftrag und Lease-Epoche eines Teilauftrags (§ 7.3, umgesetzt) |
| `limits.thinking` | `"off"`: Antwort ohne Nachdenken, für Prüfer, Synthese und Planer auf den Tempostufen 1 und 2 (§ 4.3, umgesetzt) |
| `TRUST_ATTESTATION` | weiterhin zurückgestellt (§ 2.4) |

Gateway:

- `POST /v1/feedback` mit `{ "task_id": …, "good": true|false, "objective": false, "step": <index> }`: Rückmeldung zu einem eigenen Auftrag. Ohne `objective` Nutzerfeedback (§ 2.2, Rang 4, Gewicht ¼), mit `objective: true` ein geprüftes Ergebnis (Rang 1, volles Gewicht), wie es `swarmainet bench run` sendet. `step` bezeichnet einen Eintrag in `steps[]` der Antwort; ohne Angabe zählt das Endergebnis. Der Auftrag muss zu den letzten 1024 dieses Knotens gehören; je Schritt gilt eine Rückmeldung. Antworten: 204, 404 (Auftrag unbekannt), 409 (schon gemeldet), 400 (ungültiger Schritt, etwa ein Prüfer). In Stufe 1 umgesetzt.
- Mit `cooperation.selection: bandit` wählt der Modellname `swarmainet` über den Bandit (in Stufe 2 umgesetzt); `swarmainet/<muster>` erzwingt weiterhin ein Muster.
- `GET /api/profile`: Kompetenzprofil und Reglerzustand je Kategorie (Diagnose, „Regelungsstabilität“ im Messplan). Stufe 1 zeigt das Profil: Bewertung je Agent und Fähigkeit (`r`, `rd`, `sigma`, `games`) und Prüferstatistik (`hit`, `false_alarm`, `correct_ok`, `miss`); Stufe 2 ergänzt die Statistik des Bandits je Kategorie und Muster (`recipes`: `alpha`, `beta`, `tasks`, `tokens`), Stufe 3 die Regler (`controls`: je Kategorie `quality` mit `level` und `levels`, `cascade` mit `θ` in `output`). `first_token` zeigt die gemessenen Zeiten bis zum ersten Token je Agent (§ 4.4: `samples`, `p90` in Sekunden ab 5 Messungen, `at`).

Konfiguration (Entwurf; umgesetzt sind bisher `selection`, `exploration`, `min_feedback`, `targets` mit `quality`, `latency_p90_s` und `cascade_error` je Kategorie, `coordinate_for_others` und `feedback`):

```yaml
cooperation:
  selection: bandit              # bandit (Standard) | rules (bisheriges Verhalten)
  min_feedback: 20               # gewichtete Rückmeldungen je Kategorie, bevor der Bandit das Muster wählt (§ 3.5)
  exploration: 0.05
  targets:                       # Sollwerte je Kategorie
    code:  { quality: 0.9, latency_p90_s: 60 }
    math:  { quality: 0.95 }
    general: { quality: 0.85, latency_p90_s: 20, cascade_error: 0.05 }
  canary_share: 0.05
  coordinate_for_others: false   # Koordination für vertraute Peers anbieten (§ 7)
feedback:                        # Signale aus dem Alltag (§ 2.6)
  regenerate: true               # dieselbe Unterhaltung binnen 10 min noch einmal: vorige Antwort gilt als schlecht
  openwebui:                     # Bewertungen aus Open WebUI lesen (optional)
    url: http://127.0.0.1:3000
    api_key_file: ~/.swarmainet/openwebui.key   # API-Schlüssel eines Admin-Kontos
```

## 9. Datenschutz

- Profile, Rezeptstatistik und Reglerzustand sind lokal und enthalten keine Prompts, nur Kategorien, Agenten und Ergebnissignale.
- Prüfpunkte eines Auftrags (§ 7) enthalten Prompts und Teilergebnisse und unterliegen der Freigabeklasse des Auftrags.
- Asynchrone Aufträge (§ 7.4): Der Koordinator sieht den Auftrag im Klartext und hält die Antwort 24 Stunden in `jobs.json` (0600); der Auftraggeber hält seine eigenen Aufträge ebenfalls dort. Ein Ersatz hält Prüfpunkte nur im Speicher und verwirft Auftrag und Teilergebnisse, sobald das Ergebnis eintrifft.
- Canaries sind öffentliche Aufgaben ohne Bezug zu Nutzerdaten.

## 10. Gate und Messung

Das Gate ist die Kernhypothese (Messplan). Geprüft wird mit den Versuchsstufen des Messplans:

| Stufe | Inhalt | Voraussetzung |
|---|---|---|
| 1–2 | Einzelmodelle und feste Muster | Benchmark Runde 1 (erledigt, Deckeneffekt) |
| 3 | Bandit und PI-Regler gegen feste Muster und gegen das beste Einzelmodell mit Self-Consistency bei gleichem Budget | Umsetzung § 2–5, schwerere Aufgaben, **mindestens drei verschiedene Modellfamilien ohne Modellwechsel** |
| 4 | mehrere Koordinatoren, Ausfall eines Koordinators, simulierte manipulierte Bewertungen (ein Agent liefert absichtlich schlechte Ergebnisse oder Fehlalarme) | Umsetzung § 6–7 |

Kennzahlen zusätzlich zum Messplan: Konvergenz des Bandits (wie viele Aufträge bis zur stabilen Wahl), Regelungsstabilität (Schwingen des Aufwands), Anteil Exploration, Erkennungsdauer eines manipulierenden Agenten.

**Manipulationstests (Simulation, Stufe 6):** künstliche Agenten, Besetzung nach Profil, Kanarien mit 5 % (Neulinge 20 %) als einziges objektives Signal, fünf Startwerte mit je 1.500 Aufgaben (`internal/profile/manipulation_test.go`). Ein Ersteller, der `strength` 9 angibt, aber nur zu 10 % richtig liegt, war nach 6 bis 85 Aufgaben erkannt – ab dann bekam er in jedem Fenster von 50 Aufgaben höchstens 10 % – und bekam insgesamt 15 bis 42 von 1.500 Aufgaben. Ein Prüfer, der `strength` 9 angibt, aber immer `issues` meldet, wurde nie vertrauenswürdig, seine Urteile verschoben also nie eine Bewertung; als Prüfer rückte er nach 82 bis 495 Aufgaben nach hinten. Die erste Fassung der Regel (60 % einfache Trefferquote) ließ einen solchen Prüfer zufällig vertrauenswürdig werden; daher die ausgewogene Trefferquote (§ 2.2).

**Kanarien auf Hardware (2.12.2026):** 80 Aufträge mit fünf echten Modellen (Qwen3.8 Flash über vLLM, vier kleine Modelle über Ollama), Kanarienquote auf 25 % erhöht (Neulinge 50 %). Alle 49 Kanarien wurden beantwortet und verbucht. Sie passten zu den echten Textaufgaben: Flash 14/14 Kanarien und 37/37 echte Aufgaben, mathstral 0/1 und 1/3. Flash war in 33 der letzten 40 Aufträge Ersteller. mathstral, mangels anderer Familie als Prüfer besetzt, meldete bei echten Aufgaben 12 Fehlalarme, blieb aber unter der Vertrauensschwelle; sie drückten die Bewertung von Flash also nicht ([Bericht](../../bench/de/report-canary.md)).

**Gate erfüllt** (Entscheidung vom 6.12.2026) in der Form „starker Koordinator plus Spezialisten“ von Hypothese 2 ([Messplan](measurement-plan.md)); Stufe 3 und Hypothese 1 bleiben offen.

**Hinweis zum Stand:** Mit den derzeit verfügbaren Modellen (zwei Familien ohne Modellwechsel) ist Stufe 3 nicht aussagekräftig. Die Mechanismen lassen sich trotzdem bauen und mit Simulationen (künstliche Agenten mit bekannter Qualität) prüfen; die Messung des Gates folgt, sobald unterschiedlichere Modelle bereitstehen.

**Hypothese 2 (Team kleiner Spezialisten)** wird mit eigenen Aufbauten gemessen (Messplan, [Hypothese 2](measurement-plan.md#hypothese-2-team-kleiner-spezialisten)): die Spezialisten mit `decompose` gegen einen großen Generalisten und gegen jeden Spezialisten allein, auf gemischten, mehrteiligen Aufgaben ([Entwurf](../../bench/tasks-mix-draft.jsonl)). Kleine Spezialisten verschiedener Familien sind leichter zu bekommen als große Modelle, deshalb lindert diese Messung auch den Mangel an Vielfalt. Damit sie gut gelingt, fehlen noch zwei Dinge: ein Router, der mehr zuordnet als Code, Mathe und `general` (bisher eine Heuristik), und ein Planer, der das Kompetenzprofil der Agenten sieht und nicht nur die Namen ihrer Fähigkeiten.

## 11. Umsetzung in Stufen

1. ✅ **Kompetenzprofil und Signale:** Glicko-2 je Agent und Fähigkeit, Prüferbewertung, Signale aus Benchmark, Prüferurteil und `POST /v1/feedback`; Anzeige über `GET /api/profile`. Prüfbar mit künstlichen Agenten bekannter Qualität. Umgesetzt in `internal/profile`; Vorwissen aus `strength`, Prüferurteile je Schritt (`steps[].verdict`). Noch nicht: Paarvergleiche aus parallelen Mustern.
2. ✅ **Bandit über Rezepte** mit der heutigen Auswahl als Vorwissen, und Muster **Kaskade**. Umgesetzt mit festen Regeln für „unsicher“ (§ 5); Ersteller und Prüfer nach Profil besetzt (§ 3.2); Opt-in über `cooperation.selection: bandit`, seit 16.12.2026 Standard mit Mindestzahl an Rückmeldungen je Kategorie (§ 3.5).
3. ✅ **PI-Regler** für den Prüfaufwand je Kategorie, dazu der Regler für `θ` mit Kriterium 3 der Kaskade (§ 4.2, § 5). Latenz-Regler umgesetzt (§ 4.3).
4. ✅ **Task-Graph**: Planer, Zerlegen und Verteilen, Synthese. Muster `decompose`, nur auf Wunsch (§ 6). Noch nicht: Wahl durch den Bandit, verschachtelte Zerlegung.
5. ✅ **Asynchrone Aufträge und Lease-Koordinator**, Ausfalltests (§ 7.4): Ausfall und Rückkehr des Koordinators über drei Knoten in Tests, Ausfall auf Hardware mit echten Lease-Zeiten. Noch nicht: Idempotenz über Teilauftrags-IDs.
6. ✅ **Canary-Aufgaben** und Manipulationstests (§ 2.3, § 10): Kanarien für Ersteller und Prüfer, Manipulationstests als Simulation, Kanarien auf Hardware mit echten Modellen geprüft; Vertrauen in Prüfer nach ausgewogener Trefferquote. Code-Kanarien mit der Sandbox umgesetzt (Phase 4) und auf Hardware geprüft. Noch nicht: Manipulationstests auf Hardware.

Jede Stufe bleibt hinter `cooperation.selection: rules` abschaltbar, damit das bisherige Verhalten als Vergleich erhalten bleibt.

## 12. Offene Fragen

1. **Kalibrierung:** Wie werden Sollwerte und Reglerparameter je Kategorie festgelegt? Vorschlag: Startwerte aus dem Benchmark, dann über Stufe 3 justieren.
2. **Prüfer ohne Ground Truth:** Im Alltag fehlt meist ein objektives Signal. Wie stark darf das Prüferurteil allein das Profil verschieben, ohne dass sich Prüfer-Fehlurteile festsetzen?
3. **Rezeptraum:** Welche Rezepte gehören in den Startsatz je Kategorie, und wann wird ein neues Rezept aufgenommen?
4. **Koordination für andere:** Darf ein Knoten auch für nicht vertraute Peers koordinieren (offenes Netz)? Dann sieht er das Gesamtbild fremder Aufträge.
5. Aus dem Gesamtkonzept: Ab wann lohnt ein zusätzlicher Peer aus Qualitätsgründen und nicht nur wegen Kapazität?
