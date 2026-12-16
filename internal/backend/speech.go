// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package backend

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

// ErrSpeechTruncated: Das Backend meldet, dass es den Text nicht zu Ende
// gesprochen hat (vLLM-Omni: x-audio-truncated, spec/speech.md § 3).
var ErrSpeechTruncated = errors.New("sprachausgabe abgeschnitten")

// Speech ist das Ergebnis eines Aufrufs von /audio/speech.
type Speech struct {
	Audio protocol.Audio
	// Seconds: Länge laut Backend; 0: unbekannt.
	Seconds float64
	// Tokens laut Backend (vLLM-Omni); 0: unbekannt.
	PromptTokens, CompletionTokens int
}

// speechLanguage: der Name der Sprache, wie vLLM-Omni ihn erwartet.
func speechLanguage(iso string) string {
	switch iso {
	case "de":
		return "German"
	case "en":
		return "English"
	}
	return "Auto"
}

// Speech lässt den Text vom Backend sprechen (OpenAI-Sprach-API). Mit
// language setzt es das Feld language (vLLM-Omni); andere Server bekommen
// es nicht, weil nicht alle unbekannte Felder übergehen.
func (c *Client) Speech(ctx context.Context, model string, r protocol.SpeechRequest, language bool) (Speech, error) {
	body := map[string]any{"model": model, "input": r.Input, "voice": r.Voice, "response_format": r.Format}
	if r.Speed > 0 {
		body["speed"] = r.Speed
	}
	if r.Instructions != "" {
		body["instructions"] = r.Instructions
	}
	if language {
		body["language"] = speechLanguage(r.Language)
	}
	b, err := json.Marshal(body)
	if err != nil {
		return Speech{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/audio/speech", bytes.NewReader(b))
	if err != nil {
		return Speech{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return Speech{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return Speech{}, &statusError{resp.StatusCode, fmt.Sprintf("backend %s/audio/speech: %s: %s", c.BaseURL, resp.Status, strings.TrimSpace(string(msg)))}
	}
	// Eine Antwort über der Grenze einer Nachricht wäre ohnehin verloren.
	data, err := io.ReadAll(io.LimitReader(resp.Body, protocol.MaxAudioBytes+1))
	switch {
	case err != nil:
		return Speech{}, err
	case len(data) == 0:
		return Speech{}, errors.New("backend lieferte kein audio")
	case len(data) > protocol.MaxAudioBytes:
		return Speech{}, fmt.Errorf("audio größer als %d bytes", protocol.MaxAudioBytes)
	case strings.EqualFold(resp.Header.Get("X-Audio-Truncated"), "true"):
		return Speech{}, fmt.Errorf("%w (%d zeichen)", ErrSpeechTruncated, len([]rune(r.Input)))
	}
	ct, _, _ := strings.Cut(resp.Header.Get("Content-Type"), ";")
	mime := protocol.SpeechFormats[r.Format]
	if ct = strings.TrimSpace(strings.ToLower(ct)); strings.HasPrefix(ct, "application/json") || strings.HasPrefix(ct, "text/") {
		return Speech{}, fmt.Errorf("backend lieferte %s statt audio", ct)
	}
	out := Speech{Audio: protocol.Audio{Data: data, MIME: mime}}
	out.Seconds, _ = strconv.ParseFloat(resp.Header.Get("X-Audio-Duration-Seconds"), 64)
	out.PromptTokens, _ = strconv.Atoi(resp.Header.Get("X-Vllm-Omni-Input-Tokens"))
	out.CompletionTokens, _ = strconv.Atoi(resp.Header.Get("X-Vllm-Omni-Output-Tokens"))
	if r.Format == "pcm" {
		out.Audio.SampleRate, _ = strconv.Atoi(resp.Header.Get("X-Audio-Sample-Rate"))
	}
	return out, nil
}
