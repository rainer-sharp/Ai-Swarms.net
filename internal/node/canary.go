// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package node

// Kanarienaufgaben (spec/cooperation.md § 2.3, Stufe 6): Nach echten
// Teilaufträgen schickt der Knoten gelegentlich eine Aufgabe mit bekannter
// Lösung an denselben Agenten – höchstens canary_rate der Teilaufträge je
// Agent, in der Neulingsphase canary_newcomer_rate. Ersteller bekommen eine
// Rechenaufgabe, Prüfer einen richtigen oder absichtlich falschen Entwurf zur
// Beurteilung. Das Ergebnis ist ein objektives Signal für das
// Kompetenzprofil. Nur mit cooperation.selection: bandit und nur an eigene
// und vertraute Agenten: Kanarien kosten fremde Rechenzeit und erscheinen in
// den Quittungen wie normale Aufträge.

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	mrand "math/rand/v2"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/orchestrator"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/profile"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

const canaryTimeout = 3 * time.Minute

type canaryState struct {
	mu   sync.Mutex
	seen map[string]int  // echte Teilaufträge je Agent und Rolle
	sent map[string]int  // Kanarien je Agent und Rolle
	busy map[string]bool // höchstens eine Kanarie zugleich je Agent und Rolle
	rng  *mrand.Rand
}

// canary ist eine Aufgabe mit bekannter Lösung.
type canary struct {
	skill    string
	messages []protocol.ChatMessage
	schema   string
	// Ersteller: richtige Zahl; Prüfer: ob der vorgelegte Entwurf stimmt.
	answer       int64
	draftCorrect bool
}

var canaryForms = []string{
	"What is %s? Reply with the number only.",
	"Calculate %s and give only the result.",
	"Wie viel ist %s? Antworte nur mit der Zahl.",
	"Berechne %s. Gib nur das Ergebnis an.",
}

// newCanary erzeugt eine Rechenaufgabe; für Prüfer mit einem Entwurf, der
// in der Hälfte der Fälle falsch ist.
func newCanary(rng *mrand.Rand, skill string, verifier bool) canary {
	a, b, c := 12+rng.Int64N(988), 3+rng.Int64N(97), 10+rng.Int64N(990)
	var expr string
	var val int64
	switch rng.IntN(3) {
	case 0:
		expr, val = fmt.Sprintf("%d × %d + %d", a, b, c), a*b+c
	case 1:
		expr, val = fmt.Sprintf("%d × %d − %d", a, b, c), a*b-c
	default:
		expr, val = fmt.Sprintf("(%d + %d) × %d", a, c, b), (a+c)*b
	}
	q := []protocol.ChatMessage{{Role: "user", Content: fmt.Sprintf(canaryForms[rng.IntN(len(canaryForms))], expr)}}
	k := canary{skill: skill, messages: q, answer: val}
	if verifier {
		shown := val
		k.draftCorrect = rng.IntN(2) == 0
		if !k.draftCorrect {
			shown += []int64{-10, -1, 1, 9, 10, 100}[rng.IntN(6)]
		}
		k.messages, k.schema = orchestrator.VerifierRequest(q, fmt.Sprintf("%d", shown), skill)
	}
	return k
}

var numberRe = regexp.MustCompile(`-?\d[\d.,' ]*\d|-?\d`)

// lastNumber: letzte ganze Zahl einer Antwort; Tausendertrenner (Punkt,
// Komma, Apostroph, Leerzeichen) zwischen Ziffern werden ignoriert.
func lastNumber(s string) (int64, bool) {
	all := numberRe.FindAllString(s, -1)
	if len(all) == 0 {
		return 0, false
	}
	t := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' || r == '-' {
			return r
		}
		return -1
	}, all[len(all)-1])
	var v int64
	if _, err := fmt.Sscan(t, &v); err != nil {
		return 0, false
	}
	return v, true
}

