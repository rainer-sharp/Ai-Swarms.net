// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package node

import (
	"context"
	"testing"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/config"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/credit"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/identity"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/orchestrator"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

// TestCreditAccounts: Nach einem öffentlichen Auftrag zeigt der Anbieter ein
// Konto für den fremden Auftraggeber (im Minus, nicht ausgenommen), der
// Auftraggeber eins für den Anbieter, dem er vertraut (ausgenommen).
func TestCreditAccounts(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	idA, _ := identity.New()
	idB, _ := identity.New()
	a := newTestNode(t, ctx, idA, "mistral-small", "mistral", []string{"general"}, 32000, false, idB)
	b := newTestNodeWith(t, ctx, idB, "qwen2.5-coder:7b", "qwen", []string{"general"}, 32000, true, func(c *config.Config) {
		c.Resources.AcceptPublicTasks = true
	}) // b vertraut a nicht
	if err := a.P2P.Connect(ctx, b.P2P.Addrs()[0]); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return len(a.Agents()) == 2 })
	if _, err := a.Ask(ctx, orchestrator.Request{Messages: []protocol.ChatMessage{{Role: "user", Content: "hallo"}},
		Pattern: orchestrator.PatternSingle, Agents: []string{"fake/qwen2.5-coder:7b"}, Privacy: protocol.PrivacyPublic}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return a.Receipts.Count() == 1 && b.Receipts.Count() == 1 })
	accounts := func(n testNode) []credit.Account {
		return n.CreditJSON().(map[string]any)["accounts"].([]credit.Account)
	}
	ab, ba := accounts(a), accounts(b)
	if len(ab) != 1 || ab[0].Peer != idB.ID.String() || !ab[0].Exempt || ab[0].Received <= 0 || ab[0].Given != 0 {
		t.Fatalf("konto bei a: %+v", ab)
	}
	if len(ba) != 1 || ba[0].Peer != idA.ID.String() || ba[0].Exempt || ba[0].Given <= 0 || ba[0].Balance >= 0 ||
		ba[0].Limit != 20 || ba[0].OverLimit {
		t.Fatalf("konto bei b: %+v", ba)
	}
}
