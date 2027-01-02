# Messplan: Einzelmodell gegen Schwarm

[English](../measurement-plan.md) · **Deutsch**

Drei Hypothesen, jede ein Grund für einen Schwarm:

1. **Qualität (Hypothese 1):** Der Schwarm liefert **bei gleichem Budget** eine höhere geprüfte Qualität als der beste Einzelknoten und als ein fester Multi-Modell-Ablauf – oder erkennt zuverlässig, dass ein Einzelmodell genügt.
2. **Spezialisten (Hypothese 2):** Ein Team **kleiner Spezialisten** erreicht bei gemischten, mehrteiligen Aufgaben die Qualität eines großen Generalisten mit deutlich weniger Hardware je Gerät, oder es löst Aufgaben, die keins seiner Mitglieder allein löst ([Abschnitt unten](#hypothese-2-team-kleiner-spezialisten)).
3. **Unterschiedliche Schwerpunkte (Hypothese 3, ergänzt am 2.1.2027):** Zwei **etwa gleich starke Modelle mit unterschiedlichen Schwerpunkten** lösen zusammen Aufgaben, die beide Gebiete brauchen, besser als jedes von ihnen allein – und besser als zwei Modelle mit demselben Schwerpunkt ([Abschnitt unten](#hypothese-3-unterschiedliche-schwerpunkte)).

Das Gate von Phase 3 ist erfüllt, wenn Hypothese 1 oder Hypothese 2 zutrifft; werden beide verfehlt, wird das Konzept vor Phase 4 überarbeitet.

**Entscheidung vom 6.12.2026: Gate erfüllt** in der Form „starker Koordinator plus Spezialisten“ von Hypothese 2 (Stand [unten](#hypothese-2-team-kleiner-spezialisten)). Der Schwarm ist damit über die Abdeckung begründet: Ein Team löst Aufgaben, die kein einzelnes Modell des Testaufbaus löst. Nicht gezeigt sind Hypothese 1 und Hypothese 2 in ihrer ursprünglichen Form nur mit kleinen Modellen; beide bleiben offen und sind keine Voraussetzung für Phase 4.

## Aufgabensätze

| Kategorie | Umfang | Bewertung |
|---|---|---|
| Code | 30–100 | Unit-Tests in Sandbox |
| Mathematik | 30–100 | exakte Lösung |
| Faktenprüfung | 30–100 | Ground Truth, blind bewertet |
| Multimodale Analyse | 30–100 | Ground Truth (ab Vision-Agenten) |
| Offene Planung | 30–100 | blinder Paarvergleich durch Modelle anderer Familien + Mensch |
| Gemischt, mehrteilig (Hypothese 2) | 30–100 | je Teil: Unit-Tests, exakter Wert oder Muster; gelöst, wenn alle Teile stimmen ([Benchmark](benchmark.md#gemischter-aufgabensatz-hypothese-2)) |

Aufgaben werden versioniert und vor dem Lauf per Hash festgelegt (Commit-Reveal), damit kein Ablauf nachträglich angepasst wird.

## Versuchsstufen

1. Drei heterogene Modelle lösen alle Aufgaben einzeln (Baseline: bestes Einzelmodell pro Kategorie).
2. Schwarm mit festem Ablauf: Entwurf + Prüfer + Synthese (`swarmainet/draft_verify_synthesize`). Vergleichsvarianten: unabhängige Lösungen mit Synthese (`swarmainet/parallel`) und zusätzlich mit Prüfung der Synthese (`swarmainet/parallel_verify`).
3. PI-Regler passt die Zahl der Prüfungen dynamisch an.
4. Mehrere unabhängige Koordinatoren im P2P-Netz, mit Ausfalltests und simulierten manipulierten Bewertungen.

## Budget-Gleichheit

Budget = GPU-Sekunden und Tokens über alle beteiligten Modelle. Ein Einzelmodell darf das gleiche Budget für Self-Consistency (mehrfach lösen, Mehrheit/Selbstprüfung) nutzen; sonst wäre der Vergleich unfair.

## Hypothese 2: Team kleiner Spezialisten

**Behauptung:** Bei gemischten, mehrteiligen Aufgaben (Code, Rechnung, Fakten, später Bilder und Audio in einer Anfrage) ist ein Team kleiner Spezialisten – je höchstens etwa 8 Milliarden Parameter und lauffähig auf einem Gerät mit höchstens 12 GB VRAM – **nicht schlechter** als ein großer Generalist (24 Milliarden Parameter oder mehr auf einem Gerät), oder es löst Aufgaben, die keins seiner Mitglieder allein löst.

**Aufbauten,** jeweils auf demselben Aufgabensatz:

| Aufbau | Ablauf |
|---|---|
| A · Team | die Spezialisten als Schwarm mit `swarmainet/decompose`: Der Planer zerlegt, jeder Teil geht an den passenden Spezialisten |
| B · Generalist | das große Modell allein (`swarmainet/single`, mit `X-SwarmAiNet-Agents` darauf beschränkt) |
| C · jeder Spezialist allein | jedes Mitglied allein auf allen Aufgaben, um die Abdeckung zu messen |

**Kennzahlen:** Erfolgsquote (alle Teile richtig) und Erfolgsquote je Teil; **Abdeckung** (Aufgaben, die A löst und kein Aufbau aus C vollständig); höchster VRAM-Bedarf des größten beteiligten Geräts und die Summe über alle Geräte; GPU-Sekunden, Energie, soweit gemessen, Latenz und Tokens.

**Statistik:** gepaarter Vergleich A gegen B auf denselben Aufgaben. Hypothese 2 trifft zu, wenn die untere Grenze des 95-%-Bootstrap-Intervalls der Differenz der Erfolgsquoten (A − B) über −5 Prozentpunkten liegt und A dabei höchstens die Hälfte des VRAM je Gerät braucht, oder wenn die Abdeckung signifikant ist (McNemar, A gegen den besten Aufbau aus C).

**Voraussetzungen:** der Aufgabensatz (Entwurf in [`bench/tasks-mix-draft.jsonl`](../../bench/tasks-mix-draft.jsonl), Aufbauten in [`bench/plan-mix.yaml`](../../bench/plan-mix.yaml); `swarmainet bench` bewertet mehrteilige Aufgaben je Teil), Spezialisten aus mindestens drei Modellfamilien ohne Modellwechsel. Die Ergebnisse werden besser, sobald Router und Planer das Kompetenzprofil nutzen ([Kooperation](cooperation.md) § 10).

**Stand (Probelauf, 29.11.2026):** Bei Text, Code und Rechnen mit vier Spezialisten von 4B bis 8B Parametern verfehlt: Das Team löste 0 bis 3 von 10 Aufgaben, Qwen 27B 7 ([Bericht](../../bench/de/report-mix-probe.md)). Abdeckung (Lauf vom 29.11.2026, 6 Aufgaben mit einem zu erzeugenden Bild): Ein Team aus Qwen3.8 Flash als Koordinator, zwei kleinen Spezialisten und einem Bildmodell löste 6 von 6, keiner der Generalisten eine (McNemar p = 0,031); mit `llama3.1:8b` als Koordinator 1 von 6 ([Bericht](../../bench/de/report-mix-gen.md)). Volle Messung (29.11.2026, 30 Aufgaben mit schwereren Teilen): Mit Flash als Koordinator 27 von 30, keiner der Generalisten eine (+90 Prozentpunkte [+77; +100], McNemar p = 1,5 · 10⁻⁸; drei Aufgaben an der Frist des Knotens abgebrochen), mit `llama3.1:8b` 2 von 30 ([Bericht](../../bench/de/report-mix-gen-full.md)). Die Abdeckung ist damit für die Form „starker Koordinator plus Spezialisten“ gezeigt; für ein Team nur aus *kleinen* Modellen ist Hypothese 2 nicht erfüllt, weil der Koordinator kein kleines Modell ist.

## Hypothese 3: unterschiedliche Schwerpunkte

**Klarstellung vom 2.1.2027.** Hypothese 1 lässt sich so lesen, als wären zwei beliebige Modelle zusammen besser als eines. Das war nie gemeint. Der Gewinn wird von **unterschiedlichen Schwerpunkten bei ähnlicher Stärke** erwartet: ein Programmiermodell und ein Finanzmodell, die zusammen eine Buchhaltungssoftware schreiben. Zwei Programmiermodelle gewinnen bei einer reinen Programmieraufgabe voraussichtlich nur wenig.

**Behauptung:** Bei Aufgaben, die zwei Fachgebiete zugleich brauchen, hat ein Team aus zwei etwa gleich starken Modellen mit unterschiedlichen Schwerpunkten bei gleichem Budget eine höhere Erfolgsquote als jedes seiner Mitglieder allein und als ein Team aus zwei Modellen mit demselben Schwerpunkt.

**Aufbauten,** jeweils auf demselben Aufgabensatz:

| Aufbau | Ablauf |
|---|---|
| A · unterschiedliche Schwerpunkte | Programmiermodell und Fachmodell, Ablauf wie im [Entwurf](domains.md) § 4 |
| B · jedes allein | jedes Mitglied allein, mit Selbstprüfung bis zum gleichen Budget |
| C · gleicher Schwerpunkt | zwei Programmiermodelle mit demselben Ablauf |
| D · nur Dokumente | das Programmiermodell allein mit denselben Auszügen; nur wenn das Fachmodell in A mit Dokumenten arbeitet ([Entwurf](domains.md) § 5) |

C ist nötig, weil schon ein zweiter Versuch allein hilft: Ohne C könnte ein Gewinn von A aus der Wiederholung stammen und nicht aus dem anderen Schwerpunkt. D zeigt, ob der Gewinn vom Team kommt oder nur von den Dokumenten.

**Aufgabensatz:** vorhandene Aufgaben anderer, prüfbar mit Tests oder exakten Werten; keine eigenen. Erster Kandidat: SciCode-Verified, Programmieren plus Naturwissenschaft ([Entwurf](domains.md) § 7).

**Statistik:** gepaarter Vergleich (McNemar) von A gegen den besseren Aufbau aus B und gegen C, dazu gegen D, wo D zutrifft.

**Stand:** Aufbau A ist nicht gemessen. Vier Versuche betreffen B, C oder den möglichen Nutzen von Fachwissen. Die ersten beiden sind Runde 1 ([Bericht](../../bench/de/report-r1.md)) und ein Versuch vom 31.12.2026 und 1.1.2027 mit Qwen3.8 Flash und Muse-Glimmer 1.5 30B an 50 schweren Programmieraufgaben aus LiveCodeBench. Allein lösten sie 37 und 33; mit einem zweiten Versuch, sobald die Beispiele aus der Aufgabe scheiterten, kam Flash allein auf 41, mit Muse für den zweiten Versuch auf 42, und Muse allein auf 39. Diese Zahlen sind aus einzelnen Antworten zusammengesetzt, nicht aus Teamläufen. Der zweite Versuch half also, das zweite Modell kaum – wie bei gleichem Schwerpunkt erwartet.

**Probelauf mit SciCode-Verified (2.1.2027):** 20 zufällig gezogene Aufgaben mit 102 gewerteten Schritten. Das Programm schreibt jedes Mal Qwen3.8 Flash, nur die Herkunft des wissenschaftlichen Hintergrunds wechselt. Eine Aufgabe gilt als gelöst, wenn alle ihre Schritte die Tests bestehen. Je ein Durchgang, Denkstufe „medium“.

| Hintergrund von | Richtige Schritte | Gelöste Aufgaben |
|---|---|---|
| niemandem (Flash notiert ihn beim Antworten selbst) | 76 von 102 | 8 von 20 |
| Flash, in einem eigenen Schritt | 75 von 102 | 8 von 20 |
| Muse-Glimmer 1.5 30B | 73 von 102 | 8 von 20 |
| den Fachleuten des Datensatzes | 95 von 102 | 15 von 20 |

- **Richtiges Wissen hilft viel:** 8 Aufgaben gelangen nur mit dem Hintergrund der Fachleute, 1 nur ohne (McNemar, p = 0,04); bei den Schritten steht es 20 zu 1. Das ist eine Obergrenze: Die Texte der Fachleute enthalten oft schon die fertige Formel und manchmal Festlegungen, die der Test erwartet und die niemand wissen kann. Ein Teil der Fehler ohne Hintergrund war Flüchtigkeit, kein fehlendes Wissen.
- **Ein zweites Modell ohne eigenen Schwerpunkt hilft nicht:** Mit Muses Hintergrund gelangen gegenüber keinem Hintergrund je 3 Aufgaben nur in einem der beiden Läufe. Muses Texte enthielten zum Teil falsche oder unvollständige Formeln. Muse ist kein Modell für Naturwissenschaften; das kommt also Aufbau C am nächsten und sagt nichts über A.
- **Grenzen:** 20 Aufgaben und ein Durchgang zeigen nur große Unterschiede.

**Versuch mit automatisch gesammelten Dokumenten (2.1.2027):** vor dem ersten Lösungslauf abgebrochen, deshalb gibt es keine Zahlen zu Aufbau D. Frage: Liefern frei verfügbare Dokumente das Wissen, das in den Texten der Fachleute steht? Zu jedem Schritt derselben 20 Aufgaben schrieb Flash bis zu 3 Suchanfragen; sie führten zu 601 Dokumenten (340 aus Wikipedia, 261 von arXiv). Eine Stichwortsuche (BM25) wählte daraus je Schritt 5 Auszüge mit zusammen höchstens 12.000 Zeichen. Die Auszüge wurden vor der Prüfung eingefroren.

Geprüft wurden die 8 Aufgaben, die nur mit dem Hintergrund der Fachleute gelangen. Vorab festgelegt war: Abbruch, wenn das entscheidende Wissen bei mehr als 5 davon in den Auszügen fehlt. Nach Flash als Prüfer fehlte es bei allen 8; eine großzügigere Prüfung von Hand, ohne Nebensächliches, kam immer noch auf 6.

- **Nicht gefunden:** Zu manchen Schritten tauchte kein passendes Dokument auf, etwa zur Swift-Hohenberg-Gleichung.
- **Falsche Stelle gewählt:** Bei zwei Aufgaben war ein passender Artikel da, die Auswahl nahm aber vor allem Zusammenfassung, Einleitung und Schluss statt der Abschnitte mit den Formeln.
- **Grenzen:** Das sagt etwas über diese einfache Suche, nicht über Dokumente allgemein. Embedding-Suche, Reranker und eine von Fachleuten ausgewählte Sammlung wurden nicht erprobt. Ob gute Auszüge helfen würden und ob `consult` dann besser wäre als ein einzelner Aufruf, bleibt offen. Ein neuer Versuch braucht bisher nicht verwendete Aufgaben (44 der 64 sind übrig), weil die Lücken bei diesen 20 nun bekannt sind.

## Verfügbarkeit: Ausweichen zwischen Anbietern

Kein Gate von Phase 3, aber eine Aussage der [README](../../de/README.md#warum-ein-schwarm): Mit mehreren Anbietern derselben Fähigkeit bleibt der Schwarm verfügbar, wenn einzelne Anbieter ausfallen.

**Behauptung:** Ist jeder von *k* Anbietern einer Fähigkeit einen Anteil *u* der Zeit nicht verfügbar, unabhängig von den anderen, beantwortet der Schwarm mindestens den Anteil 1 − *u*<sup>*k*</sup> der Anfragen – die Grenze, die Redundanz zulässt –, während ein einzelner Anbieter (*k* = 1) nur etwa 1 − *u* beantwortet. Ein Anbieter, der zurückkommt, wird innerhalb von 30 Sekunden wieder genutzt.

**Ausfälle,** nach einem festen Plan mit Startwert über den Lauf verteilt: Knoten weg (Absturz oder Beenden, danach Neustart), Absage durch den Ressourcenmanager, Fehler des Backends sowie Abstürze während eines laufenden Auftrags, die von selbst vorkommen, wenn ein Knoten während einer Anfrage wegfällt.

**Aufbauten:** *k* = 1, 2 und 3 Anbieter desselben Modells, ein Koordinator ohne eigenes Modell, *u* = 0,2, Anfragen mit Frist.

| Stufe | Knoten und Modelle | Anfragen je Aufbau |
|---|---|---|
| Simulation | Knoten in einem Prozess, Test-Backends mit fester Latenz; reproduzierbar, in CI wiederholbar | ≥ 300 |
| Hardware | zusätzliche Knoten-Instanzen auf einem Rechner, alle mit demselben echten Modell; Ausfälle per `kill -9`, `SIGTERM`, Pause und gesperrtem Backend | ≥ 100 |

**Kennzahlen:** Anteil beantworteter Anfragen mit Wilson-95-%-Intervall; Latenz (Median, 95. Perzentil) mit und ohne Ausweichen; fehlgeschlagene Versuche je Anfrage; Zeit, bis ein neu gestarteter Anbieter wieder genutzt wird.

**Kriterium:** erfüllt, wenn für *k* = 2 und 3 die Untergrenze des 95-%-Intervalls des beantworteten Anteils höchstens 2 Prozentpunkte unter 1 − *u*<sup>*k*</sup> liegt (96 % und 99,2 % bei *u* = 0,2) und jeder neu gestartete Anbieter innerhalb von 30 Sekunden wieder genutzt wird.

**Stand (1.12.2026):** Simulation erfüllt (96,6 % [95,1; 97,7] mit zwei, 99,2 % [98,4; 99,7] mit drei Anbietern, wieder genutzt nach höchstens 0,3 s). Hardware auf einem Rechner mit Qwen3.8 Flash in der festgelegten Form verfehlt (92,7 % und 98,0 %), weil der kurze Plan öfter als geplant alle Anbieter zugleich ausfallen ließ; solange mindestens einer verfügbar war, wurden 98,6 % und 99,3 % beantwortet, wieder genutzt nach höchstens 3,1 s ([Bericht](../../bench/de/report-failover.md)). Seit der Koordinator auch bei nur vorübergehend weggefallenen Anbietern erneut versucht, ist das Kriterium in beiden Stufen erfüllt: Simulation 99,8 % und 100 %, Hardware 100 % mit zwei und drei Anbietern. Über Standorte (2.12.2026, ein Notebook am Handy-Hotspot über Relay, ein Modellserver und eine VM): 98,0 % mit dem Notebook allein, 100 % mit zwei und drei Anbietern.

## Kennzahlen

| Kennzahl | Vergleich | Quelle im Knoten |
|---|---|---|
| Erfolgsquote | Schwarm vs. bestes Einzelmodell | Testergebnisse |
| Geprüfte Korrektheit | Anteil nachprüfbar belegter Aussagen | Evidenz im Ergebnisobjekt |
| Fehlerkorrelation | wiederholen unabhängige Modelle dieselben Fehler? | Einzellösungen aus Stufe 1 |
| Qualität pro Aufwand | Mehrwert pro GPU-Sekunde, Token, Joule, Euro | Quittungen (`duration_ms`, Tokens) |
| Latenz | Zeit bis zur brauchbaren Antwort | `steps[].duration_ms` |
| Ausfallsicherheit | Ergebnis trotz Peer-Abbruch | Ausfalltest, `steps[].status` |
| Vielfalt | bringt ein andersartiger Peer messbar etwas? | Ablation pro Familie |
| Regelungsstabilität | schwingt der Aufwand? | Reglerverlauf (Phase 3) |
| Datenschutz-Exposition | welche Daten gingen an welche Identitäten? | Quittungen + Freigabeklasse |
| Teilnahmehürde | Zeit und Schritte bis zur ersten Bereitstellung | Nutzertests |

## Statistik

Pro Kategorie gepaarter Vergleich (gleiche Aufgaben), McNemar-Test für Erfolgsquoten, Bootstrap-Konfidenzintervalle für Qualität pro Aufwand. Ein Mehrwert gilt erst, wenn das 95-%-Intervall den Nullpunkt nicht enthält.
