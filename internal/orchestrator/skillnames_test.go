// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package orchestrator

import (
	"strings"
	"testing"
)

func TestCheckSkill(t *testing.T) {
	for _, s := range append(KnownSkills(), "domain.finance.tax") {
		if h, w := CheckSkill(s); h != "" || w {
			t.Errorf("%s: unerwarteter hinweis %q", s, h)
		}
	}
	for _, c := range []struct {
		skill, hint string
		warn        bool
	}{
		{"domain.laws", "domain.law", true},
		{"code.pyton", "code.python", true},
		{"Code", "gemeint ist wohl code", true},
		{"genral", "general", true},
		{"retrieval.embedding", "unbekannt", true},
		{"code.*", "code allein", true},
		{"domain.*", "kein fachgebiet", true},
		{"domain", "kein fachgebiet", true},
		{"domain.beekeeping", "eigenes fachgebiet", false},
		{"code.perl", "erkennt diese sprache nicht", false},
		{"", "unbekannt", true},
		{"musik", "unbekannt", true},
	} {
		if h, w := CheckSkill(c.skill); !strings.Contains(h, c.hint) || w != c.warn {
			t.Errorf("%q: %q, warnung %v; erwartet %q, %v", c.skill, h, w, c.hint, c.warn)
		}
	}
}
