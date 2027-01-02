// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package orchestrator

import (
	"context"
	"slices"
	"testing"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

// TestStrengthPerSkill: Prüfer ist, wer in der Fähigkeit der Aufgabe stärker
// ist, nicht wer allgemein stärker ist; die erste Stufe der Kaskade wählt
// weiter nach der allgemeinen Stärke (Näherung für die Kosten).
func TestStrengthPerSkill(t *testing.T) {
	agents := []Agent{
		{ID: "allrounder", Local: true, Family: "qwen", Skills: []string{"general", "code"}, Strength: 9, Strengths: map[string]int{"code.csharp": 2}},
		{ID: "coder", Local: true, Family: "llama", Skills: []string{"general", "code"}, Strength: 4, Strengths: map[string]int{"code": 8}},
	}
	for skill, want := range map[string]string{"code.csharp": "coder", "code.python": "allrounder", "general": "allrounder"} {
		r := &run{o: &Orchestrator{Dir: staticDir(agents)}, req: Request{Skill: skill, Privacy: protocol.PrivacyTrusted}}
		if got := r.verifierCandidates(nil)[0].ID; got != want {
			t.Errorf("%s: prüfer %s, erwartet %s", skill, got, want)
		}
		if got := r.cheapFirst(agents)[0].ID; got != "coder" {
			t.Errorf("%s: erste stufe %s, erwartet das allgemein schwächere modell", skill, got)
		}
	}
}

// TestRouteLanguages: Jede Sprache wird an ihrem Namen oder ihrer
// Schreibweise erkannt, und alltägliche Wörter gelten nicht als Sprache.
func TestRouteLanguages(t *testing.T) {
	for text, want := range map[string]string{
		"Schreibe eine Klasse in C++ für eine Warteschlange":                "code.cpp",
		"Schreibe eine Klasse in C#":                                        "code.csharp",
		"Fix this bug in my ASP.NET controller function":                    "code.csharp",
		"Write a C program that reverses a string":                          "code.c",
		"Schreibe eine Funktion in C, die zwei Zahlen addiert":              "code.c",
		"```\n#include <stdio.h>\nint main() {}\n```\nWas ist hier falsch?": "code.c",
		"```\n#include <vector>\n```\nWas ist hier falsch?":                 "code.cpp",
		"Write a Java class for a queue":                                    "code.java",
		"Write a JavaScript function that sorts an array":                   "code.javascript",
		"Schreibe ein TypeScript-Modul für Datumswerte":                     "code.typescript",
		"Schreibe ein PHP-Skript für ein Kontaktformular":                   "code.php",
		"Schreibe eine SQL-Abfrage für alle offenen Rechnungen":             "code.sql",
		"Schreibe ein Python-Skript, das eine SQL-Abfrage ausführt":         "code.python",
		"Write a Kotlin function for Android":                               "code.kotlin",
		"Write a class in Swift that loads an image":                        "code.swift",
		"Write a Ruby script:\ndef greet(name)":                             "code.ruby",
		"Schreibe ein PowerShell-Skript, das Dienste neu startet":           "code.shell",
		"```\ndef f(x):\n  return x\n```\nerkläre das":                      "code.python",
		"Write a script that renames files":                                 "code",
		"Ist Vitamin C gut gegen Erkältung?":                                "general",
		"Plan a vacation in Java with my family":                            "general",
		"We need a swift reply to this letter":                              "general",
		"Was ist eine SWIFT-Überweisung?":                                   "general",
	} {
		if got := Route([]protocol.ChatMessage{{Role: "user", Content: text}}); got != want {
			t.Errorf("%q → %s, erwartet %s", text, got, want)
		}
	}
}

// TestDiscoverLanguage: Bietet niemand die Sprache einzeln an, sucht der
// Koordinator im offenen Netz auch nach dem Bereich code.
func TestDiscoverLanguage(t *testing.T) {
	for _, c := range []struct {
		skill string
		want  []string
	}{
		{"code.csharp", []string{"code.csharp", "code"}},
		{"code.go", []string{"code.go"}},
		{"general", []string{"general"}},
	} {
		ok := func(Task) (string, error) { return "antwort", nil }
		o := &Orchestrator{Exec: &fakeExec{fn: map[string]func(Task) (string, error){"a": ok}},
			Dir: staticDir{{ID: "a", Local: true, Family: "qwen", Skills: []string{"general", "code.go"}}}}
		var got []string
		o.Discover = func(_ context.Context, s string) { got = append(got, s) }
		if _, err := o.Run(t.Context(), Request{Skill: c.skill, Pattern: PatternSingle, Privacy: protocol.PrivacyPublic,
			Messages: []protocol.ChatMessage{{Role: "user", Content: "hallo"}}}); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: gesucht %v, erwartet %v", c.skill, got, c.want)
		}
	}
}
