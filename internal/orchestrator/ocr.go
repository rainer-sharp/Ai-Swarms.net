// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package orchestrator

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

// Texterkennung über den Schwarm (spec/ocr.md): Jede Seite ist ein eigener
// Teilauftrag mit einem Bild. Anders als bei Embeddings braucht es kein
// festes Modell, das Ergebnis ist Text: Fällt ein Anbieter aus, darf jedes
// andere OCR-Modell die Seite lesen, wenn die Anfrage keins nennt.

// SkillOCR: Fähigkeit von OCR-Modellen.
const SkillOCR = "vision.ocr"

var (
	// ErrOCRInput: Die Anfrage selbst ist ungültig (Gateway: 400).
	ErrOCRInput = errors.New("ungültige ocr-anfrage")
	// ErrUnknownOCRModel: Kein OCR-Agent trägt den Namen (Gateway: 404).
	ErrUnknownOCRModel = errors.New("ocr-modell unbekannt")
)

type OCRRequest struct {
	// Model: Name eines OCR-Modells; leer, swarmainet oder mistral-ocr…:
	// der Schwarm wählt (spec/ocr.md § 1.3).
	Model string
	// Pages: je Seite ein Bild, in Seitenreihenfolge.
	Pages    []protocol.Image
	Privacy  protocol.PrivacyClass
	Deadline time.Time
}

// OCRPage: der Text einer Seite; Error, wenn sie bei keinem Agenten gelang.
type OCRPage struct {
	Index int
	Text  string
	Error string
}

type OCRAnswer struct {
	TaskID string `json:"task_id"`
	Model  string `json:"model"`
	// Pages: in Seitenreihenfolge.
	Pages            []OCRPage `json:"-"`
	Failed           int       `json:"failed_pages,omitempty"`
	PromptTokens     int       `json:"prompt_tokens"`
	CompletionTokens int       `json:"completion_tokens"`
	Steps            []Step    `json:"steps"`
}

// ocrModelName: Modellname eines Agenten (Agent-ID ohne Backend-Namen).
func ocrModelName(a Agent) string {
	_, m, ok := strings.Cut(a.ID, "/")
	if !ok {
		return a.ID
	}
	return m
}

// ocrAuto: Der Name lässt den Schwarm wählen. Open WebUI schickt bei der
// Engine Mistral OCR immer mistral-ocr-latest.
func ocrAuto(name string) bool {
	return name == "" || name == "swarmainet" || strings.HasPrefix(name, "swarmainet/") || strings.HasPrefix(name, "mistral-ocr")
}

// ocrPrivacy: OCR höchstens trusted (spec/ocr.md § 5); local bleibt local.
func ocrPrivacy(p protocol.PrivacyClass) protocol.PrivacyClass {
	if p == protocol.PrivacyLocal {
		return p
	}
	return protocol.PrivacyTrusted
}

func (o *Orchestrator) ocrAgents(privacy protocol.PrivacyClass) []Agent {
	var out []Agent
	for _, a := range o.Dir.Agents() {
		if a.OCR && slices.Contains(a.Skills, SkillOCR) && allowed(a, privacy) {
			out = append(out, a)
		}
	}
	slices.SortStableFunc(out, func(a, b Agent) int {
		switch {
		case a.Local == b.Local:
			return 0
		case a.Local:
			return -1
		}
		return 1
	})
	return out
}

// OCRModels: OCR-Modelle, die für privacy in Frage kommen, je Name mit der
// Zahl seiner Anbieter.
func (o *Orchestrator) OCRModels(privacy protocol.PrivacyClass) map[string]int {
	out := map[string]int{}
	for _, a := range o.ocrAgents(privacy) {
		out[ocrModelName(a)]++
	}
	return out
}

