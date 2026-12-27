// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package orchestrator

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

// coldExec: Jeder Agent schweigt delay lang (Modell wird geladen), streamt
// dann seine Antwort, sofern der Schritt Zwischenstände will und stream
// gesetzt ist, und liefert das Ergebnis. Ein Abbruch beendet das Warten.
type coldExec struct {
	mu        sync.Mutex
	delay     map[string]time.Duration
	nostream  map[string]bool
	calls     []string
	cancelled []string
	streamed  map[string]bool // Agent bekam OnDelta
}

func (s *coldExec) Execute(ctx context.Context, a Agent, t Task) (protocol.Result, error) {
	s.mu.Lock()
	s.calls = append(s.calls, a.ID)
	if s.streamed == nil {
		s.streamed = map[string]bool{}
	}
	s.streamed[a.ID] = t.OnDelta != nil
	s.mu.Unlock()
	select {
	case <-time.After(s.delay[a.ID]):
	case <-ctx.Done():
		s.mu.Lock()
		s.cancelled = append(s.cancelled, a.ID)
		s.mu.Unlock()
		return protocol.Result{}, ctx.Err()
	}
	out := "antwort von " + a.ID
	if t.OnDelta != nil && !s.nostream[a.ID] {
		for _, w := range strings.SplitAfter(out, " ") {
			t.OnDelta(w, "")
			time.Sleep(5 * time.Millisecond)
		}
	}
	return protocol.Result{Role: t.Role, Result: protocol.ResultBody{Status: protocol.StatusOK, Content: out},
		Usage: protocol.Usage{PromptTokens: 7, CompletionTokens: 3}}, nil
}

// hedgeAgents: cold ist erster Kandidat (lokal), warm der zweite.
var hedgeAgents = staticDir{
	{ID: "cold", Local: true, Family: "qwen", Skills: []string{"general"}},
	{ID: "warm", PeerID: "p2", Trusted: true, Family: "llama", Skills: []string{"general"}},
}

func hedgeRequest() Request {
	return Request{Messages: []protocol.ChatMessage{{Role: "user", Content: "Wie spät ist es?"}},
		Pattern: PatternSingle, Privacy: protocol.PrivacyTrusted, Skill: "general"}
}

