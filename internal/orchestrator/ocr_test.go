// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

// ocrExec: Text einer Seite = "text " + Bilddaten. fail lässt Anbieter
// scheitern, gone macht sie unerreichbar, loop lässt eine Seite (nach
// Inhalt) bei allen an der Token-Grenze abbrechen. Chat-Aufträge antworten
// mit dem Text der letzten Nachricht und merken sich, was ankam.
type ocrExec struct {
	mu    sync.Mutex
	calls map[string]int
	pages map[string][]string // gelesene Seiten je Anbieter
	fail  map[string]bool
	gone  map[string]bool
	loop  map[string]bool
	chat  []protocol.ChatMessage // letzte Nachricht jedes Chat-Auftrags
}

func newOCRExec() *ocrExec {
	return &ocrExec{calls: map[string]int{}, pages: map[string][]string{}, fail: map[string]bool{}, gone: map[string]bool{}, loop: map[string]bool{}}
}

func (e *ocrExec) Execute(_ context.Context, a Agent, t Task) (protocol.Result, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.calls[a.ID]++
	if t.OCR == nil {
		last := t.Messages[len(t.Messages)-1]
		e.chat = append(e.chat, last)
		return protocol.Result{Result: protocol.ResultBody{Status: protocol.StatusOK, Content: "antwort: " + last.Content}}, nil
	}
	switch {
	case e.fail[a.ID]:
		return protocol.Result{}, fmt.Errorf("%s ausgefallen", a.ID)
	case e.gone[a.ID]:
		return protocol.Result{}, fmt.Errorf("%s: %w", a.ID, ErrUnavailable)
	case e.loop[string(t.OCR.Data)]:
		return protocol.Result{}, fmt.Errorf("anbieter brach ab: %w", protocol.ErrTokenLimit)
	case t.Limits.MaxTokens != protocol.OCRMaxTokens || t.Limits.PrivacyClass == protocol.PrivacyPublic:
		return protocol.Result{}, fmt.Errorf("grenzen %+v", t.Limits)
	}
	e.pages[a.ID] = append(e.pages[a.ID], string(t.OCR.Data))
	text := ""
	if string(t.OCR.Data) != "leer" {
		text = "text " + string(t.OCR.Data)
	}
	return protocol.Result{Result: protocol.ResultBody{Status: protocol.StatusOK, Content: text},
		Usage: protocol.Usage{PromptTokens: 100, CompletionTokens: 10}}, nil
}

// n: Aufrufe eines Anbieters; auch nach dem Ende laufen zweite Kopien noch nach.
func (e *ocrExec) n(id string) int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.calls[id]
}

func ocrAgent(id string, local, trusted bool) Agent {
	return Agent{ID: "ollama/" + id, PeerID: "p-" + id, Local: local, Trusted: trusted, Skills: []string{SkillOCR},
		Vision: true, OCR: true, Slots: 2}
}

func pagesOf(names ...string) []protocol.Image {
	out := make([]protocol.Image, len(names))
	for i, n := range names {
		out[i] = protocol.Image{MIME: "image/png", Data: []byte(n)}
	}
	return out
}

