// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package profile

import (
	"math/rand/v2"
)

// Besetzung der Rollen nach Profil (spec/cooperation.md § 3.1): Unter gleich
// geeigneten Agenten entscheidet eine Ziehung aus der Bewertung (Thompson
// Sampling). Gut bewertete Agenten kommen meist zuerst, unsichere bekommen
// je nach Unsicherheit ihre Gelegenheit; so entstehen Bewertungen für neue
// Agenten, ohne dass ein fester Erkundungsanteil nötig ist.

// SampleCreator zieht eine Bewertung des Agenten als Ersteller in skill aus
// N(r, RD) mit dem Unsicherheitszuwachs bis jetzt. Ohne Beobachtungen gilt
// der Startwert aus strength (r₀ = 1500 + 50·(strength−5), RD 350).
func (p *Profile) SampleCreator(agent, skill string, strength int, rng *rand.Rand) float64 {
	p.mu.Lock()
	r := NewRating(strength, p.now())
	if a := p.agents[agent]; a != nil {
		if cur := a.Skills[skill]; cur != nil {
			r = cur.Current(p.now())
		}
	}
	p.mu.Unlock()
	return r.R + r.RD*normal(rng)
}

// SampleVerifier zieht die Trefferquote des Agenten als Prüfer in skill aus
// Beta(a, b): beobachtete richtige und falsche Urteile plus Vorwissen aus
// strength im Umfang von drei Urteilen (unbekannte Stärke: 50 %). Ein Prüfer,
// der oft danebenlag, rückt nach hinten, ein unbekannter bekommt Gelegenheiten.
func (p *Profile) SampleVerifier(agent, skill string, strength int, rng *rand.Rand) float64 {
	right, wrong := 0.0, 0.0
	p.mu.Lock()
	if a := p.agents[agent]; a != nil && a.Verifier != nil {
		if v := a.Verifier[skill]; v != nil {
			right, wrong = float64(v.Hit+v.CorrectOK), float64(v.FalseAlarm+v.Miss)
		}
	}
	p.mu.Unlock()
	prior := 0.5
	if strength > 0 {
		prior = float64(min(strength, 10)) / 10
	}
	const priorWeight = 3
	return sampleBeta(rngOr(rng), 1+priorWeight*prior+right, 1+priorWeight*(1-prior)+wrong)
}

func normal(rng *rand.Rand) float64 {
	return rngOr(rng).NormFloat64()
}

func rngOr(rng *rand.Rand) *rand.Rand {
	if rng != nil {
		return rng
	}
	return rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64()))
}
