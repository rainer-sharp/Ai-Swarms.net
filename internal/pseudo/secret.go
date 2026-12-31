// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package pseudo

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Geheimnisse: private Schlüssel, Zugangsschlüssel mit bekannter Form und
// Werte, die der Text selbst als Passwort oder Schlüssel benennt. Die Formen
// der Anbieter folgen den Regeln von gitleaks (MIT), hier großzügiger: Ein
// unnötig ersetzter Wert kommt in der Antwort zurück, ein übersehener nicht.

const keyHeader = `-----BEGIN[ A-Z0-9_-]{0,100}PRIVATE KEY(?: BLOCK)?-----`

// keyBlockRe: privater Schlüssel (PEM, OpenSSH, PGP); ohne Ende die
// folgenden Zeilen, die wie Schlüsseldaten aussehen.
var keyBlockRe = regexp.MustCompile(`(?s)` + keyHeader +
	`(?:.*?-----END[ A-Z0-9_-]{0,100}PRIVATE KEY(?: BLOCK)?-----|(?:(?:\s|\\n)*[A-Za-z0-9+/=]{16,})+)`)

// tokenRe: Schlüssel, die an ihrer Form zu erkennen sind.
var tokenRe = regexp.MustCompile(`\b(?:` + strings.Join([]string{
	`eyJ[A-Za-z0-9_-]{8,}(?:\.[A-Za-z0-9_-]*){2,4}`,            // JWT, JWE
	`sk-[A-Za-z0-9_-]{20,}`,                                    // OpenAI, Anthropic, OpenRouter, Fernzugriff dieses Projekts
	`(?:[rs]k_(?:live|test)|whsec)_[A-Za-z0-9]{16,}`,           // Stripe
	`gh[opusr]_[A-Za-z0-9_]{20,}`,                              // GitHub
	`github_pat_[A-Za-z0-9_]{20,}`,                             //
	`gl[a-z]{2,6}-[A-Za-z0-9_-]{20,}`,                          // GitLab
	`(?:AKIA|ASIA|ABIA|ACCA|A3T[A-Z0-9])[A-Z0-9]{16}\b`,        // AWS
	`AIza[A-Za-z0-9_-]{30,}`,                                   // Google
	`ya29\.[A-Za-z0-9_-]{20,}`,                                 //
	`GOCSPX-[A-Za-z0-9_-]{20,}`,                                //
	`xox[a-z]-[A-Za-z0-9-]{10,}`,                               // Slack
	`xapp-[A-Za-z0-9-]{10,}`,                                   //
	`hooks\.slack\.com/services/[A-Za-z0-9/]{20,}`,             //
	`(?:hf|gsk|npm|r8)_[A-Za-z0-9]{20,}`,                       // Hugging Face, Groq, npm, Replicate
	`(?:xai|nvapi|pplx|tvly|pypi|dckr_pat)-[A-Za-z0-9_-]{20,}`, // xAI, NVIDIA, Perplexity, Tavily, PyPI, Docker
	`do[opr]_v1_[a-f0-9]{40,}`,                                 // DigitalOcean
	`SG\.[A-Za-z0-9_-]{16,}\.[A-Za-z0-9_-]{16,}`,               // SendGrid
	`\d{8,10}:AA[A-Za-z0-9_-]{30,}`,                            // Telegram
	`AGE-SECRET-KEY-1[A-Z0-9]{40,}`,                            // age
}, `|`) + `)`)

// Wörter, die einen Wert als Passwort benennen: Auch ein schlichtes Wort
// dahinter zählt.
const passWords = `pass(?:word|wort|wd|phrase|code)|pwd|kennwort|(?:wlan|wifi|wpa2?|netzwerk)[ _-]?(?:schl(?:ü|ue)ssel|key)|psk`

// Wörter für Schlüssel und Token. Sie kommen in Code und Konfiguration oft
// harmlos vor (max_tokens: 4096), der Wert muss nach einem Schlüssel aussehen.
const keyWords = `secret|token|bearer|credentials?|(?:api|access|auth|secret|private|account|encryption|signing|master)[ _-]?(?:key|schl(?:ü|ue)ssel)|zugangsschl(?:ü|ue)ssel`