func TestOCRPagesAndFailover(t *testing.T) {
	dir := staticDir{
		{ID: "ollama/chat", Local: true, Skills: []string{"general"}},
		ocrAgent("glm-ocr", true, true),
		ocrAgent("deepseek-ocr", false, true),
		ocrAgent("fremd-ocr", false, false),
		// vision.ocr nur als freies Tag eines älteren Knotens: bekommt nichts
		{ID: "ollama/alt", PeerID: "p-alt", Trusted: true, Skills: []string{SkillOCR}, Vision: true},
	}
	ex := newOCRExec()
	ex.fail["ollama/glm-ocr"] = true
	o := &Orchestrator{Dir: dir, Exec: ex}
	ans, err := o.OCR(context.Background(), OCRRequest{Model: "mistral-ocr-latest", Pages: pagesOf("a", "b", "c", "d", "leer")})
	if err != nil {
		t.Fatal(err)
	}
	for i, want := range []string{"text a", "text b", "text c", "text d", ""} {
		if p := ans.Pages[i]; p.Index != i || p.Text != want || p.Error != "" {
			t.Fatalf("seite %d: %+v", i, p)
		}
	}
	// Ausweichen auf ein anderes OCR-Modell, nie an Fremde, nie an Chat oder alte Knoten.
	if ex.n("ollama/deepseek-ocr") < 5 || ex.n("ollama/fremd-ocr")+ex.n("ollama/chat")+ex.n("ollama/alt") != 0 {
		t.Fatalf("aufrufe chat %d", ex.n("ollama/chat"))
	}
	if ans.Model != "swarmainet" || ans.PromptTokens != 500 || ans.CompletionTokens != 50 {
		t.Fatalf("antwort %+v", ans)
	}
	// Ein genanntes Modell: nur dieses, kein Ausweichen auf ein anderes.
	ex = newOCRExec()
	o.Exec = ex
	ex.fail["ollama/glm-ocr"] = true
	if _, err := o.OCR(context.Background(), OCRRequest{Model: "glm-ocr", Pages: pagesOf("a")}); err == nil || ex.n("ollama/deepseek-ocr") != 0 {
		t.Fatalf("genanntes modell: %v", err)
	}
	if _, err := o.OCR(context.Background(), OCRRequest{Model: "gibtsnicht", Pages: pagesOf("a")}); !errors.Is(err, ErrUnknownOCRModel) ||
		!strings.Contains(err.Error(), "deepseek-ocr, glm-ocr") {
		t.Fatalf("unbekanntes modell: %v", err)
	}
	// Nicht erreichbar: sofort zum nächsten, ohne zu warten.
	ex = newOCRExec()
	o.Exec = ex
	ex.gone["ollama/glm-ocr"] = true
	if _, err := o.OCR(context.Background(), OCRRequest{Pages: pagesOf("a", "b")}); err != nil || ex.n("ollama/deepseek-ocr") < 2 {
		t.Fatalf("nicht erreichbar: %v", err)
	}
	// Fallen alle aus, scheitert die Anfrage.
	ex.fail["ollama/glm-ocr"], ex.fail["ollama/deepseek-ocr"] = true, true
	if _, err := o.OCR(context.Background(), OCRRequest{Pages: pagesOf("a")}); err == nil {
		t.Fatal("anfrage trotz ausfall aller anbieter gelungen")
	}
}

func TestOCRPageCutOff(t *testing.T) {
	dir := staticDir{ocrAgent("glm-ocr", true, true), ocrAgent("deepseek-ocr", false, true)}
	ex := newOCRExec()
	ex.loop["schleife"] = true
	o := &Orchestrator{Dir: dir, Exec: ex}
	ans, err := o.OCR(context.Background(), OCRRequest{Pages: pagesOf("a", "schleife", "c")})
	if err != nil {
		t.Fatal(err)
	}
	// Die Seite ging an beide, kommt leer mit Grund; der Rest ist da, kein
	// Anbieter gilt als ausgefallen. Eine zweite Kopie einer Seite ist erlaubt.
	if p := ans.Pages[1]; p.Text != "" || !strings.Contains(p.Error, "grenze") || ans.Failed != 1 {
		t.Fatalf("seite 1: %+v, ohne text %d", p, ans.Failed)
	}
	if ans.Pages[0].Text != "text a" || ans.Pages[2].Text != "text c" {
		t.Fatalf("seiten %+v", ans.Pages)
	}
	if n := ex.n("ollama/glm-ocr") + ex.n("ollama/deepseek-ocr"); n < 4 {
		t.Fatalf("%d aufrufe", n)
	}
	// Mit nur einem Anbieter genauso.
	o.Dir = staticDir{ocrAgent("glm-ocr", true, true)}
	ans, err = o.OCR(context.Background(), OCRRequest{Pages: pagesOf("schleife", "b")})
	if err != nil || ans.Failed != 1 || ans.Pages[1].Text != "text b" {
		t.Fatalf("ein anbieter: %v, %+v", err, ans)
	}
}

