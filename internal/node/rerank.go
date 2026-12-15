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

// Reranking (spec/retrieval.md § 8): eigene Anfragen und Status.

// Rerank bearbeitet eine eigene Reranking-Anfrage mit Freigabeklasse und
// Frist aus der Konfiguration, wenn die Anfrage keine nennt.
func (n *Node) Rerank(ctx context.Context, req orchestrator.RerankRequest) (*orchestrator.RerankAnswer, error) {
	if req.Privacy == "" {
		req.Privacy = protocol.PrivacyClass(n.Cfg.Tasks.PrivacyClass)
	}
	if req.Deadline.IsZero() && n.Cfg.Tasks.DeadlineS > 0 {
		req.Deadline = time.Now().Add(time.Duration(n.Cfg.Tasks.DeadlineS) * time.Second)
	}
	start := time.Now()
	ans, err := n.Orch.Rerank(ctx, req)
	attrs := []any{"modell", req.Model, "dokumente", len(req.Documents), "dauer", time.Since(start).Round(time.Millisecond), "err", err}
	if ans != nil {
		attrs = append(attrs, "teile", ans.Parts, "schritte", len(ans.Steps))
	}
	slog.Info("reranking", attrs...)
	return ans, err
}

// RerankModel: ein Reranking-Modell in der Statusanzeige.
type RerankModel struct {
	Model     string `json:"model"`
	Providers int    `json:"providers"`
}

func (n *Node) rerankStatus() []RerankModel {
	var out []RerankModel
	for _, a := range n.Agents() {
		if a.Rerank == nil || !a.Local && !a.Trusted {
			continue
		}
		i := slices.IndexFunc(out, func(m RerankModel) bool { return m.Model == a.Rerank.Model })
		if i < 0 {
			out = append(out, RerankModel{Model: a.Rerank.Model})
			i = len(out) - 1
		}
		out[i].Providers++
	}
	return out
}
