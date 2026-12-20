// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package node

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/config"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/credit"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/identity"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/orchestrator"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/p2p"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/profile"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/receipt"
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
		ba[0].Limit != 20 || ba[0].OverLimit || ba[0].OwnRecords != 0 {
		t.Fatalf("konto bei b: %+v", ba)
	}
	if st := b.Status(); st.Receipts != 1 || st.ReceiptsOwn != 0 {
		t.Fatalf("status bei b: %d quittungen, %d eigene", st.Receipts, st.ReceiptsOwn)
	}
}

// TestCreditAdmission: Ein Anbieter ohne Budget für Fremde lehnt einen
// fremden Auftraggeber ab, und der sieht das als ausgelastet; mit Budget
// oder wenn er ihm vertraut, nimmt er an.
func TestCreditAdmission(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	idA, _ := identity.New()
	a := newTestNode(t, ctx, idA, "mistral-small", "mistral", []string{"general"}, 32000, false)
	provider := func(unchoke float64, trusted ...*identity.Identity) (testNode, *identity.Identity) {
		id, _ := identity.New()
		n := newTestNodeWith(t, ctx, id, "qwen2.5-coder:7b", "qwen", []string{"general"}, 32000, true, func(c *config.Config) {
			c.Resources.AcceptPublicTasks = true
			c.Credit.UnchokeShare = unchoke
		}, trusted...)
		if err := a.P2P.Connect(ctx, n.P2P.Addrs()[0]); err != nil {
			t.Fatal(err)
		}
		return n, id
	}
	refusing, idR := provider(0)
	unchoking, idU := provider(1)
	trusting, idT := provider(0, idA)
	waitFor(t, func() bool { return len(a.Agents()) == 4 }) // eigener und drei entfernte
	agent := func(id *identity.Identity) orchestrator.Agent {
		for _, ag := range a.Agents() {
			if ag.PeerID == id.ID.String() {
				return ag
			}
		}
		t.Fatalf("agent von %s fehlt", id.ID)
		return orchestrator.Agent{}
	}
	run := func(id *identity.Identity, maxTokens int) error {
		_, err := a.P2P.Execute(ctx, agent(id), orchestrator.Task{TaskID: "t-" + id.ID.String(), SubtaskID: "s1",
			Role: protocol.RoleSpecialist, Messages: []protocol.ChatMessage{{Role: "user", Content: "hallo"}},
			Limits: protocol.Limits{PrivacyClass: protocol.PrivacyPublic, MaxTokens: maxTokens}})
		return err
	}
	err := run(idR, 256)
	if !errors.Is(err, p2p.ErrRejected) || !errors.Is(err, orchestrator.ErrBusy) {
		t.Fatalf("ablehnung erwartet, als ausgelastet: %v", err)
	}
	if refusing.calls.Load() != 0 {
		t.Fatal("abgelehnter teilauftrag lief trotzdem")
	}
	if err := run(idU, 256); err != nil {
		t.Fatalf("unchoking: %v", err)
	}
	// Das Modell meldet 5 erzeugte Tokens bei max_tokens 3: Der Koordinator
	// kappt, der Anbieter zeichnet die gekappte Quittung gegen.
	if err := run(idT, 3); err != nil {
		t.Fatalf("vertrauter auftraggeber: %v", err)
	}
	// Der Anbieter verbucht die Arbeit: Der Auftraggeber steht bei ihm im
	// Minus und hat nichts geleistet, kommt also weiter nur über Unchoking.
	waitFor(t, func() bool {
		return unchoking.Receipts.Count() == 1 && trusting.Receipts.Count() == 1 && a.Receipts.Count() == 2
	})
	for _, r := range append(trusting.Receipts.All(), a.Receipts.All()...) {
		if want := map[string]int{idU.ID.String(): 5, idT.ID.String(): 3}[r.Provider]; r.CompletionTokens != want {
			t.Fatalf("quittung von %s: %d erzeugte tokens, erwartet %d", r.Provider, r.CompletionTokens, want)
		}
	}
	if acc := unchoking.credit.Account(idU.ID.String(), idA.ID.String()); acc.Received != 0 || acc.Given <= 0 || acc.Balance >= 0 {
		t.Fatalf("konto beim anbieter: %+v", acc)
	}
	if got := unchoking.CreditJSON().(map[string]any); got["enforced"] != true || got["unchoke_share"] != 1.0 {
		t.Fatalf("anzeige %v", got)
	}
}

// TestCreditBonusObjective: Eine objektive Rückmeldung zu einem Auftrag beim
// fremden Anbieter erhöht dessen Konto beim Auftraggeber um die Hälfte der
// Quittung; eine zweite für denselben Schritt ändert nichts (spec/credit.md § 6.1).
func TestCreditBonusObjective(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	idA, _ := identity.New()
	idB, _ := identity.New()
	a := newTestNode(t, ctx, idA, "mistral-small", "mistral", []string{"general"}, 32000, false)
	b := newTestNodeWith(t, ctx, idB, "qwen2.5-coder:7b", "qwen", []string{"general"}, 32000, true, func(c *config.Config) {
		c.Resources.AcceptPublicTasks = true
		c.Credit.UnchokeShare = 1
	})
	if err := a.P2P.Connect(ctx, b.P2P.Addrs()[0]); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return len(a.Agents()) == 2 })
	ans, err := a.Ask(ctx, orchestrator.Request{Messages: []protocol.ChatMessage{{Role: "user", Content: "hallo"}},
		Pattern: orchestrator.PatternSingle, Agents: []string{"fake/qwen2.5-coder:7b"}, Privacy: protocol.PrivacyPublic})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return a.Receipts.Count() == 1 })
	if ans.Steps[0].SubtaskID == "" {
		t.Fatal("schritt ohne teilauftrag")
	}
	received := func() float64 { return a.credit.Account(idA.ID.String(), idB.ID.String()).Received }
	before := received()
	if before <= 0 {
		t.Fatalf("ohne quittung im konto: %v", before)
	}
	step := 0
	if err := a.Feedback(profile.Feedback{TaskID: ans.TaskID, Good: true, Objective: true, Step: &step}); err != nil {
		t.Fatal(err)
	}
	if got := received(); got < before*1.5-1e-9 || got > before*1.5+1e-9 {
		t.Fatalf("nach objektiver rückmeldung %v, vorher %v", got, before)
	}
	if n := a.CreditJSON().(map[string]any)["bonuses"].(map[credit.BonusKind]int); n[credit.BonusQuality] != 1 {
		t.Fatalf("anzeige %v", n)
	}
}

