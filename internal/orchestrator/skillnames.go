// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package orchestrator

import (
	"fmt"
	"slices"
	"strings"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

// KnownSkills: alle Fähigkeiten, die der Router vergibt oder die das Programm
// auswertet (docs/configuration.md, „Skills of a model“).
func KnownSkills() []string {
	out := []string{"general", "code", "code.review", "reasoning", "reasoning.math",
		SkillTranscribe, SkillSpeech, SkillImageGen, SkillEmbed, SkillRerank, SkillOCR}
	for _, l := range langRe {
		out = append(out, "code."+l.name)
	}
	for _, d := range domainRules {
		out = append(out, protocol.DomainPrefix+d.name)
	}
	return out
}

// CheckSkill prüft den Namen einer Fähigkeit aus der Konfiguration. hint ist
// leer, wenn er bekannt ist. warn: wahrscheinlich ein Fehler; sonst ein eigener
// Name, der erlaubt ist, den der Router aber nie von selbst vergibt.
func CheckSkill(s string) (hint string, warn bool) {
	known := KnownSkills()
	if slices.Contains(known, s) {
		return "", false
	}
	if area, ok := strings.CutSuffix(s, ".*"); ok && area != "domain" {
		return fmt.Sprintf("platzhalter gibt es nicht; %s allein gilt für den ganzen bereich", area), true
	}
	if s == "domain" || s == "domain.*" {
		return "nennt kein fachgebiet und passt zu keinem; etwa domain.law", true
	}
	for _, k := range known {
		// Eine Verfeinerung wie domain.finance.tax ist vorgesehen.
		if strings.HasPrefix(k, protocol.DomainPrefix) && strings.HasPrefix(s, k+".") && domainRe.MatchString(s) {
			return "", false
		}
	}
	// Der ähnlichste bekannte Name; bei kurzen Namen wie code.c wäre schon ein
	// Zeichen Unterschied Zufall.
	best, dist := "", 3
	for _, k := range known {
		_, last, _ := strings.Cut(k, ".")
		if last != "" && len(last) < 3 {
			continue
		}
		if d := editDistance(strings.ToLower(s), k); d < dist {
			best, dist = k, d
		}
	}
	switch {
	case best != "":
		return fmt.Sprintf("unbekannt, gemeint ist wohl %s", best), true
	case domainRe.MatchString(s):
		return "eigenes fachgebiet: der router erkennt es nicht von selbst, nur anfragen mit X-SwarmAiNet-Domain oder X-SwarmAiNet-Skill erreichen es", false
	case strings.HasPrefix(s, "code."):
		return "der router erkennt diese sprache nicht; das modell gilt als verwandt mit allen code-anfragen", false
	}
	return "unbekannt; gültige namen stehen in docs/de/configuration.md unter „Fähigkeiten eines Modells“", true
}

// editDistance: Levenshtein-Abstand in Bytes.
func editDistance(a, b string) int {
	row := make([]int, len(b)+1)
	for j := range row {
		row[j] = j
	}
	for i := 1; i <= len(a); i++ {
		diag := row[0]
		row[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			diag, row[j] = row[j], min(row[j]+1, row[j-1]+1, diag+cost)
		}
	}
	return row[len(b)]
}
