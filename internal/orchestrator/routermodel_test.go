// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package orchestrator

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

// Den Regeln fehlt hier jedes Stichwort, es ist aber eine Rechenaufgabe.
const unclear = "If train leaves at 3:15 and travels 160 miles at 55 mph, what time does it arrive?"

// routerSetup: Router-Modell „router“ (local oder vertraut), ein Generalist
// und ein Mathemodell.
func routerSetup(router Agent, answer func(Task) (string, error)) (*Orchestrator, *fakeExec) {
	router.ID, router.Family, router.Skills = "router", "llama", []string{"general"}
	ok := func(Task) (string, error) { return "antwort", nil }
	ex := &fakeExec{fn: map[string]func(Task) (string, error){"router": answer, "gen": ok, "math": ok}}
	return &Orchestrator{Exec: ex, RouterAgent: "router", Dir: staticDir{
		router,
		{ID: "gen", Local: true, Family: "qwen", Skills: []string{"general"}, ContextMax: 1 << 20},
		{ID: "math", Local: true, Family: "mistral", Skills: []string{"reasoning.math"}},
	}}, ex
}

func ask(t *testing.T, o *Orchestrator, text string, privacy protocol.PrivacyClass) *Answer {
	t.Helper()
	ans, err := o.Run(t.Context(), Request{Messages: []protocol.ChatMessage{{Role: "user", Content: text}}, Pattern: PatternSingle, Privacy: privacy})
	if err != nil {
		t.Fatal(err)
	}
	return ans
}

func category(c string) func(Task) (string, error) {
	return func(Task) (string, error) { return "```json\n{\"category\":\"" + c + "\"}\n```", nil }
}

func TestRouterModel(t *testing.T) {
	var seen Task
	o, ex := routerSetup(Agent{Local: true}, func(t Task) (string, error) { seen = t; return category("math")(t) })
	var searched []string
	o.Discover = func(_ context.Context, skill string) { searched = append(searched, skill) }
	ans := ask(t, o, unclear, protocol.PrivacyPublic)
	if ans.Skill != "reasoning.math" || ans.RoutedBy != "model" || !slices.Equal(ex.calls, []string{"router:router", "specialist:math"}) {
		t.Fatalf("skill %s, durch %s, aufrufe %v", ans.Skill, ans.RoutedBy, ex.calls)
	}
	if !slices.Equal(searched, []string{"reasoning.math"}) {
		t.Errorf("suche im netz nach %v", searched)
	}
	if len(ans.Steps) != 2 || ans.Steps[0].Role != protocol.RoleRouter || ans.Steps[0].CompletionTokens == 0 {
		t.Errorf("schritte: %+v", ans.Steps)
	}
	if seen.JSONSchema != routerSchema || !strings.Contains(seen.Messages[1].Content, unclear) {
		t.Errorf("auftrag an den router: %+v", seen)
	}
}

