// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package node

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/config"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/identity"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/orchestrator"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

// asOllama stellt dem Backend GET /api/ps voran.
func asOllama(t *testing.T, c *config.Config, loaded *atomic.Bool, asked *atomic.Int32) {
	t.Helper()
	u, _ := url.Parse(c.Backends[0].URL)
	u.Path = ""
	proxy := httputil.NewSingleHostReverseProxy(u)
	model := c.Backends[0].Models[0].Name
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/ps" {
			proxy.ServeHTTP(w, r)
			return
		}
		asked.Add(1)
		if loaded.Load() {
			fmt.Fprintf(w, `{"models":[{"name":"%s:latest","expires_at":%q}]}`, model, time.Now().Add(5*time.Minute).Format(time.RFC3339))
			return
		}
		fmt.Fprint(w, `{"models":[]}`)
	}))
	t.Cleanup(srv.Close)
	c.Backends[0].URL = srv.URL + "/v1"
}

// TestLoadedOverNetwork: Von drei Anbietern desselben Modells bekommt der mit
// dem geladenen alle Aufträge; einer kennt den Zustand nicht (wie ein
// älterer Knoten). Danach der unbekannte vor dem entladenen.
func TestLoadedOverNetwork(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	idA, _ := identity.New()
	ids := make([]*identity.Identity, 3)
	for i := range ids {
		ids[i], _ = identity.New()
	}
	a := newTestNodeWith(t, ctx, idA, "mistral-small", "mistral", []string{"general"}, 32000, false,
		func(c *config.Config) { c.Cooperation.Selection = "rules" }, ids...)
	var cold, warm atomic.Bool
	var asked atomic.Int32
	warm.Store(true)
	prov := make([]testNode, 3)
	for i, state := range []*atomic.Bool{&cold, nil, &warm} {
		prov[i] = newTestNodeWith(t, ctx, ids[i], "qwen", "qwen", []string{"general"}, 32000, true, func(c *config.Config) {
			if state != nil {
				asOllama(t, c, state, &asked)
			}
		}, idA)
		if err := a.P2P.Connect(ctx, prov[i].P2P.Addrs()[0]); err != nil {
			t.Fatal(err)
		}
	}
	waitFor(t, func() bool { return len(a.Agents()) == 4 })
	n := 0
	ask := func() {
		t.Helper()
		n++ // dieselbe Frage noch einmal hieße: vorige Antwort war schlecht
		if _, err := a.Ask(ctx, orchestrator.Request{Messages: []protocol.ChatMessage{{Role: "user", Content: fmt.Sprint("frage ", n)}},
			Pattern: orchestrator.PatternSingle, Agents: []string{"fake/qwen"}, Privacy: protocol.PrivacyTrusted}); err != nil {
			t.Fatal(err)
		}
	}
	for range 5 {
		ask()
	}
	if prov[0].calls.Load() != 0 || prov[1].calls.Load() != 0 || prov[2].calls.Load() != 5 {
		t.Fatalf("aufrufe kalt %d, unbekannt %d, warm %d", prov[0].calls.Load(), prov[1].calls.Load(), prov[2].calls.Load())
	}
	// höchstens eine Abfrage je Server und 10 s, trotz mehrerer Statusabrufe
	before := asked.Load()
	for range 5 {
		prov[0].Status()
	}
	if n := asked.Load() - before; n > 1 {
		t.Fatalf("%d abfragen", n)
	}
	if l := prov[0].Status().Local[0].Loaded; l == nil || *l {
		t.Fatalf("status kalt: %v", l)
	}
	_ = prov[2].Close()
	waitFor(t, func() bool { return len(a.P2P.Peers()) == 2 })
	ask()
	if prov[0].calls.Load() != 0 || prov[1].calls.Load() != 1 {
		t.Fatalf("ohne warmen: kalt %d, unbekannt %d", prov[0].calls.Load(), prov[1].calls.Load())
	}
}

// Ein stummer Server hält einen abgebrochenen Auftrag nicht auf.
func TestLoadedCanceled(t *testing.T) {
	hang := hangBackend(t, "m")
	l := NewLocal([]config.Backend{{Name: "stumm", URL: hang.URL + "/v1", Models: []config.Model{{Name: "m"}}}}, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	start := time.Now()
	l.refreshLoaded(ctx)
	if d := time.Since(start); d > loadedTimeout/2 {
		t.Fatalf("dauerte %v", d)
	}
}

// preloaded: true gilt ohne Abfrage als geladen, ein Server auf einem anderen
// Rechner allein nicht.
func TestLoadedPreloaded(t *testing.T) {
	md := []config.Model{{Name: "m"}}
	l := NewLocal([]config.Backend{{Name: "fest", URL: "http://127.0.0.1:1/v1", Preloaded: true, Models: md},
		{Name: "fern", URL: "http://192.0.2.1:1/v1", Models: md}}, nil)
	start := time.Now()
	got := l.Loaded(context.Background())
	if len(got) != 1 || !got["fest/m"] {
		t.Fatalf("%v", got)
	}
	if d := time.Since(start); d > 2*loadedTimeout {
		t.Fatalf("dauerte %v", d)
	}
}
