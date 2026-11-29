// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package gateway

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/orchestrator"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

// Bilderzeugung (POST /v1/images/generations) im Format der OpenAI-API: Der
// Schwarm wählt ein Modell mit der Fähigkeit image.generate (etwa
// z-image-turbo hinter llama-swap); das Feld model wird ignoriert.

// maxImageGenBody: Die Anfrage ist nur Text.
const maxImageGenBody = 64 << 10

type imageGenRequest struct {
	Model          string `json:"model"`
	Prompt         string `json:"prompt"`
	N              int    `json:"n"`
	Size           string `json:"size"`
	ResponseFormat string `json:"response_format"` // b64_json (Standard) oder url (als data-URL)
}

func generateImages(b Backend, w http.ResponseWriter, r *http.Request) {
	var req imageGenRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxImageGenBody)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if req.N == 0 {
		req.N = 1
	}
	switch {
	case strings.TrimSpace(req.Prompt) == "" || len(req.Prompt) > protocol.MaxImagePrompt:
		writeErr(w, http.StatusBadRequest, fmt.Errorf("prompt leer oder länger als %d bytes", protocol.MaxImagePrompt))
		return
	case req.N < 1 || req.N > protocol.MaxGeneratedImages:
		writeErr(w, http.StatusBadRequest, fmt.Errorf("n: 1 bis %d bilder", protocol.MaxGeneratedImages))
		return
	case req.ResponseFormat != "" && req.ResponseFormat != "b64_json" && req.ResponseFormat != "url":
		writeErr(w, http.StatusBadRequest, fmt.Errorf("response_format %q: erlaubt sind b64_json und url", req.ResponseFormat))
		return
	}
	ans, err := b.Ask(r.Context(), orchestrator.Request{
		ImageGen: &protocol.ImageRequest{Prompt: req.Prompt, Size: req.Size, N: req.N},
		Privacy:  protocol.PrivacyClass(r.Header.Get("X-SwarmAiNet-Privacy")),
		Agents:   splitList(r.Header.Get("X-SwarmAiNet-Agents")),
	})
	if err != nil {
		code := http.StatusBadGateway
		if errors.Is(err, orchestrator.ErrPrivacy) {
			code = http.StatusBadRequest
		}
		writeErr(w, code, err)
		return
	}
	data := make([]map[string]string, 0, len(ans.Images))
	for _, img := range ans.Images {
		b64 := base64.StdEncoding.EncodeToString(img.Data)
		if req.ResponseFormat == "url" {
			data = append(data, map[string]string{"url": "data:" + img.MIME + ";base64," + b64})
		} else {
			data = append(data, map[string]string{"b64_json": b64})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"created": time.Now().Unix(), "data": data, "swarmainet": ans})
}
