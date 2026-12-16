// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package backend

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

func TestSpeech(t *testing.T) {
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/audio/speech" {
			http.NotFound(w, r)
			return
		}
		got = nil
		_ = json.NewDecoder(r.Body).Decode(&got)
		in, _ := got["input"].(string)
		switch {
		case strings.Contains(in, "lang"):
			w.Header().Set("x-audio-truncated", "true")
		case strings.Contains(in, "json"):
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"error":"x"}`))
			return
		case strings.Contains(in, "riesig"):
			_, _ = w.Write(make([]byte, protocol.MaxAudioBytes+1))
			return
		}
		w.Header().Set("Content-Type", "audio/pcm")
		w.Header().Set("x-audio-sample-rate", "24000")
		w.Header().Set("x-audio-duration-seconds", "1.5")
		w.Header().Set("x-vllm-omni-input-tokens", "12")
		w.Header().Set("x-vllm-omni-output-tokens", "19")
		_, _ = w.Write([]byte("PCM:" + in))
	}))
	defer srv.Close()
	c := New(srv.URL+"/v1", "")
	ctx := context.Background()
	req := protocol.SpeechRequest{Input: "Hallo Welt.", Voice: "vivian", Format: "pcm", Speed: 1.2, Instructions: "ruhig", Language: "de"}
	out, err := c.Speech(ctx, "qwen3-tts", req, true)
	if err != nil {
		t.Fatal(err)
	}
	if string(out.Audio.Data) != "PCM:Hallo Welt." || out.Audio.MIME != "audio/pcm" || out.Audio.SampleRate != 24000 ||
		out.Seconds != 1.5 || out.PromptTokens != 12 || out.CompletionTokens != 19 {
		t.Fatalf("%+v", out)
	}
	if got["voice"] != "vivian" || got["response_format"] != "pcm" || got["language"] != "German" || got["speed"] != 1.2 || got["instructions"] != "ruhig" {
		t.Fatalf("anfrage %v", got)
	}
	// Ohne speech_language kein Feld language; Englisch heißt English.
	req.Language = "en"
	if _, err := c.Speech(ctx, "qwen3-tts", req, false); err != nil || got["language"] != nil {
		t.Fatalf("ohne language: %v %v", err, got)
	}
	req.Language = ""
	if _, err := c.Speech(ctx, "m", req, true); err != nil || got["language"] != "Auto" {
		t.Fatalf("unbekannte sprache: %v %v", got["language"], err)
	}
	for in, want := range map[string]string{"zu lang": "abgeschnitten", "json bitte": "statt audio", "riesig": "größer als"} {
		req.Input = in
		_, err := c.Speech(ctx, "m", req, false)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", in, err)
		}
		if in == "zu lang" && !errors.Is(err, ErrSpeechTruncated) {
			t.Errorf("abgeschnitten ohne ErrSpeechTruncated: %v", err)
		}
	}
}