// assignRe: benannter Wert hinter : oder = – Konfiguration, Code, JSON,
// Umgebungsvariablen, URL-Parameter, Notizen („Passwort für das WLAN: …“).
var assignRe = regexp.MustCompile(`(?i)(?:(` + passWords + `)|(?:` + keyWords + `))\d{0,2}` +
	`(?:\s+(?:für|fuer|for|von|vom|of)\s[^\n:="]{1,40})?` +
	`\\?["'\x60*\]]{0,3}\s*(?::=|=>|={1,3}|:)\s*(?:\*\*\s*)?(?:(?:bearer|basic)\s+)?` + valuePart)

// xmlRe: benannter Wert als XML-Element.
var xmlRe = regexp.MustCompile(`(?i)<[\w:.-]*?(?:(` + passWords + `)|(?:` + keyWords + `))>()()()([^<\s]+)</`)

// proseRe: benannter Wert im Satz oder auf der Kommandozeile („mein Passwort
// ist …“, „--password …“). Hier muss der Wert nach einem Passwort aussehen,
// sonst träfe die Regel „das Passwort ist falsch“.
var proseRe = regexp.MustCompile(`(?i)(?:(` + passWords + `)|(?:` + keyWords + `))` +
	`(?:\s+(?:ist|war|lautete?|heißt|is|was))?(?:\s+(?:jetzt|nun|now))?:?\s+` + valuePart)

// valuePart: der Wert in Anführungszeichen (auch maskierten) oder bis zum
// nächsten Leerraum.
const valuePart = `(?:\\?"([^"\\\n]{1,300})|'([^'\n]{1,300})'|\x60([^\x60\n]{1,300})\x60|([^\s"'\x60<]+))`

// secretKeyRe: Name eines JSON-Felds, dessen Wert ein Geheimnis ist.
var secretKeyRe = regexp.MustCompile(`(?i)(?:(` + passWords + `)|(?:` + keyWords + `))\d{0,2}$`)

// dummyRe: Werte, die nur für einen echten stehen: Variablen, Vorlagen,
// Auslassungen.
var dummyRe = regexp.MustCompile(`^(?:\$\{.*|\$\(.*|\$[A-Z_][A-Z0-9_]*|%\w+%|\{\{.*|<.*|\[.*|[*•.…xX_-]+)$`)

// codeRe: Ausdruck im Quelltext statt eines Werts: Aufruf oder Zugriff.
var codeRe = regexp.MustCompile(`^[A-Za-z_][\w.]*(?:\((?:\S*\).*)?|\[\S*)$`)

// notValues: Wörter, die hinter „password:“ stehen, ohne eines zu sein.
var notValues = map[string]bool{
	"none": true, "null": true, "nil": true, "undefined": true, "true": true, "false": true, "string": true, "str": true,
	"text": true, "bytes": true, "varchar": true, "any": true, "required": true, "optional": true, "password": true,
	"passwort": true, "kennwort": true, "secret": true, "token": true, "changeme": true, "example": true, "beispiel": true,
	"placeholder": true, "platzhalter": true, "hidden": true, "redacted": true, "ja": true, "nein": true, "yes": true, "no": true,
}

// trimSecret nimmt Satzzeichen und schließende Klammern am Ende weg, die zum
// umgebenden Text gehören, und endet vor einem Platzhalter. Ausrufe- und
// Fragezeichen bleiben: Sie sind in Passwörtern häufig.
func trimSecret(v string) string {
	if i := placeholderRe.FindStringIndex(v); i != nil {
		v = v[:i[0]]
	}
	return strings.TrimRight(v, ".,;:)]}*\\")
}

// strong: Ein Wert sieht für sich nach einem Passwort oder Schlüssel aus:
// Buchstaben und Ziffern gemischt oder Sonderzeichen im Inneren.
func strong(v string) bool {
	var letter, digit bool
	for _, r := range v {
		letter = letter || unicode.IsLetter(r)
		digit = digit || unicode.IsDigit(r)
	}
	inner := strings.TrimRight(v, "!?")
	return letter && digit || letter && strings.ContainsAny(inner, "!?#$%&*+=§€~^@")
}

