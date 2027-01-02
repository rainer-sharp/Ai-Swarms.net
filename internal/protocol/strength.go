// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package protocol

import (
	"maps"
	"slices"
	"strings"
)

const (
	// MaxStrength: höchste Selbsteinschätzung eines Modells.
	MaxStrength = 10
	// maxStrengths: so viele Angaben je Fähigkeit zählen höchstens von einem
	// Agenten eines anderen Knotens.
	maxStrengths = 64
)

// StrengthIn: Selbsteinschätzung in einer Fähigkeit. Es gilt die genaueste
// Angabe: code.csharp vor code vor der allgemeinen Stärke; 0 = unbekannt.
func StrengthIn(strength int, strengths map[string]int, skill string) int {
	for s := skill; s != ""; {
		if v := strengths[s]; v > 0 {
			return v
		}
		i := strings.LastIndexByte(s, '.')
		if i < 0 {
			break
		}
		s = s[:i]
	}
	return strength
}

// CleanStrengths bringt die Angaben eines anderen Knotens in den erlaubten
// Bereich: Sonst verschaffte sich ein Anbieter mit strength 1000 einen
// Startwert, den keine Messung einholt.
func (a AgentInfo) CleanStrengths() (strength int, strengths map[string]int) {
	for _, s := range slices.Sorted(maps.Keys(a.Strengths)) {
		if v := a.Strengths[s]; v > 0 && s != "" {
			if strengths == nil {
				strengths = map[string]int{}
			}
			strengths[s] = min(v, MaxStrength)
			if len(strengths) == maxStrengths {
				break
			}
		}
	}
	return min(max(a.Strength, 0), MaxStrength), strengths
}
