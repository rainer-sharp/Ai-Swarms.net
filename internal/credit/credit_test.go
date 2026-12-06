// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package credit

import (
	"math"
	"testing"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/receipt"
)

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestUnits(t *testing.T) {
	r := receipt.Receipt{Status: protocol.StatusOK, PromptTokens: 4000, CompletionTokens: 1000}
	if u := Units(r); !near(u, 2) {
		t.Fatalf("einheiten %v, erwartet 2", u)
	}
	r.Status = protocol.StatusFailed
	if u := Units(r); u != 0 {
		t.Fatalf("fehlgeschlagen zählt %v", u)
	}
}

// TestAccounts: Stand = vom Peer erhalten − für ihn geleistet; die Grenze
// wächst mit dem, was der Peer geleistet hat; alte Arbeit verblasst;
// ausgenommene Peers sind nie über der Grenze.
func TestAccounts(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	p := Params{HalfLifeD: 90, NewcomerUnits: 20, Growth: 2, MaxUnits: 2000}
	rc := func(coord, prov string, completion int, age time.Duration) receipt.Receipt {
		return receipt.Receipt{Coordinator: coord, Provider: prov, Status: protocol.StatusOK, CompletionTokens: completion,
			FinishedAt: now.Add(-age)}
	}
	rs := []receipt.Receipt{
		rc("taker", "me", 30000, 0),               // ich leiste 30 Einheiten für taker
		rc("helper", "me", 5000, 0),               // 5 für helper
		rc("me", "helper", 10000, 0),              // helper leistet 10 für mich
		rc("me", "helper", 4000, 90*24*time.Hour), // vor einer Halbwertszeit: zählt 2
		rc("friend", "me", 50000, 0),              // vertraut, ausgenommen
		rc("me", "me", 9999, 0),                   // eigener Agent über das Netz
		rc("x", "y", 1000, 0),                     // fremde Quittung
	}
	got := map[string]Account{}
	for _, a := range Accounts(rs, "me", now, p, func(s string) bool { return s == "friend" }) {
		got[a.Peer] = a
	}
	if len(got) != 3 {
		t.Fatalf("konten %v", got)
	}
	tk := got["taker"]
	if !near(tk.Balance, -30) || !near(tk.Limit, 20) || !tk.OverLimit || tk.Exempt {
		t.Fatalf("taker %+v", tk)
	}
	h := got["helper"]
	if !near(h.Received, 12) || !near(h.Given, 5) || !near(h.Balance, 7) || !near(h.Limit, 44) || h.OverLimit || h.Receipts != 3 {
		t.Fatalf("helper %+v", h)
	}
	f := got["friend"]
	if !f.Exempt || f.OverLimit || !near(f.Balance, -50) {
		t.Fatalf("friend %+v", f)
	}
	// Grenze gedeckelt
	big := Accounts([]receipt.Receipt{rc("me", "giver", 2_000_000, 0)}, "me", now, p, nil)
	if !near(big[0].Limit, 2000) {
		t.Fatalf("grenze nicht gedeckelt: %+v", big[0])
	}
}
