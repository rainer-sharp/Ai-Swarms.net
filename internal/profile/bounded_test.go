// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package profile

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Viele wechselnde Agenten: Das Profil bleibt begrenzt, eigene und zuletzt
// beurteilte Agenten bleiben erhalten.
func TestAgentsBounded(t *testing.T) {
	p := Open("")
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	p.now = func() time.Time { return now }
	rate := func(agent string) {
		t.Helper()
		now = now.Add(time.Second)
		id := fmt.Sprint(now.Unix())
		p.Record(TaskInfo{ID: id, Skill: "general", Pattern: "single", Steps: []Step{{Agent: agent, Family: "qwen", Role: RoleSpecialist, OK: true}}})
		if err := p.Feedback(Feedback{TaskID: id, Good: true, Objective: true}); err != nil {
			t.Fatal(err)
		}
	}
	peer := func(i int) string { return AgentKey(fmt.Sprintf("peer%d", i), "a") }
	own, regular := AgentKey("", "a"), AgentKey("regular", "a")
	rate(own)
	const peers = maxAgents + 500
	for i := range peers {
		rate(peer(i))
		if i%1000 == 0 {
			rate(regular)
		}
		if len(p.agents) > maxAgents {
			t.Fatalf("%d agenten nach %d peers", len(p.agents), i+1)
		}
	}
	for agent, want := range map[string]bool{own: true, regular: true, peer(peers - 1): true, peer(0): false} {
		if got := p.agents[agent] != nil; got != want {
			t.Errorf("%s vorhanden: %v, erwartet %v", agent, got, want)
		}
	}
}

// Eine Datei älterer Versionen ohne "at" und mit zu vielen Agenten: Beim
// Laden zählt die letzte Partie.
func TestOpenTrimsOldFile(t *testing.T) {
	type rating struct {
		R       float64   `json:"r"`
		Updated time.Time `json:"updated"`
	}
	agents := map[string]any{"null/a": nil}
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	const n = maxAgents + 300
	for i := range n {
		agents[fmt.Sprintf("peer%d/a", i)] = map[string]any{"skills": map[string]rating{"general": {1500, start.Add(time.Duration(i) * time.Minute)}}}
	}
	data, err := json.Marshal(map[string]any{"version": 1, "agents": agents})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "profile.json")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	p := Open(path)
	if len(p.agents) != maxAgents {
		t.Fatalf("%d agenten, erwartet %d", len(p.agents), maxAgents)
	}
	if p.agents["peer299/a"] != nil || p.agents["peer300/a"] == nil {
		t.Fatal("nicht die ältesten gelöscht")
	}
}

// Ein Prüfer ohne objektiv geprüfte Urteile bekommt keinen leeren Eintrag.
func TestRecordCreatesNoEmptyVerifier(t *testing.T) {
	p := Open("")
	p.Record(TaskInfo{ID: "1", Skill: "general", Steps: []Step{
		{Agent: "a/1", Family: "x", Role: RoleSpecialist, OK: true},
		{Agent: "b/1", Family: "y", Role: RoleVerifier, OK: true, Verdict: "ok"}}})
	if len(p.agents) != 0 {
		t.Fatalf("einträge ohne beurteilung: %d", len(p.agents))
	}
}
