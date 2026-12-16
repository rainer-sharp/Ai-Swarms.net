// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package node

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/config"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/identity"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/orchestrator"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

// fakeSpeech: Audio = "[<modell>/<stimme>/<sprache>:<text>]" im gewünschten
// Format (als Bytes); ein Text mit „SCHLEIFE“ meldet sich abgeschnitten.
func fakeSpeech(w http.ResponseWriter, model string, r *http.Request) {
	var req struct {
		Input, Voice, Language string
		Format                 string `json:"response_format"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if strings.Contains(req.Input, "SCHLEIFE") {
		w.Header().Set("x-audio-truncated", "true")
	}
	w.Header().Set("Content-Type", protocol.SpeechFormats[req.Format])
	w.Header().Set("x-audio-sample-rate", "24000")
	w.Header().Set("x-vllm-omni-output-tokens", "25")
	_, _ = w.Write([]byte("[" + model + "/" + req.Voice + "/" + req.Language + ":" + req.Input + "]"))
}

func speechModel(c *config.Config) {
	c.Backends[0].Models[0].Voices = []string{"vivian", "ryan"}
	c.Backends[0].Models[0].SpeechLanguage = true
}

// TestSpeechThroughSwarm: A hat nur ein Textmodell, B ein Sprachmodell. Ein
// langer Text geht in Teilen an B und kommt in Reihenfolge zusammen; Chat
// geht nie an B. Der Status nennt Modell und Stimmen.
func TestSpeechThroughSwarm(t *testing.T) {
	ctx := t.Context()
	idA, _ := identity.New()
	idB, _ := identity.New()
	a := newTestNodeWith(t, ctx, idA, "qwen-chat", "qwen", []string{"general"}, 8000, false,
		func(c *config.Config) { c.Tasks.SpeechVoices = map[string]string{"onyx": "ryan"} }, idB)
	b := newTestNodeWith(t, ctx, idB, "qwen3-tts", "qwen3-tts", []string{orchestrator.SkillSpeech}, 0, true, speechModel, idA)
	if err := a.P2P.Connect(ctx, b.P2P.Addrs()[0]); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return len(a.Agents()) == 2 })

	text := strings.Repeat("Der Schwarm liest Antworten vor, Satz für Satz und ohne Pause. ", 12)
	ans, err := a.Speech(ctx, orchestrator.SpeechRequest{Model: "tts-1", Input: text, Voice: "onyx", Format: "pcm"})
	if err != nil {
		t.Fatal(err)
	}
	got := string(ans.Audio.Data)
	if ans.Parts != 2 || ans.Voice != "ryan" || !strings.HasPrefix(got, "[qwen3-tts/ryan/German:Der Schwarm") ||
		strings.Count(got, "[qwen3-tts/ryan/German:") != 2 || ans.Audio.SampleRate != 24000 || ans.CompletionTokens != 50 {
		t.Fatalf("antwort %+v: %q", ans, got)
	}
	if ans.Steps[0].PeerID != idB.ID.String() || a.calls.Load() != 0 {
		t.Fatalf("schritte %+v, textmodell %d aufrufe", ans.Steps, a.calls.Load())
	}
	if st := a.Status().SpeechModels; len(st) != 1 || st[0].Model != "qwen3-tts" || strings.Join(st[0].Voices, ",") != "vivian,ryan" || st[0].Providers != 1 {
		t.Fatalf("status: %+v", st)
	}
	// Chat geht nie an das Sprachmodell.
	chat, err := a.Ask(ctx, orchestrator.Request{Messages: []protocol.ChatMessage{{Role: "user", Content: "Hallo"}},
		Pattern: orchestrator.PatternSingle, Privacy: protocol.PrivacyTrusted})
	if err != nil || len(chat.Steps) != 1 || chat.Steps[0].PeerID == idB.ID.String() {
		t.Fatalf("chat: %v %+v", err, chat)
	}
	// Abgeschnitten: der Teil scheitert, also die Anfrage.
	if _, err := a.Speech(ctx, orchestrator.SpeechRequest{Input: "Eine SCHLEIFE.", Format: "pcm"}); err == nil {
		t.Fatal("abgeschnittenes audio angenommen")
	}
}

// TestProviderRejectsSpeech: Auch wenn ein Koordinator die Regeln umgeht,
// lehnt der Anbieter ab: Chat an ein reines Sprachmodell, Sprache an ein
// Chat-Modell, unbekannte Stimmen, zu lange Texte, gemischte Aufträge.
// public geht wie Chat-Text auch an Fremde, wenn der Anbieter es annimmt.
func TestProviderRejectsSpeech(t *testing.T) {
	ctx := t.Context()
	idA, _ := identity.New()
	idB, _ := identity.New()
	idC, _ := identity.New()
	idD, _ := identity.New()
	a := newTestNode(t, ctx, idA, "qwen-chat", "qwen", []string{"general"}, 8000, false, idB, idD)
	b := newTestNodeWith(t, ctx, idB, "qwen3-tts", "qwen3-tts", []string{orchestrator.SkillSpeech}, 0, true,
		func(c *config.Config) { speechModel(c); c.Resources.AcceptPublicTasks = true }, idA)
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
	var ttsAgent, chatAgent orchestrator.Agent
	for _, x := range a.Agents() {
		switch {
		case len(x.Voices) > 0:
			ttsAgent = x
		case !x.Local:
			chatAgent = x
		}
	}
	task := func(input, voice string) orchestrator.Task {
		return orchestrator.Task{TaskID: "t", SubtaskID: "s", Role: protocol.RoleTool, Skill: orchestrator.SkillSpeech,
			Limits: protocol.Limits{PrivacyClass: protocol.PrivacyTrusted}, Speech: &protocol.SpeechRequest{Input: input, Voice: voice, Format: "mp3"}}
	}
	chat := orchestrator.Task{TaskID: "t", SubtaskID: "s", Role: protocol.RoleSpecialist, Skill: "general",
		Limits: protocol.Limits{PrivacyClass: protocol.PrivacyTrusted}, Messages: []protocol.ChatMessage{{Role: "user", Content: "Hallo"}}}
	mixed := task("Hallo.", "vivian")
	mixed.OCR = &protocol.Image{MIME: "image/png", Data: []byte("x")}
	for _, tc := range []struct {
		name  string
		agent orchestrator.Agent
		task  orchestrator.Task
		want  string
	}{
		{"chat", ttsAgent, chat, "spricht nur"},
		{"chat-modell", chatAgent, task("Hallo.", "vivian"), "spricht nicht"},
		{"stimme", ttsAgent, task("Hallo.", "alloy"), "stimme unbekannt"},
		{"zu lang", ttsAgent, task(strings.Repeat("a", protocol.MaxSpeechPart+1), "vivian"), "zu lang"},
		{"gemischt", ttsAgent, mixed, "abgelehnt"}, // greift schon die OCR-Prüfung
	} {
		if _, err := a.P2P.Execute(ctx, tc.agent, tc.task); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
	res, err := a.P2P.Execute(ctx, ttsAgent, task("Hallo.", "vivian"))
	if err != nil || res.Result.Audio == nil || string(res.Result.Audio.Data) != "[qwen3-tts/vivian/Auto:Hallo.]" ||
		res.Result.Audio.MIME != "audio/mpeg" || res.Usage.CompletionTokens != 25 {
		t.Fatalf("gültiger auftrag: %v %+v", err, res)
	}
	// Ein Fremder: nicht mit der Vorgabe trusted, wohl aber mit public.
	waitFor(t, func() bool { return len(c.Agents()) == 2 })
	if _, err := c.Speech(ctx, orchestrator.SpeechRequest{Input: "Hallo.", Format: "mp3", Privacy: protocol.PrivacyTrusted}); !errors.Is(err, orchestrator.ErrNoAgent) {
		t.Fatalf("fremd mit trusted: %v", err)
	}
	if ans, err := c.Speech(ctx, orchestrator.SpeechRequest{Input: "Hallo.", Format: "mp3", Privacy: protocol.PrivacyPublic}); err != nil || ans.Model != "qwen3-tts" {
		t.Fatalf("fremd mit public: %v", err)
	}
}
