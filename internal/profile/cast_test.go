// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package profile

import (
	"math/rand/v2"
	"testing"
)

// TestCastLearnsCreators: Geschlossener Kreis aus Besetzung und objektiven
// Signalen. Zwei künstliche Agenten mit 90 % und 40 % Trefferquote, gleich
// angegebener Stärke: Nach kurzer Lernzeit bekommt der gute die meisten
// Aufträge, der schlechte noch gelegentlich welche. Ein später
// hinzukommender, unbekannter Agent wird erprobt, statt übergangen zu werden.
func TestCastLearnsCreators(t *testing.T) {
	p := Open("")
	rng := rand.New(rand.NewPCG(3, 4))
	quality := map[string]float64{"good": 0.9, "bad": 0.4}
	pick := func(agents []string) string {
		best, bestV := "", 0.0
		for _, a := range agents {
			if v := p.SampleCreator(a, "code.python", 5, rng); best == "" || v > bestV {
				best, bestV = a, v
			}
		}
		return best
	}
	count := map[string]int{}
	solved := 0
	for i := range 300 {
		agents := []string{"good", "bad"}
		if i >= 200 {
			agents = append(agents, "new")
			quality["new"] = 0.9
		}
		a := pick(agents)
		ok := rng.Float64() < quality[a]
		id := draftTask(p, a, "", "")
		if err := p.Feedback(Feedback{TaskID: id, Good: ok, Objective: true}); err != nil {
			t.Fatal(err)
		}
		if i >= 100 && i < 200 {
			count[a]++
			if ok {
				solved++
			}
		}
		if i >= 200 && a == "new" {
			count["new"]++
		}
	}
	if count["good"] < 85 || count["bad"] == 0 {
		t.Fatalf("aufträge 100–199: gut %d, schlecht %d", count["good"], count["bad"])
	}
	if solved < 80 { // zufällige Wahl läge bei 65
		t.Fatalf("gelöst %d von 100", solved)
	}
	if count["new"] < 10 {
		t.Fatalf("neuer agent nur %d-mal erprobt", count["new"])
	}
}

// TestCastVerifiers: Ein Prüfer mit vielen richtigen Urteilen kommt meist vor
// einem mit vielen Fehlalarmen; ein unbekannter kommt gelegentlich zuerst
// (einige Prozent) und wird so erprobt, ein schlechter so gut wie nie.
func TestCastVerifiers(t *testing.T) {
	p := Open("")
	*p.verifierStats("good", "code.python") = VerifierStats{Hit: 10, CorrectOK: 20, FalseAlarm: 2, Miss: 1}
	*p.verifierStats("bad", "code.python") = VerifierStats{Hit: 3, CorrectOK: 5, FalseAlarm: 20, Miss: 5}
	rng := rand.New(rand.NewPCG(5, 6))
	wins := map[string]int{}
	for range 2000 {
		best, bestV := "", -1.0
		for _, a := range []string{"good", "bad", "unknown"} {
			if v := p.SampleVerifier(a, "code.python", 0, rng); v > bestV {
				best, bestV = a, v
			}
		}
		wins[best]++
	}
	if wins["good"] < 1000 || wins["bad"] > 100 || wins["unknown"] < 40 {
		t.Fatalf("erste wahl: %v", wins)
	}
}

// TestMeasured: Ohne Partien in der Fähigkeit zählt die am häufigsten
// gemessene desselben Bereichs; unter drei Partien gilt nichts als gemessen.
func TestMeasured(t *testing.T) {
	p := Open("")
	play := func(skill string, n int, ok bool) {
		for range n {
			p.RecordCanary(CanaryResult{Agent: "a", Skill: skill, Correct: ok})
		}
	}
	play("code.go", 2, true)
	if _, _, ok := p.Measured("a", "code.go"); ok {
		t.Fatal("zwei partien gelten als gemessen")
	}
	play("code.python", 10, false)
	play("code.rust", 4, true)
	if r, rd, ok := p.Measured("a", "code"); !ok || r >= 1500 || rd >= 350 {
		t.Fatalf("code: %f %f %v", r, rd, ok)
	}
	if r, _, ok := p.Measured("a", "code.rust"); !ok || r <= 1500 {
		t.Fatalf("code.rust: %f %v", r, ok)
	}
	for _, s := range []string{"reasoning.math", "general"} {
		if _, _, ok := p.Measured("a", s); ok {
			t.Fatalf("%s gilt als gemessen", s)
		}
	}
}

// TestMeasuredDomains: Messwerte aus einem Nachbargebiet zählen nicht, die
// einer Verfeinerung schon (spec/domains.md § 2).
func TestMeasuredDomains(t *testing.T) {
	p := Open("")
	for range 5 {
		p.RecordCanary(CanaryResult{Agent: "a", Skill: "domain.medicine", Correct: true})
	}
	if _, _, ok := p.Measured("a", "domain.finance"); ok {
		t.Fatal("messwert in medizin zählt für finanzen")
	}
	for range 4 {
		p.RecordCanary(CanaryResult{Agent: "a", Skill: "domain.finance.tax", Correct: false})
	}
	if r, _, ok := p.Measured("a", "domain.finance"); !ok || r >= 1500 {
		t.Fatalf("verfeinerung: %f %v", r, ok)
	}
}
