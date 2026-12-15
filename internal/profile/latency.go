// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package profile

import (
	"math"
	"slices"
	"time"
)

// Latenz-Regler (spec/cooperation.md § 4.3), je Aufgabenkategorie: Ist ist
// der p90 der Antwortzeiten seit dem letzten Stufenwechsel (höchstens die
// letzten latencyWindow Aufträge), Soll latency_p90_s, Stellgröße die
// Tempostufe 0 bis MaxSpeed:
//
//	1  Prüfer ohne Nachdenken
//	2  zusätzlich Synthese und Planer ohne Nachdenken
//	3  höchstens Aufwand 2 (kein parallel_verify)
//	4  höchstens Aufwand 1
//	5  nur single
//
// Gemessen wird jeder Auftrag, nicht nur solche mit Rückmeldung; deshalb
// reagiert der Regler schneller als der Qualitätsregler. Qualität geht vor:
// Eine Stufe, auf der die Erfolgsquote den Sollwert verfehlt hat, wird nicht
// betreten, und der Mindestaufwand des Qualitätsreglers schlägt den
// Höchstaufwand der Stufen 3 bis 5 (Choose).

// MaxSpeed: höchste Tempostufe.
const MaxSpeed = 5

const (
	latencyWindow     = 50  // Aufträge im Fenster
	latencyMinSamples = 10  // ab so vielen Aufträgen auf einer Stufe wird geregelt
	latencyRelax      = 0.7 // die Stufe fällt erst unter diesem Anteil des Sollwerts
	latencyCooldown   = 10  // Aufträge zwischen zwei Änderungen
	latencyForget     = 200 // danach darf eine zu langsame Stufe wieder probiert werden
	latencyKp         = 1.0
	latencyKi         = 0.1
	// qualityDecay: Abklingen der Rückmeldungen je Tempostufe (wirksam etwa
	// die letzten 50); qualityMinSamples und qualityZ: Eine Stufe gilt erst
	// als verfehlt, wenn auch die obere Grenze des einseitigen 95-%-
	// Intervalls unter dem Sollwert liegt. Eine einfache Glättung sperrte in
	// der Simulation Stufen mit 95 % Erfolg, weil sie zufällig absackte.
	qualityDecay      = 0.98
	qualityMinSamples = 10
	qualityZ          = 1.645
	// recipeWindow: Antwortzeiten je Muster für die Fristregel.
	recipeWindow     = 50
	recipeMinSamples = 10
)

// SpeedStat: was der Regler über eine Tempostufe weiß.
type SpeedStat struct {
	// P90 zuletzt auf dieser Stufe gemessen; Age: Aufträge seither.
	P90 float64 `json:"p90,omitempty"`
	Age float64 `json:"age,omitempty"`
	// Quality: Erfolgsquote aus Rückmeldungen zu Aufträgen auf dieser Stufe,
	// QSamples ihre wirksame Zahl (beide klingen mit qualityDecay ab, so
	// dass alte Rückmeldungen weniger zählen), QAge Rückmeldungen seither.
	Quality  float64 `json:"quality,omitempty"`
	QSamples float64 `json:"quality_samples,omitempty"`
	QAge     float64 `json:"quality_age,omitempty"`
}

// LatencyState: Zustand des Latenz-Reglers einer Kategorie (GET /api/profile).
type LatencyState struct {
	Target      float64            `json:"target,omitempty"` // Sollwert in Sekunden; 0: aus
	Window      []float64          `json:"window,omitempty"` // Antwortzeiten in Sekunden seit dem letzten Stufenwechsel
	P90         float64            `json:"p90,omitempty"`
	Integral    float64            `json:"integral,omitempty"`
	Output      float64            `json:"output,omitempty"`
	Level       int                `json:"level"`
	SinceChange float64            `json:"since_change,omitempty"`
	Levels      map[int]*SpeedStat `json:"levels,omitempty"`
}

func (c *LatencyState) stat(l int) *SpeedStat {
	if c.Levels == nil {
		c.Levels = map[int]*SpeedStat{}
	}
	s := c.Levels[l]
	if s == nil {
		s = &SpeedStat{}
		c.Levels[l] = s
	}
	return s
}

// p90 eines Fensters (nächster Rang).
func p90(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	s := slices.Clone(xs)
	slices.Sort(s)
	return s[int(math.Ceil(0.9*float64(len(s))))-1]
}

// observe verarbeitet die Antwortzeit eines Auftrags auf Stufe level.
// target: Sollwert in Sekunden (0: Regler aus); quality: Qualitäts-Sollwert.
func (c *LatencyState) observe(sec float64, level int, target, quality float64) {
	c.Target = target
	if target <= 0 {
		// aus: kein Fenster, Stufe 0
		*c = LatencyState{Levels: c.Levels}
		return
	}
	for l, s := range c.Levels {
		if l != c.Level {
			s.Age++
		}
	}
	if level != c.Level {
		return // Auftrag noch auf einer früheren Stufe begonnen
	}
	c.Window = append(c.Window, sec)
	if len(c.Window) > latencyWindow {
		c.Window = c.Window[len(c.Window)-latencyWindow:]
	}
	c.SinceChange++
	if len(c.Window) < latencyMinSamples {
		return
	}
	c.P90 = p90(c.Window)
	cur := c.stat(c.Level)
	cur.P90, cur.Age = c.P90, 0
	e := (c.P90 - target) / target
	if e > 0 || c.P90 < latencyRelax*target {
		// Anti-Windup: an der Grenze wird nicht weiter integriert.
		integral := c.Integral + e
		u := latencyKp*e + latencyKi*integral
		switch {
		case u > MaxSpeed:
			u = MaxSpeed
		case u < 0:
			u = 0
		default:
			c.Integral = integral
		}
		c.Output = u
	}
	c.apply(target, quality)
}

