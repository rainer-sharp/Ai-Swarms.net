// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package orchestrator

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

// TestThinkingBySpeed: Auf Tempostufe 1 antwortet nur der Prüfer ohne
// Nachdenken, ab Stufe 2 auch die Synthese; Ersteller denken immer. Die
// Schritte tragen thinking: off, der Denkbereich sagt es.
func TestThinkingBySpeed(t *testing.T) {
	for _, tc := range []struct {
		speed int
		want  map[protocol.Role]string
	}{
		{0, map[protocol.Role]string{}},
		{1, map[protocol.Role]string{protocol.RoleVerifier: "off"}},
		{2, map[protocol.Role]string{protocol.RoleVerifier: "off", protocol.RoleSynthesizer: "off"}},
		{5, map[protocol.Role]string{protocol.RoleVerifier: "off", protocol.RoleSynthesizer: "off"}},
	} {
		var mu sync.Mutex
		sent := map[protocol.Role]string{}
		rec := func(out string) func(Task) (string, error) {
			return func(t Task) (string, error) {
				mu.Lock()
				sent[t.Role] = t.Limits.Thinking
				mu.Unlock()
				return out, nil
			}
		}
		ex := &fakeExec{fn: map[string]func(Task) (string, error){
			"coder": rec("def f(): return 1"),
			"llama": rec(`{"verdict":"issues","issues":["fehlender test"],"confidence":0.7}`),
			"local": rec("korrigiert"),
		}}
		var stream strings.Builder
		o := &Orchestrator{Dir: agents, Exec: ex, Speed: func(skill string) int {
			if skill != "code.python" {
				t.Errorf("tempostufe für %q erfragt", skill)
			}
			return tc.speed
		}}
		ans, err := o.Run(context.Background(), Request{
			Messages: []protocol.ChatMessage{{Role: "user", Content: "Schreibe eine Python-Funktion"}},
			Pattern:  PatternDraftVerify, Privacy: protocol.PrivacyTrusted,
			Stream: func(e Event) { stream.WriteString(e.Text) },
		})
		if err != nil {
			t.Fatal(err)
		}
		if ans.Speed != tc.speed {
			t.Errorf("stufe %d: antwort nennt %d", tc.speed, ans.Speed)
		}
		for _, role := range []protocol.Role{protocol.RoleSpecialist, protocol.RoleVerifier, protocol.RoleSynthesizer} {
			if sent[role] != tc.want[role] {
				t.Errorf("stufe %d, %s: thinking %q, erwartet %q", tc.speed, role, sent[role], tc.want[role])
			}
		}
		for _, s := range ans.Steps {
			if s.Thinking != tc.want[s.Role] {
				t.Errorf("stufe %d, schritt %s: %q", tc.speed, s.Role, s.Thinking)
			}
		}
		if got := strings.Contains(stream.String(), "ohne Nachdenken"); got != (tc.speed > 0) {
			t.Errorf("stufe %d: denkbereich %q", tc.speed, stream.String())
		}
	}
}

// TestChoiceRemaining: Der Bandit erfährt die Zeit bis zur Frist.
func TestChoiceRemaining(t *testing.T) {
	ex := &fakeExec{fn: map[string]func(Task) (string, error){
		"local": func(Task) (string, error) { return "ok", nil },
	}}
	var got time.Duration
	o := &Orchestrator{Dir: staticDir{{ID: "local", Local: true, Family: "mistral", Skills: []string{"general"}}}, Exec: ex,
		Choose: func(c Choice) Pattern { got = c.Remaining; return PatternSingle }}
	_, err := o.Run(context.Background(), Request{Messages: []protocol.ChatMessage{{Role: "user", Content: "Hallo"}},
		Privacy: protocol.PrivacyLocal, Limits: protocol.Limits{Deadline: time.Now().Add(90 * time.Second)}})
	if err != nil {
		t.Fatal(err)
	}
	if got < 80*time.Second || got > 90*time.Second {
		t.Fatalf("restzeit %v", got)
	}
}