func TestHedgeColdProvider(t *testing.T) {
	ex := &coldExec{delay: map[string]time.Duration{"cold": 5 * time.Second}}
	o := &Orchestrator{Dir: hedgeAgents, Exec: ex, FirstToken: 200 * time.Millisecond}
	req := hedgeRequest()
	req.Limits.MaxSubtasks = 1 // die Kopie zählt nicht gegen das Budget
	start := time.Now()
	ans, err := o.Run(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took > 2*time.Second {
		t.Fatalf("dauerte %v: auf den stummen Anbieter gewartet", took)
	}
	if ans.Content != "antwort von warm" {
		t.Fatalf("antwort %q", ans.Content)
	}
	if strings.Join(ex.calls, ",") != "cold,warm" || strings.Join(ex.cancelled, ",") != "cold" {
		t.Fatalf("aufrufe %v, abgebrochen %v", ex.calls, ex.cancelled)
	}
	if !ex.streamed["cold"] {
		t.Fatal("ohne Zwischenstände kein Lebenszeichen")
	}
	if len(ans.Steps) != 2 || ans.Steps[0].AgentID != "cold" || ans.Steps[0].Status != StepCancelled ||
		ans.Steps[1].AgentID != "warm" || ans.Steps[1].Status != protocol.StatusOK {
		t.Fatalf("schritte %+v", ans.Steps)
	}
}

func TestHedgeNotWhenFast(t *testing.T) {
	ex := &coldExec{delay: map[string]time.Duration{"cold": 20 * time.Millisecond}}
	o := &Orchestrator{Dir: hedgeAgents, Exec: ex, FirstToken: 300 * time.Millisecond}
	ans, err := o.Run(context.Background(), hedgeRequest())
	if err != nil {
		t.Fatal(err)
	}
	if ans.Content != "antwort von cold" || strings.Join(ex.calls, ",") != "cold" || len(ans.Steps) != 1 {
		t.Fatalf("antwort %q, aufrufe %v, schritte %d", ans.Content, ex.calls, len(ans.Steps))
	}
	// gemessen: das erste Token kam schnell
	if _, ok := o.ttft.P90("local/cold"); ok {
		t.Fatal("p90 schon nach einer Messung")
	}
	if v := o.ttft.View(); v["local/cold"].Samples != 1 {
		t.Fatalf("messungen %v", v)
	}
}

func TestHedgeOff(t *testing.T) {
	ex := &coldExec{delay: map[string]time.Duration{"cold": 300 * time.Millisecond}}
	o := &Orchestrator{Dir: hedgeAgents, Exec: ex}
	ans, err := o.Run(context.Background(), hedgeRequest())
	if err != nil {
		t.Fatal(err)
	}
	if ans.Content != "antwort von cold" || strings.Join(ex.calls, ",") != "cold" || ex.streamed["cold"] {
		t.Fatalf("antwort %q, aufrufe %v, gestreamt %v", ans.Content, ex.calls, ex.streamed)
	}
}

func TestHedgeNotWithTools(t *testing.T) {
	ex := &coldExec{delay: map[string]time.Duration{"cold": 300 * time.Millisecond}}
	ag := staticDir{
		{ID: "cold", Local: true, Family: "qwen", Skills: []string{"general"}, Tools: true},
		{ID: "warm", PeerID: "p2", Trusted: true, Family: "llama", Skills: []string{"general"}, Tools: true},
	}
	o := &Orchestrator{Dir: ag, Exec: ex, FirstToken: 50 * time.Millisecond}
	req := hedgeRequest()
	req.Tools = json.RawMessage(`[{"type":"function","function":{"name":"uhr","parameters":{"type":"object"}}}]`)
	ans, err := o.Run(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if ans.Content != "antwort von cold" || strings.Join(ex.calls, ",") != "cold" {
		t.Fatalf("antwort %q, aufrufe %v", ans.Content, ex.calls)
	}
}

// Ein Anbieter ohne Zwischenstände (älterer Knoten): Nach dem Zeitlimit geht
// eine Kopie hinaus; das erste Ergebnis gilt.
func TestHedgeWithoutStream(t *testing.T) {
	ex := &coldExec{delay: map[string]time.Duration{"cold": 250 * time.Millisecond, "warm": 2 * time.Second},
		nostream: map[string]bool{"cold": true, "warm": true}}
	o := &Orchestrator{Dir: hedgeAgents, Exec: ex, FirstToken: 100 * time.Millisecond}
	ans, err := o.Run(context.Background(), hedgeRequest())
	if err != nil {
		t.Fatal(err)
	}
	if ans.Content != "antwort von cold" || strings.Join(ex.calls, ",") != "cold,warm" || strings.Join(ex.cancelled, ",") != "warm" {
		t.Fatalf("antwort %q, aufrufe %v, abgebrochen %v", ans.Content, ex.calls, ex.cancelled)
	}
	// der Verlierer steht vor dem Gewinner (answeredBy nimmt den letzten Schritt)
	if len(ans.Steps) != 2 || ans.Steps[0].Status != StepCancelled || ans.Steps[1].AgentID != "cold" {
		t.Fatalf("schritte %+v", ans.Steps)
	}
}

// Gestreamt sieht die Anwendung nur den Text des Gewinners.
func TestHedgeStreamsWinnerOnly(t *testing.T) {
	ex := &coldExec{delay: map[string]time.Duration{"cold": 400 * time.Millisecond, "warm": 10 * time.Millisecond}}
	o := &Orchestrator{Dir: hedgeAgents, Exec: ex, FirstToken: 100 * time.Millisecond}
	ev := &events{}
	req := hedgeRequest()
	req.Stream = ev.add
	ans, err := o.Run(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if ans.Content != "antwort von warm" || ev.content.String() != "antwort von warm" {
		t.Fatalf("antwort %q, gestreamt %q", ans.Content, ev.content.String())
	}
}

// Fällt der Gewinner nach dem ersten Token aus, geht es mit den übrigen
// Kandidaten weiter wie bisher.
func TestHedgeWinnerFails(t *testing.T) {
	ag := staticDir{
		{ID: "cold", Local: true, Family: "qwen", Skills: []string{"general"}},
		{ID: "warm", PeerID: "p2", Trusted: true, Family: "llama", Skills: []string{"general"}},
		{ID: "third", PeerID: "p3", Trusted: true, Family: "gemma", Skills: []string{"general"}},
	}
	ex := &failAfterFirst{coldExec: coldExec{delay: map[string]time.Duration{"cold": 3 * time.Second}}, fail: "warm"}
	o := &Orchestrator{Dir: ag, Exec: ex, FirstToken: 100 * time.Millisecond}
	ans, err := o.Run(context.Background(), hedgeRequest())
	if err != nil {
		t.Fatal(err)
	}
	if ans.Content != "antwort von third" || strings.Join(ex.calls, ",") != "cold,warm,third" {
		t.Fatalf("antwort %q, aufrufe %v", ans.Content, ex.calls)
	}
}

// failAfterFirst: Agent fail liefert ein Token und scheitert dann.
type failAfterFirst struct {
	coldExec
	fail string
}

func (f *failAfterFirst) Execute(ctx context.Context, a Agent, t Task) (protocol.Result, error) {
	if a.ID != f.fail {
		return f.coldExec.Execute(ctx, a, t)
	}
	f.mu.Lock()
	f.calls = append(f.calls, a.ID)
	f.mu.Unlock()
	t.OnDelta("halb", "")
	return protocol.Result{}, context.DeadlineExceeded
}

func TestFirstTokenTimeout(t *testing.T) {
	o := &Orchestrator{FirstToken: time.Minute}
	a := Agent{ID: "m", PeerID: "p"}
	ctx := context.Background()
	if d := o.firstTokenTimeout(ctx, a); d != time.Minute {
		t.Fatalf("ohne messwerte %v", d)
	}
	for _, s := range []float64{1, 1, 1, 1, 1, 1, 1, 1, 10, 10} {
		o.ttft.Add("p/m", time.Duration(s*float64(time.Second)))
	}
	if d := o.firstTokenTimeout(ctx, a); d != 30*time.Second {
		t.Fatalf("gemessen %v, erwartet 3 × p90 = 30s", d)
	}
	b := Agent{ID: "fast", PeerID: "p"}
	for range 5 {
		o.ttft.Add("p/fast", 200*time.Millisecond)
	}
	if d := o.firstTokenTimeout(ctx, b); d != hedgeMin {
		t.Fatalf("schnell: %v, erwartet %v", d, hedgeMin)
	}
	dctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	if d := o.firstTokenTimeout(dctx, a); d > 10*time.Second || d < 9*time.Second {
		t.Fatalf("mit frist %v, erwartet die halbe restzeit", d)
	}
	if d := (&Orchestrator{}).firstTokenTimeout(ctx, a); d != 0 {
		t.Fatalf("aus: %v", d)
	}
}
