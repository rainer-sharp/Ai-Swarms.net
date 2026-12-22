// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

// speechExec: Audio eines Teils = "<agent>/<stimme>/<sprache>:" + Text, als PCM.
type speechExec struct {
	mu      sync.Mutex
	calls   map[string]int
	fail    map[string]bool
	privacy []protocol.PrivacyClass
	formats []string
}

func newSpeechExec() *speechExec {
	return &speechExec{calls: map[string]int{}, fail: map[string]bool{}}
}

func (e *speechExec) Execute(_ context.Context, a Agent, t Task) (protocol.Result, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.calls[a.ID]++
	if t.Speech == nil {
		return protocol.Result{Result: protocol.ResultBody{Status: protocol.StatusOK, Content: "chat"}}, nil
	}
	e.privacy = append(e.privacy, t.Limits.PrivacyClass)
	e.formats = append(e.formats, t.Speech.Format)
	if e.fail[a.ID] {
		return protocol.Result{}, fmt.Errorf("%s ausgefallen", a.ID)
	}
	data := fmt.Sprintf("[%s/%s/%s:%s]", a.ID, t.Speech.Voice, t.Speech.Language, t.Speech.Input)
	return protocol.Result{Result: protocol.ResultBody{Status: protocol.StatusOK, Content: "gesprochen",
		Audio: &protocol.Audio{MIME: protocol.SpeechFormats[t.Speech.Format], Data: []byte(data), SampleRate: 24000}},
		Usage: protocol.Usage{PromptTokens: 10, CompletionTokens: 100}}, nil
}

func (e *speechExec) n(id string) int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.calls[id]
}

// speechAgent: Agent-ID tts<i>/<modell>.
func speechAgent(backend, model string, local, trusted bool, voices ...string) Agent {
	return Agent{ID: backend + "/" + model, PeerID: "p-" + backend, Local: local, Trusted: trusted, Skills: []string{SkillSpeech},
		Voices: voices, Slots: 2}
}

