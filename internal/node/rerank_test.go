// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package node

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/config"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/identity"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/orchestrator"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

// TestRerankThroughSwarm: A hat nur ein Textmodell, B ein Reranking-Modell.
// Eine Anfrage mit 100 Dokumenten geht in zwei Teilen an B und kommt nach
// Wert sortiert zurück; der Bezug wird gespeichert, Chat-Aufträge gehen nie
// an B.
func TestRerankThroughSwarm(t *testing.T) {
	ctx := t.Context()
	idA, _ := identity.New()
	idB, _ := identity.New()
	a := newTestNode(t, ctx, idA, "qwen-chat", "qwen", []string{"general"}, 8000, false, idB)
	b := newTestNode(t, ctx, idB, "rr", "qwen", []string{orchestrator.SkillRerank}, 8000, true, idA)
	if len(b.Local.Offer()) != 0 {
		t.Fatal("reranking-modell ohne fingerabdruck angeboten")
	}
	if failed := b.Local.ProbeRerank(ctx); len(failed) != 0 {
		t.Fatal(failed)
	}
	if err := a.P2P.Connect(ctx, b.P2P.Addrs()[0]); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return len(a.Agents()) == 2 })

	docs := make([]string, 100)
	for i := range docs {
		docs[i] = strings.Repeat("a", (i*37)%90+1)
	}
	ans, err := a.Rerank(ctx, orchestrator.RerankRequest{Model: "rr:latest", Query: "frage", Documents: docs, TopN: 10, Privacy: protocol.PrivacyTrusted})
	if err != nil {
		t.Fatal(err)
	}
	if ans.Parts != 2 || len(ans.Results) != 10 {
		t.Fatalf("teile %d, ergebnisse %d", ans.Parts, len(ans.Results))
	}
	for i, r := range ans.Results {
		if r.Score != float64(len(docs[r.Index]))/1000 || i > 0 && r.Score > ans.Results[i-1].Score {
			t.Fatalf("ergebnis %d: %+v", i, r)
		}
	}
	if ans.Results[0].Score != 0.09 || ans.Steps[0].PeerID != idB.ID.String() || a.calls.Load() != 0 {
		t.Fatalf("bester %+v, schritte %+v, textmodell %d aufrufe", ans.Results[0], ans.Steps, a.calls.Load())
	}
	if data, err := os.ReadFile(filepath.Join(a.Cfg.Node.DataDir, "rerank-models.json")); err != nil || !strings.Contains(string(data), `"rr"`) {
		t.Fatalf("bezug nicht gespeichert: %v %s", err, data)
	}
	if st := a.Status().Rerankers; len(st) != 1 || st[0].Model != "rr" || st[0].Providers != 1 {
		t.Fatalf("status: %+v", st)
	}
	if _, err := a.Rerank(ctx, orchestrator.RerankRequest{Model: "rr", Query: "q", Documents: docs[:2], Privacy: protocol.PrivacyPublic}); !errors.Is(err, orchestrator.ErrPrivacy) {
		t.Fatalf("public: %v", err)
	}
	text, err := a.Ask(ctx, orchestrator.Request{Messages: []protocol.ChatMessage{{Role: "user", Content: "Hallo"}},
		Pattern: orchestrator.PatternSingle, Privacy: protocol.PrivacyTrusted})
	if err != nil || text.Steps[0].Family != "qwen" || text.Steps[0].PeerID == idB.ID.String() {
		t.Fatalf("text: %v %+v", err, text)
	}
}

// TestProviderRejectsRerank: Auch wenn ein Koordinator die Regeln umgeht,
// lehnt der Anbieter ab: Chat oder Embeddings an ein Reranking-Modell,
// öffentliche oder fremde Aufträge, ein anderes Modell, zu viele Dokumente.
func TestProviderRejectsRerank(t *testing.T) {
	ctx := t.Context()
	idA, _ := identity.New()
	idB, _ := identity.New()
	idC, _ := identity.New()
	a := newTestNode(t, ctx, idA, "qwen-chat", "qwen", []string{"general"}, 8000, false, idB)
	// B nimmt öffentliche Aufträge an, damit C (nicht vertraut) sein Reranking-Modell sieht.
	b := newTestNodeWith(t, ctx, idB, "rr", "qwen", []string{orchestrator.SkillRerank}, 8000, true,
		func(c *config.Config) { c.Resources.AcceptPublicTasks = true }, idA)
	c := newTestNode(t, ctx, idC, "qwen-chat", "qwen", []string{"general"}, 8000, false) // B vertraut C nicht
	b.Local.ProbeRerank(ctx)
	for _, x := range []testNode{a, c} {
		if err := x.P2P.Connect(ctx, b.P2P.Addrs()[0]); err != nil {
			t.Fatal(err)
		}
	}
	waitFor(t, func() bool { return len(a.Agents()) == 2 })
	var rr orchestrator.Agent
	for _, x := range a.Agents() {
		if x.Rerank != nil {
			rr = x
		}
	}
	task := func(class protocol.PrivacyClass, model string, n int) orchestrator.Task {
		docs := make([]string, n)
		for i := range docs {
			docs[i] = "dok"
		}
		return orchestrator.Task{TaskID: "t", SubtaskID: "s", Role: protocol.RoleSpecialist, Skill: orchestrator.SkillRerank,
			Limits: protocol.Limits{PrivacyClass: class}, Rerank: &protocol.RerankRequest{Model: model, Query: "q", Documents: docs}}
	}
	chat := orchestrator.Task{TaskID: "t", SubtaskID: "s", Role: protocol.RoleSpecialist, Skill: "general",
		Limits: protocol.Limits{PrivacyClass: protocol.PrivacyTrusted}, Messages: []protocol.ChatMessage{{Role: "user", Content: "Hallo"}}}
	emb := orchestrator.Task{TaskID: "t", SubtaskID: "s", Role: protocol.RoleSpecialist, Skill: orchestrator.SkillEmbed,
		Limits: protocol.Limits{PrivacyClass: protocol.PrivacyTrusted}, Embed: &protocol.EmbedRequest{Model: "rr", Inputs: []string{"a"}}}
	for _, tc := range []struct {
		name string
		task orchestrator.Task
		want string
	}{
		{"chat", chat, "nur dokumente"},
		{"embeddings", emb, "keine embeddings"},
		{"öffentlich", task(protocol.PrivacyPublic, "rr", 1), "reranking nur im vertrauten kreis"},
		{"anderes modell", task(protocol.PrivacyTrusted, "bge-reranker", 1), "mit diesem modell"},
		{"zu viele", task(protocol.PrivacyTrusted, "rr", protocol.MaxRerankDocs+1), "leer oder zu groß"},
	} {
		if _, err := a.P2P.Execute(ctx, rr, tc.task); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
	waitFor(t, func() bool {
		return slices.ContainsFunc(c.Agents(), func(x orchestrator.Agent) bool { return x.Rerank != nil })
	})
	for _, x := range c.Agents() {
		if x.Rerank != nil {
			if _, err := c.P2P.Execute(ctx, x, task(protocol.PrivacyReduced, "rr", 1)); err == nil || !strings.Contains(err.Error(), "vertrauten kreis") {
				t.Errorf("fremd: %v", err)
			}
		}
	}
	res, err := a.P2P.Execute(ctx, rr, task(protocol.PrivacyTrusted, "rr", 3))
	if err != nil || len(res.Result.Scores) != 3 || res.Result.Scores[0] != 0.003 {
		t.Fatalf("gültiger auftrag: %v %+v", err, res.Result)
	}
}
