// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package node

import (
	"context"
	"encoding/json"
	mrand "math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/config"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/identity"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/orchestrator"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/profile"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/sandbox"
)

// TestCodeCanaryMatchesPython: Für viele zufällige Kanarien rechnet der
// erzeugte Python-Entwurf in der Sandbox genau die Werte, die Go erwartet;
// falsche Entwürfe für Prüfer bestehen nicht.
func TestCodeCanaryMatchesPython(t *testing.T) {
	if err := sandbox.Available(); err != nil {
		t.Skip(err)
	}
	rng := mrand.New(mrand.NewPCG(7, 7))
	for i := range 40 {
		k := newCodeCanary(rng, true)
		var all strings.Builder
		for _, m := range k.messages {
			all.WriteString(m.Content)
		}
		if k.skill != codeCanarySkill || k.entry != "transform" || len(k.cases) < 10 || !strings.Contains(all.String(), "```python") {
			t.Fatalf("kanarie %d unvollständig: %+v", i, k)
		}
		// der Entwurf steht im letzten Python-Block der Prüferanfrage
		blocks := pyBlockRe.FindAllStringSubmatch(all.String(), -1)
		draft := blocks[len(blocks)-1][1]
		if !strings.Contains(draft, "def transform") {
			t.Fatalf("kein entwurf: %q", draft)
		}
		r, err := sandbox.CheckIO(context.Background(), draft, "transform", k.cases, sandbox.Limits{})
		if err != nil {
			t.Fatal(err)
		}
		if r.Passed != k.draftCorrect {
			var in []string
			for _, c := range k.cases {
				in = append(in, string(c.Args[0]))
			}
			t.Fatalf("kanarie %d: entwurf bestanden %v, richtig %v (%s)\n%s\neingaben %v", i, r.Passed, k.draftCorrect, r.Detail, draft, in)
		}
	}
}

func TestCodeCanaryCases(t *testing.T) {
	k := newCodeCanary(mrand.New(mrand.NewPCG(1, 2)), false)
	if k.messages[0].Role != "user" || k.schema != "" || len(k.cases) == 0 {
		t.Fatalf("%+v", k)
	}
	var s string
	if err := json.Unmarshal(k.cases[0].Args[0], &s); err != nil || s != "" {
		t.Fatalf("erster fall soll die leere zeichenkette sein: %q %v", s, err)
	}
	if got := extractPython("text\n```python\nx = 1\n```\n```python\ndef f():\n    return 2\n```"); !strings.Contains(got, "def f") {
		t.Fatalf("längster block: %q", got)
	}
}

// TestCodeCanaryRecordsSignal: Ein Anbieter mit code.python bekommt eine
// Code-Kanarie; seine Antwort (das Test-Backend schreibt keinen Code) zählt
// als objektive Niederlage in code.python.
func TestCodeCanaryRecordsSignal(t *testing.T) {
	if err := sandbox.Available(); err != nil {
		t.Skip(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	idA, _ := identity.New()
	idB, _ := identity.New()
	a := newTestNodeWith(t, ctx, idA, "eigen", "mistral", []string{"code.go"}, 32000, false, func(c *config.Config) {
		c.Cooperation.Selection = "bandit"
		c.Cooperation.CanaryRate, c.Cooperation.CanaryNewcomerRate = 1, 1
	}, idB)
	b := newTestNode(t, ctx, idB, "coder", "qwen", []string{"code.python"}, 32000, true, idA)
	if err := a.P2P.Connect(ctx, b.P2P.Addrs()[0]); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return len(a.Agents()) == 2 })
	if _, err := a.Ask(ctx, orchestrator.Request{Messages: []protocol.ChatMessage{{Role: "user", Content: "Schreib Code"}},
		Pattern: orchestrator.PatternSingle, Skill: "code.python", Agents: []string{"fake/coder"}}); err != nil {
		t.Fatal(err)
	}
	key := profile.AgentKey(idB.ID.String(), "fake/coder")
	var st profile.Rating
	waitFor(t, func() bool {
		for _, v := range a.Profile.Snapshot() {
			if v.Agent == key {
				st = v.Skills[codeCanarySkill]
			}
		}
		return st.Games >= 1
	})
	if st.R >= 1500 {
		t.Fatalf("falsche code-antwort nicht als niederlage verbucht: %+v", st)
	}
}

// TestCanarySkills: Ein Generalist bekommt Kanarien auch in Fähigkeiten, die
// nur andere angeben; ein Spezialist nur in seinen.
func TestCanarySkills(t *testing.T) {
	chef := orchestrator.Agent{ID: "chef", Skills: []string{"general"}}
	coder := orchestrator.Agent{ID: "coder", Skills: []string{codeCanarySkill}}
	math := orchestrator.Agent{ID: "math", Skills: []string{"reasoning.math"}}
	code := []string{}
	if sandbox.Available() == nil {
		code = append(code, codeCanarySkill)
	}
	for _, c := range []struct {
		a    orchestrator.Agent
		all  []orchestrator.Agent
		want []string
	}{
		{chef, []orchestrator.Agent{chef}, []string{"general"}},
		{chef, []orchestrator.Agent{chef, coder, math}, append([]string{"general", "reasoning.math"}, code...)},
		{math, []orchestrator.Agent{chef, coder, math}, []string{"reasoning.math"}},
		{coder, []orchestrator.Agent{chef, coder, math}, code},
	} {
		if got := canarySkills(c.a, c.all); !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, erwartet %v", c.a.ID, got, c.want)
		}
	}
}
