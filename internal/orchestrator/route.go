// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package orchestrator

import (
	"regexp"
	"strings"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

// Route ordnet eine Anfrage anhand der letzten Nutzernachricht einer Fähigkeit
// zu: code (mit Sprache, wenn erkennbar), reasoning.math oder general.
//
// Die Heuristik kennt deutsche und englische Wörter. Eindeutige Zeichen (ein
// Code-Block, „stacktrace“, „Ableitung“) entscheiden allein; mehrdeutige
// Wörter („Funktion“, „class“, „Python“) nur zusammen mit anderen. Im Zweifel
// gilt general: Ein falsches reasoning.math schadet mehr, weil der Prüfer dann
// nur das Rechenergebnis vergleicht. Trefferquote: TestRouteExamples.
func Route(msgs []protocol.ChatMessage) string {
	text := lastUser(msgs)
	lower := strings.ToLower(text)
	switch {
	case isCodeRequest(text, lower):
		return codeSkill(text, lower)
	case isMathRequest(lower):
		return "reasoning.math"
	}
	return "general"
}

// codeSkill: code mit der Programmiersprache, wenn der Text eine nennt.
func codeSkill(text, lower string) string {
	for _, l := range langRe {
		if l.re.MatchString(lower) || l.name == "go" && goNameRe.MatchString(text) {
			return "code." + l.name
		}
	}
	return "code"
}

var (
	langRe = []struct {
		name string
		re   *regexp.Regexp
	}{
		{"python", regexp.MustCompile(`\bpython\b|\bdef \w+\(`)},
		{"go", regexp.MustCompile(`\bgolang\b|\bfunc \w+\(`)},
		{"cpp", regexp.MustCompile(`\bc\+\+|#include\b`)},
		{"rust", regexp.MustCompile(`\brust\b|\bfn \w+\(`)},
	}
	// Go und Rust sind auch gewöhnliche Wörter; als Sprache gelten sie ohne
	// weitere Hinweise nur groß geschrieben nach einem Verhältniswort.
	goNameRe   = regexp.MustCompile(`\b(?:[Ii]n|[Mm]it|[Ww]ith|[Uu]sing) Go\b`)
	langNameRe = regexp.MustCompile(`\b(?:[Ii]n|[Mm]it|[Ww]ith|[Uu]sing) (?:Go|Rust|[Pp]ython)\b`)

	// notCodeRe: Wendungen mit „Code“, die nichts mit Programmen zu tun haben.
	notCodeRe = regexp.MustCompile(`\b(?:dress|postal|post|zip|qr|bar|pin|area|country|moral|building)[ -]?codes?\b|\bcodes? of (?:conduct|ethics|honou?r)\b`)

	// codeRe: Zeichen, die allein für Code sprechen.
	codeRe = regexp.MustCompile("```" +
		`|\b(?:def|func|fn) \w+\(|#include\b|\bselect\b.+\bfrom\b|\bc\+\+|\bc#` +
		`|\b(?:source ?code|quellcode|code|debug\w*|stack ?trace|traceback|regex\w*|regular expression|reguläre\w* ausdr\w+` +
		`|refactor\w*|refaktor\w*|compiler\w*|compile error|kompilier\w*|unit[ -]?tests?|golang|javascript|typescript|kotlin|php` +
		`|sql|html|css|bash|powershell|pandas|numpy|nullpointer\w*|segfault|segmentation fault|pull request` +
		`|git|github|gitlab|docker\w*|kubernetes|kubectl|terraform|jenkins|npm|eslint|webpack|gradle|django|postgres\w*|mysql|sqlite|mongodb|jsonb|rest[ -]api` +
		`|[a-z]*\.?js|react app|useeffect|jvm)\b`)

	// errorNameRe: Fehlernamen wie KeyError oder OutOfMemoryException (Groß-
	// und Kleinschreibung zählt).
	errorNameRe = regexp.MustCompile(`\b[A-Z][A-Za-z]+(?:Error|Exception)\b`)

	// writeCodeRe: Auftrag, ein Programm oder einen Teil davon zu schreiben.
	writeCodeRe = regexp.MustCompile(`\b(?:write|schreib\w*|implement\w*|programmier\w*|fix|korrigier\w*)\b[^.?!\n]{0,60}\b(?:function|funktion|script|skript|program|programm|class|klasse|algorithm|algorithmus|method|methode|bug)\b` +
		`|\b(?:funktion|skript|programm|klasse|algorithmus|methode)\b[^.?!\n]{0,60}\b(?:schreiben|programmieren|implementieren)\b`)

	// codeHintRe: mehrdeutige Wörter; erst zwei verschiedene sprechen für Code.
	codeHintRe = regexp.MustCompile(`\b(?:function|funktion|class|klasse|method|methode|program|programm|programming|script|skript|shell script|algorithm|algorithmus|bug` +
		`|implement|implementiere|compile|python|java|rust|loop|schleife|array|string|integer|pointer|binary|search tree|linked list|hash ?map|queue|recursi\w*|rekursi\w*` +
		`|exception|syntax|variable|parameter|api|endpoint|endpunkt\w*|http|json|xml|csv|yaml|database|datenbank|server|thread|async|timeout|abfrage|query|index|flask|react|library|bibliothek|framework|error handling|fehlerbehandlung)\b`)
)

func isCodeRequest(text, lower string) bool {
	lower = notCodeRe.ReplaceAllString(lower, " ")
	if codeRe.MatchString(lower) || writeCodeRe.MatchString(lower) || langNameRe.MatchString(text) || errorNameRe.MatchString(text) {
		return true
	}
	hints := map[string]bool{}
	for _, h := range codeHintRe.FindAllString(lower, -1) {
		hints[h] = true
	}
	return len(hints) >= 2
}

var (
	// spanRe: Uhrzeiten, Daten und Spannen, die wie eine Rechnung aussehen.
	spanRe = regexp.MustCompile(`\d+(?:[:.]\d+)?\s*[-–]\s*\d+(?:[:.]\d+)?\s*(?:uhr|am|pm|h|days?|weeks?|hours?|minutes?|tage?n?|wochen|stunden|minuten)\b`)

	// mathRe: Zeichen, die allein für eine Rechnung sprechen. Minus und
	// Schrägstrich zählen nur mit Leerzeichen, sonst wären Daten, Spannen und
	// Telefonnummern Rechnungen.
	mathRe = regexp.MustCompile(`\d\s*[+*^×·=]\s*\d|\d\s+[-−/÷:]\s+\d` +
		`|\b\d*[a-z]\s*(?:[-+*/^]\s*\d+\s*)?=\s*-?\d` + // 2x - 5 = 11
		`|\b[fgh]\(x\)|\b[xyz](?:\^\d|²|³)` +
		`|\b(?:what is|what's|was ist|was sind|wie ?viel (?:ist|sind|ergibt|macht))\s+\d+(?:[.,]\d+)?\s*(?:[-+*/^×÷:]|divided by|times|plus|minus|mal|geteilt durch|prozent|percent|%)` +
		`|\b(?:derivative|antiderivative|integral|ableitung|stammfunktion|gleichung|gleichungssystem|equations?|determinante?|eigenvalues?|eigenwerte?|logarithm|logarithmus` +
		`|square root|cube root|quadratwurzel|wurzel aus|nullstellen?|standard deviation|standardabweichung|vollständige\w* induktion|binomial\w*)\b` +
		`|\b(?:probability of|wahrscheinlichkeit\b.*\b(?:würfel\w*|münze\w*|karten?|ziehen|werfen)|(?:würfel|münze|karten?)\b.*\bwahrscheinlichkeit)\b` +
		`|\)\s*(?:\^\s*\d|²|³)` +
		`|\b(?:prove|proof|beweise?)\b.*\b(?:sum|summe|integers?|numbers?|zahl\w*|even|odd|gerade\w*|prime\w*|primzahl\w*|\w*quadratzahl\w*|irrational|triangle|dreieck)\b|\b(?:prove that|beweise?,? dass)\b|\bsolve for [a-z]\b|\blimit of\b.*\binfinity\b`)

	// calcRe: Rechenauftrag; zählt zusammen mit einer Zahl. solveRe ist
	// mehrdeutiger („einen Streit zwischen zwei Nachbarn lösen“) und braucht
	// eine Ziffer.
	calcRe = regexp.MustCompile(`\b(?:calculate|compute|berechne\w*|rechne|ausrechnen|average of|mean of|median|mittelwert|durchschnitt von` +
		`|flächeninhalt|radius|area of|perimeter|circumference|volume of|im verhältnis|in the ratio|prozentual\w*)\b`)
	solveRe = regexp.MustCompile(`\b(?:solve|löse|evaluate|convert|zinsen|interest rate)\b`)

	// quantityRe: Frage nach einer Menge; mit zwei Zahlen eine Textaufgabe.
	quantityRe = regexp.MustCompile(`\b(?:how (?:many|much|long|far|fast|old|high|tall)|what percentage|umfang|rabatt|discount|what is the (?:total|average|sum|difference)|wie ?viele?|was kosten?|was kostet|what (?:does|do|would) .{1,40} cost|wie (?:groß|hoch|lang|lange|weit|schnell|alt|teuer|schwer))(?:[^\p{L}]|$)`)

	digitsRe = regexp.MustCompile(`\d+(?:[.,]\d+)*`)
	// numWordRe: ausgeschriebene Zahlen und Vielfache; „one“ und „ein“ fehlen,
	// weil sie auch Fürwort und Artikel sind.
	numWordRe = regexp.MustCompile(`\b(?:two|three|four|five|six|seven|eight|nine|ten|eleven|twelve|twenty|thirty|fifty|hundred|thousand|dozen|half|twice|double|triple` +
		`|zwei|drei|vier|fünf|sechs|sieben|acht|neun|zehn|elf|zwölf|zwanzig|dreißig|fünfzig|hundert|tausend|dutzend|hälfte|halb|doppelt|dreimal|viertel|drittel)\b`)
)

func isMathRequest(lower string) bool {
	lower = spanRe.ReplaceAllString(lower, " ")
	if mathRe.MatchString(lower) {
		return true
	}
	digits := len(digitsRe.FindAllString(lower, -1))
	numbers := digits + len(numWordRe.FindAllString(lower, -1))
	return digits >= 1 && solveRe.MatchString(lower) ||
		numbers >= 1 && calcRe.MatchString(lower) ||
		numbers >= 2 && quantityRe.MatchString(lower)
}
