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
	case isMathRequest(text, lower):
		return "reasoning.math"
	}
	return "general"
}

// codeSkill: code mit der Programmiersprache, wenn der Text eine erkennen
// lässt. Ein genannter Name zählt vor der Schreibweise: „def f(x)“ gibt es
// in Python und Ruby, „func f(“ in Go und Swift.
func codeSkill(text, lower string) string {
	for _, l := range langRe {
		if l.re.MatchString(lower) || l.name == "go" && goNameRe.MatchString(text) || l.name == "c" && cNameRe.MatchString(text) {
			return "code." + l.name
		}
	}
	for _, l := range langSyntaxRe {
		if l.re.MatchString(lower) {
			return "code." + l.name
		}
	}
	return "code"
}

type langRule struct {
	name string
	re   *regexp.Regexp
}

var (
	// langRe: Namen der Sprachen und fest zugehöriger Werkzeuge. Nennt ein
	// Text mehrere, gilt die erste in dieser Reihenfolge; sql steht hinten,
	// weil Programme oft eine Datenbank abfragen.
	langRe = []langRule{
		{"python", regexp.MustCompile(`\bpython\b`)},
		{"go", regexp.MustCompile(`\bgolang\b`)},
		{"cpp", regexp.MustCompile(`\bc\+\+|\bcpp\b`)},
		{"csharp", regexp.MustCompile(`\bc#|\bcsharp\b|\basp\.net\b|(?:^|\s)\.net\b`)},
		{"rust", regexp.MustCompile(`\brust\b`)},
		{"typescript", regexp.MustCompile(`\btypescript\b`)},
		{"javascript", regexp.MustCompile(`\bjavascript\b|\bjs\b|\bnode\.?js\b|\bjquery\b`)},
		{"kotlin", regexp.MustCompile(`\bkotlin\b`)},
		{"java", regexp.MustCompile(`\bjava\b`)},
		// „swift“ ist auch ein englisches Wort und ein Zahlungsverkehr.
		{"swift", regexp.MustCompile(`\bswiftui\b|\b(?:in|mit|with|using) swift\b|\bswift[ -](?:code|app|class|struct|function|klasse|funktion|programm?)\b`)},
		{"php", regexp.MustCompile(`\bphp\b|\blaravel\b`)},
		{"ruby", regexp.MustCompile(`\bruby\b`)},
		{"c", regexp.MustCompile(`\bansi[ -]c\b|\bc(?:89|99|11|17|23)\b`)},
		{"shell", regexp.MustCompile(`\bbash\b|\bzsh\b|\bpowershell\b|\bshell[ -]?(?:script|skript)`)},
		{"sql", regexp.MustCompile(`\bsql\b|\bmysql\b|\bpostgres(?:ql)?\b|\bsqlite\b`)},
	}
	// langSyntaxRe: typische Schreibweisen, wenn keine Sprache genannt ist.
	langSyntaxRe = []langRule{
		{"python", regexp.MustCompile(`\bdef \w+\(`)},
		{"go", regexp.MustCompile(`\bfunc \w+\(`)},
		{"rust", regexp.MustCompile(`\bfn \w+\(`)},
		{"cpp", regexp.MustCompile(`\bstd::|#include\s*<\w+>`)},
		{"c", regexp.MustCompile(`#include\s*<(?:stdio|stdlib|string|stdint|unistd|pthread)\.h>`)},
		{"cpp", regexp.MustCompile(`#include\b`)},
		{"csharp", regexp.MustCompile(`\busing system\b|\bconsole\.(?:writeline|readline)\(`)},
		{"java", regexp.MustCompile(`\bpublic static void main\b|\bsystem\.out\.print`)},
		{"javascript", regexp.MustCompile(`\bconsole\.log\(|\buseeffect\b|\busestate\b`)},
		{"php", regexp.MustCompile(`<\?php\b`)},
		{"shell", regexp.MustCompile(`#!/(?:usr/)?bin/(?:env )?(?:ba|z)?sh\b`)},
		{"sql", regexp.MustCompile(`\bselect\b.+\bfrom\b|\bcreate table\b`)},
	}
	// cNameRe: C nur groß geschrieben und als Sprache erkennbar.
	cNameRe = regexp.MustCompile(`\b(?:[Ii]n|[Mm]it|[Ww]ith|[Uu]sing|[Nn]ach|[Ii]nto) C(?:[\s.,:;!?)]|$)|\bC[ -](?:[Cc]ode|[Pp]rogram|[Pp]rogramm|[Ff]unction|[Ff]unktion)\b`)

	// Go und Rust sind auch gewöhnliche Wörter; als Sprache gelten sie ohne
	// weitere Hinweise nur groß geschrieben nach einem Verhältniswort.
	goNameRe   = regexp.MustCompile(`\b(?:[Ii]n|[Mm]it|[Ww]ith|[Uu]sing) Go\b`)
	langNameRe = regexp.MustCompile(`\b(?:[Ii]n|[Mm]it|[Ww]ith|[Uu]sing) (?:Go|Rust|[Pp]ython)\b`)

	// notCodeRe: Wendungen mit „Code“, die nichts mit Programmen zu tun haben.
	notCodeRe = regexp.MustCompile(`\b(?:dress|postal|post|zip|qr|bar|pin|area|country|moral|building|civil|penal|criminal|labou?r|tax|revenue|family|probate|commercial|electrical?|fire|plumbing|residential|housing|energy|cpt|icd(?:-\d+)?|hcpcs|billing|procedure|diagnos\w+|medical|genetic|discount|promo|access|door)[ -]?codes?\b` +
		`|\bcodes? of (?:conduct|ethics|honou?r)\b|\b(?:per|up to|meets?|violat\w+|local|nec|irc|ibc) codes?\b|\bdoes (?:the )?code require\b` +
		`|\bcode (?:compliant|compliance|minimum|violations?|inspectors?|officials?|enforcement)\b` +
		`|\b\d+\.? ?klassen?\b|\bfor (?:a|my|his|her|their|our) (?:\w+ )?class\b`)

	// codeWordRe: „Code“ allein; neben einem klaren Fachgebiet zählt das Wort
	// nur wie ein mehrdeutiges (Gebühren-, Bau- und Gesetzescodes).
	codeWordRe = regexp.MustCompile(`\bcode\b`)
	// wantCodeRe: Jemand will Code haben oder zeigt seinen.
	wantCodeRe = regexp.MustCompile(`\b(?:write|schreib\w*|generate|generier\w*|need|brauche|fix|review|run|debug|explain|erklär\w*|my|mein\w*|this|diese[nrms]?|following|folgende\w*|the|den|der)\b(?: \w+){0,2} code\b`)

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
		`|implement|implementiere|compile|python|java|rust|ruby|loop|schleife|array|string|integer|pointer|binary|search tree|linked list|hash ?map|queue|recursi\w*|rekursi\w*` +
		`|exception|syntax|variable|parameter|api|endpoint|endpunkt\w*|http|json|xml|csv|yaml|database|datenbank|server|thread|async|timeout|abfrage|query|index|flask|react|library|bibliothek|framework|error handling|fehlerbehandlung)\b`)
)

