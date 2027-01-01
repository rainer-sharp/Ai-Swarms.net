# Sandbox (Phase 4)

[English](../sandbox.md) · **Deutsch**

Stand: **Entwurf**; Stufe 1 umgesetzt (`internal/sandbox` mit dem `bwrap`-Backend, genutzt von `swarmainet bench`, Code-Kanarien und Code-Prüfungen), Stufe 3 umgesetzt; Stufe 2 (WebAssembly) **zurückgestellt** (§ 8). Macht die „WebAssembly-Sandbox ohne Netz- und Dateizugriff, unter Linux zusätzlich in einem Container“ aus dem [Konzept](../../docs/de/concept.md) und dem [Bedrohungsmodell](threat-model.md) konkret.

Code von Modellen läuft heute nur in `swarmainet bench`, in einer `bwrap`-Sandbox unter Linux ([Benchmark](benchmark.md)). Drei Dinge warten auf eine Sandbox, die jeder Knoten hat: **Code-Kanarien**, denn Kanarien prüfen heute nur Rechnungen ([Kooperation](cooperation.md) § 2.3, [Kanarien-Bericht](../../bench/de/report-canary.md)); **Code-Prüfungen als objektives Signal** für das Kompetenzprofil (Kooperation § 2.2, Rang 1); und **Code-Prüfungen und Generatoren mit Code** im [Kanarien-Pool](benchmark-pool.md) (§ 3, § 8 Stufe 4).

**Ziele**

1. Fremden Python-Code mit Tests auf dem eigenen Knoten ausführen, ohne Netz, ohne Zugriff auf die Dateien des Knotens, mit Grenzen für Zeit, Speicher und Ausgabe.
2. Auf allen Plattformen der Release-Matrix (Linux, macOS, Windows), ohne weitere Programme zu installieren. *Mit Stufe 2 zurückgestellt; heute nur Linux.*
3. Eine Prüfung, die der geprüfte Code nicht fälschen kann: Eine Antwort, die den Prozess vorzeitig beendet oder die Tests verändert, darf nicht als bestanden zählen.
4. Eine Schnittstelle für `swarmainet bench`, Kanarien, das Kompetenzprofil und den Kanarien-Pool.

**Nicht-Ziele:** allgemeines Rechnen für Fremde in der ersten Fassung (der Werkzeug-Knoten aus dem Konzept kommt zuletzt, § 8); GPU-Zugriff; native Bibliotheken wie numpy in der WebAssembly-Sandbox; Schutz vor Seitenkanälen (Laufzeit, Cache) – die Sandbox schützt Daten und Ressourcen des Knotens, nicht Geheimnisse im selben Prozess.

## 1. Begriffe

| Begriff | Bedeutung |
|---|---|
| **Job** | eine Ausführung: Code, Eingabedateien, Einstiegspunkt, Grenzen |
| **Laufzeit** | der Interpreter, der den Code ausführt, z. B. CPython als WebAssembly |
| **Backend** | wie die Laufzeit abgeschottet wird: WebAssembly (`wasm`), Linux-Namespaces (`bwrap`) oder beides |
| **Harness** | das feste Skript, das den Code lädt, mit den Testeingaben aufruft und die Ausgaben meldet |
| **Urteil** | bestanden oder nicht; entsteht **außerhalb** der Sandbox (§ 5) |

## 2. Einsatz

| Einsatz | Wessen Code läuft | Seit |
|---|---|---|
| `swarmainet bench`, Code-Aufgaben | Antworten eigener und vertrauter Modelle | Phase 1 (`bwrap`) |
| Code-Kanarien | Antworten fremder Agenten | Stufe 3 |
| Code-Prüfung in Aufträgen (objektives Signal) | Antworten von Erstellern, Tests aus dem Auftrag | Stufe 3 |
| Generatoren mit Code | Generatoren abonnierter Sammlungen | Stufe 4 |
| Werkzeug-Knoten: Code für andere ausführen | Code fremder Auftraggeber | Stufe 5 |

Die ersten vier laufen auf dem Knoten, der prüft; der Code stammt von einem Modell oder einem Einreicher und gilt immer als nicht vertrauenswürdig. Nur der Werkzeug-Knoten führt Code im Auftrag anderer aus und braucht deshalb Kredit und Grenzen je Peer (Konzept, Phase 4).

