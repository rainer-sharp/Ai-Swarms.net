# Simulation: gegenseitiger Kredit gegen Trittbrettfahrer und Sybil-Identitäten

[English](../report-credit-sim.md) · **Deutsch**

6.12.2026. Der Simulationsteil des Gates des gegenseitigen Kredits ([Kredit](../../spec/de/credit.md) § 9): Bekommen Trittbrettfahrer und ein Angreifer mit immer neuen Identitäten nur einen begrenzten Anteil der Kapazität, und behalten ehrliche Knoten ihren Durchsatz?

## Aufbau

- **Code:** die echten Konten und die echte Zulassung des Knotens (`internal/credit`: `Ledger`, `Gate`) mit simulierter Uhr, ein Schritt je Sekunde. Test: `TestCreditSimulation` in [`internal/credit/sim_test.go`](../../internal/credit/sim_test.go); der normale Testlauf prüft eine Fassung über 2 Stunden, `SWARMAINET_CREDIT_SIM_OUT=<datei>` startet die volle. Code-Stand `1e4c96f` plus die überarbeitete Zulassung.
- **Netz:** 8 ehrliche Knoten mit je 2 fremden Slots; jeder Teilauftrag dauert 10 s und ist 1 Einheit wert. Zusammen fragen die ehrlichen Knoten 60 % der Kapazität an (Poisson), nur bei den anderen Knoten. Sie vertrauen einander nicht, der Kredit gilt also auch unter ihnen (der ungünstigste Fall; vertraute Peers sind im Betrieb ausgenommen).
- **Angreifer,** jeweils mit Anfragen über die Kapazität hinaus:
  - **Trittbrettfahrer:** 4 Knoten mit fester Identität, jeder fragt 50 % der Kapazität an und bietet nichts.
  - **Sybil:** ein Angreifer mit neuer Identität für jede Anfrage, fragt 100 % der Kapazität an (rund 138.000 Identitäten je Lauf).
- **Koordinator:** versucht die Anbieter jede Sekunde in zufälliger Reihenfolge und gibt nach 120 s auf; eine Ablehnung zählt als ausgelastet.
- **Einstellungen:** die Standardwerte (`newcomer_units` 20, `growth` 2, `unchoke_share` 0.1, `half_life_d` 90).
- **Varianten der Zulassung:**
  - **ohne Kredit**;
  - **erste Fassung** von Stufe 2: Neulingskredit für jede Identität, Unchoking für Peers jenseits ihrer Grenze über `ceil(share · slots)` Slots;
  - **Budget nur jenseits der Grenze:** wie die erste Fassung, aber Unchoking als Zeitbudget;
  - **Gate** (wie jetzt umgesetzt): Peers, die für den Anbieter noch nichts geleistet haben, und Peers jenseits ihrer Grenze teilen sich ein Zeitbudget, im Mittel höchstens 10 % der Slot-Zeit, zugleich höchstens 10 % der Slots (aufgerundet) und ein Teilauftrag je Peer.
- **Läufe:** 24 h simulierte Zeit je Aufbau, 5 Startwerte, 50 Läufe. Ergebnisse: [`results-credit-sim.jsonl`](../results-credit-sim.jsonl) (eine Zeile je Lauf).

## Ergebnisse

Spannweiten über die 5 Startwerte. „Beantwortet“ ist der Anteil ihrer Anfragen, den die ehrlichen Knoten innerhalb von 120 s beantwortet bekamen; „Angreifer“ der Anteil der gesamten Slot-Zeit, den diese nutzten.

| Aufbau | Ehrliche beantwortet | Ehrliche p95 Wartezeit | Angreifer |
|---|---|---|---|
| nur ehrliche | 100 % | 0 s | – |
| Trittbrettfahrer, ohne Kredit | 37,4–37,9 % | 113 s | 77,3–77,5 % |
| Trittbrettfahrer, erste Fassung | 84,6–86,2 % | 104 s | 48,2–49,1 % |
| Trittbrettfahrer, Budget nur jenseits der Grenze | 99,6 % | 1–2 s | 10,5 % |
| **Trittbrettfahrer, Gate** | **99,99–100 %** | 3–4 s | **10,05 %** |
| Sybil, ohne Kredit | 61,1–61,6 % | 111 s | 63,1–63,3 % |
| Sybil, erste Fassung | 61,1–61,6 % | 111 s | 63,1–63,3 % |
| Sybil, Budget nur jenseits der Grenze | 61,1–61,6 % | 111 s | 63,1–63,3 % |
| **Sybil, Gate** | **100 %** | 3–4 s | **10,05 %** |
| nur ehrliche, Gate | 100 % | 0 s | – |

