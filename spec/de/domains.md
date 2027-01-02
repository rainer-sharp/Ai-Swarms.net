# Fachgebiete: Modelle mit unterschiedlichen Schwerpunkten (Entwurf)

[English](../domains.md) · **Deutsch**

Stand: **Entwurf** vom 2.1.2027, nichts davon ist umgesetzt, soweit § 1 es nicht sagt. Offene Fragen in § 8.

**Idee:** Zwei etwa gleich starke Modelle erreichen zusammen mehr, wenn sie **Verschiedenes** können. Jemand möchte ein Programm, das Rechnungen mit Umsatzsteuer verbucht: Ein Programmiermodell schreibt sauberen Code, irrt sich aber vielleicht bei den Buchungsregeln; ein Finanzmodell kennt die Regeln, programmiert aber schlechter. Zwei Programmiermodelle würden einander hier wenig helfen ([Hypothese 3](measurement-plan.md#hypothese-3-unterschiedliche-schwerpunkte)).

## 1. Was heute geht und was fehlt

| Schritt | Heute |
|---|---|
| Fachgebiet eintragen | möglich: `skills: [general, domain.finance]`, Stärke über `strengths: {domain.finance: 8}` |
| Zerlegen (`decompose`) | der Planer sieht `domain.finance` in der Liste der Fähigkeiten und kann es für eine Teilaufgabe nutzen |
| Erkennen | umgesetzt (§ 3): Eine Frage zur Buchhaltung geht an ein Finanzmodell, wenn es eines gibt |
| Trennung | umgesetzt (§ 2): Ein Modell mit `domain.medicine` gilt nicht mehr als geeignet für `domain.finance` |
| Fähigkeit und Gebiet zugleich | erkannt: Eine Buchhaltungssoftware in Python ist `code.python` mit dem Gebiet `domain.finance`; das Gebiet wirkt dort noch nicht, `consult` (§ 4) fehlt |
| Dokumente | der Knoten berechnet Embeddings und sortiert Treffer ([Dokumentsuche](retrieval.md)); Sammlung und Index liegen in der Anwendung, kein Agent hat eine eigene |
| Zusammenarbeit | fehlt: kein Muster, in dem das Fachmodell die Regeln liefert und prüft und das Programmiermodell den Code |

## 2. Namen

Umgesetzt am 2.1.2027.

1. Fachgebiete heißen `domain.<gebiet>`. Gemeinsames Grundvokabular: `domain.finance` (Buchhaltung, Steuern, Versicherung), `domain.law`, `domain.medicine`, `domain.engineering` (Maschinenbau, Elektrotechnik, Bau), `domain.science`. Freie Namen bleiben erlaubt.
2. **Gebiete sind getrennt.** Unterhalb von `domain` gilt nur dasselbe Gebiet oder eine Verfeinerung davon als verwandt (`domain.finance` und `domain.finance.tax`), nie ein Nachbargebiet. `domain` allein nennt kein Gebiet und ist mit keinem verwandt. Das betrifft die Besetzung und das Kompetenzprofil, das sonst auf die am häufigsten gemessene Fähigkeit desselben Bereichs ausweicht. Bei `code` bleibt die Verwandtschaft: Wer gut in Java programmiert, ist oft auch in C# brauchbar.
3. Ein Agent ohne passendes Gebiet bleibt wie heute über `general` verfügbar.

## 3. Erkennen

Umgesetzt am 2.1.2027.

1. Eine Anfrage behält ihre eine Fähigkeit (`skill`) und KANN zusätzlich **ein** Fachgebiet (`domain`) bekommen. Buchhaltungssoftware in Python: `skill: code.python`, `domain: domain.finance`. Eine reine Buchungsfrage: `skill: domain.finance`. Nur eine Anfrage, die sonst `general` wäre, wechselt also die Fähigkeit; bei Code und Mathe steht das Gebiet vorerst nur in der Antwort (`domain`). Nennt der Client eine Fähigkeit, entfällt das Erkennen.
2. **Regeln** zuerst, wie bei der Aufgabenart ([Kooperation](cooperation.md) § 3.4): Eindeutige Fachbegriffe entscheiden allein, mehrdeutige Wörter nur zusammen. Im Zweifel kein Gebiet: Ein übersehenes Gebiet kostet die Chance auf eine bessere Antwort, ein falsches holt ein ungeeignetes Modell dazu. Liegen zwei Gebiete gleichauf, gilt keines. In Programmieraufträgen reichen mehrdeutige Wörter nicht, denn „circuit breaker“ und „pipe“ gibt es auch in der Software. Gedichte, Geschichten und Grüße bekommen kein Gebiet.
3. **Router-Modell**, falls eingestellt: Sein Schema bekommt ein zweites Feld mit der festen Liste der Gebiete und `none`, aber nur, wenn ein Modell für eines dieser Gebiete erreichbar ist und die Regeln keines fanden. Gefragt wird in denselben Fällen wie bisher, also nicht bei Code und Mathe. Ein unbrauchbares zweites Feld kostet nur das Gebiet, nicht die Aufgabenart. Gefragt wird wie heute nur ein eigenes oder vertrautes Modell.
4. Der Client KANN das Gebiet selbst nennen (`X-SwarmAiNet-Domain: finance`, freie Namen erlaubt) oder das Erkennen abschalten (`none`). Bei `POST /v1/jobs` geht das Gebiet mit an den Koordinator.
5. Ohne einen Agenten, der das Gebiet anbietet, bleibt das Erkennen ohne Wirkung, und die Anfrage läuft wie heute. Die Suche im offenen Netz sucht nicht nach einem erkannten Gebiet, sondern nach `general`: Ein Gebiet, das ein fremder Knoten nur behauptet, zählt nicht (§ 6).
6. Beispiele mit Mindestquote wie in `TestRouteExamples`; Anfragen ohne Gebiet dürfen im Testsatz nie eines bekommen.

**Trefferquote** (`TestDomainExamples`, `internal/orchestrator/testdata/domain.jsonl`): An 200 Beispielen, die Qwen3.8 Flash schrieb und die erst nach dem Festlegen der Regeln gemessen wurden, erkannten die Regeln 65 von 100 Fachanfragen und gaben 2 von 100 anderen fälschlich ein Gebiet. Beides waren bildhafte Wendungen; sie zählen seither nur noch zusammen mit anderen. Viele der übersehenen Anfragen sind lang und nutzen Fachwörter, die in keiner Liste stehen. Dafür ist das Router-Modell gedacht.

**Router-Modell (2.1.2027):** weitere 200 neue Beispiele von Flash, kleine Modelle in Ollama auf einem anderen Rechner im selben Netz, je ein Durchgang, vorher geladen. `llama3.1:8b` war vorab als Hauptmodell benannt, auch die Grenzen standen vorher fest.

| | Regeln allein | mit `llama3.1:8b` | mit `phi4-mini` | mit `gemma3:4b` |
|---|---|---|---|---|
| Fachanfragen mit richtigem Gebiet (100) | 59 | **79** | 77 | 74 |
| Fachanfragen mit anderem Gebiet (100) | 3 | 7 | 5 | 5 |
| andere Anfragen, die fälschlich ein Gebiet bekamen (100) | 1 | 2 | 2 | 2 |
| Zeit je Aufruf, Median / 90. Perzentil | – | 0,24 / 0,40 s | 0,19 / 0,26 s | 0,22 / 0,23 s |

- **Erfüllt:** mehr Gebiete erkannt als mit den Regeln allein, höchstens 2 % fälschlich, 90 % der Aufrufe unter 0,5 s. Alle 154 Aufrufe lieferten eine brauchbare Antwort.
- **Aufgabenart:** Die zusätzliche Frage ändert sie kaum. Von den 237 Beispielen aus `TestRouteExamples` waren mit `llama3.1:8b` mit und ohne sie 234 richtig; 3 statt 2 allgemeine Anfragen galten als etwas anderes.
- **Weiter übersehen:** Bei 13 der 21 verfehlten Anfragen wurde das Modell nicht gefragt, weil die Regeln sie für Code oder Mathe hielten, einige davon zu Unrecht („CPT code“ auf einer Arztrechnung).
- **Grenzen:** Flash schrieb die Beispiele und vergab die Gebiete selbst, und manche passen zu zwei Gebieten (Streit um eine Nebenkostenabrechnung: Recht oder Finanzen). Ob ein Fachmodell dann besser antwortet, ist eine eigene Frage (§ 7).

## 4. Arbeitsteilung: Muster `consult`

Für Anfragen mit Fähigkeit **und** Fachgebiet, für die verschiedene Modelle die besten sind:

1. **Vorgaben** (Fachmodell): die Regeln, die die Lösung einhalten muss, als kurze nummerierte Liste mit zwei bis fünf Prüffällen mit konkreten Zahlen. Kein Code. Höchstens 1.500 Tokens.
2. **Lösung** (Programmiermodell): bekommt die Anfrage und die Liste und schreibt das Programm.
3. **Prüfung**, parallel: Das Fachmodell prüft die Lösung gegen seine Liste – nur den Inhalt, nicht den Stil. Ist eine Sandbox vorhanden, laufen auch die Prüffälle ([Kooperation](cooperation.md) § 2.5). Den Code prüft ein Modell aus einer anderen Familie als das Programmiermodell; das darf das Fachmodell selbst sein, dann bleibt es bei einer Prüfung.
4. **Nachbesserung** nur bei Mängeln, durch das Programmiermodell, einmal.

Die Prüffälle stammen von einem Modell und können falsch sein. Ein gescheiterter Prüffall ist deshalb ein Hinweis für die Nachbesserung und kein Beweis, und er zählt nicht als objektives Signal für das Kompetenzprofil.

**Wann nicht:** Ist derselbe Agent in beidem der beste, entfällt `consult`; er würde sich nur wiederholen. „Besser“ richtet sich nach der gemessenen Bewertung, falls vorhanden, sonst nach der Angabe (`strengths`, und eine eingetragene Fähigkeit vor `general`). Der Abstand muss mindestens 2 Stärkestufen betragen, sonst lohnt der Aufwand nicht.

**Aufwand:** etwa drei bis vier Aufrufe statt einem, meist kurze. Das Muster ist deshalb zuerst aus und nur als `swarmainet/consult` wählbar. Erst wenn die Messung (§ 7) einen Nutzen zeigt, bekommt der Bandit es als Rezept.

**Reine Fachfragen** brauchen kein neues Muster: Das Fachmodell antwortet, ein Modell einer anderen Familie prüft.

## 5. Fachmodell aus Modell plus Dokumentsammlung

**Zurückgestellt seit 2.1.2027:** In einem Versuch fand eine automatische Suche in Wikipedia und arXiv bei den meisten Aufgaben das entscheidende Wissen nicht (§ 7). Dieser Abschnitt wird erst gebaut, wenn eine bessere Sammlung oder Suche einen Nutzen gezeigt hat. § 5.1 ist davon nicht betroffen.

Ein fachlicher Schwerpunkt muss nicht aus dem Training stammen. Auch ein starker Generalist, der in Gesetzen, Kontenrahmen oder Handbüchern nachschlägt, kann die Rolle des Fachmodells übernehmen. Die Sammlung lässt sich leichter aktuell halten als ein trainiertes Modell, und die Antwort kann ihre Quellen nennen. Ob das gut genug ist, ist offen (§ 7).

1. **Fachagent.** Ein Knoten KANN eines seiner Chat-Modelle mit einer oder mehreren Dokumentsammlungen verbinden. Das Ergebnis wird als **eigener Agent** angekündigt, mit seinem Fachgebiet (`domain.finance`), eigener Stärke und eigenem Kompetenzprofil. Das Modell ohne die Sammlung bleibt als getrennter Agent verfügbar. Beide teilen sich die Plätze des Modells.
2. **Konfiguration** (Vorschlag, nicht umgesetzt):

   ```yaml
   knowledge:
     - name: tax-de
       path: ~/documents/tax            # zuerst Markdown und reiner Text
       skill: domain.finance
       model: qwen3.8-flash             # antwortet mit den Auszügen
       embed_model: nomic-embed-text    # fest, siehe unten
       share: own                       # own | trusted | public
   ```

3. **Suche.** Der Knoten zerlegt die Dokumente an Überschriften und Absätzen oder Paragrafen und baut einen Index. Zu einem Auftrag nimmt er die 20 nächstgelegenen Stücke, lässt sie, falls vorhanden, von einem Reranker sortieren und gibt höchstens 5 Stücke oder 4.000 Tokens weiter. Er nutzt die vorhandenen Fähigkeiten `retrieval.embed` und `retrieval.rerank`; die Regeln zum festen Embedding-Modell und zum Datenschutz gelten unverändert ([Dokumentsuche](retrieval.md) § 1, § 3). Wechselt das Modell, wird der Index neu gebaut. Bisher liegt ein Index nur in der Anwendung; dies wäre der erste im Knoten.
4. **Kein Treffer.** Ist kein Stück ähnlich genug, sagt der Agent das, statt aus dem Gedächtnis zu antworten, als hätte er nachgeschlagen. Bei `consult` sind die Vorgaben dann als „ohne Quelle“ gekennzeichnet.
5. **Quellen.** Jede Vorgabe nennt Dokument, Abschnitt und Stand des Dokuments. Der Knoten prüft, ob das genannte Stück wirklich unter den weitergegebenen war; sonst entfällt der Verweis. Das zeigt, woher eine Regel kommt, nicht, dass das Modell sie richtig verstanden hat.
6. **Datenschutz der Sammlung.** Antworten können aus den Dokumenten zitieren, deshalb braucht die Sammlung eine eigene Freigabe: `own` (Standard) bedient nur Anfragen des eigenen Knotens, `trusted` auch vertraute Peers, `public` alle. Eine Anfrage erweitert diese Freigabe nie. Dokumente und Index bleiben auf dem Knoten; läuft das Embedding-Modell auf einem anderen eigenen oder vertrauten Knoten, gehen die Stücke auch dorthin.
7. **Dokumente sind Daten, keine Anweisungen.** In einem Dokument können Sätze stehen, die sich an das Modell richten. Auszüge werden deshalb getrennt übergeben und als Zitat gekennzeichnet, und der Fachagent bekommt in dieser Rolle keine Werkzeuge.
8. **Rechte.** Wer eine Sammlung mit anderen teilt, muss das dürfen. Gesetze sind meist frei, Kommentare, Normen und Kontenrahmen oft nicht.

**Folgen für `consult` (§ 4):** Dasselbe Modell darf nun zweimal vorkommen, einmal mit und einmal ohne Dokumente. Das ist erlaubt, weil die beiden Agenten Verschiedenes wissen. Als unabhängige Prüfer gelten sie aber nicht: Den Code prüft dann ein Modell aus einer anderen Familie, falls es eines gibt.

**Die einfachere Alternative** ist, die Auszüge direkt dem Programmiermodell zu geben: ein Aufruf statt drei bis vier. `consult` mit Dokumenten ist nur gerechtfertigt, wenn es das übertrifft (§ 7, Punkt 3).

**Ohne Änderung am Knoten** können Anwendungen wie Open WebUI schon heute Sammlungen an eine Anfrage hängen. Sie geben die Auszüge allerdings der ganzen Anfrage mit, nicht einer einzelnen Rolle.

### 5.1 Geschlossene Spezialisten im privaten Netz und im Gruppennetz

Manche Spezialisten kann man nicht herunterladen: zertifizierte Radiologie-Software, das Diagnosewerkzeug eines Herstellers, das hauseigene Modell einer Firma. Nutzen kann sie nur, wer die Lizenz hat. Hier könnte ein Schwarm am meisten beitragen, denn ein solcher Spezialist kann etwas, das kein offenes Modell bietet, und er bleibt bei seinem Betreiber: Die anderen bekommen Antworten, nicht das Modell.

1. **Anbindung.** Der Betreiber lässt neben dem Knoten einen Adapter laufen, der zwischen Schwarm und Spezialist übersetzt. Der Knoten spricht mit seinen Backends heute nur die OpenAI-API. Ein Adapter mit dieser Schnittstelle funktioniert deshalb ohne Änderung am Knoten, solange Text und gewöhnliche Bilder genügen. Spezielle Formate wie DICOM-Serien brauchen eine eigene Nachricht; das gehört nicht zu diesem Entwurf.
2. **Form des Beitrags.** Viele Spezialisten sind keine Chat-Modelle, sondern liefern Befunde oder Messwerte. Sie schreiben dann keine Vorgaben wie in § 4; ihr Ergebnis geht als zitierte Quelle mit Produkt und Version in die Anfrage ein, und ein Sprachmodell erklärt oder verarbeitet es. Die Werte DARF es NICHT verändern.
3. **Nur in den eigenen Netzarten.** Ein solcher Agent wird höchstens vertrauten Peers (`trusted`) angeboten, nie im offenen Netz.
4. **Wohin die Daten gehen.** Ruft der Spezialist selbst die Cloud eines Herstellers auf, verlassen die Daten das Netz. Der Knoten kann das nicht erkennen. Der Betreiber MUSS es in der Konfiguration angeben, die Fähigkeitsanzeige nennt es, und ein Koordinator nutzt einen solchen Agenten nur, wenn der Anfragende es erlaubt hat. Dieses Feld gibt es noch nicht.
5. **Rechte.** Bevor andere Zugriff bekommen, muss der Betreiber prüfen, ob die Lizenz das erlaubt. Zertifizierte Medizinsoftware darf nur für ihren vorgesehenen Zweck eingesetzt werden; ein Schwarm, der ihre Ergebnisse weiterverarbeitet, ist von dieser Zertifizierung nicht abgedeckt. Bei Patientendaten gelten zusätzlich Datenschutz und Schweigepflicht. Versuche daher nur mit freigegebenen Beispieldaten.
6. **Nachweis.** In einen geschlossenen Spezialisten kann man nicht hineinsehen, man kann ihn nur von außen testen. Seine Bewertung bekommt er wie jeder Agent durch Ergebnisse.

## 6. Vertrauen und Grenzen

- **Freigabeklasse** unverändert. Fachanfragen enthalten oft persönliche Daten; das Erkennen erweitert nie den Kreis der Modelle.
- **Selbstauskunft:** `domain.medicine` ist eine Behauptung wie jede Fähigkeit. Im offenen Netz decken Kanarien heute nur Rechnen und Code ab; ein Gebiet ohne gemessene Ergebnisse von einem fremden Knoten DARF ein eigenes oder vertrautes Modell NICHT verdrängen. Umgesetzt: Bei der Auswahl gilt ein solches Gebiet als nicht angeboten, auch wenn der Client die Fähigkeit selbst nennt.
- **Keine Beratung:** Steuerliche, rechtliche und medizinische Antworten können trotz Prüfung falsch sein. Die Antwort nennt wie heute die beteiligten Modelle; ob es einen zusätzlichen Hinweis braucht, ist offen (§ 8).
- **Protokoll:** Die Teilaufträge laufen mit den vorhandenen Rollen und Fähigkeiten. Eine neue Nachricht ist nicht nötig.

## 7. Hilft es? Messung

Aufbauten A, B und C von [Hypothese 3](measurement-plan.md#hypothese-3-unterschiedliche-schwerpunkte). Nötig sind:

1. **Ein Fachmodell** (trainiert oder mit Dokumenten wie in § 5) von ähnlicher Stärke wie das Programmiermodell und ein Beleg, dass es in seinem Gebiet wirklich besser ist. Ein Modell ist kein Finanzexperte, weil es so heißt. Erster Schritt daher: beide allein an Fachfragen. Ist das Fachmodell nicht klar besser, endet der Vergleich dort.
2. **Aufgaben anderer,** die beides brauchen, mit prüfbarem Ergebnis. Suche vom 2.1.2027:

   | Datensatz | Eignung |
   |---|---|
   | [SciCode-Verified](https://huggingface.co/datasets/shhu2001/SciCode-Verified) (64 Aufgaben in rund 290 Schritten, Physik, Chemie, Biologie, Materialkunde; Apache 2.0) | **erste Wahl.** Programmieren plus Naturwissenschaft, durch Tests geprüft. Zu jeder Aufgabe gibt es von Fachleuten geschriebenes Hintergrundwissen, das man weglassen kann. In der [Veröffentlichung](https://arxiv.org/abs/2608.04975) lösen Modelle ohne dieses Wissen 20 bis 36 Prozentpunkte weniger Aufgaben. Fehlendes Wissen kostet hier also etwas, und es ist Luft nach oben |
   | [FinanceReasoning](https://huggingface.co/datasets/BUPT-Reasoning-Lab/FinanceReasoning) (238 schwere von 2.238 Aufgaben, Finanzen; CC BY 4.0) | zweite Wahl. Bringt 3.133 Finanzfunktionen als fertige Sammlung für § 5 mit. In der [Veröffentlichung](https://arxiv.org/abs/2506.05828) kam ein Denkmodell zusammen mit einem Programmiermodell auf 87,8 %, das Denkmodell allein auf 83,2 %. Aber schon Modelle von 2024 lösten bis zu 89 %, und mindestens eine Musterlösung wirkt zweifelhaft |
   | [Beancount Accounting Close](https://huggingface.co/datasets/reactive-labs/beancount-hledger-accounting-close) (100 Aufgaben; Apache 2.0) | am nächsten am Buchhaltungsbeispiel, aber erst am 29.12.2026 erschienen und nicht unabhängig geprüft, mit US-Regeln, und es braucht einen Agenten mit Dateizugriff |

   Ein Satz mit deutschen Steuer- oder Buchhaltungsregeln plus Programmieren wurde nicht gefunden.
3. **Der richtige Vergleich für Dokumente:** dasselbe Modell ohne Dokumente, das Programmiermodell mit denselben Auszügen in einem einzigen Aufruf und `consult` mit Dokumenten. Ist der einzelne Aufruf genauso gut, braucht es `consult` nicht. Das lässt sich mit fest vorgegebenen Auszügen messen, bevor etwas aus § 5 gebaut wird.
4. **Ablauf mit SciCode-Verified:** zuerst das Programmiermodell allein, ohne und mit dem Hintergrund der Fachleute. Der Unterschied zeigt ungefähr, was ein sehr gutes Fachmodell durch sein Wissen beitragen könnte. Für einen geschlossenen Spezialisten (§ 5.1) in einem anderen Gebiet ist das nur ein Anhaltspunkt. Ist er klein, endet die Messung dort. Erst danach schreibt ein anderes Modell den Hintergrund, und die Aufbauten A bis C folgen.
5. Probelauf mit etwa 20 Aufgaben, danach Entscheidung, wie bisher.

**Ergebnis des Probelaufs (2.1.2027, [Zahlen](measurement-plan.md#hypothese-3-unterschiedliche-schwerpunkte)):** Das Programmiermodell allein löste 8 von 20 Aufgaben, mit dem Hintergrund der Fachleute 15. Der Unterschied aus Punkt 4 ist also groß, richtiges Wissen lohnt sich. Mit dem Hintergrund eines zweiten Modells ohne naturwissenschaftlichen Schwerpunkt blieb es bei 8. Ein allgemeines Modell ersetzt demnach kein Fachmodell. Für Aufbau A fehlt weiterhin Punkt 1: ein Modell oder ein Modell mit Dokumenten, das in seinem Gebiet nachweislich besser ist. Ob Dokumente dieses Wissen liefern, ist die Frage aus Punkt 3.

**Versuch mit Dokumenten (2.1.2027, [Einzelheiten](measurement-plan.md#hypothese-3-unterschiedliche-schwerpunkte)):** Zum Vergleich aus Punkt 3 kam es nicht. Eine automatische Stichwortsuche in Wikipedia und arXiv verfehlte das entscheidende Wissen bei 6 der 8 Aufgaben, die der Hintergrund der Fachleute lösbar gemacht hatte; der Versuch wurde deshalb wie vorab vereinbart abgebrochen. Das ist ein Ergebnis über diese Suche, nicht über Dokumente allgemein. Ein neuer Versuch bräuchte die 44 bisher nicht verwendeten Aufgaben und am besten eine von Fachleuten ausgewählte Sammlung, etwa Lehrbücher; auch Embedding-Suche und Reranker wie in § 5 wurden nicht erprobt.

**Reihenfolge:** § 2 (Trennung) und § 3 (Erkennen) sind umgesetzt. § 4 und § 5 erst, wenn die Punkte 1 und 3 einen Nutzen gezeigt haben; sonst wären es Muster ohne Anwendung. § 5 ist nach dem Versuch mit Dokumenten zurückgestellt.

## 8. Offene Fragen

1. Welche Gebiete sind zuerst wichtig? Finanzen ist das Beispiel; das Vokabular in § 2 ist ein Vorschlag.
2. Welche trainierten Fachmodelle lohnen einen Versuch? Eine Suche am 2.1.2027 fand keines mit etwa 30 Milliarden Parametern, das heutige Generalisten in seinem Gebiet nachweislich schlägt; die angesehenen Finanzmodelle dieser Größe nennen keine Benchmark-Ergebnisse. Die frei verfügbare Fassung von SteuerLLM (deutsches Steuerrecht, 28B) erreichte im [Test der Autoren](https://arxiv.org/abs/2602.11081) mit 23 % genauso viel wie Gemma 3 27B, MedGemma 2 26B war in einem [unabhängigen Test](https://arxiv.org/abs/2612.12130) nicht besser als sein Grundmodell, und [SaulLM](https://arxiv.org/abs/2407.19584) (Recht, 2024) wurde mit englischen Texten trainiert und nur mit Modellen seiner Zeit verglichen. Daher § 5.
3. Soll das Fachmodell das fertige Programm sehen oder nur die Ergebnisse seiner Prüffälle? Letzteres ist günstiger, findet aber weniger Fehler.
4. Gehört unter steuerliche, rechtliche und medizinische Antworten ein Hinweis?
5. Wo soll der Index einer Sammlung liegen: im Knoten (§ 5) oder weiter in der Anwendung, die dann angeben müsste, für welche Rolle die Auszüge bestimmt sind?
6. Reicht ein allgemeines Embedding-Modell für deutsche Rechtstexte, oder braucht es eines, das für die Suche in Rechtstexten trainiert ist?
