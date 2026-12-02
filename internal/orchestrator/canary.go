// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package orchestrator

import "github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"

// Für Kanarienaufgaben (spec/cooperation.md § 2.3): Sie sollen genau so
// aussehen wie echte Teilaufträge, deshalb nutzt der Knoten dieselben
// Aufforderungen und Schemata wie der Orchestrator.

// VerifierRequest liefert die Nachrichten und das JSON-Schema, mit denen ein
// Prüfer den Entwurf draft zur Aufgabe msgs beurteilt.
func VerifierRequest(msgs []protocol.ChatMessage, draft, skill string) ([]protocol.ChatMessage, string) {
	schema := verdictSchema
	if isMath(skill) {
		schema = mathVerdictSchema
	}
	return verifyPrompt(msgs, draft, skill), schema
}

// ParseVerdict liest das Urteil eines Prüfers: "ok" oder "issues".
func ParseVerdict(s string) (string, error) {
	v, err := parseVerdict(s)
	return v.Verdict, err
}
