// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package orchestrator

// Code-Prüfung in Aufträgen (spec/cooperation.md § 2.5, Stufe 1): Eine
// Anfrage bringt Paare aus Eingabe und Ausgabe mit. Sie bleiben beim
// Koordinator; der Code jedes Ersteller-Schritts und der Endantwort wird in
// der Sandbox geprüft (Orchestrator.Check), das Ergebnis steht in
// steps[].check und check der Antwort.

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/sandbox"
)

// Grenzen der Prüffälle einer Anfrage.
const (
	MaxCheckCases = 100
	MaxCheckBytes = 256 << 10
)

// SkillCode: Fähigkeit eines Auftrags mit Prüffällen, wenn er keine nennt.
const SkillCode = "code.python"

// Checks: Prüffälle einer Anfrage (swarmainet.checks im Body).
type Checks struct {
	Entry string         `json:"entry"`
	Cases []sandbox.Case `json:"cases"`
}

var entryRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// Validate prüft Einstiegspunkt, Zahl, Größe und Form der Fälle.
func (c *Checks) Validate() error {
	if !entryRe.MatchString(c.Entry) {
		return fmt.Errorf("checks.entry %q ist kein python-bezeichner", c.Entry)
	}
	if len(c.Cases) == 0 || len(c.Cases) > MaxCheckCases {
		return fmt.Errorf("checks.cases: 1 bis %d fälle", MaxCheckCases)
	}
	for i, cs := range c.Cases {
		if err := cs.Validate(); err != nil {
			return fmt.Errorf("checks.cases[%d]: %w", i, err)
		}
	}
	if b, _ := json.Marshal(c); len(b) > MaxCheckBytes {
		return fmt.Errorf("checks größer als %d bytes", MaxCheckBytes)
	}
	return nil
}

// Ergebnis einer Prüfung.
const (
	CheckPassed      = "passed"
	CheckFailed      = "failed"
	CheckUnavailable = "unavailable" // keine Sandbox auf diesem Knoten
	CheckError       = "error"       // Prüfung lief nicht, z. B. Frist abgelaufen
)

// CheckResult: Urteil über einen Schritt oder die Endantwort.
type CheckResult struct {
	Status  string `json:"status"`
	Cases   int    `json:"cases,omitempty"`
	Correct int    `json:"correct,omitempty"`
	Limit   string `json:"limit,omitempty"`
}

// Signal: bestanden oder nicht; ok=false, wenn die Prüfung nicht lief.
func (c *CheckResult) Signal() (passed, ok bool) {
	if c == nil {
		return false, false
	}
	switch c.Status {
	case CheckPassed:
		return true, true
	case CheckFailed:
		return false, true
	}
	return false, false
}

// checkStep: Ersteller-Schritte werden geprüft, außer im Muster decompose
// (dort lösen Teilaufgaben nur Teile, geprüft wird nur die Endantwort).
func (r *run) checkStep(role protocol.Role) bool {
	return r.req.Checks != nil && r.req.Pattern != PatternDecompose &&
		(role == protocol.RoleSpecialist || role == protocol.RoleSynthesizer)
}

func (r *run) runCheck(ctx context.Context, answer string) *CheckResult {
	if r.o.Check == nil {
		return &CheckResult{Status: CheckUnavailable}
	}
	return r.o.Check(ctx, answer, r.req.Checks)
}

// checkAnswer prüft die Endantwort und vermerkt ein Scheitern als
// Einschränkung, mit Hinweis, wenn ein Entwurf bestanden hatte.
func (r *run) checkAnswer(ctx context.Context) {
	if r.req.Checks == nil {
		return
	}
	c := r.runCheck(ctx, r.ans.Content)
	r.ans.Check = c
	switch c.Status {
	case CheckUnavailable:
		r.limit("prüffälle nicht ausgeführt: keine sandbox auf diesem knoten")
	case CheckError:
		r.limit("prüffälle nicht ausgeführt: prüfung lief nicht")
	case CheckFailed:
		msg := fmt.Sprintf("antwort besteht %d von %d prüffällen", c.Correct, c.Cases)
		if i := slices.IndexFunc(r.ans.Steps, func(s Step) bool { p, ok := s.Check.Signal(); return ok && p }); i >= 0 {
			msg = fmt.Sprintf("%s; ein entwurf bestand alle (schritt %d)", msg, i)
		}
		r.limit(msg)
	}
}