// secretValue prüft einen benannten Wert. pass: als Passwort benannt;
// quoted: in Anführungszeichen, also kein Bezeichner im Quelltext.
func secretValue(v string, pass, quoted bool) bool {
	n := utf8.RuneCountInString(v)
	if n < 4 || notValues[strings.ToLower(v)] || dummyRe.MatchString(v) || (!quoted && codeRe.MatchString(v)) {
		return false
	}
	if !pass {
		return n >= 8 && strong(v)
	}
	if quoted || strong(v) {
		return true
	}
	// Ein schlichtes Wort zählt, ein Bezeichner (user_input, form.password,
	// newPassword) nicht.
	for i, r := range v {
		if r == '_' || r == '.' || i > 0 && unicode.IsUpper(r) && strings.ToUpper(v) != v {
			return false
		}
	}
	return true
}

// secretMatch: Bereich des Geheimnisses in einem Treffer der drei Regeln für
// benannte Werte. Gruppen: 1 Passwort-Wort, 2 bis 4 Wert in Anführungs-
// zeichen, 5 Wert ohne.
func secretMatch(text string, m []int, prose bool) (from, to int, quoted, ok bool) {
	for g := 2; g <= 5; g++ {
		if m[2*g] < 0 || m[2*g] == m[2*g+1] {
			continue
		}
		from, to, quoted = m[2*g], m[2*g+1], g < 5
		v := text[from:to]
		if !quoted {
			v = trimSecret(v)
			to = from + len(v)
		}
		if placeholderRe.MatchString(v) {
			return 0, 0, false, false
		}
		ok = secretValue(v, m[2] >= 0, quoted) && (!prose || strong(v) && utf8.RuneCountInString(v) >= 6)
		return from, to, quoted, ok
	}
	return 0, 0, false, false
}

// secretsLocked ersetzt Geheimnisse in text und merkt sie sich, damit sie
// auch an Stellen ersetzt werden, die sie nicht benennen.
func (m *Mapping) secretsLocked(text string) string {
	for _, s := range m.secrets { // schon bekannte, längste zuerst
		text = replaceWord(text, s, m.forward[s])
	}
	text = tokenRe.ReplaceAllStringFunc(text, func(s string) string {
		if !strong(s) {
			return s // sk-fading-circle-container und Ähnliches
		}
		return m.secretLocked(s, true)
	})
	for _, r := range []struct {
		re    *regexp.Regexp
		prose bool
	}{{assignRe, false}, {xmlRe, false}, {proseRe, true}} {
		var b strings.Builder
		rest := 0
		for pos := 0; pos < len(text); {
			loc := r.re.FindStringSubmatchIndex(text[pos:])
			if loc == nil {
				break
			}
			for i := range loc {
				if loc[i] >= 0 {
					loc[i] += pos
				}
			}
			from, to, quoted, ok := secretMatch(text, loc, r.prose)
			if !ok {
				// Hinter dem Wort weitersuchen, nicht hinter dem Wert: Er kann
				// selbst ein benannter Wert sein („Zugang: token=…“).
				_, w := utf8.DecodeRuneInString(text[loc[0]:])
				pos = loc[0] + w
				continue
			}
			v := text[from:to]
			b.WriteString(text[rest:from])
			b.WriteString(m.secretLocked(v, quoted || strong(v)))
			rest, pos = to, to
		}
		b.WriteString(text[rest:])
		text = b.String()
	}
	return text
}

// secretLocked vergibt den Platzhalter; everywhere: auch dort ersetzen, wo
// der Wert ohne Benennung steht. Ein schlichtes Wort („Passwort: sommer“)
// bleibt an anderen Stellen stehen.
func (m *Mapping) secretLocked(v string, everywhere bool) string {
	if p, ok := m.forward[v]; ok {
		return p
	}
	p := m.assignLocked(Secret, v)
	if everywhere {
		m.secrets = append(m.secrets, v)
		sortLongest(m.secrets)
	}
	return p
}

// FindSecrets merkt sich die Geheimnisse in text, ohne ihn zu ändern. Vor dem
// ersten Apply auf das ganze Gespräch angewandt, ersetzt Apply ein Passwort
// auch dort, wo es ohne Benennung steht, etwa in einer gekürzten Aufgabe.
func (m *Mapping) FindSecrets(text string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.secretsLocked(m.fixedLocked(text, blockRules))
}

// AddSecret merkt sich den Wert eines JSON-Felds, wenn dessen Name ihn als
// Geheimnis benennt.
func (m *Mapping) AddSecret(key, value string) {
	k := secretKeyRe.FindStringSubmatch(key)
	if k == nil || placeholderRe.MatchString(value) || !secretValue(value, k[1] != "", true) {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.secretLocked(value, true)
}
