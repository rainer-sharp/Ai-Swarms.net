// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package backend

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

func TestOCR(t *testing.T) {
	var got map[string]any
	finish, content := "stop", "  Rechnung Nr. 1\n"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&got)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"finish_reason": finish, "message": map[string]string{"role": "assistant", "content": content}}},
			"usage":   map[string]int{"prompt_tokens": 2791, "completion_tokens": 210},
		})
	}))
	defer srv.Close()
	c := New(srv.URL, "")
	img := protocol.Image{MIME: "image/png", Data: []byte("bild")}
	text, pt, ct, err := c.OCR(t.Context(), "glm-ocr:bf16", "", img)
	if err != nil || text != "Rechnung Nr. 1" || pt != 2791 || ct != 210 {
		t.Fatalf("%q %d %d %v", text, pt, ct, err)
	}
	parts := got["messages"].([]any)[0].(map[string]any)["content"].([]any)
	if got["max_tokens"] != float64(protocol.OCRMaxTokens) || got["temperature"] != 0.0 ||
		parts[0].(map[string]any)["text"] != OCRPrompt ||
		parts[1].(map[string]any)["image_url"].(map[string]any)["url"] != "data:image/png;base64,YmlsZA==" {
		t.Fatalf("anfrage %v", got)
	}
	// eigene Anweisung (ocr_prompt)
	if _, _, _, err := c.OCR(t.Context(), "deepseek-ocr", "Free OCR.", img); err != nil ||
		got["messages"].([]any)[0].(map[string]any)["content"].([]any)[0].(map[string]any)["text"] != "Free OCR." {
		t.Fatalf("ocr_prompt: %v %v", err, got)
	}
	// Bild ohne Text: leer, kein Fehler
	content = ""
	if text, _, _, err := c.OCR(t.Context(), "m", "", img); err != nil || text != "" {
		t.Fatalf("leer: %q %v", text, err)
	}
	// An der Grenze abgebrochen: Fehlschlag mit ErrTokenLimit
	finish, content = "length", strings.Repeat("x ", 100)
	if _, _, _, err := c.OCR(t.Context(), "m", "", img); !errors.Is(err, protocol.ErrTokenLimit) {
		t.Fatalf("grenze: %v", err)
	}
}
