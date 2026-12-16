// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package node

import (
	"log/slog"
	"slices"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/credit"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/orchestrator"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/profile"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

// rareProviders: Bis zu so vielen Anbietern gilt eine Fähigkeit als selten
// (spec/credit.md § 6.1).
const rareProviders = 2

// bonus meldet dem Journal einen Anlass für einen Teilauftrag; ohne Quittung
// (eigene Agenten) wartet er, bis er vergessen wird.
func (n *Node) bonus(subtask string, kind credit.BonusKind) {
	if n.bonuses == nil || subtask == "" {
		return
	}
	if err := n.bonuses.Signal(subtask, kind); err != nil {
		slog.Warn("kredit: bonus nicht gespeichert", "teilauftrag", subtask, "anlass", kind, "err", err)
	}
}

// bonusSignal übersetzt Signale des Kompetenzprofils in Boni. Läuft unter
// der Sperre des Profils.
func (n *Node) bonusSignal(s profile.Signal) {
	switch s.Kind {
	case profile.SignalPassed, profile.SignalTrustedOK:
		n.bonus(s.Subtask, credit.BonusQuality)
	case profile.SignalFailed:
		n.bonus(s.Subtask, credit.BonusFailed)
	case profile.SignalConfirmed:
		n.bonus(s.Subtask, credit.BonusVerifier)
	}
}

// rareSteps: Teilaufträge fremder Ersteller, die den Seltenheitsbonus
// bekommen: höchstens zwei bekannte Anbieter der Fähigkeit, schon eine
// Bewertung darin, kein negatives Signal (gescheiterte Prüffälle, issues
// eines bewährten Prüfers). steps sind die Schritte fürs Profil, in
// derselben Reihenfolge wie ans.Steps.
func (n *Node) rareSteps(ans *orchestrator.Answer, steps []profile.Step) []string {
	if n.Profile == nil || n.bonuses == nil {
		return nil
	}
	providers := map[string][]string{} // Fähigkeit → fremde Peers
	for _, a := range n.Agents() {
		if a.Local || a.PeerID == "" {
			continue
		}
		for _, sk := range a.Skills {
			if !slices.Contains(providers[sk], a.PeerID) {
				providers[sk] = append(providers[sk], a.PeerID)
			}
		}
	}
	var out []string
	for i, s := range ans.Steps {
		if s.SubtaskID == "" || s.PeerID == "" || s.Status == protocol.StatusFailed || s.Status == orchestrator.StepCancelled ||
			(s.Role != protocol.RoleSpecialist && s.Role != protocol.RoleSynthesizer) {
			continue
		}
		sk := s.Skill
		if sk == "" {
			sk = ans.Skill
		}
		if sk == "" || len(providers[sk]) == 0 || len(providers[sk]) > rareProviders {
			continue
		}
		if _, rated := n.Profile.Rating(steps[i].Agent, sk); !rated {
			continue
		}
		if passed, ok := s.Check.Signal(); ok && !passed {
			continue
		}
		negative := false
		for k, v := range steps {
			if v.Role == string(protocol.RoleVerifier) && v.Verdict == "issues" && profile.Reviewed(steps, k) == i &&
				n.Profile.VerifierTrusted(v.Agent, sk) {
				negative = true
			}
		}
		if !negative {
			out = append(out, s.SubtaskID)
		}
	}
	return out
}
