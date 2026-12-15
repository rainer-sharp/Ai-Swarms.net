// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package backend

import (
	"context"
	"fmt"
	"net/http"
)

// Embed verwandelt Texte mit einem Embedding-Modell in Vektoren
// (OpenAI-API /embeddings), in der Reihenfolge der Eingabe. dims > 0 kürzt
// die Vektoren, wenn der Server es kann. Zurück kommen auch die Tokens.
func (c *Client) Embed(ctx context.Context, model string, inputs []string, dims int) ([][]float32, int, error) {
	body := map[string]any{"model": model, "input": inputs, "encoding_format": "float"}
	if dims > 0 {
		body["dimensions"] = dims
	}
	var out struct {
		Data []struct {
			Index     int       `json:"index"`
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
		Usage struct {
			PromptTokens int `json:"prompt_tokens"`
		} `json:"usage"`
	}
	if err := c.do(ctx, http.MethodPost, "/embeddings", body, &out); err != nil {
		return nil, 0, err
	}
	if len(out.Data) != len(inputs) {
		return nil, 0, fmt.Errorf("embeddings: %d vektoren für %d texte", len(out.Data), len(inputs))
	}
	vecs := make([][]float32, len(inputs))
	for _, d := range out.Data {
		if d.Index < 0 || d.Index >= len(vecs) || vecs[d.Index] != nil || len(d.Embedding) == 0 {
			return nil, 0, fmt.Errorf("embeddings: ungültiger index %d", d.Index)
		}
		vecs[d.Index] = d.Embedding
	}
	return vecs, out.Usage.PromptTokens, nil
}