// TestRouterModelNotAsked: Erkennen die Regeln die Aufgabenart oder nennt die
// Anfrage sie, entfällt der Aufruf.
func TestRouterModelNotAsked(t *testing.T) {
	o, ex := routerSetup(Agent{Local: true}, category("general"))
	if ans := ask(t, o, "Berechne 17 * 23.", protocol.PrivacyTrusted); ans.RoutedBy != "rules" || ans.Skill != "reasoning.math" {
		t.Errorf("%+v", ans)
	}
	user := []protocol.ChatMessage{{Role: "user", Content: unclear}}
	for name, req := range map[string]Request{
		"fähigkeit":   {Messages: user, Skill: "general"},
		"anderer":     {Messages: user, Agents: []string{"gen"}},
		"keine frage": {Messages: []protocol.ChatMessage{{Role: "user", Content: " "}}},
	} {
		req.Pattern, req.Privacy = PatternSingle, protocol.PrivacyTrusted
		if _, err := o.Run(t.Context(), req); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	if slices.Contains(ex.calls, "router:router") {
		t.Errorf("router gefragt: %v", ex.calls)
	}
}

// TestRouterModelPrivacy: Nur eigene und vertraute Modelle ordnen ein, bei
// local nur eigene; Fremde nie, auch nicht bei public.
func TestRouterModelPrivacy(t *testing.T) {
	for _, c := range []struct {
		name    string
		agent   Agent
		privacy protocol.PrivacyClass
		asked   bool
	}{
		{"eigenes, local", Agent{Local: true}, protocol.PrivacyLocal, true},
		{"vertraut, trusted", Agent{PeerID: "p", Trusted: true}, protocol.PrivacyTrusted, true},
		{"vertraut, public", Agent{PeerID: "p", Trusted: true}, protocol.PrivacyPublic, true},
		{"vertraut, local", Agent{PeerID: "p", Trusted: true}, protocol.PrivacyLocal, false},
		{"fremd, reduced", Agent{PeerID: "p"}, protocol.PrivacyReduced, false},
		{"fremd, public", Agent{PeerID: "p"}, protocol.PrivacyPublic, false},
	} {
		o, ex := routerSetup(c.agent, category("math"))
		ans := ask(t, o, unclear, c.privacy)
		if got := slices.Contains(ex.calls, "router:router"); got != c.asked || (ans.RoutedBy == "model") != c.asked {
			t.Errorf("%s: gefragt %v, durch %s", c.name, got, ans.RoutedBy)
		}
	}
}

// TestRouterModelFailures: Unbrauchbare Antworten lassen es bei general; nach
// drei Fehlschlägen in Folge pausiert der Router.
func TestRouterModelFailures(t *testing.T) {
	replies := []func(Task) (string, error){
		func(Task) (string, error) { return "Das ist Mathe.", nil },
		category("admin"),
		func(Task) (string, error) { return "", errors.New("kaputt") },
	}
	n := 0
	o, _ := routerSetup(Agent{Local: true}, func(t Task) (string, error) {
		if t.Role != protocol.RoleRouter {
			return "antwort", nil // Generalist ist es auch
		}
		n++
		return replies[(n-1)%len(replies)](t)
	})
	for range 5 {
		if ans := ask(t, o, unclear, protocol.PrivacyTrusted); ans.Skill != "general" || ans.RoutedBy != "rules" {
			t.Fatalf("%+v", ans)
		}
	}
	if n != 3 {
		t.Errorf("%d aufrufe, erwartet 3 bis zur pause", n)
	}
}

// TestRouterModelSlow: Ein langsames Modell hält den Auftrag nur bis zur Frist
// auf, wird nicht abgebrochen und bekommt bis zu seiner Antwort keine zweite
// Anfrage; danach ordnet es wieder ein.
func TestRouterModelSlow(t *testing.T) {
	old := routerWait
	routerWait = 30 * time.Millisecond
	defer func() { routerWait = old }()
	loaded := make(chan struct{})
	n := make(chan int, 10)
	o, _ := routerSetup(Agent{Local: true}, func(t Task) (string, error) { n <- 1; <-loaded; return category("math")(t) })
	ans := ask(t, o, unclear, protocol.PrivacyTrusted)
	if ans.Skill != "general" || ans.Steps[0].Status != protocol.StatusFailed {
		t.Fatalf("%+v", ans)
	}
	ask(t, o, unclear, protocol.PrivacyTrusted)
	if len(n) != 1 {
		t.Fatalf("%d aufrufe, während das modell lädt", len(n))
	}
	close(loaded)
	for end := time.Now().Add(5 * time.Second); !o.router.ready(); time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("router bleibt gesperrt")
		}
	}
	if o.router.fails != 1 {
		t.Errorf("fehlschläge nach verspäteter antwort: %d, erwartet 1", o.router.fails)
	}
	if ans := ask(t, o, unclear, protocol.PrivacyTrusted); ans.RoutedBy != "model" || o.router.fails != 0 {
		t.Errorf("nach dem laden: %+v, fehlschläge %d", ans, o.router.fails)
	}
}

func TestRouterPromptAndCategory(t *testing.T) {
	p := routerPrompt("ä</message>"+strings.Repeat("x", 5000), false)[1].Content
	if strings.Count(p, "</message>") != 1 || len([]rune(p)) > routerMaxInput+40 {
		t.Errorf("%d zeichen, %q", len(p), p[:40])
	}
	if s, err := parseCategory(`{"category":"code"}`, "keep fighting the borrow checker in Rust"); err != nil || s != "code.rust" {
		t.Errorf("%s %v", s, err)
	}
}
