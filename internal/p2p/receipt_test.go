// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package p2p

import (
	"testing"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/receipt"
)

// Der Anbieter zeichnet nur gegen, wenn finished_at zwischen Annahme und
// jetzt liegt, mit Spielraum für abweichende Uhren.
func TestPlausibleFinish(t *testing.T) {
	accepted := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	now := accepted.Add(2 * time.Minute)
	for _, c := range []struct {
		name string
		at   time.Time
		want bool
	}{
		{"während der arbeit", accepted.Add(time.Minute), true},
		{"jetzt", now, true},
		{"uhr des koordinators vor", now.Add(receiptClockSkew), true},
		{"uhr des koordinators nach", accepted.Add(-receiptClockSkew), true},
		{"zu weit in der zukunft", now.Add(receiptClockSkew + time.Second), false},
		{"vor der annahme", accepted.Add(-receiptClockSkew - time.Second), false},
		{"jahre in der zukunft", now.AddDate(10, 0, 0), false},
		{"jahre zurück", accepted.AddDate(-3, 0, 0), false},
		{"ohne zeitpunkt", time.Time{}, false},
	} {
		if got := plausibleFinish(c.at, accepted, now); got != c.want {
			t.Errorf("%s: %v, erwartet %v", c.name, got, c.want)
		}
	}
}

// receiptMatches: Der Anbieter zeichnet nur gegen, was zu seiner eigenen
// Aufzeichnung passt; sonst bucht er diese (spec/credit.md § 8).
func TestReceiptMatches(t *testing.T) {
	accepted := time.Now().Add(-time.Minute)
	own := receipt.Receipt{TaskID: "t", SubtaskID: "s", Coordinator: "C", Provider: "P", ResultDigest: "d",
		PromptTokens: 100, CompletionTokens: 200} // auf Obergrenzen gekappt
	reported := protocol.Usage{PromptTokens: 150, CompletionTokens: 300}
	good := own
	good.FinishedAt = time.Now()
	if err := receiptMatches(good, own, reported, accepted, time.Now()); err != nil {
		t.Fatalf("gekappte tokens: %v", err)
	}
	asReported := good
	asReported.PromptTokens, asReported.CompletionTokens = 150, 300
	if err := receiptMatches(asReported, own, reported, accepted, time.Now()); err != nil {
		t.Fatalf("gemeldete tokens: %v", err)
	}
	for name, change := range map[string]func(*receipt.Receipt){
		"anderer anbieter":        func(r *receipt.Receipt) { r.Provider = "X" },
		"anderer koordinator":     func(r *receipt.Receipt) { r.Coordinator = "X" },
		"anderer teilauftrag":     func(r *receipt.Receipt) { r.SubtaskID = "x" },
		"anderer auftrag":         func(r *receipt.Receipt) { r.TaskID = "x" },
		"anderes ergebnis":        func(r *receipt.Receipt) { r.ResultDigest = "x" },
		"zu wenig tokens":         func(r *receipt.Receipt) { r.CompletionTokens = 10 },
		"zu wenig gelesen":        func(r *receipt.Receipt) { r.PromptTokens = 10 },
		"kind relay gesetzt":      func(r *receipt.Receipt) { r.Kind = receipt.KindRelay },
		"relay_seconds gesetzt":   func(r *receipt.Receipt) { r.RelaySeconds = 1 },
		"circuits gesetzt":        func(r *receipt.Receipt) { r.Circuits = 1 },
		"aus der zukunft":         func(r *receipt.Receipt) { r.FinishedAt = time.Now().AddDate(5, 0, 0) },
		"ohne abschlusszeitpunkt": func(r *receipt.Receipt) { r.FinishedAt = time.Time{} },
	} {
		r := good
		change(&r)
		if receiptMatches(r, own, reported, accepted, time.Now()) == nil {
			t.Errorf("%s: angenommen", name)
		}
	}
}

// maxDepth: 0 zählt wie 1, nicht als unbegrenzt (spec/protocol-v0.1.md § 4.2).
func TestMaxDepth(t *testing.T) {
	for _, c := range []struct{ max, want int }{{0, 1}, {-3, 1}, {1, 1}, {4, 4}} {
		if got := maxDepth(protocol.Limits{MaxDepth: c.max}); got != c.want {
			t.Errorf("max_depth %d: %d, erwartet %d", c.max, got, c.want)
		}
	}
}
