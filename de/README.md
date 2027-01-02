<h1 align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="../logos/png/ai-swarms-net-dark.png">
    <img src="../logos/png/ai-swarms-net-light.png" width="620" alt="AI-Swarms.net">
  </picture>
</h1>

[English](../README.md) · **Deutsch**

<p align="center">
  <a href="https://github.com/rainer-sharp/Ai-Swarms.net/releases/latest"><img alt="Release" src="https://img.shields.io/github/v/release/rainer-sharp/Ai-Swarms.net"></a>
  <a href="../LICENSE"><img alt="Lizenz: AGPL-3.0" src="https://img.shields.io/badge/license-AGPL--3.0-blue"></a>
  <img alt="Linux, macOS, Windows" src="https://img.shields.io/badge/platform-Linux%20%7C%20macOS%20%7C%20Windows-lightgrey">
</p>

**Warum gibt es dieses Projekt überhaupt?**
Der Idee ging im Rahmen einer KI-Fortbildung eine längere Diskussion über den Einsatz von KI in eigenen Projekten und in Unternehmen zur Verbesserung von Prozessen voraus.
Dort haben wir einen intensiven Dialog über die Risiken von Abhängigkeiten zu großen Anbietern und ihren Modellen geführt. Man ist diesen Anbietern komplett hilflos ausgeliefert, sowohl was die Verfügbarkeit als auch das Verhalten von Modellen angeht. Aber wenn man wettbewerbsfähig sein möchte, muss man KI in Zukunft nutzen.

Das hat mir eine schlaflose Nacht beschert und dabei ist mir der Gedanke gekommen, dass der Gegenpol von etwas Großem das Kleine sein kann und es den Begriff der "Schwarmintelligenz" gibt.
Daraus entstand die Idee für dieses Projekt und die folgenden Thesen:
* Ein Schwarm aus kleinen Spezialisten kann die Aufgaben von Modellen großer Anbieter erfüllen.
* Wenn einer aus dem Schwarm ausfällt oder gerade nicht verfügbar ist, können andere seine Aufgabe übernehmen.
* Etwa gleich starke Modelle mit unterschiedlichen Schwerpunkten können zusammen mehr erreichen als jedes für sich – etwa eines, das gut programmiert, und eines, das sich mit Finanzen auskennt, beim Erstellen einer Buchhaltungssoftware. Zwei gleich gute Coding-Modelle gewinnen dagegen wenig voneinander.

Den ersten und zweiten Punkt konnte ich schon mittels Tests mit meinen bescheidenen Möglichkeiten belegen.
Bei dem dritten Punkt scheitere ich an Tests, weil mir die notwendigen Ressourcen fehlen. Es ist zwar alles dafür implementiert, aber einen Nachweis konnte ich nicht erzeugen. Da würde ich mich über Hilfe sehr freuen.

**Lokale Sprachmodelle bilden ein Team – über Rechner, Standorte und Menschen hinweg.** AI-Swarms.net verbindet die Rechner, auf denen Sie Modelle betreiben – mit Ollama, llama.cpp, vLLM oder LM Studio –, zu einem Schwarm: Ihre Geräte zuhause und im Büro, die Rechner eines Vereins oder Teams oder alle im offenen Netz. Ein Knoten je Standort oder Mitglied genügt: Weitere Rechner kommen als Modellserver dazu, und Geräte, Container und Agenten nutzen den Knoten mit einem eigenen Schlüssel. Die Knoten finden sich über das Internet, auch hinter NAT und ohne offene Ports. Für jede Anfrage stellt Ihr Knoten ein Team aus den Modellen aller Knoten zusammen: Ein Modell entwirft, ein Modell einer anderen Familie prüft, und nur bei Mängeln wird nachgebessert. Ihre Anwendungen sprechen mit dem Schwarm wie mit einem einzelnen OpenAI-Endpunkt – ohne Cloud, ohne zentralen Server.