func isCodeRequest(text, lower string) bool {
	lower = notCodeRe.ReplaceAllString(lower, " ")
	strong := codeRe.FindAllString(lower, 2)
	if len(strong) == 1 && strong[0] == "code" && !wantCodeRe.MatchString(lower) && domainOf(text, true) != "" {
		strong, lower = nil, codeWordRe.ReplaceAllString(lower, "programm")
	}
	if len(strong) > 0 || writeCodeRe.MatchString(lower) || langNameRe.MatchString(text) || errorNameRe.MatchString(text) {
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
	spanRe = regexp.MustCompile(`\d+(?:[:.]\d+)?\s*[-–]\s*\d+(?:[:.]\d+)?\s*(?:uhr|am|pm|h|days?|weeks?|hours?|minutes?|tage?n?|wochen|stunden|minuten)\b` +
		// Maße: 1,80 × 1,20 m.
		`|\d+(?:[.,]\d+)?\s*(?:mm|cm|m|ft|in)?\s*[x×*]\s*\d+(?:[.,]\d+)?\s*(?:mm|cm|m|ft|feet|inch(?:es)?|zoll|meter)\b`)

	// mathRe: Zeichen, die allein für eine Rechnung sprechen. Minus und
	// Schrägstrich zählen nur mit Leerzeichen, sonst wären Daten, Spannen und
	// Telefonnummern Rechnungen.
	mathRe = regexp.MustCompile(`\d\s*[+*^×·=]\s*\d|\d\s+[-−/÷:]\s+\d` +
		// 2x - 5 = 11; „n=142“ und „p=0.03“ sind Angaben, keine Gleichungen.
		`|\b(?:\d+[a-z]\s*(?:[-+*/^]\s*\d+\s*)?|[a-z]\s*[-+*/^]\s*\d+\s*|[a-moq-z]\s*)=\s*-?\d` +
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

var (
	// formulaRe: eine Rechnung steht im Text oder wird ausdrücklich verlangt.
	formulaRe = regexp.MustCompile(`\d\s*[+*^×·=]\s*\d|\d\s+[-−/÷:]\s+\d|\b[fgh]\(x\)|\b[xyz](?:\^\d|²|³|\s*=)|\b\d+[a-z]\s*[-+*/^=]` +
		`|\b(?:calculate|compute|berechne\w*|rechne|ausrechnen|solve|löse|integral|derivative|ableitung|stammfunktion)\b`)
)

func isMathRequest(text, lower string) bool {
	lower = spanRe.ReplaceAllString(lower, " ")
	// Eine Fachfrage mit Zahlen („Wie hoch ist der Vorsteuerabzug …“) ist
	// keine Rechenaufgabe: Der Prüfer vergliche sonst nur das Ergebnis.
	if !formulaRe.MatchString(lower) && domainOf(text, true) != "" {
		return false
	}
	if mathRe.MatchString(lower) {
		return true
	}
	digits := len(digitsRe.FindAllString(lower, -1))
	numbers := digits + len(numWordRe.FindAllString(lower, -1))
	return digits >= 1 && solveRe.MatchString(lower) ||
		numbers >= 1 && calcRe.MatchString(lower) ||
		numbers >= 2 && quantityRe.MatchString(lower)
}
