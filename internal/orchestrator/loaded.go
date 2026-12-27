// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package orchestrator

import (
	"slices"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/profile"
)

// Geladene Modelle bevorzugen (spec/cooperation.md § 4.5): nur zwischen
// Anbietern desselben Modells, Qualität geht vor.

// firstToken: a hat eben das erste Lebenszeichen geschickt, d nach dem Start.
func (o *Orchestrator) firstToken(a Agent, d time.Duration) {
	o.firstTokens().Add(profile.AgentKey(a.PeerID, a.ID), d)
	o.load.answered(a)
}

// loadedRank: 0 geladen, 1 unbekannt, 2 nicht geladen. Ein erstes Token nach
// der letzten Angabe des Anbieters belegt, dass das Modell geladen ist.
func (o *Orchestrator) loadedRank(a Agent) int {
	switch at := o.load.get(a).answered; {
	case !at.IsZero() && at.After(a.LoadedAt):
		return 0
	case a.Loaded == nil:
		return 1
	case *a.Loaded:
		return 0
	}
	return 2
}

// preferLoaded lässt unter Agenten desselben Modells mit gleicher Eignung,
// die nicht ausgelastet sind, geladene vorrücken. Sie tauschen nur
// untereinander die Plätze. Ein zweiter Durchgang statt eines weiteren
// Sortierkriteriums: "nur bei gleichem Modell" ergäbe keine
// widerspruchsfreie Ordnung über alle Agenten.
func (r *run) preferLoaded(out []Agent, fit func(Agent) float64) {
	type group struct {
		model string
		fit   float64
	}
	places := map[group][]int{}
	for i, a := range out {
		if !a.Busy && !r.o.load.get(a).full {
			g := group{ocrModelName(a), fit(a)}
			places[g] = append(places[g], i)
		}
	}
	for _, idx := range places {
		if len(idx) < 2 {
			continue
		}
		type ranked struct {
			a    Agent
			rank int
		}
		same := make([]ranked, len(idx))
		for k, i := range idx {
			same[k] = ranked{out[i], r.o.loadedRank(out[i])}
		}
		slices.SortStableFunc(same, func(a, b ranked) int { return a.rank - b.rank })
		for k, i := range idx {
			out[i] = same[k].a
		}
	}
}

// spareOrder: Reihenfolge für die Ersatzanfrage. Wer erst laden müsste oder
// ausgelastet ist, kommt nach den anderen.
func (r *run) spareOrder(cands []Agent) []Agent {
	out := slices.Clone(cands)
	late := func(a Agent) int {
		if a.Busy || r.o.load.get(a).full || r.o.loadedRank(a) == 2 {
			return 1
		}
		return 0
	}
	rank := make(map[string]int, len(out))
	for _, a := range out {
		rank[a.key()] = late(a)
	}
	slices.SortStableFunc(out, func(a, b Agent) int { return rank[a.key()] - rank[b.key()] })
	return out
}
