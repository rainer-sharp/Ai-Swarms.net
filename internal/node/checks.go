// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package node

// Code-Prüfung in Aufträgen (spec/cooperation.md § 2.5, Stufe 1): Der Knoten
// prüft für eigene Anfragen den Code in der Sandbox und verbucht das Ergebnis
// als objektives Signal im Kompetenzprofil. Prüffälle fremder Koordinatoren
// führt er nicht aus.

import (
	"context"
	"log/slog"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/orchestrator"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/profile"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/sandbox"
)

// checkCode ist der Hook Orchestrator.Check: längster Python-Block der
// Antwort, geprüft mit den Paaren aus Eingabe und Ausgabe.
func (n *Node) checkCode(ctx context.Context, answer string, c *orchestrator.Checks) *orchestrator.CheckResult {
	if err := sandbox.Available(); err != nil {
		return &orchestrator.CheckResult{Status: orchestrator.CheckUnavailable}
	}
	r, err := sandbox.CheckIO(ctx, extractPython(answer), c.Entry, c.Cases, sandbox.Limits{})
	if err != nil {
		slog.Info("prüffälle: sandbox lief nicht", "err", err)
		return &orchestrator.CheckResult{Status: orchestrator.CheckError}
	}
	out := &orchestrator.CheckResult{Status: orchestrator.CheckFailed, Cases: r.Cases, Correct: r.Correct, Limit: r.Limit}
	if r.Passed {
		out.Status = orchestrator.CheckPassed
	}
	return out
}

// recordChecks verbucht die Prüfungen eines Auftrags als objektive
// Rückmeldung: je geprüftem Ersteller-Schritt und für die Endantwort, wenn
// deren Schritt nicht schon geprüft wurde. Das wertet auch die Prüfer dieser Schritte (Treffer,
// Fehlalarm, übersehener Fehler).
func (n *Node) recordChecks(ans *orchestrator.Answer) {
	if n.Profile == nil || ans == nil {
		return
	}
	final := finalStep(ans.Steps)
	finalChecked := false
	for i, s := range ans.Steps {
		passed, ok := s.Check.Signal()
		if !ok {
			continue
		}
		finalChecked = finalChecked || i == final
		if err := n.Profile.Feedback(profile.Feedback{TaskID: ans.TaskID, Good: passed, Objective: true, Step: &i}); err != nil {
			slog.Info("prüffälle: nicht verbucht", "task", ans.TaskID, "schritt", i, "err", err)
		}
	}
	// Die Prüfung der Endantwort zählt für den Bandit, sofern der Schritt,
	// der sie geliefert hat (etwa die Synthese), nicht schon geprüft wurde
	// (spec/cooperation.md § 2.6).
	if passed, ok := ans.Check.Signal(); ok && !finalChecked {
		if err := n.Profile.Feedback(profile.Feedback{TaskID: ans.TaskID, Good: passed, Objective: true}); err != nil {
			slog.Info("prüffälle: nicht verbucht", "task", ans.TaskID, "err", err)
		}
	}
}
