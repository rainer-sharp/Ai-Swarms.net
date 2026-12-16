// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package node

import (
	"context"
	mrand "math/rand/v2"
	"strings"
	"testing"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/config"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/identity"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/orchestrator"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/profile"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

func TestCanaryTasks(t *testing.T) {
	rng := mrand.New(mrand.NewPCG(1, 2))
	wrong := 0
	for range 200 {
		k := newCanary(rng, "general", false)
		if len(k.messages) != 1 || k.messages[0].Role != "user" || k.schema != "" {
			t.Fatalf("ersteller-kanarie: %+v", k)
		}
		v := newCanary(rng, "reasoning.math", true)
		if v.schema == "" || !strings.Contains(v.messages[len(v.messages)-1].Content, "entwurf") {
			t.Fatalf("prüfer-kanarie ohne schema oder entwurf: %+v", v)
		}
		if !v.draftCorrect {
			wrong++
		}
	}
	if wrong < 70 || wrong > 130 {
		t.Fatalf("falsche entwürfe: %d von 200", wrong)
	}
	for in, want := range map[string]int64{
		"13672": 13672, "Das Ergebnis ist 13.672.": 13672, "= 13,672": 13672, "13 672": 13672,
		"347 × 29 = 10063": 10063, "-5": -5, "Ergebnis: 2 Äpfel und 7": 7,
	} {
		if got, ok := lastNumber(in); !ok || got != want {
			t.Errorf("lastNumber(%q) = %d, %v; erwartet %d", in, got, ok, want)
		}
	}
	if _, ok := lastNumber("keine zahl"); ok {
		t.Error("zahl ohne ziffern erkannt")
	}
}

// TestCanaryRecordsObjectiveSignal: Mit bandit schickt der Koordinator nach
// einem echten Teilauftrag eine Kanarie an den vertrauten Anbieter; dessen
// falsche Antwort (das Test-Backend rechnet nicht) landet als objektive
// Niederlage im Profil. Ohne bandit gehen keine Kanarien hinaus.
func TestCanaryRecordsObjectiveSignal(t *testing.T) {
	for _, bandit := range []bool{true, false} {
		ctx, cancel := context.WithCancel(context.Background())
		idA, _ := identity.New()
		idB, _ := identity.New()
		a := newTestNodeWith(t, ctx, idA, "eigen", "mistral", []string{"code.go"}, 32000, false, func(c *config.Config) {
			c.Cooperation.Selection = "rules"
			if bandit {
				c.Cooperation.Selection = "bandit"
			}
			c.Cooperation.CanaryRate, c.Cooperation.CanaryNewcomerRate = 1, 1
		}, idB)
		b := newTestNode(t, ctx, idB, "rechner", "qwen", []string{"general"}, 32000, true, idA)
		if err := a.P2P.Connect(ctx, b.P2P.Addrs()[0]); err != nil {
			t.Fatal(err)
		}
		waitFor(t, func() bool { return len(a.Agents()) == 2 })
		if _, err := a.Ask(ctx, orchestrator.Request{Messages: []protocol.ChatMessage{{Role: "user", Content: "Hallo"}},
			Pattern: orchestrator.PatternSingle, Skill: "general", Agents: []string{"fake/rechner"}}); err != nil {
			t.Fatal(err)
		}
		key := profile.AgentKey(idB.ID.String(), "fake/rechner")
		games := func() float64 {
			for _, v := range a.Profile.Snapshot() {
				if v.Agent == key {
					return v.Skills["general"].Games
				}
			}
			return 0
		}
		if bandit {
			// echter Auftrag ohne Rückmeldung zählt nicht; die Kanarie schon
			waitFor(t, func() bool { return games() >= 1 })
			for _, v := range a.Profile.Snapshot() {
				if v.Agent == key && v.Skills["general"].R >= 1500 {
					t.Fatalf("falsche kanarien-antwort nicht als niederlage verbucht: %+v", v.Skills["general"])
				}
			}
			if b.calls.Load() < 2 {
				t.Fatalf("anbieter bekam %d aufrufe, erwartet auftrag plus kanarie", b.calls.Load())
			}
		} else if time.Sleep(500 * time.Millisecond); games() != 0 || b.calls.Load() != 1 {
			t.Fatalf("ohne bandit kanarie gesendet: partien %v, aufrufe %d", games(), b.calls.Load())
		}
		cancel()
	}
}

// TestCanaryTimeout: Standard 3 Minuten, sonst cooperation.canary_timeout_s.
func TestCanaryTimeout(t *testing.T) {
	n := &Node{Cfg: config.Default()}
	if d := n.canaryTimeout(); d != 3*time.Minute {
		t.Fatalf("standard %v", d)
	}
	n.Cfg.Cooperation.CanaryTimeoutS = 0
	if d := n.canaryTimeout(); d != defaultCanaryTimeout {
		t.Fatalf("ohne angabe %v", d)
	}
	n.Cfg.Cooperation.CanaryTimeoutS = 600
	if d := n.canaryTimeout(); d != 10*time.Minute {
		t.Fatalf("600 s: %v", d)
	}
}