// OCR liest den Text jeder Seite. Eine Seite, die bei keinem Agenten
// gelingt, weil die Ausgabe an der Grenze abbricht, kommt leer mit Grund
// zurück; fällt dagegen jeder Anbieter aus, scheitert die ganze Anfrage.
func (o *Orchestrator) OCR(ctx context.Context, req OCRRequest) (*OCRAnswer, error) {
	switch {
	case len(req.Pages) == 0:
		return nil, fmt.Errorf("%w: keine seite", ErrOCRInput)
	case len(req.Pages) > protocol.MaxOCRPages:
		return nil, fmt.Errorf("%w: %d seiten, höchstens %d", ErrOCRInput, len(req.Pages), protocol.MaxOCRPages)
	}
	for i, p := range req.Pages {
		if len(p.Data) == 0 || len(p.Data) > protocol.MaxImageBytes || !slices.Contains(protocol.ImageMIME, p.MIME) {
			return nil, fmt.Errorf("%w: seite %d leer, größer als %d bytes oder kein png, jpeg, webp, gif", ErrOCRInput, i, protocol.MaxImageBytes)
		}
	}
	privacy, err := retrievalPrivacy(req.Privacy, "ocr", ErrOCRInput)
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(req.Model)
	auto := ocrAuto(name)
	var cands []Agent
	for _, a := range o.ocrAgents(privacy) {
		if auto || ocrModelName(a) == name {
			cands = append(cands, a)
		}
	}
	if len(cands) == 0 {
		names := slices.Sorted(func(yield func(string) bool) {
			for n := range o.OCRModels(privacy) {
				if !yield(n) {
					return
				}
			}
		})
		if auto {
			return nil, fmt.Errorf("%w: kein ocr-modell erreichbar (in der modellkonfiguration skills: [%s])", ErrNoAgent, SkillOCR)
		}
		return nil, fmt.Errorf("%w: %s; verfügbar: %s", ErrUnknownOCRModel, name, strings.Join(names, ", "))
	}
	ans := &OCRAnswer{TaskID: newID(), Model: name, Pages: make([]OCRPage, len(req.Pages))}
	if auto {
		ans.Model = "swarmainet"
	}
	for i := range ans.Pages {
		ans.Pages[i].Index = i
	}
	cctx, cancel := context.WithCancel(ctx)
	defer cancel()
	if !req.Deadline.IsZero() {
		cctx, cancel = context.WithDeadline(cctx, req.Deadline)
		defer cancel()
	}
	sizes := make([]int, len(req.Pages))
	for i := range sizes {
		sizes[i] = 1
	}
	steps, first := o.dispatchParts(cctx, &o.ocrs, cands, sizes, true,
		func(ctx context.Context, i int, a Agent) (func(), []Step, error) {
			text, u, st, err := o.ocrPage(ctx, ans.TaskID, privacy, req.Deadline, req.Pages[i], a)
			if errors.Is(err, protocol.ErrTokenLimit) && ctx.Err() == nil {
				// Liegt es an der Seite? Einmal bei einem anderen Agenten.
				if j := slices.IndexFunc(cands, func(b Agent) bool { return b.key() != a.key() }); j >= 0 {
					var st2 []Step
					text, u, st2, err = o.ocrPage(ctx, ans.TaskID, privacy, req.Deadline, req.Pages[i], cands[j])
					st = append(st, st2...)
				}
				if err != nil && ctx.Err() == nil {
					slog.Info("ocr: seite ohne text", "seite", i, "err", err)
					cause := "ausgabe an der grenze von " + fmt.Sprint(protocol.OCRMaxTokens) + " tokens abgebrochen: " + err.Error()
					return func() { ans.Pages[i].Error = cause; ans.Failed++ }, st, nil
				}
			}
			if err != nil {
				return nil, st, err
			}
			return func() {
				ans.Pages[i].Text = text
				ans.PromptTokens += u.PromptTokens
				ans.CompletionTokens += u.CompletionTokens
			}, st, nil
		})
	for _, st := range steps {
		ans.Steps = append(ans.Steps, st...)
	}
	if first != nil {
		return ans, first
	}
	return ans, nil
}

