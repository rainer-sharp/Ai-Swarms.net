// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package bench

import (
	"context"
	_ "embed"
	"encoding/json"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/sandbox"
)

//go:embed harness.py
var harness []byte

// Grenzen eines Testlaufs in der Sandbox: Gesamtzeit und CPU-Zeit.
const (
	codeTimeout = 20 * time.Second
	codeCPU     = 10 * time.Second
)

var codeLimits = sandbox.Limits{Time: codeTimeout, CPU: codeCPU, Memory: 1 << 30}

var codeBlockRe = regexp.MustCompile("(?s)```(?:python|py)?[ \t]*\n(.*?)```")

// ExtractCode holt den Python-Code aus einer Antwort. Fehlt die Funktion
// selbst (nur Rumpf geliefert), wird der Funktionskopf der Aufgabe ergänzt;
// Importe der Aufgabe werden immer vorangestellt.
func ExtractCode(t Task, answer string) string {
	code := answer
	if m := codeBlockRe.FindAllStringSubmatch(answer, -1); len(m) > 0 {
		// der längste Block ist in der Regel die Lösung
		code = m[0][1]
		for _, b := range m[1:] {
			if len(b[1]) > len(code) {
				code = b[1]
			}
		}
	}
	if !strings.Contains(code, "def "+t.EntryPoint) {
		code = t.CodePrompt + code
	}
	var imports []string
	for _, l := range strings.Split(t.CodePrompt, "\n") {
		if strings.HasPrefix(l, "import ") || strings.HasPrefix(l, "from ") {
			imports = append(imports, l)
		}
	}
	return strings.Join(imports, "\n") + "\n\n" + code
}

// CodeResult: Ergebnis der Sandbox-Prüfung.
type CodeResult int

const (
	CodeFailed CodeResult = iota
	CodePassed
	CodeNoExamples // nur für sichtbare Tests: Aufgabe hat keine Beispiele
)

// RunCode prüft eine Lösung in der Sandbox. visible: nur die Beispiele aus
// dem Docstring (für Self-Consistency), sonst die verdeckten Tests.
func RunCode(ctx context.Context, t Task, code string, visible bool) (CodeResult, error) {
	tj, _ := json.Marshal(t)
	mode := "test"
	if visible {
		mode = "visible"
	}
	r, err := sandbox.Run(ctx, sandbox.Job{
		Lang:   "python",
		Files:  map[string][]byte{"harness.py": harness, "solution.py": []byte(code), "task.json": tj},
		Args:   []string{"harness.py", mode},
		Limits: codeLimits,
	})
	switch {
	case err != nil:
		return CodeFailed, err
	case r.Exit == 0 && r.Limit == "":
		return CodePassed, nil
	case r.Exit == 3:
		return CodeNoExamples, nil
	}
	return CodeFailed, nil // auch Zeit- und andere Grenzen: nicht bestanden
}

var (
	answerLineRe = regexp.MustCompile(`(?i)(?:answer|antwort)\s*[:=]\s*\**\s*\$?\s*(-?[\d,]*\.?\d+)`)
	numberRe     = regexp.MustCompile(`-?\d[\d,]*\.?\d*`)
)

// ExtractNumber liest das Ergebnis einer Mathe-Antwort: die letzte Zeile
// „Answer: …“, sonst die letzte Zahl im Text.
func ExtractNumber(answer string) (float64, bool) {
	s, ok := extractNumberText(answer)
	if !ok {
		return 0, false
	}
	v, err := strconv.ParseFloat(s, 64)
	return v, err == nil
}

// extractNumberText: wie ExtractNumber, aber als Text ohne Tausenderkommas,
// damit lange Zahlen exakt verglichen werden können.
func extractNumberText(answer string) (string, bool) {
	var s string
	if m := answerLineRe.FindAllStringSubmatch(answer, -1); len(m) > 0 {
		s = m[len(m)-1][1]
	} else if m := numberRe.FindAllString(answer, -1); len(m) > 0 {
		s = m[len(m)-1]
	} else {
		return "", false
	}
	return strings.TrimRight(strings.ReplaceAll(s, ",", ""), "."), true
}

// MathCorrect vergleicht exakt mit der erwarteten Zahl (Abweichung höchstens
// 1e-6), auch bei Zahlen mit mehr Stellen, als float64 unterscheidet.
func MathCorrect(t Task, answer string) bool {
	want, ok := new(big.Rat).SetString(strings.ReplaceAll(t.Answer, ",", ""))
	if !ok {
		return false
	}
	got, ok := extractNumberText(answer)
	return ok && numbersClose(got, want, big.NewRat(1, 1_000_000))
}