<p align="center"><img src="../docs/de/overview.svg" width="900" alt="Anwendungen nutzen einen OpenAI-Endpunkt; Knoten an mehreren Standorten und einer Gruppe bilden ein Team aus Modellen, Peer-to-Peer"></p>

**Ausprobieren** auf einem Rechner mit einem Modellserver wie Ollama, unter Linux oder macOS – ein Befehl installiert das neueste Release und richtet in einem kurzen Dialog einen Knoten ein; Ihre Modelle findet er selbst:

```sh
curl -fsSL https://raw.githubusercontent.com/rainer-sharp/Ai-Swarms.net/main/install.sh | sh
```

Unter Windows in der PowerShell: `irm https://raw.githubusercontent.com/rainer-sharp/Ai-Swarms.net/main/install.ps1 | iex`. Danach Open WebUI, die IDE oder einen beliebigen OpenAI-Client auf `http://127.0.0.1:7711/v1` richten und das Modell `swarmainet` wählen. Mehr im [Schnellstart](#schnellstart).

<p align="center"><img src="../docs/de/demo.svg" width="900" alt="Eine echte Anfrage: Entwurf von llama3.1:8b auf Knoten A, Prüfung durch Qwen3.8-Flash auf Knoten B mit zwei gefundenen Mängeln, Überarbeitung auf Knoten A, dann die Antwort"></p>

> **Stand:** ein Prototyp in aktiver Entwicklung, im Einsatz auf echter Hardware über mehrere Standorte, mit Messungen statt Versprechen. Protokoll in Version 0.1; inkompatible Änderungen sind noch möglich. Was gemessen ist und was noch offen: [Stand](../docs/de/status.md).

## Warum ein Schwarm

<p align="center"><img src="../docs/assets/AI-Swarms-Werbeanimation-DE.gif" width="800" alt="Was passiert bei einem Ausfall: Mit einem Anbieter steht alles still; im Schwarm fallen einzelne Knoten aus und andere Wege übernehmen. Gemessen: 1 Anbieter 90 %, 2 Anbieter 99,8 %, 3 Anbieter 100 % der Anfragen beantwortet"></p>

- **Kein einzelner Ausfallpunkt:** Es gibt keinen zentralen Server und keinen einzelnen Anbieter. Anfragen laufen direkt zwischen den Knoten; fällt ein Knoten oder Modell aus oder sagt ab, übergibt der Schwarm die Anfrage an einen anderen mit derselben Fähigkeit, und nach einem Ausfall verbinden sich die Knoten von selbst wieder. Je mehr Knoten, desto mehr Ausweichmöglichkeiten: In einer Messung, in der jeder Anbieter ein Fünftel der Zeit ausfiel, beantwortete bei einer Frist von 5 s ein Anbieter 90 % der Anfragen, zwei desselben Modells 99,8 %, drei alle ([Bericht](../bench/de/report-failover.md)).
- **Mehr, als ein Rechner fasst:** Der Schwarm kombiniert Modelle, die nicht gemeinsam in den Speicher eines Rechners passen. In einer Messung löste ein starkes Modell auf einer Maschine mit kleinen Spezialisten und einem Bildmodell auf einer anderen 27 von 30 Aufgaben mit Code, Rechnung und Bild; die großen Modelle allein keine ([Bericht](../bench/de/report-mix-gen-full.md)).
- **Datenschutz von Grund auf:** Ihre Modelle laufen auf Ihrer eigenen Hardware, nicht in einer Cloud. Je Anfrage legen Sie fest, wer sie sehen darf: nur Ihre eigenen Geräte, Ihr vertrauter Kreis, Fremde nur gekürzt und pseudonymisiert, oder alle. Voreingestellt ist der vertraute Kreis; öffentlich wird nichts, was Sie nicht freigeben.
- **Modelle an einer Stelle eingerichtet:** Anwendungen kennen nur die Adresse ihres Knotens und das Modell `swarmainet`. Welche Server und Modelle es gibt, steht einmal im Knoten, der sie anbietet. Kommt ein Server hinzu oder wird ein Modell getauscht, laufen Open WebUI, IDEs, Agenten und eigene Programme unverändert weiter – zu Hause und unterwegs über das private Netz, ohne VPN. Ein Programm etwa, das seine Aufnahmen an einen festen Transkriptionsserver geschickt hat, schickt sie jetzt an seinen Knoten, und der Schwarm wählt das Modell.
- **Arbeit zerlegen und verteilen:** Eine Aufgabe wird in Teile zerlegt, die die passenden Modelle bearbeiten, wo möglich parallel – etwa eine Aufnahme von 57 Minuten, in sieben Stücken in unter drei Minuten transkribiert.

Noch nicht gezeigt ist, ob Chat-Modelle mit unterschiedlichen Schwerpunkten, etwa Programmieren und Finanzen, zusammen bessere Antworten liefern als das beste von ihnen allein. Von zwei Modellen mit demselben Schwerpunkt ist kein großer Gewinn zu erwarten, und die bisherigen Messungen passen dazu. Ein Nachweis braucht Modelle mit wirklich unterschiedlichen Schwerpunkten und größere Tests ([Stand](../docs/de/status.md#was-gezeigt-ist-und-was-offen-bleibt)).

**Ein LLM-Schwarm, kein Agenten-Schwarm.** Mit „KI-Schwarm“ ist meist ein Framework gemeint, in dem ein Programm mehrere Agenten steuert – Rollen mit eigenen Prompts und Werkzeugen, oft alle auf demselben Cloud-Modell. AI-Swarms.net setzt eine Ebene darunter an: Mitglieder des Schwarms sind die Sprachmodelle selbst, auf verschiedenen Rechnern und Modellservern, die sich über ein Peer-to-Peer-Netz finden. Agenten und Anwendungen nutzen den Schwarm wie ein einzelnes Modell. Der Schwarm teilt auch kein Modell auf mehrere Rechner auf: Jedes Modell läuft vollständig auf seinem eigenen Rechner.

## Was es kann

<p align="center"><img src="../docs/assets/openwebui-image-demo.gif" width="800" alt="Open WebUI mit dem Modell swarmainet: eine Bitte um einen Schmetterling auf einem Gartentisch mit Teegedeck, der Schwarm erzeugt das Bild, danach ein Tagpfauenauge auf dem Unterteller; Wartezeiten beschleunigt"></p>

- **Ein Endpunkt für alle Modelle:** OpenAI-kompatible API auf `http://127.0.0.1:7711/v1` für Open WebUI, IDEs und Coding-Agenten, auch mit Werkzeug-Aufrufen.
- **Ein Hub für das ganze lokale Netz:** Andere Geräte, Container und Agenten nutzen einen Knoten mit je eigenem Schlüssel, auf Wunsch über TLS, ohne selbst einen Knoten zu betreiben ([Fernzugriff](../docs/de/usage.md#fernzugriff-aus-dem-lokalen-netz)).
- **Zusammenarbeit nach Muster:** bester Spezialist, mehrere Modelle parallel mit Synthese oder Entwurf mit Prüfung durch eine andere Modellfamilie. Die Antwort zeigt, welches Modell was beigetragen hat.
- **Drei Netzarten:**
  - **Privates Netz** für die eigenen Geräte, abgeschlossen mit einem gemeinsamen Schlüssel.
  - **Gruppennetz** für Vereine, Teams und Firmen: Zertifikat je Knoten, Mitglieder per Einladungslink aufnehmen und einzeln in Sekunden entfernen, ohne zentralen Server.
  - **Offenes Netz** für alle, mit eingeschränkten Rechten für Fremde.
- **Über Standorte hinweg:** Knoten hinter NAT, CGNAT oder DS-Lite finden sich ohne offene Ports, direkt, per Hole Punching oder über einen Helfer.
- **Ihre Daten bleiben bei Ihnen:** Sie legen je Anfrage fest, wer sie sehen darf (nur lokal, vertraute Geräte, öffentlich). Welche Werkzeuge fremde Modelle sehen, bestimmen Sie je Netz.
- **Ihre Hardware bleibt Ihre:** Eigene Anfragen haben Vorrang. Für andere rechnet ein Knoten nur, wenn Sie es einschalten, und nur in Zeitfenstern, unter GPU- und Temperaturgrenzen oder bei PV-Überschuss.
- **Fair im offenen Netz:** Fremde werden im Verhältnis zu dem bedient, was sie zurückgeben, und geprüfte Arbeit zählt mehr als viele Tokens; Trittbrettfahrer und falsche Identitäten bekommen höchstens ein Zehntel der Kapazität, gemessen in einer Simulation und auf Hardware ([Kredit](../spec/de/credit.md)).

## Schnellstart

Voraussetzungen: ein laufender Inferenz-Server mit OpenAI-kompatibler API, z. B. Ollama. Unter Linux und macOS installiert ein Befehl das neueste Release und richtet den Knoten in einem kurzen Dialog ein – Netz, Modelle, Anbieten, Fernzugriff, Dienst ([Installation](../docs/de/installation.md#schnellstart)):

```sh
curl -fsSL https://raw.githubusercontent.com/rainer-sharp/Ai-Swarms.net/main/install.sh | sh
```

Unter Windows in der PowerShell: `irm https://raw.githubusercontent.com/rainer-sharp/Ai-Swarms.net/main/install.ps1 | iex` ([Installation](../docs/de/installation.md#windows)). Fertige Archive für Linux, macOS und Windows liegen in den [Releases](https://github.com/rainer-sharp/Ai-Swarms.net/releases); aus den Quellen bauen und Schritt für Schritt einrichten: [Installation](../docs/de/installation.md).

Läuft der Knoten, ein erster Test:

```sh
curl -s http://127.0.0.1:7711/v1/chat/completions -H 'Content-Type: application/json' \
  -d '{"model":"swarmainet","messages":[{"role":"user","content":"Was ist ein Primzahlsieb?"}]}'
```

Oder in Open WebUI unter *Einstellungen → Verbindungen* die URL `http://127.0.0.1:7711/v1` eintragen und das Modell `swarmainet` wählen. Die Antwort zeigt, welche Modelle daran gearbeitet haben.

- **Welches Netz:** `setup` bietet das offene Netz, ein **eigenes privates Netz** oder einen Einladungslink an. Im privaten Netz sehen nur Ihre Geräte, die Sie einladen, den Knoten; im offenen Netz ist er für andere mit Peer-ID und Adresse sichtbar, nimmt aber keine fremden Aufträge an, bis Sie das einschalten ([Netzarten](../docs/de/networks.md)).
- **Startknoten des Projekts:** Ein neuer Knoten findet das offene Netz über `seed.ai-swarms.net`. Dieser Startknoten hilft nur beim Finden und Verbinden: Er betreibt keine Modelle, sieht weder Anfragen noch Antworten, und verbundene Knoten arbeiten ohne ihn weiter. Was er tut, was er sieht und was bei einem Ausfall passiert: [der öffentliche Startknoten](../docs/de/networks.md#der-öffentliche-startknoten).
- **Weitere Geräte:** Auf einem laufenden Knoten `swarmainet invite -with-key` aufrufen und auf dem neuen Gerät in `setup` den Einladungslink wählen (oder `swarmainet join '<link>'`). Im LAN finden sich die Geräte danach selbst; für mehrere Standorte siehe [Netzarten](../docs/de/networks.md#mehrere-standorte).
- **Geräte und Container ohne eigenen Knoten:** in `setup` den Fernzugriff erlauben und jeder Anwendung einen eigenen Schlüssel geben ([Nutzung](../docs/de/usage.md#fernzugriff-aus-dem-lokalen-netz)).

## Dokumentation

| | |
|---|---|
| [Installation](../docs/de/installation.md) | Bauen, Einrichten, Dauerbetrieb unter Linux und Docker |
| [Nutzung](../docs/de/usage.md) | Modellnamen und Muster, Open WebUI, Coding-Agenten, Befehle, Diagnose |
| [Netzarten](../docs/de/networks.md) | Privates Netz, Gruppennetz, offenes Netz, mehrere Standorte, Helfer |
| [Konfiguration](../docs/de/configuration.md) | Alle Schlüssel und Dateien |
| [Stand](../docs/de/status.md) | Was erprobt ist, was fehlt |
| [Gesamtkonzept](../docs/de/concept.md) | Vision, Entscheidungen, Rollen, Vertrauen, Roadmap |
| [Glossar](../docs/de/glossary.md) | Begriffe aus Netz, Aufträgen, Kooperation und Kredit |
| [Spezifikation](../spec/de/README.md) | Protokoll, Netzschicht, Sicherheitsmodell |
| [Änderungen](CHANGELOG.md) | Änderungen je Version |

Alle Dokumente gibt es auf Englisch und Deutsch; die deutsche Fassung trägt jeweils denselben Dateinamen in einem Unterordner `de/`.

## Sicherheit

AI-Swarms.net ist nicht auditiert. Geben Sie vertrauliche Inhalte nur an eigene Geräte oder Mitglieder eines Gruppennetzes. Im offenen Netz sehen fremde Knoten, was Sie als `public` senden. Schwachstellen bitte nicht öffentlich melden, sondern wie in [SECURITY.md](SECURITY.md) beschrieben.

## Mitwirken

Fehlerberichte, Messungen mit anderen Modellen und Erfahrungen aus anderen Netzen sind willkommen, siehe [CONTRIBUTING.md](CONTRIBUTING.md). Beiträge sind unter den Lizenzen des Projekts willkommen, mit einem Sign-off nach dem [Developer Certificate of Origin](../DCO).

### Hilf mit, das Netz widerstandsfähiger zu machen

Das offene Netz hängt derzeit für neue Knoten an einem einzigen DNS-Seed (`seed.ai-swarms.net`), um hineinzufinden. Wenn Sie helfen möchten, das Netz dezentraler und widerstandsfähiger zu machen, können Sie einen eigenen Seed betreiben – es ist ein einfacher Helferknoten, der nur Verbindungen weiterleitet und an der DHT teilnimmt, ohne GPU. Ein kleiner VPS genügt.

**So tragen Sie bei:**
1. Helferknoten auf einem Server mit öffentlicher IP einrichten
2. Als DNS-Seed konfigurieren (siehe [docs/de/networks.md#eigenen-dns-seed-betreiben](../docs/de/networks.md#eigenen-dns-seed-betreiben))
3. Ihren Seed in [GitHub Discussions → Ankündigungen](https://github.com/rainer-sharp/Ai-Swarms.net/discussions/categories/announcements) teilen

**Konfigurationsbeispiel:**
```yaml
node:
  network_id: swarmainet
  helper: true
  announce: true
  providers: []
```

Nutzer können dann mehrere Seeds für Redundanz konfigurieren:
```yaml
node:
  dns_seeds:
    - "_dnsaddr.seed.ai-swarms.net"
    - "_dnsaddr.seed.ihre-community.org"
```

Je mehr öffentlich erreichbare Knoten es gibt, desto weniger hängt das Netz von einem einzigen Betreiber ab. Vollständige Anleitung: [docs/de/networks.md#eigenen-dns-seed-betreiben](../docs/de/networks.md#eigenen-dns-seed-betreiben).

## Lizenz

AI-Swarms.net ist ein Community-Projekt und freie Software unter der [GNU AGPL-3.0-or-later](../LICENSE). Wer es verändert und weitergibt oder als Dienst im Netz anbietet, muss den Quellcode offenlegen.

Die Dokumentation und die Spezifikation stehen unter [CC BY 4.0](../LICENSE-DOCS), Abgrenzung siehe [LICENSING.md](LICENSING.md).

Die Benchmark-Aufgaben in `bench/` stammen aus HumanEval und GSM8K (© OpenAI, MIT).
