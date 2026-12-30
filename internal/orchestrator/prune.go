// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package orchestrator

import (
	"cmp"
	"slices"
)

// maxTracked: so viele Einträge behält der Knoten je Buch über Agenten und
// Stimmen. Im offenen Netz wechseln die Teilnehmer; ohne Grenze wüchsen die
// Bücher, solange der Knoten läuft.
const maxTracked = 2000

// pruneOldest löscht die am längsten unbenutzten Einträge, sobald m mehr als
// maxTracked hat, und zwar gleich ein Viertel, damit nicht jeder neue Eintrag
// sortieren muss. Einträge mit laufender Arbeit (busy) bleiben immer.
func pruneOldest[V any](m map[string]V, busy func(V) bool, used func(V) int64) {
	if len(m) <= maxTracked {
		return
	}
	type entry struct {
		key  string
		used int64
	}
	var idle []entry
	for k, v := range m {
		if !busy(v) {
			idle = append(idle, entry{k, used(v)})
		}
	}
	slices.SortFunc(idle, func(a, b entry) int { return cmp.Compare(a.used, b.used) })
	for _, e := range idle[:min(len(idle), len(m)-maxTracked*3/4)] {
		delete(m, e.key)
	}
}
