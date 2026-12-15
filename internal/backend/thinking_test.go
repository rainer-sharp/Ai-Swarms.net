// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package backend

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

func TestWithoutThinking(t *testing.T) {
	for _, tc := range []struct{ family, effort string }{{"qwen", ""}, {"gpt-oss", "low"}} {
		r := ChatRequest{Model: "m", Messages: []protocol.ChatMessage{{Role: "user", Content: "x"}}}
		r.WithoutThinking(tc.family)
		b, _ := json.Marshal(r)
		var got map[string]any
		_ = json.Unmarshal(b, &got)
		kw, _ := got["chat_template_kwargs"].(map[string]any)
		if kw["enable_thinking"] != false || (got["reasoning_effort"] != nil) != (tc.effort != "") {
			t.Fatalf("%s: %s", tc.family, b)
		}
	}
	// Ohne die Bitte bleiben beide Felder weg.
	b, _ := json.Marshal(ChatRequest{Model: "m"})
	if strings.Contains(string(b), "enable_thinking") || strings.Contains(string(b), "reasoning_effort") {
		t.Fatalf("ohne bitte: %s", b)
	}
}
