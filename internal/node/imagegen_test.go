// SPDX-License-Identifier: AGPL-3.0-or-later
// Copyright (C) 2026 Rainer Sestig und Mitwirkende.

package node

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/rainer-sharp/Ai-Swarms.net/internal/config"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/identity"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/orchestrator"
	"github.com/rainer-sharp/Ai-Swarms.net/internal/protocol"
)

// TestImageGenerationOverNetwork: Knoten A ohne Bildmodell lässt Knoten B ein
// Bild erzeugen; B ruft /images/generations seines Backends auf. Chat geht
// nie an das Bildmodell.
func TestImageGenerationOverNetwork(t *testing.T) {
	ctx := t.Context()
	idA, _ := identity.New()
	idB, _ := identity.New()
	png := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDRbild")
	var prompts, chats atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/models":
			_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]string{{"id": "z-image"}}})
		case "/v1/images/generations":
			var req struct{ Prompt string }
			_ = json.NewDecoder(r.Body).Decode(&req)
			if req.Prompt == "ein rotes Fahrrad" {
				prompts.Add(1)
			}
			_, _ = w.Write([]byte(`{"data":[{"b64_json":"` + base64.StdEncoding.EncodeToString(png) + `"}]}`))
		default:
			chats.Add(1)
			_, _ = io.Copy(io.Discard, r.Body)
			http.Error(w, "kein chat", http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	a := newTestNodeWith(t, ctx, idA, "eigen", "mistral", []string{"general"}, 8000, false, nil)
	b := newTestNodeWith(t, ctx, idB, "z-image", "z-image", nil, 0, true, func(c *config.Config) {
		c.Backends = []config.Backend{{Name: "swap", URL: srv.URL + "/v1", Models: []config.Model{
			{Name: "z-image", Family: "z-image", Skills: []string{orchestrator.SkillImageGen}, Offer: true}}}}
		c.Resources.AcceptPublicTasks = true
	})
	if err := a.P2P.Connect(ctx, b.P2P.Addrs()[0]); err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return len(a.Agents()) == 2 })

	ans, err := a.Ask(ctx, orchestrator.Request{ImageGen: &protocol.ImageRequest{Prompt: "ein rotes Fahrrad"}, Privacy: protocol.PrivacyPublic})
	if err != nil || len(ans.Images) != 1 || ans.Images[0].MIME != "image/png" || string(ans.Images[0].Data) != string(png) {
		t.Fatalf("%v %+v", err, ans)
	}
	if prompts.Load() != 1 || ans.Steps[0].AgentID != "swap/z-image" {
		t.Fatalf("backend: %d, schritte %+v", prompts.Load(), ans.Steps)
	}
	// Chat beim Knoten A: geht an das eigene Sprachmodell, nie an das Bildmodell.
	if _, err := a.Ask(ctx, orchestrator.Request{Messages: []protocol.ChatMessage{{Role: "user", Content: "Hallo"}},
		Pattern: orchestrator.PatternSingle, Privacy: protocol.PrivacyPublic}); err != nil || chats.Load() != 0 {
		t.Fatalf("chat: %v, chat-anfragen beim bildmodell %d", err, chats.Load())
	}
	// Ein Koordinator, der die Regeln umgeht, bekommt beim Anbieter eine Absage.
	agent := a.Agents()[slicesIndex(a.Agents(), "swap/z-image")]
	_, err = a.P2P.Execute(ctx, agent, orchestrator.Task{TaskID: "t", SubtaskID: "s", Role: protocol.RoleSpecialist, Skill: "general",
		Messages: []protocol.ChatMessage{{Role: "user", Content: "Hallo"}}, Limits: protocol.Limits{PrivacyClass: protocol.PrivacyPublic, MaxTokens: 10}})
	if err == nil || !strings.Contains(err.Error(), "erzeugt nur bilder") {
		t.Fatalf("chat an bildmodell: %v", err)
	}
}

func slicesIndex(agents []orchestrator.Agent, id string) int {
	for i, x := range agents {
		if x.ID == id {
			return i
		}
	}
	return -1
}
