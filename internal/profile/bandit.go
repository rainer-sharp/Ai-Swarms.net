// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package profile

import (
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

// Bandit über Rezepte (spec/cooperation.md § 3): je Aufgabenkategorie und
// Muster eine Beta-Verteilung über die Erfolgsquote und der mittlere
// Token-Verbrauch. Gewählt wird per Thompson Sampling das günstigste Muster,
// dessen gezogene Quote den Sollwert erreicht.

// RecipeStats: Beobachtungen zu einem Muster in einer Kategorie. Alpha und
// Beta zählen gewichtete Erfolge und Misserfolge (ohne Vorwissen).
type RecipeStats struct {
	Alpha  float64 `json:"alpha"`
	Beta   float64 `json:"beta"`
	Tasks  int     `json:"tasks"`  // Aufträge mit diesem Muster
	Tokens float64 `json:"tokens"` // mittlerer Verbrauch je Auftrag
	// Seconds: Antwortzeiten der letzten Aufträge mit diesem Muster
	// (Fristregel des Latenz-Reglers, latency.go).
	Seconds []float64 `json:"seconds,omitempty"`
}

// DefaultTargets: Qualitäts-Sollwerte je Kategorie, bis die Konfiguration
// andere nennt (spec/cooperation.md § 4.1).
var DefaultTargets = map[string]float64{"code": 0.9, "math": 0.95, "general": 0.85}

// priorTokens: Verbrauch je Muster, solange zu wenige Aufträge beobachtet
// sind; grob nach Benchmark Runde 1 (bench/report-r1.md).
var priorTokens = map[string]float64{
	"single": 500, "cascade": 1000, "draft_verify_synthesize": 1600, "parallel": 2200, "parallel_verify": 3400,
}

const minTasksForCost = 3

// Category leitet die Aufgabenkategorie aus der Fähigkeit ab.
func Category(skill string) string {
	switch {
	case skill == "code" || strings.HasPrefix(skill, "code."):
		// "code" allein: Der Router erkannte Code, aber keine Sprache.
		return "code"
	case strings.HasPrefix(skill, "reasoning.math"):
		return "math"
	case strings.HasPrefix(skill, "vision.") || strings.HasPrefix(skill, "modality.image"):
		return "vision"
	case strings.HasPrefix(skill, "facts"):
		return "facts"
	}
	return "general"
}

// Selection sind die Einstellungen des Bandits.
type Selection struct {
	Exploration float64            // Anteil zufälliger Wahl unter den besetzbaren Mustern
	Targets     map[string]float64 // Sollwert je Kategorie; fehlt er, gilt DefaultTargets bzw. 0,85
	// CascadeErrors: zulässige Fehlerquote der günstigen Stufe der Kaskade je
	// Kategorie; fehlt sie, gilt DefaultCascadeError.
	CascadeErrors map[string]float64
	// LatencyTargets: p90-Antwortzeit in Sekunden je Kategorie; fehlt sie,
	// ist der Latenz-Regler für die Kategorie aus.
	LatencyTargets map[string]float64
	// MinFeedback: gewichtete Rückmeldungen zu Endergebnissen, die eine
	// Kategorie haben muss, bevor der Bandit dort das Muster wählt und
	// erkundet (spec/cooperation.md § 3.5); darunter gilt das Regelmuster.
	MinFeedback float64
}

func (s Selection) latencyTarget(cat string) float64 {
	return s.LatencyTargets[cat]
}

func (s Selection) cascadeError(cat string) float64 {
	if v, ok := s.CascadeErrors[cat]; ok && v > 0 {
		return v
	}
	return DefaultCascadeError
}

func (s Selection) target(cat string) float64 {
	if v, ok := s.Targets[cat]; ok {
		return v
	}
	if v, ok := DefaultTargets[cat]; ok {
		return v
	}
	return 0.85
}

// Choose wählt unter feasible ein Muster für eine Aufgabe der Fähigkeit skill.
// def (das Muster nach Regel) bekommt einen Erfolg Vorsprung als Vorwissen.
func (p *Profile) Choose(skill string, feasible []string, def string, sel Selection, rng *rand.Rand) string {
	return p.ChooseWithin(skill, feasible, def, sel, 0, rng)
}

// ChooseWithin wie Choose, mit der Zeit bis zur Frist der Anfrage
// (remaining, 0: keine): Muster, deren gemessener p90 länger ist, fallen
// weg, solange ein anderes bleibt (spec/cooperation.md § 4.3).
func (p *Profile) ChooseWithin(skill string, feasible []string, def string, sel Selection, remaining time.Duration, rng *rand.Rand) string {
	if len(feasible) == 0 {
		return ""
	}
	if rng == nil {
		rng = rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64()))
	}
	cat := Category(skill)
	// Mindestaufwand des Qualitätsreglers (control.go) und Höchstaufwand der
	// Tempostufe (latency.go) gelten auch für die Exploration; verlangt der
	// Qualitätsregler mehr, als die Tempostufe erlaubt, geht die Qualität vor.
	minE := p.MinEffort(skill)
	feasible = withEffort(feasible, minE)
	if maxE := maxEffortAt(p.Speed(skill)); maxE >= minE {
		if capped := slices.DeleteFunc(slices.Clone(feasible), func(x string) bool { return effort[x] > maxE }); len(capped) > 0 {
			feasible = capped
		}
	}
	p.mu.Lock()
	slow := p.tooSlow(cat, remaining)
	stats := p.recipes[cat]
	evidence := p.evidenceLocked(cat)
	p.mu.Unlock()
	if fast := slices.DeleteFunc(slices.Clone(feasible), func(x string) bool { return slow[x] }); len(fast) > 0 {
		feasible = fast
	}
	if evidence < sel.MinFeedback {
		// Noch kein Beleg: Regelmuster, sofern Regler und Frist es zulassen,
		// sonst das aufwendigste, das sie zulassen; keine Erkundung.
		if slices.Contains(feasible, def) {
			return def
		}
		best := feasible[0]
		for _, pat := range feasible[1:] {
			if effort[pat] > effort[best] {
				best = pat
			}
		}
		return best
	}
	if rng.Float64() < sel.Exploration {
		return feasible[rng.IntN(len(feasible))]
	}
	target := sel.target(cat)
	best, bestSample := "", -1.0
	cheap, cheapCost := "", math.Inf(1)
	for _, pat := range feasible {
		var st RecipeStats
		if s := stats[pat]; s != nil {
			st = *s
		}
		a, b := 1+st.Alpha, 1+st.Beta
		if pat == def {
			a++
		}
		x := sampleBeta(rng, a, b)
		cost := priorTokens[pat]
		if st.Tasks >= minTasksForCost || cost == 0 {
			cost = st.Tokens
		}
		if x > bestSample {
			best, bestSample = pat, x
		}
		if x >= target && cost < cheapCost {
			cheap, cheapCost = pat, cost
		}
	}
	if cheap != "" {
		return cheap
	}
	return best
}