// receiptRetention: ohne Angabe acht Halbwertszeiten, ohne Verblassen ohne
// Altersgrenze; die Höchstzahl wird durchgereicht.
func TestReceiptRetention(t *testing.T) {
	day := 24 * time.Hour
	def := config.Default().Credit
	if r := receiptRetention(def); r.MaxAge != 720*day || r.MaxCount != 100_000 {
		t.Fatalf("standard: %+v", r)
	}
	if r := receiptRetention(config.Credit{HalfLifeD: 90, ReceiptRetentionD: 30, MaxReceipts: 5}); r.MaxAge != 30*day || r.MaxCount != 5 {
		t.Fatalf("eigene werte: %+v", r)
	}
	if r := receiptRetention(config.Credit{}); r.MaxAge != 0 || r.MaxCount != 0 {
		t.Fatalf("ohne verblassen: %+v", r)
	}
}

// TestCreditDishonestCoordinator: Schickt der Koordinator keine oder eine
// unpassende Quittung, bucht der Anbieter die Arbeit aus seiner eigenen
// Aufzeichnung (spec/credit.md § 8); der Koordinator bekommt sie nicht
// gegengezeichnet und bleibt im Minus.
func TestCreditDishonestCoordinator(t *testing.T) {
	for _, c := range []struct {
		name string
		hook func(*receipt.Receipt) bool
	}{
		{"keine quittung", func(*receipt.Receipt) bool { return false }},
		{"zu wenig tokens", func(r *receipt.Receipt) bool { r.CompletionTokens, r.PromptTokens = 1, 0; return true }},
		{"aus der zukunft", func(r *receipt.Receipt) bool { r.FinishedAt = r.FinishedAt.AddDate(5, 0, 0); return true }},
		{"falsches ergebnis", func(r *receipt.Receipt) bool { r.ResultDigest = "sha256:0"; return true }},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			idA, _ := identity.New()
			idB, _ := identity.New()
			a := newTestNode(t, ctx, idA, "mistral-small", "mistral", []string{"general"}, 32000, false, idB)
			b := newTestNodeWith(t, ctx, idB, "qwen2.5-coder:7b", "qwen", []string{"general"}, 32000, true, func(c *config.Config) {
				c.Resources.AcceptPublicTasks = true
			})
			a.P2P.SetReceiptHook(c.hook)
			if err := a.P2P.Connect(ctx, b.P2P.Addrs()[0]); err != nil {
				t.Fatal(err)
			}
			waitFor(t, func() bool { return len(a.Agents()) == 2 })
			start := time.Now()
			if _, err := a.Ask(ctx, orchestrator.Request{Messages: []protocol.ChatMessage{{Role: "user", Content: "hallo"}},
				Pattern: orchestrator.PatternSingle, Agents: []string{"fake/qwen2.5-coder:7b"}, Privacy: protocol.PrivacyPublic}); err != nil {
				t.Fatal(err)
			}
			waitFor(t, func() bool { return b.Receipts.Count() == 1 })
			if d := time.Since(start); d > 20*time.Second {
				t.Fatalf("anbieter buchte erst nach %v", d) // nicht erst nach receiptTimeout
			}
			own := b.Receipts.All()[0]
			if !own.Own() || own.Coordinator != idA.ID.String() || own.Provider != idB.ID.String() || own.CompletionTokens <= 1 {
				t.Fatalf("eigene aufzeichnung: %+v", own)
			}
			if d := time.Since(own.FinishedAt); d < 0 || d > time.Minute {
				t.Fatalf("finished_at %v ist nicht die eigene zeit", own.FinishedAt)
			}
			if a.Receipts.Count() != 0 {
				t.Fatalf("koordinator hat eine gegengezeichnete quittung: %d", a.Receipts.Count())
			}
			ba := b.CreditJSON().(map[string]any)["accounts"].([]credit.Account)
			if len(ba) != 1 || ba[0].Peer != idA.ID.String() || ba[0].Given <= 0 || ba[0].Balance >= 0 ||
				ba[0].Receipts != 1 || ba[0].OwnRecords != 1 {
				t.Fatalf("konto bei b: %+v", ba)
			}
			st := b.Status()
			if st.Receipts != 1 || st.ReceiptsOwn != 1 {
				t.Fatalf("status bei b: %d quittungen, %d eigene", st.Receipts, st.ReceiptsOwn)
			}
			if l := st.Ledger[idA.ID.String()]; l.Given != 1 || l.Own != 1 {
				t.Fatalf("ledger bei b: %+v", l)
			}
		})
	}
}
