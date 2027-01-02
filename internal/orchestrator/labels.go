// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package orchestrator

import (
	"fmt"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

// Texte im Denkbereich (Überschriften der Schritte, Hinweise) gehen in die
// Antwort an die Anwendung und folgen der Sprache der Anfrage: bei einer
// englischen Anfrage englisch, sonst deutsch. Logs und Einschränkungen
// (Answer.Limitations) bleiben deutsch.
var english = map[string]string{
	"Entwurf":           "Draft",
	"Prüfung":           "Review",
	"ohne Nachdenken":   "without thinking",
	"Ersatzanfrage":     "hedged request",
	"Überarbeitung":     "Revision",
	"Synthese":          "Synthesis",
	"Eskalation":        "Escalation",
	"Lösung":            "Solution",
	"Plan":              "Plan",
	"Minimierung":       "Minimisation",
	"Pseudonymisierung": "Pseudonymisation",
	"Bildinhalt":        "Image content",

	"Urteil: in Ordnung":                "Verdict: fine",
	"Urteil: Mängel":                    "Verdict: flaws",
	"Urteil: keines, Antwort ungeprüft": "Verdict: none, answer unchecked",
	"*nicht verwendet: %s*":             "*not used: %s*",
	"Aufgabenart laut %s: %s.":          "Kind of task according to %s: %s.",
	"Fachgebiet: %s.":                   "Subject area: %s.",
	"Prüfer unsicher (Konfidenz %.2f unter der Schwelle %.2f): Eskalation.": "Verifier unsure (confidence %.2f below the threshold %.2f): escalating.",

	"Für fremde Knoten gekürzt: %d Nachrichten (%d Zeichen) zu einer Aufgabe mit %d Zeichen.":                                                                                        "Shortened for foreign nodes: %d messages (%d characters) into a task of %d characters.",
	"Für fremde Knoten werden %d Namen, Firmen, Orte und eigene Begriffe ersetzt, dazu E-Mail-Adressen, Telefonnummern, IBAN, Kartennummern, IP-Adressen, Passwörter und Schlüssel.": "For foreign nodes, %d names, companies, places and own terms are replaced, as well as e-mail addresses, phone numbers, IBANs, card numbers, IP addresses, passwords and keys.",

	"Prüfpunkt unbrauchbar (%s), neuer Plan.": "Checkpoint unusable (%s), new plan.",
	"%s Antwort ohne Zerlegung (%s).":         "%s Answering without decomposition (%s).",
	"Bildinhalt nicht erfasst.":               "Image content not captured.",
	"Budget reicht nicht für eine Zerlegung.": "Budget too small for a decomposition.",
	"Kein Plan.":                           "No plan.",
	"Plan ungültig: %s.":                   "Plan invalid: %s.",
	"Der Planer sieht keine Teilaufgaben.": "The planner sees no subtasks.",
	"Kein anderes Modell ist für die Teile nachweislich besser.":           "No other model has proven better at the parts.",
	"Fortgesetzt ab Prüfpunkt: Plan mit %d Teilaufgaben, %d davon fertig.": "Resumed from checkpoint: plan with %d subtasks, %d of them done.",
	"Teilaufgaben:":                    "Subtasks:",
	" nach %s":                         " after %s",
	"Teilaufgabe %s: gescheitert (%s)": "Subtask %s: failed (%s)",
	"Teilaufgabe %s: fertig (%s)":      "Subtask %s: done (%s)",
	"Die Synthese hat Code aus %d Teilaufgaben ausgelassen; er ist unverändert angehängt.": "The synthesis left out code from %d subtasks; it is attached unchanged.",
}

// English: Die Anfrage ist englisch; Texte in der Antwort folgen ihr
// (auch für das Gateway).
func English(msgs []protocol.ChatMessage) bool { return detectLanguage(lastUser(msgs)) == "en" }

// pick wählt die Anweisung an ein Modell, dessen Text der Nutzer sieht
// (Prüfer, Synthese): bei einer englischen Anfrage die englische Fassung.
// Kleine Modelle folgen sonst Wendungen der deutschen Anweisung wörtlich
// (etwa „Offene Risiken“), trotz languageNote.
func pick(msgs []protocol.ChatMessage, de, en string) string {
	if English(msgs) {
		return en
	}
	return de
}

// tr übersetzt einen Text des Denkbereichs bei einer englischen Anfrage und
// setzt args wie fmt.Sprintf ein.
func (r *run) tr(de string, args ...any) string {
	f := de
	if r.en {
		if e, ok := english[de]; ok {
			f = e
		}
	}
	if len(args) == 0 {
		return f
	}
	return fmt.Sprintf(f, args...)
}
