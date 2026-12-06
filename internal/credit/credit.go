// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

// Package credit berechnet aus den signierten Quittungen ein Konto je Peer
// (spec/credit.md, Stufe 1: Konten und Anzeige). Es lehnt noch nichts ab;
// die Konten zeigen, wie die Kreditgrenzen im Betrieb aussähen.
package credit

import (
	"math"
	"sort"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/receipt"
)

// Params: Einstellungen aus credit.* (spec/credit.md § 3, § 4).
type Params struct {
	HalfLifeD     float64 // Halbwertszeit geleisteter Arbeit in Tagen; 0: kein Verblassen
	NewcomerUnits float64 // Kredit eines Peers, der noch nichts geleistet hat
	Growth        float64 // so viel mehr Kredit je Einheit, die der Peer geleistet hat
	MaxUnits      float64 // höchste Kreditgrenze
}

// Units: Arbeit einer Quittung (spec/credit.md § 2). Erzeugte Tokens zählen
// voll, gelesene ein Viertel, je 1000; fehlgeschlagene Arbeit zählt nicht.
func Units(r receipt.Receipt) float64 {
	if r.Status == protocol.StatusFailed {
		return 0
	}
	return (float64(r.CompletionTokens) + float64(r.PromptTokens)/4) / 1000
}

// fade: Wert einer Einheit nach ihrem Alter.
func fade(p Params, at, now time.Time) float64 {
	if p.HalfLifeD <= 0 || !at.Before(now) {
		return 1
	}
	return math.Exp2(-now.Sub(at).Hours() / 24 / p.HalfLifeD)
}

// Account: Konto eines Peers aus Sicht des eigenen Knotens.
type Account struct {
	Peer string `json:"peer"`
	// Network: Netz, in dem die eigene Identität dieses Konto führt.
	Network string `json:"network,omitempty"`
	// Given: Einheiten, die dieser Knoten für den Peer geleistet hat;
	// Received: Einheiten, die der Peer für diesen Knoten geleistet hat.
	// Beide verblasst.
	Given    float64 `json:"given"`
	Received float64 `json:"received"`
	// Balance: Stand des Peers bei mir, Received − Given; negativ heißt,
	// der Peer hat mehr bekommen als gegeben.
	Balance float64 `json:"balance"`
	// Limit: wie weit Balance unter null fallen dürfte (§ 4).
	Limit float64 `json:"limit"`
	// Exempt: eigener, vertrauter oder Peer eines privaten oder
	// Mitgliedsnetzes; ihm gegenüber gälte keine Grenze.
	Exempt bool `json:"exempt"`
	// OverLimit: Ab Stufe 2 bekäme der Peer keine Arbeit mehr (außer Unchoking).
	OverLimit bool `json:"over_limit"`
	Receipts  int  `json:"receipts"`
	// Last: Zeit der jüngsten Quittung.
	Last time.Time `json:"last"`
}

// Accounts: Konten aller Peers, mit denen self Quittungen hat. exempt sagt,
// ob ein Peer ausgenommen ist (nil: keiner).
func Accounts(rs []receipt.Receipt, self string, now time.Time, p Params, exempt func(peer string) bool) []Account {
	byPeer := map[string]*Account{}
	for _, r := range rs {
		var peer string
		switch self {
		case r.Provider:
			peer = r.Coordinator
		case r.Coordinator:
			peer = r.Provider
		default:
			continue
		}
		if peer == self {
			continue // eigene Agenten über das Netz zählen nicht
		}
		a := byPeer[peer]
		if a == nil {
			a = &Account{Peer: peer}
			byPeer[peer] = a
		}
		u := Units(r) * fade(p, r.FinishedAt, now)
		if self == r.Provider {
			a.Given += u
		} else {
			a.Received += u
		}
		a.Receipts++
		if r.FinishedAt.After(a.Last) {
			a.Last = r.FinishedAt
		}
	}
	out := make([]Account, 0, len(byPeer))
	for _, a := range byPeer {
		a.Balance = a.Received - a.Given
		a.Limit = min(p.MaxUnits, p.NewcomerUnits+p.Growth*a.Received)
		a.Exempt = exempt != nil && exempt(a.Peer)
		a.OverLimit = !a.Exempt && a.Balance <= -a.Limit
		out = append(out, *a)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Balance != out[j].Balance {
			return out[i].Balance < out[j].Balance
		}
		return out[i].Peer < out[j].Peer
	})
	return out
}
