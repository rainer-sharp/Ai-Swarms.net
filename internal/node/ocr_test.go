// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package node

import (
	"errors"
	"strings"
	"testing"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/config"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/identity"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/orchestrator"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

// TestOCRThroughSwarm: A hat nur ein Textmodell, B ein OCR-Modell. Seiten
// gehen an B und kommen in Reihenfolge zurück; eine Seite, die an der
// Token-Grenze abbricht, kommt leer mit Grund. Ein Bild im Chat liest B
// vorab, die Antwort schreibt A's Textmodell; Chat geht nie an B.
func TestOCRThroughSwarm(t *testing.T) {
	ctx := t.Context()
	idA, _ := identity.New()
	idB, _ := identity.New()
	a := newTestNode(t, ctx, idA, "qwen-chat", "qwen", []string{"general"}, 8000, false, idB)
	b := newTestNode(t, ctx, idB, "glm-ocr", "glm", []string{orchestrator.SkillOCR}, 8000, true, idA)
	if err := a.P2P.Connect(ctx, b.P2P.Addrs()[0]); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return len(a.Agents()) == 2 })

	page := func(s string) protocol.Image { return protocol.Image{MIME: "image/png", Data: []byte(s)} }
	ans, err := a.OCR(ctx, orchestrator.OCRRequest{Model: "mistral-ocr-latest", Pages: []protocol.Image{page("eins"), page("schleife"), page("drei")}})
	if err != nil {
		t.Fatal(err)
	}
	if ans.Pages[0].Text != "OCR von glm-ocr: eins" || ans.Pages[2].Text != "OCR von glm-ocr: drei" {
		t.Fatalf("seiten %+v", ans.Pages)
	}
	if p := ans.Pages[1]; p.Text != "" || !strings.Contains(p.Error, "grenze") || ans.Failed != 1 {
		t.Fatalf("abgebrochene seite %+v", p)
	}
	if ans.Steps[0].PeerID != idB.ID.String() || ans.PromptTokens != 2000 || a.calls.Load() != 0 {
		t.Fatalf("schritte %+v, tokens %d, textmodell %d aufrufe", ans.Steps, ans.PromptTokens, a.calls.Load())
	}
	if st := a.Status().OCRModels; len(st) != 1 || st[0].Model != "glm-ocr" || st[0].Providers != 1 {
		t.Fatalf("status: %+v", st)
	}
	if _, err := a.OCR(ctx, orchestrator.OCRRequest{Pages: []protocol.Image{page("x")}, Privacy: protocol.PrivacyPublic}); !errors.Is(err, orchestrator.ErrPrivacy) {
		t.Fatalf("public: %v", err)
	}
	// Chat mit Bild: kein Modell versteht Bilder, also liest B vorab.
	chat, err := a.Ask(ctx, orchestrator.Request{Pattern: orchestrator.PatternSingle, Privacy: protocol.PrivacyTrusted,
		Messages: []protocol.ChatMessage{{Role: "user", Content: "ECHO:Summe?", Images: []protocol.Image{page("rechnung")}}}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(chat.Content, "OCR von glm-ocr: rechnung") || chat.Steps[len(chat.Steps)-1].PeerID == idB.ID.String() {
		t.Fatalf("chat: %q, schritte %+v", chat.Content, chat.Steps)
	}
	// Chat ohne Bild geht nie an das OCR-Modell.
	text, err := a.Ask(ctx, orchestrator.Request{Messages: []protocol.ChatMessage{{Role: "user", Content: "Hallo"}},
		Pattern: orchestrator.PatternSingle, Privacy: protocol.PrivacyTrusted})
	if err != nil || len(text.Steps) != 1 || text.Steps[0].PeerID == idB.ID.String() {
		t.Fatalf("text: %v %+v", err, text)
	}
}

// TestProviderRejectsOCR: Auch wenn ein Koordinator die Regeln umgeht,
// lehnt der Anbieter ab: Chat an ein reines OCR-Modell, OCR an ein
// Chat-Modell, öffentliche oder fremde Aufträge, unbekannte Formate.
func TestProviderRejectsOCR(t *testing.T) {
	ctx := t.Context()
	idA, _ := identity.New()
	idB, _ := identity.New()
	idC, _ := identity.New()
	idD, _ := identity.New()
	a := newTestNode(t, ctx, idA, "qwen-chat", "qwen", []string{"general"}, 8000, false, idB, idD)
	// B nimmt öffentliche Aufträge an, damit C (nicht vertraut) sein OCR-Modell sieht.
	b := newTestNodeWith(t, ctx, idB, "glm-ocr", "glm", []string{orchestrator.SkillOCR}, 8000, true,
		func(c *config.Config) { c.Resources.AcceptPublicTasks = true }, idA)
	c := newTestNode(t, ctx, idC, "qwen-chat", "qwen", []string{"general"}, 8000, false) // B vertraut C nicht
	d := newTestNode(t, ctx, idD, "qwen-chat", "qwen", []string{"general"}, 8000, true, idA)
	for _, x := range []testNode{a, c} {
		if err := x.P2P.Connect(ctx, b.P2P.Addrs()[0]); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.P2P.Connect(ctx, d.P2P.Addrs()[0]); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return len(a.Agents()) == 3 })
	var ocrAgent, chatAgent orchestrator.Agent
	for _, x := range a.Agents() {
		switch {
		case x.OCR:
			ocrAgent = x
		case !x.Local:
			chatAgent = x
		}
	}
	task := func(class protocol.PrivacyClass, mime string) orchestrator.Task {
		return orchestrator.Task{TaskID: "t", SubtaskID: "s", Role: protocol.RoleTool, Skill: orchestrator.SkillOCR,
			Limits: protocol.Limits{PrivacyClass: class, MaxTokens: protocol.OCRMaxTokens}, OCR: &protocol.Image{MIME: mime, Data: []byte("seite")}}
	}
	chat := orchestrator.Task{TaskID: "t", SubtaskID: "s", Role: protocol.RoleSpecialist, Skill: "general",
		Limits: protocol.Limits{PrivacyClass: protocol.PrivacyTrusted}, Messages: []protocol.ChatMessage{{Role: "user", Content: "Hallo"}}}
	for _, tc := range []struct {
		name  string
		agent orchestrator.Agent
		task  orchestrator.Task
		want  string
	}{
		{"chat", ocrAgent, chat, "erkennt nur text"},
		{"öffentlich", ocrAgent, task(protocol.PrivacyPublic, "image/png"), "ocr nur im vertrauten kreis"},
		{"format", ocrAgent, task(protocol.PrivacyTrusted, "image/tiff"), "unbekanntem format"},
		{"chat-modell", chatAgent, task(protocol.PrivacyTrusted, "image/png"), "erkennt keinen text"},
	} {
		if _, err := a.P2P.Execute(ctx, tc.agent, tc.task); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
	waitFor(t, func() bool { return len(c.Agents()) == 2 })
	for _, x := range c.Agents() {
		if x.OCR {
			if _, err := c.P2P.Execute(ctx, x, task(protocol.PrivacyReduced, "image/png")); err == nil || !strings.Contains(err.Error(), "vertrauten kreis") {
				t.Errorf("fremd: %v", err)
			}
			// Der Koordinator schickt Fremden gar nicht erst Seiten.
			if _, err := c.OCR(ctx, orchestrator.OCRRequest{Pages: []protocol.Image{{MIME: "image/png", Data: []byte("x")}}}); !errors.Is(err, orchestrator.ErrNoAgent) {
				t.Errorf("koordinator fremd: %v", err)
			}
		}
	}
	res, err := a.P2P.Execute(ctx, ocrAgent, task(protocol.PrivacyTrusted, "image/png"))
	if err != nil || res.Result.Content != "OCR von glm-ocr: seite" || res.Usage.CompletionTokens != 20 {
		t.Fatalf("gültiger auftrag: %v %+v", err, res)
	}
}
