// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package orchestrator

import (
	"bufio"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

type routeCase struct {
	Set   string `json:"set"`
	Skill string `json:"skill"`
	Text  string `json:"text"`
}

func readJSONL[T any](t *testing.T, path string) []T {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var out []T
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		var v T
		if err := json.Unmarshal(sc.Bytes(), &v); err != nil {
			t.Fatal(err)
		}
		out = append(out, v)
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// TestRouteExamples misst die Trefferquote des Routers an Beispielanfragen
// (testdata/route.jsonl) und hält sie über einer Mindestquote:
//
//   - dev: an diesen Beispielen wurden die Regeln angepasst.
//   - test: von Hand geschriebene Kontrolle.
//   - model-de: von einem Sprachmodell geschrieben, für eine Runde Anpassung
//     benutzt.
//   - model-en: ebenso, aber erst nach dem Festlegen der Regeln gemessen; die
//     ehrlichste der Zahlen. Fehler hier nicht durch einzelne Stichwörter
//     beheben, sonst geht die Kontrolle verloren.
//
// Eine allgemeine Anfrage darf nie als Rechnung oder Code gelten.
func TestRouteExamples(t *testing.T) {
	least := map[string]int{"dev": 52, "test": 49, "model-de": 87, "model-en": 38}
	hits, total := map[string]int{}, map[string]int{}
	for _, c := range readJSONL[routeCase](t, "testdata/route.jsonl") {
		got := Route([]protocol.ChatMessage{{Role: "user", Content: c.Text}})
		if strings.HasPrefix(c.Set, "model-") && strings.HasPrefix(got, "code.") {
			got = "code" // diese Beispiele nennen die Sprache nicht
		}
		total[c.Set]++
		switch {
		case got == c.Skill:
			hits[c.Set]++
		case c.Skill == "general":
			t.Errorf("%s: %q → %s, erwartet general", c.Set, c.Text, got)
		default:
			t.Logf("%s: %q → %s, erwartet %s", c.Set, c.Text, got, c.Skill)
		}
	}
	for set, n := range least {
		t.Logf("%-8s %d/%d", set, hits[set], total[set])
		if hits[set] < n {
			t.Errorf("%s: %d von %d richtig, mindestens %d erwartet", set, hits[set], total[set], n)
		}
	}
}
