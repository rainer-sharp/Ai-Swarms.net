// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package backend

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"strings"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

// OCRPrompt: Vorgabe für die Anweisung an ein OCR-Modell (spec/ocr.md § 1.2).
// GLM-OCR übergeht sie, DeepSeek-OCR braucht „Free OCR.“ (ocr_prompt).
const OCRPrompt = "Extract all text from this image exactly as written. Output only the text; write tables as Markdown."

// OCR lässt den Text eines Bilds über den Chat des Backends erkennen:
// Temperatur 0, höchstens protocol.OCRMaxTokens. Eine Antwort, die an dieser
// Grenze abbricht, ist ein Fehlschlag (protocol.ErrTokenLimit): OCR-Modelle
// geraten mitunter in eine endlose Wiederholung. Ein Bild ohne Text gibt
// einen leeren Text, keinen Fehler.
func (c *Client) OCR(ctx context.Context, model, prompt string, img protocol.Image) (text string, promptTokens, completionTokens int, err error) {
	if prompt == "" {
		prompt = OCRPrompt
	}
	url := "data:" + img.MIME + ";base64," + base64.StdEncoding.EncodeToString(img.Data)
	body := map[string]any{
		"model": model,
		"messages": []map[string]any{{"role": "user", "content": []map[string]any{
			{"type": "text", "text": prompt},
			{"type": "image_url", "image_url": map[string]string{"url": url}},
		}}},
		"temperature": 0, "stream": false, "max_tokens": protocol.OCRMaxTokens,
		// Abschreiben, nicht nachdenken (vLLM, llama.cpp; andere übergehen es).
		"chat_template_kwargs": map[string]bool{"enable_thinking": false},
	}
	var raw struct {
		Choices []struct {
			Message      protocol.ChatMessage `json:"message"`
			FinishReason string               `json:"finish_reason"`
		} `json:"choices"`
		Usage struct {
			PromptTokens     int `json:"prompt_tokens"`
			CompletionTokens int `json:"completion_tokens"`
		} `json:"usage"`
	}
	if err := c.do(ctx, http.MethodPost, "/chat/completions", body, &raw); err != nil {
		return "", 0, 0, err
	}
	if len(raw.Choices) == 0 {
		return "", 0, 0, fmt.Errorf("backend lieferte keine antwort")
	}
	if raw.Choices[0].FinishReason == "length" {
		return "", 0, 0, fmt.Errorf("texterkennung abgebrochen: %w (%d tokens, wiederholungsschleife?)", protocol.ErrTokenLimit, protocol.OCRMaxTokens)
	}
	return strings.TrimSpace(raw.Choices[0].Message.Content), raw.Usage.PromptTokens, raw.Usage.CompletionTokens, nil
}
