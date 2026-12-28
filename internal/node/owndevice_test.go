// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package node

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/config"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/identity"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/orchestrator"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

// stuckOnce hängt bei der ersten Anfrage mit „LANG“, bis sie abgebrochen
// wird, und beantwortet alle anderen nach kurzer Zeit.
func stuckOnce(t *testing.T, model string, stuck *atomic.Int32) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/models" {
			_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]string{{"id": model}}})
			return
		}
		body, _ := io.ReadAll(r.Body)
		if strings.Contains(string(body), "LANG") && stuck.Add(1) == 1 {
			<-r.Context().Done()
			return
		}
		time.Sleep(300 * time.Millisecond)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]string{"role": "assistant", "content": "ok von " + model}}},
			"usage":   map[string]int{"prompt_tokens": 10, "completion_tokens": 1},
		})
	}))
	t.Cleanup(srv.Close)
	return srv
}

type askResult struct {
	ans *orchestrator.Answer
	err error
}

func askSingle(ctx context.Context, n testNode, text string, class protocol.PrivacyClass, agents ...string) <-chan askResult {
	out := make(chan askResult, 1)
	go func() {
		ans, err := n.Ask(ctx, orchestrator.Request{
			Messages: []protocol.ChatMessage{{Role: "user", Content: text}},
			Pattern:  orchestrator.PatternSingle, Agents: agents, Privacy: class,
			Limits: protocol.Limits{MaxSubtasks: 1}, // der abgebrochene Versuch darf den Platz nicht verbrauchen
		})
		out <- askResult{ans, err}
	}()
	return out
}

func slotsSeen(n testNode, agent string) int {
	for _, a := range n.Agents() {
		if a.ID == agent {
			return a.Slots
		}
	}
	return -1
}

// TestOwnDeviceOverNetwork: Ein Fremder belegt den einzigen Slot, das
// Notebook (trusted_peers) verdrängt ihn; der Fremde bekommt seine Antwort
// danach, vom selben oder von einem zweiten Anbieter.
func TestOwnDeviceOverNetwork(t *testing.T) {
	for _, second := range []bool{false, true} {
		name := "ein anbieter"
		if second {
			name = "zweiter anbieter"
		}
		t.Run(name, func(t *testing.T) {
			ctx := t.Context()
			idP, _ := identity.New()
			idD, _ := identity.New()
			idS, _ := identity.New()
			idQ, _ := identity.New()
			var stuck atomic.Int32
			be := stuckOnce(t, "gross", &stuck)
			rules := func(c *config.Config) {
				c.Cooperation.Selection = "rules"
				c.Tasks.FirstTokenTimeoutS = 0
			}
			public := func(c *config.Config) {
				rules(c)
				c.Resources.AcceptPublicTasks = true
				c.Resources.Hardware.MaxParallelJobs = 1
			}
			p := newTestNodeWith(t, ctx, idP, "gross", "qwen", []string{"general"}, 32000, true, func(c *config.Config) {
				public(c)
				c.Backends[0].URL = be.URL + "/v1"
				c.Backends[0].Models[0].Strength = 9
			}, idD)
			d := newTestNodeWith(t, ctx, idD, "klein", "mistral", []string{"general"}, 32000, false, rules, idP)
			s := newTestNodeWith(t, ctx, idS, "winzig", "mistral", []string{"general"}, 32000, false, rules)
			agents := []string{"fake/gross"}
			for _, n := range []testNode{d, s} {
				if err := n.P2P.Connect(ctx, p.P2P.Addrs()[0]); err != nil {
					t.Fatal(err)
				}
			}
			if second {
				q := newTestNodeWith(t, ctx, idQ, "ersatz", "llama", []string{"general"}, 32000, true, func(c *config.Config) {
					public(c)
					c.Backends[0].Models[0].Strength = 3
				})
				if err := s.P2P.Connect(ctx, q.P2P.Addrs()[0]); err != nil {
					t.Fatal(err)
				}
				agents = append(agents, "fake/ersatz")
			}
			waitFor(t, func() bool { return slotsSeen(d, "fake/gross") == 1 && slotsSeen(s, agents[len(agents)-1]) == 1 })

			foreign := askSingle(ctx, s, "LANG", protocol.PrivacyPublic, agents...)
			waitFor(t, func() bool { return stuck.Load() == 1 })
			if l := p.Status().REM.ForeignLevels; l.Strangers != 1 {
				t.Fatalf("stufen %+v", l)
			}
			// Anzeige neu holen: das eigene Gerät sieht den Slot, der Fremde nicht.
			for _, n := range []testNode{d, s} {
				if err := n.P2P.Connect(ctx, p.P2P.Addrs()[0]); err != nil {
					t.Fatal(err)
				}
			}
			if a, b := slotsSeen(d, "fake/gross"), slotsSeen(s, "fake/gross"); a != 1 || b != 0 {
				t.Fatalf("slots_now: eigenes gerät %d, fremder %d", a, b)
			}

			start := time.Now()
			own := <-askSingle(ctx, d, "kurz", protocol.PrivacyTrusted, "fake/gross")
			if own.err != nil || own.ans.Content != "ok von gross" || len(own.ans.Steps) != 1 {
				t.Fatalf("eigenes gerät: %+v %v", own.ans, own.err)
			}
			if took := time.Since(start); took > 2*time.Second {
				t.Fatalf("eigenes gerät wartete %v", took)
			}
			got := <-foreign
			if got.err != nil {
				t.Fatal(got.err)
			}
			want := "ok von gross"
			if second {
				want = "ENTWURF von ersatz"
			}
			if got.ans.Content != want {
				t.Fatalf("antwort des fremden %q, erwartet %q", got.ans.Content, want)
			}
			if st := got.ans.Steps; len(st) != 2 || st[0].Status != protocol.StatusFailed || !strings.Contains(st[0].Error, "abbruch durch anbieter") {
				t.Fatalf("schritte des fremden %+v", st)
			}
		})
	}
}

