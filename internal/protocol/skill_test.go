// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package protocol

import "testing"

func TestRelatedSkills(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"code.java", "code.csharp", true},
		{"code", "code.python", true},
		{"code", "codex", false},
		{"code.python", "reasoning.math", false},
		{"general", "general", true},
		{"", "", false},
		{"", "general", false},
		{"domain.finance", "domain.finance", true},
		{"domain.finance", "domain.finance.tax", true},
		{"domain.finance", "domain.medicine", false},
		{"domain.finance", "domain.financeplus", false},
		{"domain.finance.tax", "domain.finance.insurance", false},
		{"domain", "domain.finance", false},
		{"domain.finance", "code.python", false},
	} {
		if RelatedSkills(c.a, c.b) != c.want || RelatedSkills(c.b, c.a) != c.want {
			t.Errorf("%q und %q: erwartet %v", c.a, c.b, c.want)
		}
	}
}
