// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package gateway

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/orchestrator"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

// Embeddings (POST /v1/embeddings) im Format der OpenAI-API
// (spec/retrieval.md § 2). Die Anwendung nennt das Modell; der Schwarm
// wählt es nicht selbst, sonst passten spätere Vektoren nicht zum Index.

// EmbedBackend: Knoten, die Embeddings vermitteln.
type EmbedBackend interface {
	Embed(ctx context.Context, req orchestrator.EmbedRequest) (*orchestrator.EmbedAnswer, error)
}

// maxEmbedBody: größte Anfrage; das Gateway teilt sie in Teilaufträge.
const maxEmbedBody = 64 << 20

type embedRequest struct {
	Input          json.RawMessage `json:"input"`
	Model          string          `json:"model"`
	EncodingFormat string          `json:"encoding_format"`
	Dimensions     int             `json:"dimensions"`
}

// embedInputs: input als Zeichenkette oder Liste von Zeichenketten;
// Token-Listen werden nicht unterstützt.
func embedInputs(raw json.RawMessage) ([]string, error) {
	var one string
	if err := json.Unmarshal(raw, &one); err == nil {
		return []string{one}, nil
	}
	var many []string
	if err := json.Unmarshal(raw, &many); err == nil && len(many) > 0 {
		return many, nil
	}
	return nil, errors.New("input: zeichenkette oder nicht leere liste von zeichenketten erwartet; token-listen werden nicht unterstützt")
}

func embeddings(b Backend, w http.ResponseWriter, r *http.Request) {
	eb, ok := b.(EmbedBackend)
	if !ok {
		writeErr(w, http.StatusNotImplemented, errors.New("embeddings nicht verfügbar"))
		return
	}
	var req embedRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxEmbedBody)).Decode(&req); err != nil {
		code := http.StatusBadRequest
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			code, err = http.StatusRequestEntityTooLarge, fmt.Errorf("anfrage größer als %d MiB; bitte in kleineren stapeln senden", maxEmbedBody>>20)
		}
		writeErr(w, code, err)
		return
	}
	inputs, err := embedInputs(req.Input)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if req.EncodingFormat != "" && req.EncodingFormat != "float" && req.EncodingFormat != "base64" {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("encoding_format %q: erlaubt sind float und base64", req.EncodingFormat))
		return
	}
	ans, err := eb.Embed(r.Context(), orchestrator.EmbedRequest{Model: req.Model, Inputs: inputs, Dimensions: req.Dimensions,
		Privacy: protocol.PrivacyClass(r.Header.Get("X-SwarmAiNet-Privacy"))})
	if err != nil {
		code := http.StatusBadGateway
		switch {
		case errors.Is(err, orchestrator.ErrEmbedInput), errors.Is(err, orchestrator.ErrPrivacy):
			code = http.StatusBadRequest
		case errors.Is(err, orchestrator.ErrUnknownEmbedModel):
			code = http.StatusNotFound
		}
		writeErr(w, code, err)
		return
	}
	data := make([]map[string]any, len(ans.Vectors))
	for i, v := range ans.Vectors {
		var e any = v
		if req.EncodingFormat == "base64" {
			e = base64.StdEncoding.EncodeToString(protocol.EncodeVector(v))
		}
		data[i] = map[string]any{"object": "embedding", "index": i, "embedding": e}
	}
	// ohne Einrückung: Tausende Vektoren mit je Hunderten Werten
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"object": "list", "data": data, "model": ans.Model,
		"usage":      map[string]int{"prompt_tokens": ans.PromptTokens, "total_tokens": ans.PromptTokens},
		"swarmainet": ans,
	})
}
