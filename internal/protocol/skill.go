// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package protocol

import "strings"

// DomainPrefix beginnt jedes Fachgebiet: domain.finance, domain.law,
// domain.medicine, domain.engineering, domain.science; freie Namen sind
// erlaubt (spec/domains.md § 2).
const DomainPrefix = "domain."

// RelatedSkills: Wer a kann, ist wahrscheinlich auch für b brauchbar. Sonst
// reicht der gleiche Bereich (code.java und code.csharp); Fachgebiete sind
// getrennt, verwandt ist nur dasselbe Gebiet oder eine Verfeinerung davon
// (domain.finance und domain.finance.tax). domain allein nennt kein Gebiet
// und ist mit keinem verwandt.
func RelatedSkills(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	if a == b {
		return true
	}
	if strings.HasPrefix(a, DomainPrefix) || strings.HasPrefix(b, DomainPrefix) {
		return a != "domain" && b != "domain" && (strings.HasPrefix(a, b+".") || strings.HasPrefix(b, a+"."))
	}
	da, _, _ := strings.Cut(a, ".")
	db, _, _ := strings.Cut(b, ".")
	return da == db
}
