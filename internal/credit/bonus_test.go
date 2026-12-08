// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package credit

import (
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/receipt"
)

const me, peer = "ich", "fremd"

func rcpt(sub string, at time.Time) receipt.Receipt {
	return receipt.Receipt{TaskID: "t", SubtaskID: sub, Coordinator: me, Provider: peer, Status: "ok", FinishedAt: at, CompletionTokens: 2000}
}

type bonusHub struct {
	l   *Ledger
	b   *Bonuses
	now time.Time
}

func newBonusHub(t *testing.T, dir string, now time.Time) *bonusHub {
	t.Helper()
	h := &bonusHub{now: now}
	h.l = NewLedger(Params{HalfLifeD: 90, NewcomerUnits: 20, Growth: 2, MaxUnits: 2000}, func() time.Time { return h.now })
	b, err := OpenBonuses(dir, h.l, func(c string) bool { return c == me })
	if err != nil {
		t.Fatal(err)
	}
	b.now = func() time.Time { return h.now }
	h.b = b
	return h
}

func (h *bonusHub) add(r receipt.Receipt) {
	h.l.Add(r)
	h.b.Receipt(r)
}

func (h *bonusHub) received() float64 { return h.l.Account(me, peer).Received }

func approx(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

// TestBonusFactors: Faktoren multiplizieren sich, bleiben zwischen × 0,5 und
// × 2, jeder Anlass zählt einmal (spec/credit.md § 6.1).
func TestBonusFactors(t *testing.T) {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	h := newBonusHub(t, t.TempDir(), now)
	h.add(rcpt("a", now))
	if !approx(h.received(), 2) {
		t.Fatalf("ohne bonus %v", h.received())
	}
	steps := []struct {
		kind BonusKind
		want float64 // Einheiten danach
	}{
		{BonusQuality, 3},  // × 1,5
		{BonusQuality, 3},  // doppelt: nichts
		{BonusVerifier, 4}, // × 2,25 → gedeckelt × 2
		{BonusRarity, 4},   // bleibt × 2
		{BonusFailed, 2},   // × 2 · 0,5 = × 1
	}
	for _, s := range steps {
		if err := h.b.Signal("a", s.kind); err != nil {
			t.Fatal(err)
		}
		if got := h.received(); !approx(got, s.want) {
			t.Fatalf("nach %s: %v, erwartet %v", s.kind, got, s.want)
		}
	}
	if acc := h.l.Account(me, peer); acc.Receipts != 1 {
		t.Fatalf("boni zählen als quittungen: %d", acc.Receipts)
	}
	if g := h.l.Account(peer, me).Given; !approx(g, 2) {
		t.Fatalf("beim anbieter gebucht: %v", g)
	}
	h.add(rcpt("b", now))
	_ = h.b.Signal("b", BonusFailed)
	_ = h.b.Signal("b", BonusFailed)
	if got := h.received(); !approx(got, 3) { // a: 2, b: 2 · 0,5
		t.Fatalf("abschlag: %v", got)
	}
	if err := h.b.Signal("b", "erfunden"); err == nil {
		t.Fatal("unbekannter anlass angenommen")
	}
}

// TestBonusBeforeReceipt: Ein Signal vor der Quittung wartet auf sie.
func TestBonusBeforeReceipt(t *testing.T) {
	now := time.Now()
	h := newBonusHub(t, "", now)
	_ = h.b.Signal("spät", BonusQuality)
	if h.received() != 0 {
		t.Fatal("ohne quittung gebucht")
	}
	h.add(rcpt("spät", now))
	if !approx(h.received(), 3) {
		t.Fatalf("nachgebucht: %v", h.received())
	}
}

// TestBonusFadesWithReceipt: Ein später Bonus wird zum Zeitpunkt der Quittung
// gebucht und verblasst wie sie (§ 6.1.3).
func TestBonusFadesWithReceipt(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	h := newBonusHub(t, "", start)
	h.add(rcpt("alt", start))
	h.now = start.AddDate(0, 0, 90) // eine Halbwertszeit später kommt das Signal
	_ = h.b.Signal("alt", BonusQuality)
	if got := h.received(); !approx(got, 1.5) { // (2 + 1) · ½
		t.Fatalf("verblasst: %v", got)
	}
}

// TestBonusJournal: Nach einem Neustart ergeben Journal und Quittungen
// dieselben Konten; fremde Aufträge und eigene Agenten bekommen nichts.
func TestBonusJournal(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	h := newBonusHub(t, dir, now)
	rs := []receipt.Receipt{rcpt("a", now), rcpt("b", now)}
	other := rcpt("x", now)
	other.Coordinator = "jemand"
	self := rcpt("s", now)
	self.Provider = me
	for _, r := range append(rs, other, self) {
		h.add(r)
	}
	_ = h.b.Signal("a", BonusQuality)
	_ = h.b.Signal("a", BonusVerifier)
	_ = h.b.Signal("b", BonusFailed)
	_ = h.b.Signal("x", BonusQuality)
	_ = h.b.Signal("s", BonusQuality)
	want := h.received()
	if !approx(want, 4+1) {
		t.Fatalf("vor neustart %v", want)
	}
	if st, err := os.Stat(filepath.Join(dir, BonusFile)); err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("journal: %v", err)
	}
	h2 := newBonusHub(t, dir, now)
	for _, r := range append(rs, other, self) {
		h2.add(r)
	}
	if got := h2.received(); !approx(got, want) {
		t.Fatalf("nach neustart %v, vorher %v", got, want)
	}
	if got := h2.l.Account("jemand", peer).Received; !approx(got, 2) {
		t.Fatalf("fremder auftrag mit bonus: %v", got)
	}
	if n := h2.b.Totals(); n[BonusQuality] != 1 || n[BonusVerifier] != 1 || n[BonusFailed] != 1 {
		t.Fatalf("zähler %v", n)
	}
}
