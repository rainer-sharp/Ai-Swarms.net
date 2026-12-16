// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package node

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/config"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/identity"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/orchestrator"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

func TestAnswerDigest(t *testing.T) {
	a := answerDigest("Paris ist die\n Hauptstadt.")
	if a == "" || a != answerDigest(`<details type="reasoning" done="true">
<summary>Thought</summary> hm </details>

Paris ist die Hauptstadt.  `) || a != answerDigest("<think>x</think>Paris ist die Hauptstadt.") {
		t.Fatal("denkphase oder leerraum ändern die prüfsumme")
	}
	if a == answerDigest("Paris ist die Hauptstadt!") || answerDigest("  ") != "" {
		t.Fatal("andere antwort gleich oder leere antwort mit prüfsumme")
	}
}

func TestSnapshotMessage(t *testing.T) {
	snap := `{"chat":{"id":"c1","chat":{"history":{"currentId":"m2","messages":{
		"m1":{"id":"m1","role":"user","content":"Frage"},
		"m2":{"id":"m2","role":"assistant","content":"Antwort"}}},
		"messages":[{"id":"m1","role":"user","content":"Frage"},{"id":"m2","role":"assistant","content":"Antwort"}]}}}`
	if c, ok := snapshotMessage(json.RawMessage(snap), "m2"); !ok || c != "Antwort" {
		t.Fatalf("%q %v", c, ok)
	}
	if _, ok := snapshotMessage(json.RawMessage(snap), "m1"); ok {
		t.Fatal("nutzernachricht als antwort genommen")
	}
	list := `{"chat":{"messages":[{"id":"m9","role":"assistant","content":"Liste"}]}}`
	if c, ok := snapshotMessage(json.RawMessage(list), "m9"); !ok || c != "Liste" {
		t.Fatalf("liste: %q %v", c, ok)
	}
	for _, r := range []any{1.0, "1"} {
		if g, ok := owuiRating(r); !g || !ok {
			t.Fatalf("rating %v", r)
		}
	}
	if g, ok := owuiRating(-1.0); g || !ok {
		t.Fatal("rating -1")
	}
	if _, ok := owuiRating(5.0); ok {
		t.Fatal("rating 5 angenommen")
	}
}

func feedbackNode(t *testing.T, ctx context.Context, mod func(*config.Config)) testNode {
	id, _ := identity.New()
	return newTestNodeWith(t, ctx, id, "eigen", "mistral", []string{"general"}, 32000, false, mod)
}

func beta(n testNode, pattern string) float64 {
	return n.Profile.Recipes()["general"][pattern].Beta
}

// TestRegenerateCountsAsBad: Dieselbe Unterhaltung noch einmal („Neu
// generieren“) gilt als Nutzer-Rückmeldung „schlecht“ zur vorigen Antwort.
func TestRegenerateCountsAsBad(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	n := feedbackNode(t, ctx, nil)
	ask := func(q string) {
		t.Helper()
		if _, err := n.Ask(ctx, orchestrator.Request{Messages: []protocol.ChatMessage{{Role: "user", Content: q}},
			Pattern: orchestrator.PatternSingle, Skill: "general"}); err != nil {
			t.Fatal(err)
		}
	}
	ask("Wie hoch ist die Zugspitze?")
	ask("Und der Mont Blanc?")
	if b := beta(n, "single"); b != 0 {
		t.Fatalf("verschiedene fragen als neu generiert gewertet: %v", b)
	}
	ask("Wie hoch ist die Zugspitze?")
	if b := beta(n, "single"); b != 0.25 {
		t.Fatalf("neu generiert: beta %v, erwartet 0.25", b)
	}
	// abschaltbar
	off := feedbackNode(t, ctx, func(c *config.Config) { c.Feedback.Regenerate = false })
	for range 2 {
		if _, err := off.Ask(ctx, orchestrator.Request{Messages: []protocol.ChatMessage{{Role: "user", Content: "x"}},
			Pattern: orchestrator.PatternSingle, Skill: "general"}); err != nil {
			t.Fatal(err)
		}
	}
	if b := beta(off, "single"); b != 0 {
		t.Fatalf("abgeschaltet, trotzdem gewertet: %v", b)
	}
}

// TestOpenWebUIFeedback: Bewertungen aus Open WebUI landen über den Text der
// Antwort beim passenden Auftrag, jede nur einmal.
func TestOpenWebUIFeedback(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var answer atomic.Value
	answer.Store("")
	var polls atomic.Int32
	owui := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/evaluations/feedbacks/all/export" || r.Header.Get("Authorization") != "Bearer geheim" ||
			r.URL.Query().Get("start_date") == "" {
			http.Error(w, "falsch", http.StatusUnauthorized)
			return
		}
		polls.Add(1)
		a := answer.Load().(string)
		if a == "" {
			fmt.Fprint(w, "[]")
			return
		}
		items := []map[string]any{
			{"id": "f1", "type": "rating", "data": map[string]any{"rating": -1, "model_id": "swarmainet"},
				"meta": map[string]any{"chat_id": "c1", "message_id": "m2"}, "updated_at": 100,
				"snapshot": map[string]any{"chat": map[string]any{"chat": map[string]any{"history": map[string]any{"messages": map[string]any{
					"m2": map[string]any{"id": "m2", "role": "assistant", "content": "<details type=\"reasoning\">…</details>\n" + a}}}}}}},
			// fremde Antwort: kein Auftrag dieses Knotens
			{"id": "f2", "type": "rating", "data": map[string]any{"rating": 1}, "meta": map[string]any{"message_id": "x"}, "updated_at": 100,
				"snapshot": map[string]any{"chat": map[string]any{"messages": []any{map[string]any{"id": "x", "role": "assistant", "content": "anderes"}}}}},
		}
		_ = json.NewEncoder(w).Encode(items)
	}))
	defer owui.Close()
	keyFile := filepath.Join(t.TempDir(), "owui.key")
	if err := os.WriteFile(keyFile, []byte("geheim\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	n := feedbackNode(t, ctx, func(c *config.Config) {
		c.Feedback.OpenWebUI = &config.OpenWebUIFeedback{URL: owui.URL + "/", APIKeyFile: keyFile, IntervalS: 1}
	})
	ans, err := n.Ask(ctx, orchestrator.Request{Messages: []protocol.ChatMessage{{Role: "user", Content: "Hallo"}},
		Pattern: orchestrator.PatternSingle, Skill: "general"})
	if err != nil {
		t.Fatal(err)
	}
	answer.Store(ans.Content)
	waitFor(t, func() bool { return beta(n, "single") > 0 })
	start := polls.Load()
	waitFor(t, func() bool { return polls.Load() >= start+2 })
	if b, a := beta(n, "single"), n.Profile.Recipes()["general"]["single"].Alpha; b != 0.25 || a != 0 {
		t.Fatalf("beta %v alpha %v: erwartet genau eine schlechte bewertung", b, a)
	}
	if !strings.HasPrefix(ans.Content, "ENTWURF") {
		t.Fatalf("antwort %q", ans.Content)
	}
}
