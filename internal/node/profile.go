// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package node

import (
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/credit"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/orchestrator"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/profile"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

// recordProfile übergibt einen abgeschlossenen Auftrag an das Kompetenzprofil
// (spec/cooperation.md § 2). Mit cooperation.selection: bandit besetzt der
// Orchestrator die Rollen danach (cast).
// took ist die Zeit bis zur Endantwort; latency sagt, ob sie für den
// Latenz-Regler zählt (spec/cooperation.md § 4.3).
func (n *Node) recordProfile(ans *orchestrator.Answer, took time.Duration, latency bool) {
	if n.Profile == nil || ans == nil {
		return
	}
	agents := map[string]orchestrator.Agent{}
	for _, a := range n.Agents() {
		agents[profile.AgentKey(a.PeerID, a.ID)] = a
	}
	steps := make([]profile.Step, 0, len(ans.Steps))
	tokens := 0
	for _, s := range ans.Steps {
		tokens += s.PromptTokens + s.CompletionTokens
		key := profile.AgentKey(s.PeerID, s.AgentID)
		skill := s.Skill
		if skill == "" {
			skill = ans.Skill
		}
		steps = append(steps, profile.Step{
			Role: string(s.Role), Agent: key, Family: s.Family,
			OK: s.Status != protocol.StatusFailed && !cancelledStep(s), Verdict: s.Verdict, Strength: agents[key].StrengthIn(skill), Node: s.Node, Skill: s.Skill,
			Subtask: s.SubtaskID,
		})
	}
	// Seltenheit vor Record: die Bewertung muss schon vor diesem Auftrag bestehen.
	rare := n.rareSteps(ans, steps)
	n.Profile.Record(profile.TaskInfo{ID: ans.TaskID, Skill: ans.Skill, Pattern: string(ans.Pattern), Tokens: tokens, Steps: steps,
		Escalated: ans.Escalated, Seconds: took.Seconds(), Latency: latency && ans.Pattern != orchestrator.PatternDecompose, Speed: ans.Speed,
		Digest: recordedDigest(ans)})
	for _, sub := range rare {
		n.bonus(sub, credit.BonusRarity)
	}
}

// cancelledStep: abgebrochener Versuch (Ersatzanfrage). Er bleibt in der
// Liste, damit die Indizes zu steps[] der Antwort passen (POST /v1/feedback,
// Prüffälle, Boni), zählt aber weder als Erfolg noch als Fehlschlag: Nur
// erfolgreiche Schritte können Endergebnis sein oder bewertet werden.
func cancelledStep(s orchestrator.Step) bool { return s.Status == orchestrator.StepCancelled }

// rate liefert dem Orchestrator die gemessene Bewertung eines Agenten (Kaskade).
func (n *Node) rate(a orchestrator.Agent, skill string) (float64, bool) {
	if n.Profile == nil {
		return 0, false
	}
	return n.Profile.Rating(profile.AgentKey(a.PeerID, a.ID), skill)
}

// measure: Bewertung und Unsicherheit für Vergleiche zwischen Agenten.
func (n *Node) measure(a orchestrator.Agent, skill string) (r, rd float64, ok bool) {
	return n.Profile.Measured(profile.AgentKey(a.PeerID, a.ID), skill)
}

// cast: Ziehung aus dem Kompetenzprofil für die Besetzung einer Rolle,
// als Ersteller (Glicko-2-Bewertung) oder als Prüfer (Trefferquote).
func (n *Node) cast(a orchestrator.Agent, skill string, verifier bool) float64 {
	key := profile.AgentKey(a.PeerID, a.ID)
	if verifier {
		return n.Profile.SampleVerifier(key, skill, a.StrengthIn(skill), nil)
	}
	return n.Profile.SampleCreator(key, skill, a.StrengthIn(skill), nil)
}

// selection: Einstellungen für Bandit und Regler aus cooperation.
func (n *Node) selection() profile.Selection {
	sel := profile.Selection{Exploration: n.Cfg.Cooperation.Exploration, Targets: map[string]float64{}, CascadeErrors: map[string]float64{},
		LatencyTargets: map[string]float64{}, MinFeedback: n.Cfg.Cooperation.MinFeedback}
	for cat, tg := range n.Cfg.Cooperation.Targets {
		if tg.LatencyP90S > 0 {
			sel.LatencyTargets[cat] = float64(tg.LatencyP90S)
		}
		if tg.Quality > 0 {
			sel.Targets[cat] = tg.Quality
		}
		if tg.CascadeError > 0 {
			sel.CascadeErrors[cat] = tg.CascadeError
		}
	}
	return sel
}

// choose wählt das Muster per Bandit (cooperation.selection: bandit).
func (n *Node) choose(c orchestrator.Choice) orchestrator.Pattern {
	feasible := make([]string, len(c.Feasible))
	for i, p := range c.Feasible {
		feasible[i] = string(p)
	}
	sel := n.selection()
	p := n.Profile.ChooseWithin(c.Skill, feasible, string(c.Default), sel, c.Remaining, nil)
	if p == string(c.Default) && n.Profile.Evidence(c.Skill) < sel.MinFeedback {
		return "" // noch kein Beleg: die Regel hat gewählt (spec/cooperation.md § 3.5)
	}
	return orchestrator.Pattern(p)
}

// Feedback nimmt eine Rückmeldung zu einem eigenen Auftrag an (POST /v1/feedback).
func (n *Node) Feedback(fb profile.Feedback) error {
	return n.Profile.Feedback(fb)
}

// ProfileJSON zeigt das Kompetenzprofil (GET /api/profile).
func (n *Node) ProfileJSON() any {
	return map[string]any{"selection": n.Cfg.Cooperation.Selection, "agents": n.Profile.Snapshot(), "recipes": n.Profile.Recipes(),
		"controls": n.Profile.Controls(), "first_token": n.Profile.FirstTokens.View()}
}
