// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package gateway

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/orchestrator"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

type speechBackend struct {
	fakeBackend
	last orchestrator.SpeechRequest
	err  error
}

func (e *speechBackend) Speech(_ context.Context, r orchestrator.SpeechRequest) (*orchestrator.SpeechAnswer, error) {
	e.last = r
	if e.err != nil {
		return nil, e.err
	}
	f := r.Format
	if f == "" {
		f = "mp3"
	}
	return &orchestrator.SpeechAnswer{TaskID: "t1", Model: "qwen3-tts", Voice: "vivian", Format: f, Parts: 2,
		Audio: protocol.Audio{Data: []byte("AUDIO:" + r.Input), MIME: protocol.SpeechFormats[f], SampleRate: 24000},
		Steps: []orchestrator.Step{
			{AgentID: "tts/qwen3-tts", Status: protocol.StatusFailed},
			{AgentID: "tts2/qwen3-tts", PeerID: "12D3KooWabcdefgh", Status: protocol.StatusOK},
			{AgentID: "tts2/qwen3-tts", PeerID: "12D3KooWabcdefgh", Status: protocol.StatusOK},
			{AgentID: "tts2/qwen3-tts", PeerID: "12D3KooWzzzzzzzz", Status: protocol.StatusOK},
			{AgentID: "own/qwen3-tts", Status: protocol.StatusOK},
		}}, nil
}

func postSpeech(t *testing.T, b Backend, body any, header ...string) *httptest.ResponseRecorder {
	t.Helper()
	raw, _ := json.Marshal(body)
	req := httptest.NewRequest(http.MethodPost, "/v1/audio/speech", bytes.NewReader(raw))
	req.RemoteAddr, req.Host = "127.0.0.1:5000", "127.0.0.1:7711"
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	rec := httptest.NewRecorder()
	Handler(b, testToken).ServeHTTP(rec, req)
	return rec
}

func TestSpeechEndpoint(t *testing.T) {
	b := &speechBackend{}
	// So schickt Open WebUI: Modell tts-1, Stimme alloy, kein Format.
	rec := postSpeech(t, b, map[string]any{"model": "tts-1", "input": "Hallo Welt.", "voice": "alloy"}, "X-SwarmAiNet-Privacy", "trusted")
	h := rec.Header()
	if rec.Code != http.StatusOK || rec.Body.String() != "AUDIO:Hallo Welt." || h.Get("Content-Type") != "audio/mpeg" {
		t.Fatalf("%d %q %v", rec.Code, rec.Body.String(), h)
	}
	if h.Get("X-SwarmAiNet-Model") != "qwen3-tts" || h.Get("X-SwarmAiNet-Voice") != "vivian" || h.Get("X-SwarmAiNet-Parts") != "2" ||
		h.Get("X-SwarmAiNet-Agents") != "tts2/qwen3-tts@abcdefgh,tts2/qwen3-tts@zzzzzzzz,own/qwen3-tts" || h.Get("X-SwarmAiNet-Task-Id") != "t1" {
		t.Fatalf("kopfzeilen %v", h)
	}
	if b.last.Model != "tts-1" || b.last.Voice != "alloy" || b.last.Format != "" || b.last.Privacy != protocol.PrivacyTrusted {
		t.Fatalf("anfrage %+v", b.last)
	}
	rec = postSpeech(t, b, map[string]any{"input": "x", "response_format": "PCM", "speed": 1.5, "instructions": "ruhig"})
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "audio/pcm" || rec.Header().Get("X-SwarmAiNet-Sample-Rate") != "24000" ||
		b.last.Format != "pcm" || b.last.Speed != 1.5 || b.last.Instructions != "ruhig" {
		t.Fatalf("pcm: %d %v %+v", rec.Code, rec.Header(), b.last)
	}
	for err, code := range map[error]int{
		fmt.Errorf("%w: input ist leer", orchestrator.ErrSpeechInput):           http.StatusBadRequest,
		fmt.Errorf("%w: gibtsnicht", orchestrator.ErrUnknownSpeechModel):        http.StatusNotFound,
		orchestrator.ErrSpeechNoFFmpeg:                                          http.StatusNotImplemented,
		fmt.Errorf("%w: kein sprachmodell erreichbar", orchestrator.ErrNoAgent): http.StatusServiceUnavailable,
		fmt.Errorf("%w: kein anbieter", orchestrator.ErrSpeechUnavailable):      http.StatusServiceUnavailable,
		errors.New("teile nicht zusammenzufügen"):                               http.StatusBadGateway,
	} {
		b.err = err
		if rec := postSpeech(t, b, map[string]any{"input": "x"}); rec.Code != code || !strings.Contains(rec.Body.String(), `"message"`) {
			t.Errorf("%v: %d %s", err, rec.Code, rec.Body.String())
		}
	}
	b.err = nil
	if rec := postSpeech(t, b, "kein objekt"); rec.Code != http.StatusBadRequest {
		t.Fatalf("kein json: %d", rec.Code)
	}
	if rec := postSpeech(t, b, map[string]any{"input": strings.Repeat("x", maxSpeechBody)}); rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("zu groß: %d", rec.Code)
	}
	// Ohne Sprachausgabe im Knoten: 501.
	if rec := postSpeech(t, &fakeBackend{}, map[string]any{"input": "x"}); rec.Code != http.StatusNotImplemented {
		t.Fatalf("ohne backend: %d", rec.Code)
	}
}
