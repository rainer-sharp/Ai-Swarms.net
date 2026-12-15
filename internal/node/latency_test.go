// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package node

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/config"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/identity"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/orchestrator"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

// TestThinkingOffReachesProvider: limits.thinking geht mit dem Teilauftrag
// an den Anbieter, und dessen Backend bekommt enable_thinking: false.
func TestThinkingOffReachesProvider(t *testing.T) {
	ctx := t.Context()
	idA, _ := identity.New()
	idB, _ := identity.New()
	a := newTestNode(t, ctx, idA, "qwen-chat", "qwen", []string{"general"}, 8000, false, idB)
	b := newTestNode(t, ctx, idB, "llama-chat", "llama", []string{"general"}, 8000, true, idA)
	if err := a.P2P.Connect(ctx, b.P2P.Addrs()[0]); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return len(a.Agents()) == 2 })
	var remote orchestrator.Agent
	for _, x := range a.Agents() {
		if !x.Local {
			remote = x
		}
	}
	task := func(thinking string) orchestrator.Task {
		return orchestrator.Task{TaskID: "t", SubtaskID: "s" + thinking, Role: protocol.RoleVerifier, Skill: "general",
			Limits:   protocol.Limits{PrivacyClass: protocol.PrivacyTrusted, Thinking: thinking},
			Messages: []protocol.ChatMessage{{Role: "user", Content: "Prüfe das"}}}
	}
	res, err := a.P2P.Execute(ctx, remote, task(protocol.ThinkingOff))
	if err != nil || !strings.HasPrefix(res.Result.Content, "OHNE NACHDENKEN") {
		t.Fatalf("ohne nachdenken: %v %q", err, res.Result.Content)
	}
	res, err = a.P2P.Execute(ctx, remote, task(""))
	if err != nil || strings.HasPrefix(res.Result.Content, "OHNE NACHDENKEN") {
		t.Fatalf("mit nachdenken: %v %q", err, res.Result.Content)
	}
}

// TestLatencyRecorded: Mit Bandit und latency_p90_s zählt jeder Chat-Auftrag
// für den Latenz-Regler, ein Auftrag mit Werkzeugen nicht; der Zustand steht
// in GET /api/profile.
func TestLatencyRecorded(t *testing.T) {
	ctx := t.Context()
	id, _ := identity.New()
	a := newTestNodeWith(t, ctx, id, "qwen-chat", "qwen", []string{"general"}, 8000, false, func(c *config.Config) {
		c.Cooperation.Selection = "bandit"
		c.Cooperation.Targets = map[string]config.Target{"general": {LatencyP90S: 20}}
		c.Backends[0].Models[0].Tools = true
	})
	ask := func(tools string) {
		t.Helper()
		req := orchestrator.Request{Messages: []protocol.ChatMessage{{Role: "user", Content: "Hallo"}}, Privacy: protocol.PrivacyLocal}
		if tools != "" {
			req.Tools = json.RawMessage(tools)
		}
		if _, err := a.Ask(ctx, req); err != nil {
			t.Fatal(err)
		}
	}
	for range 3 {
		ask("")
	}
	ask(`[{"type":"function","function":{"name":"read_file","parameters":{"type":"object"}}}]`)
	c := a.Profile.Controls()["general"].Latency
	if len(c.Window) != 3 || c.Target != 20 || c.Level != 0 {
		t.Fatalf("regler %+v", c)
	}
	data, _ := json.Marshal(a.ProfileJSON())
	if !strings.Contains(string(data), `"latency":{"target":20,"window":[`) {
		t.Fatalf("profil: %s", data)
	}
}
