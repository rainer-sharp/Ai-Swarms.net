// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

// Package credit berechnet aus den signierten Quittungen ein Konto je Peer
// (spec/credit.md, Stufe 1: Konten und Anzeige).
// Stufe 2 (Zulassung): Gate lehnt fremde Teilaufträge jenseits der
// Kreditgrenze ab, bis auf einen kleinen Anteil (Unchoking).
package credit

import (
	"math"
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
// Relay-Quittungen (spec/credit.md § 6.2) zählen die Reservierungszeit:
// eine Einheit pro Tag, zuzüglich je hundertstel Einheit je vermittelter
// Verbindung. Maßgeblich ist das Feld kind, nicht die task_id: Die task_id
// wählt der Auftraggeber selbst.
func Units(r receipt.Receipt) float64 {
	if r.Status == protocol.StatusFailed {
		return 0
	}
	if r.Relay() {
		if r.RelaySeconds > 0 {
			return float64(r.RelaySeconds)/86400 + 0.01*float64(r.Circuits)
		}
		return float64(r.DurationMs) / 86400000.0 // ms pro Tag
	}
	return (float64(r.CompletionTokens) + float64(r.PromptTokens)/4) / 1000
}

// fade: Wert einer Einheit, die zur Zeit at geleistet wurde, zur Zeit now
// (später als at: kleiner als 1; früher: größer).
func fade(p Params, at, now time.Time) float64 {
	if p.HalfLifeD <= 0 {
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
	// OverLimit: Der Peer bekommt keine Arbeit mehr außer über Unchoking.
	OverLimit bool `json:"over_limit"`
	Receipts  int  `json:"receipts"`
	// OwnRecords: davon eigene Aufzeichnungen, für die der Peer keine
	// passende Quittung geschickt hat (spec/credit.md § 8).
	OwnRecords int `json:"own_records"`
	// Last: Zeit der jüngsten Quittung.
	Last time.Time `json:"last"`
}

// Accounts: Konten aller Peers, mit denen self Quittungen hat, zum
// Zeitpunkt now. exempt sagt, ob ein Peer ausgenommen ist (nil: keiner).
func Accounts(rs []receipt.Receipt, self string, now time.Time, p Params, exempt func(peer string) bool) []Account {
	l := NewLedger(p, func() time.Time { return now })
	for _, r := range rs {
		l.Add(r)
	}
	return l.Accounts(self, now, exempt)
}