// apply überträgt die Stellgröße auf eine Stufe, mit Hysterese und
// Abklingzeit. Verfehlt die Qualität auf der aktuellen Stufe den Sollwert,
// geht es eine Stufe zurück. Nach oben nicht auf eine Stufe, deren Qualität den Sollwert
// verfehlt hat; nach unten nicht auf eine, die vor kurzem zu langsam war.
// Bleibt die Stufe deshalb, wird das Integral begrenzt, damit es nicht
// weiter drängt. Nach einem Wechsel beginnt das Fenster neu: Der p90 soll
// die neue Stufe zeigen, nicht die alte.
func (c *LatencyState) apply(target, quality float64) {
	want := c.Level
	if c.Output > float64(c.Level)+0.5+levelHysteresis || c.Output < float64(c.Level)-0.5-levelHysteresis {
		want = int(math.Round(c.Output))
	}
	forced := c.Level > 0 && c.qualityMissed(c.Level, quality)
	if forced {
		// Die Qualität hat auf dieser Stufe den Sollwert verfehlt: zurück,
		// auch wenn die Antwortzeit dann wieder steigt.
		want = c.Level - 1
		c.Integral = min(c.Integral, (float64(want)+0.5)/latencyKi)
		c.Output = min(c.Output, float64(want))
	}
	switch {
	case want > c.Level:
		for l := c.Level + 1; l <= want; l++ {
			if c.qualityMissed(l, quality) {
				want = l - 1
				c.Integral = min(c.Integral, (float64(want)+0.5)/latencyKi)
				break
			}
		}
	case want < c.Level && !forced:
		for l := c.Level - 1; l >= want; l-- {
			if s := c.Levels[l]; s != nil && s.P90 > target && s.Age < latencyForget {
				want = l + 1
				c.Integral = max(c.Integral, (float64(want)-0.5)/latencyKi)
				break
			}
		}
	}
	if want != c.Level && c.SinceChange >= latencyCooldown {
		c.Level, c.SinceChange, c.Window = want, 0, nil
	}
}

// qualityMissed: Auf Stufe l lag die Erfolgsquote nachweislich und vor
// kurzem unter dem Qualitäts-Sollwert.
func (c *LatencyState) qualityMissed(l int, quality float64) bool {
	s := c.Levels[l]
	if s == nil || s.QSamples < qualityMinSamples || s.QAge >= levelForget {
		return false
	}
	upper := s.Quality + qualityZ*math.Sqrt(s.Quality*(1-s.Quality)/s.QSamples)
	return upper < quality-qualityParams.deadBand
}

// observeQuality merkt sich eine Rückmeldung zu einem Auftrag auf Stufe level.
func (c *LatencyState) observeQuality(x, w float64, level int) {
	for l, s := range c.Levels {
		if l != level {
			s.QAge += w
		}
	}
	s := c.stat(level)
	d := math.Pow(qualityDecay, w)
	good := s.Quality*s.QSamples*d + x*w
	s.QSamples = s.QSamples*d + w
	s.Quality = good / s.QSamples
	s.QAge = 0
}

// maxEffortAt: Höchstaufwand einer Tempostufe; maxEffort heißt keine Grenze.
func maxEffortAt(level int) int {
	switch {
	case level >= 5:
		return 0
	case level == 4:
		return 1
	case level == 3:
		return 2
	}
	return maxEffort
}

// Speed: Tempostufe des Latenz-Reglers für die Kategorie von skill; 0 ohne
// Sollwert.
func (p *Profile) Speed(skill string) int {
	p.mu.Lock()
	defer p.mu.Unlock()
	cat := Category(skill)
	if p.sel.latencyTarget(cat) <= 0 {
		return 0
	}
	if c := p.ctl[cat]; c != nil {
		return c.Latency.Level
	}
	return 0
}

// recordSeconds: Antwortzeit eines gezählten Auftrags (unter p.mu).
func (p *Profile) recordSeconds(cat, pattern string, sec float64, level int) {
	if pattern != "" {
		st := p.recipe(cat, pattern)
		st.Seconds = append(st.Seconds, sec)
		if len(st.Seconds) > recipeWindow {
			st.Seconds = st.Seconds[len(st.Seconds)-recipeWindow:]
		}
	}
	c := p.controls(cat)
	c.Latency.observe(sec, level, p.sel.latencyTarget(cat), p.sel.target(cat))
}

// tooSlow: Muster, deren gemessener p90 in der Kategorie länger ist als
// remaining (Fristregel); unter p.mu.
func (p *Profile) tooSlow(cat string, remaining time.Duration) map[string]bool {
	out := map[string]bool{}
	if remaining <= 0 {
		return out
	}
	for pat, st := range p.recipes[cat] {
		if len(st.Seconds) >= recipeMinSamples && p90(st.Seconds) > remaining.Seconds() {
			out[pat] = true
		}
	}
	return out
}
