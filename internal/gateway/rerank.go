// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/orchestrator"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

// Reranking (POST /v1/rerank) im Format von llama.cpp, vLLM, Infinity und
// dem externen Reranker von Open WebUI (spec/retrieval.md § 8.1). Die
// Anwendung nennt das Modell.

// RerankBackend: Knoten, die Reranking vermitteln.
type RerankBackend interface {
	Rerank(ctx context.Context, req orchestrator.RerankRequest) (*orchestrator.RerankAnswer, error)
}

// maxRerankBody: größte Anfrage; das Gateway teilt sie in Teilaufträge.
const maxRerankBody = 16 << 20

type rerankRequest struct {
	Model           string            `json:"model"`
	Query           string            `json:"query"`
	Documents       []json.RawMessage `json:"documents"`
	TopN            int               `json:"top_n"`
	ReturnDocuments bool              `json:"return_documents"`
}

// rerankDocs: Dokumente als Zeichenketten oder Objekte mit text.
func rerankDocs(raw []json.RawMessage) ([]string, error) {
	if len(raw) == 0 {
		return nil, errors.New("documents: nicht leere liste erwartet")
	}
	out := make([]string, len(raw))
	for i, r := range raw {
		if err := json.Unmarshal(r, &out[i]); err == nil {
			continue
		}
		var obj struct {
			Text *string `json:"text"`
		}
		if err := json.Unmarshal(r, &obj); err != nil || obj.Text == nil {
			return nil, fmt.Errorf("documents[%d]: zeichenkette oder objekt mit text erwartet", i)
		}
		out[i] = *obj.Text
	}
	return out, nil
}

func rerank(b Backend, w http.ResponseWriter, r *http.Request) {
	rb, ok := b.(RerankBackend)
	if !ok {
		writeErr(w, http.StatusNotImplemented, errors.New("reranking nicht verfügbar"))
		return
	}
	var req rerankRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRerankBody)).Decode(&req); err != nil {
		code := http.StatusBadRequest
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			code, err = http.StatusRequestEntityTooLarge, fmt.Errorf("anfrage größer als %d MiB", maxRerankBody>>20)
		}
		writeErr(w, code, err)
		return
	}
	docs, err := rerankDocs(req.Documents)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	ans, err := rb.Rerank(r.Context(), orchestrator.RerankRequest{Model: req.Model, Query: req.Query, Documents: docs, TopN: req.TopN,
		Privacy: protocol.PrivacyClass(r.Header.Get("X-SwarmAiNet-Privacy"))})
	if err != nil {
		code := http.StatusBadGateway
		switch {
		case errors.Is(err, orchestrator.ErrRerankInput), errors.Is(err, orchestrator.ErrPrivacy):
			code = http.StatusBadRequest
		case errors.Is(err, orchestrator.ErrUnknownRerankModel):
			code = http.StatusNotFound
		}
		writeErr(w, code, err)
		return
	}
	results := make([]map[string]any, len(ans.Results))
	for i, res := range ans.Results {
		results[i] = map[string]any{"index": res.Index, "relevance_score": res.Score}
		if req.ReturnDocuments {
			results[i]["document"] = map[string]string{"text": docs[res.Index]}
		}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"object": "list", "model": ans.Model, "results": results,
		"usage":      map[string]int{"prompt_tokens": ans.PromptTokens, "total_tokens": ans.PromptTokens},
		"swarmainet": ans,
	})
}
