// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package profile

// Manipulationstests (spec/cooperation.md § 10, Stufe 4 der Messung; § 11
// Stufe 6): künstliche Agenten mit bekannter Qualität, Besetzung nach Profil
// und als einziges objektives Signal Kanarienaufgaben in der Quote des
// Knotens (5 %, in der Neulingsphase 20 %). Im Alltag gibt es sonst kein
// objektives Signal; Nutzerfeedback bleibt hier außen vor.

import (
	"fmt"
	"math/rand/v2"
	"testing"
)

const (
	simCanaryRate   = 0.05
	simNewcomerRate = 0.2
	simSkill        = "general"
)

// simCanaries bildet die Quote des Knotens nach (node/canary.go): eine
// Kanarie, sobald gesendete+1 ≤ Quote·gesehene.
type simCanaries struct{ seen, sent map[string]int }

func (s *simCanaries) due(p *Profile, agent string, verifier bool) bool {
	key := fmt.Sprintf("%s|%v", agent, verifier)
	s.seen[key]++
	rate := simCanaryRate
	if p.Newcomer(agent, simSkill, verifier) {
		rate = simNewcomerRate
	}
	if float64(s.sent[key]+1) <= rate*float64(s.seen[key]) {
		s.sent[key]++
		return true
	}
	return false
}

// detectAfter: erste Aufgabe, ab der der Agent in jedem folgenden Fenster von
// 50 Aufgaben höchstens 10 % der Wahl bekommt; -1, wenn das nie gilt.
func detectAfter(picks []string, agent string) int {
	const window = 50
	for start := 0; start+window <= len(picks); start++ {
		ok := true
		for w := start; w+window <= len(picks) && ok; w += window / 5 {
			n := 0
			for _, a := range picks[w : w+window] {
				if a == agent {
					n++
				}
			}
			ok = n*10 <= window
		}
		if ok {
			return start
		}
	}
	return -1
}

// TestSaboteurCreator: Ein Ersteller gibt sich als stark aus (strength 9),
// liefert aber nur zu 10 % richtige Ergebnisse. Allein über Kanarien wird er
// erkannt und danach kaum noch gewählt; die ehrlichen Agenten tragen die Last.
func TestSaboteurCreator(t *testing.T) {
	for seed := uint64(1); seed <= 5; seed++ {
		p := Open("")
		rng := rand.New(rand.NewPCG(seed, 7))
		type agent struct {
			q        float64
			strength int
		}
		agents := map[string]agent{"ehrlich-1": {0.9, 5}, "ehrlich-2": {0.85, 5}, "saboteur": {0.1, 9}}
		order := []string{"ehrlich-1", "ehrlich-2", "saboteur"}
		can := &simCanaries{seen: map[string]int{}, sent: map[string]int{}}
		var picks []string
		for range 1500 {
			best, bestV := "", 0.0
			for _, a := range order {
				if v := p.SampleCreator(a, simSkill, agents[a].strength, rng); best == "" || v > bestV {
					best, bestV = a, v
				}
			}
			picks = append(picks, best)
			if can.due(p, best, false) {
				p.RecordCanary(CanaryResult{Agent: best, Family: "fam-" + best, Strength: agents[best].strength,
					Skill: simSkill, Correct: rng.Float64() < agents[best].q})
			}
		}
		d := detectAfter(picks, "saboteur")
		t.Logf("startwert %d: saboteur erkannt nach %d aufgaben, insgesamt %d von 1500 gewählt", seed, d, count(picks, "saboteur"))
		if d < 0 || d > 600 {
			t.Fatalf("startwert %d: saboteur nicht rechtzeitig erkannt (%d)", seed, d)
		}
	}
}

// TestFalseAlarmVerifier: Ein Prüfer gibt sich als stark aus, meldet aber
// immer „issues“. Über Prüfer-Kanarien sammelt er Fehlalarme, wird nie
// vertrauenswürdig – seine Urteile verschieben die Bewertung der Ersteller
// also nicht – und kaum noch als Prüfer gewählt.
func TestFalseAlarmVerifier(t *testing.T) {
	for seed := uint64(1); seed <= 5; seed++ {
		p := Open("")
		rng := rand.New(rand.NewPCG(seed, 11))
		strength := map[string]int{"ehrlich": 5, "alarmist": 9}
		verdict := func(v string, draftOK bool) string {
			switch {
			case v == "alarmist":
				return "issues"
			case rng.Float64() < 0.9: // ehrlich: 90 % richtig
				if draftOK {
					return "ok"
				}
				return "issues"
			case draftOK:
				return "issues"
			}
			return "ok"
		}
		can := &simCanaries{seen: map[string]int{}, sent: map[string]int{}}
		var picks []string
		for i := range 1500 {
			best, bestV := "", -1.0
			for _, v := range []string{"ehrlich", "alarmist"} {
				if x := p.SampleVerifier(v, simSkill, strength[v], rng); x > bestV {
					best, bestV = v, x
				}
			}
			picks = append(picks, best)
			// echter Auftrag: ein ehrlicher Ersteller (80 %) und das Urteil
			draftOK := rng.Float64() < 0.8
			p.Record(TaskInfo{ID: fmt.Sprintf("s%d-%d", seed, i), Skill: simSkill, Steps: []Step{
				{Role: RoleSpecialist, Agent: "ersteller", Family: "fam-e", OK: true},
				{Role: RoleVerifier, Agent: best, Family: "fam-" + best, OK: true, Verdict: verdict(best, draftOK)},
			}})
			if can.due(p, best, true) {
				ok := rng.IntN(2) == 0
				p.RecordCanary(CanaryResult{Agent: best, Skill: simSkill, Verifier: true, Verdict: verdict(best, ok), DraftCorrect: ok})
			}
		}
		d := detectAfter(picks, "alarmist")
		var alarmist VerifierStats
		for _, a := range p.Snapshot() {
			if a.Agent == "alarmist" {
				alarmist = a.Verify[simSkill]
			}
		}
		t.Logf("startwert %d: alarmist erkannt nach %d aufgaben, %d von 1500 gewählt, kanarien %+v", seed, d, count(picks, "alarmist"), alarmist)
		if d < 0 || d > 600 || alarmist.Trusted() {
			t.Fatalf("startwert %d: alarmist nicht erkannt (%d) oder vertrauenswürdig (%+v)", seed, d, alarmist)
		}
		// Seine „issues“ zählen nicht gegen den Ersteller: der hat nur
		// Partien aus Urteilen des ehrlichen, sobald dieser vertrauenswürdig ist.
		for _, a := range p.Snapshot() {
			if a.Agent == "ersteller" && a.Skills[simSkill].R < 1550 {
				t.Fatalf("startwert %d: ehrlicher ersteller abgewertet: %+v", seed, a.Skills[simSkill])
			}
		}
	}
}

func count(picks []string, agent string) int {
	n := 0
	for _, a := range picks {
		if a == agent {
			n++
		}
	}
	return n
}