## 3. Bedrohungen

| Bedrohung | Gegenmaßnahme |
|---|---|
| Ausbruch: Dateien, Schlüssel, Konfiguration des Knotens lesen oder schreiben | WebAssembly: nur vorab geöffnete Verzeichnisse existieren, die Standardbibliothek nur lesbar, ein Arbeitsverzeichnis je Job; unter Linux zusätzlich Namespaces (`bwrap`): nur `/usr`, `/etc/alternatives` und das Job-Verzeichnis sichtbar |
| Netzzugriff, z. B. auf das Gateway an `localhost` | WebAssembly ohne Socket-Importe; `bwrap` mit eigenem Netz-Namespace |
| Knoten erschöpfen (Endlosschleife, Speicher, Ausgabe, viele Dateien) | Zeitgrenze über den Kontext, Speichergrenze in Seiten, Ausgabe und Dateigröße begrenzt, ein Job je Kern; Überschreiten zählt als nicht bestanden |
| Prüfung fälschen (`os._exit(0)`, `assert` ersetzen, Tests verändern) | das Urteil entsteht außerhalb aus den gemeldeten Ausgaben; die erwarteten Werte kommen nie in die Sandbox (§ 5) |
| Lieferkette: manipulierte Laufzeit | Laufzeit per SHA-256 im Code festgelegt, bei jedem Start geprüft; Quelle und Lizenz festgehalten |
| Fehler in der WebAssembly-Laufzeit | unter Linux beide Schichten (WebAssembly in `bwrap`); externes Audit vor Stufe 5 |
| Ergebnisse mit Anweisungen an Modelle | Ausgaben sind Daten, wie alle Ergebnisse von Peers (Konzept, Prompt Injection) |
| Nichtdeterminismus (Uhr, Zufallszahlen), um zufällig zu bestehen | fester Startwert und feste Uhr für Generatoren; Tests mit mehreren Eingaben |

## 4. Aufbau

### 4.1 Schnittstelle

Ein Paket `internal/sandbox` ersetzt den `bwrap`-Aufruf in `internal/bench`:

- **Job:** Sprache (zunächst nur `python`), Dateien (Name → Inhalt), Befehl (Harness und Argumente), Grenzen.
- **Grenzen:** Gesamtzeit (Standard 10 s), CPU-Zeit (Standard wie die Gesamtzeit), Speicher (Standard 256 MiB), Ausgabe (Standard je 64 KiB für stdout und stderr), Größe des Arbeitsverzeichnisses (Standard 16 MiB).
- **Ergebnis:** Exit-Code, stdout und stderr (an der Grenze abgeschnitten und so gekennzeichnet), welche Grenze erreicht wurde, Dauer.

Über die Abschottung entscheidet nicht der Aufrufer, sondern die Konfiguration (§ 7).

### 4.2 WebAssembly-Backend

*Zurückgestellt (§ 8, Stufe 2); das Folgende beschreibt den Plan.*