// minGames: ab so vielen Partien gilt ein Agent in einer Fähigkeit als gemessen.
const minGames = 3

// Rating: gemessene Bewertung eines Agenten in einer Fähigkeit, sobald sie
// über den Startwert hinaus Gewicht hat (mindestens drei Partien).
func (p *Profile) Rating(agent, skill string) (float64, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	a := p.agents[agent]
	if a == nil || a.Skills[skill] == nil || a.Skills[skill].Games < minGames {
		return 0, false
	}
	return a.Skills[skill].R, true
}

// Measured: Bewertung und Unsicherheit (mit Zuwachs bis jetzt) eines Agenten
// in einer Fähigkeit für Vergleiche zwischen Agenten (spec/cooperation.md
// § 6.3). Ohne mindestens drei Partien in skill zählt die am häufigsten
// gemessene verwandte Fähigkeit (code.python für code), bei Fachgebieten nie
// ein Nachbargebiet.
func (p *Profile) Measured(agent, skill string) (r, rd float64, ok bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	a := p.agents[agent]
	if a == nil {
		return 0, 0, false
	}
	best, name := a.Skills[skill], skill
	if best == nil || best.Games < minGames {
		best = nil
		for s, x := range a.Skills {
			if !protocol.RelatedSkills(s, skill) || x == nil || x.Games < minGames {
				continue
			}
			if best == nil || x.Games > best.Games || x.Games == best.Games && s < name {
				best, name = x, s
			}
		}
	}
	if best == nil {
		return 0, 0, false
	}
	cur := best.Current(p.now())
	return cur.R, cur.RD, true
}

// Evidence: gewichtete Rückmeldungen zu Endergebnissen der Kategorie von
// skill über alle Muster (objektiv 1, Nutzer ¼).
func (p *Profile) Evidence(skill string) float64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.evidenceLocked(Category(skill))
}

func (p *Profile) evidenceLocked(cat string) float64 {
	sum := 0.0
	for _, s := range p.recipes[cat] {
		sum += s.Alpha + s.Beta
	}
	return sum
}

func (p *Profile) recipe(cat, pattern string) *RecipeStats {
	if p.recipes == nil {
		p.recipes = map[string]map[string]*RecipeStats{}
	}
	if p.recipes[cat] == nil {
		p.recipes[cat] = map[string]*RecipeStats{}
	}
	s := p.recipes[cat][pattern]
	if s == nil {
		s = &RecipeStats{}
		p.recipes[cat][pattern] = s
	}
	return s
}

// sampleBeta zieht aus Beta(a, b) über zwei Gamma-Ziehungen.
func sampleBeta(rng *rand.Rand, a, b float64) float64 {
	x, y := sampleGamma(rng, a), sampleGamma(rng, b)
	return x / (x + y)
}

// sampleGamma nach Marsaglia und Tsang (2000); für k < 1 mit dem üblichen
// Aufschlag U^(1/k).
func sampleGamma(rng *rand.Rand, k float64) float64 {
	if k < 1 {
		return sampleGamma(rng, k+1) * math.Pow(rng.Float64(), 1/k)
	}
	d := k - 1.0/3
	c := 1 / math.Sqrt(9*d)
	for {
		x := rng.NormFloat64()
		v := 1 + c*x
		if v <= 0 {
			continue
		}
		v = v * v * v
		u := rng.Float64()
		if u < 1-0.0331*x*x*x*x || math.Log(u) < 0.5*x*x+d*(1-v+math.Log(v)) {
			return d * v
		}
	}
}
