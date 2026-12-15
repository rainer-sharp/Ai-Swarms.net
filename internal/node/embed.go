// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package node

import (
	"context"
	"log/slog"
	"slices"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/orchestrator"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

// Embeddings (spec/retrieval.md): eigene Anfragen, Proben und Status.

// Embed bearbeitet eine eigene Embedding-Anfrage mit Freigabeklasse und
// Frist aus der Konfiguration, wenn die Anfrage keine nennt.
func (n *Node) Embed(ctx context.Context, req orchestrator.EmbedRequest) (*orchestrator.EmbedAnswer, error) {
	if req.Privacy == "" {
		req.Privacy = protocol.PrivacyClass(n.Cfg.Tasks.PrivacyClass)
	}
	if req.Deadline.IsZero() && n.Cfg.Tasks.DeadlineS > 0 {
		req.Deadline = time.Now().Add(time.Duration(n.Cfg.Tasks.DeadlineS) * time.Second)
	}
	start := time.Now()
	ans, err := n.Orch.Embed(ctx, req)
	attrs := []any{"modell", req.Model, "texte", len(req.Inputs), "dauer", time.Since(start).Round(time.Millisecond), "err", err}
	if ans != nil {
		attrs = append(attrs, "teile", ans.Chunks, "schritte", len(ans.Steps))
	}
	slog.Info("embeddings", attrs...)
	return ans, err
}

// EmbedModel: ein Embedding-Modell in der Statusanzeige.
type EmbedModel struct {
	Model     string `json:"model"`
	Dims      int    `json:"dims"`
	Providers int    `json:"providers"`
}

func (n *Node) embedStatus() []EmbedModel {
	var out []EmbedModel
	for _, a := range n.Agents() {
		if a.Embed == nil || !a.Local && !a.Trusted {
			continue
		}
		i := slices.IndexFunc(out, func(m EmbedModel) bool { return m.Model == a.Embed.Model && m.Dims == a.Embed.Dims })
		if i < 0 {
			out = append(out, EmbedModel{Model: a.Embed.Model, Dims: a.Embed.Dims})
			i = len(out) - 1
		}
		out[i].Providers++
	}
	return out
}
