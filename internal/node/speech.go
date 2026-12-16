// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package node

import (
	"context"
	"log/slog"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/orchestrator"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

// Sprachausgabe (spec/speech.md): eigene Anfragen und Status.

// Speech bearbeitet eine eigene Sprachanfrage mit Freigabeklasse und Frist
// aus der Konfiguration, wenn die Anfrage keine nennt. Ein langer Text
// bekommt je weiteren Teil 30 s mehr (spec/speech.md § 3).
func (n *Node) Speech(ctx context.Context, req orchestrator.SpeechRequest) (*orchestrator.SpeechAnswer, error) {
	if req.Privacy == "" {
		req.Privacy = protocol.PrivacyClass(n.Cfg.Tasks.PrivacyClass)
	}
	if req.Deadline.IsZero() && n.Cfg.Tasks.DeadlineS > 0 {
		extra := time.Duration(max(0, orchestrator.SpeechParts(req.Input)-1)) * 30 * time.Second
		req.Deadline = time.Now().Add(time.Duration(n.Cfg.Tasks.DeadlineS)*time.Second + extra)
	}
	start := time.Now()
	ans, err := n.Orch.Speech(ctx, req)
	attrs := []any{"zeichen", len([]rune(req.Input)), "dauer", time.Since(start).Round(time.Millisecond), "err", err}
	if ans != nil {
		attrs = append(attrs, "modell", ans.Model, "stimme", ans.Voice, "teile", ans.Parts, "bytes", len(ans.Audio.Data), "schritte", len(ans.Steps))
	}
	slog.Info("sprachausgabe", attrs...)
	return ans, err
}

// speechStatus: Sprachmodelle eigener und vertrauter Knoten (spec/speech.md § 6).
func (n *Node) speechStatus() []orchestrator.SpeechModel {
	return n.Orch.SpeechModels(protocol.PrivacyTrusted)
}