// ocrPage lässt eine Seite von genau einem Agenten lesen.
func (o *Orchestrator) ocrPage(ctx context.Context, taskID string, privacy protocol.PrivacyClass, deadline time.Time, img protocol.Image, a Agent) (string, protocol.Usage, []Step, error) {
	r := &run{o: o, taskID: taskID, budget: &budget{}, part: true, req: Request{Privacy: privacy, Skill: SkillOCR, OCR: &img,
		Limits: protocol.Limits{PrivacyClass: privacy, Deadline: deadline, MaxTokens: protocol.OCRMaxTokens}}}
	r.ans = &Answer{TaskID: taskID, Skill: SkillOCR, Pattern: PatternSingle}
	res, _, err := r.exec(ctx, protocol.RoleTool, []Agent{a}, asIs, "", out{})
	if err != nil {
		return "", protocol.Usage{}, r.ans.Steps, err
	}
	return res.Result.Content, res.Usage, r.ans.Steps, nil
}

// Bilder einer Chat-Anfrage als Text (spec/ocr.md § 4).
const (
	ImageOCRFallback = "fallback"
	ImageOCRAlways   = "always"
	ImageOCRNever    = "never"
)

// imageOCR liest bei Bedarf die Bilder einer Chat-Anfrage vorab. Mit
// fallback nur, wenn kein Agent, der die Anfrage nehmen darf, Bilder
// versteht; die Bilder werden dann durch ihren Text ersetzt. Mit always
// kommt der Text zusätzlich zu den Bildern in die Anfrage. Der OCR-Schritt
// bleibt im vertrauten Kreis, auch wenn die Anfrage public ist.
func (o *Orchestrator) imageOCR(ctx context.Context, req Request) (Request, *OCRAnswer, error) {
	mode := cmp.Or(o.ImageOCR, ImageOCRFallback)
	if mode == ImageOCRNever || !hasImages(req.Messages) || req.Audio != nil || req.ImageGen != nil {
		return req, nil, nil
	}
	privacy := ocrPrivacy(req.Privacy)
	if len(o.ocrAgents(privacy)) == 0 {
		return req, nil, nil
	}
	replace := false
	if mode != ImageOCRAlways {
		vision := slices.ContainsFunc(o.Dir.Agents(), func(a Agent) bool {
			return a.Vision && !audioOnly(a) && allowed(a, req.Privacy) && (len(req.Agents) == 0 || slices.Contains(req.Agents, a.ID))
		})
		if vision {
			return req, nil, nil
		}
		replace = true
	}
	var pages []protocol.Image
	for _, m := range req.Messages {
		pages = append(pages, m.Images...)
	}
	ans, err := o.OCR(ctx, OCRRequest{Pages: pages, Privacy: privacy, Deadline: req.Limits.Deadline})
	if err != nil {
		return req, ans, err
	}
	en := English(req.Messages)
	msgs := slices.Clone(req.Messages)
	k := 0
	for i, m := range msgs {
		if len(m.Images) == 0 {
			continue
		}
		var b strings.Builder
		b.WriteString(m.Content)
		for range m.Images {
			if k < len(ans.Pages) {
				b.WriteString(imageTextBlock(k+1, ans.Pages[k], en))
			}
			k++
		}
		msgs[i].Content = b.String()
		if replace {
			msgs[i].Images = nil
		}
	}
	req.Messages = msgs
	return req, ans, nil
}

// imageTextBlock: der erkannte Text eines Bilds in der Anfrage.
func imageTextBlock(n int, p OCRPage, en bool) string {
	head, empty, end := "Text von Bild %d (Texterkennung)", "(kein Text erkannt)", "Ende von Bild %d"
	if en {
		head, empty, end = "Text of image %d (OCR)", "(no text recognised)", "End of image %d"
	}
	text := strings.TrimSpace(p.Text)
	if text == "" {
		text = empty
	}
	return "\n\n[" + fmt.Sprintf(head, n) + "]\n" + text + "\n[" + fmt.Sprintf(end, n) + "]"
}
