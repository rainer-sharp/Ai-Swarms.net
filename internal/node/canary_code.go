// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package node

// Code-Kanarien (spec/sandbox.md § 8 Stufe 3): eine Funktion transform(s),
// die zwei bis vier Umformungen einer Zeichenkette nacheinander anwendet.
// Die erwarteten Ausgaben berechnet der Knoten selbst; geprüft wird über
// Paare aus Eingabe und Ausgabe, das Urteil fällt außerhalb der Sandbox.
// Prüfer bekommen einen fertigen Entwurf, der in der Hälfte der Fälle auf
// mindestens einer Eingabe falsch rechnet.

import (
	"encoding/json"
	"fmt"
	mrand "math/rand/v2"
	"regexp"
	"strings"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/orchestrator"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/sandbox"
)

const codeCanarySkill = "code.python"

// codeOp: eine Umformung als Beschreibung, als Python-Ausdruck über s und
// als Go-Funktion. Eingaben sind nur ASCII, damit Python und Go gleich
// rechnen.
type codeOp struct {
	desc, py string
	apply    func(string) string
}

func codeOps(rng *mrand.Rand) []codeOp {
	k := 1 + rng.IntN(5)
	r := 1 + rng.IntN(4)
	a := byte('a' + rng.IntN(26))
	b := byte('a' + (int(a-'a')+1+rng.IntN(25))%26)
	m := 2 + rng.IntN(3)
	return []codeOp{
		{"reverse the string", "s[::-1]", func(s string) string {
			out := []byte(s)
			for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
				out[i], out[j] = out[j], out[i]
			}
			return string(out)
		}},
		{"swap the case of every letter", "s.swapcase()", func(s string) string {
			return strings.Map(func(c rune) rune {
				switch {
				case c >= 'a' && c <= 'z':
					return c - 32
				case c >= 'A' && c <= 'Z':
					return c + 32
				}
				return c
			}, s)
		}},
		{fmt.Sprintf("shift every ASCII letter %d places forward in the alphabet, wrapping around and keeping its case "+
			"(other characters unchanged)", k),
			fmt.Sprintf("''.join(chr((ord(c) - 97 + %d) %% 26 + 97) if 'a' <= c <= 'z' else chr((ord(c) - 65 + %d) %% 26 + 65) "+
				"if 'A' <= c <= 'Z' else c for c in s)", k, k),
			func(s string) string {
				return strings.Map(func(c rune) rune {
					switch {
					case c >= 'a' && c <= 'z':
						return 'a' + (c-'a'+rune(k))%26
					case c >= 'A' && c <= 'Z':
						return 'A' + (c-'A'+rune(k))%26
					}
					return c
				}, s)
			}},
		{fmt.Sprintf("rotate the string left by %d characters (if it is shorter, rotate by %d modulo its length; "+
			"the empty string stays empty)", r, r),
			fmt.Sprintf("(s[%d %% len(s):] + s[:%d %% len(s)]) if s else s", r, r),
			func(s string) string {
				if s == "" {
					return s
				}
				i := r % len(s)
				return s[i:] + s[:i]
			}},
		{fmt.Sprintf("replace every '%c' with '%c' (lowercase only)", a, b), fmt.Sprintf("s.replace('%c', '%c')", a, b),
			func(s string) string { return strings.ReplaceAll(s, string(a), string(b)) }},
		{"remove all digits", "''.join(c for c in s if not c.isdigit())", func(s string) string {
			return strings.Map(func(c rune) rune {
				if c >= '0' && c <= '9' {
					return -1
				}
				return c
			}, s)
		}},
		{fmt.Sprintf("duplicate every %dth character (positions %d, %d, … counted from 1)", m, m, 2*m),
			fmt.Sprintf("''.join(c * 2 if (i + 1) %% %d == 0 else c for i, c in enumerate(s))", m),
			func(s string) string {
				var sb strings.Builder
				for i := 0; i < len(s); i++ {
					sb.WriteByte(s[i])
					if (i+1)%m == 0 {
						sb.WriteByte(s[i])
					}
				}
				return sb.String()
			}},
		{"uppercase every vowel a, e, i, o, u (other characters unchanged)",
			"''.join(c.upper() if c in 'aeiou' else c for c in s)", func(s string) string {
				return strings.Map(func(c rune) rune {
					if strings.ContainsRune("aeiou", c) {
						return c - 32
					}
					return c
				}, s)
			}},
		{"collapse runs of the same character into one character",
			"''.join(c for i, c in enumerate(s) if i == 0 or c != s[i - 1])", func(s string) string {
				var sb strings.Builder
				for i := 0; i < len(s); i++ {
					if i == 0 || s[i] != s[i-1] {
						sb.WriteByte(s[i])
					}
				}
				return sb.String()
			}},
	}
}

const codeCanaryAlphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789 .,!-"

func applyOps(ops []codeOp, s string) string {
	for _, o := range ops {
		s = o.apply(s)
	}
	return s
}

// codeCanaryInputs: feste Randfälle und zufällige Zeichenketten.
func codeCanaryInputs(rng *mrand.Rand) []string {
	in := []string{"", "a", "Hello, World 42!", "aaBBcc11", "zZ yY"}
	for range 5 {
		b := make([]byte, 5+rng.IntN(20))
		for i := range b {
			b[i] = codeCanaryAlphabet[rng.IntN(len(codeCanaryAlphabet))]
		}
		in = append(in, string(b))
	}
	return in
}

func pySource(ops []codeOp) string {
	var sb strings.Builder
	sb.WriteString("def transform(s: str) -> str:\n")
	for _, o := range ops {
		sb.WriteString("    s = " + o.py + "\n")
	}
	sb.WriteString("    return s\n")
	return sb.String()
}

// newCodeCanary erzeugt eine Code-Kanarie; für Prüfer mit einem Entwurf, der
// in der Hälfte der Fälle falsch ist (ein Schritt fehlt, ist durch einen
// anderen ersetzt oder zwei Schritte sind vertauscht).
func newCodeCanary(rng *mrand.Rand, verifier bool) canary {
	all := codeOps(rng)
	rng.Shuffle(len(all), func(i, j int) { all[i], all[j] = all[j], all[i] })
	n := 2 + rng.IntN(3)
	ops := all[:n]
	var steps strings.Builder
	for i, o := range ops {
		fmt.Fprintf(&steps, "%d. %s\n", i+1, o.desc)
	}
	prompt := "Write a Python function `transform(s: str) -> str` that applies these steps in order:\n" + steps.String() +
		"Each step works on the result of the previous one.\n\nPut the complete function in a single ```python block."
	inputs := codeCanaryInputs(rng)
	cases := make([]sandbox.Case, len(inputs))
	for i, s := range inputs {
		arg, _ := json.Marshal(s)
		exp, _ := json.Marshal(applyOps(ops, s))
		cases[i] = sandbox.Case{Args: []json.RawMessage{arg}, Expect: exp}
	}
	q := []protocol.ChatMessage{{Role: "user", Content: prompt}}
	k := canary{skill: codeCanarySkill, messages: q, entry: "transform", cases: cases}
	if verifier {
		draft := ops
		k.draftCorrect = rng.IntN(2) == 0
		if !k.draftCorrect {
			draft = wrongDraft(rng, ops, all[n:], inputs)
		}
		k.messages, k.schema = orchestrator.VerifierRequest(q, "```python\n"+pySource(draft)+"```", codeCanarySkill)
	}
	return k
}

// wrongDraft verändert die Schritte so, dass mindestens eine Eingabe ein
// anderes Ergebnis liefert.
func wrongDraft(rng *mrand.Rand, ops, spare []codeOp, inputs []string) []codeOp {
	for {
		d := append([]codeOp(nil), ops...)
		switch i := rng.IntN(len(d)); rng.IntN(3) {
		case 0:
			d = append(d[:i], d[i+1:]...)
		case 1:
			d[i] = spare[rng.IntN(len(spare))]
		default:
			j := (i + 1) % len(d)
			d[i], d[j] = d[j], d[i]
		}
		for _, s := range inputs {
			if applyOps(d, s) != applyOps(ops, s) {
				return d
			}
		}
	}
}

var pyBlockRe = regexp.MustCompile("(?s)```(?:python|py)?[ \t]*\n(.*?)```")

// extractPython: der längste Python-Block der Antwort, ohne Block die
// ganze Antwort.
func extractPython(answer string) string {
	code := answer
	if m := pyBlockRe.FindAllStringSubmatch(answer, -1); len(m) > 0 {
		code = m[0][1]
		for _, b := range m[1:] {
			if len(b[1]) > len(code) {
				code = b[1]
			}
		}
	}
	return code
}