// TestMemberIsNoOwnDevice: Mitglieder eines Mitgliedsnetzes verdrängen
// nichts (trusted_peers lehnt die Konfiguration dort schon ab).
func TestMemberIsNoOwnDevice(t *testing.T) {
	ctx := t.Context()
	net := newTestNet(t)
	idA, _ := identity.New()
	idB, _ := identity.New()
	a := newTestNodeWith(t, ctx, idA, "a", "qwen", []string{"general"}, 32000, true, net.config(t, idA, "member", nil))
	b := newTestNodeWith(t, ctx, idB, "b", "llama", []string{"general"}, 32000, true, net.config(t, idB, "member", nil))
	if err := b.P2P.Connect(ctx, a.P2P.Addrs()[0]); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return a.P2P.Trusted(idB.ID) })
	if a.P2P.OwnDevice(idB.ID) {
		t.Fatal("mitglied gilt als eigenes gerät")
	}
}

// TestYieldAcrossInstances: Zwei Instanzen auf einem Rechner teilen sich
// yield_lock. Ein Auftrag des Notebooks über die private verdrängt den
// Fremden in der offenen; der bekommt seine Antwort danach.
func TestYieldAcrossInstances(t *testing.T) {
	ctx := t.Context()
	idP, _ := identity.New()
	idO, _ := identity.New()
	idD, _ := identity.New()
	idS, _ := identity.New()
	lock := filepath.Join(t.TempDir(), "vorrang.lock")
	var stuck atomic.Int32
	be := stuckOnce(t, "gross", &stuck)
	rules := func(c *config.Config) {
		c.Cooperation.Selection = "rules"
		c.Tasks.FirstTokenTimeoutS = 0
	}
	instance := func(yields bool) func(*config.Config) {
		return func(c *config.Config) {
			rules(c)
			c.Resources.AcceptPublicTasks = yields
			c.Resources.Hardware.MaxParallelJobs = 1
			c.Resources.YieldLock, c.Resources.Yield = lock, yields
			c.Backends[0].URL = be.URL + "/v1"
		}
	}
	private := newTestNodeWith(t, ctx, idP, "gross", "qwen", []string{"general"}, 32000, true, instance(false), idD)
	open := newTestNodeWith(t, ctx, idO, "gross", "qwen", []string{"general"}, 32000, true, instance(true))
	d := newTestNodeWith(t, ctx, idD, "klein", "mistral", []string{"general"}, 32000, false, rules, idP)
	s := newTestNodeWith(t, ctx, idS, "winzig", "mistral", []string{"general"}, 32000, false, rules)
	if err := d.P2P.Connect(ctx, private.P2P.Addrs()[0]); err != nil {
		t.Fatal(err)
	}
	if err := s.P2P.Connect(ctx, open.P2P.Addrs()[0]); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return slotsSeen(d, "fake/gross") == 1 && slotsSeen(s, "fake/gross") == 1 })

	foreign := askSingle(ctx, s, "LANG", protocol.PrivacyPublic, "fake/gross")
	waitFor(t, func() bool { return stuck.Load() == 1 })
	// Der Auftrag des Notebooks dauert länger als ein Prüfabstand der Sperre.
	own := <-askSingle(ctx, d, "kurz", protocol.PrivacyTrusted, "fake/gross")
	if own.err != nil || own.ans.Content != "ok von gross" {
		t.Fatalf("eigenes gerät: %+v %v", own.ans, own.err)
	}
	if !open.Status().REM.Yielding {
		t.Fatal("offene instanz weicht nicht")
	}
	got := <-foreign
	if got.err != nil || got.ans.Content != "ok von gross" || len(got.ans.Steps) != 2 {
		t.Fatalf("fremder: %+v %v", got.ans, got.err)
	}
}
