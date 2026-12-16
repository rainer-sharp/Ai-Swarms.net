// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package profile

import (
	"math/rand/v2"
	"testing"
)

// TestBanditNeedsEvidence: Ohne genug Rückmeldungen bleibt der Bandit beim
// Regelmuster und erkundet nicht (spec/cooperation.md § 3.5); ab der
// Mindestzahl wählt er selbst.
func TestBanditNeedsEvidence(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 4))
	all := []string{"single", "cascade", "draft_verify_synthesize", "parallel", "parallel_verify"}
	p := Open("")
	sel := Selection{Exploration: 0.5, MinFeedback: 20}
	for pat, n := range choices(p, rng, all, "draft_verify_synthesize", sel, 200) {
		if pat != "draft_verify_synthesize" {
			t.Fatalf("ohne beleg %s %d mal gewählt", pat, n)
		}
	}
	// Regelmuster nicht besetzbar (eine Familie): das aufwendigste besetzbare
	if got := p.ChooseWithin("code.python", []string{"single"}, "draft_verify_synthesize", sel, 0, rng); got != "single" {
		t.Fatalf("nur single besetzbar, gewählt %s", got)
	}
	// 19 objektive Rückmeldungen reichen nicht, die 20. schon; danach wählt
	// der Bandit das günstige, gute Muster
	simulate(t, p, rng, "single", 300, 1, 19)
	if p.Evidence("code.python") != 19 {
		t.Fatalf("beleg %v", p.Evidence("code.python"))
	}
	if got := p.ChooseWithin("code.python", all, "draft_verify_synthesize", sel, 0, rng); got != "draft_verify_synthesize" {
		t.Fatalf("mit 19 rückmeldungen schon %s", got)
	}
	simulate(t, p, rng, "single", 300, 1, 30)
	sel.Exploration = 0
	if c := choices(p, rng, all, "draft_verify_synthesize", sel, 200); c["single"] < 150 {
		t.Fatalf("mit beleg: %v", c)
	}
	// andere Kategorien bleiben ohne Beleg
	if got := p.ChooseWithin("general", all, "draft_verify_synthesize", sel, 0, rng); got != "draft_verify_synthesize" {
		t.Fatalf("general ohne beleg: %s", got)
	}
}

// TestTaskByDigest: Bewertungen ohne Auftrags-ID finden den Auftrag über die
// Prüfsumme der Antwort.
func TestTaskByDigest(t *testing.T) {
	p := Open("")
	st := []Step{{Role: RoleSpecialist, Agent: "a", Family: "qwen", OK: true}}
	p.Record(TaskInfo{ID: "t1", Skill: "general", Pattern: "single", Steps: st, Digest: "abc"})
	p.Record(TaskInfo{ID: "t2", Skill: "general", Pattern: "single", Steps: st, Digest: "abc"})
	if got := p.TaskByDigest("abc"); got != "t2" {
		t.Fatalf("jüngster auftrag erwartet, %q", got)
	}
	if p.TaskByDigest("") != "" || p.TaskByDigest("x") != "" {
		t.Fatal("leere oder fremde prüfsumme gefunden")
	}
}