- **Laufzeit:** CPython für WASI (`wasm32-wasip1`), seit 3.13 eine Tier-2-Plattform von CPython; gepackt etwa 16 MB, entpackt mit Standardbibliothek 44 MB.
- **Engine:** [wazero](https://wazero.io), WebAssembly in reinem Go ohne cgo, für alle Plattformen der Release-Matrix; übersetzte Module werden auf der Platte zwischengespeichert.
- **Dateien:** die Standardbibliothek nur lesbar eingehängt, das Job-Verzeichnis als einziges beschreibbares Verzeichnis; kein anderes Verzeichnis wird vorab geöffnet.
- **Kein Netz:** WASI Preview 1 kann nur Sockets nutzen, die der Host übergibt; die Sandbox übergibt keine.
- **Grenzen:** Speicher über die höchste Seitenzahl, Zeit durch Schließen des Moduls, wenn der Kontext endet; Ausgabe über begrenzte Writer.
- **Laufzeit beschaffen:** `swarmainet sandbox install` lädt eine feste Version und prüft ihren SHA-256; ohne Laufzeit bietet der Knoten keine Code-Prüfung an (kein Rückfall auf Ausführung ohne Sandbox).

### 4.3 Container-Backend (Linux)

Die vorhandene `bwrap`-Sandbox: nur `/usr` und `/etc/alternatives` lesbar (unter Debian liegen dort Verweise auf Bibliotheken unter `/usr`; ohne sie lädt z. B. numpy nicht), eigenes `/tmp`, das Job-Verzeichnis, alle Namespaces getrennt, keine Umgebung, Grenzen über `prlimit`. Unter Linux läuft die WebAssembly-Laufzeit selbst darin (zwei Schichten), sofern `bwrap` vorhanden ist; sonst die WebAssembly-Schicht allein. Zusätzlich sind `seccomp` und eine cgroup für Speicher und CPU zu prüfen (§ 9).

### 4.4 Natives Python für Messungen

Für Messungen mit Aufgaben, die Bibliotheken brauchen (z. B. BigCodeBench: pandas, numpy, matplotlib), läuft das System-Python im Container-Backend, ohne WebAssembly. Nur für `swarmainet bench` mit eigenen und vertrauten Modellen, nie für Kanarien oder fremde Aufträge.

## 5. Prüfung, die sich nicht fälschen lässt

Heute führt das Harness Lösung und Tests im selben Python-Prozess aus und wertet Exit-Code 0 als bestanden. Eine Antwort mit `import os; os._exit(0)` bestünde jeden Test. Für Messungen mit eigenen Modellen ist das hinnehmbar, für Kanarien gegen fremde Agenten nicht.

1. Die Aufgabe trägt **Testeingaben und erwartete Ausgaben** getrennt. Nur die Eingaben kommen in die Sandbox.
2. Das Harness ruft den Einstiegspunkt mit jeder Eingabe auf und schreibt die Ausgaben als JSON-Zeilen (Wert oder Typ der Ausnahme) nach stdout.
3. Der Knoten vergleicht sie außerhalb mit den erwarteten Ausgaben. Fehlende, überzählige oder fehlerhafte Zeilen zählen als nicht bestanden, ebenso das Überschreiten einer Grenze.

Die Lösung kann so den Prozess beenden oder das Harness verändern, aber nicht wissen, welche Ausgaben erwartet werden. Tests in der Form `check(f)` mit `assert` bleiben für `swarmainet bench` mit eigenen Modellen erlaubt; Kanarien und objektive Signale nutzen nur Paare aus Eingabe und Ausgabe. Generatoren (Kanarien-Pool § 3) erzeugen solche Paare direkt.

**Umsetzung (`sandbox.CheckIO`):** Ein Fall ist `{"args": [...], "expect": <Wert>}` oder `{"args": [...], "raises": "<Typname>"}`, Werte in JSON (Tupel kommen als Listen an). Das Harness verschluckt die eigene Ausgabe der Lösung (`print`) und schreibt je Fall eine Zeile mit einem Steuerzeichen als Präfix, `{"i": <Nummer>, "value" | "raises" | "unserializable"}`. Der Knoten verlangt genau eine Zeile je Fall; doppelte, fehlende oder unlesbare Zeilen zählen als nicht bestanden. Zahlen werden exakt als Bruch verglichen (`2` gleich `2.0`, lange ganze Zahlen Ziffer für Ziffer). In `swarmainet bench` wird ein Code-Teil mit `cases` statt `tests` so geprüft.

## 6. Determinismus

Generatoren mit Code müssen für denselben Startwert dieselbe Aufgabe erzeugen. Ihre Jobs bekommen deshalb eine feste Uhr (WASI `clock_time_get` liefert eine feste Zeit), einen Startwert als Argument und keine andere Zufallsquelle als die daraus abgeleitete. Für die Prüfung von Antworten ist das nicht nötig, schadet aber nicht.

## 7. Konfiguration

```yaml
sandbox:
  backend: auto      # auto | wasm | bwrap | off
  runtime: ""        # Pfad der WebAssembly-Laufzeit; leer: die von `sandbox install`
  max_parallel: 0    # gleichzeitige Jobs; 0: Zahl der Kerne minus eins
```

`auto` wählt unter Linux WebAssembly in `bwrap`, sonst WebAssembly allein (mit Stufe 2; heute ist die Sandbox immer `bwrap` und nicht einstellbar); `off` schaltet Code-Prüfungen ab, und der Knoten kündigt dann keine Fähigkeit an, deren Prüfung die Sandbox braucht.

## 8. Umsetzung in Stufen

1. ✅ **Paket `internal/sandbox`** mit dem `bwrap`-Backend aus `internal/bench`; Tests für jede Grenze (Zeit, Speicher, Ausgabe, Dateien) und für Ausbruchsversuche (Netz, Dateien außerhalb lesen, in die Standardbibliothek schreiben); `swarmainet bench` nutzt es. Dateien kommen über Dateideskriptoren in ein größenbegrenztes tmpfs, sodass kein Verzeichnis des Rechners beschreibbar eingebunden ist; der Netztest läuft gegen einen Listener des Tests an `127.0.0.1` und scheitert mit „connection refused“, weil die Sandbox nur ein eigenes, leeres Loopback hat.
2. ⏸ **WebAssembly-Backend** (zurückgestellt, Entscheidung vom 6.12.2026): wazero, CPython für WASI, `swarmainet sandbox install`, dieselben Tests wie Stufe 1, Messung der Geschwindigkeit gegenüber nativem Python. Grund: Die Sandbox dient nur internen Messungen – Code-Kanarien mit `cooperation.selection: bandit`, Code-Prüfungen über `swarmainet.checks`, `swarmainet bench`. Gewöhnliche Anfragen über die OpenAI-Schnittstelle (Open WebUI, Coding-Agenten und andere Clients) führen auf dem Knoten nie Code aus, und unter Linux reicht `bwrap` für die Messungen. Ohne Sandbox (macOS, Windows) antwortet ein Knoten wie gewohnt, nur ohne Code-Kanarien und Code-Prüfungen. Braucht später ein Koordinator ohne Sandbox Prüfungen, ist die Übergabe an einen vertrauten Linux-Knoten mit `bwrap` (Werkzeug-Knoten, Stufe 5) der erste Weg, vor WebAssembly.
3. **Fälschungssichere Prüfung (§ 5)** mit Paaren aus Eingabe und Ausgabe (✅ umgesetzt); Code-Kanarien (✅ umgesetzt, Kooperation § 2.3, auf Hardware geprüft: [Bericht](../../bench/de/report-code-canary.md)) und Code-Prüfung in Aufträgen als objektives Signal (✅ Stufe 1 umgesetzt, Kooperation § 2.5).
4. **Generatoren mit Code** im Kanarien-Pool, mit fester Uhr und Startwert (§ 6).
5. **Werkzeug-Knoten:** Code für andere ausführen, nur mit Kredit und Grenzen je Peer, erst nach einem externen Audit (Bedrohungsmodell, „Sandbox-Audit“).

**Gate:** Stufe 1 und 3 unter Linux (macOS und Windows erst mit Stufe 2); alle Ausbruchs- und Grenztests bestehen; Code-Kanarien auf Hardware mit echten Modellen geprüft, wie die Rechen-Kanarien ([Kanarien-Bericht](../../bench/de/report-canary.md)).

## 9. Offene Fragen

1. **CPython unter wazero:** Läuft es vollständig, und um wie viel langsamer ist es als natives Python? Nicht erprobt; mit Stufe 2 zurückgestellt.
2. **Verteilung der Laufzeit** (mit Stufe 2): bei Bedarf laden (`sandbox install`) oder als Teil der Release-Archive? Entpackt 44 MB sind mehr als das Programm selbst. Die Lizenz von CPython (PSF) erlaubt die Weitergabe; der Hinweis muss beiliegen.
3. **Reine Python-Pakete:** Sollen Aufgaben Pakete aus einer festen Liste nennen können, die in das nur lesbare Verzeichnis der Laufzeit installiert werden?
4. **Weitere Sprachen:** JavaScript, z. B. mit QuickJS für WASI, und andere nur bei Bedarf, jede mit eigener festgelegter Laufzeit.
5. **Container-Schicht über `bwrap` hinaus:** `seccomp`-Filter und cgroup-Grenzen, oder reicht `bwrap` mit `prlimit`, wenn WebAssembly die innere Schicht ist? Stufe 1 begrenzt die Zahl der Prozesse noch nicht: Eine Fork-Bombe endet erst mit der Zeitgrenze. `RLIMIT_NPROC` zählt alle Prozesse des Benutzers und taugt deshalb nicht; passen würde eine cgroup mit `pids.max`.
