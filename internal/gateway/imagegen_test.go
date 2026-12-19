// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package gateway

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestImageGenerationAPI(t *testing.T) {
	fb := &fakeBackend{}
	h := Handler(fb, testToken)
	post := func(body string, hdr ...string) (int, map[string]any) {
		req := httptest.NewRequest(http.MethodPost, "/v1/images/generations", strings.NewReader(body))
		req.RemoteAddr, req.Host = "127.0.0.1:5000", "127.0.0.1:7711" // das Gateway nimmt nur localhost an
		for i := 0; i+1 < len(hdr); i += 2 {
			req.Header.Set(hdr[i], hdr[i+1])
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		var m map[string]any
		_ = json.NewDecoder(rec.Body).Decode(&m)
		return rec.Code, m
	}
	code, m := post(`{"model":"gpt-image-1","prompt":"ein rotes Fahrrad","n":2,"size":"512x512"}`, "X-SwarmAiNet-Privacy", "public")
	data, _ := m["data"].([]any)
	if code != 200 || len(data) != 2 || data[0].(map[string]any)["b64_json"] != "cG5n" || m["swarmainet"] == nil {
		t.Fatalf("%d %v", code, m)
	}
	if g := fb.last.ImageGen; g == nil || g.Prompt != "ein rotes Fahrrad" || g.N != 2 || g.Size != "512x512" || fb.last.Privacy != "public" {
		t.Fatalf("anfrage: %+v", fb.last)
	}
	if code, m = post(`{"prompt":"x","response_format":"url"}`); code != 200 || m["data"].([]any)[0].(map[string]any)["url"] != "data:image/png;base64,cG5n" {
		t.Fatalf("url: %d %v", code, m)
	}
	for _, body := range []string{`{"prompt":""}`, `{"prompt":"x","n":9}`, `{"prompt":"x","response_format":"datei"}`, `kein json`} {
		if code, _ := post(body); code != http.StatusBadRequest {
			t.Errorf("%s: %d", body, code)
		}
	}
}
