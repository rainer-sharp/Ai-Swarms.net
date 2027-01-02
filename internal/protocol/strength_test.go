// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package protocol

import (
	"fmt"
	"testing"
)

func TestStrengthIn(t *testing.T) {
	m := map[string]int{"code": 8, "code.csharp": 3, "domain.finance": 9}
	for skill, want := range map[string]int{
		"code.csharp": 3, "code.python": 8, "code": 8, "domain.finance": 9, "domain.medicine": 6, "domain": 6, "general": 6, "": 6, "codex": 6,
	} {
		if got := StrengthIn(6, m, skill); got != want {
			t.Errorf("%q: %d, erwartet %d", skill, got, want)
		}
	}
	if StrengthIn(0, nil, "code") != 0 {
		t.Error("ohne angabe muss die stärke unbekannt sein")
	}
}

// TestCleanStrengths: Übertriebene oder unsinnige Angaben eines Fremden
// werden begrenzt, ihre Anzahl auch.
func TestCleanStrengths(t *testing.T) {
	s, m := AgentInfo{Strength: 1000, Strengths: map[string]int{"code": 99, "general": -5, "": 3}}.CleanStrengths()
	if s != 10 || len(m) != 1 || m["code"] != 10 {
		t.Fatalf("%d %v", s, m)
	}
	if s, m := (AgentInfo{Strength: -3}).CleanStrengths(); s != 0 || m != nil {
		t.Fatalf("%d %v", s, m)
	}
	many := map[string]int{}
	for i := range 1000 {
		many[fmt.Sprintf("code.x%d", i)] = 5
	}
	if _, m := (AgentInfo{Strengths: many}).CleanStrengths(); len(m) != maxStrengths {
		t.Fatalf("%d angaben übernommen", len(m))
	}
}
