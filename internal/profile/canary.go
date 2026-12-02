// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package profile

// Kanarienaufgaben (spec/cooperation.md § 2.3): Aufgaben mit bekannter
// Lösung, unauffällig zwischen echten Teilaufträgen. Ihr Ergebnis ist ein
// objektives Signal mit vollem Gewicht – für Ersteller eine Partie, für
// Prüfer ein Treffer, Fehlalarm, richtiges „ok“ oder Übersehen.

// newcomerRD: Bis zu dieser Unsicherheit gilt ein Ersteller als neu und
// bekommt mehr Kanarienaufgaben (Neulingsphase).
const newcomerRD = 150.0

// CanaryResult ist das Ergebnis einer Kanarienaufgabe.
type CanaryResult struct {
	Agent    string // AgentKey
	Family   string
	Strength int
	Skill    string
	// Verifier: Prüfer-Kanarie; Verdict ist sein Urteil, DraftCorrect, ob der
	// vorgelegte Entwurf stimmte. Sonst Ersteller-Kanarie mit Correct.
	Verifier     bool
	Verdict      string
	DraftCorrect bool
	Correct      bool
}

// RecordCanary verbucht eine Kanarienaufgabe. Sie fließt nicht in Bandit und
// Regler ein, weil sie kein Auftrag eines Nutzers ist.
func (p *Profile) RecordCanary(c CanaryResult) {
	if c.Agent == "" || c.Skill == "" {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if c.Verifier {
		if c.Verdict != "ok" && c.Verdict != "issues" {
			return
		}
		v := p.verifierStats(c.Agent, c.Skill)
		switch {
		case c.Verdict == "issues" && !c.DraftCorrect:
			v.Hit++
		case c.Verdict == "issues":
			v.FalseAlarm++
		case c.DraftCorrect:
			v.CorrectOK++
		default:
			v.Miss++
		}
	} else {
		score := 0.0
		if c.Correct {
			score = 1
		}
		p.play(Step{Agent: c.Agent, Family: c.Family, Strength: c.Strength}, c.Skill, score, WeightObjective)
	}
	p.saveLocked()
}

// Newcomer: Der Agent ist in dieser Rolle und Fähigkeit noch kaum beurteilt
// (Ersteller: hohe Unsicherheit; Prüfer: weniger Urteile, als für Gewicht
// nötig) und bekommt deshalb mehr Kanarienaufgaben.
func (p *Profile) Newcomer(agent, skill string, verifier bool) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	a := p.agents[agent]
	if a == nil {
		return true
	}
	if verifier {
		v := a.Verifier[skill]
		return v == nil || v.Checks() < verifierMinChecks
	}
	r := a.Skills[skill]
	return r == nil || r.Current(p.now()).RD > newcomerRD
}