func TestSpeechPartsAndJoin(t *testing.T) {
	dir := staticDir{
		{ID: "ollama/chat", Local: true, Skills: []string{"general"}},
		speechAgent("tts", "qwen3-tts", true, true, "vivian", "ryan"),
		// audio.speech nur als freies Tag eines älteren Knotens: bekommt nichts
		{ID: "alt/tts", PeerID: "p-alt", Trusted: true, Skills: []string{SkillSpeech}},
	}
	ex := newSpeechExec()
	o := &Orchestrator{Dir: dir, Exec: ex}
	sentence := "Der Schwarm verteilt jede Anfrage auf die Geräte, die gerade frei sind. "
	text := strings.Repeat(sentence, 20) // gut 1.400 Zeichen: drei Teile
	ans, err := o.Speech(context.Background(), SpeechRequest{Input: text, Voice: "ryan", Format: "pcm"})
	if err != nil {
		t.Fatal(err)
	}
	if ans.Parts != 3 || ans.Model != "qwen3-tts" || ans.Voice != "ryan" || ans.Format != "pcm" || ans.Audio.MIME != "audio/pcm" ||
		ans.Audio.SampleRate != 24000 || ans.PromptTokens != 30 || ans.CompletionTokens != 300 {
		t.Fatalf("antwort %+v", ans)
	}
	// Die Teile kommen in Reihenfolge zusammen, nichts fehlt.
	got := string(ans.Audio.Data)
	var spoken []string
	for _, p := range strings.SplitAfter(got, "]") {
		if p == "" {
			continue
		}
		if !strings.HasPrefix(p, "[tts/qwen3-tts/ryan/de:") {
			t.Fatalf("teil %q", p)
		}
		spoken = append(spoken, strings.TrimSuffix(strings.TrimPrefix(p, "[tts/qwen3-tts/ryan/de:"), "]"))
	}
	if strings.Join(strings.Fields(strings.Join(spoken, " ")), " ") != strings.Join(strings.Fields(text), " ") {
		t.Fatalf("text verändert: %q", got)
	}
	if ex.n("ollama/chat")+ex.n("alt/tts") != 0 {
		t.Fatal("chat-modell oder älterer knoten bekam sprachauftrag")
	}
	// Standardformat mp3; ein einzelner Teil kommt unverändert zurück.
	ans, err = o.Speech(context.Background(), SpeechRequest{Input: "Kurz.", Voice: "vivian"})
	if err != nil || ans.Format != "mp3" || string(ans.Audio.Data) != "[tts/qwen3-tts/vivian/:Kurz.]" {
		t.Fatalf("mp3: %v %+v", err, ans)
	}
	// Ungültige Anfragen.
	for name, r := range map[string]SpeechRequest{
		"leer":    {Input: "  "},
		"zu lang": {Input: strings.Repeat("a", protocol.MaxSpeechInput+1)},
		"format":  {Input: "x", Format: "ogg"},
		"tempo":   {Input: "x", Speed: 5},
	} {
		if _, err := o.Speech(context.Background(), r); !errors.Is(err, ErrSpeechInput) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// TestSpeechSameVoice: Ohne Modellnamen bleibt der Knoten je Stimmenname
// bei seiner Wahl, auch wenn ein besseres Modell dazukommt; erst wenn das
// Modell weg ist, wechselt er (spec/speech.md § 4).
func TestSpeechSameVoice(t *testing.T) {
	piper := speechAgent("piper", "thorsten", false, true, "thorsten")
	qwenA := speechAgent("a", "qwen3-tts", false, true, "vivian", "ryan")
	qwenB := speechAgent("b", "qwen3-tts", false, true, "vivian", "ryan")
	own := speechAgent("own", "kokoro", true, true, "af_heart")
	o := &Orchestrator{Dir: staticDir{piper, qwenA, qwenB}, Exec: newSpeechExec(),
		SpeechVoices: map[string]string{"onyx": "ryan"}}
	say := func(voice string) *SpeechAnswer {
		t.Helper()
		ans, err := o.Speech(context.Background(), SpeechRequest{Model: "tts-1", Input: "Hallo.", Voice: voice, Format: "pcm"})
		if err != nil {
			t.Fatal(err)
		}
		return ans
	}
	// Mehr Anbieter gewinnen; alloy kennt das Modell nicht: Standardstimme.
	if a := say("alloy"); a.Model != "qwen3-tts" || a.Voice != "vivian" {
		t.Fatalf("erste wahl %s/%s", a.Model, a.Voice)
	}
	// Zuordnung per tasks.speech_voices.
	if a := say("onyx"); a.Model != "qwen3-tts" || a.Voice != "ryan" {
		t.Fatalf("zuordnung %s/%s", a.Model, a.Voice)
	}
	// Ein eigenes Modell kommt dazu: alloy bleibt bei qwen3-tts …
	o.Dir = staticDir{piper, qwenA, qwenB, own}
	if a := say("alloy"); a.Model != "qwen3-tts" {
		t.Fatalf("wahl nicht gehalten: %s", a.Model)
	}
	// … ein neuer Stimmenname wählt neu und nimmt das eigene.
	if a := say("nova"); a.Model != "kokoro" || a.Voice != "af_heart" {
		t.Fatalf("neue stimme %s/%s", a.Model, a.Voice)
	}
	// qwen3-tts verschwindet: alloy wechselt, weil es nicht anders geht.
	o.Dir = staticDir{piper, own}
	if a := say("alloy"); a.Model != "kokoro" {
		t.Fatalf("nach ausfall %s", a.Model)
	}
	// Nach einer Stunde ohne Nutzung wird neu gewählt.
	o.Dir = staticDir{piper, qwenA, qwenB}
	o.voices.mu.Lock()
	c := o.voices.m["alloy"]
	c.used = time.Now().Add(-2 * voiceHold)
	o.voices.m["alloy"] = c
	o.voices.mu.Unlock()
	if a := say("alloy"); a.Model != "qwen3-tts" {
		t.Fatalf("nach einer stunde %s", a.Model)
	}
	// Ein genanntes Modell gilt; ein unbekanntes ergibt 404 mit den Namen.
	ans, err := o.Speech(context.Background(), SpeechRequest{Model: "thorsten", Input: "Hallo.", Voice: "vivian", Format: "pcm"})
	if err != nil || ans.Model != "thorsten" || ans.Voice != "thorsten" {
		t.Fatalf("genannt: %v %+v", err, ans)
	}
	if _, err := o.Speech(context.Background(), SpeechRequest{Model: "gibtsnicht", Input: "x"}); !errors.Is(err, ErrUnknownSpeechModel) ||
		!strings.Contains(err.Error(), "qwen3-tts, thorsten") {
		t.Fatalf("unbekannt: %v", err)
	}
}

// TestSpeechFailoverWithinModel: Fällt ein Anbieter aus, übernimmt ein
// anderer desselben Modells; ein anderes Modell spricht nie einen Teil.
func TestSpeechFailoverWithinModel(t *testing.T) {
	qwenA := speechAgent("a", "qwen3-tts", true, true, "vivian")
	qwenB := speechAgent("b", "qwen3-tts", false, true, "vivian")
	piper := speechAgent("piper", "thorsten", false, true, "thorsten")
	ex := newSpeechExec()
	ex.fail["a/qwen3-tts"] = true
	o := &Orchestrator{Dir: staticDir{qwenA, qwenB, piper}, Exec: ex}
	text := strings.Repeat("Ein Satz, der lang genug ist, um mehrere Teile zu ergeben. ", 25)
	ans, err := o.Speech(context.Background(), SpeechRequest{Input: text, Format: "pcm"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(ans.Audio.Data), "piper") || ex.n("piper/thorsten") != 0 || ex.n("b/qwen3-tts") < ans.Parts {
		t.Fatalf("ausweichen: %d teile, b %d, piper %d", ans.Parts, ex.n("b/qwen3-tts"), ex.n("piper/thorsten"))
	}
	// Fallen alle Anbieter des Modells aus, scheitert die Anfrage.
	ex = newSpeechExec()
	ex.fail["a/qwen3-tts"], ex.fail["b/qwen3-tts"] = true, true
	o.Exec = ex
	if _, err := o.Speech(context.Background(), SpeechRequest{Input: "Hallo.", Format: "pcm"}); !errors.Is(err, ErrSpeechUnavailable) ||
		!strings.Contains(err.Error(), "ausgefallen") || ex.n("piper/thorsten") != 0 {
		t.Fatalf("alle ausgefallen: %v, piper %d", err, ex.n("piper/thorsten"))
	}
}

// TestSpeechPrivacy: Sprachausgabe wie Chat-Text; reduced zählt als
// trusted, weil Platzhalter vorgelesen würden (spec/speech.md § 5).
func TestSpeechPrivacy(t *testing.T) {
	stranger := speechAgent("fremd", "qwen3-tts", false, false, "vivian")
	ex := newSpeechExec()
	var found []string
	o := &Orchestrator{Dir: staticDir{stranger}, Exec: ex, Discover: func(_ context.Context, skill string) { found = append(found, skill) }}
	for _, p := range []protocol.PrivacyClass{"", protocol.PrivacyReduced, protocol.PrivacyTrusted} {
		if _, err := o.Speech(context.Background(), SpeechRequest{Input: "Hallo.", Privacy: p}); !errors.Is(err, ErrNoAgent) {
			t.Fatalf("%q an fremde: %v", p, err)
		}
	}
	if _, err := o.Speech(context.Background(), SpeechRequest{Input: "Hallo.", Privacy: protocol.PrivacyPublic}); err != nil {
		t.Fatalf("public: %v", err)
	}
	if len(found) != 1 || found[0] != SkillSpeech || len(ex.privacy) != 1 || ex.privacy[0] != protocol.PrivacyPublic {
		t.Fatalf("suche %v, klassen %v", found, ex.privacy)
	}
	if _, err := o.Speech(context.Background(), SpeechRequest{Input: "x", Privacy: "geheim"}); !errors.Is(err, ErrSpeechInput) {
		t.Fatalf("unbekannte klasse: %v", err)
	}
}

// TestSpeechAgentsGetNoChat: Ein reiner Sprachagent bekommt keine Chat-Aufträge.
func TestSpeechAgentsGetNoChat(t *testing.T) {
	ex := newSpeechExec()
	o := &Orchestrator{Dir: staticDir{speechAgent("tts", "qwen3-tts", true, true, "vivian"), {ID: "ollama/chat", Local: true, Skills: []string{"general"}}}, Exec: ex}
	if _, err := o.Run(context.Background(), Request{Pattern: PatternSingle, Privacy: protocol.PrivacyTrusted,
		Messages: []protocol.ChatMessage{{Role: "user", Content: "Hallo"}}}); err != nil {
		t.Fatal(err)
	}
	if ex.n("tts/qwen3-tts") != 0 || ex.n("ollama/chat") != 1 {
		t.Fatalf("chat an sprachagent: %v", ex.calls)
	}
}
