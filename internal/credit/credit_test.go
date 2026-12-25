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

// TestGate: Peers, die geleistet haben und innerhalb der Grenze sind, kommen
// immer durch; Fremde und Peers jenseits der Grenze nur über das Zeitbudget,
// je Peer einer zugleich, zugleich höchstens Share der Slots, und nur solange
// Budget da ist.
func TestGate(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	clock := now
	l := NewLedger(Params{NewcomerUnits: 1, Growth: 2, MaxUnits: 2000}, func() time.Time { return clock })
	ok := func(coord, prov string, completion int) {
		l.Add(receipt.Receipt{Coordinator: coord, Provider: prov, Status: protocol.StatusOK, CompletionTokens: completion, FinishedAt: clock})
	}
	ok("me", "friend", 1000)                // friend hat für mich geleistet
	ok("taker", "me", 5000)                 // taker hat nur genommen
	ok("me", "taker", 1000)                 // ... und wenig gegeben: jenseits der Grenze
	g := &Gate{L: l, Share: 0.1, Slots: 10} // 1 Teilauftrag zugleich, 600 Slot-Sekunden Budget
	if _, unchoked, ok := g.Admit("me", "friend"); !ok || unchoked {
		t.Fatal("peer mit leistung abgelehnt")
	}
	release, unchoked, ok2 := g.Admit("me", "taker")
	if !ok2 || !unchoked {
		t.Fatal("taker nicht über das budget zugelassen")
	}
	if _, _, ok := g.Admit("me", "stranger"); ok {
		t.Fatal("zweiter budget-teilauftrag zugleich zugelassen")
	}
	clock = clock.Add(20 * time.Minute) // läuft lange: bucht 1200 s ab, Budget im Minus
	release()
	release() // zweimal schadet nicht
	if b, c := g.Budget(); c != 600 || b > -500 {
		t.Fatalf("budget %v von %v", b, c)
	}
	if _, _, ok := g.Admit("me", "stranger"); ok {
		t.Fatal("fremder trotz leerem budget zugelassen")
	}
	clock = clock.Add(2 * time.Hour) // Budget füllt sich wieder, höchstens bis zum Höchststand
	if b, _ := g.Budget(); b != 600 {
		t.Fatalf("budget nach pause %v", b)
	}
	if _, unchoked, ok := g.Admit("me", "stranger"); !ok || !unchoked {
		t.Fatal("fremder nach pause nicht zugelassen")
	}
	if _, _, ok := (&Gate{L: l, Slots: 4}).Admit("me", "stranger"); ok {
		t.Fatal("ohne unchoke_share zugelassen")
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

// Eigene Aufzeichnungen (receipt.Receipt.Own) zählen wie Quittungen und
// werden im Konto getrennt ausgewiesen (spec/credit.md § 8).
func TestLedgerOwnRecords(t *testing.T) {
	now := time.Now()
	l := NewLedger(Params{HalfLifeD: 90, NewcomerUnits: 20, Growth: 2, MaxUnits: 2000}, func() time.Time { return now })
	signed := receipt.Receipt{Coordinator: "A", Provider: "B", Status: protocol.StatusOK, CompletionTokens: 1000, FinishedAt: now,
		CoordinatorSig: []byte{1}, ProviderSig: []byte{2}}
	own := signed
	own.CoordinatorSig = nil
	l.Add(signed)
	l.Add(own)
	l.AddDelta("A", "B", 1, now) // Bonus: keine Quittung
	a := l.Account("B", "A")
	if a.Receipts != 2 || a.OwnRecords != 1 || !near(a.Given, 3) {
		t.Fatalf("konto bei b: %+v", a)
	}
}

// TestRelayUnits: Relay-Quittungen zählen Zeit und Verbindungen; maßgeblich
// ist kind, nicht die frei gewählte task_id (spec/credit.md § 6.2).
func TestRelayUnits(t *testing.T) {
	for _, c := range []struct {
		r    receipt.Receipt
		want float64
	}{
		{receipt.Receipt{Kind: receipt.KindRelay, RelaySeconds: 86400}, 1},
		{receipt.Receipt{Kind: receipt.KindRelay, RelaySeconds: 43200, Circuits: 5}, 0.55},
		{receipt.Receipt{TaskID: "relay", CompletionTokens: 1000, DurationMs: 86400_000}, 1},
		{receipt.Receipt{TaskID: "relay", DurationMs: 86400_000}, 0},
	} {
		if got := Units(c.r); math.Abs(got-c.want) > 1e-9 {
			t.Errorf("%+v: %v einheiten, erwartet %v", c.r, got, c.want)
		}
	}
}
