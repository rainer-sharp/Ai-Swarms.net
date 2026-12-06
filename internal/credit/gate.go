// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package credit

import (
	"encoding/json"
	"math"
	"sync"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

// Gate: Zulassung fremder Teilaufträge nach Kredit (spec/credit.md § 4,
// § 5). Ausgenommene Peers prüft der Aufrufer vorher selbst.
//
// Peers, die für diesen Knoten noch nichts geleistet haben, und Peers
// jenseits ihrer Grenze teilen sich ein Zeitbudget: im Mittel höchstens
// Share der Slot-Zeit, zugleich höchstens Share der Slots (aufgerundet) und
// je Peer ein Teilauftrag (Unchoking). So bekommen alle
// Fremden zusammen einen festen Anteil, gleich wie viele Identitäten sie
// anlegen (Simulation: bench/report-credit-sim.md).
type Gate struct {
	L *Ledger
	// Share: Anteil der Slot-Zeit für Fremde und Peers jenseits ihrer
	// Grenze (credit.unchoke_share); 0: keiner.
	Share float64
	// Slots: fremde Slots des Knotens (resources.hardware.max_parallel_jobs).
	Slots int

	mu       sync.Mutex
	budget   float64 // angesparte Slot-Sekunden
	filled   time.Time
	unchoked map[string]bool
}

// budgetWindow: Das Budget spart höchstens so viel Zeit an, wie in diesem
// Zeitraum zufließt.
const budgetWindow = 10 * time.Minute

// Budget: angesparte Slot-Sekunden und Höchststand.
func (g *Gate) Budget() (budget, capacity float64) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.refillLocked()
	return g.budget, g.capLocked()
}

// concurrentLocked: höchstens so viele Teilaufträge laufen zugleich über
// das Budget, damit Fremde nicht alle Slots auf einmal belegen.
func (g *Gate) concurrentLocked() int {
	return max(1, int(math.Ceil(g.Share*float64(g.Slots))))
}

func (g *Gate) capLocked() float64 {
	return g.Share * float64(g.Slots) * budgetWindow.Seconds()
}

func (g *Gate) refillLocked() {
	now := g.L.now()
	if g.filled.IsZero() {
		g.budget, g.filled = g.capLocked(), now
		return
	}
	if d := now.Sub(g.filled); d > 0 {
		g.budget = min(g.capLocked(), g.budget+d.Seconds()*g.Share*float64(g.Slots))
		g.filled = now
	}
}

// Admit prüft einen Teilauftrag von peer an die eigene Identität self. Bei
// ok muss der Aufrufer release aufrufen, wenn der Teilauftrag endet;
// unchoked sagt, dass er über das Budget zugelassen wurde, dem release dann
// die Laufzeit abbucht.
func (g *Gate) Admit(self, peer string) (release func(), unchoked, ok bool) {
	if a := g.L.Account(self, peer); a.Received > 0 && !a.OverLimit {
		return func() {}, false, true
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.refillLocked()
	if g.unchoked == nil {
		g.unchoked = map[string]bool{}
	}
	if g.budget <= 0 || g.unchoked[peer] || len(g.unchoked) >= g.concurrentLocked() {
		return nil, false, false
	}
	g.unchoked[peer] = true
	start := g.L.now()
	var once sync.Once
	return func() {
		once.Do(func() {
			g.mu.Lock()
			defer g.mu.Unlock()
			delete(g.unchoked, peer)
			g.refillLocked()
			g.budget -= g.L.now().Sub(start).Seconds()
		})
	}, true, true
}

// promptSlack: Zuschlag auf die Bytes des Teilauftrags für Vorlagen und
// Steuerzeichen des Modells.
const promptSlack = 1024

// PlausibleUsage: die Tokens, die der Koordinator in die Quittung schreibt
// (spec/credit.md § 2). Erzeugte Tokens höchstens max_tokens des
// Teilauftrags (nicht bei Abschriften, die eine eigene Grenze haben),
// gelesene höchstens so viele wie Bytes im Teilauftrag plus Zuschlag. Beide
// Seiten rechnen es aus demselben Teilauftrag.
func PlausibleUsage(u protocol.Usage, p protocol.ProposePayload) protocol.Usage {
	if m := p.Limits.MaxTokens; m > 0 && p.Audio == nil && u.CompletionTokens > m {
		u.CompletionTokens = m
	}
	if b, err := json.Marshal(p); err == nil && u.PromptTokens > len(b)+promptSlack {
		u.PromptTokens = len(b) + promptSlack
	}
	return u
}
