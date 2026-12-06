# Lauf: Code-Prüfung in Aufträgen auf Hardware

[English](../report-checks.md) · **Deutsch**

6.12.2026. Eine Prüfung der Code-Prüfung in Aufträgen ([Kooperation](../../spec/de/cooperation.md) § 2.5, Stufe 1) mit echten Modellen: Funktionieren die verdeckten Paare aus Eingabe und Ausgabe im Betrieb, trennen sie einen starken Ersteller von schwachen, und folgt die Besetzung?

## Aufbau

- **Netz:** ein Koordinator ohne eigenes Modell (`cooperation.selection: bandit`, Kanarien aus, damit nur die Prüfungen und die Prüferurteile ins Profil gehen) und ein Anbieter als getrennte Prozesse auf einem Rechner, in einem eigenen privaten Testnetz.
- **Modelle,** alle mit den Fähigkeiten `code.python` und `general`, auf einem Rechner:

  | Modell | Server |
  |---|---|
  | Inkling-2-Mini (Q4_K_M) | llama.cpp |
  | gemma3:4b | Ollama |
  | llama3.1:8b | Ollama |

- **Aufgaben:** 14 Programmieraufgaben (Intervalle, römische Zahlen, Palindrome, Abflachen, zweitgrößter Wert, Caesar-Verschiebung, Stücke, Lauflängenkodierung, Zeitdauern, Klammern, n-te Primzahl, Worthäufigkeiten, Spiralreihenfolge, Luhn-Prüfung; deutsch oder englisch) mit je 3 bis 6 verdeckten Fällen, zusammen 70, darunter Randfälle und erwartete Ausnahmen. Jede Aufgabe lief einmal mit `parallel` (drei Entwürfe und eine Synthese) und einmal mit `draft_verify_synthesize`, zusammen 28 Anfragen. `max_tokens` 6144, Frist 600 s.
- **Fälle** gehen nur im Body an den Koordinator (`swarmainet.checks`); der Prompt verlangt nur die Funktion. Das Skript prüft vor dem Lauf jeden Fall gegen eine Referenzlösung (`--selftest`).
- **Ergebnisse:** [`results-checks.jsonl`](../results-checks.jsonl) (eine Zeile je Anfrage: Schritte mit Rolle, Agent, Urteil und `check`; keine Texte, keine Peer-IDs). Skript: [`scripts/checks_hw.py`](../scripts/checks_hw.py). Code-Stand `c4377f4`.

## Ergebnisse

Alle 28 Anfragen wurden beantwortet, in 26 Minuten (Median 48 s je Anfrage: `parallel` 60 s, `draft_verify_synthesize` 36 s).

**Endantworten:** 27 von 28 bestanden alle Fälle (`parallel` 14/14, `draft_verify_synthesize` 13/14).

**Ersteller** (jeder geprüfte Schritt):

| Modell | Entwürfe bestanden | Synthesen bestanden | Falsche Entwürfe: richtige Fälle |
|---|---|---|---|
| Inkling-2-Mini | **23/23** | 20/20 | – |
| gemma3:4b | 14/17 | 1/1 | 2 von 6, 5 von 6, 5 von 6 |
| llama3.1:8b | 11/16 | – | 4 von 5, 4 von 6, 4 von 5, 2 von 3, 3 von 6 |

**Prüfer** (`draft_verify_synthesize`), Urteil gegen die Prüfung des geprüften Entwurfs:

| Modell | Falschen Entwurf beanstandet | Fehlalarm | Richtigen Entwurf bestätigt | Falschen Entwurf übersehen |
|---|---|---|---|---|
| Inkling-2-Mini | – | 1 | 1 | – |
| gemma3:4b | – | 3 | 1 | – |
| llama3.1:8b | 0 | 3 | 4 | 1 |

**Besetzung** bei `draft_verify_synthesize`: In der ersten Hälfte des Laufs war Inkling bei 3 von 7 Anfragen Ersteller, gemma3:4b bei 3, llama3.1:8b bei 1; in der zweiten Hälfte Inkling bei 6 von 7, llama3.1:8b bei 1, gemma3:4b bei keiner.

Profil am Ende (`code.python`, Glicko-2, Startwert 1500):

