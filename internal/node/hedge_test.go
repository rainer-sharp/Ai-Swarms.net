// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package node

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/config"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/identity"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/orchestrator"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/profile"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

// TestHedgeOverNetwork: Ein Anbieter nimmt an, bleibt aber stumm (Modell
// wird geladen). Nach dem Zeitlimit geht eine Kopie an den zweiten; dessen
// Antwort gilt, der stumme wird abgebrochen und bekommt keine Quittung.
func TestHedgeOverNetwork(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	idA, _ := identity.New()
	idB, _ := identity.New()
	idC, _ := identity.New()
	a := newTestNodeWith(t, ctx, idA, "mistral-small", "mistral", []string{"general"}, 32000, false,
		func(c *config.Config) {
			c.Tasks.FirstTokenTimeoutS = 1
			c.Cooperation.Selection = "rules" // Reihenfolge nach strength, nicht nach Kompetenzprofil
		}, idB, idC)
	b := newTestNodeWith(t, ctx, idB, "cold-qwen", "qwen", []string{"general"}, 32000, true,
		func(c *config.Config) { c.Backends[0].Models[0].Strength = 9 }, idA)
	c := newTestNodeWith(t, ctx, idC, "warm-llama", "llama", []string{"general"}, 32000, true,
		func(c *config.Config) { c.Backends[0].Models[0].Strength = 3 }, idA)
	for _, p := range []testNode{b, c} {
		if err := a.P2P.Connect(ctx, p.P2P.Addrs()[0]); err != nil {
			t.Fatal(err)
		}
	}
	waitFor(t, func() bool { return len(a.Agents()) == 3 })
	start := time.Now()
	ans, err := a.Ask(ctx, orchestrator.Request{
		Messages: []protocol.ChatMessage{{Role: "user", Content: "hallo"}},
		Pattern:  orchestrator.PatternSingle, Agents: []string{"fake/cold-qwen", "fake/warm-llama"}, Privacy: protocol.PrivacyTrusted,
	})
	if err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took > 3500*time.Millisecond {
		t.Fatalf("dauerte %v", took)
	}
	if ans.Content != "ENTWURF von warm-llama" {
		t.Fatalf("antwort %q", ans.Content)
	}
	if len(ans.Steps) != 2 || ans.Steps[0].AgentID != "fake/cold-qwen" || ans.Steps[0].Status != orchestrator.StepCancelled ||
		ans.Steps[1].AgentID != "fake/warm-llama" {
		t.Fatalf("schritte %+v", ans.Steps)
	}
	// Die Messung des Gewinners steht im gespeicherten Kompetenzprofil.
	key := profile.AgentKey(c.P2P.ID().String(), "fake/warm-llama")
	stored := profile.Open(filepath.Join(a.Cfg.Node.DataDir, "profile.json"))
	if v := stored.FirstTokens.View(); len(v) != 1 || v[key].Samples != 1 {
		t.Fatalf("gespeicherte messwerte %+v", v)
	}
	// Quittung nur für den fertigen Teilauftrag
	waitFor(t, func() bool { return a.Receipts.Count() == 1 && c.Receipts.Count() == 1 })
	time.Sleep(200 * time.Millisecond)
	if b.Receipts.Count() != 0 || a.Receipts.Count() != 1 {
		t.Fatalf("quittungen: a %d, b %d", a.Receipts.Count(), b.Receipts.Count())
	}
}