func TestOCRRequestChecks(t *testing.T) {
	o := &Orchestrator{Dir: staticDir{ocrAgent("glm-ocr", true, true)}, Exec: newOCRExec()}
	many := make([]string, protocol.MaxOCRPages+1)
	for i := range many {
		many[i] = "x"
	}
	cases := []struct {
		req  OCRRequest
		want error
	}{
		{OCRRequest{}, ErrOCRInput},
		{OCRRequest{Pages: pagesOf(many...)}, ErrOCRInput},
		{OCRRequest{Pages: []protocol.Image{{MIME: "image/tiff", Data: []byte("x")}}}, ErrOCRInput},
		{OCRRequest{Pages: []protocol.Image{{MIME: "image/png"}}}, ErrOCRInput},
		{OCRRequest{Pages: pagesOf("a"), Privacy: protocol.PrivacyPublic}, ErrPrivacy},
		{OCRRequest{Pages: pagesOf("a"), Privacy: "geheim"}, ErrOCRInput},
	}
	for i, c := range cases {
		if _, err := o.OCR(context.Background(), c.req); !errors.Is(err, c.want) {
			t.Errorf("fall %d: %v, erwartet %v", i, err, c.want)
		}
	}
	// reduced zählt als trusted: ein vertrauter Anbieter genügt.
	o.Dir = staticDir{ocrAgent("glm-ocr", false, true)}
	if _, err := o.OCR(context.Background(), OCRRequest{Pages: pagesOf("a"), Privacy: protocol.PrivacyReduced}); err != nil {
		t.Fatal(err)
	}
	// Ohne OCR-Agenten: kein Modell erreichbar.
	o.Dir = staticDir{{ID: "ollama/chat", Local: true, Skills: []string{"general"}}}
	if _, err := o.OCR(context.Background(), OCRRequest{Pages: pagesOf("a")}); !errors.Is(err, ErrNoAgent) {
		t.Fatalf("ohne ocr-agenten: %v", err)
	}
}

func TestOCRAgentGetsNoChat(t *testing.T) {
	ex := newOCRExec()
	o := &Orchestrator{Dir: staticDir{ocrAgent("glm-ocr", true, true), {ID: "ollama/chat", Local: true, Skills: []string{"general"}}}, Exec: ex}
	if _, err := o.Run(context.Background(), Request{Messages: []protocol.ChatMessage{{Role: "user", Content: "Hallo"}}, Pattern: PatternSingle,
		Privacy: protocol.PrivacyLocal}); err != nil {
		t.Fatal(err)
	}
	if ex.n("ollama/glm-ocr") != 0 || ex.n("ollama/chat") != 1 {
		t.Fatalf("aufrufe chat %d", ex.n("ollama/chat"))
	}
	// Ein allgemeines Vision-Modell mit vision.ocr bekommt beides.
	both := Agent{ID: "ollama/qwen3-vl", Local: true, Trusted: true, Skills: []string{"general", SkillOCR}, Vision: true, OCR: true}
	o.Dir = staticDir{both}
	if _, err := o.Run(context.Background(), Request{Messages: []protocol.ChatMessage{{Role: "user", Content: "Hallo"}}, Pattern: PatternSingle,
		Privacy: protocol.PrivacyLocal}); err != nil {
		t.Fatal(err)
	}
}

