# Fachgebiete: Modelle mit unterschiedlichen Schwerpunkten (Entwurf)

[English](../domains.md) · **Deutsch**

Stand: **Entwurf** vom 2.1.2027, nichts davon ist umgesetzt, soweit § 1 es nicht sagt. Offene Fragen in § 7.

**Idee:** Zwei etwa gleich starke Modelle erreichen zusammen mehr, wenn sie **Verschiedenes** können. Jemand möchte ein Programm, das Rechnungen mit Umsatzsteuer verbucht: Ein Programmiermodell schreibt sauberen Code, irrt sich aber vielleicht bei den Buchungsregeln; ein Finanzmodell kennt die Regeln, programmiert aber schlechter. Zwei Programmiermodelle würden einander hier wenig helfen ([Hypothese 3](measurement-plan.md#hypothese-3-unterschiedliche-schwerpunkte)).

## 1. Was heute geht und was fehlt

| Schritt | Heute |
|---|---|
| Fachgebiet eintragen | möglich: `skills: [general, domain.finance]`, Stärke über `strengths: {domain.finance: 8}` |
| Zerlegen (`decompose`) | der Planer sieht `domain.finance` in der Liste der Fähigkeiten und kann es für eine Teilaufgabe nutzen |
| Erkennen | fehlt: Eine Frage zur Buchhaltung gilt als `general`, eine Buchhaltungssoftware in Python nur als `code.python` |
| Trennung | falsch: Verglichen wird nur der Teil vor dem Punkt, ein Modell mit `domain.medicine` gilt für `domain.finance` also als fast so geeignet wie eines, das sich mit Finanzen auskennt |
| Zwei Gebiete zugleich | fehlt: Eine Anfrage hat genau eine Fähigkeit |
| Zusammenarbeit | fehlt: kein Muster, in dem das Fachmodell die Regeln liefert und prüft und das Programmiermodell den Code |

## 2. Namen

1. Fachgebiete heißen `domain.<gebiet>`. Gemeinsames Grundvokabular: `domain.finance` (Buchhaltung, Steuern, Versicherung), `domain.law`, `domain.medicine`, `domain.engineering` (Maschinenbau, Elektrotechnik, Bau), `domain.science`. Freie Namen bleiben erlaubt.
2. **Gebiete sind getrennt.** Unterhalb von `domain` gilt nur dasselbe Gebiet oder eine Verfeinerung davon als verwandt (`domain.finance` und `domain.finance.tax`), nie ein Nachbargebiet. Das betrifft die Besetzung und das Kompetenzprofil, das sonst auf die am häufigsten gemessene Fähigkeit desselben Bereichs ausweicht. Bei `code` bleibt die Verwandtschaft: Wer gut in Java programmiert, ist oft auch in C# brauchbar.
3. Ein Agent ohne passendes Gebiet bleibt wie heute über `general` verfügbar.

## 3. Erkennen

1. Eine Anfrage behält ihre eine Fähigkeit (`skill`) und KANN zusätzlich **ein** Fachgebiet (`domain`) bekommen. Buchhaltungssoftware in Python: `skill: code.python`, `domain: domain.finance`. Eine reine Buchungsfrage: `skill: domain.finance`.
2. **Regeln** zuerst, wie bei der Aufgabenart ([Kooperation](cooperation.md) § 3.4): Eindeutige Fachbegriffe entscheiden allein, mehrdeutige Wörter nur zusammen. Im Zweifel kein Gebiet: Ein übersehenes Gebiet kostet die Chance auf eine bessere Antwort, ein falsches holt ein ungeeignetes Modell dazu.
3. **Router-Modell**, falls eingestellt: Sein Schema bekommt ein zweites Feld mit der festen Liste der Gebiete und `none`. Gefragt wird wie heute nur ein eigenes oder vertrautes Modell.
4. Der Client KANN das Gebiet selbst nennen (`X-SwarmAiNet-Domain`).
5. Ohne einen Agenten, der das Gebiet anbietet, bleibt das Erkennen ohne Wirkung, und die Anfrage läuft wie heute.
6. Beispiele mit Mindestquote wie in `TestRouteExamples`; Anfragen ohne Gebiet dürfen im Testsatz nie eines bekommen.

## 4. Arbeitsteilung: Muster `consult`

Für Anfragen mit Fähigkeit **und** Fachgebiet, für die verschiedene Modelle die besten sind:

1. **Vorgaben** (Fachmodell): die Regeln, die die Lösung einhalten muss, als kurze nummerierte Liste mit zwei bis fünf Prüffällen mit konkreten Zahlen. Kein Code. Höchstens 1.500 Tokens.
2. **Lösung** (Programmiermodell): bekommt die Anfrage und die Liste und schreibt das Programm.
3. **Prüfung**, parallel: Das Fachmodell prüft die Lösung gegen seine Liste – nur den Inhalt, nicht den Stil. Ist eine Sandbox vorhanden, laufen auch die Prüffälle ([Kooperation](cooperation.md) § 2.5). Den Code prüft ein Modell aus einer anderen Familie als das Programmiermodell; das darf das Fachmodell selbst sein, dann bleibt es bei einer Prüfung.
4. **Nachbesserung** nur bei Mängeln, durch das Programmiermodell, einmal.

Die Prüffälle stammen von einem Modell und können falsch sein. Ein gescheiterter Prüffall ist deshalb ein Hinweis für die Nachbesserung und kein Beweis, und er zählt nicht als objektives Signal für das Kompetenzprofil.

**Wann nicht:** Ist derselbe Agent in beidem der beste, entfällt `consult`; er würde sich nur wiederholen. „Besser“ richtet sich nach der gemessenen Bewertung, falls vorhanden, sonst nach der Angabe (`strengths`, und eine eingetragene Fähigkeit vor `general`). Der Abstand muss mindestens 2 Stärkestufen betragen, sonst lohnt der Aufwand nicht.

**Aufwand:** etwa drei bis vier Aufrufe statt einem, meist kurze. Das Muster ist deshalb zuerst aus und nur als `swarmainet/consult` wählbar. Erst wenn die Messung (§ 6) einen Nutzen zeigt, bekommt der Bandit es als Rezept.

**Reine Fachfragen** brauchen kein neues Muster: Das Fachmodell antwortet, ein Modell einer anderen Familie prüft.

## 5. Vertrauen und Grenzen

- **Freigabeklasse** unverändert. Fachanfragen enthalten oft persönliche Daten; das Erkennen erweitert nie den Kreis der Modelle.
- **Selbstauskunft:** `domain.medicine` ist eine Behauptung wie jede Fähigkeit. Im offenen Netz decken Kanarien heute nur Rechnen und Code ab; ein Gebiet ohne gemessene Ergebnisse von einem fremden Knoten DARF ein eigenes oder vertrautes Modell NICHT verdrängen.
- **Keine Beratung:** Steuerliche, rechtliche und medizinische Antworten können trotz Prüfung falsch sein. Die Antwort nennt wie heute die beteiligten Modelle; ob es einen zusätzlichen Hinweis braucht, ist offen (§ 7).
- **Protokoll:** Die Teilaufträge laufen mit den vorhandenen Rollen und Fähigkeiten. Eine neue Nachricht ist nicht nötig.

## 6. Hilft es? Messung

Aufbauten A, B und C von [Hypothese 3](measurement-plan.md#hypothese-3-unterschiedliche-schwerpunkte). Nötig sind:

1. **Ein Fachmodell** von ähnlicher Stärke wie das Programmiermodell und ein Beleg, dass es in seinem Gebiet wirklich besser ist. Ein Modell ist kein Finanzexperte, weil es so heißt. Erster Schritt daher: beide allein an Fachfragen. Ist das Fachmodell nicht klar besser, endet der Vergleich dort.
2. **Aufgaben anderer,** die beides brauchen: Fachfragen, deren Lösung eine Rechnung oder ein Programm mit prüfbarem Ergebnis ist. Kandidaten sind öffentliche Finanz-Datensätze mit Rechenaufgaben, etwa FinQA; Lizenz, Schwierigkeit und Eignung sind noch zu prüfen.
3. Probelauf mit etwa 20 Aufgaben, danach Entscheidung, wie bisher.

**Reihenfolge:** § 2 (Trennung) ist eine Korrektur und für sich sinnvoll. Danach folgt § 3. § 4 erst, wenn Punkt 1 ein geeignetes Fachmodell gefunden hat; sonst wäre es ein Muster ohne Anwendung.

## 7. Offene Fragen

1. Welche Gebiete sind zuerst wichtig? Finanzen ist das Beispiel; das Vokabular in § 2 ist ein Vorschlag.
2. Gibt es ein lokales Finanzmodell mit etwa 30 Milliarden Parametern, das heutige Generalisten in seinem Gebiet schlägt? Falls nicht: Wäre ein Generalist mit eigener Dokumentsuche (Gesetze, Kontenrahmen) das bessere „Fachmodell“?
3. Soll das Fachmodell das fertige Programm sehen oder nur die Ergebnisse seiner Prüffälle? Letzteres ist günstiger, findet aber weniger Fehler.
4. Gehört unter steuerliche, rechtliche und medizinische Antworten ein Hinweis?
