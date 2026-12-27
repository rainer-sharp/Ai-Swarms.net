// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package orchestrator

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"
)

func loadedAgent(peer, model string, loaded *bool) Agent {
	return Agent{ID: "s/" + model, PeerID: peer, Trusted: true, Family: model, Skills: []string{"general"}, Loaded: loaded, LoadedAt: time.Now()}
}

func peerOrder(as []Agent) string {
	var out []string
	for _, a := range as {
		out = append(out, a.PeerID)
	}
	return strings.Join(out, " ")
}

func TestPreferLoaded(t *testing.T) {
	yes, no := new(true), new(false)
	busy := loadedAgent("busy", "x", yes)
	busy.Busy = true
	weak := loadedAgent("schwach", "x", yes)
	as := []Agent{loadedAgent("kalt", "x", no), loadedAgent("anderes", "y", no), loadedAgent("unbekannt", "x", nil), loadedAgent("anderes2", "z", yes), loadedAgent("warm", "x", yes), weak, busy}
	r := &run{o: &Orchestrator{}}
	fit := func(a Agent) float64 {
		if a.PeerID == "schwach" {
			return 0
		}
		return 1
	}
	r.preferLoaded(as, fit)
	// Andere Modelle, schlechter Geeignete und Ausgelastete behalten ihren Platz.
	if got := peerOrder(as); got != "warm anderes unbekannt anderes2 kalt schwach busy" {
		t.Fatal(got)
	}
	r.preferLoaded(as, fit)
	if got := peerOrder(as); got != "warm anderes unbekannt anderes2 kalt schwach busy" {
		t.Fatalf("nicht stabil: %s", got)
	}
}

// Jede Auswahl für Chat berücksichtigt geladene Modelle.
func TestLoadedInSelections(t *testing.T) {
	cold, warm := loadedAgent("kalt", "x", new(false)), loadedAgent("warm", "x", new(true))
	cold.Strength = 5
	warm.Strength = 5
	r := &run{o: &Orchestrator{Dir: staticDir{cold, warm}}, req: hedgeRequest()}
	for name, got := range map[string][]Agent{
		"ersteller": r.candidates("general", false, nil), "prüfer": r.verifierCandidates(nil), "koordinator": r.coordinators(),
		"kaskade billig": r.cheapFirst([]Agent{cold, warm}), "kaskade beste": r.bestFirst([]Agent{cold, warm}, Agent{ID: "weg"}),
	} {
		if peerOrder(got) != "warm kalt" {
			t.Errorf("%s: %s", name, peerOrder(got))
		}
	}
}

// Ein erstes Token zählt mehr als eine ältere Angabe, eine neuere hebt es auf.
func TestLoadedOwnObservation(t *testing.T) {
	a := loadedAgent("p", "x", new(false))
	o := &Orchestrator{}
	if o.loadedRank(a) != 2 {
		t.Fatal("nicht geladen erwartet")
	}
	done := o.load.begin(a)
	time.Sleep(time.Millisecond)
	o.firstToken(a, time.Second)
	done()
	if o.loadedRank(a) != 0 {
		t.Fatal("nach erstem token nicht geladen")
	}
	time.Sleep(time.Millisecond)
	a.LoadedAt = time.Now()
	if o.loadedRank(a) != 2 {
		t.Fatal("neuere angabe zählt nicht")
	}
}

func TestSpareOrder(t *testing.T) {
	busy := loadedAgent("busy", "x", new(true))
	busy.Busy = true
	cold, unknown, other := loadedAgent("kalt", "x", new(false)), loadedAgent("unbekannt", "x", nil), loadedAgent("anderes", "y", new(true))
	in := []Agent{cold, busy, unknown, other}
	r := &run{o: &Orchestrator{}}
	if got := peerOrder(r.spareOrder(in)); got != "unbekannt anderes kalt busy" {
		t.Fatal(got)
	}
	if peerOrder(in) != "kalt busy unbekannt anderes" {
		t.Fatal("eingabe verändert")
	}
}

// Die Ersatzanfrage geht am zweiten kalten Anbieter vorbei an ein anderes,
// geladenes Modell; gibt es nur kalte, wie bisher an den nächsten.
func TestHedgeSkipsColdSpare(t *testing.T) {
	for _, c := range []struct {
		third *bool
		want  string
	}{{new(true), "s/x,s/z"}, {new(false), "s/x,s/y"}} {
		first, second, third := loadedAgent("p1", "x", new(false)), loadedAgent("p2", "y", new(false)), loadedAgent("p3", "z", c.third)
		first.Strength, second.Strength, third.Strength = 9, 6, 3
		ex := &coldExec{delay: map[string]time.Duration{"s/x": 3 * time.Second}}
		o := &Orchestrator{Dir: staticDir{first, second, third}, Exec: ex, FirstToken: 200 * time.Millisecond}
		if _, err := o.Run(context.Background(), hedgeRequest()); err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(slices.Clone(ex.calls), ","); got != c.want {
			t.Errorf("aufrufe %s, erwartet %s", got, c.want)
		}
	}
}