func TestImageOCRInChat(t *testing.T) {
	img := protocol.Image{MIME: "image/png", Data: []byte("rechnung")}
	ask := func(o *Orchestrator, privacy protocol.PrivacyClass) (*Answer, error) {
		return o.Run(context.Background(), Request{Pattern: PatternSingle, Privacy: privacy,
			Messages: []protocol.ChatMessage{{Role: "user", Content: "Wie hoch ist die Summe?", Images: []protocol.Image{img}}}})
	}
	text := Agent{ID: "ollama/text", Local: true, Trusted: true, Skills: []string{"general"}}
	vision := Agent{ID: "ollama/vision", Local: true, Trusted: true, Skills: []string{"general"}, Vision: true}

	// fallback: kein Modell versteht Bilder; das Bild wird durch seinen Text ersetzt.
	ex := newOCRExec()
	o := &Orchestrator{Dir: staticDir{text, ocrAgent("glm-ocr", false, true)}, Exec: ex}
	ans, err := ask(o, protocol.PrivacyTrusted)
	if err != nil {
		t.Fatal(err)
	}
	last := ex.chat[len(ex.chat)-1]
	if len(last.Images) != 0 || !strings.Contains(last.Content, "[Text von Bild 1 (Texterkennung)]\ntext rechnung\n[Ende von Bild 1]") ||
		!strings.HasPrefix(last.Content, "Wie hoch ist die Summe?") {
		t.Fatalf("an das textmodell: %+v", last)
	}
	if !slices.ContainsFunc(ans.Steps, func(s Step) bool { return s.Role == protocol.RoleTool && s.AgentID == "ollama/glm-ocr" }) {
		t.Fatalf("ocr-schritt fehlt: %+v", ans.Steps)
	}
	// Auch bei public bleibt der OCR-Schritt im vertrauten Kreis; ein fremder OCR-Agent liest nicht.
	ex = newOCRExec()
	o = &Orchestrator{Dir: staticDir{text, ocrAgent("fremd-ocr", false, false)}, Exec: ex}
	if _, err := ask(o, protocol.PrivacyPublic); err == nil || ex.n("ollama/fremd-ocr") != 0 {
		t.Fatalf("fremder ocr-agent: %v", err)
	}
	// Ein Modell versteht Bilder: kein OCR-Schritt.
	ex = newOCRExec()
	o = &Orchestrator{Dir: staticDir{vision, ocrAgent("glm-ocr", true, true)}, Exec: ex}
	if _, err := ask(o, protocol.PrivacyLocal); err != nil || ex.n("ollama/glm-ocr") != 0 || len(ex.chat[0].Images) != 1 {
		t.Fatalf("mit vision: %v", err)
	}
	// always: Text zusätzlich zum Bild.
	o.ImageOCR = ImageOCRAlways
	if _, err := ask(o, protocol.PrivacyLocal); err != nil {
		t.Fatal(err)
	}
	if last := ex.chat[len(ex.chat)-1]; len(last.Images) != 1 || !strings.Contains(last.Content, "text rechnung") {
		t.Fatalf("always: %+v", last)
	}
	// always, aber OCR scheitert: weiter mit dem Bild allein, mit Hinweis.
	ex.fail["ollama/glm-ocr"] = true
	ans, err = ask(o, protocol.PrivacyLocal)
	if err != nil || !slices.ContainsFunc(ans.Limitations, func(s string) bool { return strings.Contains(s, "texterkennung") }) {
		t.Fatalf("always mit ausfall: %v, %+v", err, ans)
	}
	// never: wie bisher, ohne Vision-Modell ein Fehler.
	ex = newOCRExec()
	o = &Orchestrator{Dir: staticDir{text, ocrAgent("glm-ocr", true, true)}, Exec: ex, ImageOCR: ImageOCRNever}
	if _, err := ask(o, protocol.PrivacyLocal); !errors.Is(err, ErrNoAgent) || ex.n("ollama/glm-ocr") != 0 {
		t.Fatalf("never: %v", err)
	}
	// Englische Anfrage: englische Markierung.
	o.ImageOCR = ""
	if _, err := o.Run(context.Background(), Request{Pattern: PatternSingle, Privacy: protocol.PrivacyLocal,
		Messages: []protocol.ChatMessage{{Role: "user", Content: "What is the total amount on this invoice?", Images: []protocol.Image{img}}}}); err != nil {
		t.Fatal(err)
	}
	if last := ex.chat[len(ex.chat)-1]; !strings.Contains(last.Content, "[Text of image 1 (OCR)]") {
		t.Fatalf("englisch: %q", last.Content)
	}
}