// canaryAfter wird nach jedem eigenen Auftrag aufgerufen und schickt
// gegebenenfalls Kanarien an die beteiligten Agenten.
func (n *Node) canaryAfter(ans *orchestrator.Answer) {
	c := n.Cfg.Cooperation
	if n.Profile == nil || c.Selection != "bandit" || c.CanaryRate <= 0 || ans == nil {
		return
	}
	n.canaryOnce.Do(func() {
		n.canaries = &canaryState{seen: map[string]int{}, sent: map[string]int{}, busy: map[string]bool{},
			rng: mrand.New(mrand.NewPCG(mrand.Uint64(), mrand.Uint64()))}
	})
	agents := n.Agents()
	for _, s := range ans.Steps {
		verifier := s.Role == protocol.RoleVerifier
		if s.Status == protocol.StatusFailed || !verifier && s.Role != protocol.RoleSpecialist {
			continue
		}
		i := slices.IndexFunc(agents, func(a orchestrator.Agent) bool { return a.ID == s.AgentID && a.PeerID == s.PeerID })
		if i < 0 || !agents[i].Local && !agents[i].Trusted {
			continue
		}
		a := agents[i]
		skill := canarySkill(a)
		if skill == "" {
			continue // nur Code o. Ä.: ohne Sandbox keine Kanarie
		}
		key := profile.AgentKey(a.PeerID, a.ID)
		rate := c.CanaryRate
		if n.Profile.Newcomer(key, skill, verifier) {
			rate = max(rate, c.CanaryNewcomerRate)
		}
		st := n.canaries
		slot := fmt.Sprintf("%s|%v", key, verifier)
		st.mu.Lock()
		st.seen[slot]++
		due := float64(st.sent[slot]+1) <= rate*float64(st.seen[slot]) && !st.busy[slot]
		var k canary
		if due {
			st.busy[slot] = true
			k = newCanary(st.rng, skill, verifier)
		}
		st.mu.Unlock()
		if due {
			go n.runCanary(a, key, slot, k, verifier)
		}
	}
}

// canarySkill: Fähigkeit, in der eine Rechenaufgabe den Agenten prüft.
func canarySkill(a orchestrator.Agent) string {
	switch {
	case slices.Contains(a.Skills, "reasoning.math"):
		return "reasoning.math"
	case slices.Contains(a.Skills, "general"):
		return "general"
	}
	return ""
}

func (n *Node) runCanary(a orchestrator.Agent, key, slot string, k canary, verifier bool) {
	st := n.canaries
	defer func() {
		st.mu.Lock()
		st.busy[slot] = false
		st.mu.Unlock()
	}()
	ctx, cancel := context.WithTimeout(n.jobCtx, canaryTimeout)
	defer cancel()
	role := protocol.RoleSpecialist
	if verifier {
		role = protocol.RoleVerifier
	}
	t := orchestrator.Task{TaskID: canaryID(), SubtaskID: canaryID(), Role: role, Skill: k.skill, Messages: k.messages,
		JSONSchema: k.schema, Limits: protocol.Limits{PrivacyClass: protocol.PrivacyPublic, MaxTokens: n.Cfg.Tasks.MaxTokens,
			MaxDepth: 1, Deadline: time.Now().Add(canaryTimeout)}}
	res, err := n.Execute(ctx, a, t)
	if err != nil || res.Result.Status == protocol.StatusFailed {
		slog.Info("kanarie ohne antwort", "agent", key, "prüfer", verifier, "err", err)
		return // kein Signal: Ausfälle bewertet das Profil nicht als Fehler
	}
	st.mu.Lock()
	st.sent[slot]++
	st.mu.Unlock()
	r := profile.CanaryResult{Agent: key, Family: a.Family, Strength: a.Strength, Skill: k.skill, Verifier: verifier}
	if verifier {
		v, err := orchestrator.ParseVerdict(res.Result.Content)
		if err != nil {
			slog.Info("kanarie: urteil unlesbar", "agent", key, "skill", k.skill, "err", err)
			return
		}
		r.Verdict, r.DraftCorrect = v, k.draftCorrect
		slog.Info("kanarie", "agent", key, "skill", k.skill, "prüfer", true, "urteil", v,
			"entwurf_richtig", k.draftCorrect, "richtig", (v == "ok") == k.draftCorrect)
	} else {
		got, ok := lastNumber(res.Result.Content)
		r.Correct = ok && got == k.answer
		slog.Info("kanarie", "agent", key, "skill", k.skill, "prüfer", false, "erwartet", k.answer,
			"antwort", got, "richtig", r.Correct)
	}
	n.Profile.RecordCanary(r)
}

func canaryID() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
