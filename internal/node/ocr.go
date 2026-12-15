// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package node

import (
	"context"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/orchestrator"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

// Texterkennung (spec/ocr.md): eigene Anfragen und Status.

// OCR bearbeitet eine eigene OCR-Anfrage mit Freigabeklasse und Frist aus
// der Konfiguration, wenn die Anfrage keine nennt. Ein langes Dokument
// bekommt je weitere Seite 30 s mehr (spec/ocr.md § 3).
func (n *Node) OCR(ctx context.Context, req orchestrator.OCRRequest) (*orchestrator.OCRAnswer, error) {
	if req.Privacy == "" {
		req.Privacy = protocol.PrivacyClass(n.Cfg.Tasks.PrivacyClass)
	}
	if req.Deadline.IsZero() && n.Cfg.Tasks.DeadlineS > 0 {
		extra := time.Duration(max(0, len(req.Pages)-1)) * 30 * time.Second
		req.Deadline = time.Now().Add(time.Duration(n.Cfg.Tasks.DeadlineS)*time.Second + extra)
	}
	start := time.Now()
	ans, err := n.Orch.OCR(ctx, req)
	attrs := []any{"modell", req.Model, "seiten", len(req.Pages), "dauer", time.Since(start).Round(time.Millisecond), "err", err}
	if ans != nil {
		attrs = append(attrs, "ohne_text", ans.Failed, "schritte", len(ans.Steps))
	}
	slog.Info("texterkennung", attrs...)
	return ans, err
}

// OCRModel: ein OCR-Modell in der Statusanzeige.
type OCRModel struct {
	Model     string `json:"model"`
	Providers int    `json:"providers"`
}

func (n *Node) ocrStatus() []OCRModel {
	var out []OCRModel
	for _, a := range n.Agents() {
		if !a.OCR || !slices.Contains(a.Skills, orchestrator.SkillOCR) || !a.Local && !a.Trusted {
			continue
		}
		_, name, _ := strings.Cut(a.ID, "/")
		i := slices.IndexFunc(out, func(m OCRModel) bool { return m.Model == name })
		if i < 0 {
			out = append(out, OCRModel{Model: name})
			i = len(out) - 1
		}
		out[i].Providers++
	}
	return out
}
