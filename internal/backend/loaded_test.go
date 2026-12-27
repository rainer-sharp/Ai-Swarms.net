// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package backend

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// Antworten echter Server (gekürzt): Ollama 0.40, llama.cpp als Router, vLLM.
func TestLoaded(t *testing.T) {
	in := func(d time.Duration) string { return time.Now().Add(d).Format(time.RFC3339Nano) }
	for _, c := range []struct {
		name  string
		paths map[string]string
		want  map[string]bool
	}{
		{"ollama", map[string]string{
			"/api/ps": fmt.Sprintf(`{"models":[{"name":"a:latest","model":"a:latest","expires_at":%q},{"name":"b:7b","model":"b:7b","expires_at":%q}]}`,
				in(4*time.Minute), in(20*time.Second)),
			"/v1/models": `{"object":"list","data":[{"id":"a:latest","object":"model","owned_by":"library"}]}`,
		}, map[string]bool{"a": true, "b:7b": false, "c": false}},
		{"ollama, nichts geladen", map[string]string{"/api/ps": `{"models":[]}`}, map[string]bool{"a": false, "b:7b": false, "c": false}},
		{"llama.cpp router", map[string]string{
			"/models": `{"data":[{"id":"a","status":{"value":"loaded"}},{"id":"b:7b","status":{"value":"unloaded"}}],"object":"list"}`,
		}, map[string]bool{"a": true, "b:7b": false}},
		{"vllm", map[string]string{"/v1/models": `{"object":"list","data":[{"id":"a","object":"model","owned_by":"vllm"}]}`}, map[string]bool{"a": true}},
		{"llama.cpp ohne router", map[string]string{
			"/models":    `{"object":"list","data":[{"id":"a","owned_by":"llamacpp"}]}`,
			"/v1/models": `{"object":"list","data":[{"id":"a","owned_by":"llamacpp"}]}`}, nil},
		{"antwortet immer mit 200", map[string]string{"/api/ps": `{"error":"unexpected endpoint"}`, "/models": `ok`}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet {
					t.Errorf("%s %s", r.Method, r.URL.Path)
				}
				b, ok := c.paths[r.URL.Path]
				if !ok {
					http.NotFound(w, r)
					return
				}
				fmt.Fprint(w, b)
			}))
			defer srv.Close()
			cl := New(srv.URL+"/v1", "")
			for range 2 { // beim zweiten Mal ist die Serverart bekannt
				if got := cl.Loaded(context.Background(), []string{"a", "b:7b", "c"}); !maps.Equal(got, c.want) {
					t.Fatalf("bekommen %v, erwartet %v", got, c.want)
				}
			}
		})
	}
}

// Ein stummer Server hält nur bis zur Frist auf und wird danach wieder
// gefragt; ein unbekannter nicht sofort.
func TestLoadedSilentAndUnknown(t *testing.T) {
	var silent atomic.Bool
	var calls atomic.Int32
	silent.Store(true)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if silent.Load() {
			<-r.Context().Done()
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	c := New(srv.URL+"/v1", "")
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if got := c.Loaded(ctx, []string{"a"}); got != nil {
		t.Fatalf("stumm: %v", got)
	}
	silent.Store(false)
	calls.Store(0)
	for range 3 {
		if got := c.Loaded(context.Background(), []string{"a"}); got != nil {
			t.Fatalf("unbekannt: %v", got)
		}
	}
	if int(calls.Load()) != len(loadedQueries) {
		t.Fatalf("%d abfragen", calls.Load())
	}
}