| Modell | r | RD | Partien |
|---|---|---|---|
| Inkling-2-Mini | 2058 | 106 | 43 |
| gemma3:4b | 1750 | 106 | 18 |
| llama3.1:8b | 1628 | 95 | 16 |

## Was die Ergebnisse zeigen

- **Die Prüfung funktioniert im Betrieb.** Jeder Entwurf und jede Synthese wurde in der Sandbox geprüft, ohne Fehler oder erreichte Grenzen; die Modelle sahen nur den Prompt.
- **Sie trennt den starken Ersteller von den schwachen, auch wo ein Prüfer das nicht kann.** Inkling bestand alle 43 geprüften Schritte, gemma3:4b 15 von 18, llama3.1:8b 11 von 16. Die falschen Entwürfe waren plausibler Code, der an Randfällen scheitert (`parse_duration` mit leerer Eingabe, Luhn mit einem Nicht-Ziffer-Zeichen, Gleichstand bei Worthäufigkeiten).
- **Die Besetzung folgt.** Innerhalb von 28 Anfragen wanderte der Ersteller bei `draft_verify_synthesize` zu Inkling (3 von 7 in der ersten Hälfte, 6 von 7 in der zweiten); seine Bewertung stieg auf 2058, die kleinen Modelle blieben deutlich darunter.
- **Die kleinen Prüfer nützen hier nichts.** llama3.1:8b und gemma3:4b urteilten in 0,3 bis 2,5 s, Inkling in 27 bis 36 s. Von 8 Urteilen `issues` waren 7 Fehlalarme bei Entwürfen, die bestanden; den einzigen falschen Entwurf, der zu einem Prüfer kam (`luhn` von gemma3:4b, 5 von 6 Fällen), ließ llama3.1:8b durch. Das ist die einzige Endantwort, die scheiterte, und die Antwort sagte es („antwort besteht 5 von 6 prüffällen“). Die Prüfung verbucht solche Urteile jetzt objektiv: Fehlalarme und Übersehenes gehen in die Prüferstatistik.
- **Die Fehlalarme schadeten nicht:** Jeder führte zu einer Überarbeitung durch Inkling, die weiter bestand. Sie kosten Zeit: Anfragen mit Überarbeitung brauchten im Median 55 s, ohne 8 s (auch weil die kleinen Modelle schneller entwerfen).
- **Ein Ausfall fängt sich richtig:** Einmal (`spiral`, `parallel`) brach die Synthese von Inkling nach 160 s am Token-Limit ab; gemma3:4b übernahm die Synthese und bestand.

## Grenzen

- **Ein Lauf, ein starkes Modell.** Mit nur einem starken Ersteller hatte `parallel` immer mindestens einen bestandenen Entwurf, und die Synthese hat nie einen bestandenen Entwurf verschlechtert oder einen gescheiterten repariert; ob es sich lohnt, den bestandenen Entwurf zu wählen (Stufe 2), zeigt dieser Lauf nicht.
- **Synthesen zählen als Ersteller-Partien.** Inkling machte die meisten Synthesen; seine 43 Partien enthalten 20 Synthesen, die meist einen Entwurf übernehmen.
- **Wenige Prüferurteile je Modell** (2 bis 8) und nur ein geprüfter falscher Entwurf: Die Prüferstatistik zeigt eine Richtung, keine Quoten.
- **Für den Lauf geschriebene Aufgaben,** jede mit Referenzlösung; es sind typische Anfragen, kein Benchmark.
- **Sandbox nur unter Linux** (`bwrap`); ohne Sandbox antwortet der Knoten ohne Prüfung (`unavailable`).

## Fazit

Die Code-Prüfung in Aufträgen verhält sich auf Hardware wie spezifiziert: Die Fälle bleiben beim Koordinator, jeder Entwurf wird in der Sandbox geprüft, das Ergebnis geht ins Profil, und die Besetzung wandert zum Ersteller, dessen Code besteht. Sie deckt auch auf, was Prüferurteile allein nicht zeigen würden: Hier lösten die kleinen Prüfer vor allem Fehlalarme aus und übersahen den einen echten Fehler. Eine objektive Prüfung echter Anfragen ist für das Kompetenzprofil ein stärkeres Signal als die Meinung eines Prüfers.
