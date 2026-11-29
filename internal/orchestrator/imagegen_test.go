// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package orchestrator

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

// imageExec: Bildmodell liefert ein Bild; Sprachmodelle Text.
func imageExec() *fakeExec {
	return &fakeExec{fn: map[string]func(Task) (string, error){
		"painter": func(t Task) (string, error) {
			if t.ImageGen == nil {
				return "", errors.New("chat an das bildmodell")
			}
			return "1 bild", nil
		},
		"llama": func(t Task) (string, error) {
			if t.ImageGen != nil {
				return "", errors.New("bildauftrag an ein sprachmodell")
			}
			return "text", nil
		},
	}}
}

// imageResultExec ergänzt das Bild im Ergebnis (fakeExec liefert nur Text).
type imageResultExec struct{ *fakeExec }

func (e imageResultExec) Execute(ctx context.Context, a Agent, t Task) (protocol.Result, error) {
	res, err := e.fakeExec.Execute(ctx, a, t)
	if err == nil && t.ImageGen != nil {
		res.Result.Images = []protocol.Image{{MIME: "image/png", Data: []byte("png")}}
	}
	return res, err
}

// TestImageGeneration: Bildaufträge gehen nur an Agenten mit
// image.generate, Chat nie an sie; reduced gilt wie trusted.
func TestImageGeneration(t *testing.T) {
	dir := staticDir{
		{ID: "painter", Local: true, Family: "z-image", Skills: []string{SkillImageGen}},
		{ID: "llama", Local: true, Family: "llama", Strength: 9, Skills: []string{"general"}},
	}
	ex := imageExec()
	o := &Orchestrator{Dir: dir, Exec: imageResultExec{ex}}
	ans, err := o.Run(context.Background(), Request{ImageGen: &protocol.ImageRequest{Prompt: "ein rotes Fahrrad"}, Privacy: protocol.PrivacyReduced})
	if err != nil || len(ans.Images) != 1 || ans.Skill != SkillImageGen || ans.Pattern != PatternSingle {
		t.Fatalf("%v %+v", err, ans)
	}
	if strings.Join(ex.calls, ",") != "specialist:painter" {
		t.Fatalf("ablauf: %v", ex.calls)
	}
	// Chat: nie an das Bildmodell, auch nicht als Rückfall.
	ex.calls = nil
	if _, err := o.Run(context.Background(), Request{Messages: []protocol.ChatMessage{{Role: "user", Content: "Hallo"}},
		Pattern: PatternSingle, Privacy: protocol.PrivacyTrusted}); err != nil || strings.Join(ex.calls, ",") != "specialist:llama" {
		t.Fatalf("chat: %v %v", err, ex.calls)
	}
	// Ohne Bildmodell: klare Meldung, kein Versuch bei Sprachmodellen.
	ex.calls = nil
	o.Dir = staticDir{dir[1]}
	_, err = o.Run(context.Background(), Request{ImageGen: &protocol.ImageRequest{Prompt: "x"}, Privacy: protocol.PrivacyTrusted})
	if !errors.Is(err, ErrNoAgent) || !strings.Contains(err.Error(), SkillImageGen) || len(ex.calls) != 0 {
		t.Fatalf("ohne bildmodell: %v %v", err, ex.calls)
	}
	// Ungültige Aufträge.
	for _, g := range []protocol.ImageRequest{{Prompt: " "}, {Prompt: "x", N: 9}, {Prompt: "x", Size: "groß"}} {
		if _, err := o.Run(context.Background(), Request{ImageGen: &g, Privacy: protocol.PrivacyTrusted}); err == nil {
			t.Errorf("%+v angenommen", g)
		}
	}
}
