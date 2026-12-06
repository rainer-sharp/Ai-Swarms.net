// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package credit

import (
	"encoding/json"
	"math"
	"sync"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

// Gate: Zulassung fremder Teilaufträge nach Kredit (spec/credit.md § 4,
// § 5). Ausgenommene Peers prüft der Aufrufer vorher selbst.
type Gate struct {
	L *Ledger
	// UnchokeSlots: so viele Teilaufträge von Peers jenseits ihrer Grenze
	// dürfen zugleich laufen, je Peer höchstens einer.
	UnchokeSlots int

	mu       sync.Mutex
	unchoked map[string]bool
}

// UnchokeSlots: Anteil share an slots fremden Slots, aufgerundet, damit auch
// ein Knoten mit wenigen Slots Neulinge zeigen lässt, was sie können; 0
// schaltet Unchoking ab.
func UnchokeSlots(share float64, slots int) int {
	if share <= 0 || slots <= 0 {
		return 0
	}
	return int(math.Ceil(share * float64(slots)))
}

// Admit prüft einen Teilauftrag von peer an die eigene Identität self. Bei
// ok muss der Aufrufer release aufrufen, wenn der Teilauftrag endet;
// unchoked sagt, dass er nur über Unchoking zugelassen wurde.
func (g *Gate) Admit(self, peer string) (release func(), unchoked, ok bool) {
	if !g.L.Account(self, peer).OverLimit {
		return func() {}, false, true
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.unchoked == nil {
		g.unchoked = map[string]bool{}
	}
	if g.unchoked[peer] || len(g.unchoked) >= g.UnchokeSlots {
		return nil, false, false
	}
	g.unchoked[peer] = true
	var once sync.Once
	return func() {
		once.Do(func() {
			g.mu.Lock()
			delete(g.unchoked, peer)
			g.mu.Unlock()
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
