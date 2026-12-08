// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package orchestrator

import (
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
