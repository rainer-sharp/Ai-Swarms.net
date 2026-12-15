// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package backend

import (
	"context"
	"fmt"
	"net/http"
)

// Rerank bewertet Dokumente zu einer Frage mit einem Reranking-Modell
// (<url>/rerank im Format von llama.cpp, vLLM und Infinity,
// spec/retrieval.md § 8.1). Zurück kommt ein Wert je Dokument in dessen
// Reihenfolge und die Tokens, wenn der Server sie meldet.
func (c *Client) Rerank(ctx context.Context, model, query string, docs []string) ([]float64, int, error) {
	body := map[string]any{"model": model, "query": query, "documents": docs, "top_n": len(docs)}
	var out struct {
		Results []struct {
			Index int      `json:"index"`
			Score *float64 `json:"relevance_score"`
		} `json:"results"`
		Usage struct {
			PromptTokens int `json:"prompt_tokens"`
		} `json:"usage"`
	}
	if err := c.do(ctx, http.MethodPost, "/rerank", body, &out); err != nil {
		return nil, 0, err
	}
	if len(out.Results) != len(docs) {
		return nil, 0, fmt.Errorf("rerank: %d werte für %d dokumente", len(out.Results), len(docs))
	}
	scores := make([]float64, len(docs))
	seen := make([]bool, len(docs))
	for _, r := range out.Results {
		if r.Index < 0 || r.Index >= len(docs) || seen[r.Index] || r.Score == nil {
			return nil, 0, fmt.Errorf("rerank: ungültiger index %d", r.Index)
		}
		seen[r.Index] = true
		scores[r.Index] = *r.Score
	}
	return scores, out.Usage.PromptTokens, nil
}
