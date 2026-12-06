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

// TestLedger: Laufend verbuchte Quittungen verblassen mit der Zeit; ein Peer
// ohne Quittungen hat nur den Neulingskredit; Quittungen aus der Zukunft
// zählen wie jetzt.
func TestLedger(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	clock := now
	l := NewLedger(Params{HalfLifeD: 90, NewcomerUnits: 20, Growth: 2, MaxUnits: 2000}, func() time.Time { return clock })
	if a := l.Account("me", "new"); a.Balance != 0 || a.Limit != 20 || a.OverLimit {
		t.Fatalf("neuer peer %+v", a)
	}
	l.Add(receipt.Receipt{Coordinator: "taker", Provider: "me", Status: protocol.StatusOK, CompletionTokens: 16000, FinishedAt: now})
	l.Add(receipt.Receipt{Coordinator: "me", Provider: "taker", Status: protocol.StatusOK, CompletionTokens: 2000, FinishedAt: now.Add(time.Hour)})
	if a := l.Account("me", "taker"); !near(a.Balance, -14) || !near(a.Limit, 24) || a.OverLimit {
		t.Fatalf("taker %+v", a)
	}
	if a := l.Account("taker", "me"); !near(a.Balance, 14) {
		t.Fatalf("gegenkonto %+v", a)
	}
	clock = now.Add(90 * 24 * time.Hour)
	if a := l.Account("me", "taker"); !near(a.Given, 8) || !near(a.Received, 1) {
		t.Fatalf("nach einer halbwertszeit %+v", a)
	}
}

// TestGate: innerhalb der Grenze zugelassen; jenseits nur über Unchoking, je
// Peer einer zugleich und höchstens UnchokeSlots insgesamt.
func TestGate(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	l := NewLedger(Params{NewcomerUnits: 1, Growth: 2, MaxUnits: 2000}, func() time.Time { return now })
	for _, p := range []string{"a", "b"} {
		l.Add(receipt.Receipt{Coordinator: p, Provider: "me", Status: protocol.StatusOK, CompletionTokens: 5000, FinishedAt: now})
	}
	g := &Gate{L: l, UnchokeSlots: 1}
	if _, unchoked, ok := g.Admit("me", "fresh"); !ok || unchoked {
		t.Fatal("neuer peer abgelehnt")
	}
	release, unchoked, ok := g.Admit("me", "a")
	if !ok || !unchoked {
		t.Fatal("unchoking für a erwartet")
	}
	if _, _, ok := g.Admit("me", "a"); ok {
		t.Fatal("zweiter teilauftrag von a zugleich zugelassen")
	}
	if _, _, ok := g.Admit("me", "b"); ok {
		t.Fatal("b über die unchoking-slots hinaus zugelassen")
	}
	release()
	release() // zweimal schadet nicht
	if _, unchoked, ok := g.Admit("me", "b"); !ok || !unchoked {
		t.Fatal("b nach freigabe nicht zugelassen")
	}
	if _, _, ok := (&Gate{L: l}).Admit("me", "a"); ok {
		t.Fatal("ohne unchoking-slots zugelassen")
	}
}

func TestUnchokeSlots(t *testing.T) {
	for _, c := range []struct {
		share float64
		slots int
		want  int
	}{{0.1, 2, 1}, {0.1, 20, 2}, {0.1, 21, 3}, {0, 4, 0}, {0.5, 0, 0}, {1, 3, 3}} {
		if got := UnchokeSlots(c.share, c.slots); got != c.want {
			t.Errorf("UnchokeSlots(%v, %d) = %d, erwartet %d", c.share, c.slots, got, c.want)
		}
	}
}

// TestPlausibleUsage: erzeugte Tokens höchstens max_tokens (außer bei
// Abschriften), gelesene höchstens Bytes des Teilauftrags plus Zuschlag.
func TestPlausibleUsage(t *testing.T) {
	p := protocol.ProposePayload{Messages: []protocol.ChatMessage{{Role: "user", Content: "hallo"}},
		Limits: protocol.Limits{MaxTokens: 100}}
	ok := protocol.Usage{PromptTokens: 10, CompletionTokens: 90, DurationMs: 5}
	if got := PlausibleUsage(ok, p); got != ok {
		t.Fatalf("plausibel verändert: %+v", got)
	}
	got := PlausibleUsage(protocol.Usage{PromptTokens: 1_000_000, CompletionTokens: 5000, DurationMs: 5}, p)
	if got.CompletionTokens != 100 || got.PromptTokens <= 0 || got.PromptTokens > 1500 || got.DurationMs != 5 {
		t.Fatalf("nicht gekappt: %+v", got)
	}
	p.Limits.MaxTokens = 0
	if got := PlausibleUsage(protocol.Usage{CompletionTokens: 5000}, p); got.CompletionTokens != 5000 {
		t.Fatalf("ohne max_tokens gekappt: %+v", got)
	}
}
