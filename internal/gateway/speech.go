// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/orchestrator"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

// Sprachausgabe (POST /v1/audio/speech) im Format der OpenAI-Sprach-API
// (spec/speech.md § 2). Die Antwort ist das Audio selbst; was andere
// Endpunkte in „swarmainet“ melden, steht in Kopfzeilen.

// SpeechBackend: Knoten, die Sprachausgabe vermitteln.
type SpeechBackend interface {
	Speech(ctx context.Context, req orchestrator.SpeechRequest) (*orchestrator.SpeechAnswer, error)
}

// maxSpeechBody: 4096 Zeichen mit Escapes und den übrigen Feldern.
const maxSpeechBody = 256 << 10

type speechRequest struct {
	Model          string  `json:"model"`
	Input          string  `json:"input"`
	Voice          string  `json:"voice"`
	ResponseFormat string  `json:"response_format"`
	Speed          float64 `json:"speed"`
	Instructions   string  `json:"instructions"`
}

func speech(b Backend, w http.ResponseWriter, r *http.Request) {
	sb, ok := b.(SpeechBackend)
	if !ok {
		writeErr(w, http.StatusNotImplemented, errors.New("sprachausgabe nicht verfügbar"))
		return
	}
	var req speechRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxSpeechBody)).Decode(&req); err != nil {
		code := http.StatusBadRequest
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			code, err = http.StatusRequestEntityTooLarge, fmt.Errorf("anfrage größer als %d KiB", maxSpeechBody>>10)
		}
		writeErr(w, code, err)
		return
	}
	ans, err := sb.Speech(r.Context(), orchestrator.SpeechRequest{Model: req.Model, Input: req.Input, Voice: req.Voice,
		Format: strings.ToLower(strings.TrimSpace(req.ResponseFormat)), Speed: req.Speed, Instructions: req.Instructions,
		Privacy: protocol.PrivacyClass(r.Header.Get("X-SwarmAiNet-Privacy"))})
	if err != nil {
		code := http.StatusBadGateway
		switch {
		case errors.Is(err, orchestrator.ErrSpeechInput), errors.Is(err, orchestrator.ErrPrivacy):
			code = http.StatusBadRequest
		case errors.Is(err, orchestrator.ErrUnknownSpeechModel):
			code = http.StatusNotFound
		case errors.Is(err, orchestrator.ErrSpeechNoFFmpeg):
			code = http.StatusNotImplemented
		case errors.Is(err, orchestrator.ErrNoAgent), errors.Is(err, orchestrator.ErrSpeechUnavailable):
			// Vorübergehend: Kein Sprachmodell erreichbar oder alle Anbieter
			// ausgefallen; ein Neustart des Sprachservers behebt es (spec/speech.md § 2).
			code = http.StatusServiceUnavailable
		}
		writeErr(w, code, err)
		return
	}
	h := w.Header()
	h.Set("Content-Type", ans.Audio.MIME)
	h.Set("Content-Length", strconv.Itoa(len(ans.Audio.Data)))
	h.Set("X-SwarmAiNet-Task-Id", ans.TaskID)
	h.Set("X-SwarmAiNet-Model", ans.Model)
	h.Set("X-SwarmAiNet-Voice", ans.Voice)
	h.Set("X-SwarmAiNet-Parts", strconv.Itoa(ans.Parts))
	// Agenten mit Peer, denn Anbieter desselben Modells tragen oft dieselbe Agent-ID.
	var agents []string
	for _, st := range ans.Steps {
		name := st.AgentID
		if p := st.PeerID; p != "" {
			name += "@" + p[max(0, len(p)-8):]
		}
		if st.Status == protocol.StatusOK && !slices.Contains(agents, name) {
			agents = append(agents, name)
		}
	}
	h.Set("X-SwarmAiNet-Agents", strings.Join(agents, ","))
	if ans.Audio.SampleRate > 0 {
		h.Set("X-SwarmAiNet-Sample-Rate", strconv.Itoa(ans.Audio.SampleRate))
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(ans.Audio.Data)
}
