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
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/orchestrator"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

type embedBackend struct {
	fakeBackend
	last orchestrator.EmbedRequest
	err  error
}

func (e *embedBackend) Embed(_ context.Context, r orchestrator.EmbedRequest) (*orchestrator.EmbedAnswer, error) {
	e.last = r
	if e.err != nil {
		return nil, e.err
	}
	ans := &orchestrator.EmbedAnswer{TaskID: "t1", Model: r.Model, Dims: 2, PromptTokens: len(r.Inputs)}
	for i := range r.Inputs {
		ans.Vectors = append(ans.Vectors, []float32{float32(i), 0.5})
	}
	return ans, nil
}

func postEmbed(t *testing.T, b Backend, body string, header ...string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/v1/embeddings", strings.NewReader(body))
	req.RemoteAddr, req.Host = "127.0.0.1:5000", "127.0.0.1:7711"
	for i := 0; i+1 < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	rec := httptest.NewRecorder()
	Handler(b, testToken).ServeHTTP(rec, req)
	var out map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return rec.Code, out
}

func TestEmbeddingsEndpoint(t *testing.T) {
	b := &embedBackend{}
	code, out := postEmbed(t, b, `{"model":"nomic-embed-text","input":["a","b","c"]}`, "X-SwarmAiNet-Privacy", "local")
	if code != 200 || b.last.Privacy != protocol.PrivacyLocal || len(b.last.Inputs) != 3 {
		t.Fatalf("%d %v %+v", code, out, b.last)
	}
	data := out["data"].([]any)
	second := data[1].(map[string]any)
	if len(data) != 3 || second["index"].(float64) != 1 || second["embedding"].([]any)[0].(float64) != 1 || out["model"] != "nomic-embed-text" ||
		out["usage"].(map[string]any)["prompt_tokens"].(float64) != 3 {
		t.Fatalf("antwort: %v", out)
	}
	// Eine einzelne Zeichenkette und base64.
	code, out = postEmbed(t, b, `{"model":"m","input":"nur einer","encoding_format":"base64"}`)
	raw, _ := base64.StdEncoding.DecodeString(out["data"].([]any)[0].(map[string]any)["embedding"].(string))
	if v, err := protocol.DecodeVector(raw); code != 200 || err != nil || fmt.Sprint(v) != "[0 0.5]" {
		t.Fatalf("base64: %d %v %v", code, v, err)
	}
	for _, c := range []struct {
		name, body string
		err        error
		want       int
	}{
		{"token-listen", `{"model":"m","input":[[1,2,3]]}`, nil, 400},
		{"leere liste", `{"model":"m","input":[]}`, nil, 400},
		{"format", `{"model":"m","input":"a","encoding_format":"int8"}`, nil, 400},
		{"eingabe", `{"model":"m","input":"a"}`, fmt.Errorf("%w: zu lang", orchestrator.ErrEmbedInput), 400},
		{"freigabe", `{"model":"m","input":"a"}`, fmt.Errorf("%w: public", orchestrator.ErrPrivacy), 400},
		{"unbekannt", `{"model":"m","input":"a"}`, fmt.Errorf("%w: m", orchestrator.ErrUnknownEmbedModel), 404},
		{"anbieter", `{"model":"m","input":"a"}`, errors.New("alle kandidaten ausgefallen"), 502},
	} {
		b.err = c.err
		if code, out := postEmbed(t, b, c.body); code != c.want {
			t.Errorf("%s: %d %v", c.name, code, out)
		}
	}
	// Ohne Embedding-Fähigkeit des Knotens.
	if code, _ := postEmbed(t, &fakeBackend{}, `{"model":"m","input":"a"}`); code != http.StatusNotImplemented {
		t.Errorf("ohne embed: %d", code)
	}
}
