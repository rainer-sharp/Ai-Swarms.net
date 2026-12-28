# Vorrang für eigene Geräte (Phase 4)

[English](../own-devices.md) · **Deutsch**

Stand: Ausbaustufe 1 **umgesetzt** (`internal/rem/manager.go`, `internal/p2p`), Ausbaustufe 2 **umgesetzt** (`internal/rem/yield.go`); Hardwaretests beider am 28.12.2026 bestanden; Diskussion: [Issue #19](https://github.com/rainer-sharp/Ai-Swarms.net/issues/19).

Ein Knoten bricht Fremdaufträge ab, sobald er seine Modelle selbst braucht (`resources.prioritize_own_use`). Das gilt nur für Anfragen, die über den Knoten selbst laufen. Ein Auftrag vom eigenen Notebook kommt von einem anderen Knoten, der Ressourcenmanager behandelt ihn deshalb wie den eines Fremden ([Netze](../../docs/de/networks.md#eigene-geräte-zählen-als-fremd)). Belegt der Auftrag eines Fremden den einzigen Slot (`hardware.max_parallel_jobs`, Standard 1), wird das Notebook mit `keine freien slots` abgelehnt und muss am eigenen Rechner warten.

**Ziele**

1. Aufträge eigener Geräte gehen Aufträgen anderer vor, ohne dass der Betreiber Slots reservieren muss.
2. Die Grenzen des Betreibers gelten weiter; frei wird nur der Slot.
3. Der abgebrochene Fremde verliert nicht den Auftrag, nur Zeit.

**Schon heute möglich:** Eine Anwendung, die den Knoten per [Fernzugriff](remote-access.md) mit einem Schlüssel nutzt, zählt als eigene Nutzung und hat bereits Vorrang. Dieser Entwurf ist für Geräte mit eigenem Knoten.

## 1. Stufen

| Stufe | Wer | Verdrängt |
|---|---|---|
| 1 eigene Nutzung | Anfragen über diesen Knoten, auch per Fernzugriff | alle Aufträge anderer Knoten (wie bisher, `prioritize_own_use`) |
| 2 eigenes Gerät | Peers eines privaten Netzes (PSK); im offenen Netz Peers in `trusted_peers` | Stufe 3 |
| 3 andere | Mitglieder eines Mitgliedsnetzes, Fremde | nichts |

1. Mitglieder eines Mitgliedsnetzes sind vertraut, aber andere Leute; `trusted_peers` wirkt dort wie bisher nicht.
2. Die Stufe ergibt sich aus dem Netz und der authentifizierten Peer-ID, nie aus einer Angabe im Auftrag. Das Protokoll braucht deshalb kein neues Feld.
3. Wer einen Freund in `trusted_peers` einträgt, gibt ihm auch diesen Vorrang. `docs/de/configuration.md` muss das sagen.

## 2. Verdrängung

1. Findet ein Auftrag eines eigenen Geräts keinen freien Slot, prüft der Knoten zuerst alle anderen Grenzen, als wäre der Slot frei: Pause und Stopp, eigene Nutzung, Zeitfenster, GPU-Minuten, GPU-Auslastung, Temperatur, RAM-Reserve, Zusatzlast, Energie. Erst wenn keine davon ablehnt, bricht er einen Auftrag ab. Für einen Auftrag, der dann doch abgelehnt wird, wird niemand abgebrochen.
2. Er bricht genau so viele Aufträge der Stufe 3 ab wie nötig, Fremde vor Mitgliedern und darunter den zuletzt gestarteten zuerst, weil dort am wenigsten Arbeit verloren geht.
3. Aufträge eigener Geräte brechen sich nie gegenseitig ab. Belegen nur sie die Slots, wird der neue wie bisher abgelehnt und versucht es erneut.
4. Der abgebrochene Auftrag gibt seinen Slot sofort frei; der neue wartet nicht, bis der Modellserver aufgehört hat. Kurze Zeit können beide laufen; bei eigener Nutzung ist das heute genauso.
5. Mit `max_parallel_jobs: 0` gibt es nichts zu verdrängen.
6. Auswählen, Abbrechen und Belegen geschehen unter einer Sperre, damit zwei eigene Geräte nicht denselben Auftrag verdrängen.

**GPU-Auslastung:** `gpu_util_mean_max` (Standard 60 %) ist ein Mittel über `gpu_window_s` (Standard 120 s) und enthält die Last der Fremdaufträge. Läuft der Auftrag eines Fremden schon eine Weile, liegt es über der Grenze, und das eigene Gerät würde abgelehnt, obwohl der Slot frei werden könnte. Für Aufträge eigener Geräte mittelt der Knoten deshalb nur die Messungen ohne Fremdauftrag; bei weniger als drei solchen Messungen im Fenster greift diese Grenze nicht, denn eine einzelne kann noch die Last eines gerade beendeten Auftrags zeigen. Für alle anderen bleibt die Grenze, wie sie ist. Temperaturgrenze und `ram_reserve_gib` bleiben für alle unverändert.

## 3. Der abgebrochene Koordinator

1. Der Anbieter schickt `TASK_CANCEL` mit dem Grund `abbruch durch anbieter`, wie bei eigener Nutzung. Wer den Abbruch ausgelöst hat, sagt er nicht.
2. **Änderung beim Koordinator:** Heute gilt dieser Grund als endgültig. Der Koordinator geht zum nächsten Kandidaten, aber wenn es keinen gibt, scheitert der ganze Schritt, und der abgebrochene Versuch verbraucht einen Platz in `max_subtasks`. Künftig zählt der Grund als vorübergehend nicht verfügbar, wie ein gescheitertes Backend: Der Versuch gibt seinen Platz zurück, und ist kein anderer Kandidat übrig, versucht es der Koordinator nach etwa einer Sekunde erneut. Lehnt der Anbieter dann mit `keine kapazität` ab, weil das eigene Gerät noch rechnet, gilt die übliche Wartezeit für ausgelastete Anbieter, höchstens 2 Minuten oder bis zur Frist ([Protokoll](protocol-v0.1.md) § 7). Das berichtigt auch den Fall der eigenen Nutzung und gilt für jeden Abbruch durch den Ressourcenmanager (Temperatur, Sofort-Stopp), weil der Grund sie nicht unterscheidet.
3. Der Abbruch ändert die Bewertung nicht: Das Kompetenzprofil bewertet nur Urteile und Rückmeldungen zu erfolgreichen Schritten. In `steps[]` bleibt er als `failed` sichtbar.
4. Für abgebrochene Arbeit gibt es wie bisher keine Quittung und keinen Kredit. Die Zeit zählt zu den GPU-Minuten und zum Unchoking-Budget ([Kredit](credit.md) § 5), denn sie wurde verbraucht.

Ältere Koordinatoren behandeln den Abbruch als endgültig, wie schon heute bei eigener Nutzung.

## 4. Anzeige im Netz

`slots_now` zählt gegenüber einem eigenen Gerät auch die Slots, die Stufe 3 belegt. Sonst sähe es den Knoten als ausgelastet und fragte ihn zuletzt. Greift eine andere Grenze, bleibt der Wert 0. Alle anderen sehen wie bisher die freien Slots. Ob ein Slot frei ist oder erst frei würde, kann das eigene Gerät an der Zahl nicht erkennen.

## 5. Konfiguration und Anzeige

```yaml
resources:
  prioritize_own_devices: true   # Aufträge eigener Geräte verdrängen Aufträge anderer
```

Standard `true`: Sind nur eigene Geräte im Netz, ändert sich nichts, weil es niemanden zu verdrängen gibt. `GET /api/status` zeigt die Zahl der laufenden Aufträge je Stufe (`resources.foreign_levels` mit `own_devices`, `members`, `strangers`); das Log nennt eine Verdrängung mit beiden Peers (`fremdauftrag verdrängt`).

## 6. Bedrohungen

| Angriff | Gegenmaßnahme |
|---|---|
| Ein Fremder gibt sich als eigenes Gerät aus | die Stufe hängt an der vom Transport authentifizierten Peer-ID und am Schlüssel des privaten Netzes |
| Ein übernommenes eigenes Gerät verdrängt ständig Fremde | es kann den Knoten ohnehin schon nutzen; aus `trusted_peers` entfernen oder Schlüssel wechseln |
| Ein Fremder schließt aus Abbrüchen, wann der Betreiber aktiv ist | bei eigener Nutzung schon heute möglich; der Grund bleibt allgemein |

## 7. Mehrere Instanzen auf einem Rechner

Privates Netz, Gruppennetz und offenes Netz laufen als getrennte Instanzen, jede mit eigenem Ressourcenmanager. Ohne weitere Einstellung sieht eine Instanz nicht, dass eine andere rechnet, und ein Auftrag über das private Netz verdrängt keinen Fremden im offenen. Die Instanzen eines Betreibers können deshalb eine gemeinsame Datei nennen:

```yaml
# Instanz des privaten Netzes              # Instanz des offenen Netzes
resources:                                 # resources:
  yield_lock: ~/.swarmainet/priority.lock  #   yield_lock: ~/.swarmainet/priority.lock
                                           #   yield: true
```

1. **Vorrang:** Eine Instanz ohne `yield` hält eine geteilte Sperre des Betriebssystems auf `yield_lock`, solange sie eigene Nutzung (mit `prioritize_own_use`) oder einen Auftrag eines eigenen Geräts (mit `prioritize_own_devices`) ausführt.
2. **Weichen:** Eine Instanz mit `yield: true` prüft diese Sperre viermal je Sekunde. Solange eine andere sie hält, bricht sie ihre Aufträge der Stufe 3 ab und nimmt keine neuen an, beides wie in § 3. Das gilt noch 5 s, nachdem sie die Sperre zuletzt gesehen hat: Zwischen den Schritten eines Auftrags ist die Sperre kurz frei, und sonst begänne dort jedes Mal der Auftrag eines Fremden, der gleich wieder abgebrochen würde.
3. Aufträge eigener Geräte bei der Instanz, die weicht, laufen weiter, denn eigene Geräte verdrängen sich nicht gegenseitig (§ 2, Regel 3).
4. **Gegenrichtung:** Solange eine Instanz, die weicht, Aufträge der Stufe 3 ausführt, hält sie eine Sperre auf einer zweiten Datei, `yield_lock` mit der Endung `.foreign`. Die Instanz mit Vorrang lässt Messungen aus dieser Zeit weg, wenn sie die GPU-Auslastung für eigene Geräte mittelt (§ 2). Sonst sähe sie eine ausgelastete GPU, ohne den Grund zu kennen, lehnte das eigene Gerät ab und sperrte so die erste Datei nie.
5. Eine Instanz, die weicht, sperrt die erste Datei nie selbst; ihre eigene Nutzung hat bei den anderen also keinen Vorrang. Gibt es zwischen zwei Instanzen keine Rangfolge, können beide einer dritten weichen.
6. Stürzt ein Prozess ab, löst das Betriebssystem seine Sperren. Lässt sich die Datei beim Start nicht anlegen oder sperren, startet der Knoten nicht.
7. Beide Dateien sind leer, ohne Peer-ID oder Netz. Gegenüber dem Netz ist der Grund einer Absage derselbe wie bei eigener Nutzung, damit niemand von der anderen Instanz erfährt. `GET /api/status` auf localhost zeigt `yielding`.

**Grenzen:** Die Datei muss auf einem lokalen Dateisystem liegen, das alle Instanzen beschreiben können (Container brauchen ein gemeinsames Volume), und die Instanzen müssen auf demselben Rechner laufen; über einen Modellserver anderswo sagt die Sperre nichts. Fremden kann auffallen, dass zwei Peer-IDs gleichzeitig ausgelastet sind; wer das ausschließen will, lässt `yield_lock` weg. Der Grundwert für `vram_budget_gib` und `extra_power_max_w` der Instanz mit Vorrang enthält weiterhin, was die andere Instanz belegt.

## 8. Umsetzung in Ausbaustufen

| Ausbaustufe | Inhalt |
|---|---|
| 1 | Stufen, Verdrängung, GPU-Auslastung, neuer Versuch beim Koordinator, `slots_now`, Konfiguration, Anzeige |
| 2 | gemeinsame Sperrdateien für mehrere Instanzen (§ 7) |

**Abnahmekriterien, Ausbaustufe 1**

- Unit-Tests (`internal/rem`): Ein Slot, belegt von einem Fremden: Ein eigenes Gerät wird angenommen, der Fremde abgebrochen; umgekehrt wird der Fremde abgelehnt; bei freiem Slot wird nichts abgebrochen; bei mehreren Fremden geht der jüngste, ein Mitglied erst nach ihnen; eigene Geräte verdrängen sich nicht; außerhalb der Zeitfenster wird das eigene Gerät abgelehnt, **und der Fremde läuft weiter**; 100 % GPU-Auslastung durch einen Fremdauftrag sperrt ein eigenes Gerät nicht, ohne Fremdauftrag schon.
- Netztests (`internal/node`): Der abgebrochene Koordinator weicht auf einen zweiten Anbieter aus; mit nur einem Anbieter bekommt er seine Antwort, nachdem das eigene Gerät fertig ist, sofern das innerhalb von 2 Minuten und der Frist geschieht; `max_subtasks` wird nicht belastet; Mitglieder brechen nichts ab; `slots_now` unterscheidet sich zwischen eigenem Gerät und Fremdem.
- Hardware: ein Anbieter im offenen Netz mit einem Slot, ein Fremder mit einer langen Antwort, ein Notebook in `trusted_peers`. Das Notebook bekommt sein erstes Token höchstens 2 s später als vom unbelegten Anbieter mit geladenem Modell.

**Abnahmekriterien, Ausbaustufe 2**

- Unit-Tests (`internal/rem/yield_test.go`): Ein eigenes Gerät oder eigene Nutzung bei der Instanz mit Vorrang bricht Fremde und Mitglieder bei der anderen ab, eigene Geräte laufen dort weiter; neue werden bis 5 s nach dem Ende abgelehnt; ein Mitglied oder Fremder bei der Instanz mit Vorrang sperrt nichts; fremde Last bei der Instanz, die weicht, sperrt ein eigenes Gerät nicht aus; mehrere prüfende Instanzen halten sich nicht gegenseitig für eine Sperre; nach einem Absturz ist die Sperre weg.
- Netztest (`internal/node`): Notebook an der privaten Instanz, Fremder an der offenen; der Fremde wird abgebrochen und bekommt seine Antwort danach.
- Hardware: wie Ausbaustufe 1, aber mit zwei Instanzen auf dem Rechner des Anbieters; höchstens 2 s mehr bis zum ersten Token.

**Hardwaretest der Ausbaustufe 1 (28.12.2026):** Anbieter mit Qwen3.8 Flash in vLLM auf einem GPU-Server, ein Slot, eigenes Testnetz ohne Startknoten; Fremder und eigenes Gerät (in `trusted_peers`) als zwei Knoten ohne Modelle auf einem anderen Rechner im LAN. Der Fremde verlangte eine sehr lange Antwort, das eigene Gerät eine kurze.

| Fall | Zeit bis zum ersten Token des eigenen Geräts |
|---|---|
| Anbieter unbelegt | 0,052 s (Median aus 6, höchstens 0,057 s) |
| Slot vom Fremden belegt, verdrängt | 0,145 s (Median aus 5, höchstens 0,162 s) |
| ebenso nach 42 s Last des Fremden, mittlere GPU-Auslastung 72 % bei einer Grenze von 60 % | 0,158 s |
| Slot vom Fremden belegt, alle Knoten mit Version 0.25.0 | keines nach 35 s, dann abgebrochen; der Fremde lief noch |

Das Kriterium (höchstens 2 s mehr) ist erfüllt. Der verdrängte Fremde, für den dies der einzige Anbieter war, versuchte es erneut und bekam seine vollständige Antwort nach insgesamt 14,7 s. Für Fremde gilt die Grenze der GPU-Auslastung weiter: Nach längerer Last lehnt der Anbieter sie ab, bis das Mittel gesunken ist, auch einen gerade verdrängten. Der Anbieter war ein vLLM-Server, der mehrere Anfragen zugleich rechnet; bei einem Server, der eine nach der anderen bearbeitet, wartet das eigene Gerät zusätzlich, bis die abgebrochene Anfrage beendet ist. Nicht auf Hardware getestet: Mitglieder eines Mitgliedsnetzes, mehrere Slots und Knoten an verschiedenen Standorten.

**Hardwaretest der Ausbaustufe 2 (28.12.2026):** dieselben Rechner und dasselbe Modell, aber zwei Instanzen auf dem GPU-Server, eine mit Vorrang für das eigene Gerät und eine mit `yield: true` für den Fremden, jede in einem eigenen Testnetz.

| Fall | Ergebnis |
|---|---|
| beide Instanzen unbelegt | erstes Token des eigenen Geräts nach 0,053 s (Median aus 6, höchstens 0,054 s) |
| Fremder rechnet bei der Instanz, die weicht | erstes Token nach 0,21 s (Median aus 6, höchstens 0,24 s); der Fremde wurde jedes Mal abgebrochen |
| ebenso nach 64 s Last des Fremden, mittlere GPU-Auslastung 67 % bei einer Grenze von 60 % | erstes Token nach 0,17 s |
| ebenso ohne `yield_lock`, Mittel 74 % | eigenes Gerät wegen der GPU-Auslastung abgelehnt, kein Token in 8 s; der Fremde lief weiter |
| Anfrage über das Gateway der Instanz mit Vorrang (eigene Nutzung) | Fremder abgebrochen |
| Instanz mit Vorrang beendet (`SIGKILL`), während sie sperrte | die andere Instanz war nach 5 s wieder frei |

Das Kriterium (höchstens 2 s mehr) ist erfüllt. In einem Lauf durfte der Fremde zu Ende kommen: Er wurde abgebrochen, in den 5 s danach abgelehnt und bekam dann seine Antwort. Das eigene Gerät wartet hier nicht auf den Abbruch, weil die Instanz mit Vorrang einen freien Slot hat und vLLM mehrere Anfragen zugleich rechnet; bei einem Server, der eine nach der anderen bearbeitet, kommen bis zu 0,25 s für die Prüfung der Sperre dazu und die Zeit, bis die abgebrochene Anfrage beendet ist. Die Grenze der GPU-Auslastung war bei der Instanz, die weicht, aus, damit sie den Fremden nicht vorher ablehnt. Nicht auf Hardware getestet: Windows und macOS, Container, mehr als zwei Instanzen.

## 9. Entscheidungen und offene Fragen

1. **Ausbaustufe 2 gleich oder später?** Entschieden: zuerst Ausbaustufe 1. Ausbaustufe 2 folgte danach.
2. **Fast fertige Aufträge:** Soll der Auftrag eines Fremden zu Ende laufen dürfen, wenn er nur noch wenige Sekunden braucht? Umgesetzt: nein. Der Anbieter weiß nicht, wie lang eine Antwort wird, und das eigene Gerät würde auf eine Schätzung warten.
3. **Direkte Nutzung des Modellservers:** Anfragen direkt an Ollama bleiben für den Knoten unsichtbar, abgesehen von der GPU-Auslastung. Vorschlag: ein eigenes Issue.