Das Gate erlaubt den Angreifern `unchoke_share` plus das Startguthaben, über 24 Stunden 10,07 %; ehrliche Knoten dürfen gegenüber „nur ehrliche“ höchstens 2 Prozentpunkte verlieren. Beides ist in jedem Lauf erfüllt.

## Was die Ergebnisse zeigen

- **Ohne Kredit bekommt am meisten, wer am meisten fragt.** Vier Trittbrettfahrer nahmen 77 % der Kapazität, die ehrlichen Knoten bekamen nur 38 % ihrer Anfragen beantwortet.
- **Die erste Fassung von Stufe 2 verfehlte das Gate zweimal.** Das Aufrunden der Unchoking-Slots gab Peers jenseits ihrer Grenze einen von zwei Slots, die Hälfte der Kapazität: Trittbrettfahrer bekamen noch 49 %. Und ein Neulingskredit je Identität begrenzt keinen Angreifer, der Identitäten wechselt: Jede neue Identität beginnt mit vollem Kredit, der Sybil-Angreifer bekam genau so viel wie ohne Kredit.
- **Ein Zeitbudget statt Slots behebt das erste Problem,** nicht das zweite: Mit Budget nur jenseits der Grenze fielen die Trittbrettfahrer auf 10,5 % (die 0,5 % über 10 % sind ihr Neulingskredit), der Sybil-Angreifer behielt seine 63 %.
- **Das Gate behebt beide:** Weil Peers, die nichts geleistet haben, dasselbe Budget teilen, bekommen alle Angreifer zusammen 10 % der Kapazität, gleich wie viele Identitäten sie anlegen. Die ehrlichen Knoten bekamen praktisch alle Anfragen beantwortet.
- **Ehrliche Knoten brauchen das Budget nicht lange:** Nur unter ehrlichen Knoten beantwortete das Gate 100 %. Am Anfang ist jeder Knoten jedem anderen fremd; nach dem ersten Teilauftrag in jede Richtung bedienen sie einander frei.
- **Der Preis für ehrliche Knoten ist eine kurze Wartezeit:** Das 95. Perzentil stieg von 0 auf 3–4 s, weil die 10 % der Angreifer manchmal einen Slot belegen, den eine ehrliche Anfrage wollte.

## Grenzen

- **Ein Modell, kein Netz:** gleichförmige Teilaufträge (10 s, 1 Einheit), keine Netzlatenz, Anbieter zufällig gewählt, ein neuer Versuch jede Sekunde (der Koordinator wartet 1 bis 8 s). Ergebnisse der Teilaufträge spielen keine Rolle.
- **Ehrliche Knoten mit gleichbleibendem Bedarf,** die einander nicht vertrauen. Verblassen (Halbwertszeit 90 Tage) spielt in 24 Stunden keine Rolle.
- **Angreifer ohne Modell.** Ein Angreifer, der auch anbietet, bekommt Kredit wie ein ehrlicher Knoten; das ist gewollt (er trägt dann bei).
- **10 % ist ein Anteil je Anbieter.** Ein Angreifer, der viele Anbieter erreicht, bekommt bei jedem 10 %; das Gate begrenzt den Anteil an der Kapazität, nicht die absolute Menge.
- **Der Hardware-Teil des Gates** folgte auf drei Rechnern im offenen Testnetz ([Hardware-Test](report-credit-hw.md)).

## Fazit

Die Simulation fand zwei Schwächen der ersten Fassung der Zulassung und bestätigte die überarbeitete: Trittbrettfahrer und Sybil-Identitäten bekommen zusammen höchstens den Unchoking-Anteil von 10 %, und ehrliche Knoten behalten ihren Durchsatz. Der Simulationsteil des Gates ist erfüllt, der Hardware-Teil ebenfalls ([Hardware-Test](report-credit-hw.md)).
