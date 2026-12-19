// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package gateway

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/orchestrator"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

type rerankBackend struct {
	fakeBackend
	last orchestrator.RerankRequest
	err  error
}

// Rerank: Wert = Länge des Dokuments, absteigend.
func (e *rerankBackend) Rerank(_ context.Context, r orchestrator.RerankRequest) (*orchestrator.RerankAnswer, error) {
	e.last = r
	if e.err != nil {
		return nil, e.err
	}
	ans := &orchestrator.RerankAnswer{TaskID: "t1", Model: r.Model, Parts: 1, PromptTokens: len(r.Documents)}
	for i, d := range r.Documents {
		ans.Results = append(ans.Results, orchestrator.RerankResult{Index: i, Score: float64(len(d))})
	}
	slices.SortFunc(ans.Results, func(x, y orchestrator.RerankResult) int { return cmp.Compare(y.Score, x.Score) })
	if r.TopN > 0 && r.TopN < len(ans.Results) {
		ans.Results = ans.Results[:r.TopN]
	}
	return ans, nil
}

func postRerank(t *testing.T, b Backend, body string, header ...string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/v1/rerank", strings.NewReader(body))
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

func TestRerankEndpoint(t *testing.T) {
	b := &rerankBackend{}
	// So fragt Open WebUI: top_n = Zahl der Dokumente, ohne return_documents.
	code, out := postRerank(t, b, `{"model":"qwen3-reranker","query":"frage","documents":["aa","a","aaa"],"top_n":3}`, "X-SwarmAiNet-Privacy", "local")
	if code != 200 || b.last.Privacy != protocol.PrivacyLocal || b.last.Query != "frage" || b.last.TopN != 3 || len(b.last.Documents) != 3 {
		t.Fatalf("%d %v %+v", code, out, b.last)
	}
	res := out["results"].([]any)
	first := res[0].(map[string]any)
	if len(res) != 3 || first["index"].(float64) != 2 || first["relevance_score"].(float64) != 3 || first["document"] != nil ||
		out["model"] != "qwen3-reranker" || out["usage"].(map[string]any)["prompt_tokens"].(float64) != 3 {
		t.Fatalf("antwort: %v", out)
	}
	// Dokumente als Objekte, return_documents, top_n.
	code, out = postRerank(t, b, `{"model":"m","query":"q","documents":[{"text":"x"},{"text":"yyyy"}],"top_n":1,"return_documents":true}`)
	res = out["results"].([]any)
	if code != 200 || len(res) != 1 || res[0].(map[string]any)["document"].(map[string]any)["text"] != "yyyy" {
		t.Fatalf("objekte: %d %v", code, out)
	}
	for _, c := range []struct {
		name, body string
		err        error
		want       int
	}{
		{"leere liste", `{"model":"m","query":"q","documents":[]}`, nil, 400},
		{"falscher typ", `{"model":"m","query":"q","documents":[1]}`, nil, 400},
		{"eingabe", `{"model":"m","query":"q","documents":["a"]}`, fmt.Errorf("%w: zu lang", orchestrator.ErrRerankInput), 400},
		{"freigabe", `{"model":"m","query":"q","documents":["a"]}`, fmt.Errorf("%w: public", orchestrator.ErrPrivacy), 400},
		{"unbekannt", `{"model":"m","query":"q","documents":["a"]}`, fmt.Errorf("%w: m", orchestrator.ErrUnknownRerankModel), 404},
		{"anbieter", `{"model":"m","query":"q","documents":["a"]}`, errors.New("alle kandidaten ausgefallen"), 502},
	} {
		b.err = c.err
		if code, out := postRerank(t, b, c.body); code != c.want {
			t.Errorf("%s: %d %v", c.name, code, out)
		}
	}
	if code, _ := postRerank(t, &fakeBackend{}, `{"model":"m","query":"q","documents":["a"]}`); code != http.StatusNotImplemented {
		t.Errorf("ohne rerank: %d", code)
	}
}
