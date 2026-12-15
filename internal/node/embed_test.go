// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package node

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/identity"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/orchestrator"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

// TestEmbedThroughSwarm: A hat nur ein Textmodell, B ein Embedding-Modell.
// Ein großer Stapel geht in Teilen an B und kommt in der Reihenfolge der
// Eingabe zurück; der Bezug wird gespeichert, Chat-Aufträge gehen nie an B.
func TestEmbedThroughSwarm(t *testing.T) {
	ctx := t.Context()
	idA, _ := identity.New()
	idB, _ := identity.New()
	a := newTestNode(t, ctx, idA, "qwen-chat", "qwen", []string{"general"}, 8000, false, idB)
	b := newTestNode(t, ctx, idB, "emb", "nomic", []string{orchestrator.SkillEmbed}, 8000, true, idA)
	if len(b.Local.Offer()) != 0 {
		t.Fatal("embedding-modell ohne fingerabdruck angeboten")
	}
	if failed := b.Local.ProbeEmbed(ctx); len(failed) != 0 {
		t.Fatal(failed)
	}
	if err := a.P2P.Connect(ctx, b.P2P.Addrs()[0]); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return len(a.Agents()) == 2 })

	in := make([]string, 300)
	for i := range in {
		in[i] = strings.Repeat("a", i%40+1)
	}
	ans, err := a.Embed(ctx, orchestrator.EmbedRequest{Model: "emb:latest", Inputs: in, Privacy: protocol.PrivacyTrusted})
	if err != nil {
		t.Fatal(err)
	}
	if ans.Chunks != 2 || len(ans.Vectors) != 300 || ans.Dims != 16 {
		t.Fatalf("teile %d, vektoren %d, länge %d", ans.Chunks, len(ans.Vectors), ans.Dims)
	}
	for i, v := range ans.Vectors {
		if int(v[15]) != len(in[i]) {
			t.Fatalf("vektor %d: %v", i, v[15])
		}
	}
	if ans.Steps[0].PeerID != idB.ID.String() || a.calls.Load() != 0 {
		t.Fatalf("schritte %+v, textmodell %d aufrufe", ans.Steps, a.calls.Load())
	}
	if data, err := os.ReadFile(filepath.Join(a.Cfg.Node.DataDir, "embed-models.json")); err != nil || !strings.Contains(string(data), `"emb"`) {
		t.Fatalf("bezug nicht gespeichert: %v %s", err, data)
	}
	if st := a.Status().Embeddings; len(st) != 1 || st[0].Model != "emb" || st[0].Providers != 1 {
		t.Fatalf("status: %+v", st)
	}
	if _, err := a.Embed(ctx, orchestrator.EmbedRequest{Model: "emb", Inputs: in[:2], Privacy: protocol.PrivacyPublic}); !errors.Is(err, orchestrator.ErrPrivacy) {
		t.Fatalf("public: %v", err)
	}
	// Eine Textfrage geht nie an das Embedding-Modell.
	text, err := a.Ask(ctx, orchestrator.Request{Messages: []protocol.ChatMessage{{Role: "user", Content: "Hallo"}},
		Pattern: orchestrator.PatternSingle, Privacy: protocol.PrivacyTrusted})
	if err != nil || text.Steps[0].Family != "qwen" {
		t.Fatalf("text: %v %+v", err, text)
	}
}

// TestProviderRejectsEmbed: Auch wenn ein Koordinator die Regeln umgeht,
// lehnt der Anbieter ab: Chat an ein Embedding-Modell, öffentliche oder
// fremde Embedding-Aufträge, ein anderes Modell, zu große Stapel.
func TestProviderRejectsEmbed(t *testing.T) {
	ctx := t.Context()
	idA, _ := identity.New()
	idB, _ := identity.New()
	idC, _ := identity.New()
	a := newTestNode(t, ctx, idA, "qwen-chat", "qwen", []string{"general"}, 8000, false, idB)
	b := newTestNodeWith(t, ctx, idB, "emb", "nomic", []string{orchestrator.SkillEmbed}, 8000, true, nil, idA)
	c := newTestNode(t, ctx, idC, "qwen-chat", "qwen", []string{"general"}, 8000, false) // B vertraut C nicht
	b.Cfg.Resources.AcceptPublicTasks = true
	b.Local.ProbeEmbed(ctx)
	for _, x := range []testNode{a, c} {
		if err := x.P2P.Connect(ctx, b.P2P.Addrs()[0]); err != nil {
			t.Fatal(err)
		}
	}
	waitFor(t, func() bool { return len(a.Agents()) == 2 })
	var emb orchestrator.Agent
	for _, x := range a.Agents() {
		if x.Embed != nil {
			emb = x
		}
	}
	task := func(class protocol.PrivacyClass, model string, n int) orchestrator.Task {
		return orchestrator.Task{TaskID: "t", SubtaskID: "s", Role: protocol.RoleSpecialist, Skill: orchestrator.SkillEmbed,
			Limits: protocol.Limits{PrivacyClass: class}, Embed: &protocol.EmbedRequest{Model: model, Inputs: make([]string, n)}}
	}
	chat := orchestrator.Task{TaskID: "t", SubtaskID: "s", Role: protocol.RoleSpecialist, Skill: "general",
		Limits: protocol.Limits{PrivacyClass: protocol.PrivacyTrusted}, Messages: []protocol.ChatMessage{{Role: "user", Content: "Hallo"}}}
	for _, tc := range []struct {
		name string
		task orchestrator.Task
		want string
	}{
		{"chat", chat, "agent erzeugt nur embeddings"},
		{"öffentlich", task(protocol.PrivacyPublic, "emb", 1), "embeddings nur im vertrauten kreis"},
		{"anderes modell", task(protocol.PrivacyTrusted, "bge-m3", 1), "keine embeddings dieses modells"},
		{"zu viele", task(protocol.PrivacyTrusted, "emb", protocol.MaxEmbedInputs+1), "leer oder zu groß"},
	} {
		if _, err := a.P2P.Execute(ctx, emb, tc.task); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
	// C ist für B fremd: auch reduced geht nicht.
	waitFor(t, func() bool { return len(c.Agents()) >= 1 })
	for _, x := range c.Agents() {
		if x.Embed != nil {
			if _, err := c.P2P.Execute(ctx, x, task(protocol.PrivacyReduced, "emb", 1)); err == nil || !strings.Contains(err.Error(), "vertrauten kreis") {
				t.Errorf("fremd: %v", err)
			}
		}
	}
	ok := task(protocol.PrivacyTrusted, "emb", 2)
	ok.Embed.Inputs = []string{"a", "bb"}
	res, err := a.P2P.Execute(ctx, emb, ok)
	if err != nil || len(res.Result.Vectors) != 2 {
		t.Fatalf("gültiger auftrag: %v %+v", err, res.Result)
	}
}
