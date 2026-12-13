// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package orchestrator

import (
	"fmt"
	"slices"
	"strings"
)

// Messwerte aus dem Kompetenzprofil bei Planung und Besetzung
// (spec/cooperation.md § 6.3), nur mit cooperation.selection: bandit: Der
// Koordinator behält von einem Plan nur, was ein anderes Modell nachweislich
// besser kann als der Planer oder was diesem fehlt, und ein gesichert besser
// gemessener Agent kommt vor einem, der die Fähigkeit nur angibt. Der Planer
// selbst erfährt nichts aus dem Profil: Mit den Stufen in der Anweisung
// planten Modelle nicht besser und dachten länger nach.

// Stufen einer Fähigkeit gegenüber dem Maßstab, dem Modell, das plant.
const (
	FitMissing   = "missing"    // der Maßstab hat die Fähigkeit nicht
	FitBetter    = "better"     // ein anderer Agent ist gesichert besser
	FitNotBetter = "not_better" // alle gemessen, keiner gesichert besser
	FitUnknown   = "unknown"    // zu wenig Messdaten
)

// better: a ist in skill gesichert besser als b; die Bereiche r ± RD beider
// überschneiden sich nicht.
func (r *run) better(a, b Agent, skill string) bool {
	if r.o.Measure == nil {
		return false
	}
	ra, rda, oka := r.o.Measure(a, skill)
	rb, rdb, okb := r.o.Measure(b, skill)
	return oka && okb && ra-rda > rb+rdb
}

// creatorFit: Eignung je Agent für die Besetzung als Ersteller. Grundlage
// ist die angegebene Fähigkeit (skillScore); wer sie angibt, aber gesichert
// schlechter ist als ein Agent mit geringerer Eignung, rückt hinter diesen.
// Ein Wert je Agent statt paarweiser Vergleiche, damit die Reihenfolge auch
// mit ungemessenen Agenten eindeutig bleibt.
func (r *run) creatorFit(agents []Agent, skill string) map[string]float64 {
	fit := make(map[string]float64, len(agents))
	for _, a := range agents {
		fit[a.key()] = skillScore(a, skill)
	}
	if r.o.Measure == nil || specialSkill(skill) {
		return fit
	}
	for _, a := range agents {
		own := skillScore(a, skill)
		for _, b := range agents {
			if s := skillScore(b, skill); s < own && r.better(b, a, skill) {
				fit[a.key()] = min(fit[a.key()], s-0.1)
			}
		}
	}
	return fit
}

// skillLevels: Stufe je Fähigkeit gegenüber ref; general fehlt, denn das ist
// der Maßstab selbst. nil ohne Kompetenzprofil.
func (r *run) skillLevels(ref Agent, skills []string) map[string]string {
	if r.o.Measure == nil {
		return nil
	}
	var all []Agent
	for _, a := range r.o.Dir.Agents() {
		if r.admits(a) {
			all = append(all, a)
		}
	}
	levels := map[string]string{}
	for _, s := range skills {
		if s != "general" {
			levels[s] = r.level(ref, s, fitting(slices.Clone(all), s))
		}
	}
	return levels
}

func (r *run) level(ref Agent, skill string, agents []Agent) string {
	if specialSkill(skill) {
		return FitMissing
	}
	_, _, measured := r.o.Measure(ref, skill)
	for _, a := range agents {
		if a.key() == ref.key() {
			continue
		}
		if r.better(a, ref, skill) {
			return FitBetter
		}
		if skillScore(a, skill) >= 2 {
			if _, _, ok := r.o.Measure(a, skill); !ok {
				measured = false
			}
		}
	}
	if measured {
		return FitNotBetter
	}
	return FitUnknown
}

// worthwhile: Die Zerlegung bringt etwas, weil mindestens eine Teilaufgabe
// eine Fähigkeit braucht, die dem Maßstab fehlt, in der ein anderer besser
// ist oder für die Messdaten fehlen. Kleine Planer zerlegen sonst auch
// einfache Fragen. Ohne Kompetenzprofil gilt der Plan wie er ist.
func worthwhile(p plan, levels map[string]string) bool {
	return levels == nil || slices.ContainsFunc(p.Nodes, func(n planNode) bool {
		l := levels[n.Skill]
		return l != "" && l != FitNotBetter
	})
}

// mergeRest fasst die Teilaufgaben zusammen, die der Maßstab ohnehin am
// besten selbst löst (general oder not_better): Einzeln kosten sie nur
// zusätzliche Aufrufe. Planer halten sich daran nicht zuverlässig. Haben alle
// dieselbe Fähigkeit, bleibt sie (Prüfanweisung, Kompetenzprofil), sonst gilt
// general. Entstünde ein Kreis oder ein zu langer Text, bleibt der Plan.
func mergeRest(p plan, levels map[string]string) plan {
	if levels == nil {
		return p
	}
	rest := map[string]bool{}
	for _, n := range p.Nodes {
		if l := levels[n.Skill]; l == "" || l == FitNotBetter {
			rest[n.ID] = true
		}
	}
	if len(rest) < 2 {
		return p
	}
	var one planNode
	var texts []string
	out := plan{Synthesis: p.Synthesis}
	at := -1 // Platz der zusammengefassten Teilaufgabe
	for _, n := range p.Nodes {
		if !rest[n.ID] {
			m := n
			m.Deps = nil
			out.Nodes = append(out.Nodes, m)
			continue
		}
		if at < 0 {
			at = len(out.Nodes)
			one = planNode{ID: n.ID, Skill: n.Skill}
			out.Nodes = append(out.Nodes, one)
		}
		if n.Skill != one.Skill {
			one.Skill = "general"
		}
		texts = append(texts, fmt.Sprintf("%d) %s", len(texts)+1, n.Prompt)) // ohne Wörter, damit die Sprache erkennbar bleibt
		for _, d := range n.Deps {
			if !rest[d] {
				one.Deps = append(one.Deps, d)
			}
		}
	}
	one.Prompt = strings.Join(texts, "\n\n")
	if len(one.Prompt) > maxNodePrompt {
		return p
	}
	slices.Sort(one.Deps)
	one.Deps = slices.Compact(one.Deps)
	out.Nodes[at] = one
	deps := map[string][]string{}
	for _, n := range p.Nodes {
		deps[n.ID] = n.Deps
	}
	for i := range out.Nodes {
		if i == at {
			continue
		}
		n := &out.Nodes[i]
		for _, d := range deps[n.ID] {
			if rest[d] {
				d = one.ID
			}
			if !slices.Contains(n.Deps, d) {
				n.Deps = append(n.Deps, d)
			}
		}
	}
	if _, err := order(out.Nodes); err != nil {
		return p
	}
	return out
}
