// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package orchestrator

import (
	"regexp"
	"strings"
	"testing"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

func TestDetectLanguage(t *testing.T) {
	cases := map[string]string{
		"Write a Python function that checks whether a string is a valid IPv4 address.":         "en",
		"What is a prime sieve and how does it work?":                                           "en",
		"Schreibe eine Python-Funktion, die prüft, ob eine Zeichenkette eine IPv4-Adresse ist.": "de",
		"Was ist ein Primzahlsieb?":                                                             "de",
		"Erkläre mir bitte den Unterschied.":                                                    "de",
		"Qu'est-ce qu'un crible de nombres premiers ?":                                          "",
		"```python\ndef the_and_is_a(x): return x\n```\nWas macht das?":                         "de",
		"ok": "",
	}
	for text, want := range cases {
		if got := detectLanguage(text); got != want {
			t.Errorf("detectLanguage(%q) = %q, erwartet %q", text, got, want)
		}
	}
}

// TestPromptsNameLanguage: Alle Anweisungen, deren Text der Nutzer oder
// andere Modelle lesen, nennen die Sprache der Aufgabe.
func TestPromptsNameLanguage(t *testing.T) {
	en := []protocol.ChatMessage{{Role: "user", Content: "Write a Python function that checks whether a string is a valid IPv4 address."}}
	de := []protocol.ChatMessage{{Role: "user", Content: "Schreibe eine Funktion, die prüft, ob das eine IPv4-Adresse ist."}}
	fr := []protocol.ChatMessage{{Role: "user", Content: "Qu'est-ce qu'un crible ?"}}
	p := plan{Nodes: []planNode{{ID: "a", Prompt: "x"}}, Synthesis: "y"}
	builders := map[string]func([]protocol.ChatMessage) []protocol.ChatMessage{
		"prüfer": func(m []protocol.ChatMessage) []protocol.ChatMessage {
			return verifyPrompt(m, "entwurf", "code.python")
		},
		"rechenprüfer": func(m []protocol.ChatMessage) []protocol.ChatMessage {
			return verifyPrompt(m, "entwurf", "reasoning.math")
		},
		"synthese": func(m []protocol.ChatMessage) []protocol.ChatMessage {
			return synthPrompt(m, []string{"a"}, []string{"b"})
		},
		"planer": func(m []protocol.ChatMessage) []protocol.ChatMessage { return planPrompt(m, []string{"general"}, 3) },
		"graph": func(m []protocol.ChatMessage) []protocol.ChatMessage {
			return graphSynthPrompt(m, p, map[string]string{"a": "r"})
		},
		"minimierung": minimizePrompt,
		"bilder":      imageReadPrompt,
	}
	for name, b := range builders {
		for msgs, want := range map[*[]protocol.ChatMessage]string{&en: "in English", &de: "auf Deutsch", &fr: "language of the task"} {
			sys := b(*msgs)[0].Content
			if !strings.Contains(sys, want) {
				t.Errorf("%s: %q fehlt in\n%s", name, want, sys)
			}
		}
	}
	if sys := planPrompt(en, []string{"general", SkillImageGen}, 3)[0].Content; !strings.Contains(sys, "Bildbeschreibungen ("+SkillImageGen+") bleiben auf Englisch") {
		t.Errorf("planer ohne ausnahme für bilder:\n%s", sys)
	}
}

// TestStreamLabelsFollowLanguage: Überschriften und Hinweise im Denkbereich
// folgen der Sprache der Anfrage; bei Deutsch oder unklarer Sprache deutsch.
func TestStreamLabelsFollowLanguage(t *testing.T) {
	fn := map[string]func(Task) (string, error){
		"coder": func(Task) (string, error) { return "def f(): return 1", nil },
		"llama": func(Task) (string, error) {
			return `{"verdict":"issues","issues":["missing test"],"confidence":0.7}`, nil
		},
		"local": func(Task) (string, error) { return "fixed with test", nil },
	}
	en := []protocol.ChatMessage{{Role: "user", Content: "Write a Python function that returns one."}}
	_, ev := streamRun(t, fn, Request{Pattern: PatternDraftVerify, Messages: en})
	r := ev.reasoning.String()
	for _, want := range []string{"**Draft · coder**", "**Review · llama**", "Verdict: flaws\n- missing test", "**Revision · local**"} {
		if !strings.Contains(r, want) {
			t.Errorf("englisch ohne %q:\n%s", want, r)
		}
	}
	for _, de := range []string{"Entwurf", "Prüfung", "Urteil", "Überarbeitung"} {
		if strings.Contains(r, de) {
			t.Errorf("englische anfrage mit %q:\n%s", de, r)
		}
	}
	for _, msgs := range [][]protocol.ChatMessage{nil, {{Role: "user", Content: "ok"}}} {
		_, ev = streamRun(t, fn, Request{Pattern: PatternDraftVerify, Messages: msgs})
		if r := ev.reasoning.String(); !strings.Contains(r, "**Entwurf · ") || !strings.Contains(r, "**Prüfung · ") || !strings.Contains(r, "Urteil: ") {
			t.Errorf("deutsch oder unklar nicht deutsch:\n%s", r)
		}
	}
}

// TestEnglishTableFormats: Jede Übersetzung hat dieselben Platzhalter wie
// das Original, sonst verrutschen die Werte.
func TestEnglishTableFormats(t *testing.T) {
	verbs := regexp.MustCompile(`%[0-9.]*[a-z]`)
	for de, en := range english {
		if a, b := verbs.FindAllString(de, -1), verbs.FindAllString(en, -1); strings.Join(a, ",") != strings.Join(b, ",") {
			t.Errorf("%q: platzhalter %v, englisch %v", de, a, b)
		}
	}
}

// TestUserFacingPromptsInEnglish: Prüfer und Synthese bekommen bei einer
// englischen Anfrage die englische Anweisung, sonst die deutsche.
func TestUserFacingPromptsInEnglish(t *testing.T) {
	en := []protocol.ChatMessage{{Role: "user", Content: "Write a Python function that checks whether a string is a valid IPv4 address."}}
	de := []protocol.ChatMessage{{Role: "user", Content: "Schreibe eine Funktion, die prüft, ob das eine IPv4-Adresse ist."}}
	p := plan{Nodes: []planNode{{ID: "a", Prompt: "x"}}}
	for name, b := range map[string]func([]protocol.ChatMessage) string{
		"prüfer":       func(m []protocol.ChatMessage) string { return verifyPrompt(m, "d", "code.python")[0].Content },
		"rechenprüfer": func(m []protocol.ChatMessage) string { return verifyPrompt(m, "d", "reasoning.math")[0].Content },
		"synthese":     func(m []protocol.ChatMessage) string { return synthPrompt(m, []string{"a"}, nil)[0].Content },
		"graph":        func(m []protocol.ChatMessage) string { return graphSynthPrompt(m, p, nil)[0].Content },
	} {
		if s := b(en); !strings.HasPrefix(s, "You are") || strings.Contains(s, "Risiken") {
			t.Errorf("%s englisch: %s", name, s)
		}
		if s := b(de); !strings.HasPrefix(s, "Du bist") {
			t.Errorf("%s deutsch: %s", name, s)
		}
	}
}
